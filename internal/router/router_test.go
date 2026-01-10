package router

import (
	"errors"
	"testing"
)

func TestConfig_Validate(t *testing.T) {
	tests := []struct {
		name    string
		cfg     Config
		wantErr error
	}{
		{
			name: "valid config with single model",
			cfg: Config{
				DefaultModel: "test-model",
				Models: map[string]ModelConfig{
					"test-model": {
						Enabled:          true,
						Endpoint:         "http://localhost:11434/v1",
						TimeoutMs:        8000,
						MaxPersonaTokens: 2048,
						MaxContextTokens: 1024,
					},
				},
			},
			wantErr: nil,
		},
		{
			name: "valid config with fallback chain",
			cfg: Config{
				DefaultModel: "primary",
				Models: map[string]ModelConfig{
					"primary": {
						Enabled:          true,
						Endpoint:         "http://localhost:11434/v1",
						TimeoutMs:        8000,
						MaxPersonaTokens: 2048,
						MaxContextTokens: 1024,
						FallbackTo:       "fallback",
					},
					"fallback": {
						Enabled:          true,
						Endpoint:         "http://localhost:11435/v1",
						TimeoutMs:        8000,
						MaxPersonaTokens: 2048,
						MaxContextTokens: 1024,
					},
				},
			},
			wantErr: nil,
		},
		{
			name: "no models defined",
			cfg: Config{
				DefaultModel: "test-model",
				Models:       map[string]ModelConfig{},
			},
			wantErr: ErrNoModels,
		},
		{
			name: "all models disabled",
			cfg: Config{
				DefaultModel: "test-model",
				Models: map[string]ModelConfig{
					"test-model": {
						Enabled:   false,
						Endpoint:  "http://localhost:11434/v1",
						TimeoutMs: 8000,
					},
				},
			},
			wantErr: ErrNoEnabledModels,
		},
		{
			name: "model missing endpoint",
			cfg: Config{
				DefaultModel: "test-model",
				Models: map[string]ModelConfig{
					"test-model": {
						Enabled:   true,
						Endpoint:  "",
						TimeoutMs: 8000,
					},
				},
			},
			wantErr: ErrInvalidConfig,
		},
		{
			name: "model with invalid timeout",
			cfg: Config{
				DefaultModel: "test-model",
				Models: map[string]ModelConfig{
					"test-model": {
						Enabled:   true,
						Endpoint:  "http://localhost:11434/v1",
						TimeoutMs: 0,
					},
				},
			},
			wantErr: ErrInvalidConfig,
		},
		{
			name: "fallback references unknown model",
			cfg: Config{
				DefaultModel: "primary",
				Models: map[string]ModelConfig{
					"primary": {
						Enabled:    true,
						Endpoint:   "http://localhost:11434/v1",
						TimeoutMs:  8000,
						FallbackTo: "unknown",
					},
				},
			},
			wantErr: ErrInvalidConfig,
		},
		{
			name: "default model not specified",
			cfg: Config{
				DefaultModel: "",
				Models: map[string]ModelConfig{
					"test-model": {
						Enabled:   true,
						Endpoint:  "http://localhost:11434/v1",
						TimeoutMs: 8000,
					},
				},
			},
			wantErr: ErrInvalidConfig,
		},
		{
			name: "default model not found",
			cfg: Config{
				DefaultModel: "unknown",
				Models: map[string]ModelConfig{
					"test-model": {
						Enabled:   true,
						Endpoint:  "http://localhost:11434/v1",
						TimeoutMs: 8000,
					},
				},
			},
			wantErr: ErrInvalidConfig,
		},
		{
			name: "default model is disabled",
			cfg: Config{
				DefaultModel: "test-model",
				Models: map[string]ModelConfig{
					"test-model": {
						Enabled:   false,
						Endpoint:  "http://localhost:11434/v1",
						TimeoutMs: 8000,
					},
				},
			},
			wantErr: ErrNoEnabledModels,
		},
		// Empty config scenarios
		{
			name: "nil models map",
			cfg: Config{
				DefaultModel: "test-model",
				Models:       nil,
			},
			wantErr: ErrNoModels,
		},
		{
			name: "model with negative timeout",
			cfg: Config{
				DefaultModel: "test-model",
				Models: map[string]ModelConfig{
					"test-model": {
						Enabled:   true,
						Endpoint:  "http://localhost:11434/v1",
						TimeoutMs: -100,
					},
				},
			},
			wantErr: ErrInvalidConfig,
		},
		{
			name: "model with whitespace-only endpoint",
			cfg: Config{
				DefaultModel: "test-model",
				Models: map[string]ModelConfig{
					"test-model": {
						Enabled:   true,
						Endpoint:  "   ",
						TimeoutMs: 8000,
					},
				},
			},
			wantErr: ErrInvalidConfig,
		},
		// Disabled-only configs
		{
			name: "multiple models all disabled",
			cfg: Config{
				DefaultModel: "model-a",
				Models: map[string]ModelConfig{
					"model-a": {
						Enabled:   false,
						Endpoint:  "http://localhost:11434/v1",
						TimeoutMs: 8000,
					},
					"model-b": {
						Enabled:   false,
						Endpoint:  "http://localhost:11435/v1",
						TimeoutMs: 8000,
					},
					"model-c": {
						Enabled:   false,
						Endpoint:  "http://localhost:11436/v1",
						TimeoutMs: 8000,
					},
				},
			},
			wantErr: ErrNoEnabledModels,
		},
		{
			name: "only non-default models enabled",
			cfg: Config{
				DefaultModel: "disabled-default",
				Models: map[string]ModelConfig{
					"disabled-default": {
						Enabled:   false,
						Endpoint:  "http://localhost:11434/v1",
						TimeoutMs: 8000,
					},
					"enabled-model": {
						Enabled:   true,
						Endpoint:  "http://localhost:11435/v1",
						TimeoutMs: 8000,
					},
				},
			},
			wantErr: ErrInvalidConfig, // Default is disabled, even though other models exist
		},
		// Invalid fallback scenarios
		{
			name: "self-referencing fallback",
			cfg: Config{
				DefaultModel: "model-a",
				Models: map[string]ModelConfig{
					"model-a": {
						Enabled:    true,
						Endpoint:   "http://localhost:11434/v1",
						TimeoutMs:  8000,
						FallbackTo: "model-a",
					},
				},
			},
			wantErr: ErrInvalidConfig,
		},
		{
			name: "fallback to disabled model in validation",
			cfg: Config{
				DefaultModel: "primary",
				Models: map[string]ModelConfig{
					"primary": {
						Enabled:    true,
						Endpoint:   "http://localhost:11434/v1",
						TimeoutMs:  8000,
						FallbackTo: "disabled",
					},
					"disabled": {
						Enabled:   false,
						Endpoint:  "http://localhost:11435/v1",
						TimeoutMs: 8000,
					},
				},
			},
			wantErr: nil, // Validation allows this; filtering happens at plan time
		},
		// Edge cases with empty strings
		{
			name: "empty default model string",
			cfg: Config{
				DefaultModel: "",
				Models: map[string]ModelConfig{
					"model-a": {
						Enabled:   true,
						Endpoint:  "http://localhost:11434/v1",
						TimeoutMs: 8000,
					},
				},
			},
			wantErr: ErrInvalidConfig,
		},
		{
			name: "model ID with spaces",
			cfg: Config{
				DefaultModel: "model with spaces",
				Models: map[string]ModelConfig{
					"model with spaces": {
						Enabled:   true,
						Endpoint:  "http://localhost:11434/v1",
						TimeoutMs: 8000,
					},
				},
			},
			wantErr: nil, // Model IDs can have spaces (though not recommended)
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.cfg.Validate()
			if tt.wantErr == nil {
				if err != nil {
					t.Errorf("Validate() error = %v, want nil", err)
				}
			} else {
				if err == nil {
					t.Errorf("Validate() error = nil, want %v", tt.wantErr)
				} else if !errors.Is(err, tt.wantErr) {
					t.Errorf("Validate() error = %v, want %v", err, tt.wantErr)
				}
			}
		})
	}
}

