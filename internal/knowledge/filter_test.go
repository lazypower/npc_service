package knowledge

import (
	"testing"
)

func TestNPCKnowledgeConfig_Normalize(t *testing.T) {
	tests := []struct {
		name     string
		input    NPCKnowledgeConfig
		expected NPCKnowledgeConfig
	}{
		{
			name:  "empty config gets defaults",
			input: NPCKnowledgeConfig{},
			expected: NPCKnowledgeConfig{
				DefaultLevel: TierPublic,
				Worldview:    WorldviewModern,
			},
		},
		{
			name: "legacy rumors tier normalized to private",
			input: NPCKnowledgeConfig{
				DefaultLevel: TierRumors,
				Entities: []NPCEntityAccess{
					{EntityID: "test", Level: TierRumors},
				},
			},
			expected: NPCKnowledgeConfig{
				DefaultLevel: TierPrivate,
				Worldview:    WorldviewModern,
				Entities: []NPCEntityAccess{
					{EntityID: "test", Level: TierPrivate},
				},
			},
		},
		{
			name: "secret is now a distinct tier (KAC v1.1)",
			input: NPCKnowledgeConfig{
				DefaultLevel: TierSecret,
				Entities: []NPCEntityAccess{
					{EntityID: "test", Level: TierSecret},
				},
			},
			expected: NPCKnowledgeConfig{
				DefaultLevel: TierSecret,
				Worldview:    WorldviewModern,
				Entities: []NPCEntityAccess{
					{EntityID: "test", Level: TierSecret},
				},
			},
		},
		{
			name: "legacy worldview pre-modern normalized to ancient",
			input: NPCKnowledgeConfig{
				DefaultLevel: TierInsider,
				Worldview:    WorldviewPreModern,
				Entities: []NPCEntityAccess{
					{EntityID: "entity1", Level: TierPublic},
					{EntityID: "entity2", Level: TierForbidden},
				},
			},
			expected: NPCKnowledgeConfig{
				DefaultLevel: TierInsider,
				Worldview:    WorldviewAncient,
				Entities: []NPCEntityAccess{
					{EntityID: "entity1", Level: TierPublic},
					{EntityID: "entity2", Level: TierForbidden},
				},
			},
		},
		{
			name: "legacy worldview isolated normalized to local",
			input: NPCKnowledgeConfig{
				Worldview: WorldviewIsolated,
			},
			expected: NPCKnowledgeConfig{
				DefaultLevel: TierPublic,
				Worldview:    WorldviewLocal,
			},
		},
		{
			name: "legacy worldview omniscient normalized to modern",
			input: NPCKnowledgeConfig{
				Worldview: WorldviewOmniscient,
			},
			expected: NPCKnowledgeConfig{
				DefaultLevel: TierPublic,
				Worldview:    WorldviewModern,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := tt.input
			cfg.Normalize()

			if cfg.DefaultLevel != tt.expected.DefaultLevel {
				t.Errorf("DefaultLevel = %q, want %q", cfg.DefaultLevel, tt.expected.DefaultLevel)
			}
			if cfg.Worldview != tt.expected.Worldview {
				t.Errorf("Worldview = %q, want %q", cfg.Worldview, tt.expected.Worldview)
			}
			if len(cfg.Entities) != len(tt.expected.Entities) {
				t.Errorf("Entities len = %d, want %d", len(cfg.Entities), len(tt.expected.Entities))
			}
			for i := range cfg.Entities {
				if cfg.Entities[i].Level != tt.expected.Entities[i].Level {
					t.Errorf("Entities[%d].Level = %q, want %q", i, cfg.Entities[i].Level, tt.expected.Entities[i].Level)
				}
			}
		})
	}
}

