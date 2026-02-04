package config

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/go-viper/mapstructure/v2"
	"github.com/spf13/viper"
)

// Config represents the complete lorectl configuration
type Config struct {
	LLM             LLMConfig             `mapstructure:"llm"`
	Phases          PhasesConfig          `mapstructure:"phases"`
	Chunking        ChunkingConfig        `mapstructure:"chunking"`
	Workspace       WorkspaceConfig       `mapstructure:"workspace"`
	Retries         RetryConfig           `mapstructure:"retries" yaml:"retries"`
	RelationQuality RelationQualityConfig `mapstructure:"relation_quality"` // Phase 10.1
	Context         ContextConfig         `mapstructure:"context"`          // Phase 10.2

	// v2.2: New configuration sections
	Normalization NormalizationConfig `mapstructure:"normalization"` // v2.2: M1
	Embedding     EmbeddingConfig     `mapstructure:"embedding"`     // v2.2: M3
	Candidates    CandidatesConfig    `mapstructure:"candidates"`    // v2.2: M4
	Cache         CacheConfig         `mapstructure:"cache"`         // v2.2: M5
	Graph         GraphConfig         `mapstructure:"graph"`         // v2.2: M6
	Prompts       PromptsConfig       `mapstructure:"prompts"`       // v2.2: M5

	// Export configuration
	Export ExportSectionConfig `mapstructure:"export"`
}

// RetryConfig defines retry behavior for phases.
type RetryConfig struct {
	Enabled           bool    `mapstructure:"enabled" yaml:"enabled"`
	MaxAttempts       int     `mapstructure:"max_attempts" yaml:"max_attempts"`
	BackoffInitialMs  int     `mapstructure:"backoff_initial_ms" yaml:"backoff_initial_ms"`
	BackoffMultiplier float64 `mapstructure:"backoff_multiplier" yaml:"backoff_multiplier"`
}

// RelationQualityConfig defines RYR quality heuristic settings
// Phase 10.1
type RelationQualityConfig struct {
	Enabled               bool    `mapstructure:"enabled"`
	MinRelationYieldRatio float64 `mapstructure:"min_relation_yield_ratio"`
	LowYieldRetryAttempts int     `mapstructure:"low_yield_retry_attempts"`
	FallbackModel         string  `mapstructure:"fallback_model"`
	FallbackEnabled       bool    `mapstructure:"fallback_enabled"`
}

// ContextConfig defines context window extraction settings
// Phase 10.2
type ContextConfig struct {
	Enabled   bool `mapstructure:"enabled"`
	PreBytes  int  `mapstructure:"pre_bytes"`
	PostBytes int  `mapstructure:"post_bytes"`
}

// LLMConfig defines global LLM defaults
type LLMConfig struct {
	BaseURL     string        `mapstructure:"base_url"`
	APIKey      string        `mapstructure:"api_key"`
	Model       string        `mapstructure:"model"`
	Timeout     time.Duration `mapstructure:"timeout"`
	Temperature float64       `mapstructure:"temperature"`
	Seed        *int          `mapstructure:"seed"` // Pointer to distinguish unset from 0
}

// PhasesConfig defines per-phase LLM overrides
type PhasesConfig struct {
	Phase0 *LLMConfig `mapstructure:"phase0"`
	Phase1 *LLMConfig `mapstructure:"phase1"`
	Phase2 *LLMConfig `mapstructure:"phase2"`
}

// ChunkingConfig defines chunking parameters
type ChunkingConfig struct {
	MaxTokens int `mapstructure:"max_tokens"`
}

// WorkspaceConfig defines workspace behavior
type WorkspaceConfig struct {
	Path  string `mapstructure:"path"`
	Force bool   `mapstructure:"force"`
}

// NormalizationConfig defines v2.2 normalization settings
// v2.2: M1
type NormalizationConfig struct {
	// Mode is the normalization mode (currently only "v2.2" is supported)
	Mode string `mapstructure:"mode"`

	// CollapseSpaces enables whitespace folding (3+ newlines -> 2)
	CollapseSpaces bool `mapstructure:"collapse_spaces"`

	// PreserveCode enables code block sentinel preservation
	PreserveCode bool `mapstructure:"preserve_code"`

	// Version is the normalizer version string
	Version string `mapstructure:"version"`
}