func TestNew(t *testing.T) {
	tests := []struct {
		name    string
		cfg     Config
		wantErr error
	}{
		{
			name: "valid config",
			cfg: Config{
				DefaultModel: "test-model",
				Models: map[string]ModelConfig{
					"test-model": {
						Enabled:          true,
						Endpoint:         "http://localhost:11434/v1",
						TimeoutMs:        8000,
						MaxPersonaTokens: 2048,
						MaxContextTokens: 1024,
					},
				},
			},
			wantErr: nil,
		},
		{
			name: "invalid config - no models",
			cfg: Config{
				DefaultModel: "test-model",
				Models:       map[string]ModelConfig{},
			},
			wantErr: ErrNoModels,
		},
		{
			name: "invalid config - all disabled",
			cfg: Config{
				DefaultModel: "test-model",
				Models: map[string]ModelConfig{
					"test-model": {
						Enabled:   false,
						Endpoint:  "http://localhost:11434/v1",
						TimeoutMs: 8000,
					},
				},
			},
			wantErr: ErrNoEnabledModels,
		},
		{
			name: "invalid config - missing endpoint",
			cfg: Config{
				DefaultModel: "test-model",
				Models: map[string]ModelConfig{
					"test-model": {
						Enabled:   true,
						Endpoint:  "",
						TimeoutMs: 8000,
					},
				},
			},
			wantErr: ErrInvalidConfig,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, err := New(tt.cfg)
			if tt.wantErr == nil {
				if err != nil {
					t.Errorf("New() error = %v, want nil", err)
				}
				if r == nil {
					t.Error("New() returned nil router with no error")
				}
			} else {
				if err == nil {
					t.Fatalf("New() error = nil, want %v", tt.wantErr)
				}
				if !errors.Is(err, tt.wantErr) {
					t.Errorf("New() error = %v, want %v", err, tt.wantErr)
				}
				if r != nil {
					t.Error("New() returned non-nil router with error")
				}
			}
		})
	}
}