func TestFilter_GetAccessLevel(t *testing.T) {
	tests := []struct {
		name     string
		config   *NPCKnowledgeConfig
		entity   *Entity
		expected KnowledgeTier
	}{
		{
			name:     "nil config returns default tier",
			config:   nil,
			entity:   &Entity{ID: "test"},
			expected: TierPublic,
		},
		{
			name: "explicit entity access",
			config: &NPCKnowledgeConfig{
				DefaultLevel: TierPublic,
				Entities: []NPCEntityAccess{
					{EntityID: "special", Level: TierInsider},
				},
			},
			entity:   &Entity{ID: "special"},
			expected: TierInsider,
		},
		{
			name: "entity access by graph ID",
			config: &NPCKnowledgeConfig{
				DefaultLevel: TierPublic,
				Entities: []NPCEntityAccess{
					{EntityID: "graph-123", Level: TierPrivate},
				},
			},
			entity:   &Entity{ID: "test", GraphEntityID: "graph-123"},
			expected: TierPrivate,
		},
		{
			name: "fallback to default level",
			config: &NPCKnowledgeConfig{
				DefaultLevel: TierInsider,
				Entities: []NPCEntityAccess{
					{EntityID: "other", Level: TierForbidden},
				},
			},
			entity:   &Entity{ID: "not-listed"},
			expected: TierInsider,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			filter := NewFilter(tt.config, TierPublic)
			got := filter.GetAccessLevel(tt.entity)
			if got != tt.expected {
				t.Errorf("GetAccessLevel() = %q, want %q", got, tt.expected)
			}
		})
	}
}

func TestFilter_FilterFacts_WorldviewBlind(t *testing.T) {
	config := &NPCKnowledgeConfig{
		DefaultLevel: TierPublic,
		Worldview:    WorldviewBlind,
	}

	filter := NewFilter(config, TierPublic)

	entity := &Entity{
		ID: "test",
		CanonicalFacts: []Fact{
			{ID: "fact-1", Text: "A public fact", Tier: "public"},
		},
	}

	facts := filter.FilterFacts(entity)
	if len(facts) != 0 {
		t.Errorf("Blind worldview should return no facts, got %d", len(facts))
	}
}

func TestFilter_FilterFacts_ForbiddenDefault(t *testing.T) {
	config := &NPCKnowledgeConfig{
		DefaultLevel: TierForbidden,
		Entities: []NPCEntityAccess{
			{EntityID: "allowed", Level: TierPublic},
		},
	}

	filter := NewFilter(config, TierPublic)

	// Entity not in explicit list - should get nothing
	unlisted := &Entity{
		ID: "unlisted",
		CanonicalFacts: []Fact{
			{ID: "fact-1", Text: "A public fact", Tier: "public"},
		},
	}
	facts := filter.FilterFacts(unlisted)
	if len(facts) != 0 {
		t.Errorf("Forbidden default should block unlisted entities, got %d facts", len(facts))
	}

	// Entity in explicit list - should get facts
	allowed := &Entity{
		ID: "allowed",
		CanonicalFacts: []Fact{
			{ID: "fact-1", Text: "A public fact", Tier: "public"},
		},
	}
	facts = filter.FilterFacts(allowed)
	if len(facts) != 1 {
		t.Errorf("Allowed entity should get facts, got %d", len(facts))
	}
}

func TestFilter_IsFactAllowed_EntityWhitelist(t *testing.T) {
	config := &NPCKnowledgeConfig{
		DefaultLevel: TierPublic,
		Entities: []NPCEntityAccess{
			{
				EntityID:     "test",
				Level:        TierPublic,
				AllowedFacts: []string{"allowed-fact"},
			},
		},
	}

	filter := NewFilter(config, TierPublic)
	entity := &Entity{ID: "test"}

	// Allowed fact
	allowed := &Fact{ID: "allowed-fact", Text: "Allowed"}
	if !filter.IsFactAllowed(entity, allowed) {
		t.Error("Fact in whitelist should be allowed")
	}

	// Not in whitelist
	denied := &Fact{ID: "other-fact", Text: "Other"}
	if filter.IsFactAllowed(entity, denied) {
		t.Error("Fact not in whitelist should be denied")
	}
}

func TestFilter_IsFactAllowed_EntityDeny(t *testing.T) {
	// Test with KAC v1.1 Deny field
	config := &NPCKnowledgeConfig{
		DefaultLevel: TierPublic,
		Entities: []NPCEntityAccess{
			{
				EntityID: "test",
				Level:    TierPublic,
				Deny:     []string{"secret-fact"},
			},
		},
	}

	filter := NewFilter(config, TierPublic)
	entity := &Entity{ID: "test"}

	// Denied fact
	denied := &Fact{ID: "secret-fact", Text: "Secret"}
	if filter.IsFactAllowed(entity, denied) {
		t.Error("Fact in deny list should be forbidden")
	}

	// Not in deny list
	allowed := &Fact{ID: "other-fact", Text: "Other"}
	if !filter.IsFactAllowed(entity, allowed) {
		t.Error("Fact not in deny list should be allowed")
	}
}

