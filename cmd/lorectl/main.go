package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/spf13/cobra"

	"npc_service/internal/lorectl/chunk"
	"npc_service/internal/lorectl/config"
	contextwindow "npc_service/internal/lorectl/context"
	"npc_service/internal/lorectl/exitcodes"
	"npc_service/internal/lorectl/llm"
	"npc_service/internal/lorectl/models"
	"npc_service/internal/lorectl/paths"
	"npc_service/internal/lorectl/phase0"
	"npc_service/internal/lorectl/phase1"
	"npc_service/internal/lorectl/phase2"
	"npc_service/internal/lorectl/resume"
	"npc_service/internal/lorectl/retry"
	"npc_service/internal/lorectl/ryr"
	"npc_service/internal/lorectl/workspace"
)

var (
	llmBaseURL                 string
	llmModel                   string
	llmAPIKey                  string
	forceFlag                  bool
	configPath                 string
	workspacePath              string
	debugFlag                  bool
	retriesEnabledFlag         bool
	retriesDisabled            bool
	maxRetriesFlag             int
	retryBackoffFlag           time.Duration
	retryBackoffMultiplierFlag float64
	// Phase 10.1: Relation quality flags
	relationQualityFlag bool
	minRYRFlag          float64
	relationRetryFlag   int
	fallbackModelFlag   string
	// Phase 10.2: Context window flags
	contextEnabledFlag   bool
	contextPreFlag       int
	contextPostFlag      int
	version              = "dev"
	exitFunc             = os.Exit
	resolveTargets       = paths.ResolveTargets
	logProgress          = paths.LogProgress
	loadConfigFunc       = loadEffectiveConfig
	initWorkspaceFunc    = initWorkspaceWithConfig
	runChunkForFile      = runChunkFile
	runExtractionForFile = runExtractionFile
	runPhase0ForFile     = runPhase0File
	runPhase1ForFile     = runPhase1File
	runPhase2ForFile     = runPhase2File
)

func main() {
	if err := rootCmd.Execute(); err != nil {
		exitFunc(exitcodes.ExitUsageError)
		return
	}
}

var rootCmd = &cobra.Command{
	Use:     "lorectl",
	Short:   "Lore Compiler - Extract structured data from worldbuilding text",
	Long:    `A deterministic, resumable extraction pipeline for converting unstructured worldbuilding text into structured semantic data.`,
	Version: version,
}

var chunkCmd = &cobra.Command{
	Use:   "chunk <path>",
	Short: "Chunk a document into processing units",
	Args:  cobra.ExactArgs(1),
	RunE:  runChunk,
}

var runCmd = &cobra.Command{
	Use:   "run",
	Short: "Run extraction phases",
}

var runExtractionCmd = &cobra.Command{
	Use:   "extraction <path>",
	Short: "Run full extraction pipeline (phases 0-2)",
	Args:  cobra.ExactArgs(1),
	RunE:  runExtraction,
}

var runPhaseCmd = &cobra.Command{
	Use:   "phase <0|1|2> <path>",
	Short: "Run a specific phase",
	Args:  cobra.ExactArgs(2),
	RunE:  runPhase,
}

var resumeCmd = &cobra.Command{
	Use:   "resume <path>",
	Short: "Resume extraction from last checkpoint",
	Args:  cobra.ExactArgs(1),
	RunE:  runResume,
}

func handlePhase0Error(err error) {
	var outputErr phase0.OutputError
	if errors.As(err, &outputErr) {
		log.Printf("Phase 0 output error: %v\n", outputErr)
		exitFunc(exitcodes.ExitPhase0Failure)
		return
	}

	log.Printf("Phase 0 error: %v\n", err)
	exitFunc(exitcodes.ExitPhase0Failure)
}

