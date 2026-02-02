package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLoadConfig_Defaults(t *testing.T) {
	// Test loading with no config file (should use defaults)
	cfg, err := LoadConfig("")
	if err != nil {
		t.Fatalf("LoadConfig failed: %v", err)
	}

	// Verify defaults
	if cfg.LLM.BaseURL == "" {
		t.Errorf("Expected default base_url, got %s", cfg.LLM.BaseURL)
	}
	if cfg.LLM.Model == "" {
		t.Errorf("Expected default model, got %s", cfg.LLM.Model)
	}
	if cfg.LLM.Timeout <= 0 {
		t.Errorf("Expected positive timeout, got %v", cfg.LLM.Timeout)
	}
	if cfg.Chunking.MaxTokens != 3500 {
		t.Errorf("Expected default max_tokens, got %d", cfg.Chunking.MaxTokens)
	}
	if cfg.LLM.Temperature != 0 {
		t.Errorf("Expected default temperature 0, got %v", cfg.LLM.Temperature)
	}
	if cfg.Workspace.Path != "./workspace" {
		t.Errorf("Expected default workspace path, got %s", cfg.Workspace.Path)
	}
	if cfg.Workspace.Force != false {
		t.Errorf("Expected default force false, got %t", cfg.Workspace.Force)
	}
	if cfg.Retries.MaxAttempts != 5 {
		t.Errorf("Expected default retries max_attempts 5, got %d", cfg.Retries.MaxAttempts)
	}
	if cfg.Retries.BackoffInitialMs != 200 {
		t.Errorf("Expected default retries backoff_initial_ms 200, got %d", cfg.Retries.BackoffInitialMs)
	}
	if cfg.Retries.BackoffMultiplier != 1.5 {
		t.Errorf("Expected default retries backoff_multiplier 1.5, got %v", cfg.Retries.BackoffMultiplier)
	}
}

func TestLoadConfig_YAML(t *testing.T) {
	// Create temporary config file
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "test.yaml")

	configContent := `llm:
  base_url: "http://test:8080"
  model: "test-model"
  api_key: "test-key"
  timeout: "30s"
  temperature: 0.2

phases:
  phase0:
    model: "phase0-model"
    timeout: "45s"
    temperature: 0.1
  phase1:
    model: "phase1-model"

chunking:
  max_tokens: 2000

workspace:
  path: "/tmp/test-workspace"
  force: true

retries:
  enabled: true
  max_attempts: 3
  backoff_initial_ms: 150
  backoff_multiplier: 2
`

	if err := os.WriteFile(configPath, []byte(configContent), 0644); err != nil {
		t.Fatalf("Failed to write config file: %v", err)
	}

	cfg, err := LoadConfig(configPath)
	if err != nil {
		t.Fatalf("LoadConfig failed: %v", err)
	}

	// Verify YAML values override defaults
	if cfg.LLM.BaseURL != "http://test:8080" {
		t.Errorf("Expected YAML base_url, got %s", cfg.LLM.BaseURL)
	}
	if cfg.LLM.Model != "test-model" {
		t.Errorf("Expected YAML model, got %s", cfg.LLM.Model)
	}
	if cfg.LLM.APIKey != "test-key" {
		t.Errorf("Expected YAML api_key, got %s", cfg.LLM.APIKey)
	}
	if cfg.LLM.Timeout != 30*time.Second {
		t.Errorf("Expected YAML timeout, got %v", cfg.LLM.Timeout)
	}
	if cfg.LLM.Temperature != 0.2 {
		t.Errorf("Expected YAML temperature 0.2, got %v", cfg.LLM.Temperature)
	}
	if cfg.LLM.Temperature != 0.2 {
		t.Errorf("Expected YAML temperature 0.2, got %v", cfg.LLM.Temperature)
	}
	if cfg.Chunking.MaxTokens != 2000 {
		t.Errorf("Expected YAML max_tokens, got %d", cfg.Chunking.MaxTokens)
	}
	if cfg.Workspace.Path != "/tmp/test-workspace" {
		t.Errorf("Expected YAML workspace path, got %s", cfg.Workspace.Path)
	}
	if cfg.Workspace.Force != true {
		t.Errorf("Expected YAML force true, got %t", cfg.Workspace.Force)
	}
	if cfg.Retries.Enabled != true {
		t.Errorf("Expected YAML retries enabled true, got %t", cfg.Retries.Enabled)
	}
	if cfg.Retries.MaxAttempts != 3 {
		t.Errorf("Expected YAML retries max_attempts 3, got %d", cfg.Retries.MaxAttempts)
	}
	if cfg.Retries.BackoffInitialMs != 150 {
		t.Errorf("Expected YAML retries backoff_initial_ms 150, got %d", cfg.Retries.BackoffInitialMs)
	}
	if cfg.Retries.BackoffMultiplier != 2 {
		t.Errorf("Expected YAML retries backoff_multiplier 2, got %v", cfg.Retries.BackoffMultiplier)
	}

	// Verify phase overrides
	if cfg.Phases.Phase0 == nil {
		t.Fatal("Expected phase0 config")
	}
	if cfg.Phases.Phase0.Model != "phase0-model" {
		t.Errorf("Expected phase0 model, got %s", cfg.Phases.Phase0.Model)
	}
	if cfg.Phases.Phase0.Timeout != 45*time.Second {
		t.Errorf("Expected phase0 timeout, got %v", cfg.Phases.Phase0.Timeout)
	}
	if cfg.Phases.Phase0.Temperature != 0.1 {
		t.Errorf("Expected phase0 temperature 0.1, got %v", cfg.Phases.Phase0.Temperature)
	}

	if cfg.Phases.Phase1 == nil {
		t.Fatal("Expected phase1 config")
	}
	if cfg.Phases.Phase1.Model != "phase1-model" {
		t.Errorf("Expected phase1 model, got %s", cfg.Phases.Phase1.Model)
	}
	if cfg.Phases.Phase1.Temperature != 0 {
		t.Errorf("Expected phase1 temperature default 0, got %v", cfg.Phases.Phase1.Temperature)
	}

	if cfg.Phases.Phase2 != nil {
		t.Error("Expected phase2 config to be nil")
	}
}