func TestFilter_IsFactAllowed_LegacyForbiddenFacts(t *testing.T) {
	// Test backward compatibility with legacy ForbiddenFacts field
	config := &NPCKnowledgeConfig{
		DefaultLevel: TierPublic,
		Entities: []NPCEntityAccess{
			{
				EntityID:       "test",
				Level:          TierPublic,
				ForbiddenFacts: []string{"legacy-secret"},
			},
		},
	}

	filter := NewFilter(config, TierPublic)
	entity := &Entity{ID: "test"}

	// Legacy forbidden fact
	forbidden := &Fact{ID: "legacy-secret", Text: "Secret"}
	if filter.IsFactAllowed(entity, forbidden) {
		t.Error("Fact in legacy forbidden_facts should be denied")
	}
}

func TestFilter_IsFactAllowed_RuleDeny(t *testing.T) {
	config := &NPCKnowledgeConfig{
		DefaultLevel: TierPublic,
		Rules: []NPCKnowledgeRule{
			{
				MatchWorld: []string{"thren"},
				Deny:       []string{"deep-secret"},
			},
		},
	}

	filter := NewFilter(config, TierPublic)
	entity := &Entity{ID: "test", World: "thren"}

	// Denied by rule
	denied := &Fact{ID: "deep-secret", Text: "Secret"}
	if filter.IsFactAllowed(entity, denied) {
		t.Error("Fact matching deny rule should be forbidden")
	}

	// Not denied
	allowed := &Fact{ID: "public-info", Text: "Public"}
	if !filter.IsFactAllowed(entity, allowed) {
		t.Error("Fact not matching deny rule should be allowed")
	}
}

func TestFilter_IsFactAllowed_RuleAllow(t *testing.T) {
	config := &NPCKnowledgeConfig{
		DefaultLevel: TierPublic,
		Rules: []NPCKnowledgeRule{
			{
				MatchTags: []string{"ancient"},
				Allow:     []string{"origin-story"},
			},
		},
	}

	filter := NewFilter(config, TierPublic)
	entity := &Entity{ID: "test", Tags: []string{"ancient", "mystical"}}

	// Explicitly allowed by rule
	allowed := &Fact{ID: "origin-story", Text: "Origin"}
	if !filter.IsFactAllowed(entity, allowed) {
		t.Error("Fact matching allow rule should be allowed")
	}
}

func TestLegacyNPCKnowledgeRule_ToSchemaV1(t *testing.T) {
	tests := []struct {
		name     string
		legacy   LegacyNPCKnowledgeRule
		expected NPCKnowledgeRule
	}{
		{
			name: "single match_world",
			legacy: LegacyNPCKnowledgeRule{
				MatchWorld: "thren",
				Level:      TierPrivate,
			},
			expected: NPCKnowledgeRule{
				MatchWorld: []string{"thren"},
				Allow:      []string{"private"},
			},
		},
		{
			name: "match_category and match_domain",
			legacy: LegacyNPCKnowledgeRule{
				MatchCategory: "locations",
				MatchDomain:   "geography",
				Level:         TierPublic,
			},
			expected: NPCKnowledgeRule{
				MatchWorld: []string{"locations", "geography"},
				Allow:      []string{"public"},
			},
		},
		{
			name: "legacy rumors tier",
			legacy: LegacyNPCKnowledgeRule{
				MatchWorld: "test",
				Level:      TierRumors,
			},
			expected: NPCKnowledgeRule{
				MatchWorld: []string{"test"},
				Allow:      []string{"private"}, // rumors normalized to private
			},
		},
		{
			name: "match_tags preserved",
			legacy: LegacyNPCKnowledgeRule{
				MatchTags: []string{"ancient", "mystical"},
				Level:     TierInsider,
			},
			expected: NPCKnowledgeRule{
				MatchTags: []string{"ancient", "mystical"},
				Allow:     []string{"insider"},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.legacy.ToSchemaV1()

			if len(got.MatchWorld) != len(tt.expected.MatchWorld) {
				t.Errorf("MatchWorld len = %d, want %d", len(got.MatchWorld), len(tt.expected.MatchWorld))
			}
			for i := range got.MatchWorld {
				if got.MatchWorld[i] != tt.expected.MatchWorld[i] {
					t.Errorf("MatchWorld[%d] = %q, want %q", i, got.MatchWorld[i], tt.expected.MatchWorld[i])
				}
			}
			if len(got.Allow) != len(tt.expected.Allow) {
				t.Errorf("Allow len = %d, want %d", len(got.Allow), len(tt.expected.Allow))
			}
			for i := range got.Allow {
				if got.Allow[i] != tt.expected.Allow[i] {
					t.Errorf("Allow[%d] = %q, want %q", i, got.Allow[i], tt.expected.Allow[i])
				}
			}
			if len(got.MatchTags) != len(tt.expected.MatchTags) {
				t.Errorf("MatchTags len = %d, want %d", len(got.MatchTags), len(tt.expected.MatchTags))
			}
		})
	}
}