func TestPlanner_Plan(t *testing.T) {
	tests := []struct {
		name      string
		cfg       Config
		req       RouteRequest
		wantLen   int
		wantFirst string
		wantErr   error
	}{
		{
			name: "single model plan",
			cfg: Config{
				DefaultModel: "qwen2.5:3b",
				Models: map[string]ModelConfig{
					"qwen2.5:3b": {
						Enabled:          true,
						Endpoint:         "http://localhost:11434/v1",
						TimeoutMs:        8000,
						MaxPersonaTokens: 2048,
						MaxContextTokens: 1024,
					},
				},
			},
			req:       RouteRequest{PersonaID: "shopkeeper", SessionID: "sess-123"},
			wantLen:   1,
			wantFirst: "qwen2.5:3b",
			wantErr:   nil,
		},
		{
			name: "fallback chain plan",
			cfg: Config{
				DefaultModel: "primary",
				Models: map[string]ModelConfig{
					"primary": {
						Enabled:          true,
						Endpoint:         "http://localhost:11434/v1",
						TimeoutMs:        8000,
						MaxPersonaTokens: 2048,
						MaxContextTokens: 1024,
						FallbackTo:       "fallback",
					},
					"fallback": {
						Enabled:          true,
						Endpoint:         "http://localhost:11435/v1",
						TimeoutMs:        8000,
						MaxPersonaTokens: 2048,
						MaxContextTokens: 1024,
					},
				},
			},
			req:       RouteRequest{PersonaID: "shopkeeper", SessionID: "sess-123"},
			wantLen:   2,
			wantFirst: "primary",
			wantErr:   nil,
		},
		{
			name: "three model fallback chain",
			cfg: Config{
				DefaultModel: "tier1",
				Models: map[string]ModelConfig{
					"tier1": {
						Enabled:    true,
						Endpoint:   "http://localhost:11434/v1",
						TimeoutMs:  8000,
						FallbackTo: "tier2",
					},
					"tier2": {
						Enabled:    true,
						Endpoint:   "http://localhost:11435/v1",
						TimeoutMs:  8000,
						FallbackTo: "tier3",
					},
					"tier3": {
						Enabled:   true,
						Endpoint:  "http://localhost:11436/v1",
						TimeoutMs: 8000,
					},
				},
			},
			req:       RouteRequest{PersonaID: "guard", SessionID: "sess-456"},
			wantLen:   3,
			wantFirst: "tier1",
			wantErr:   nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, err := New(tt.cfg)
			if err != nil {
				t.Fatalf("New() failed: %v", err)
			}

			plan, err := r.Plan(tt.req)
			if tt.wantErr != nil {
				if err == nil {
					t.Errorf("Plan() error = nil, want %v", tt.wantErr)
				} else if !errors.Is(err, tt.wantErr) {
					t.Errorf("Plan() error = %v, want %v", err, tt.wantErr)
				}
				return
			}

			if err != nil {
				t.Errorf("Plan() error = %v, want nil", err)
				return
			}

			if len(plan.Models) != tt.wantLen {
				t.Errorf("Plan() returned %d models, want %d", len(plan.Models), tt.wantLen)
			}

			if len(plan.Models) > 0 && plan.Models[0].Name != tt.wantFirst {
				t.Errorf("Plan() first model = %q, want %q", plan.Models[0].Name, tt.wantFirst)
			}

			// Verify plan is never empty when no error
			if len(plan.Models) == 0 {
				t.Errorf("Plan() returned empty model list without error")
			}
		})
	}
}

