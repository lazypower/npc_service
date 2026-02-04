package loreengine

import (
	"errors"
	"testing"
)

func TestValidateEntity(t *testing.T) {
	tests := []struct {
		name      string
		entity    Entity
		wantErr   error
		wantNil   bool
	}{
		{
			name: "valid entity",
			entity: Entity{
				ID:            "beshat",
				Name:          "Beshat",
				GraphEntityID: "ent_abc123",
				Category:      "group",
				Summary:       EntitySummary{OneLiner: "A faction of ironworkers"},
				CanonicalFacts: []CanonicalFact{
					{ID: "beshat-001", Text: "The Beshat are ironworkers", GraphClaimID: "claim_123"},
				},
			},
			wantNil: true,
		},
		{
			name: "missing ID",
			entity: Entity{
				Name:          "Beshat",
				GraphEntityID: "ent_abc123",
				Category:      "group",
				Summary:       EntitySummary{OneLiner: "A faction"},
				CanonicalFacts: []CanonicalFact{
					{ID: "beshat-001", Text: "Fact", GraphClaimID: "claim_123"},
				},
			},
			wantErr: ErrMissingID,
		},
		{
			name: "missing name",
			entity: Entity{
				ID:            "beshat",
				GraphEntityID: "ent_abc123",
				Category:      "group",
				Summary:       EntitySummary{OneLiner: "A faction"},
				CanonicalFacts: []CanonicalFact{
					{ID: "beshat-001", Text: "Fact", GraphClaimID: "claim_123"},
				},
			},
			wantErr: ErrMissingName,
		},
		{
			name: "missing graph entity ID",
			entity: Entity{
				ID:       "beshat",
				Name:     "Beshat",
				Category: "group",
				Summary:  EntitySummary{OneLiner: "A faction"},
				CanonicalFacts: []CanonicalFact{
					{ID: "beshat-001", Text: "Fact", GraphClaimID: "claim_123"},
				},
			},
			wantErr: ErrMissingGraphEntityID,
		},
		{
			name: "missing category",
			entity: Entity{
				ID:            "beshat",
				Name:          "Beshat",
				GraphEntityID: "ent_abc123",
				Summary:       EntitySummary{OneLiner: "A faction"},
				CanonicalFacts: []CanonicalFact{
					{ID: "beshat-001", Text: "Fact", GraphClaimID: "claim_123"},
				},
			},
			wantErr: ErrMissingCategory,
		},
		{
			name: "entity with no facts passes validation (filtered upstream)",
			entity: Entity{
				ID:             "beshat",
				Name:           "Beshat",
				GraphEntityID:  "ent_abc123",
				Category:       "group",
				Summary:        EntitySummary{OneLiner: "A faction"},
				CanonicalFacts: []CanonicalFact{},
			},
			wantNil: true, // No facts is not a validation error - pruned upstream
		},
		{
			name: "entity with empty summary passes validation",
			entity: Entity{
				ID:            "beshat",
				Name:          "Beshat",
				GraphEntityID: "ent_abc123",
				Category:      "group",
				Summary:       EntitySummary{OneLiner: ""},
				CanonicalFacts: []CanonicalFact{
					{ID: "beshat-001", Text: "Fact", GraphClaimID: "claim_123"},
				},
			},
			wantNil: true, // Empty summary is not a validation error
		},
		{
			name: "invalid fact - missing text",
			entity: Entity{
				ID:            "beshat",
				Name:          "Beshat",
				GraphEntityID: "ent_abc123",
				Category:      "group",
				Summary:       EntitySummary{OneLiner: "A faction"},
				CanonicalFacts: []CanonicalFact{
					{ID: "beshat-001", Text: "", GraphClaimID: "claim_123"},
				},
			},
			wantErr: ErrInvalidFact,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateEntity(&tt.entity)
			if tt.wantNil {
				if err != nil {
					t.Errorf("ValidateEntity() = %v, want nil", err)
				}
				return
			}
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("ValidateEntity() = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestValidateEntities(t *testing.T) {
	valid := Entity{
		ID:            "test",
		Name:          "Test",
		GraphEntityID: "ent_123",
		Category:      "group",
		Summary:       EntitySummary{OneLiner: "A test entity"},
		CanonicalFacts: []CanonicalFact{
			{ID: "test-001", Text: "Test fact", GraphClaimID: "claim_123"},
		},
	}

	entityNoFacts := Entity{
		ID:             "empty",
		Name:           "Empty",
		GraphEntityID:  "ent_456",
		Category:       "group",
		Summary:        EntitySummary{OneLiner: "Empty entity"},
		CanonicalFacts: []CanonicalFact{}, // No facts - but still passes validation
	}

	invalidMissingID := Entity{
		Name:          "NoID",
		GraphEntityID: "ent_789",
		Category:      "group",
		Summary:       EntitySummary{OneLiner: "No ID"},
		CanonicalFacts: []CanonicalFact{
			{ID: "test-001", Text: "Test fact", GraphClaimID: "claim_123"},
		},
	}

	t.Run("all valid", func(t *testing.T) {
		errs := ValidateEntities([]Entity{valid, valid})
		if len(errs) != 0 {
			t.Errorf("ValidateEntities() returned %d errors, want 0", len(errs))
		}
	})

	t.Run("entity without facts passes validation", func(t *testing.T) {
		// No facts is not a validation error - entities are filtered upstream
		errs := ValidateEntities([]Entity{valid, entityNoFacts})
		if len(errs) != 0 {
			t.Errorf("ValidateEntities() returned %d errors, want 0", len(errs))
		}
	})

	t.Run("schema error fails validation", func(t *testing.T) {
		errs := ValidateEntities([]Entity{valid, invalidMissingID})
		if len(errs) != 1 {
			t.Errorf("ValidateEntities() returned %d errors, want 1", len(errs))
		}
	})
}

func TestIsEntityUsable(t *testing.T) {
	tests := []struct {
		name   string
		entity Entity
		want   bool
	}{
		{
			name: "usable entity",
			entity: Entity{
				Summary:        EntitySummary{OneLiner: "Has summary"},
				CanonicalFacts: []CanonicalFact{{ID: "f1", Text: "fact"}},
			},
			want: true,
		},
		{
			name: "no facts",
			entity: Entity{
				Summary:        EntitySummary{OneLiner: "Has summary"},
				CanonicalFacts: []CanonicalFact{},
			},
			want: false,
		},
		{
			name: "no summary",
			entity: Entity{
				Summary:        EntitySummary{OneLiner: ""},
				CanonicalFacts: []CanonicalFact{{ID: "f1", Text: "fact"}},
			},
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := IsEntityUsable(&tt.entity); got != tt.want {
				t.Errorf("IsEntityUsable() = %v, want %v", got, tt.want)
			}
		})
	}
}