func TestLoadConfig_InvalidYAML(t *testing.T) {
	// Create temporary config file with invalid YAML
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "invalid.yaml")

	invalidContent := `llm:
  base_url: "http://test:8080"
  invalid_field: "should cause error"
  timeout: "invalid-duration"
  temperature: 0.1
`

	if err := os.WriteFile(configPath, []byte(invalidContent), 0644); err != nil {
		t.Fatalf("Failed to write config file: %v", err)
	}

	_, err := LoadConfig(configPath)
	if err == nil {
		t.Fatal("Expected error for invalid YAML, got nil")
	}
}

func TestLoadConfig_MissingFile(t *testing.T) {
	// Test with explicit non-existent file
	_, err := LoadConfig("/nonexistent/config.yaml")
	if err == nil {
		t.Fatal("Expected error for missing config file, got nil")
	}
}

func TestGetEffectiveLLMConfig(t *testing.T) {
	cfg := &Config{
		LLM: LLMConfig{
			BaseURL: "http://base:8080",
			Model:   "base-model",
			APIKey:  "base-key",
			Timeout: 60 * time.Second,
		},
		Phases: PhasesConfig{
			Phase0: &LLMConfig{
				Model:       "phase0-model",
				Timeout:     45 * time.Second,
				Temperature: 0.2,
			},

			Phase1: &LLMConfig{
				BaseURL: "http://phase1:8080",
				APIKey:  "phase1-key",
			},
		},
	}

	// Test phase0 - partial override
	phase0Config := cfg.GetEffectiveLLMConfig("phase0")
	if phase0Config.BaseURL != "http://base:8080" {
		t.Errorf("Expected inherited base_url, got %s", phase0Config.BaseURL)
	}
	if phase0Config.Model != "phase0-model" {
		t.Errorf("Expected overridden model, got %s", phase0Config.Model)
	}
	if phase0Config.APIKey != "base-key" {
		t.Errorf("Expected inherited api_key, got %s", phase0Config.APIKey)
	}
	if phase0Config.Timeout != 45*time.Second {
		t.Errorf("Expected overridden timeout, got %v", phase0Config.Timeout)
	}
	if phase0Config.Temperature != 0.2 {
		t.Errorf("Expected overridden temperature, got %v", phase0Config.Temperature)
	}

	// Test phase1 - different overrides
	phase1Config := cfg.GetEffectiveLLMConfig("phase1")
	if phase1Config.BaseURL != "http://phase1:8080" {
		t.Errorf("Expected overridden base_url, got %s", phase1Config.BaseURL)
	}
	if phase1Config.Model != "base-model" {
		t.Errorf("Expected inherited model, got %s", phase1Config.Model)
	}
	if phase1Config.APIKey != "phase1-key" {
		t.Errorf("Expected overridden api_key, got %s", phase1Config.APIKey)
	}
	if phase1Config.Timeout != 60*time.Second {
		t.Errorf("Expected inherited timeout, got %v", phase1Config.Timeout)
	}

	// Test phase2 - no override (should return base)
	phase2Config := cfg.GetEffectiveLLMConfig("phase2")
	if phase2Config != cfg.LLM {
		t.Error("Expected phase2 config to equal base config")
	}
}