func TestPlanner_BuildFallbackChain(t *testing.T) {
	tests := []struct {
		name         string
		cfg          Config
		startModelID string
		wantLen      int
		wantOrder    []string
		wantErr      error
	}{
		{
			name: "single model no fallback",
			cfg: Config{
				DefaultModel: "model-a",
				Models: map[string]ModelConfig{
					"model-a": {
						Enabled:   true,
						Endpoint:  "http://localhost:11434/v1",
						TimeoutMs: 8000,
					},
				},
			},
			startModelID: "model-a",
			wantLen:      1,
			wantOrder:    []string{"model-a"},
			wantErr:      nil,
		},
		{
			name: "two model chain",
			cfg: Config{
				DefaultModel: "model-a",
				Models: map[string]ModelConfig{
					"model-a": {
						Enabled:    true,
						Endpoint:   "http://localhost:11434/v1",
						TimeoutMs:  8000,
						FallbackTo: "model-b",
					},
					"model-b": {
						Enabled:   true,
						Endpoint:  "http://localhost:11435/v1",
						TimeoutMs: 8000,
					},
				},
			},
			startModelID: "model-a",
			wantLen:      2,
			wantOrder:    []string{"model-a", "model-b"},
			wantErr:      nil,
		},
		{
			name: "skip disabled fallback",
			cfg: Config{
				DefaultModel: "model-a",
				Models: map[string]ModelConfig{
					"model-a": {
						Enabled:    true,
						Endpoint:   "http://localhost:11434/v1",
						TimeoutMs:  8000,
						FallbackTo: "model-b",
					},
					"model-b": {
						Enabled:    false,
						Endpoint:   "http://localhost:11435/v1",
						TimeoutMs:  8000,
						FallbackTo: "model-c",
					},
					"model-c": {
						Enabled:   true,
						Endpoint:  "http://localhost:11436/v1",
						TimeoutMs: 8000,
					},
				},
			},
			startModelID: "model-a",
			wantLen:      2,
			wantOrder:    []string{"model-a", "model-c"},
			wantErr:      nil,
		},
		{
			name: "circular fallback detection",
			cfg: Config{
				DefaultModel: "model-a",
				Models: map[string]ModelConfig{
					"model-a": {
						Enabled:    true,
						Endpoint:   "http://localhost:11434/v1",
						TimeoutMs:  8000,
						FallbackTo: "model-b",
					},
					"model-b": {
						Enabled:    true,
						Endpoint:   "http://localhost:11435/v1",
						TimeoutMs:  8000,
						FallbackTo: "model-a",
					},
				},
			},
			startModelID: "model-a",
			wantErr:      ErrInvalidConfig,
		},
		{
			name: "missing fallback model",
			cfg: Config{
				DefaultModel: "model-a",
				Models: map[string]ModelConfig{
					"model-a": {
						Enabled:    true,
						Endpoint:   "http://localhost:11434/v1",
						TimeoutMs:  8000,
						FallbackTo: "nonexistent",
					},
				},
			},
			startModelID: "model-a",
			wantErr:      ErrInvalidConfig,
		},
		{
			name: "start with disabled model",
			cfg: Config{
				DefaultModel: "model-a",
				Models: map[string]ModelConfig{
					"model-a": {
						Enabled:   false,
						Endpoint:  "http://localhost:11434/v1",
						TimeoutMs: 8000,
					},
				},
			},
			startModelID: "model-a",
			wantErr:      ErrNoEnabledModels,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := &planner{cfg: tt.cfg}
			chain, err := p.buildFallbackChain(tt.startModelID)

			if tt.wantErr != nil {
				if err == nil {
					t.Errorf("buildFallbackChain() error = nil, want %v", tt.wantErr)
				} else if !errors.Is(err, tt.wantErr) {
					t.Errorf("buildFallbackChain() error = %v, want %v", err, tt.wantErr)
				}
				return
			}

			if err != nil {
				t.Errorf("buildFallbackChain() error = %v, want nil", err)
				return
			}

			if len(chain) != tt.wantLen {
				t.Errorf("buildFallbackChain() returned %d models, want %d", len(chain), tt.wantLen)
			}

			for i, want := range tt.wantOrder {
				if i >= len(chain) {
					t.Errorf("buildFallbackChain() missing model at position %d", i)
					break
				}
				if chain[i].Name != want {
					t.Errorf("buildFallbackChain() model[%d] = %q, want %q", i, chain[i].Name, want)
				}
			}
		})
	}
}