func handlePhase1Error(err error) {
	var outputErr phase1.OutputError
	if errors.As(err, &outputErr) {
		log.Printf("Phase 1 output error: %v\n", outputErr)
		exitFunc(exitcodes.ExitPhase1Failure)
		return
	}

	log.Printf("Phase 1 error: %v\n", err)
	exitFunc(exitcodes.ExitPhase1Failure)
}

func handlePhase2Error(err error) {
	var outputErr phase2.OutputError
	if errors.As(err, &outputErr) {
		log.Printf("Phase 2 output error: %v\n", outputErr)
		exitFunc(exitcodes.ExitPhase2Failure)
		return
	}

	log.Printf("Phase 2 error: %v\n", err)
	exitFunc(exitcodes.ExitPhase2Failure)
}

func retryPhase(cfg config.RetryConfig, phaseName string, fn func() error) error {
	return retry.RetryPhase(cfg, phaseName, fn)
}

// loadEffectiveConfig loads configuration with CLI flag precedence
func loadEffectiveConfig() (*config.Config, error) {
	cfg, err := config.LoadConfig(configPath)
	if err != nil {
		return nil, fmt.Errorf("load config: %w", err)
	}

	// Merge CLI flags (highest precedence)
	cfg.MergeWithCLI(llmBaseURL, llmModel, llmAPIKey, forceFlag, workspacePath)
	applyRetryOverrides(cfg)
	applyRelationQualityOverrides(cfg) // Phase 10.1: NEW
	applyContextOverrides(cfg)         // Phase 10.2: NEW
	setPhaseDebugging()

	return cfg, nil
}

// initWorkspaceWithConfig initializes workspace and handles config change detection
func initWorkspaceWithConfig(cfg *config.Config) error {
	// Set workspace path from config
	if cfg.Workspace.Path != "" {
		workspace.WorkspaceDir = cfg.Workspace.Path
		workspace.ChunksDir = filepath.Join(cfg.Workspace.Path, "chunks")
	}

	// Initialize workspace
	if err := workspace.InitWorkspace(); err != nil {
		return fmt.Errorf("init workspace: %w", err)
	}

	// Check for config changes
	currentHash := cfg.ComputeHash()
	configChanged, err := workspace.CheckConfigChange(currentHash)
	if err != nil {
		return fmt.Errorf("check config change: %w", err)
	}

	if configChanged {
		log.Printf("Configuration changed - downstream phases may need reprocessing")
		if !cfg.Workspace.Force {
			log.Printf("Use --force to reprocess existing outputs with new configuration")
		}
	}

	// Write updated metadata
	if err := workspace.WriteWorkspaceMetadata(currentHash); err != nil {
		return fmt.Errorf("write workspace metadata: %w", err)
	}

	return nil
}

// createLLMClient creates an LLM client for the specified phase
func createLLMClient(cfg *config.Config, phase string) *llm.Client {
	llmCfg := cfg.GetEffectiveLLMConfig(phase)
	return llm.NewClient(llm.Config{
		BaseURL:     llmCfg.BaseURL,
		Model:       llmCfg.Model,
		APIKey:      llmCfg.APIKey,
		Timeout:     llmCfg.Timeout,
		Debug:       debugFlag,
		Temperature: llmCfg.Temperature,
	})
}

func applyRetryOverrides(cfg *config.Config) {
	if retriesEnabledFlag {
		cfg.Retries.Enabled = true
	}
	if retriesDisabled {
		cfg.Retries.Enabled = false
	}
	if maxRetriesFlag > 0 {
		cfg.Retries.MaxAttempts = maxRetriesFlag
	}
	if retryBackoffFlag > 0 {
		cfg.Retries.BackoffInitialMs = int(retryBackoffFlag.Milliseconds())
	}
	if retryBackoffMultiplierFlag > 0 {
		cfg.Retries.BackoffMultiplier = retryBackoffMultiplierFlag
	}
}

func setPhaseDebugging() {
	phase1.SetDebug(debugFlag)
}

