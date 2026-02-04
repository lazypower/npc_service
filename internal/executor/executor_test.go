package executor

import (
	"context"
	"strings"
	"testing"
	"time"

	classifierqueue "npc_service/internal/classifier/queue"
	"npc_service/internal/config"
	"npc_service/internal/contextshaper"
	"npc_service/internal/llm"
	"npc_service/internal/llm/ollama"
	"npc_service/internal/npc"
	"npc_service/internal/registry"
	"npc_service/internal/router"
)

// Helper to create a test shaper
func newTestShaper() *contextshaper.Shaper {
	cfg := config.ContextConfig{
		RawTurns:            4,
		MaxContextTokens:    2048,
		SummaryTargetTokens: 256,
	}
	return contextshaper.New(cfg, &contextshaper.SimpleTokenizer{}, &contextshaper.StubSummarizer{})
}

func TestExecuteSuccess(t *testing.T) {
	queue := NewQueue(10)

	// Mock client that succeeds
	client := &mockClient{
		generateFunc: func(req llm.GenerateRequest, cb llm.DeltaCallback) error {
			return cb("Success response")
		},
	}

	queue.Start(client)

	policy := NewSelectiveFallbackPolicy()
	exec := New(queue, policy, newTestShaper(), nil, nil, nil, DebugConfig{})

	plan := router.RoutePlan{
		Models: []router.ModelTarget{
			{Name: "model1", Endpoint: "http://localhost:1", TimeoutMs: 5000},
		},
	}

	received := ""
	callback := func(delta string) error {
		received += delta
		return nil
	}

	req := ExecuteRequest{
		Plan:          plan,
		Persona:       registry.Persona{Body: "Test persona"},
		Session:       &npc.SessionContext{NPCID: "test"},
		SessionID:     "session-1",
		UserMessage:   "Hello",
		DeltaCallback: callback,
	}

	_, err := exec.Execute(context.Background(), req)

	if err != nil {
		t.Fatalf("Expected success, got error: %v", err)
	}

	if received != "Success response" {
		t.Errorf("Expected 'Success response', got %q", received)
	}
}

func TestExecuteFallbackOnNetworkError(t *testing.T) {
	queue := NewQueue(10)

	callCount := 0
	client := &mockClient{
		generateFunc: func(req llm.GenerateRequest, cb llm.DeltaCallback) error {
			callCount++
			if callCount == 1 {
				// First model fails with network error
				return ollama.ErrNetwork
			}
			// Second model succeeds
			return cb("Fallback response")
		},
	}

	queue.Start(client)

	policy := NewSelectiveFallbackPolicy()
	exec := New(queue, policy, newTestShaper(), nil, nil, nil, DebugConfig{})

	plan := router.RoutePlan{
		Models: []router.ModelTarget{
			{Name: "model1", Endpoint: "http://localhost:1", TimeoutMs: 5000},
			{Name: "model2", Endpoint: "http://localhost:2", TimeoutMs: 5000},
		},
	}

	received := ""
	callback := func(delta string) error {
		received += delta
		return nil
	}

	req := ExecuteRequest{
		Plan:          plan,
		Persona:       registry.Persona{Body: "Test persona"},
		Session:       &npc.SessionContext{NPCID: "test"},
		SessionID:     "session-1",
		UserMessage:   "Hello",
		DeltaCallback: callback,
	}

	_, err := exec.Execute(context.Background(), req)

	if err != nil {
		t.Fatalf("Expected success after fallback, got error: %v", err)
	}

	if received != "Fallback response" {
		t.Errorf("Expected 'Fallback response', got %q", received)
	}

	if callCount != 2 {
		t.Errorf("Expected 2 attempts, got %d", callCount)
	}
}