func TestPlanner_FallbackOrderPreservation(t *testing.T) {
	tests := []struct {
		name          string
		cfg           Config
		req           RouteRequest
		wantFullChain []ModelTarget
	}{
		{
			name: "exact order with all fields preserved",
			cfg: Config{
				DefaultModel: "tier1",
				Models: map[string]ModelConfig{
					"tier1": {
						Enabled:          true,
						Endpoint:         "http://tier1:11434/v1",
						TimeoutMs:        5000,
						MaxPersonaTokens: 2000,
						MaxContextTokens: 1000,
						FallbackTo:       "tier2",
					},
					"tier2": {
						Enabled:          true,
						Endpoint:         "http://tier2:11435/v1",
						TimeoutMs:        6000,
						MaxPersonaTokens: 1500,
						MaxContextTokens: 800,
						FallbackTo:       "tier3",
					},
					"tier3": {
						Enabled:          true,
						Endpoint:         "http://tier3:11436/v1",
						TimeoutMs:        7000,
						MaxPersonaTokens: 1000,
						MaxContextTokens: 500,
					},
				},
			},
			req: RouteRequest{PersonaID: "npc-1", SessionID: "sess-1"},
			wantFullChain: []ModelTarget{
				{
					Name:             "tier1",
					Endpoint:         "http://tier1:11434/v1",
					TimeoutMs:        5000,
					MaxPersonaTokens: 2000,
					MaxContextTokens: 1000,
				},
				{
					Name:             "tier2",
					Endpoint:         "http://tier2:11435/v1",
					TimeoutMs:        6000,
					MaxPersonaTokens: 1500,
					MaxContextTokens: 800,
				},
				{
					Name:             "tier3",
					Endpoint:         "http://tier3:11436/v1",
					TimeoutMs:        7000,
					MaxPersonaTokens: 1000,
					MaxContextTokens: 500,
				},
			},
		},
		{
			name: "chain with disabled middle model skipped",
			cfg: Config{
				DefaultModel: "a",
				Models: map[string]ModelConfig{
					"a": {
						Enabled:    true,
						Endpoint:   "http://a:11434/v1",
						TimeoutMs:  5000,
						FallbackTo: "b",
					},
					"b": {
						Enabled:    false,
						Endpoint:   "http://b:11435/v1",
						TimeoutMs:  6000,
						FallbackTo: "c",
					},
					"c": {
						Enabled:   true,
						Endpoint:  "http://c:11436/v1",
						TimeoutMs: 7000,
					},
				},
			},
			req: RouteRequest{PersonaID: "npc-2", SessionID: "sess-2"},
			wantFullChain: []ModelTarget{
				{
					Name:      "a",
					Endpoint:  "http://a:11434/v1",
					TimeoutMs: 5000,
				},
				{
					Name:      "c",
					Endpoint:  "http://c:11436/v1",
					TimeoutMs: 7000,
				},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, err := New(tt.cfg)
			if err != nil {
				t.Fatalf("New() failed: %v", err)
			}

			plan, err := r.Plan(tt.req)
			if err != nil {
				t.Fatalf("Plan() failed: %v", err)
			}

			if len(plan.Models) != len(tt.wantFullChain) {
				t.Fatalf("Plan() returned %d models, want %d", len(plan.Models), len(tt.wantFullChain))
			}

			for i, want := range tt.wantFullChain {
				got := plan.Models[i]
				if got.Name != want.Name {
					t.Errorf("Model[%d].Name = %q, want %q", i, got.Name, want.Name)
				}
				if got.Endpoint != want.Endpoint {
					t.Errorf("Model[%d].Endpoint = %q, want %q", i, got.Endpoint, want.Endpoint)
				}
				if got.TimeoutMs != want.TimeoutMs {
					t.Errorf("Model[%d].TimeoutMs = %d, want %d", i, got.TimeoutMs, want.TimeoutMs)
				}
				if got.MaxPersonaTokens != want.MaxPersonaTokens {
					t.Errorf("Model[%d].MaxPersonaTokens = %d, want %d", i, got.MaxPersonaTokens, want.MaxPersonaTokens)
				}
				if got.MaxContextTokens != want.MaxContextTokens {
					t.Errorf("Model[%d].MaxContextTokens = %d, want %d", i, got.MaxContextTokens, want.MaxContextTokens)
				}
			}
		})
	}
}

