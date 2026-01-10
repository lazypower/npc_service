package queue

import (
	"context"
	"testing"
	"time"

	"npc_service/internal/classifier"
	"npc_service/internal/classifier/filter"
	"npc_service/internal/context/hysteresis"
	"npc_service/internal/npc"
	"npc_service/internal/registry"
)

type stubClassifier struct{}

func (stubClassifier) Classify(ctx context.Context, window hysteresis.Window3, npcReply string) (classifier.PostClassification, error) {
	_ = ctx
	_ = window
	_ = npcReply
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
	}, nil
}

type recordingStore struct {
	inserted chan filter.ApprovedLoreChunk
}

func (r *recordingStore) Insert(ctx context.Context, chunk filter.ApprovedLoreChunk) error {
	_ = ctx
	r.inserted <- chunk
	return nil
}

func TestPostQueueProcessesJob(t *testing.T) {
	store := &recordingStore{inserted: make(chan filter.ApprovedLoreChunk, 1)}
	queue := New(1, stubClassifier{}, store)
	queue.Start()

	window := hysteresis.NewWindow3([]npc.Turn{{Role: "user", Text: "hello"}})
	job := PostClassificationJob{
		SessionID: "session-1",
		Window:    window,
		NPCReply:  "worldbuilding text",
		Persona: registry.Persona{
			ID:          "npc-1",
			Frontmatter: map[string]any{},
		},
	}

	if err := queue.Enqueue(job); err != nil {
		t.Fatalf("unexpected enqueue error: %v", err)
	}

	select {
	case chunk := <-store.inserted:
		if chunk.NPCID() != "npc-1" {
			t.Fatalf("expected npc id npc-1, got %s", chunk.NPCID())
		}
		if chunk.Faction() != "global" {
			t.Fatalf("expected default faction global")
		}
		if len(chunk.ContinuityHash()) != 64 {
			t.Fatalf("expected continuity hash length 64")
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("timeout waiting for insert")
	}
}
