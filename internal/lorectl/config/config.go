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
	RelationQuality RelationQualityConfig `mapstructure:"relation_quality"` // Phase 10.1: NEW
	Context         ContextConfig         `mapstructure:"context"`          // Phase 10.2: NEW
}

// RetryConfig defines retry behavior for phases.
type RetryConfig struct {
	Enabled           bool    `mapstructure:"enabled" yaml:"enabled"`
	MaxAttempts       int     `mapstructure:"max_attempts" yaml:"max_attempts"`
	BackoffInitialMs  int     `mapstructure:"backoff_initial_ms" yaml:"backoff_initial_ms"`
	BackoffMultiplier float64 `mapstructure:"backoff_multiplier" yaml:"backoff_multiplier"`
}

// RelationQualityConfig defines RYR quality heuristic settings
// Phase 10.1: NEW
type RelationQualityConfig struct {
	Enabled               bool    `mapstructure:"enabled"`
	MinRelationYieldRatio float64 `mapstructure:"min_relation_yield_ratio"`
	LowYieldRetryAttempts int     `mapstructure:"low_yield_retry_attempts"`
	FallbackModel         string  `mapstructure:"fallback_model"`
	FallbackEnabled       bool    `mapstructure:"fallback_enabled"`
}

// ContextConfig defines context window extraction settings
// Phase 10.2: NEW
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

	return result
}

// ComputeHash computes a hash of the effective configuration for deterministic reprocessing
func (c *Config) ComputeHash() string {
	// Create a deterministic string representation of the config
	data := fmt.Sprintf("llm:%s:%s:%s:%s:%0.3f|chunking:%d|workspace:%s:%t|context:%t:%d:%d",
		c.LLM.BaseURL, c.LLM.APIKey, c.LLM.Model, c.LLM.Timeout, c.LLM.Temperature,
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