func TestPlanner_EdgeCases(t *testing.T) {
	tests := []struct {
		name    string
		cfg     Config
		req     RouteRequest
		wantErr error
		errMsg  string
	}{
		{
			name: "all fallbacks disabled results in single model",
			cfg: Config{
				DefaultModel: "primary",
				Models: map[string]ModelConfig{
					"primary": {
						Enabled:    true,
						Endpoint:   "http://localhost:11434/v1",
						TimeoutMs:  8000,
						FallbackTo: "disabled1",
					},
					"disabled1": {
						Enabled:    false,
						Endpoint:   "http://localhost:11435/v1",
						TimeoutMs:  8000,
						FallbackTo: "disabled2",
					},
					"disabled2": {
						Enabled:   false,
						Endpoint:  "http://localhost:11436/v1",
						TimeoutMs: 8000,
					},
				},
			},
			req:     RouteRequest{PersonaID: "npc", SessionID: "sess"},
			wantErr: nil,
		},
		{
			name: "long fallback chain",
			cfg: Config{
				DefaultModel: "m1",
				Models: map[string]ModelConfig{
					"m1":  {Enabled: true, Endpoint: "http://localhost:11434/v1", TimeoutMs: 8000, FallbackTo: "m2"},
					"m2":  {Enabled: true, Endpoint: "http://localhost:11435/v1", TimeoutMs: 8000, FallbackTo: "m3"},
					"m3":  {Enabled: true, Endpoint: "http://localhost:11436/v1", TimeoutMs: 8000, FallbackTo: "m4"},
					"m4":  {Enabled: true, Endpoint: "http://localhost:11437/v1", TimeoutMs: 8000, FallbackTo: "m5"},
					"m5":  {Enabled: true, Endpoint: "http://localhost:11438/v1", TimeoutMs: 8000, FallbackTo: "m6"},
					"m6":  {Enabled: true, Endpoint: "http://localhost:11439/v1", TimeoutMs: 8000, FallbackTo: "m7"},
					"m7":  {Enabled: true, Endpoint: "http://localhost:11440/v1", TimeoutMs: 8000, FallbackTo: "m8"},
					"m8":  {Enabled: true, Endpoint: "http://localhost:11441/v1", TimeoutMs: 8000, FallbackTo: "m9"},
					"m9":  {Enabled: true, Endpoint: "http://localhost:11442/v1", TimeoutMs: 8000, FallbackTo: "m10"},
					"m10": {Enabled: true, Endpoint: "http://localhost:11443/v1", TimeoutMs: 8000},
				},
			},
			req:     RouteRequest{PersonaID: "npc", SessionID: "sess"},
			wantErr: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, err := New(tt.cfg)
			if err != nil {
				t.Fatalf("New() failed: %v", err)
			}

			plan, err := r.Plan(tt.req)
			if tt.wantErr != nil {
				if err == nil {
					t.Fatalf("Plan() error = nil, want %v", tt.wantErr)
				}
				if !errors.Is(err, tt.wantErr) {
					t.Errorf("Plan() error = %v, want %v", err, tt.wantErr)
				}
				if tt.errMsg != "" && err.Error() != tt.errMsg {
					t.Errorf("Plan() error message = %q, want %q", err.Error(), tt.errMsg)
				}
				return
			}

			if err != nil {
				t.Fatalf("Plan() unexpected error: %v", err)
			}

			// Verify plan is not empty
			if len(plan.Models) == 0 {
				t.Error("Plan() returned empty model list without error")
			}

			// For long chain test, verify exact count
			if tt.name == "long fallback chain" && len(plan.Models) != 10 {
				t.Errorf("Plan() long chain returned %d models, want 10", len(plan.Models))
			}

			// For all fallbacks disabled, verify only primary returned
			if tt.name == "all fallbacks disabled results in single model" && len(plan.Models) != 1 {
				t.Errorf("Plan() with disabled fallbacks returned %d models, want 1", len(plan.Models))
			}
		})
	}
}