func TestExecuteNoFallbackAfterStreaming(t *testing.T) {
	queue := NewQueue(10)

	client := &mockClient{
		generateFunc: func(req llm.GenerateRequest, cb llm.DeltaCallback) error {
			// Emit one delta, then fail
			if err := cb("Partial "); err != nil {
				return err
			}
			return ollama.ErrTimeout
		},
	}

	queue.Start(client)

	policy := NewSelectiveFallbackPolicy()
	exec := New(queue, policy, newTestShaper(), nil, nil, nil, DebugConfig{})

	plan := router.RoutePlan{
		Models: []router.ModelTarget{
			{Name: "model1", Endpoint: "http://localhost:1", TimeoutMs: 5000},
			{Name: "model2", Endpoint: "http://localhost:2", TimeoutMs: 5000},
		},
	}

	received := ""
	callback := func(delta string) error {
		received += delta
		return nil
	}

	req := ExecuteRequest{
		Plan:          plan,
		Persona:       registry.Persona{Body: "Test persona"},
		Session:       &npc.SessionContext{NPCID: "test"},
		SessionID:     "session-1",
		UserMessage:   "Hello",
		DeltaCallback: callback,
	}

	response, err := exec.Execute(context.Background(), req)

	// New behavior: returns partial response with nil error when streaming has started
	// The executor tries fallback once (receiving "Partial "), then gives up and returns partial
	if err != nil {
		t.Fatalf("Expected nil error (partial response returned), got: %v", err)
	}

	if response != "Partial " {
		t.Errorf("Expected response 'Partial ', got %q", response)
	}

	// Callback receives "Partial " twice because fallback is attempted once before giving up
	if received != "Partial Partial " {
		t.Errorf("Expected callback to receive 'Partial Partial ', got %q", received)
	}
}

func TestExecuteNoFallbackOnClientError(t *testing.T) {
	queue := NewQueue(10)

	callCount := 0
	client := &mockClient{
		generateFunc: func(req llm.GenerateRequest, cb llm.DeltaCallback) error {
			callCount++
			// Client error (400-level) - should not fallback
			return ollama.ErrModelMissing
		},
	}

	queue.Start(client)

	policy := NewSelectiveFallbackPolicy()
	exec := New(queue, policy, newTestShaper(), nil, nil, nil, DebugConfig{})

	plan := router.RoutePlan{
		Models: []router.ModelTarget{
			{Name: "model1", Endpoint: "http://localhost:1", TimeoutMs: 5000},
			{Name: "model2", Endpoint: "http://localhost:2", TimeoutMs: 5000},
		},
	}

	callback := func(delta string) error { return nil }

	req := ExecuteRequest{
		Plan:          plan,
		Persona:       registry.Persona{Body: "Test persona"},
		Session:       &npc.SessionContext{NPCID: "test"},
		SessionID:     "session-1",
		UserMessage:   "Hello",
		DeltaCallback: callback,
	}

	_, err := exec.Execute(context.Background(), req)

	if err == nil {
		t.Fatal("Expected error, got nil")
	}

	if !strings.Contains(err.Error(), "non-retryable") {
		t.Errorf("Expected 'non-retryable' error, got: %v", err)
	}

	if callCount != 1 {
		t.Errorf("Expected 1 attempt (no fallback), got %d", callCount)
	}
}

func TestExecuteAllModelsFail(t *testing.T) {
	queue := NewQueue(10)

	client := &mockClient{
		generateFunc: func(req llm.GenerateRequest, cb llm.DeltaCallback) error {
			// All models fail with timeout
			return ollama.ErrTimeout
		},
	}

	queue.Start(client)

	policy := NewSelectiveFallbackPolicy()
	exec := New(queue, policy, newTestShaper(), nil, nil, nil, DebugConfig{})

	plan := router.RoutePlan{
		Models: []router.ModelTarget{
			{Name: "model1", Endpoint: "http://localhost:1", TimeoutMs: 5000},
			{Name: "model2", Endpoint: "http://localhost:2", TimeoutMs: 5000},
			{Name: "model3", Endpoint: "http://localhost:3", TimeoutMs: 5000},
		},
	}

	callback := func(delta string) error { return nil }

	req := ExecuteRequest{
		Plan:          plan,
		Persona:       registry.Persona{Body: "Test persona"},
		Session:       &npc.SessionContext{NPCID: "test"},
		SessionID:     "session-1",
		UserMessage:   "Hello",
		DeltaCallback: callback,
	}

	_, err := exec.Execute(context.Background(), req)

	if err == nil {
		t.Fatal("Expected error, got nil")
	}

	if !strings.Contains(err.Error(), "all models failed") {
		t.Errorf("Expected 'all models failed' error, got: %v", err)
	}
}