func TestComputeHash(t *testing.T) {
	cfg1 := &Config{
		LLM: LLMConfig{
			BaseURL:     "http://test:8080",
			Model:       "test-model",
			Timeout:     60 * time.Second,
			Temperature: 0.3,
		},
		Chunking: ChunkingConfig{
			MaxTokens: 3500,
		},
		Workspace: WorkspaceConfig{
			Path:  "./workspace",
			Force: false,
		},
		Retries: RetryConfig{
			Enabled:           true,
			MaxAttempts:       5,
			BackoffInitialMs:  200,
			BackoffMultiplier: 1.5,
		},
	}

	cfg2 := &Config{
		LLM: LLMConfig{
			BaseURL:     "http://test:8080",
			Model:       "test-model",
			Timeout:     60 * time.Second,
			Temperature: 0.3,
		},
		Chunking: ChunkingConfig{
			MaxTokens: 3500,
		},
		Workspace: WorkspaceConfig{
			Path:  "./workspace",
			Force: false,
		},
		Retries: RetryConfig{
			Enabled:           true,
			MaxAttempts:       5,
			BackoffInitialMs:  200,
			BackoffMultiplier: 1.5,
		},
	}

	cfg3 := &Config{
		LLM: LLMConfig{
			BaseURL:     "http://test:8080",
			Model:       "test-model",
			Timeout:     60 * time.Second,
			Temperature: 0.5,
		},

		Chunking: ChunkingConfig{
			MaxTokens: 3500,
		},
		Workspace: WorkspaceConfig{
			Path:  "./workspace",
			Force: false,
		},
		Retries: RetryConfig{
			Enabled:           true,
			MaxAttempts:       5,
			BackoffInitialMs:  200,
			BackoffMultiplier: 1.5,
		},
	}

	hash1 := cfg1.ComputeHash()
	hash2 := cfg2.ComputeHash()
	hash3 := cfg3.ComputeHash()

	// Same configs should produce same hash
	if hash1 != hash2 {
		t.Error("Expected identical configs to produce same hash")
	}

	// Different configs should produce different hash
	if hash1 == hash3 {
		t.Error("Expected different configs to produce different hash")
	}

	if hash1 != hash2 {
		t.Error("Expected identical configs to produce same hash")
	}

	// Hash should be hex string
	if len(hash1) != 64 { // SHA256 produces 64 hex chars
		t.Errorf("Expected 64-char hash, got %d chars", len(hash1))
	}
}

func TestMergeWithCLI(t *testing.T) {
	cfg := &Config{
		LLM: LLMConfig{
			BaseURL:     "http://config:8080",
			Model:       "config-model",
			APIKey:      "config-key",
			Temperature: 0.4,
		},
		Workspace: WorkspaceConfig{
			Path:  "./config-workspace",
			Force: false,
		},
		Retries: RetryConfig{
			Enabled:           true,
			MaxAttempts:       4,
			BackoffInitialMs:  300,
			BackoffMultiplier: 2,
		},
	}

	// Merge with CLI values
	cfg.MergeWithCLI("http://cli:8080", "cli-model", "cli-key", true, "./cli-workspace")

	// CLI values should override config values
	if cfg.LLM.BaseURL != "http://cli:8080" {
		t.Errorf("Expected CLI base_url to override, got %s", cfg.LLM.BaseURL)
	}
	if cfg.LLM.Model != "cli-model" {
		t.Errorf("Expected CLI model to override, got %s", cfg.LLM.Model)
	}
	if cfg.LLM.APIKey != "cli-key" {
		t.Errorf("Expected CLI api_key to override, got %s", cfg.LLM.APIKey)
	}
	if cfg.LLM.Temperature != 0.4 {
		t.Errorf("Expected CLI temperature to leave config value, got %v", cfg.LLM.Temperature)
	}
	if cfg.Workspace.Force != true {
		t.Errorf("Expected CLI force to override, got %t", cfg.Workspace.Force)
	}
	if cfg.Workspace.Path != "./cli-workspace" {
		t.Errorf("Expected CLI workspace path to override, got %s", cfg.Workspace.Path)
	}
	if cfg.Retries.MaxAttempts != 4 {
		t.Errorf("Expected retries max_attempts 4, got %d", cfg.Retries.MaxAttempts)
	}
	if cfg.Retries.BackoffInitialMs != 300 {
		t.Errorf("Expected retries backoff_initial_ms 300, got %d", cfg.Retries.BackoffInitialMs)
	}
	if cfg.Retries.BackoffMultiplier != 2 {
		t.Errorf("Expected retries backoff_multiplier 2, got %v", cfg.Retries.BackoffMultiplier)
	}
}