// Phase 10.1: Apply relation quality CLI overrides
func applyRelationQualityOverrides(cfg *config.Config) {
	if relationQualityFlag {
		cfg.RelationQuality.Enabled = true
	}
	if minRYRFlag > 0 {
		cfg.RelationQuality.MinRelationYieldRatio = minRYRFlag
	}
	if relationRetryFlag > 0 {
		cfg.RelationQuality.LowYieldRetryAttempts = relationRetryFlag
	}
	if fallbackModelFlag != "" {
		cfg.RelationQuality.FallbackModel = fallbackModelFlag
		cfg.RelationQuality.FallbackEnabled = true
	}
}

// Phase 10.2: Apply context window CLI overrides
func applyContextOverrides(cfg *config.Config) {
	if flag := rootCmd.PersistentFlags().Lookup("context"); flag != nil && flag.Changed {
		cfg.Context.Enabled = contextEnabledFlag
	}
	if flag := rootCmd.PersistentFlags().Lookup("context-pre"); flag != nil && flag.Changed {
		cfg.Context.PreBytes = contextPreFlag
	}
	if flag := rootCmd.PersistentFlags().Lookup("context-post"); flag != nil && flag.Changed {
		cfg.Context.PostBytes = contextPostFlag
	}
}

func init() {
	// Global flags
	rootCmd.PersistentFlags().StringVar(&configPath, "config", "", "Configuration file path (default: ./lorectl.yaml or $HOME/.config/lorectl/config.yaml)")
	rootCmd.PersistentFlags().StringVar(&llmBaseURL, "llm-url", "", "LLM API base URL (overrides config)")
	rootCmd.PersistentFlags().StringVar(&llmModel, "llm-model", "", "LLM model name (overrides config)")
	rootCmd.PersistentFlags().StringVar(&llmAPIKey, "llm-api-key", "", "LLM API key (overrides config)")
	rootCmd.PersistentFlags().BoolVar(&forceFlag, "force", false, "Force reprocessing of existing outputs (overrides config)")
	rootCmd.PersistentFlags().StringVar(&workspacePath, "workspace", "", "Workspace directory path (overrides config)")
	rootCmd.PersistentFlags().BoolVar(&debugFlag, "debug", false, "Log LLM request/response payloads")
	rootCmd.PersistentFlags().BoolVar(&retriesEnabledFlag, "retries-enabled", false, "Enable retry attempts for phases")
	rootCmd.PersistentFlags().BoolVar(&retriesDisabled, "no-retries", false, "Disable retry attempts for phases")
	rootCmd.PersistentFlags().IntVar(&maxRetriesFlag, "max-retries", 0, "Maximum retry attempts per phase (overrides config)")
	rootCmd.PersistentFlags().DurationVar(&retryBackoffFlag, "retry-backoff", 0, "Initial retry backoff duration (overrides config)")
	rootCmd.PersistentFlags().Float64Var(&retryBackoffMultiplierFlag, "retry-backoff-multiplier", 0, "Retry backoff multiplier (overrides config)")

	// Phase 10.1: Relation quality flags
	rootCmd.PersistentFlags().BoolVar(&relationQualityFlag, "relation-quality", true, "Enable relation quality checking (RYR)")
	rootCmd.PersistentFlags().Float64Var(&minRYRFlag, "min-ryr", 0.10, "Minimum relation yield ratio threshold")
	rootCmd.PersistentFlags().IntVar(&relationRetryFlag, "relation-retry", 3, "Max retry attempts on low RYR")
	rootCmd.PersistentFlags().StringVar(&fallbackModelFlag, "fallback-model", "", "Fallback model for low RYR (optional)")

	// Phase 10.2: Context window flags
	rootCmd.PersistentFlags().BoolVar(&contextEnabledFlag, "context", true, "Enable context window extraction")
	rootCmd.PersistentFlags().IntVar(&contextPreFlag, "context-pre", 80, "Context window pre-bytes")
	rootCmd.PersistentFlags().IntVar(&contextPostFlag, "context-post", 80, "Context window post-bytes")

	rootCmd.SetVersionTemplate("lorectl {{.Version}}\n")

	// Add subcommands
	rootCmd.AddCommand(chunkCmd)
	rootCmd.AddCommand(runCmd)
	rootCmd.AddCommand(resumeCmd)

	runCmd.AddCommand(runExtractionCmd)
	runCmd.AddCommand(runPhaseCmd)
}

