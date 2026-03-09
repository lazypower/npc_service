// internal/config/config.go
package config

import (
	"fmt"
	"os"

	"npc_service/internal/router"

	"github.com/spf13/viper"
)

type ServerConfig struct {
	Port           int `mapstructure:"port"`
	ReadTimeoutMs  int `mapstructure:"read_timeout_ms"`
	WriteTimeoutMs int `mapstructure:"write_timeout_ms"`
}

type LLMConfig struct {
	OllamaEndpoint string `mapstructure:"ollama_endpoint"`
	QueueSize      int    `mapstructure:"queue_size"`
	TimeoutMs      int    `mapstructure:"timeout_ms"`
}

type TTSConfig struct {
	Enabled      bool   `mapstructure:"enabled"`
	Engine       string `mapstructure:"engine"`        // "kokoro" | "openai" | "piper" | "mock"
	OutputFormat string `mapstructure:"output_format"` // "wav", "pcm", "mp3"
	Voice        string `mapstructure:"voice"`
	SampleRate   int    `mapstructure:"sample_rate"`

	Kokoro struct {
		BaseURL  string `mapstructure:"base_url"`
		TimeoutS int    `mapstructure:"timeout_s"`
	} `mapstructure:"kokoro"`

	OpenAI struct {
		Model     string `mapstructure:"model"`
		Voice     string `mapstructure:"voice"`
		APIKeyEnv string `mapstructure:"api_key_env"`
	} `mapstructure:"openai"`

	Fish struct {
		BackendURL   string  `mapstructure:"backend_url"`
		VoicesDir    string  `mapstructure:"voices_dir"`
		TimeoutS     int     `mapstructure:"timeout_s"`
		DefaultSpeed float64 `mapstructure:"default_speed"`
	} `mapstructure:"fish"`
}

type ContextConfig struct {
	IdleTimeoutSec     int `mapstructure:"idle_timeout_s"`
	CleanupIntervalSec int `mapstructure:"cleanup_interval_s"`
	MaxSessions        int `mapstructure:"max_sessions"`

	// Phase 7: Context shaping parameters
	RawTurns            int `mapstructure:"raw_turns"`             // last N turns kept verbatim
	MaxContextTokens    int `mapstructure:"max_context_tokens"`    // budget for entire prompt
	SummaryTargetTokens int `mapstructure:"summary_target_tokens"` // aimed size of summary
}

type ModelConfig struct {
	ID               string `mapstructure:"id"`
	Enabled          bool   `mapstructure:"enabled"`
	Endpoint         string `mapstructure:"endpoint"`
	TimeoutMs        int    `mapstructure:"timeout_ms"`
	MaxPersonaTokens int    `mapstructure:"max_persona_tokens"`
	MaxContextTokens int    `mapstructure:"max_context_tokens"`
	FallbackTo       string `mapstructure:"fallback_to"`
}

type RoutingConfig struct {
	DefaultModel string        `mapstructure:"default_model"`
	Models       []ModelConfig `mapstructure:"models"`
}

type ExecutorConfig struct {
	FallbackPolicy string `mapstructure:"fallback_policy"` // "selective" | "always" | "never"
}

type KnowledgeConfig struct {
	Enabled                bool    `mapstructure:"enabled"`
	EntitiesDir            string  `mapstructure:"entities_dir"`             // path to loreengine entity YAML files
	FactTokenBudget        int     `mapstructure:"fact_token_budget"`        // reserved budget for fact injection (including overhead)
	DefaultKnowledgeLevel  string  `mapstructure:"default_knowledge_level"`  // default tier for NPCs without explicit config
	EnableSemanticSearch   bool    `mapstructure:"enable_semantic_search"`   // v0.2: embedding-based retrieval (not yet implemented)
	EnableResolutionMemory bool    `mapstructure:"enable_resolution_memory"` // LCRM: light conversational resolution memory
	ResolutionMemoryBias   float64 `mapstructure:"resolution_memory_bias"`   // LCRM: score bias for remembered entities (default: 0.05)
}

type DebugConfig struct {
	LogPrompts bool `mapstructure:"log_prompts"` // log full LLM prompts to stdout
}

type Config struct {
	Server    ServerConfig    `mapstructure:"server"`
	LLM       LLMConfig       `mapstructure:"llm"`
	TTS       TTSConfig       `mapstructure:"tts"`
	Context   ContextConfig   `mapstructure:"context"`
	Routing   RoutingConfig   `mapstructure:"routing"`
	Executor  ExecutorConfig  `mapstructure:"executor"`
	Knowledge KnowledgeConfig `mapstructure:"knowledge"`
	Debug     DebugConfig     `mapstructure:"debug"`
}

// Load reads the configuration from router.yaml
func Load(configPath string) (*Config, error) {
	v := viper.New()
	v.SetConfigFile(configPath)
	v.SetConfigType("yaml")

	if err := v.ReadInConfig(); err != nil {
		return nil, fmt.Errorf("failed to read config: %w", err)
	}

	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		return nil, fmt.Errorf("failed to unmarshal config: %w", err)
	}

	return &cfg, nil
}

// LoadDefault loads router.yaml from the current directory
func LoadDefault() (*Config, error) {
	wd, err := os.Getwd()
	if err != nil {
		return nil, fmt.Errorf("failed to get working directory: %w", err)
	}

	return Load(wd + "/router.yaml")
}

// ToRouterConfig converts the RoutingConfig to router.Config.
func (r *RoutingConfig) ToRouterConfig() router.Config {
	models := make(map[string]router.ModelConfig)
	for _, modelCfg := range r.Models {
		models[modelCfg.ID] = router.ModelConfig{
			Enabled:          modelCfg.Enabled,
			Endpoint:         modelCfg.Endpoint,
			TimeoutMs:        modelCfg.TimeoutMs,
			MaxPersonaTokens: modelCfg.MaxPersonaTokens,
			MaxContextTokens: modelCfg.MaxContextTokens,
			FallbackTo:       modelCfg.FallbackTo,
		}
	}

	return router.Config{
		DefaultModel: r.DefaultModel,
		Models:       models,
	}
}