// EmbeddingConfig defines embedding provider settings
// v2.2: M3
type EmbeddingConfig struct {
	// Provider is the embedding provider type: "ollama" or "openai"
	Provider string `mapstructure:"provider"`

	// ModelID is the embedding model identifier
	ModelID string `mapstructure:"model_id"`

	// BaseURL is the API base URL (e.g., "http://localhost:11434" for Ollama)
	BaseURL string `mapstructure:"base_url"`

	// APIKey is the API key (required for OpenAI, optional for Ollama)
	APIKey string `mapstructure:"api_key"`

	// Dimensions is the expected embedding vector dimensions
	Dimensions int `mapstructure:"dimensions"`

	// BatchSize is the number of texts to embed per batch request
	BatchSize int `mapstructure:"batch_size"`

	// CacheEnabled enables embedding caching
	CacheEnabled bool `mapstructure:"cache_enabled"`

	// CacheDir is the embedding cache directory (defaults to workspace/embeddings/)
	CacheDir string `mapstructure:"cache_dir"`

	// ExportIndex enables generation of embeddings.idx during loreengine export
	ExportIndex bool `mapstructure:"export_index"`

	// ExportModelVersion is an optional version string for exported index
	ExportModelVersion string `mapstructure:"export_model_version"`
}

// CandidatesConfig defines candidate pair generation settings
// v2.2: M4
type CandidatesConfig struct {
	// LocalityWindow is the ±N chunk window for locality bias
	LocalityWindow int `mapstructure:"locality_window"`

	// SimilarityThreshold is the minimum cosine similarity for semantic candidates
	SimilarityThreshold float64 `mapstructure:"similarity_threshold"`

	// TopK is the maximum number of neighbors to consider per claim
	TopK int `mapstructure:"top_k"`

	// MaxPairsPerDoc is the hard cap on candidate pairs per document
	MaxPairsPerDoc int `mapstructure:"max_pairs_per_doc"`

	// IncludeLocality enables locality-based candidate generation
	IncludeLocality bool `mapstructure:"include_locality"`

	// IncludeSemantic enables semantic kNN candidate generation
	IncludeSemantic bool `mapstructure:"include_semantic"`
}

// CacheConfig defines caching settings
// v2.2: M5
type CacheConfig struct {
	// LLMEnabled enables LLM response caching
	LLMEnabled bool `mapstructure:"llm_enabled"`

	// EmbeddingEnabled enables embedding caching (redundant with EmbeddingConfig.CacheEnabled)
	EmbeddingEnabled bool `mapstructure:"embedding_enabled"`

	// Dir is the cache directory (defaults to workspace/cache/)
	Dir string `mapstructure:"dir"`

	// TTLSeconds is the cache entry TTL in seconds (0 = no expiry)
	TTLSeconds int64 `mapstructure:"ttl_seconds"`
}

// GraphConfig defines graph assembly settings
// v2.2: M6
type GraphConfig struct {
	// DeduplicationEnabled enables claim deduplication
	DeduplicationEnabled bool `mapstructure:"deduplication_enabled"`

	// ClaimSimilarityThreshold is the token Jaccard threshold for claim deduplication
	ClaimSimilarityThreshold float64 `mapstructure:"claim_similarity_threshold"`

	// EvidenceSimilarityThreshold is the trigram Jaccard threshold for evidence deduplication
	EvidenceSimilarityThreshold float64 `mapstructure:"evidence_similarity_threshold"`

	// ConflictDetectionEnabled enables contradiction detection
	ConflictDetectionEnabled bool `mapstructure:"conflict_detection_enabled"`

	// ConflictEmbeddingSimilarity is the embedding similarity threshold for conflict detection
	ConflictEmbeddingSimilarity float64 `mapstructure:"conflict_embedding_similarity"`

	// RecomputeIDs regenerates claim/relation IDs using v2.2 algorithm
	RecomputeIDs bool `mapstructure:"recompute_ids"`
}

// PromptsConfig defines prompt version tracking
// v2.2: M5
type PromptsConfig struct {
	// ClaimVersion is the claim extraction prompt version
	ClaimVersion string `mapstructure:"claim_version"`

	// RelationVersion is the relation confirmation prompt version
	RelationVersion string `mapstructure:"relation_version"`
}

// ExportSectionConfig defines export settings for loreengine
type ExportSectionConfig struct {
	// Loreengine contains loreengine-specific export settings
	Loreengine LoreengineExportConfig `mapstructure:"loreengine"`
}