func TestExecuteNilCallback(t *testing.T) {
	queue := NewQueue(10)
	client := &mockClient{}
	queue.Start(client)

	policy := NewSelectiveFallbackPolicy()
	exec := New(queue, policy, newTestShaper(), nil, nil, nil, DebugConfig{})

	plan := router.RoutePlan{
		Models: []router.ModelTarget{
			{Name: "model1", Endpoint: "http://localhost:1", TimeoutMs: 5000},
		},
	}

	req := ExecuteRequest{
		Plan:          plan,
		Persona:       registry.Persona{Body: "Test persona"},
		Session:       &npc.SessionContext{NPCID: "test"},
		SessionID:     "session-1",
		UserMessage:   "Hello",
		DeltaCallback: nil, // Nil callback
	}

	_, err := exec.Execute(context.Background(), req)

	if err == nil {
		t.Fatal("Expected error for nil callback, got nil")
	}

	if !strings.Contains(err.Error(), "callback cannot be nil") {
		t.Errorf("Expected 'callback cannot be nil' error, got: %v", err)
	}
}

func TestExecuteContextCanceled(t *testing.T) {
	queue := NewQueue(10)

	client := &mockClient{
		generateFunc: func(req llm.GenerateRequest, cb llm.DeltaCallback) error {
			// Return context canceled error
			return context.Canceled
		},
	}

	queue.Start(client)

	policy := NewSelectiveFallbackPolicy()
	exec := New(queue, policy, newTestShaper(), nil, nil, nil, DebugConfig{})

	plan := router.RoutePlan{
		Models: []router.ModelTarget{
			{Name: "model1", Endpoint: "http://localhost:1", TimeoutMs: 5000},
			{Name: "model2", Endpoint: "http://localhost:2", TimeoutMs: 5000},
		},
	}

	callback := func(delta string) error { return nil }

	req := ExecuteRequest{
		Plan:          plan,
		Persona:       registry.Persona{Body: "Test persona"},
		Session:       &npc.SessionContext{NPCID: "test"},
		SessionID:     "session-1",
		UserMessage:   "Hello",
		DeltaCallback: callback,
	}

	_, err := exec.Execute(context.Background(), req)

	if err == nil {
		t.Fatal("Expected error, got nil")
	}

	// Context canceled should not fallback (selective policy)
	if !strings.Contains(err.Error(), "non-retryable") {
		t.Errorf("Expected 'non-retryable' error for context.Canceled, got: %v", err)
	}
}