// runChunk implements the chunk command
func runChunk(cmd *cobra.Command, args []string) error {
	inputPath := args[0]

	// Load configuration
	cfg, err := loadConfigFunc()
	if err != nil {
		log.Printf("Error: %v\n", err)
		exitFunc(exitcodes.ExitUsageError)
		return err
	}

	// Initialize workspace with config
	if err := initWorkspaceFunc(cfg); err != nil {
		log.Printf("Error: %v\n", err)
		exitFunc(exitcodes.ExitFilesystemError)
		return err
	}

	targets, err := resolveTargets(inputPath)
	if err != nil {
		log.Printf("Error: %v\n", err)
		exitFunc(exitcodes.ExitUsageError)
		return err
	}

	for i, target := range targets {
		logProgress(i+1, len(targets), target)
		if err := runChunkForFile(target, cfg); err != nil {
			return err
		}
	}

	return nil
}

func runChunkFile(path string, cfg *config.Config) error {
	// Chunk document using config max_tokens
	chunks, err := chunk.ChunkDocument(path, cfg.Chunking.MaxTokens)
	if err != nil {
		log.Printf("Error: %v\n", err)
		exitFunc(exitcodes.ExitChunkingFailure)
		return err
	}

	// Build manifest entries (IDs + metadata only, NO content)
	manifestEntries := make([]models.ChunkManifestEntry, len(chunks))
	for i, chk := range chunks {
		manifestEntries[i] = models.ChunkManifestEntry{
			ChunkID:      chk.ChunkID,
			OffsetBytes:  chk.OffsetBytes,
			OffsetTokens: chk.OffsetTokens,
			LengthTokens: chk.LengthTokens,
		}
	}

	// Write chunks manifest
	doc := &models.DocumentChunks{
		SchemaVersion: models.SchemaVersion,
		Document:      path,
		Chunks:        manifestEntries,
	}

	if err := workspace.WriteDocumentChunks(doc); err != nil {
		log.Printf("Error: %v\n", err)
		exitFunc(exitcodes.ExitFilesystemError)
		return err
	}

	fmt.Printf("Created %d chunks\n", len(chunks))
	return nil
}

// runExtraction implements the run extraction command
func runExtraction(cmd *cobra.Command, args []string) error {
	inputPath := args[0]

	// Load configuration
	cfg, err := loadConfigFunc()
	if err != nil {
		log.Printf("Error: %v\n", err)
		exitFunc(exitcodes.ExitUsageError)
		return err
	}

	// Initialize workspace with config
	if err := initWorkspaceFunc(cfg); err != nil {
		log.Printf("Error: %v\n", err)
		exitFunc(exitcodes.ExitFilesystemError)
		return err
	}

	targets, err := resolveTargets(inputPath)
	if err != nil {
		log.Printf("Error: %v\n", err)
		exitFunc(exitcodes.ExitUsageError)
		return err
	}

	for i, target := range targets {
		logProgress(i+1, len(targets), target)
		if err := runExtractionForFile(target, cfg); err != nil {
			return err
		}
	}

	fmt.Printf("\nPhase 0-2 complete with Phase 10.1 enhancements (dual-pass metadata + RYR quality checking).\n")
	return nil
}