func TestMergeWithCLI_EmptyValues(t *testing.T) {
	cfg := &Config{
		LLM: LLMConfig{
			BaseURL:     "http://config:8080",
			Model:       "config-model",
			APIKey:      "config-key",
			Temperature: 0.4,
		},
		Workspace: WorkspaceConfig{
			Path:  "./config-workspace",
			Force: false,
		},
		Retries: RetryConfig{
			Enabled:           true,
			MaxAttempts:       4,
			BackoffInitialMs:  300,
			BackoffMultiplier: 2,
		},
	}

	// Merge with empty CLI values (should not override)
	cfg.MergeWithCLI("", "", "", false, "")

	// Config values should remain unchanged
	if cfg.LLM.BaseURL != "http://config:8080" {
		t.Errorf("Expected config base_url to remain, got %s", cfg.LLM.BaseURL)
	}
	if cfg.LLM.Model != "config-model" {
		t.Errorf("Expected config model to remain, got %s", cfg.LLM.Model)
	}
	if cfg.LLM.APIKey != "config-key" {
		t.Errorf("Expected config api_key to remain, got %s", cfg.LLM.APIKey)
	}
	if cfg.LLM.Temperature != 0.4 {
		t.Errorf("Expected config temperature to remain, got %v", cfg.LLM.Temperature)
	}
	if cfg.Workspace.Force != false {
		t.Errorf("Expected config force to remain, got %t", cfg.Workspace.Force)
	}
	if cfg.Workspace.Path != "./config-workspace" {
		t.Errorf("Expected config workspace path to remain, got %s", cfg.Workspace.Path)
	}
	if cfg.Retries.MaxAttempts != 4 {
		t.Errorf("Expected retries max_attempts 4, got %d", cfg.Retries.MaxAttempts)
	}
	if cfg.Retries.BackoffInitialMs != 300 {
		t.Errorf("Expected retries backoff_initial_ms 300, got %d", cfg.Retries.BackoffInitialMs)
	}
	if cfg.Retries.BackoffMultiplier != 2 {
		t.Errorf("Expected retries backoff_multiplier 2, got %v", cfg.Retries.BackoffMultiplier)
	}
}

func TestComputeHash_ContextChange(t *testing.T) {
	cfg1 := &Config{
		LLM: LLMConfig{
			BaseURL:     "http://test:8080",
			Model:       "test-model",
			Timeout:     60 * time.Second,
			Temperature: 0.3,
		},
		Chunking: ChunkingConfig{
			MaxTokens: 3500,
		},
		Workspace: WorkspaceConfig{
			Path:  "./workspace",
			Force: false,
		},
		Context: ContextConfig{
			Enabled:   true,
			PreBytes:  80,
			PostBytes: 80,
		},
	}

	cfg2 := &Config{
		LLM: LLMConfig{
			BaseURL:     "http://test:8080",
			Model:       "test-model",
			Timeout:     60 * time.Second,
			Temperature: 0.3,
		},
		Chunking: ChunkingConfig{
			MaxTokens: 3500,
		},
		Workspace: WorkspaceConfig{
			Path:  "./workspace",
			Force: false,
		},
		Context: ContextConfig{
			Enabled:   true,
			PreBytes:  120,
			PostBytes: 80,
		},
	}

	if cfg1.ComputeHash() == cfg2.ComputeHash() {
		t.Error("expected context configuration to affect config hash")
	}
}