// LoreengineExportConfig defines loreengine export settings
type LoreengineExportConfig struct {
	// OutputDir is the default output directory for entity files
	OutputDir string `mapstructure:"output_dir"`

	// World is the default world value for exported entities
	World string `mapstructure:"world"`
}

// LoadConfig loads configuration from file with precedence: CLI > YAML > defaults
func LoadConfig(configPath string) (*Config, error) {
	v := viper.New()

	// Set defaults
	setDefaults(v)

	// Configure viper
	v.SetConfigType("yaml")

	// Determine config file path
	if configPath != "" {
		// Explicit config file provided via --config flag
		v.SetConfigFile(configPath)
		if err := v.ReadInConfig(); err != nil {
			return nil, fmt.Errorf("failed to read config file: %w", err)
		}
	} else {
		// Default lookup order: ./lorectl.yaml then $HOME/.config/lorectl/config.yaml
		configPath = findDefaultConfigFile()
		if configPath != "" {
			v.SetConfigFile(configPath)
			if err := v.ReadInConfig(); err != nil {
				return nil, fmt.Errorf("failed to read config file: %w", err)
			}
		}
	}

	// Unmarshal into struct (strict)
	var cfg Config
	decoderConfig := func(dc *mapstructure.DecoderConfig) {
		dc.ErrorUnused = true
		dc.TagName = "mapstructure"
		dc.DecodeHook = mapstructure.StringToTimeDurationHookFunc()
	}
	if err := v.UnmarshalExact(&cfg, decoderConfig); err != nil {
		return nil, fmt.Errorf("failed to unmarshal config: %w", err)
	}

	applyRetryDefaults(&cfg)

	// Validate config
	if err := validateConfig(&cfg); err != nil {
		return nil, fmt.Errorf("invalid configuration: %w", err)
	}

	return &cfg, nil
}

// findDefaultConfigFile searches for config files in default locations
func findDefaultConfigFile() string {
	// Try ./lorectl.yaml first
	if _, err := os.Stat("./lorectl.yaml"); err == nil {
		return "./lorectl.yaml"
	}

	// Try $HOME/.config/lorectl/config.yaml
	homeDir, err := os.UserHomeDir()
	if err == nil {
		configPath := filepath.Join(homeDir, ".config", "lorectl", "config.yaml")
		if _, err := os.Stat(configPath); err == nil {
			return configPath
		}
	}

	// No config file found
	return ""
}

