package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/spf13/cobra"

	"npc_service/internal/lorectl/chunk"
	"npc_service/internal/lorectl/exitcodes"
	"npc_service/internal/lorectl/llm"
	"npc_service/internal/lorectl/models"
	"npc_service/internal/lorectl/phase0"
	"npc_service/internal/lorectl/phase1"
	"npc_service/internal/lorectl/phase2"
	"npc_service/internal/lorectl/resume"
	"npc_service/internal/lorectl/workspace"
)

var (
	llmBaseURL string
	llmModel   string
	llmAPIKey  string
	forceFlag  bool
	exitFunc   = os.Exit
)

func main() {
	if err := rootCmd.Execute(); err != nil {
		exitFunc(exitcodes.ExitUsageError)
		return
	}
}

var rootCmd = &cobra.Command{
	Use:   "lorectl",
	Short: "Lore Compiler - Extract structured data from worldbuilding text",
	Long:  `A deterministic, resumable extraction pipeline for converting unstructured worldbuilding text into structured semantic data.`,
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

func init() {
	// Global flags
	rootCmd.PersistentFlags().StringVar(&llmBaseURL, "llm-url", "http://localhost:11434", "LLM API base URL")
	rootCmd.PersistentFlags().StringVar(&llmModel, "llm-model", "llama3", "LLM model name")
	rootCmd.PersistentFlags().StringVar(&llmAPIKey, "llm-api-key", "", "LLM API key (optional)")
	rootCmd.PersistentFlags().BoolVar(&forceFlag, "force", false, "Force reprocessing of existing outputs")

	// Add subcommands
	rootCmd.AddCommand(chunkCmd)
	rootCmd.AddCommand(runCmd)
	rootCmd.AddCommand(resumeCmd)

	runCmd.AddCommand(runExtractionCmd)
	runCmd.AddCommand(runPhaseCmd)
}

// runChunk implements the chunk command
func runChunk(cmd *cobra.Command, args []string) error {
	path := args[0]

	// Initialize workspace
	if err := workspace.InitWorkspace(); err != nil {
		log.Printf("Error: %v\n", err)
		exitFunc(exitcodes.ExitFilesystemError)
	}

	// Chunk document
	chunks, err := chunk.ChunkDocument(path, models.DefaultChunkSize)
	if err != nil {
		log.Printf("Error: %v\n", err)
		exitFunc(exitcodes.ExitChunkingFailure)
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
	}

	fmt.Printf("Created %d chunks\n", len(chunks))
	return nil
}

// runExtraction implements the run extraction command
func runExtraction(cmd *cobra.Command, args []string) error {
	path := args[0]

	// Initialize workspace
	if err := workspace.InitWorkspace(); err != nil {
		log.Printf("Error: %v\n", err)
		exitFunc(exitcodes.ExitFilesystemError)
	}

	// Chunk document
	chunks, err := chunk.ChunkDocument(path, models.DefaultChunkSize)
	if err != nil {
		log.Printf("Error: %v\n", err)
		exitFunc(exitcodes.ExitChunkingFailure)
	}

	// Create LLM client
	client := llm.NewClient(llm.Config{
		BaseURL: llmBaseURL,
		Model:   llmModel,
		APIKey:  llmAPIKey,
		Timeout: 60 * time.Second,
	})

	ctx := context.Background()

	// Process each chunk
	for i, chk := range chunks {
		fmt.Printf("Processing chunk %d/%d (%s)...\n", i+1, len(chunks), chk.ChunkID)

		status, err := resume.CheckChunkStatus(chk.ChunkID)
		if err != nil {
			log.Printf("Resume check error: %v\n", err)
			exitFunc(exitcodes.ExitFilesystemError)
		}

		if forceFlag || status.ShouldRunPhase0() {
			meta, err := phase0.RunPhase0(ctx, client, chk)
			if err != nil {
				handlePhase0Error(err)
			}

			if err := workspace.WriteChunkMetadata(meta); err != nil {
				log.Printf("Write error: %v\n", err)
				exitFunc(exitcodes.ExitFilesystemError)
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

		if forceFlag || status.ShouldRunPhase1() {
			claims, err := phase1.RunPhase1(ctx, client, chk)
			if err != nil {
				handlePhase1Error(err)
			}

			if err := workspace.WriteClaims(chk.ChunkID, claims); err != nil {
				log.Printf("Write error: %v\n", err)
				exitFunc(exitcodes.ExitFilesystemError)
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

		if forceFlag || status.ShouldRunPhase2() {
			claims, err := workspace.ReadClaims(chk.ChunkID)
			if err != nil {
				log.Printf("Error reading claims: %v\n", err)
				exitFunc(exitcodes.ExitFilesystemError)
			}

			relations, err := phase2.RunPhase2(ctx, client, chk, claims)
			if err != nil {
				handlePhase2Error(err)
			}

			if err := workspace.WriteRelations(chk.ChunkID, relations); err != nil {
				log.Printf("Write error: %v\n", err)
				exitFunc(exitcodes.ExitFilesystemError)
			}

			fmt.Printf("  Phase 2: extracted %d relations\n", len(relations))
		} else {
			fmt.Printf("  Phase 2: skipped (exists)\n")
		}
	}

	fmt.Printf("\nPhase 0-1 complete. Phase 2 will be implemented in future milestones.\n")
	return nil
}

// runPhase implements the run phase command
func runPhase(cmd *cobra.Command, args []string) error {
	phase := args[0]
	path := args[1]

	switch phase {
	case "0":
		return runPhase0(path)
	case "1":
		return runPhase1(path)
	case "2":
		return runPhase2(path)
	default:
		fmt.Printf("Invalid phase: %s (must be 0, 1, or 2)\n", phase)
		exitFunc(exitcodes.ExitUsageError)
	}
	return nil
}

// runPhase0 runs only Phase 0 on a document
func runPhase0(path string) error {
	// Initialize workspace
	if err := workspace.InitWorkspace(); err != nil {
		log.Printf("Error: %v\n", err)
		exitFunc(exitcodes.ExitFilesystemError)
	}

	// Chunk document
	chunks, err := chunk.ChunkDocument(path, models.DefaultChunkSize)
	if err != nil {
		log.Printf("Error: %v\n", err)
		exitFunc(exitcodes.ExitChunkingFailure)
	}

	// Create LLM client
	client := llm.NewClient(llm.Config{
		BaseURL: llmBaseURL,
		Model:   llmModel,
		APIKey:  llmAPIKey,
		Timeout: 60 * time.Second,
	})

	ctx := context.Background()

	// Process each chunk with Phase 0 only
	for i, chk := range chunks {
		fmt.Printf("Processing chunk %d/%d (%s)...\n", i+1, len(chunks), chk.ChunkID)

		// Check if Phase 0 already exists
		if !forceFlag && workspace.ChunkExists(chk.ChunkID) {
			fmt.Printf("  Phase 0: skipped (exists)\n")
			continue
		}

		// Phase 0: Eligibility
		meta, err := phase0.RunPhase0(ctx, client, chk)
		if err != nil {
			handlePhase0Error(err)
		}

		if err := workspace.WriteChunkMetadata(meta); err != nil {
			log.Printf("Write error: %v\n", err)
			exitFunc(exitcodes.ExitFilesystemError)
		}

		fmt.Printf("  Phase 0: eligible=%v, confidence=%d, reason=%s\n",
			meta.EligibleForExtraction, meta.Confidence, meta.Reason)
	}

	fmt.Printf("\nPhase 0 complete.\n")
	return nil
}

// runPhase1 runs only Phase 1 on a document
func runPhase1(path string) error {
	if err := workspace.InitWorkspace(); err != nil {
		log.Printf("Error: %v\n", err)
		exitFunc(exitcodes.ExitFilesystemError)
	}

	chunks, err := chunk.ChunkDocument(path, models.DefaultChunkSize)
	if err != nil {
		log.Printf("Error: %v\n", err)
		exitFunc(exitcodes.ExitChunkingFailure)
	}

	client := llm.NewClient(llm.Config{
		BaseURL: llmBaseURL,
		Model:   llmModel,
		APIKey:  llmAPIKey,
		Timeout: 60 * time.Second,
	})

	ctx := context.Background()

	for i, chk := range chunks {
		fmt.Printf("Processing chunk %d/%d (%s)...\n", i+1, len(chunks), chk.ChunkID)

		if !forceFlag && workspace.ClaimsExist(chk.ChunkID) {
			fmt.Printf("  Phase 1: skipped (exists)\n")
			continue
		}

		claims, err := phase1.RunPhase1(ctx, client, chk)
		if err != nil {
			handlePhase1Error(err)
		}

		if err := workspace.WriteClaims(chk.ChunkID, claims); err != nil {
			log.Printf("Write error: %v\n", err)
			exitFunc(exitcodes.ExitFilesystemError)
		}

		fmt.Printf("  Phase 1: extracted %d claims\n", len(claims))
	}

	fmt.Printf("\nPhase 1 complete.\n")
	return nil
}

func runPhase2(path string) error {
	if err := workspace.InitWorkspace(); err != nil {
		log.Printf("Error: %v\n", err)
		exitFunc(exitcodes.ExitFilesystemError)
	}

	chunks, err := chunk.ChunkDocument(path, models.DefaultChunkSize)
	if err != nil {
		log.Printf("Error: %v\n", err)
		exitFunc(exitcodes.ExitChunkingFailure)
	}

	client := llm.NewClient(llm.Config{
		BaseURL: llmBaseURL,
		Model:   llmModel,
		APIKey:  llmAPIKey,
		Timeout: 60 * time.Second,
	})

	ctx := context.Background()

	for i, chk := range chunks {
		fmt.Printf("Processing chunk %d/%d (%s)...\n", i+1, len(chunks), chk.ChunkID)

		if !forceFlag && workspace.RelationsExist(chk.ChunkID) {
			fmt.Printf("  Phase 2: skipped (exists)\n")
			continue
		}

		claims, err := workspace.ReadClaims(chk.ChunkID)
		if err != nil {
			log.Printf("Error reading claims: %v\n", err)
			exitFunc(exitcodes.ExitFilesystemError)
		}

		if len(claims) == 0 {
			continue
		}

		if !forceFlag && workspace.RelationsExist(chk.ChunkID) {
			fmt.Printf("  Phase 2: skipped (exists)\n")
			continue
		}

		relations, err := phase2.RunPhase2(ctx, client, chk, claims)
		if err != nil {
			handlePhase2Error(err)
		}

		if err := workspace.WriteRelations(chk.ChunkID, relations); err != nil {
			log.Printf("Write error: %v\n", err)
			exitFunc(exitcodes.ExitFilesystemError)
		}

		fmt.Printf("  Phase 2: extracted %d relations\n", len(relations))

	}

	fmt.Printf("\nPhase 2 complete.\n")
	return nil
}

// runResume implements the resume command
func runResume(cmd *cobra.Command, args []string) error {
	// Resume is the same as runExtraction (resume logic is built-in)
	return runExtraction(cmd, args)
}