func TestValidateConfig(t *testing.T) {
	// Valid config
	validCfg := &Config{
		LLM: LLMConfig{
			BaseURL:     "http://test:8080",
			Model:       "test-model",
			Timeout:     60 * time.Second,
			Temperature: 0.3,
		},
		Chunking: ChunkingConfig{
			MaxTokens: 3500,
		},
		Workspace: WorkspaceConfig{
			Path: "./workspace",
		},
		Retries: RetryConfig{
			Enabled:           true,
			MaxAttempts:       5,
			BackoffInitialMs:  200,
			BackoffMultiplier: 1.5,
		},
	}

	if err := validateConfig(validCfg); err != nil {
		t.Errorf("Expected valid config to pass validation, got: %v", err)
	}

	// Invalid configs
	testCases := []struct {
		name   string
		modify func(*Config)
	}{
		{
			name: "empty base_url",
			modify: func(c *Config) {
				c.LLM.BaseURL = ""
			},
		},
		{
			name: "empty model",
			modify: func(c *Config) {
				c.LLM.Model = ""
			},
		},
		{
			name: "zero timeout",
			modify: func(c *Config) {
				c.LLM.Timeout = 0
			},
		},
		{
			name: "negative timeout",
			modify: func(c *Config) {
				c.LLM.Timeout = -1 * time.Second
			},
		},
		{
			name: "temperature out of range",
			modify: func(c *Config) {
				c.LLM.Temperature = 3
			},
		},
		{
			name: "zero max_tokens",
			modify: func(c *Config) {
				c.Chunking.MaxTokens = 0
			},
		},
		{
			name: "negative retries max_attempts",
			modify: func(c *Config) {
				c.Retries.MaxAttempts = -1
			},
		},
		{
			name: "negative retries backoff_initial_ms",
			modify: func(c *Config) {
				c.Retries.BackoffInitialMs = -1
			},
		},
		{
			name: "negative retries backoff_multiplier",
			modify: func(c *Config) {
				c.Retries.BackoffMultiplier = -1
			},
		},
		{
			name: "negative max_tokens",
			modify: func(c *Config) {
				c.Chunking.MaxTokens = -1
			},
		},
		{
			name: "empty workspace path",
			modify: func(c *Config) {
				c.Workspace.Path = ""
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := *validCfg // Copy
			tc.modify(&cfg)

			if err := validateConfig(&cfg); err == nil {
				t.Errorf("Expected validation error for %s, got nil", tc.name)
			}
		})
	}
}

// v2.2 Config Tests

func TestLoadConfig_V22Defaults(t *testing.T) {
	cfg, err := LoadConfig("")
	if err != nil {
		t.Fatalf("LoadConfig failed: %v", err)
	}

	// Verify v2.2 M1: Normalization defaults
	if cfg.Normalization.Mode != "v2.2" {
		t.Errorf("Expected normalization mode v2.2, got %s", cfg.Normalization.Mode)
	}
	if !cfg.Normalization.CollapseSpaces {
		t.Error("Expected collapse_spaces true by default")
	}
	if !cfg.Normalization.PreserveCode {
		t.Error("Expected preserve_code true by default")
	}
	if cfg.Normalization.Version != "v2.2.0" {
		t.Errorf("Expected normalizer version v2.2.0, got %s", cfg.Normalization.Version)
	}

	// Verify v2.2 M3: Embedding defaults
	if cfg.Embedding.Provider != "ollama" {
		t.Errorf("Expected embedding provider ollama, got %s", cfg.Embedding.Provider)
	}
	if cfg.Embedding.ModelID != "nomic-embed-text" {
		t.Errorf("Expected embedding model nomic-embed-text, got %s", cfg.Embedding.ModelID)
	}
	if cfg.Embedding.Dimensions != 768 {
		t.Errorf("Expected embedding dimensions 768, got %d", cfg.Embedding.Dimensions)
	}
	if cfg.Embedding.BatchSize != 32 {
		t.Errorf("Expected embedding batch size 32, got %d", cfg.Embedding.BatchSize)
	}
	if !cfg.Embedding.CacheEnabled {
		t.Error("Expected embedding cache_enabled true by default")
	}

	// Verify v2.2 M4: Candidates defaults
	if cfg.Candidates.LocalityWindow != 3 {
		t.Errorf("Expected locality_window 3, got %d", cfg.Candidates.LocalityWindow)
	}
	if cfg.Candidates.SimilarityThreshold != 0.75 {
		t.Errorf("Expected similarity_threshold 0.75, got %f", cfg.Candidates.SimilarityThreshold)
	}
	if cfg.Candidates.TopK != 15 {
		t.Errorf("Expected top_k 15, got %d", cfg.Candidates.TopK)
	}
	if cfg.Candidates.MaxPairsPerDoc != 500 {
		t.Errorf("Expected max_pairs_per_doc 500, got %d", cfg.Candidates.MaxPairsPerDoc)
	}
	if !cfg.Candidates.IncludeLocality {
		t.Error("Expected include_locality true by default")
	}
	if !cfg.Candidates.IncludeSemantic {
		t.Error("Expected include_semantic true by default")
	}

	// Verify v2.2 M5: Cache defaults
	if !cfg.Cache.LLMEnabled {
		t.Error("Expected llm_enabled true by default")
	}
	if !cfg.Cache.EmbeddingEnabled {
		t.Error("Expected embedding_enabled true by default")
	}
	if cfg.Cache.TTLSeconds != 0 {
		t.Errorf("Expected ttl_seconds 0, got %d", cfg.Cache.TTLSeconds)
	}

	// Verify v2.2 M6: Graph defaults
	if !cfg.Graph.DeduplicationEnabled {
		t.Error("Expected deduplication_enabled true by default")
	}
	if cfg.Graph.ClaimSimilarityThreshold != 0.92 {
		t.Errorf("Expected claim_similarity_threshold 0.92, got %f", cfg.Graph.ClaimSimilarityThreshold)
	}
	if cfg.Graph.EvidenceSimilarityThreshold != 0.85 {
		t.Errorf("Expected evidence_similarity_threshold 0.85, got %f", cfg.Graph.EvidenceSimilarityThreshold)
	}
	if !cfg.Graph.ConflictDetectionEnabled {
		t.Error("Expected conflict_detection_enabled true by default")
	}
	if cfg.Graph.ConflictEmbeddingSimilarity != 0.85 {
		t.Errorf("Expected conflict_embedding_similarity 0.85, got %f", cfg.Graph.ConflictEmbeddingSimilarity)
	}
	if !cfg.Graph.RecomputeIDs {
		t.Error("Expected recompute_ids true by default")
	}

	// Verify v2.2 M5: Prompts defaults
	if cfg.Prompts.ClaimVersion != "v2.2.0" {
		t.Errorf("Expected claim_version v2.2.0, got %s", cfg.Prompts.ClaimVersion)
	}
	if cfg.Prompts.RelationVersion != "v2.2.0" {
		t.Errorf("Expected relation_version v2.2.0, got %s", cfg.Prompts.RelationVersion)
	}
}

