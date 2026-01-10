package router

import "fmt"

// planner is the concrete implementation of Router that returns deterministic plans.
type planner struct {
	cfg Config
}

// New creates a new Router with the given configuration.
// Returns an error if the configuration is invalid.
func New(cfg Config) (Router, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	return &planner{cfg: cfg}, nil
}

// Plan returns an ordered routing plan based on configuration.
// The plan includes the primary model plus any fallback chain.
// Never returns an empty plan without an error.
func (p *planner) Plan(req RouteRequest) (RoutePlan, error) {
	// For now, we use the default model for all requests
	// Future enhancement: check persona frontmatter for model overrides
	modelID := p.cfg.DefaultModel

	// Build the fallback chain
	models, err := p.buildFallbackChain(modelID)
	if err != nil {
		return RoutePlan{}, err
	}

	if len(models) == 0 {
		return RoutePlan{}, fmt.Errorf("%w: plan resulted in zero models", ErrNoEnabledModels)
	}

	return RoutePlan{Models: models}, nil
}

// buildFallbackChain constructs the ordered list of models starting from the given model.
// Follows the FallbackTo chain and stops at the first model with no fallback.
// Returns only enabled models.
func (p *planner) buildFallbackChain(startModelID string) ([]ModelTarget, error) {
	modelCfg, exists := p.cfg.Models[startModelID]
	if !exists {
		return nil, fmt.Errorf("%w: model %q not found", ErrInvalidConfig, startModelID)
	}

	if !modelCfg.Enabled {
		return nil, fmt.Errorf("%w: model %q is disabled", ErrNoEnabledModels, startModelID)
	}

	var targets []ModelTarget
	visited := make(map[string]bool)
	currentID := startModelID

	// Follow the fallback chain
	for currentID != "" {
		// Detect cycles
		if visited[currentID] {
			return nil, fmt.Errorf("%w: circular fallback detected at model %q", ErrInvalidConfig, currentID)
		}
		visited[currentID] = true

		cfg, exists := p.cfg.Models[currentID]
		if !exists {
			return nil, fmt.Errorf("%w: fallback model %q not found", ErrInvalidConfig, currentID)
		}

		// Only include enabled models
		if cfg.Enabled {
			targets = append(targets, ModelTarget{
				Name:             currentID,
				Endpoint:         cfg.Endpoint,
				TimeoutMs:        cfg.TimeoutMs,
				MaxPersonaTokens: cfg.MaxPersonaTokens,
				MaxContextTokens: cfg.MaxContextTokens,
			})
		}

		// Move to next fallback
		currentID = cfg.FallbackTo
	}

	return targets, nil
}
