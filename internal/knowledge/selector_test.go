package knowledge

import (
	"testing"
)

func TestSelector_BudgetClamping(t *testing.T) {
	store := NewStore(DefaultStoreConfig())
	selector := NewSelector(store, nil, -100) // negative budget

	// Should clamp to 0 and not panic
	if selector.tokenBudget != 0 {
		t.Errorf("expected budget clamped to 0, got %d", selector.tokenBudget)
	}

	// Selecting facts with 0 budget should return nil
	facts := selector.SelectFacts([]string{"test"}, nil)
	if facts != nil {
		t.Errorf("expected nil facts with 0 budget, got %d facts", len(facts))
	}
}

func TestSelector_OverheadAccounting(t *testing.T) {
	store := NewStore(DefaultStoreConfig())

	// Add entity with multiple facts
	entity := &Entity{
		ID:            "test-entity",
		Name:          "Test Entity",
		GraphEntityID: "abc123",
		CanonicalFacts: []Fact{
			{ID: "f1", Text: "Fact one is here", Tier: "public"},
			{ID: "f2", Text: "Fact two is here", Tier: "public"},
		},
	}
	store.Add(entity)

	// Create selector with limited budget
	// Budget needs to cover: KnowledgeSectionOverhead (10) + PerEntityOverhead (3) + PerFactOverhead (1) + tokens
	tokenizer := NewSimpleTokenizer(1.0) // no safety margin for easy calculation
	selector := NewSelector(store, tokenizer, 20)

	// Search for entity
	facts := selector.SelectFacts([]string{"test entity"}, nil)

	// With budget 20:
	// - Section overhead: 10 (leaves 10)
	// - First fact: entity header 3 + fact prefix 1 + "Fact one is here" 4 words = 8 total
	// - Remaining: 10 - 8 = 2
	// - Second fact: fact prefix 1 + 4 words = 5, exceeds remaining
	// So should only get 1 fact
	if len(facts) != 1 {
		t.Errorf("expected 1 fact with limited budget, got %d", len(facts))
	}
}

func TestSelector_DeterministicOrder(t *testing.T) {
	store := NewStore(DefaultStoreConfig())

	// Add entities with different graph IDs - should be processed in sorted order
	store.Add(&Entity{
		ID:            "zebra",
		Name:          "Zebra Entity",
		GraphEntityID: "zzz999",
		CanonicalFacts: []Fact{
			{ID: "z1", Text: "Zebra fact", Tier: "public"},
		},
	})
	store.Add(&Entity{
		ID:            "alpha",
		Name:          "Alpha Entity",
		GraphEntityID: "aaa111",
		CanonicalFacts: []Fact{
			{ID: "a1", Text: "Alpha fact", Tier: "public"},
		},
	})
	store.Add(&Entity{
		ID:            "beta",
		Name:          "Beta Entity",
		GraphEntityID: "bbb222",
		CanonicalFacts: []Fact{
			{ID: "b1", Text: "Beta fact", Tier: "public"},
		},
	})

	// Large budget so all facts are selected
	selector := NewSelector(store, NewSimpleTokenizer(1.0), 1000)

	// Run selection multiple times - order should be consistent
	for i := 0; i < 5; i++ {
		facts := selector.SelectFacts([]string{"zebra alpha beta"}, nil)
		if len(facts) != 3 {
			t.Fatalf("expected 3 facts, got %d", len(facts))
		}

		// Facts should be in graphEntityID order: aaa111, bbb222, zzz999
		if facts[0].EntityName != "Alpha Entity" {
			t.Errorf("iteration %d: expected first fact from Alpha, got %s", i, facts[0].EntityName)
		}
		if facts[1].EntityName != "Beta Entity" {
			t.Errorf("iteration %d: expected second fact from Beta, got %s", i, facts[1].EntityName)
		}
		if facts[2].EntityName != "Zebra Entity" {
			t.Errorf("iteration %d: expected third fact from Zebra, got %s", i, facts[2].EntityName)
		}
	}
}

func TestMiddleware_BudgetClamping(t *testing.T) {
	store := NewStore(DefaultStoreConfig())

	// Negative budget should be clamped
	mw := NewMiddleware(store, -50)
	if mw.tokenBudget != 0 {
		t.Errorf("expected middleware budget clamped to 0, got %d", mw.tokenBudget)
	}
}