func TestPlanner_ErrorAssertions(t *testing.T) {
	t.Run("validation errors caught by New()", func(t *testing.T) {
		tests := []struct {
			name           string
			cfg            Config
			wantErr        error
			wantErrMessage string
		}{
			{
				name: "missing fallback model",
				cfg: Config{
					DefaultModel: "primary",
					Models: map[string]ModelConfig{
						"primary": {Enabled: true, Endpoint: "http://localhost:11434/v1", TimeoutMs: 8000, FallbackTo: "missing"},
					},
				},
				wantErr:        ErrInvalidConfig,
				wantErrMessage: "invalid router configuration: model \"primary\" fallback references unknown model \"missing\"",
			},
			{
				name: "self-referencing fallback",
				cfg: Config{
					DefaultModel: "self",
					Models: map[string]ModelConfig{
						"self": {Enabled: true, Endpoint: "http://localhost:11434/v1", TimeoutMs: 8000, FallbackTo: "self"},
					},
				},
				wantErr:        ErrInvalidConfig,
				wantErrMessage: "invalid router configuration: model \"self\" fallback references itself",
			},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				r, err := New(tt.cfg)

				if err == nil {
					t.Fatalf("New() error = nil, want %v", tt.wantErr)
				}
				if !errors.Is(err, tt.wantErr) {
					t.Errorf("New() error type = %v, want %v", err, tt.wantErr)
				}
				if err.Error() != tt.wantErrMessage {
					t.Errorf("New() error message = %q, want %q", err.Error(), tt.wantErrMessage)
				}
				if r != nil {
					t.Errorf("New() with error returned non-nil router")
				}
			})
		}
	})

	t.Run("runtime errors caught by Plan()", func(t *testing.T) {
		// Circular fallback passes validation but fails during Plan()
		cfg := Config{
			DefaultModel: "a",
			Models: map[string]ModelConfig{
				"a": {Enabled: true, Endpoint: "http://localhost:11434/v1", TimeoutMs: 8000, FallbackTo: "b"},
				"b": {Enabled: true, Endpoint: "http://localhost:11435/v1", TimeoutMs: 8000, FallbackTo: "c"},
				"c": {Enabled: true, Endpoint: "http://localhost:11436/v1", TimeoutMs: 8000, FallbackTo: "a"},
			},
		}

		r, err := New(cfg)
		if err != nil {
			t.Fatalf("New() unexpected error: %v", err)
		}
		if r == nil {
			t.Fatal("New() returned nil router without error")
		}

		plan, err := r.Plan(RouteRequest{PersonaID: "npc", SessionID: "sess"})

		// Verify circular fallback error
		if err == nil {
			t.Fatal("Plan() error = nil, want circular fallback error")
		}
		if !errors.Is(err, ErrInvalidConfig) {
			t.Errorf("Plan() error type = %v, want %v", err, ErrInvalidConfig)
		}
		wantMsg := "invalid router configuration: circular fallback detected at model \"a\""
		if err.Error() != wantMsg {
			t.Errorf("Plan() error message = %q, want %q", err.Error(), wantMsg)
		}
		if len(plan.Models) != 0 {
			t.Errorf("Plan() with error returned %d models, want 0", len(plan.Models))
		}
	})
}

