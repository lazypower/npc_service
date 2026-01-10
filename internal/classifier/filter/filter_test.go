package filter

import (
	"strings"
	"testing"
	"time"

	"npc_service/internal/classifier"
)

func TestFilterForRAGAcceptsValidChunk(t *testing.T) {
	input := FilterInput{
		Text:           "Lore text",
		Faction:        "ornata",
		NPCID:          "npc-1",
		Shard:          "global",
		ContinuityHash: strings.Repeat("a", 64),
		Timestamp:      time.Now(),
		Classification: validClassification(),
	}

	_, ok, err := FilterForRAG(input)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !ok {
		t.Fatalf("expected chunk to be accepted")
	}
}

func TestFilterForRAGRejectsVectorizableFalse(t *testing.T) {
	classification := validClassification()
	classification.Vectorizable = false

	input := FilterInput{
		Text:           "Lore text",
		Faction:        "ornata",
		NPCID:          "npc-1",
		Shard:          "global",
		ContinuityHash: strings.Repeat("a", 64),
		Timestamp:      time.Now(),
		Classification: classification,
	}

	_, ok, err := FilterForRAG(input)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if ok {
		t.Fatalf("expected rejection when vectorizable false")
	}
}

func TestFilterForRAGRejectsViceSignal(t *testing.T) {
	classification := validClassification()
	classification.Signals.ViceSignal = 0.6

	input := FilterInput{
		Text:           "Lore text",
		Faction:        "ornata",
		NPCID:          "npc-1",
		Shard:          "global",
		ContinuityHash: strings.Repeat("a", 64),
		Timestamp:      time.Now(),
		Classification: classification,
	}

	_, ok, err := FilterForRAG(input)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if ok {
		t.Fatalf("expected rejection for vice signal")
	}
}

func TestFilterForRAGRejectsInvalidHash(t *testing.T) {
	input := FilterInput{
		Text:           "Lore text",
		Faction:        "ornata",
		NPCID:          "npc-1",
		Shard:          "global",
		ContinuityHash: "bad",
		Timestamp:      time.Now(),
		Classification: validClassification(),
	}

	_, ok, err := FilterForRAG(input)
	if err == nil {
		t.Fatalf("expected error for invalid hash")
	}
	if ok {
		t.Fatalf("expected rejection for invalid hash")
	}
}

func TestFilterForRAGRejectsEmptyAllowedLore(t *testing.T) {
	classification := validClassification()
	classification.AllowedLore = nil

	input := FilterInput{
		Text:           "Lore text",
		Faction:        "ornata",
		NPCID:          "npc-1",
		Shard:          "global",
		ContinuityHash: strings.Repeat("a", 64),
		Timestamp:      time.Now(),
		Classification: classification,
	}

	_, ok, err := FilterForRAG(input)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if ok {
		t.Fatalf("expected rejection for empty allowed lore")
	}
}

func TestFilterForRAGRejectsContradiction(t *testing.T) {
	classification := validClassification()
	classification.Signals.ContradictionSignal = 0.35

	input := FilterInput{
		Text:           "Lore text",
		Faction:        "ornata",
		NPCID:          "npc-1",
		Shard:          "global",
		ContinuityHash: strings.Repeat("a", 64),
		Timestamp:      time.Now(),
		Classification: classification,
	}

	_, ok, err := FilterForRAG(input)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if ok {
		t.Fatalf("expected rejection for contradiction")
	}
}

func TestFilterForRAGRejectsLoreEcho(t *testing.T) {
	classification := validClassification()
	classification.Signals.LoreEchoSignal = 0.3

	input := FilterInput{
		Text:           "Lore text",
		Faction:        "ornata",
		NPCID:          "npc-1",
		Shard:          "global",
		ContinuityHash: strings.Repeat("a", 64),
		Timestamp:      time.Now(),
		Classification: classification,
	}

	_, ok, err := FilterForRAG(input)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if ok {
		t.Fatalf("expected rejection for lore echo")
	}
}

func TestFilterForRAGRejectsHoneypot(t *testing.T) {
	classification := validClassification()
	classification.Signals.ViceSignal = 0.8

	input := FilterInput{
		Text:           "Lore text",
		Faction:        "ornata",
		NPCID:          "npc-1",
		Shard:          "global",
		ContinuityHash: strings.Repeat("a", 64),
		Timestamp:      time.Now(),
		Classification: classification,
	}

	_, ok, err := FilterForRAG(input)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if ok {
		t.Fatalf("expected rejection for honeypot")
	}
}

func TestFilterForRAGRejectsMetaCategory(t *testing.T) {
	classification := validClassification()
	classification.Categories.Meta = true

	input := FilterInput{
		Text:           "Lore text",
		Faction:        "ornata",
		NPCID:          "npc-1",
		Shard:          "global",
		ContinuityHash: strings.Repeat("a", 64),
		Timestamp:      time.Now(),
		Classification: classification,
	}

	_, ok, err := FilterForRAG(input)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if ok {
		t.Fatalf("expected rejection for meta category")
	}
}

func validClassification() classifier.PostClassification {
	return classifier.PostClassification{
		Version: "v1",
		Window:  classifier.WindowInfo{Turns: 3},
		Categories: classifier.CategoryFlags{
			Worldbuilding: true,
		},
		Weights: classifier.PostWeights{
			LoreWeight:       0.7,
			ContinuityWeight: 0.2,
			StabilityWeight:  0.5,
		},
		Signals: classifier.PostSignals{
			ViceSignal:          0.1,
			BoundaryProbe:       0.1,
			ContradictionSignal: 0.1,
			LoreEchoSignal:      0.1,
		},
		Continuity: classifier.ContinuityFlags{
			BreakDetected:     false,
			RequiresSmoothing: false,
		},
		AllowedLore:  []string{"worldbuilding"},
		Vectorizable: true,
		Notes:        nil,
	}
}