// setDefaults sets built-in default values
func setDefaults(v *viper.Viper) {
	// LLM defaults
	v.SetDefault("llm.base_url", "http://localhost:11434")
	v.SetDefault("llm.api_key", "")
	v.SetDefault("llm.model", "llama3")
	v.SetDefault("llm.timeout", "60s")
	v.SetDefault("llm.temperature", 0.0)

	// Chunking defaults
	v.SetDefault("chunking.max_tokens", 3500)

	// Workspace defaults
	v.SetDefault("workspace.path", "./workspace")
	v.SetDefault("workspace.force", false)

	// Retry defaults
	v.SetDefault("retries.enabled", false)
	v.SetDefault("retries.max_attempts", 5)
	v.SetDefault("retries.backoff_initial_ms", 200)
	v.SetDefault("retries.backoff_multiplier", 1.5)

	// Phase 10.1: Relation quality defaults
	v.SetDefault("relation_quality.enabled", true)
	v.SetDefault("relation_quality.min_relation_yield_ratio", 0.10)
	v.SetDefault("relation_quality.low_yield_retry_attempts", 3)
	v.SetDefault("relation_quality.fallback_model", "")
	v.SetDefault("relation_quality.fallback_enabled", false)

	// Phase 10.2: Context window defaults
	v.SetDefault("context.enabled", true)
	v.SetDefault("context.pre_bytes", 80)
	v.SetDefault("context.post_bytes", 80)

	// v2.2 M1: Normalization defaults
	v.SetDefault("normalization.mode", "v2.2")
	v.SetDefault("normalization.collapse_spaces", true)
	v.SetDefault("normalization.preserve_code", true)
	v.SetDefault("normalization.version", "v2.2.0")

	// v2.2 M3: Embedding defaults
	v.SetDefault("embedding.provider", "ollama")
	v.SetDefault("embedding.model_id", "nomic-embed-text")
	v.SetDefault("embedding.base_url", "http://localhost:11434")
	v.SetDefault("embedding.api_key", "")
	v.SetDefault("embedding.dimensions", 768)
	v.SetDefault("embedding.batch_size", 32)
	v.SetDefault("embedding.cache_enabled", true)
	v.SetDefault("embedding.cache_dir", "")
	v.SetDefault("embedding.export_index", false)
	v.SetDefault("embedding.export_model_version", "v1.0")

	// v2.2 M4: Candidates defaults
	v.SetDefault("candidates.locality_window", 3)
	v.SetDefault("candidates.similarity_threshold", 0.75)
	v.SetDefault("candidates.top_k", 15)
	v.SetDefault("candidates.max_pairs_per_doc", 500)
	v.SetDefault("candidates.include_locality", true)
	v.SetDefault("candidates.include_semantic", true)

	// v2.2 M5: Cache defaults
	v.SetDefault("cache.llm_enabled", true)
	v.SetDefault("cache.embedding_enabled", true)
	v.SetDefault("cache.dir", "")
	v.SetDefault("cache.ttl_seconds", 0)

	// v2.2 M6: Graph defaults
	v.SetDefault("graph.deduplication_enabled", true)
	v.SetDefault("graph.claim_similarity_threshold", 0.92)
	v.SetDefault("graph.evidence_similarity_threshold", 0.85)
	v.SetDefault("graph.conflict_detection_enabled", true)
	v.SetDefault("graph.conflict_embedding_similarity", 0.85)
	v.SetDefault("graph.recompute_ids", true)

	// v2.2 M5: Prompts defaults
	v.SetDefault("prompts.claim_version", "v2.2.0")
	v.SetDefault("prompts.relation_version", "v2.2.0")

	// Export defaults
	v.SetDefault("export.loreengine.output_dir", "data/entities")
	v.SetDefault("export.loreengine.world", "default")
}

// applyRetryDefaults ensures retry defaults are set when missing.
func applyRetryDefaults(cfg *Config) {
	if cfg.Retries.MaxAttempts == 0 {
		cfg.Retries.MaxAttempts = 5
	}
	if cfg.Retries.BackoffInitialMs == 0 {
		cfg.Retries.BackoffInitialMs = 200
	}
	if cfg.Retries.BackoffMultiplier == 0 {
		cfg.Retries.BackoffMultiplier = 1.5
	}
}