func TestPlanner_Deterministic(t *testing.T) {
	cfg := Config{
		DefaultModel: "qwen2.5:3b",
		Models: map[string]ModelConfig{
			"qwen2.5:3b": {
				Enabled:          true,
				Endpoint:         "http://localhost:11434/v1",
				TimeoutMs:        8000,
				MaxPersonaTokens: 2048,
				MaxContextTokens: 1024,
			},
		},
	}

	r, err := New(cfg)
	if err != nil {
		t.Fatalf("New() failed: %v", err)
	}

	req := RouteRequest{PersonaID: "shopkeeper", SessionID: "sess-123"}

	// Call Plan() multiple times and verify identical results
	var firstPlan RoutePlan
	for i := 0; i < 10; i++ {
		plan, err := r.Plan(req)
		if err != nil {
			t.Fatalf("Plan() iteration %d failed: %v", i, err)
		}

		if i == 0 {
			firstPlan = plan
		} else {
			if len(plan.Models) != len(firstPlan.Models) {
				t.Errorf("Plan() iteration %d returned different model count", i)
			}
			for j := range plan.Models {
				if plan.Models[j].Name != firstPlan.Models[j].Name {
					t.Errorf("Plan() iteration %d returned different model at position %d", i, j)
				}
			}
		}
	}
}