func runExtractionFile(path string, cfg *config.Config) error {
	// Phase 10.1: Use dual-pass chunking
	chunks, rawMeta, err := chunk.ChunkDocumentDualPass(path, cfg.Chunking.MaxTokens)
	if err != nil {
		log.Printf("Error: %v\n", err)
		exitFunc(exitcodes.ExitChunkingFailure)
		return err
	}

	log.Printf("INFO: [Dual-Pass] Loaded document with %d chunks, extracted metadata: headings=%d, title=%q, proper_noun=%q",
		len(chunks), len(rawMeta.HeadingPath), rawMeta.TopLevelTitle, rawMeta.FirstProperNoun)

	ctx := context.Background()

	// Phase 10.1: Initialize RYR calculator if enabled
	var ryrCalc *ryr.Calculator
	if cfg.RelationQuality.Enabled {
		ryrCalc = ryr.NewCalculator(cfg.RelationQuality.MinRelationYieldRatio, cfg.RelationQuality.LowYieldRetryAttempts)
		log.Printf("INFO: [RYR] Relation quality checking enabled (threshold=%.3f, retries=%d)",
			cfg.RelationQuality.MinRelationYieldRatio, cfg.RelationQuality.LowYieldRetryAttempts)
	}

	// Use force flag from config (may be overridden by CLI)
	forceReprocess := cfg.Workspace.Force

	// Process each chunk
	for i, chk := range chunks {
		fmt.Printf("Processing chunk %d/%d (%s)...\n", i+1, len(chunks), chk.ChunkID)

		status, err := resume.CheckChunkStatus(chk.ChunkID)
		if err != nil {
			log.Printf("Resume check error: %v\n", err)
			exitFunc(exitcodes.ExitFilesystemError)
			return err
		}

		if forceReprocess || status.ShouldRunPhase0() {
			// Create LLM client for Phase 0
			client := createLLMClient(cfg, "phase0")
			var meta *models.ChunkMetadata
			runErr := retryPhase(cfg.Retries, "phase0", func() error {
				// Phase 10.1: Use dual-pass Phase 0 with metadata binding
				result, err := phase0.RunPhase0WithMetadata(ctx, client, chk, rawMeta)
				if err != nil {
					return err
				}
				meta = result
				return nil
			})
			if runErr != nil {
				handlePhase0Error(runErr)
			}

			if err := workspace.WriteChunkMetadata(meta); err != nil {
				log.Printf("Write error: %v\n", err)
				exitFunc(exitcodes.ExitFilesystemError)
				return err
			}

			fmt.Printf("  Phase 0: eligible=%v, confidence=%d\n", meta.EligibleForExtraction, meta.Confidence)

			status.Phase0Complete = true
			status.EligibleForPhase1 = meta.EligibleForExtraction
			if !meta.EligibleForExtraction {
				fmt.Printf("  Chunk not eligible for extraction\n")
				continue
			}
		} else {
			fmt.Printf("  Phase 0: skipped (exists)\n")
		}

		var chunkMeta *models.ChunkMetadata
		if forceReprocess || status.ShouldRunPhase1() {
			// Read chunk metadata for noun hint resolution
			chunkMeta, err = workspace.ReadChunkMetadata(chk.ChunkID)
			if err != nil {
				log.Printf("Error reading chunk metadata: %v\n", err)
				exitFunc(exitcodes.ExitFilesystemError)
				return err
			}

			// Create LLM client for Phase 1
			client := createLLMClient(cfg, "phase1")
			var claims []models.Claim
			runErr := retryPhase(cfg.Retries, "phase1", func() error {
				// Phase 10.1: Use Phase 1 with noun hint resolution
				// Phase 10.2: Pass context config for context window extraction
				result, err := phase1.RunPhase1WithMetadata(ctx, client, chk, chunkMeta, contextwindow.Config{
					Enabled:   cfg.Context.Enabled,
					PreBytes:  cfg.Context.PreBytes,
					PostBytes: cfg.Context.PostBytes,
				})
				if err != nil {
					return err
				}
				claims = result
				return nil
			})
			if runErr != nil {
				handlePhase1Error(runErr)
			}

			if err := workspace.WriteClaims(chk.ChunkID, claims); err != nil {
				log.Printf("Write error: %v\n", err)
				exitFunc(exitcodes.ExitFilesystemError)
				return err
			}

			fmt.Printf("  Phase 1: extracted %d claims\n", len(claims))
			status.Phase1Complete = true
			status.HasClaims = len(claims) > 0
		} else {
			fmt.Printf("  Phase 1: skipped (exists)\n")
		}

		if !status.HasClaims {
			fmt.Printf("  Phase 2: skipped (no claims)\n")
			continue
		}

		if forceReprocess || status.ShouldRunPhase2() {
			claims, err := workspace.ReadClaims(chk.ChunkID)
			if err != nil {
				log.Printf("Error reading claims: %v\n", err)
				exitFunc(exitcodes.ExitFilesystemError)
				return err
			}

			if chunkMeta == nil {
				chunkMeta, err = workspace.ReadChunkMetadata(chk.ChunkID)
				if err != nil {
					log.Printf("Error reading chunk metadata: %v\n", err)
					exitFunc(exitcodes.ExitFilesystemError)
					return err
				}
			}

			// Create LLM client for Phase 2
			client := createLLMClient(cfg, "phase2")
			var relations []models.Relation
			var ryrMeta *models.RYRMetadata

			runErr := retryPhase(cfg.Retries, "phase2", func() error {
				// Phase 10.2: Pass context config for context window extraction
				contextCfg := contextwindow.Config{
					Enabled:   cfg.Context.Enabled,
					PreBytes:  cfg.Context.PreBytes,
					PostBytes: cfg.Context.PostBytes,
				}
				result, err := phase2.RunPhase2(ctx, client, chk, claims, chunkMeta, contextCfg)
				if err != nil {
					return err
				}

				// Phase 10.1: Apply RYR checking if enabled
				if ryrCalc != nil {
					finalRelations, finalRYRMeta, ryrErr := ryrCalc.RetryPhase2(
						ctx, client, chk, claims, result,
						func(ctx context.Context, llmClient ryr.LLMClient, chunk models.Chunk, claims []models.Claim) ([]models.Relation, error) {
							return phase2.RunPhase2(ctx, llmClient, chunk, claims, chunkMeta, contextCfg)
						},
					)
					if ryrErr != nil {
						return ryrErr
					}
					relations = finalRelations
					ryrMeta = finalRYRMeta
				} else {
					relations = result
				}

				return nil
			})
			if runErr != nil {
				handlePhase2Error(runErr)
			}

			if err := workspace.WriteRelations(chk.ChunkID, relations); err != nil {
				log.Printf("Write error: %v\n", err)
				exitFunc(exitcodes.ExitFilesystemError)
				return err
			}

			// Phase 10.1: Write RYR metadata if available
			if ryrMeta != nil {
				if err := workspace.WriteRYRMetadata(ryrMeta); err != nil {
					log.Printf("Warning: Failed to write RYR metadata: %v\n", err)
				}
			}

			fmt.Printf("  Phase 2: extracted %d relations", len(relations))
			if ryrMeta != nil {
				fmt.Printf(" (RYR=%.3f, attempts=%d)", ryrMeta.RYR, ryrMeta.Attempts)
				if ryrMeta.LowConfidence {
					fmt.Printf(" [LOW-CONFIDENCE]")
				}
			}
			fmt.Printf("\n")
		} else {
			fmt.Printf("  Phase 2: skipped (exists)\n")
		}
	}

	return nil
}