// validateConfig validates the loaded configuration
func validateConfig(cfg *Config) error {
	// Validate LLM config
	if cfg.LLM.BaseURL == "" {
		return fmt.Errorf("llm.base_url cannot be empty")
	}
	if cfg.LLM.Model == "" {
		return fmt.Errorf("llm.model cannot be empty")
	}
	if cfg.LLM.Timeout <= 0 {
		return fmt.Errorf("llm.timeout must be positive")
	}
	if cfg.LLM.Temperature < 0 || cfg.LLM.Temperature > 2 {
		return fmt.Errorf("llm.temperature must be between 0 and 2")
	}

	// Validate chunking config
	if cfg.Chunking.MaxTokens <= 0 {
		return fmt.Errorf("chunking.max_tokens must be positive")
	}

	// Validate workspace config
	if cfg.Workspace.Path == "" {
		return fmt.Errorf("workspace.path cannot be empty")
	}

	// Validate retry config
	if cfg.Retries.MaxAttempts < 0 {
		return fmt.Errorf("retries.max_attempts must be non-negative")
	}
	if cfg.Retries.BackoffInitialMs < 0 {
		return fmt.Errorf("retries.backoff_initial_ms must be non-negative")
	}
	if cfg.Retries.BackoffMultiplier < 0 {
		return fmt.Errorf("retries.backoff_multiplier must be non-negative")
	}

	// Phase 10.1: Validate relation quality config
	if cfg.RelationQuality.MinRelationYieldRatio < 0 || cfg.RelationQuality.MinRelationYieldRatio > 1 {
		return fmt.Errorf("relation_quality.min_relation_yield_ratio must be between 0 and 1")
	}
	if cfg.RelationQuality.LowYieldRetryAttempts < 0 {
		return fmt.Errorf("relation_quality.low_yield_retry_attempts must be non-negative")
	}

	// Phase 10.2: Validate context config
	if cfg.Context.PreBytes < 0 {
		return fmt.Errorf("context.pre_bytes must be non-negative")
	}
	if cfg.Context.PostBytes < 0 {
		return fmt.Errorf("context.post_bytes must be non-negative")
	}

	// v2.2 M3: Validate embedding config
	if cfg.Embedding.Provider != "" && cfg.Embedding.Provider != "ollama" && cfg.Embedding.Provider != "openai" {
		return fmt.Errorf("embedding.provider must be 'ollama' or 'openai'")
	}
	if cfg.Embedding.Dimensions < 0 {
		return fmt.Errorf("embedding.dimensions must be non-negative")
	}
	if cfg.Embedding.BatchSize < 0 {
		return fmt.Errorf("embedding.batch_size must be non-negative")
	}

	// v2.2 M4: Validate candidates config
	if cfg.Candidates.LocalityWindow < 0 {
		return fmt.Errorf("candidates.locality_window must be non-negative")
	}
	if cfg.Candidates.SimilarityThreshold < 0 || cfg.Candidates.SimilarityThreshold > 1 {
		return fmt.Errorf("candidates.similarity_threshold must be between 0 and 1")
	}
	if cfg.Candidates.TopK < 0 {
		return fmt.Errorf("candidates.top_k must be non-negative")
	}
	if cfg.Candidates.MaxPairsPerDoc < 0 {
		return fmt.Errorf("candidates.max_pairs_per_doc must be non-negative")
	}

	// v2.2 M5: Validate cache config
	if cfg.Cache.TTLSeconds < 0 {
		return fmt.Errorf("cache.ttl_seconds must be non-negative")
	}

	// v2.2 M6: Validate graph config
	if cfg.Graph.ClaimSimilarityThreshold < 0 || cfg.Graph.ClaimSimilarityThreshold > 1 {
		return fmt.Errorf("graph.claim_similarity_threshold must be between 0 and 1")
	}
	if cfg.Graph.EvidenceSimilarityThreshold < 0 || cfg.Graph.EvidenceSimilarityThreshold > 1 {
		return fmt.Errorf("graph.evidence_similarity_threshold must be between 0 and 1")
	}
	if cfg.Graph.ConflictEmbeddingSimilarity < 0 || cfg.Graph.ConflictEmbeddingSimilarity > 1 {
		return fmt.Errorf("graph.conflict_embedding_similarity must be between 0 and 1")
	}

	// Validate phase overrides if present
	if cfg.Phases.Phase0 != nil {
		if err := validateLLMConfig(cfg.Phases.Phase0, "phases.phase0"); err != nil {
			return err
		}
	}
	if cfg.Phases.Phase1 != nil {
		if err := validateLLMConfig(cfg.Phases.Phase1, "phases.phase1"); err != nil {
			return err
		}
	}
	if cfg.Phases.Phase2 != nil {
		if err := validateLLMConfig(cfg.Phases.Phase2, "phases.phase2"); err != nil {
			return err
		}
	}

	return nil
}

// validateLLMConfig validates an LLM configuration block
func validateLLMConfig(cfg *LLMConfig, prefix string) error {
	if cfg.Timeout < 0 {
		return fmt.Errorf("%s.timeout must be positive when specified", prefix)
	}
	if cfg.Temperature < 0 || cfg.Temperature > 2 {
		return fmt.Errorf("%s.temperature must be between 0 and 2", prefix)
	}
	return nil
}

// GetEffectiveLLMConfig returns the effective LLM config for a specific phase
func (c *Config) GetEffectiveLLMConfig(phase string) LLMConfig {
	base := c.LLM

	var override *LLMConfig
	switch phase {
	case "phase0":
		override = c.Phases.Phase0
	case "phase1":
		override = c.Phases.Phase1
	case "phase2":
		override = c.Phases.Phase2
	}

	if override == nil {
		return base
	}

	// Merge override with base
	result := base
	if override.BaseURL != "" {
		result.BaseURL = override.BaseURL
	}
	if override.APIKey != "" {
		result.APIKey = override.APIKey
	}
	if override.Model != "" {
		result.Model = override.Model
	}
	if override.Timeout != 0 {
		result.Timeout = override.Timeout
	}
	if override.Temperature != 0 {
		result.Temperature = override.Temperature
	}
	if override.Seed != nil {
		result.Seed = override.Seed
	}

	return result
}

