// Package router provides deterministic model selection and fallback planning.
package router

import (
	"errors"
	"fmt"
	"strings"
)

// Explicit router errors
var (
	// ErrNoModels is returned when no models are configured in the router
	ErrNoModels = errors.New("no models configured")

	// ErrNoEnabledModels is returned when all models are disabled
	ErrNoEnabledModels = errors.New("no enabled models")

	// ErrInvalidConfig is returned when the router configuration is invalid
	ErrInvalidConfig = errors.New("invalid router configuration")
)

// RouteRequest represents the minimal inputs needed for routing decisions.
type RouteRequest struct {
	PersonaID string
	SessionID string
}

// ModelTarget represents a single model in a fallback chain.
type ModelTarget struct {
	// Name is the model identifier (e.g., "qwen2.5:3b", "gpt-4")
	Name string

	// Endpoint is the LLM API endpoint for this model
	Endpoint string

	// TimeoutMs is the request timeout in milliseconds
	TimeoutMs int

	// MaxPersonaTokens is the maximum tokens for persona context
	MaxPersonaTokens int

	// MaxContextTokens is the maximum tokens for conversation history
	MaxContextTokens int
}

// RoutePlan represents an ordered list of models to try, with primary first.
type RoutePlan struct {
	// Models is the ordered list of model targets to attempt.
	// The first model is the primary; subsequent models are fallbacks.
	Models []ModelTarget
}

// Router defines the interface for model selection and planning.
type Router interface {
	// Plan returns an ordered routing plan for the given request.
	// Returns ErrNoModels if no models are configured.
	// Returns ErrNoEnabledModels if all models are disabled.
	// Returns ErrInvalidConfig if the configuration is invalid.
	// Never returns an empty plan without an error.
	Plan(req RouteRequest) (RoutePlan, error)
}

// Config represents the router configuration loaded from router.yaml.
type Config struct {
	// DefaultModel is the model ID to use when no per-NPC override exists
	DefaultModel string

	// Models is the map of available model configurations
	Models map[string]ModelConfig
}

// ModelConfig represents a single model's configuration.
type ModelConfig struct {
	// Enabled controls whether this model is available for routing
	Enabled bool

	// Endpoint is the LLM API endpoint
	Endpoint string

	// TimeoutMs is the request timeout in milliseconds
	TimeoutMs int

	// MaxPersonaTokens is the maximum tokens for persona context
	MaxPersonaTokens int

	// MaxContextTokens is the maximum tokens for conversation history
	MaxContextTokens int

	// FallbackTo specifies the next model to try if this one fails
	FallbackTo string
}

// Validate checks if the router configuration is valid.
func (c *Config) Validate() error {
	if len(c.Models) == 0 {
		return fmt.Errorf("%w: no models defined", ErrNoModels)
	}

	hasEnabled := false
	for modelID, modelCfg := range c.Models {
		if modelCfg.Enabled {
			hasEnabled = true

			// Validate required fields
			if strings.TrimSpace(modelCfg.Endpoint) == "" {
				return fmt.Errorf("%w: model %q missing endpoint", ErrInvalidConfig, modelID)
			}
			if modelCfg.TimeoutMs <= 0 {
				return fmt.Errorf("%w: model %q has invalid timeout", ErrInvalidConfig, modelID)
			}

			// Validate fallback reference if specified
			if modelCfg.FallbackTo != "" {
				if _, exists := c.Models[modelCfg.FallbackTo]; !exists {
					return fmt.Errorf("%w: model %q fallback references unknown model %q",
						ErrInvalidConfig, modelID, modelCfg.FallbackTo)
				}
				// Detect self-referencing fallback
				if modelCfg.FallbackTo == modelID {
					return fmt.Errorf("%w: model %q fallback references itself",
						ErrInvalidConfig, modelID)
				}
			}
		}
	}

	if !hasEnabled {
		return fmt.Errorf("%w: all models are disabled", ErrNoEnabledModels)
	}

	// Validate default model
	if c.DefaultModel == "" {
		return fmt.Errorf("%w: no default model specified", ErrInvalidConfig)
	}
	if defaultCfg, exists := c.Models[c.DefaultModel]; !exists {
		return fmt.Errorf("%w: default model %q not found in models", ErrInvalidConfig, c.DefaultModel)
	} else if !defaultCfg.Enabled {
		return fmt.Errorf("%w: default model %q is disabled", ErrInvalidConfig, c.DefaultModel)
	}

	return nil
}
