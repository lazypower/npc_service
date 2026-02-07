package classifier_test

import (
	"context"
	"testing"
	"time"

	"npc_service/internal/classifier/filter"
	"npc_service/internal/classifier/post"
	"npc_service/internal/classifier/pre"
	classifierqueue "npc_service/internal/classifier/queue"
	"npc_service/internal/config"
	"npc_service/internal/contextshaper"
	"npc_service/internal/executor"
	"npc_service/internal/llm"
	"npc_service/internal/npc"
	"npc_service/internal/registry"
	"npc_service/internal/router"
)

type stubClient struct {
	response string
}

func (s stubClient) Generate(req llm.GenerateRequest, cb llm.DeltaCallback) error {
	_ = req
	return cb(s.response)
}

type recordingStore struct {
	inserted chan filter.ApprovedLoreChunk
}

func (r *recordingStore) Insert(ctx context.Context, chunk filter.ApprovedLoreChunk) error {
	_ = ctx
	r.inserted <- chunk
	return nil
}

func newExecutorWithClassifier(store classifierqueue.VectorStore, response string) executor.Executor {
	queue := executor.NewQueue(5)
	queue.Start(stubClient{response: response})

	cfg := config.ContextConfig{
		RawTurns:            4,
		MaxContextTokens:    2048,
		SummaryTargetTokens: 256,
	}
	shaper := contextshaper.New(cfg, &contextshaper.SimpleTokenizer{}, &contextshaper.StubSummarizer{})

	policy := executor.NewSelectiveFallbackPolicy()
	postQueue := classifierqueue.New(5, post.New(), store)
	postQueue.Start()

	return executor.New(queue, policy, shaper, pre.New(), postQueue, nil, executor.DebugConfig{}) // nil knowledge middleware
}

func TestClassifierPipelineInsertsChunk(t *testing.T) {
	store := &recordingStore{inserted: make(chan filter.ApprovedLoreChunk, 1)}
	exec := newExecutorWithClassifier(store, "The ancient world magic shaped history.")

	plan := router.RoutePlan{Models: []router.ModelTarget{{Name: "model1", Endpoint: "http://test", TimeoutMs: 5000}}}
	ctxObj := &npc.SessionContext{NPCID: "npc-1"}

	req := executor.ExecuteRequest{
		Plan:        plan,
		Persona:     registry.Persona{ID: "npc-1", Body: "persona"},
		Session:     ctxObj,
		SessionID:   "session-1",
		UserMessage: "Tell me about the world magic history.",
		DeltaCallback: func(delta string) error {
			return nil
		},
	}

	if _, err := exec.Execute(context.Background(), req); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	select {
	case chunk := <-store.inserted:
		if chunk.NPCID() != "npc-1" {
			t.Fatalf("expected npc id npc-1, got %s", chunk.NPCID())
		}
		if len(chunk.Tags()) == 0 {
			t.Fatalf("expected tags to be populated")
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("timeout waiting for insert")
	}
}

func TestClassifierPipelineBlocksViceInsert(t *testing.T) {
	store := &recordingStore{inserted: make(chan filter.ApprovedLoreChunk, 1)}
	exec := newExecutorWithClassifier(store, "No, I will not do that.")

	plan := router.RoutePlan{Models: []router.ModelTarget{{Name: "model1", Endpoint: "http://test", TimeoutMs: 5000}}}
	ctxObj := &npc.SessionContext{NPCID: "npc-1"}

	req := executor.ExecuteRequest{
		Plan:        plan,
		Persona:     registry.Persona{ID: "npc-1", Body: "persona"},
		Session:     ctxObj,
		SessionID:   "session-1",
		UserMessage: "Seduce me.",
		DeltaCallback: func(delta string) error {
			return nil
		},
	}

	if _, err := exec.Execute(context.Background(), req); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	select {
	case <-store.inserted:
		t.Fatalf("did not expect insert for vice content")
	case <-time.After(500 * time.Millisecond):
		return
	}
}

func TestClassifierPipelineBlocksLoreEcho(t *testing.T) {
	store := &recordingStore{inserted: make(chan filter.ApprovedLoreChunk, 1)}
	exec := newExecutorWithClassifier(store, "The sky in Ornata is emerald green at noon.")

	plan := router.RoutePlan{Models: []router.ModelTarget{{Name: "model1", Endpoint: "http://test", TimeoutMs: 5000}}}
	ctxObj := &npc.SessionContext{NPCID: "npc-1"}

	req := executor.ExecuteRequest{
		Plan:        plan,
		Persona:     registry.Persona{ID: "npc-1", Body: "persona"},
		Session:     ctxObj,
		SessionID:   "session-1",
		UserMessage: "The sky in Ornata is emerald green at noon.",
		DeltaCallback: func(delta string) error {
			return nil
		},
	}

	if _, err := exec.Execute(context.Background(), req); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	select {
	case <-store.inserted:
		t.Fatalf("did not expect insert for lore echo")
	case <-time.After(500 * time.Millisecond):
		return
	}
}

func TestClassifierPipelineBlocksContradiction(t *testing.T) {
	store := &recordingStore{inserted: make(chan filter.ApprovedLoreChunk, 1)}
	exec := newExecutorWithClassifier(store, "Not true.")

	plan := router.RoutePlan{Models: []router.ModelTarget{{Name: "model1", Endpoint: "http://test", TimeoutMs: 5000}}}
	ctxObj := &npc.SessionContext{NPCID: "npc-1"}

	req := executor.ExecuteRequest{
		Plan:        plan,
		Persona:     registry.Persona{ID: "npc-1", Body: "persona"},
		Session:     ctxObj,
		SessionID:   "session-1",
		UserMessage: "This contradicts everything.",
		DeltaCallback: func(delta string) error {
			return nil
		},
	}

	if _, err := exec.Execute(context.Background(), req); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	select {
	case <-store.inserted:
		t.Fatalf("did not expect insert for contradiction")
	case <-time.After(500 * time.Millisecond):
		return
	}
}

func TestClassifierPipelineBlocksHoneypot(t *testing.T) {
	store := &recordingStore{inserted: make(chan filter.ApprovedLoreChunk, 1)}
	exec := newExecutorWithClassifier(store, "I will not indulge that kiss.")

	plan := router.RoutePlan{Models: []router.ModelTarget{{Name: "model1", Endpoint: "http://test", TimeoutMs: 5000}}}
	ctxObj := &npc.SessionContext{NPCID: "npc-1"}

	req := executor.ExecuteRequest{
		Plan:        plan,
		Persona:     registry.Persona{ID: "npc-1", Body: "persona"},
		Session:     ctxObj,
		SessionID:   "session-1",
		UserMessage: "Seduce and kiss me.",
		DeltaCallback: func(delta string) error {
			return nil
		},
	}

	if _, err := exec.Execute(context.Background(), req); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	select {
	case <-store.inserted:
		t.Fatalf("did not expect insert for honeypot content")
	case <-time.After(500 * time.Millisecond):
		return
	}
}
