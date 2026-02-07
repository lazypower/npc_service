package registry

import (
	"testing"

	"npc_service/internal/knowledge"
)

func TestGetKnowledgeConfig(t *testing.T) {
	tests := []struct {
		name        string
		frontmatter map[string]any
		wantNil     bool
		checkFunc   func(*testing.T, *knowledge.NPCKnowledgeConfig)
	}{
		{
			name:        "no knowledge field returns nil",
			frontmatter: map[string]any{"id": "test"},
			wantNil:     true,
		},
		{
			name: "empty knowledge object",
			frontmatter: map[string]any{
				"id":        "test",
				"knowledge": map[string]any{},
			},
			wantNil: false,
			checkFunc: func(t *testing.T, cfg *knowledge.NPCKnowledgeConfig) {
				// Should be normalized with defaults
				if cfg.DefaultLevel != knowledge.TierPublic {
					t.Errorf("DefaultLevel = %q, want %q", cfg.DefaultLevel, knowledge.TierPublic)
				}
				if cfg.Worldview != knowledge.WorldviewModern {
					t.Errorf("Worldview = %q, want %q", cfg.Worldview, knowledge.WorldviewModern)
				}
			},
		},
		{
			name: "schema v1 knowledge config",
			frontmatter: map[string]any{
				"id": "test",
				"knowledge": map[string]any{
					"default_level": "insider",
					"worldview":     "pre-modern",
					"entities": []any{
						map[string]any{
							"entity_id": "crystal_caves",
							"level":     "insider",
						},
					},
				},
			},
			wantNil: false,
			checkFunc: func(t *testing.T, cfg *knowledge.NPCKnowledgeConfig) {
				if cfg.DefaultLevel != knowledge.TierInsider {
					t.Errorf("DefaultLevel = %q, want %q", cfg.DefaultLevel, knowledge.TierInsider)
				}
				// pre-modern normalizes to ancient per KAC v1.1
				if cfg.Worldview != knowledge.WorldviewAncient {
					t.Errorf("Worldview = %q, want %q", cfg.Worldview, knowledge.WorldviewAncient)
				}
				if len(cfg.Entities) != 1 {
					t.Errorf("Entities len = %d, want 1", len(cfg.Entities))
				}
				if len(cfg.Entities) > 0 && cfg.Entities[0].EntityID != "crystal_caves" {
					t.Errorf("Entities[0].EntityID = %q, want crystal_caves", cfg.Entities[0].EntityID)
				}
			},
		},
		{
			name: "legacy tier values normalized",
			frontmatter: map[string]any{
				"id": "test",
				"knowledge": map[string]any{
					"default_level": "rumors",
					"entities": []any{
						map[string]any{
							"entity_id": "test",
							"level":     "secret",
						},
					},
				},
			},
			wantNil: false,
			checkFunc: func(t *testing.T, cfg *knowledge.NPCKnowledgeConfig) {
				// KAC v1.1: rumors -> private (legacy alias)
				if cfg.DefaultLevel != knowledge.TierPrivate {
					t.Errorf("DefaultLevel = %q, want %q (normalized from rumors)", cfg.DefaultLevel, knowledge.TierPrivate)
				}
				// KAC v1.1: secret is now a valid tier (not legacy), should remain unchanged
				if len(cfg.Entities) > 0 && cfg.Entities[0].Level != knowledge.TierSecret {
					t.Errorf("Entities[0].Level = %q, want %q", cfg.Entities[0].Level, knowledge.TierSecret)
				}
			},
		},
		{
			name: "rules with allow/deny",
			frontmatter: map[string]any{
				"id": "test",
				"knowledge": map[string]any{
					"rules": []any{
						map[string]any{
							"match_world": []any{"thren"},
							"allow":       []any{"deep_history"},
							"deny":        []any{"forbidden_secrets"},
						},
					},
				},
			},
			wantNil: false,
			checkFunc: func(t *testing.T, cfg *knowledge.NPCKnowledgeConfig) {
				if len(cfg.Rules) != 1 {
					t.Fatalf("Rules len = %d, want 1", len(cfg.Rules))
				}
				rule := cfg.Rules[0]
				if len(rule.MatchWorld) != 1 || rule.MatchWorld[0] != "thren" {
					t.Errorf("MatchWorld = %v, want [thren]", rule.MatchWorld)
				}
				if len(rule.Allow) != 1 || rule.Allow[0] != "deep_history" {
					t.Errorf("Allow = %v, want [deep_history]", rule.Allow)
				}
				if len(rule.Deny) != 1 || rule.Deny[0] != "forbidden_secrets" {
					t.Errorf("Deny = %v, want [forbidden_secrets]", rule.Deny)
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			persona := Persona{
				ID:          "test",
				Frontmatter: tt.frontmatter,
			}
			cfg := GetKnowledgeConfig(persona)
			if tt.wantNil {
				if cfg != nil {
					t.Error("Expected nil config")
				}
				return
			}
			if cfg == nil {
				t.Fatal("Expected non-nil config")
			}
			if tt.checkFunc != nil {
				tt.checkFunc(t, cfg)
			}
		})
	}
}

func TestGetTags(t *testing.T) {
	tests := []struct {
		name        string
		frontmatter map[string]any
		expected    []string
	}{
		{
			name:        "no tags field",
			frontmatter: map[string]any{"id": "test"},
			expected:    nil,
		},
		{
			name: "empty tags",
			frontmatter: map[string]any{
				"id":   "test",
				"tags": []any{},
			},
			expected: []string{},
		},
		{
			name: "tags from yaml []any",
			frontmatter: map[string]any{
				"id":   "test",
				"tags": []any{"ancient", "knowledge", "oracle"},
			},
			expected: []string{"ancient", "knowledge", "oracle"},
		},
		{
			name: "tags as []string",
			frontmatter: map[string]any{
				"id":   "test",
				"tags": []string{"tag1", "tag2"},
			},
			expected: []string{"tag1", "tag2"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			persona := Persona{
				ID:          "test",
				Frontmatter: tt.frontmatter,
			}
			got := GetTags(persona)
			if len(got) != len(tt.expected) {
				t.Errorf("GetTags() len = %d, want %d", len(got), len(tt.expected))
				return
			}
			for i := range got {
				if got[i] != tt.expected[i] {
					t.Errorf("GetTags()[%d] = %q, want %q", i, got[i], tt.expected[i])
				}
			}
		})
	}
}

func TestValidateKnowledgeConfig(t *testing.T) {
	tests := []struct {
		name    string
		config  *knowledge.NPCKnowledgeConfig
		wantErr bool
	}{
		{
			name:    "nil config is valid",
			config:  nil,
			wantErr: false,
		},
		{
			name:    "empty config is valid",
			config:  &knowledge.NPCKnowledgeConfig{},
			wantErr: false,
		},
		{
			name: "valid schema v1 config",
			config: &knowledge.NPCKnowledgeConfig{
				DefaultLevel: knowledge.TierInsider,
				Worldview:    knowledge.WorldviewPreModern,
				Entities: []knowledge.NPCEntityAccess{
					{EntityID: "test", Level: knowledge.TierPublic},
				},
			},
			wantErr: false,
		},
		{
			name: "invalid default_level",
			config: &knowledge.NPCKnowledgeConfig{
				DefaultLevel: "invalid_tier",
			},
			wantErr: true,
		},
		{
			name: "invalid worldview",
			config: &knowledge.NPCKnowledgeConfig{
				Worldview: "invalid_worldview",
			},
			wantErr: true,
		},
		{
			name: "entity missing entity_id",
			config: &knowledge.NPCKnowledgeConfig{
				Entities: []knowledge.NPCEntityAccess{
					{EntityID: "", Level: knowledge.TierPublic},
				},
			},
			wantErr: true,
		},
		{
			name: "entity missing level",
			config: &knowledge.NPCKnowledgeConfig{
				Entities: []knowledge.NPCEntityAccess{
					{EntityID: "test", Level: ""},
				},
			},
			wantErr: true,
		},
		{
			name: "entity invalid level",
			config: &knowledge.NPCKnowledgeConfig{
				Entities: []knowledge.NPCEntityAccess{
					{EntityID: "test", Level: "invalid"},
				},
			},
			wantErr: true,
		},
		{
			name: "legacy tiers are valid",
			config: &knowledge.NPCKnowledgeConfig{
				DefaultLevel: knowledge.TierRumors,
				Entities: []knowledge.NPCEntityAccess{
					{EntityID: "test", Level: knowledge.TierSecret},
				},
			},
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateKnowledgeConfig(tt.config)
			if (err != nil) != tt.wantErr {
				t.Errorf("ValidateKnowledgeConfig() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestValidatePersonaBody(t *testing.T) {
	tests := []struct {
		name    string
		body    string
		wantErr bool
	}{
		{
			name:    "empty body is invalid",
			body:    "",
			wantErr: true,
		},
		{
			name:    "non-empty body is valid",
			body:    "You are a test NPC.",
			wantErr: false,
		},
		{
			name:    "whitespace-only is valid (body was trimmed earlier)",
			body:    "   ",
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidatePersonaBody(tt.body)
			if (err != nil) != tt.wantErr {
				t.Errorf("ValidatePersonaBody() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}