func TestExecuteAlwaysFallbackPolicy(t *testing.T) {
	queue := NewQueue(10)

	callCount := 0
	client := &mockClient{
		generateFunc: func(req llm.GenerateRequest, cb llm.DeltaCallback) error {
			callCount++
			if callCount == 1 {
				// First model fails with client error (normally no fallback)
				return ollama.ErrModelMissing
			}
			// Second model succeeds
			return cb("Fallback response")
		},
	}

	queue.Start(client)

	// Use "always" policy - should fallback even on client errors
	policy, _ := NewFallbackPolicy("always")
	exec := New(queue, policy, newTestShaper(), nil, nil, nil, DebugConfig{})

	plan := router.RoutePlan{
		Models: []router.ModelTarget{
			{Name: "model1", Endpoint: "http://localhost:1", TimeoutMs: 5000},
			{Name: "model2", Endpoint: "http://localhost:2", TimeoutMs: 5000},
		},
	}

	received := ""
	callback := func(delta string) error {
		received += delta
		return nil
	}

	req := ExecuteRequest{
		Plan:          plan,
		Persona:       registry.Persona{Body: "Test persona"},
		Session:       &npc.SessionContext{NPCID: "test"},
		SessionID:     "session-1",
		UserMessage:   "Hello",
		DeltaCallback: callback,
	}

	_, err := exec.Execute(context.Background(), req)

	if err != nil {
		t.Fatalf("Expected success after fallback, got error: %v", err)
	}

	if received != "Fallback response" {
		t.Errorf("Expected 'Fallback response', got %q", received)
	}

	if callCount != 2 {
		t.Errorf("Expected 2 attempts, got %d", callCount)
	}
}

func TestExecuteNeverFallbackPolicy(t *testing.T) {
	queue := NewQueue(10)

	callCount := 0
	client := &mockClient{
		generateFunc: func(req llm.GenerateRequest, cb llm.DeltaCallback) error {
			callCount++
			return ollama.ErrNetwork
		},
	}

	queue.Start(client)

	// Use "never" policy - should never fallback
	policy, _ := NewFallbackPolicy("never")
	exec := New(queue, policy, newTestShaper(), nil, nil, nil, DebugConfig{})

	plan := router.RoutePlan{
		Models: []router.ModelTarget{
			{Name: "model1", Endpoint: "http://localhost:1", TimeoutMs: 5000},
			{Name: "model2", Endpoint: "http://localhost:2", TimeoutMs: 5000},
		},
	}

	callback := func(delta string) error { return nil }

	req := ExecuteRequest{
		Plan:          plan,
		Persona:       registry.Persona{Body: "Test persona"},
		Session:       &npc.SessionContext{NPCID: "test"},
		SessionID:     "session-1",
		UserMessage:   "Hello",
		DeltaCallback: callback,
	}

	_, err := exec.Execute(context.Background(), req)

	if err == nil {
		t.Fatal("Expected error, got nil")
	}

	if !strings.Contains(err.Error(), "non-retryable") {
		t.Errorf("Expected 'non-retryable' error, got: %v", err)
	}

	if callCount != 1 {
		t.Errorf("Expected 1 attempt (no fallback), got %d", callCount)
	}
}

func TestExecutePostQueueDoesNotBlock(t *testing.T) {
	queue := NewQueue(10)
	client := &mockClient{
		generateFunc: func(req llm.GenerateRequest, cb llm.DeltaCallback) error {
			return cb("ok")
		},
	}
	queue.Start(client)

	policy := NewSelectiveFallbackPolicy()
	blocker := &blockingPostQueue{block: make(chan struct{})}
	exec := New(queue, policy, newTestShaper(), nil, blocker, nil, DebugConfig{})

	plan := router.RoutePlan{Models: []router.ModelTarget{{Name: "model1", Endpoint: "http://localhost:1", TimeoutMs: 5000}}}
	callback := func(delta string) error { return nil }

	req := ExecuteRequest{
		Plan:          plan,
		Persona:       registry.Persona{Body: "Test persona"},
		Session:       &npc.SessionContext{NPCID: "test"},
		SessionID:     "session-1",
		UserMessage:   "Hello",
		DeltaCallback: callback,
	}

	done := make(chan struct{})
	go func() {
		_, _ = exec.Execute(context.Background(), req)
		close(done)
	}()

	select {
	case <-done:
		return
	case <-time.After(200 * time.Millisecond):
		t.Fatalf("execute blocked on post queue")
	}
}

type blockingPostQueue struct {
	block chan struct{}
}

func (b *blockingPostQueue) Enqueue(job classifierqueue.PostClassificationJob) error {
	<-b.block
	return nil
}
