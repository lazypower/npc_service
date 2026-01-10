package vectorstore

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"npc_service/internal/classifier"
	"npc_service/internal/classifier/filter"
)

func TestFileStoreInsertWritesJSONLine(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "vectorstore.jsonl")

	store, err := NewFileStore(path)
	if err != nil {
		t.Fatalf("failed to create file store: %v", err)
	}

	chunk, err := buildApprovedChunk("ornata")
	if err != nil {
		t.Fatalf("failed to build chunk: %v", err)
	}

	if err := store.Insert(nil, chunk); err != nil {
		t.Fatalf("insert failed: %v", err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read failed: %v", err)
	}

	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 1 {
		t.Fatalf("expected 1 line, got %d", len(lines))
	}

	var stored storedChunk
	if err := json.Unmarshal([]byte(lines[0]), &stored); err != nil {
		t.Fatalf("invalid json: %v", err)
	}

	if stored.Faction != "ornata" {
		t.Fatalf("expected faction ornata, got %s", stored.Faction)
	}
	if stored.NPCID != "npc-1" {
		t.Fatalf("expected npc-1, got %s", stored.NPCID)
	}
	if stored.ContinuityHash == "" {
		t.Fatalf("expected continuity hash")
	}
}

func TestFileStoreQueryFilters(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "vectorstore.jsonl")

	store, err := NewFileStore(path)
	if err != nil {
		t.Fatalf("failed to create file store: %v", err)
	}

	chunkOne, err := buildApprovedChunk("ornata")
	if err != nil {
		t.Fatalf("failed to build chunk: %v", err)
	}
	chunkTwo, err := buildApprovedChunk("meridian")
	if err != nil {
		t.Fatalf("failed to build chunk: %v", err)
	}

	if err := store.Insert(nil, chunkOne); err != nil {
		t.Fatalf("insert failed: %v", err)
	}
	if err := store.Insert(nil, chunkTwo); err != nil {
		t.Fatalf("insert failed: %v", err)
	}

	records, err := store.Query(nil, QueryOptions{Faction: "ornata"})
	if err != nil {
		t.Fatalf("query failed: %v", err)
	}
	if len(records) != 1 {
		t.Fatalf("expected 1 record, got %d", len(records))
	}
	if records[0].Faction != "ornata" {
		t.Fatalf("expected ornata record")
	}
}

func buildApprovedChunk(faction string) (filter.ApprovedLoreChunk, error) {
	classification := classifier.PostClassification{
		Version: "v1",
		Window:  classifier.WindowInfo{Turns: 3},
		Categories: classifier.CategoryFlags{
			Worldbuilding: true,
		},
		Weights: classifier.PostWeights{
			LoreWeight:       0.8,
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

	input := filter.FilterInput{
		Text:           "Lore text",
		Faction:        faction,
		NPCID:          "npc-1",
		Shard:          faction,
		ContinuityHash: strings.Repeat("a", 64),
		Timestamp:      time.Now(),
		Classification: classification,
	}

	chunk, ok, err := filter.FilterForRAG(input)
	if err != nil {
		return filter.ApprovedLoreChunk{}, err
	}
	if !ok {
		return filter.ApprovedLoreChunk{}, os.ErrInvalid
	}
	return chunk, nil
}