func TestLoadConfig_V22YAML(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "v22test.yaml")

	configContent := `llm:
  base_url: "http://test:8080"
  model: "test-model"
  timeout: "30s"

embedding:
  provider: "openai"
  model_id: "text-embedding-3-small"
  base_url: "https://api.openai.com"
  api_key: "sk-test"
  dimensions: 1536
  batch_size: 100
  cache_enabled: false

candidates:
  locality_window: 5
  similarity_threshold: 0.80
  top_k: 20
  max_pairs_per_doc: 1000
  include_locality: true
  include_semantic: false

graph:
  deduplication_enabled: false
  claim_similarity_threshold: 0.95
  evidence_similarity_threshold: 0.90
  conflict_detection_enabled: false
  conflict_embedding_similarity: 0.90
  recompute_ids: false

prompts:
  claim_version: "v3.0.0"
  relation_version: "v3.0.0"
`

	if err := os.WriteFile(configPath, []byte(configContent), 0644); err != nil {
		t.Fatalf("Failed to write config file: %v", err)
	}

	cfg, err := LoadConfig(configPath)
	if err != nil {
		t.Fatalf("LoadConfig failed: %v", err)
	}

	// Verify YAML overrides
	if cfg.Embedding.Provider != "openai" {
		t.Errorf("Expected embedding provider openai, got %s", cfg.Embedding.Provider)
	}
	if cfg.Embedding.ModelID != "text-embedding-3-small" {
		t.Errorf("Expected embedding model text-embedding-3-small, got %s", cfg.Embedding.ModelID)
	}
	if cfg.Embedding.Dimensions != 1536 {
		t.Errorf("Expected embedding dimensions 1536, got %d", cfg.Embedding.Dimensions)
	}
	if cfg.Embedding.CacheEnabled {
		t.Error("Expected embedding cache_enabled false")
	}

	if cfg.Candidates.LocalityWindow != 5 {
		t.Errorf("Expected locality_window 5, got %d", cfg.Candidates.LocalityWindow)
	}
	if cfg.Candidates.SimilarityThreshold != 0.80 {
		t.Errorf("Expected similarity_threshold 0.80, got %f", cfg.Candidates.SimilarityThreshold)
	}
	if cfg.Candidates.IncludeSemantic {
		t.Error("Expected include_semantic false")
	}

	if cfg.Graph.DeduplicationEnabled {
		t.Error("Expected deduplication_enabled false")
	}
	if cfg.Graph.ClaimSimilarityThreshold != 0.95 {
		t.Errorf("Expected claim_similarity_threshold 0.95, got %f", cfg.Graph.ClaimSimilarityThreshold)
	}
	if cfg.Graph.RecomputeIDs {
		t.Error("Expected recompute_ids false")
	}

	if cfg.Prompts.ClaimVersion != "v3.0.0" {
		t.Errorf("Expected claim_version v3.0.0, got %s", cfg.Prompts.ClaimVersion)
	}
}