func TestValidateTier(t *testing.T) {
	tests := []struct {
		tier  KnowledgeTier
		valid bool
	}{
		// KAC v1.1 canonical (5-level hierarchy)
		{TierPublic, true},
		{TierPrivate, true},
		{TierInsider, true},
		{TierSecret, true},
		{TierForbidden, true},
		// Legacy alias (accepted for backward compat)
		{TierRumors, true},
		// Invalid
		{"unknown", false},
		{"", false},
	}

	for _, tt := range tests {
		t.Run(string(tt.tier), func(t *testing.T) {
			got := ValidateTier(tt.tier)
			if got != tt.valid {
				t.Errorf("ValidateTier(%q) = %v, want %v", tt.tier, got, tt.valid)
			}
		})
	}
}

func TestValidateWorldview(t *testing.T) {
	tests := []struct {
		wv    Worldview
		valid bool
	}{
		// KAC v1.1 canonical
		{WorldviewModern, true},
		{WorldviewAncient, true},
		{WorldviewTimeless, true},
		{WorldviewLocal, true},
		{WorldviewBlind, true},
		// Legacy aliases (accepted for backward compat)
		{WorldviewPreModern, true},
		{WorldviewIsolated, true},
		{WorldviewOmniscient, true},
		// Valid empty (defaults to modern)
		{"", true},
		// Invalid
		{"unknown", false},
	}

	for _, tt := range tests {
		t.Run(string(tt.wv), func(t *testing.T) {
			got := ValidateWorldview(tt.wv)
			if got != tt.valid {
				t.Errorf("ValidateWorldview(%q) = %v, want %v", tt.wv, got, tt.valid)
			}
		})
	}
}

func TestFilter_KACPriorityOrder(t *testing.T) {
	// Test KAC v1.1 priority: rule allow > entity allow > worldview > entity deny > rule deny
	config := &NPCKnowledgeConfig{
		DefaultLevel: TierPublic,
		Worldview:    WorldviewBlind, // Would block everything
		Entities: []NPCEntityAccess{
			{
				EntityID:     "test",
				Level:        TierPublic,
				AllowedFacts: []string{"entity-allowed"},
				Deny:         []string{"entity-denied"},
			},
		},
		Rules: []NPCKnowledgeRule{
			{
				MatchWorld: []string{"test-world"},
				Allow:      []string{"rule-allowed"},
				Deny:       []string{"rule-denied"},
			},
		},
	}

	filter := NewFilter(config, TierPublic)
	entity := &Entity{ID: "test", World: "test-world"}

	// Priority 2: Rule allow beats worldview blind
	ruleAllowed := &Fact{ID: "rule-allowed", Text: "Rule allowed"}
	if !filter.IsFactAllowed(entity, ruleAllowed) {
		t.Error("Rule allow should beat worldview blind")
	}

	// Priority 3: Entity allow beats worldview blind
	entityAllowed := &Fact{ID: "entity-allowed", Text: "Entity allowed"}
	if !filter.IsFactAllowed(entity, entityAllowed) {
		t.Error("Entity allow should beat worldview blind")
	}

	// Priority 4: Worldview blind blocks unlisted facts
	unlisted := &Fact{ID: "random-fact", Text: "Random"}
	if filter.IsFactAllowed(entity, unlisted) {
		t.Error("Worldview blind should block unlisted facts")
	}

	// Priority 5: Entity deny blocks fact
	entityDenied := &Fact{ID: "entity-denied", Text: "Entity denied"}
	if filter.IsFactAllowed(entity, entityDenied) {
		t.Error("Entity deny should block fact")
	}

	// Priority 6: Rule deny blocks fact
	ruleDenied := &Fact{ID: "rule-denied", Text: "Rule denied"}
	if filter.IsFactAllowed(entity, ruleDenied) {
		t.Error("Rule deny should block fact")
	}
}