// ComputeHash computes a hash of the effective configuration for deterministic reprocessing
func (c *Config) ComputeHash() string {
	// Create a deterministic string representation of the config
	seedStr := "nil"
	if c.LLM.Seed != nil {
		seedStr = fmt.Sprintf("%d", *c.LLM.Seed)
	}
	data := fmt.Sprintf("llm:%s:%s:%s:%s:%0.3f:%s|chunking:%d|workspace:%s:%t|context:%t:%d:%d",
		c.LLM.BaseURL, c.LLM.APIKey, c.LLM.Model, c.LLM.Timeout, c.LLM.Temperature, seedStr,
		c.Chunking.MaxTokens,
		c.Workspace.Path, c.Workspace.Force,
		c.Context.Enabled, c.Context.PreBytes, c.Context.PostBytes)

	// Add phase overrides if present
	if c.Phases.Phase0 != nil {
		data += fmt.Sprintf("|phase0:%s:%s:%s:%s:%0.3f",
			c.Phases.Phase0.BaseURL, c.Phases.Phase0.APIKey,
			c.Phases.Phase0.Model, c.Phases.Phase0.Timeout, c.Phases.Phase0.Temperature)
	}
	if c.Phases.Phase1 != nil {
		data += fmt.Sprintf("|phase1:%s:%s:%s:%s:%0.3f",
			c.Phases.Phase1.BaseURL, c.Phases.Phase1.APIKey,
			c.Phases.Phase1.Model, c.Phases.Phase1.Timeout, c.Phases.Phase1.Temperature)
	}
	if c.Phases.Phase2 != nil {
		data += fmt.Sprintf("|phase2:%s:%s:%s:%s:%0.3f",
			c.Phases.Phase2.BaseURL, c.Phases.Phase2.APIKey,
			c.Phases.Phase2.Model, c.Phases.Phase2.Timeout, c.Phases.Phase2.Temperature)
	}

	// v2.2: Add new config sections to hash
	data += fmt.Sprintf("|normalization:%s:%t:%t:%s",
		c.Normalization.Mode, c.Normalization.CollapseSpaces,
		c.Normalization.PreserveCode, c.Normalization.Version)

	data += fmt.Sprintf("|embedding:%s:%s:%s:%d:%d:%t",
		c.Embedding.Provider, c.Embedding.ModelID, c.Embedding.BaseURL,
		c.Embedding.Dimensions, c.Embedding.BatchSize, c.Embedding.CacheEnabled)

	data += fmt.Sprintf("|candidates:%d:%0.3f:%d:%d:%t:%t",
		c.Candidates.LocalityWindow, c.Candidates.SimilarityThreshold,
		c.Candidates.TopK, c.Candidates.MaxPairsPerDoc,
		c.Candidates.IncludeLocality, c.Candidates.IncludeSemantic)

	data += fmt.Sprintf("|cache:%t:%t:%d",
		c.Cache.LLMEnabled, c.Cache.EmbeddingEnabled, c.Cache.TTLSeconds)

	data += fmt.Sprintf("|graph:%t:%0.3f:%0.3f:%t:%0.3f:%t",
		c.Graph.DeduplicationEnabled, c.Graph.ClaimSimilarityThreshold,
		c.Graph.EvidenceSimilarityThreshold, c.Graph.ConflictDetectionEnabled,
		c.Graph.ConflictEmbeddingSimilarity, c.Graph.RecomputeIDs)

	data += fmt.Sprintf("|prompts:%s:%s",
		c.Prompts.ClaimVersion, c.Prompts.RelationVersion)

	hash := sha256.Sum256([]byte(data))
	return hex.EncodeToString(hash[:])
}

// MergeWithCLI merges configuration with CLI flag values
func (c *Config) MergeWithCLI(llmBaseURL, llmModel, llmAPIKey string, force bool, workspacePath string) {
	// CLI flags override config values (highest precedence)
	if llmBaseURL != "" {
		c.LLM.BaseURL = llmBaseURL
	}
	if llmModel != "" {
		c.LLM.Model = llmModel
	}
	if llmAPIKey != "" {
		c.LLM.APIKey = llmAPIKey
	}
	if force {
		c.Workspace.Force = force
	}
	if workspacePath != "" {
		c.Workspace.Path = workspacePath
	}
}