func TestValidateConfig_V22(t *testing.T) {
	validCfg := &Config{
		LLM: LLMConfig{
			BaseURL: "http://test:8080",
			Model:   "test-model",
			Timeout: 60 * time.Second,
		},
		Chunking:  ChunkingConfig{MaxTokens: 3500},
		Workspace: WorkspaceConfig{Path: "./workspace"},
	}

	testCases := []struct {
		name   string
		modify func(*Config)
	}{
		{
			name: "invalid embedding provider",
			modify: func(c *Config) {
				c.Embedding.Provider = "invalid"
			},
		},
		{
			name: "negative embedding dimensions",
			modify: func(c *Config) {
				c.Embedding.Dimensions = -1
			},
		},
		{
			name: "negative embedding batch size",
			modify: func(c *Config) {
				c.Embedding.BatchSize = -1
			},
		},
		{
			name: "negative candidates locality window",
			modify: func(c *Config) {
				c.Candidates.LocalityWindow = -1
			},
		},
		{
			name: "candidates similarity threshold > 1",
			modify: func(c *Config) {
				c.Candidates.SimilarityThreshold = 1.5
			},
		},
		{
			name: "negative candidates top_k",
			modify: func(c *Config) {
				c.Candidates.TopK = -1
			},
		},
		{
			name: "negative cache ttl",
			modify: func(c *Config) {
				c.Cache.TTLSeconds = -1
			},
		},
		{
			name: "graph claim_similarity_threshold > 1",
			modify: func(c *Config) {
				c.Graph.ClaimSimilarityThreshold = 1.5
			},
		},
		{
			name: "graph evidence_similarity_threshold < 0",
			modify: func(c *Config) {
				c.Graph.EvidenceSimilarityThreshold = -0.5
			},
		},
		{
			name: "graph conflict_embedding_similarity > 1",
			modify: func(c *Config) {
				c.Graph.ConflictEmbeddingSimilarity = 2.0
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := *validCfg
			tc.modify(&cfg)

			if err := validateConfig(&cfg); err == nil {
				t.Errorf("Expected validation error for %s, got nil", tc.name)
			}
		})
	}
}

func TestComputeHash_V22ConfigChange(t *testing.T) {
	cfg1 := &Config{
		LLM:       LLMConfig{BaseURL: "http://test:8080", Model: "test", Timeout: 60 * time.Second},
		Chunking:  ChunkingConfig{MaxTokens: 3500},
		Workspace: WorkspaceConfig{Path: "./workspace"},
		Embedding: EmbeddingConfig{Provider: "ollama", ModelID: "nomic-embed-text"},
	}

	cfg2 := &Config{
		LLM:       LLMConfig{BaseURL: "http://test:8080", Model: "test", Timeout: 60 * time.Second},
		Chunking:  ChunkingConfig{MaxTokens: 3500},
		Workspace: WorkspaceConfig{Path: "./workspace"},
		Embedding: EmbeddingConfig{Provider: "openai", ModelID: "text-embedding-3-small"},
	}

	if cfg1.ComputeHash() == cfg2.ComputeHash() {
		t.Error("Expected different embedding config to produce different hash")
	}
}