// runPhase implements the run phase command
func runPhase(cmd *cobra.Command, args []string) error {
	phase := args[0]
	inputPath := args[1]

	var phaseRunner func(string, *config.Config) error
	switch phase {
	case "0":
		phaseRunner = runPhase0ForFile
	case "1":
		phaseRunner = runPhase1ForFile
	case "2":
		phaseRunner = runPhase2ForFile
	default:
		fmt.Printf("Invalid phase: %s (must be 0, 1, or 2)\n", phase)
		exitFunc(exitcodes.ExitUsageError)
		return nil
	}

	// Load configuration
	cfg, err := loadConfigFunc()
	if err != nil {
		log.Printf("Error: %v\n", err)
		exitFunc(exitcodes.ExitUsageError)
		return err
	}

	// Initialize workspace with config
	if err := initWorkspaceFunc(cfg); err != nil {
		log.Printf("Error: %v\n", err)
		exitFunc(exitcodes.ExitFilesystemError)
		return err
	}

	targets, err := resolveTargets(inputPath)
	if err != nil {
		log.Printf("Error: %v\n", err)
		exitFunc(exitcodes.ExitUsageError)
		return err
	}

	for i, target := range targets {
		logProgress(i+1, len(targets), target)
		if err := phaseRunner(target, cfg); err != nil {
			return err
		}
	}

	fmt.Printf("\nPhase %s complete.\n", phase)
	return nil
}