// GetCacheDir returns the effective cache directory, defaulting to workspace/cache/
func (c *Config) GetCacheDir() string {
	if c.Cache.Dir != "" {
		return c.Cache.Dir
	}
	return filepath.Join(c.Workspace.Path, "cache")
}

// GetEmbeddingCacheDir returns the effective embedding cache directory
func (c *Config) GetEmbeddingCacheDir() string {
	if c.Embedding.CacheDir != "" {
		return c.Embedding.CacheDir
	}
	return filepath.Join(c.Workspace.Path, "embeddings")
}

// GetLLMCacheDir returns the LLM response cache directory
func (c *Config) GetLLMCacheDir() string {
	return filepath.Join(c.GetCacheDir(), "llm")
}

// ToCandidatesConfig converts to the candidates package config type.
func (c *Config) ToCandidatesConfig() CandidatesPackageConfig {
	return CandidatesPackageConfig{
		LocalityChunkWindow: c.Candidates.LocalityWindow,
		SimilarityThreshold: float32(c.Candidates.SimilarityThreshold),
		TopK:                c.Candidates.TopK,
		MaxPairsPerDoc:      c.Candidates.MaxPairsPerDoc,
		IncludeLocality:     c.Candidates.IncludeLocality,
		IncludeSemantic:     c.Candidates.IncludeSemantic,
	}
}

// CandidatesPackageConfig matches the candidates.Config struct.
// This avoids circular imports while providing type-safe conversion.
type CandidatesPackageConfig struct {
	LocalityChunkWindow int
	SimilarityThreshold float32
	TopK                int
	MaxPairsPerDoc      int
	IncludeLocality     bool
	IncludeSemantic     bool
}

// ToGraphAssemblyConfig converts to the graph package AssemblyConfig type.
func (c *Config) ToGraphAssemblyConfig() GraphAssemblyConfig {
	return GraphAssemblyConfig{
		DeduplicationEnabled:        c.Graph.DeduplicationEnabled,
		ClaimSimilarityThreshold:    c.Graph.ClaimSimilarityThreshold,
		EvidenceSimilarityThreshold: c.Graph.EvidenceSimilarityThreshold,
		ConflictDetectionEnabled:    c.Graph.ConflictDetectionEnabled,
		ConflictEmbeddingSimilarity: float32(c.Graph.ConflictEmbeddingSimilarity),
		RecomputeIDs:                c.Graph.RecomputeIDs,
	}
}

// GraphAssemblyConfig matches the graph.AssemblyConfig struct.
type GraphAssemblyConfig struct {
	DeduplicationEnabled        bool
	ClaimSimilarityThreshold    float64
	EvidenceSimilarityThreshold float64
	ConflictDetectionEnabled    bool
	ConflictEmbeddingSimilarity float32
	RecomputeIDs                bool
}

// ToEmbeddingConfig converts to the embedding package config type.
func (c *Config) ToEmbeddingConfig() EmbeddingPackageConfig {
	return EmbeddingPackageConfig{
		Provider:     c.Embedding.Provider,
		ModelID:      c.Embedding.ModelID,
		BaseURL:      c.Embedding.BaseURL,
		APIKey:       c.Embedding.APIKey,
		Dimensions:   c.Embedding.Dimensions,
		BatchSize:    c.Embedding.BatchSize,
		CacheEnabled: c.Embedding.CacheEnabled,
		CacheDir:     c.GetEmbeddingCacheDir(),
	}
}

// EmbeddingPackageConfig matches the embedding.Config struct.
type EmbeddingPackageConfig struct {
	Provider     string
	ModelID      string
	BaseURL      string
	APIKey       string
	Dimensions   int
	BatchSize    int
	CacheEnabled bool
	CacheDir     string
}

// ToCacheVersions returns the version info needed for LLM cache validation.
func (c *Config) ToCacheVersions() CacheVersions {
	return CacheVersions{
		ModelID:           c.LLM.Model,
		PromptVersion:     c.Prompts.ClaimVersion,
		NormalizerVersion: c.Normalization.Version,
		ChunkerVersion:    "v1.0.0", // TODO: Add chunker version to config
	}
}

// CacheVersions matches the cache.Versions struct.
type CacheVersions struct {
	ModelID           string
	PromptVersion     string
	NormalizerVersion string
	ChunkerVersion    string
}