func TestConverterMethods(t *testing.T) {
	cfg := &Config{
		Candidates: CandidatesConfig{
			LocalityWindow:      5,
			SimilarityThreshold: 0.80,
			TopK:                20,
			MaxPairsPerDoc:      1000,
			IncludeLocality:     true,
			IncludeSemantic:     false,
		},
		Graph: GraphConfig{
			DeduplicationEnabled:        true,
			ClaimSimilarityThreshold:    0.92,
			EvidenceSimilarityThreshold: 0.85,
			ConflictDetectionEnabled:    true,
			ConflictEmbeddingSimilarity: 0.85,
			RecomputeIDs:                true,
		},
		Embedding: EmbeddingConfig{
			Provider:     "ollama",
			ModelID:      "nomic-embed-text",
			BaseURL:      "http://localhost:11434",
			Dimensions:   768,
			BatchSize:    32,
			CacheEnabled: true,
		},
		Workspace: WorkspaceConfig{
			Path: "./workspace",
		},
		LLM: LLMConfig{
			Model: "test-model",
		},
		Normalization: NormalizationConfig{
			Version: "v2.2.0",
		},
		Prompts: PromptsConfig{
			ClaimVersion: "v2.2.0",
		},
	}

	// Test ToCandidatesConfig
	candCfg := cfg.ToCandidatesConfig()
	if candCfg.LocalityChunkWindow != 5 {
		t.Errorf("Expected LocalityChunkWindow 5, got %d", candCfg.LocalityChunkWindow)
	}
	if candCfg.SimilarityThreshold != 0.80 {
		t.Errorf("Expected SimilarityThreshold 0.80, got %f", candCfg.SimilarityThreshold)
	}
	if candCfg.IncludeSemantic {
		t.Error("Expected IncludeSemantic false")
	}

	// Test ToGraphAssemblyConfig
	graphCfg := cfg.ToGraphAssemblyConfig()
	if !graphCfg.DeduplicationEnabled {
		t.Error("Expected DeduplicationEnabled true")
	}
	if graphCfg.ClaimSimilarityThreshold != 0.92 {
		t.Errorf("Expected ClaimSimilarityThreshold 0.92, got %f", graphCfg.ClaimSimilarityThreshold)
	}
	if !graphCfg.RecomputeIDs {
		t.Error("Expected RecomputeIDs true")
	}

	// Test ToEmbeddingConfig
	embCfg := cfg.ToEmbeddingConfig()
	if embCfg.Provider != "ollama" {
		t.Errorf("Expected Provider ollama, got %s", embCfg.Provider)
	}
	// filepath.Join cleans paths and removes leading ./
	if embCfg.CacheDir != "workspace/embeddings" {
		t.Errorf("Expected CacheDir workspace/embeddings, got %s", embCfg.CacheDir)
	}

	// Test ToCacheVersions
	cacheCfg := cfg.ToCacheVersions()
	if cacheCfg.ModelID != "test-model" {
		t.Errorf("Expected ModelID test-model, got %s", cacheCfg.ModelID)
	}
	if cacheCfg.PromptVersion != "v2.2.0" {
		t.Errorf("Expected PromptVersion v2.2.0, got %s", cacheCfg.PromptVersion)
	}
}

func TestGetCacheDir(t *testing.T) {
	cfg := &Config{
		Workspace: WorkspaceConfig{Path: "./workspace"},
		Cache:     CacheConfig{Dir: ""},
	}

	// Default should use workspace (filepath.Join cleans paths and removes leading ./)
	if cfg.GetCacheDir() != "workspace/cache" {
		t.Errorf("Expected workspace/cache, got %s", cfg.GetCacheDir())
	}

	// Explicit dir should override
	cfg.Cache.Dir = "/custom/cache"
	if cfg.GetCacheDir() != "/custom/cache" {
		t.Errorf("Expected /custom/cache, got %s", cfg.GetCacheDir())
	}
}

func TestGetEmbeddingCacheDir(t *testing.T) {
	cfg := &Config{
		Workspace: WorkspaceConfig{Path: "./workspace"},
		Embedding: EmbeddingConfig{CacheDir: ""},
	}

	// Default should use workspace (filepath.Join cleans paths and removes leading ./)
	if cfg.GetEmbeddingCacheDir() != "workspace/embeddings" {
		t.Errorf("Expected workspace/embeddings, got %s", cfg.GetEmbeddingCacheDir())
	}

	// Explicit dir should override
	cfg.Embedding.CacheDir = "/custom/embeddings"
	if cfg.GetEmbeddingCacheDir() != "/custom/embeddings" {
		t.Errorf("Expected /custom/embeddings, got %s", cfg.GetEmbeddingCacheDir())
	}
}

func TestGetLLMCacheDir(t *testing.T) {
	cfg := &Config{
		Workspace: WorkspaceConfig{Path: "./workspace"},
		Cache:     CacheConfig{Dir: ""},
	}

	// filepath.Join cleans paths and removes leading ./
	expected := "workspace/cache/llm"
	if cfg.GetLLMCacheDir() != expected {
		t.Errorf("Expected %s, got %s", expected, cfg.GetLLMCacheDir())
	}
}