// runPhase0 runs only Phase 0 on a document
func runPhase0File(path string, cfg *config.Config) error {
	// Chunk document using config max_tokens
	chunks, err := chunk.ChunkDocument(path, cfg.Chunking.MaxTokens)
	if err != nil {
		log.Printf("Error: %v\n", err)
		exitFunc(exitcodes.ExitChunkingFailure)
		return err
	}

	// Create LLM client for Phase 0
	client := createLLMClient(cfg, "phase0")
	ctx := context.Background()

	// Use force flag from config
	forceReprocess := cfg.Workspace.Force

	// Process each chunk with Phase 0 only
	for i, chk := range chunks {
		fmt.Printf("Processing chunk %d/%d (%s)...\n", i+1, len(chunks), chk.ChunkID)

		// Check if Phase 0 already exists
		if !forceReprocess && workspace.ChunkExists(chk.ChunkID) {
			fmt.Printf("  Phase 0: skipped (exists)\n")
			continue
		}

		// Phase 0: Eligibility
		var meta *models.ChunkMetadata
		runErr := retryPhase(cfg.Retries, "phase0", func() error {
			result, err := phase0.RunPhase0(ctx, client, chk)
			if err != nil {
				return err
			}
			meta = result
			return nil
		})
		if runErr != nil {
			handlePhase0Error(runErr)
		}

		if err := workspace.WriteChunkMetadata(meta); err != nil {
			log.Printf("Write error: %v\n", err)
			exitFunc(exitcodes.ExitFilesystemError)
			return err
		}

		fmt.Printf("  Phase 0: eligible=%v, confidence=%d, reason=%s\n",
			meta.EligibleForExtraction, meta.Confidence, meta.Reason)
	}

	return nil
}

