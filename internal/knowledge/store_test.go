package knowledge

import (
	"testing"
)

func TestStore_AddAndGet(t *testing.T) {
	store := NewStore(DefaultStoreConfig())

	entity := &Entity{
		ID:            "beshat",
		Name:          "The Beshat",
		GraphEntityID: "1302d1e493162b98",
		Category:      "group",
		Domain:        "factions",
		CanonicalFacts: []Fact{
			{ID: "beshat-001", Text: "The Beshat are ironworkers", GraphClaimID: "claim-001"},
			{ID: "beshat-002", Text: "They live in mountains", GraphClaimID: "claim-002"},
		},
	}

	store.Add(entity)

	// Test GetByGraphID
	e, ok := store.GetByGraphID("1302d1e493162b98")
	if !ok {
		t.Fatal("GetByGraphID failed")
	}
	if e.ID != "beshat" {
		t.Errorf("Expected ID 'beshat', got %q", e.ID)
	}

	// Test GetBySlug
	e, ok = store.GetBySlug("beshat")
	if !ok {
		t.Fatal("GetBySlug failed")
	}
	if e.Name != "The Beshat" {
		t.Errorf("Expected Name 'The Beshat', got %q", e.Name)
	}

	// Test GetByName (case-insensitive)
	e, ok = store.GetByName("the beshat")
	if !ok {
		t.Fatal("GetByName failed")
	}
	if e.GraphEntityID != "1302d1e493162b98" {
		t.Errorf("Wrong entity returned")
	}

	// Test counts
	if store.Count() != 1 {
		t.Errorf("Expected 1 entity, got %d", store.Count())
	}
	if store.FactCount() != 2 {
		t.Errorf("Expected 2 facts, got %d", store.FactCount())
	}
}

func TestStore_Search(t *testing.T) {
	store := NewStore(DefaultStoreConfig())

	store.Add(&Entity{
		ID:            "beshat",
		Name:          "The Beshat",
		GraphEntityID: "ent-001",
	})
	store.Add(&Entity{
		ID:            "ornata",
		Name:          "Ornata Kingdom",
		GraphEntityID: "ent-002",
	})
	store.Add(&Entity{
		ID:            "iron-mongers",
		Name:          "Iron Mongers Guild",
		GraphEntityID: "ent-003",
	})

	// Search for "iron"
	results := store.Search("iron")
	if len(results) != 1 {
		t.Errorf("Expected 1 result for 'iron', got %d", len(results))
	}
	if len(results) > 0 && results[0].ID != "iron-mongers" {
		t.Errorf("Expected 'iron-mongers', got %q", results[0].ID)
	}

	// Search for "a" (should match multiple)
	results = store.Search("a")
	if len(results) < 2 {
		t.Errorf("Expected at least 2 results for 'a', got %d", len(results))
	}
}

func TestTierLevel(t *testing.T) {
	tests := []struct {
		tier  KnowledgeTier
		level int
	}{
		// KAC v1.1 canonical tiers
		{TierPublic, 0},
		{TierPrivate, 1},
		{TierInsider, 2},
		{TierSecret, 3},
		{TierForbidden, 4},
		// Legacy alias normalizes to private (level 1)
		{TierRumors, 1},
		// Unknown defaults to public
		{"unknown", 0},
	}

	for _, tt := range tests {
		t.Run(string(tt.tier), func(t *testing.T) {
			got := TierLevel(tt.tier)
			if got != tt.level {
				t.Errorf("TierLevel(%q) = %d, want %d", tt.tier, got, tt.level)
			}
		})
	}
}

func TestCanAccess(t *testing.T) {
	tests := []struct {
		accessor KnowledgeTier
		fact     KnowledgeTier
		want     bool
	}{
		// KAC v1.1 canonical tiers (5-level hierarchy)
		{TierPublic, TierPublic, true},
		{TierPublic, TierPrivate, false},
		{TierPrivate, TierPublic, true},
		{TierPrivate, TierPrivate, true},
		{TierPrivate, TierInsider, false},
		{TierInsider, TierPublic, true},
		{TierInsider, TierPrivate, true},
		{TierInsider, TierInsider, true},
		{TierInsider, TierSecret, false},
		{TierSecret, TierSecret, true},
		{TierSecret, TierForbidden, false},
		{TierForbidden, TierForbidden, true},
		// Legacy alias (rumors -> private)
		{TierPublic, TierRumors, false},  // rumors -> private, public can't access
		{TierPrivate, TierRumors, true},  // rumors -> private, private can access
	}

	for _, tt := range tests {
		t.Run(string(tt.accessor)+"_"+string(tt.fact), func(t *testing.T) {
			got := CanAccess(tt.accessor, tt.fact)
			if got != tt.want {
				t.Errorf("CanAccess(%q, %q) = %v, want %v", tt.accessor, tt.fact, got, tt.want)
			}
		})
	}
}
