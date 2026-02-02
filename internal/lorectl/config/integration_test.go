package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestConfigIntegration(t *testing.T) {
	// Create temporary directory for test
	tmpDir := t.TempDir()
	oldWd, err := os.Getwd()
	if err != nil {
		t.Fatalf("Failed to get working directory: %v", err)
	}
	defer os.Chdir(oldWd)

	if err := os.Chdir(tmpDir); err != nil {
		t.Fatalf("Failed to change to temp directory: %v", err)
	}

	t.Run("DefaultLookupOrder", func(t *testing.T) {
		// Test 1: No config file - should use defaults
		cfg, err := LoadConfig("")
		if err != nil {
			t.Fatalf("LoadConfig failed: %v", err)
		}
		if cfg.LLM.Model == "" {
			t.Errorf("Expected default model, got %s", cfg.LLM.Model)
		}
		if cfg.Workspace.Path != "./workspace" {
			t.Errorf("Expected default workspace path, got %s", cfg.Workspace.Path)
		}

		// Test 2: Create ./lorectl.yaml - should be found
		localConfig := `llm:
  model: "local-model"
  temperature: 0.4
workspace:
  path: "./local-workspace"
retries:
  enabled: true
  max_attempts: 3
  backoff_initial_ms: 150
  backoff_multiplier: 2
`

		if err := os.WriteFile("lorectl.yaml", []byte(localConfig), 0644); err != nil {
			t.Fatalf("Failed to write local config: %v", err)
		}

		cfg, err = LoadConfig("")
		if err != nil {
			t.Fatalf("LoadConfig failed: %v", err)
		}
		if cfg.LLM.Model != "local-model" {
			t.Errorf("Expected local model, got %s", cfg.LLM.Model)
		}
		if cfg.Workspace.Path != "./local-workspace" {
			t.Errorf("Expected local workspace path, got %s", cfg.Workspace.Path)
		}
		if cfg.LLM.Temperature != 0.4 {
			t.Errorf("Expected local temperature 0.4, got %v", cfg.LLM.Temperature)
		}
		if cfg.Retries.Enabled != true {
			t.Errorf("Expected local retries enabled true, got %t", cfg.Retries.Enabled)
		}
		if cfg.Retries.MaxAttempts != 3 {
			t.Errorf("Expected local retries max_attempts 3, got %d", cfg.Retries.MaxAttempts)
		}
		if cfg.Retries.BackoffInitialMs != 150 {
			t.Errorf("Expected local retries backoff_initial_ms 150, got %d", cfg.Retries.BackoffInitialMs)
		}
		if cfg.Retries.BackoffMultiplier != 2 {
			t.Errorf("Expected local retries backoff_multiplier 2, got %v", cfg.Retries.BackoffMultiplier)
		}

		// Test 3: Create home config - local should take precedence
		homeConfigDir := filepath.Join(tmpDir, ".config", "lorectl")
		if err := os.MkdirAll(homeConfigDir, 0755); err != nil {
			t.Fatalf("Failed to create home config dir: %v", err)
		}

		homeConfig := `llm:
  model: "home-model"
workspace:
  path: "./home-workspace"
retries:
  enabled: false
  max_attempts: 2
  backoff_initial_ms: 100
  backoff_multiplier: 2
`

		homeConfigPath := filepath.Join(homeConfigDir, "config.yaml")
		if err := os.WriteFile(homeConfigPath, []byte(homeConfig), 0644); err != nil {
			t.Fatalf("Failed to write home config: %v", err)
		}

		// Set HOME to our temp directory
		oldHome := os.Getenv("HOME")
		os.Setenv("HOME", tmpDir)
		defer os.Setenv("HOME", oldHome)

		cfg, err = LoadConfig("")
		if err != nil {
			t.Fatalf("LoadConfig failed: %v", err)
		}
		// Local config should still take precedence
		if cfg.LLM.Model != "local-model" {
			t.Errorf("Expected local model to take precedence, got %s", cfg.LLM.Model)
		}

		// Test 4: Remove local config - home config should be used
		if err := os.Remove("lorectl.yaml"); err != nil {
			t.Fatalf("Failed to remove local config: %v", err)
		}

		cfg, err = LoadConfig("")
		if err != nil {
			t.Fatalf("LoadConfig failed: %v", err)
		}
		if cfg.LLM.Model != "home-model" {
			t.Errorf("Expected home model, got %s", cfg.LLM.Model)
		}
		if cfg.Workspace.Path != "./home-workspace" {
			t.Errorf("Expected home workspace path, got %s", cfg.Workspace.Path)
		}
		if cfg.Retries.Enabled != false {
			t.Errorf("Expected home retries enabled false, got %t", cfg.Retries.Enabled)
		}
		if cfg.Retries.MaxAttempts != 2 {
			t.Errorf("Expected home retries max_attempts 2, got %d", cfg.Retries.MaxAttempts)
		}
		if cfg.Retries.BackoffInitialMs != 100 {
			t.Errorf("Expected home retries backoff_initial_ms 100, got %d", cfg.Retries.BackoffInitialMs)
		}
		if cfg.Retries.BackoffMultiplier != 2 {
			t.Errorf("Expected home retries backoff_multiplier 2, got %v", cfg.Retries.BackoffMultiplier)
		}
	})

	t.Run("CLIPrecedence", func(t *testing.T) {
		// Create config file
		configContent := `llm:
  base_url: "http://config:8080"
  model: "config-model"
  api_key: "config-key"
workspace:
  path: "./config-workspace"
  force: false
retries:
  enabled: false
  max_attempts: 4
  backoff_initial_ms: 300
  backoff_multiplier: 2
`

		if err := os.WriteFile("test.yaml", []byte(configContent), 0644); err != nil {
			t.Fatalf("Failed to write config: %v", err)
		}

		cfg, err := LoadConfig("test.yaml")
		if err != nil {
			t.Fatalf("LoadConfig failed: %v", err)
		}

		// Test CLI override
		cfg.MergeWithCLI("http://cli:8080", "cli-model", "cli-key", true, "./cli-workspace")

		if cfg.LLM.BaseURL != "http://cli:8080" {
			t.Errorf("Expected CLI base_url to override, got %s", cfg.LLM.BaseURL)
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
		if cfg.LLM.Model != "cli-model" {
			t.Errorf("Expected CLI model to override, got %s", cfg.LLM.Model)
		}
		if cfg.LLM.APIKey != "cli-key" {
			t.Errorf("Expected CLI api_key to override, got %s", cfg.LLM.APIKey)
		}
		if cfg.Workspace.Force != true {
			t.Errorf("Expected CLI force to override, got %t", cfg.Workspace.Force)
		}
		if cfg.Workspace.Path != "./cli-workspace" {
			t.Errorf("Expected CLI workspace path to override, got %s", cfg.Workspace.Path)
		}
	})

	t.Run("PhaseOverrides", func(t *testing.T) {
		configContent := `llm:
  base_url: "http://base:8080"
  model: "base-model"
  api_key: "base-key"
  timeout: "60s"

phases:
  phase0:
    model: "phase0-model"
    timeout: "45s"
  phase1:
    base_url: "http://phase1:8080"
    api_key: "phase1-key"
  phase2:
    model: "phase2-model"

retries:
  enabled: true
  max_attempts: 3
  backoff_initial_ms: 150
  backoff_multiplier: 2
`

		if err := os.WriteFile("phases.yaml", []byte(configContent), 0644); err != nil {
			t.Fatalf("Failed to write config: %v", err)
		}

		cfg, err := LoadConfig("phases.yaml")
		if err != nil {
			t.Fatalf("LoadConfig failed: %v", err)
		}

		// Test phase0 overrides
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

		// Test phase1 overrides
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

		// Test phase2 overrides
		phase2Config := cfg.GetEffectiveLLMConfig("phase2")
		if phase2Config.BaseURL != "http://base:8080" {
			t.Errorf("Expected inherited base_url, got %s", phase2Config.BaseURL)
		}
		if phase2Config.Model != "phase2-model" {
			t.Errorf("Expected overridden model, got %s", phase2Config.Model)
		}
		if phase2Config.APIKey != "base-key" {
			t.Errorf("Expected inherited api_key, got %s", phase2Config.APIKey)
		}
		if phase2Config.Timeout != 60*time.Second {
			t.Errorf("Expected inherited timeout, got %v", phase2Config.Timeout)
		}

		// Test unknown phase (should return base config)
		unknownConfig := cfg.GetEffectiveLLMConfig("unknown")
		if unknownConfig.Model != "base-model" {
			t.Errorf("Expected base model for unknown phase, got %s", unknownConfig.Model)
		}
	})

	t.Run("ConfigHashing", func(t *testing.T) {
		cfg1 := &Config{
			LLM: LLMConfig{
				BaseURL: "http://test:8080",
				Model:   "test-model",
				Timeout: 60 * time.Second,
			},
			Chunking: ChunkingConfig{
				MaxTokens: 3500,
			},
			Workspace: WorkspaceConfig{
				Path:  "./workspace",
				Force: false,
			},
		}

		cfg2 := &Config{
			LLM: LLMConfig{
				BaseURL: "http://test:8080",
				Model:   "test-model",
				Timeout: 60 * time.Second,
			},
			Chunking: ChunkingConfig{
				MaxTokens: 3500,
			},
			Workspace: WorkspaceConfig{
				Path:  "./workspace",
				Force: false,
			},
		}

		cfg3 := &Config{
			LLM: LLMConfig{
				BaseURL: "http://different:8080", // Different value
				Model:   "test-model",
				Timeout: 60 * time.Second,
			},
			Chunking: ChunkingConfig{
				MaxTokens: 3500,
			},
			Workspace: WorkspaceConfig{
				Path:  "./workspace",
				Force: false,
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

		// Hash should be deterministic
		hash1Again := cfg1.ComputeHash()
		if hash1 != hash1Again {
			t.Error("Expected hash to be deterministic")
		}
	})
}