// runPhase1 runs only Phase 1 on a document
func runPhase1File(path string, cfg *config.Config) error {
	// Chunk document using config max_tokens
	chunks, err := chunk.ChunkDocument(path, cfg.Chunking.MaxTokens)
	if err != nil {
		log.Printf("Error: %v\n", err)
		exitFunc(exitcodes.ExitChunkingFailure)
		return err
	}

	// Create LLM client for Phase 1
	client := createLLMClient(cfg, "phase1")
	ctx := context.Background()

	// Use force flag from config
	forceReprocess := cfg.Workspace.Force

	for i, chk := range chunks {
		fmt.Printf("Processing chunk %d/%d (%s)...\n", i+1, len(chunks), chk.ChunkID)

		if !forceReprocess && workspace.ClaimsExist(chk.ChunkID) {
			fmt.Printf("  Phase 1: skipped (exists)\n")
			continue
		}

		var chunkMeta *models.ChunkMetadata
		if workspace.ChunkExists(chk.ChunkID) {
			chunkMeta, err = workspace.ReadChunkMetadata(chk.ChunkID)
			if err != nil {
				log.Printf("Error reading chunk metadata: %v\n", err)
				exitFunc(exitcodes.ExitFilesystemError)
				return err
			}
		}

		var claims []models.Claim
		runErr := retryPhase(cfg.Retries, "phase1", func() error {
			result, err := phase1.RunPhase1WithMetadata(ctx, client, chk, chunkMeta, contextwindow.Config{
				Enabled:   cfg.Context.Enabled,
				PreBytes:  cfg.Context.PreBytes,
				PostBytes: cfg.Context.PostBytes,
			})
			if err != nil {
				return err
			}
			claims = result
			return nil
		})
		if runErr != nil {
			handlePhase1Error(runErr)
		}

		if err := workspace.WriteClaims(chk.ChunkID, claims); err != nil {
			log.Printf("Write error: %v\n", err)
			exitFunc(exitcodes.ExitFilesystemError)
			return err
		}

		fmt.Printf("  Phase 1: extracted %d claims\n", len(claims))
	}

	return nil
}

func runPhase2File(path string, cfg *config.Config) error {
	// Chunk document using config max_tokens
	chunks, err := chunk.ChunkDocument(path, cfg.Chunking.MaxTokens)
	if err != nil {
		log.Printf("Error: %v\n", err)
		exitFunc(exitcodes.ExitChunkingFailure)
		return err
	}

	// Create LLM client for Phase 2
	client := createLLMClient(cfg, "phase2")
	ctx := context.Background()

	// Use force flag from config
	forceReprocess := cfg.Workspace.Force

	for i, chk := range chunks {
		fmt.Printf("Processing chunk %d/%d (%s)...\n", i+1, len(chunks), chk.ChunkID)

		if !forceReprocess && workspace.RelationsExist(chk.ChunkID) {
			fmt.Printf("  Phase 2: skipped (exists)\n")
			continue
		}

		claims, err := workspace.ReadClaims(chk.ChunkID)
		if err != nil {
			log.Printf("Error reading claims: %v\n", err)
			exitFunc(exitcodes.ExitFilesystemError)
			return err
		}

		if len(claims) == 0 {
			continue
		}

		if !forceReprocess && workspace.RelationsExist(chk.ChunkID) {
			fmt.Printf("  Phase 2: skipped (exists)\n")
			continue
		}

		var chunkMeta *models.ChunkMetadata
		if workspace.ChunkExists(chk.ChunkID) {
			chunkMeta, err = workspace.ReadChunkMetadata(chk.ChunkID)
			if err != nil {
				log.Printf("Error reading chunk metadata: %v\n", err)
				exitFunc(exitcodes.ExitFilesystemError)
				return err
			}
		}

		var relations []models.Relation
		runErr := retryPhase(cfg.Retries, "phase2", func() error {
			contextCfg := contextwindow.Config{
				Enabled:   cfg.Context.Enabled,
				PreBytes:  cfg.Context.PreBytes,
				PostBytes: cfg.Context.PostBytes,
			}
			result, err := phase2.RunPhase2(ctx, client, chk, claims, chunkMeta, contextCfg)
			if err != nil {
				return err
			}
			relations = result
			return nil
		})
		if runErr != nil {
			handlePhase2Error(runErr)
		}

		if err := workspace.WriteRelations(chk.ChunkID, relations); err != nil {
			log.Printf("Write error: %v\n", err)
			exitFunc(exitcodes.ExitFilesystemError)
			return err
		}

		fmt.Printf("  Phase 2: extracted %d relations\n", len(relations))

	}

	return nil
}

// runResume implements the resume command
func runResume(cmd *cobra.Command, args []string) error {
	// Resume is the same as runExtraction (resume logic is built-in)
	return runExtraction(cmd, args)
}
