package executor

import (
	"context"
	"errors"
	"strings"
	"testing"

	"npc_service/internal/brain"
	"npc_service/internal/npc"
	"npc_service/internal/registry"
	"npc_service/internal/router"
)

// Mock brain for testing
type mockBrain struct {
	generateFunc func(context.Context, registry.Persona, npc.SessionContext, string, brain.DeltaCallback) error
}

func (m *mockBrain) Generate(ctx context.Context, p registry.Persona, s npc.SessionContext, msg string, cb brain.DeltaCallback) error {
	return m.generateFunc(ctx, p, s, msg, cb)
}

// Mock factory
type mockBrainFactory struct {
	brains []*mockBrain
	idx    int
}

func (f *mockBrainFactory) NewBrain(target router.ModelTarget) brain.Brain {
	b := f.brains[f.idx]
	f.idx++
	return b
}

func TestExecuteSuccess(t *testing.T) {
	// First model succeeds immediately
	factory := &mockBrainFactory{
		brains: []*mockBrain{
			{
				generateFunc: func(ctx context.Context, p registry.Persona, s npc.SessionContext, msg string, cb brain.DeltaCallback) error {
					return cb("Success response")
				},
			},
		},
	}

	policy := NewSelectiveFallbackPolicy()
	exec := New(factory, policy)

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
		Persona:       registry.Persona{Body: "Test"},
		Session:       npc.SessionContext{RecentTurns: []npc.Turn{}},
		UserMessage:   "Hello",
		DeltaCallback: callback,
	}

	err := exec.Execute(context.Background(), req)

	if err != nil {
		t.Fatalf("Expected success, got error: %v", err)
	}

	if received != "Success response" {
		t.Errorf("Expected 'Success response', got %q", received)
	}
}

func TestExecuteFallbackSuccess(t *testing.T) {
	// First model fails with retryable error, second succeeds
	factory := &mockBrainFactory{
		brains: []*mockBrain{
			{
				generateFunc: func(ctx context.Context, p registry.Persona, s npc.SessionContext, msg string, cb brain.DeltaCallback) error {
					return brain.ErrServer
				},
			},
			{
				generateFunc: func(ctx context.Context, p registry.Persona, s npc.SessionContext, msg string, cb brain.DeltaCallback) error {
					return cb("Fallback response")
				},
			},
		},
	}

	policy := NewSelectiveFallbackPolicy()
	exec := New(factory, policy)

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
		Persona:       registry.Persona{Body: "Test"},
		Session:       npc.SessionContext{RecentTurns: []npc.Turn{}},
		UserMessage:   "Hello",
		DeltaCallback: callback,
	}

	err := exec.Execute(context.Background(), req)

	if err != nil {
		t.Fatalf("Expected success after fallback, got error: %v", err)
	}

	if received != "Fallback response" {
		t.Errorf("Expected 'Fallback response', got %q", received)
	}
}

func TestExecuteNoFallbackAfterStreaming(t *testing.T) {
	// First model emits deltas then fails - no fallback should occur
	factory := &mockBrainFactory{
		brains: []*mockBrain{
			{
				generateFunc: func(ctx context.Context, p registry.Persona, s npc.SessionContext, msg string, cb brain.DeltaCallback) error {
					cb("Partial")
					return brain.ErrTimeout
				},
			},
			{
				generateFunc: func(ctx context.Context, p registry.Persona, s npc.SessionContext, msg string, cb brain.DeltaCallback) error {
					return cb("Should not see this")
				},
			},
		},
	}

	policy := NewSelectiveFallbackPolicy()
	exec := New(factory, policy)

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
		Persona:       registry.Persona{Body: "Test"},
		Session:       npc.SessionContext{RecentTurns: []npc.Turn{}},
		UserMessage:   "Hello",
		DeltaCallback: callback,
	}

	err := exec.Execute(context.Background(), req)

	if err == nil {
		t.Fatal("Expected error after streaming, got nil")
	}

	if !strings.Contains(err.Error(), "failed after streaming") {
		t.Errorf("Expected 'failed after streaming' in error, got: %v", err)
	}

	if received != "Partial" {
		t.Errorf("Expected only 'Partial', got %q", received)
	}
}

func TestExecuteNoFallbackClientError(t *testing.T) {
	// First model fails with client error (non-retryable)
	factory := &mockBrainFactory{
		brains: []*mockBrain{
			{
				generateFunc: func(ctx context.Context, p registry.Persona, s npc.SessionContext, msg string, cb brain.DeltaCallback) error {
					return brain.ErrClient
				},
			},
			{
				generateFunc: func(ctx context.Context, p registry.Persona, s npc.SessionContext, msg string, cb brain.DeltaCallback) error {
					return cb("Should not see this")
				},
			},
		},
	}

	policy := NewSelectiveFallbackPolicy()
	exec := New(factory, policy)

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
		Persona:       registry.Persona{Body: "Test"},
		Session:       npc.SessionContext{RecentTurns: []npc.Turn{}},
		UserMessage:   "Hello",
		DeltaCallback: callback,
	}

	err := exec.Execute(context.Background(), req)

	if err == nil {
		t.Fatal("Expected error, got nil")
	}

	if !strings.Contains(err.Error(), "non-retryable") {
		t.Errorf("Expected 'non-retryable' in error, got: %v", err)
	}

	if received != "" {
		t.Errorf("Expected no response, got %q", received)
	}
}

func TestExecuteAllModelsFail(t *testing.T) {
	// Both models fail with retryable errors
	factory := &mockBrainFactory{
		brains: []*mockBrain{
			{
				generateFunc: func(ctx context.Context, p registry.Persona, s npc.SessionContext, msg string, cb brain.DeltaCallback) error {
					return brain.ErrTimeout
				},
			},
			{
				generateFunc: func(ctx context.Context, p registry.Persona, s npc.SessionContext, msg string, cb brain.DeltaCallback) error {
					return brain.ErrServer
				},
			},
		},
	}

	policy := NewSelectiveFallbackPolicy()
	exec := New(factory, policy)

	plan := router.RoutePlan{
		Models: []router.ModelTarget{
			{Name: "model1", Endpoint: "http://localhost:1", TimeoutMs: 5000},
			{Name: "model2", Endpoint: "http://localhost:2", TimeoutMs: 5000},
		},
	}

	callback := func(delta string) error { return nil }

	req := ExecuteRequest{
		Plan:          plan,
		Persona:       registry.Persona{Body: "Test"},
		Session:       npc.SessionContext{RecentTurns: []npc.Turn{}},
		UserMessage:   "Hello",
		DeltaCallback: callback,
	}

	err := exec.Execute(context.Background(), req)

	if err == nil {
		t.Fatal("Expected error, got nil")
	}

	if !strings.Contains(err.Error(), "all models failed") {
		t.Errorf("Expected 'all models failed' in error, got: %v", err)
	}

	// Should wrap the first error (ErrTimeout)
	if !errors.Is(err, brain.ErrTimeout) {
		t.Errorf("Expected error to wrap ErrTimeout, got: %v", err)
	}
}

func TestExecuteUserCancellation(t *testing.T) {
	// Context canceled during execution
	factory := &mockBrainFactory{
		brains: []*mockBrain{
			{
				generateFunc: func(ctx context.Context, p registry.Persona, s npc.SessionContext, msg string, cb brain.DeltaCallback) error {
					return context.Canceled
				},
			},
			{
				generateFunc: func(ctx context.Context, p registry.Persona, s npc.SessionContext, msg string, cb brain.DeltaCallback) error {
					return cb("Should not see this")
				},
			},
		},
	}

	policy := NewSelectiveFallbackPolicy()
	exec := New(factory, policy)

	plan := router.RoutePlan{
		Models: []router.ModelTarget{
			{Name: "model1", Endpoint: "http://localhost:1", TimeoutMs: 5000},
			{Name: "model2", Endpoint: "http://localhost:2", TimeoutMs: 5000},
		},
	}

	callback := func(delta string) error { return nil }

	req := ExecuteRequest{
		Plan:          plan,
		Persona:       registry.Persona{Body: "Test"},
		Session:       npc.SessionContext{RecentTurns: []npc.Turn{}},
		UserMessage:   "Hello",
		DeltaCallback: callback,
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel() // Cancel immediately

	err := exec.Execute(ctx, req)

	if err == nil {
		t.Fatal("Expected error, got nil")
	}

	// Should not fallback on cancellation
	if !strings.Contains(err.Error(), "non-retryable") {
		t.Errorf("Expected 'non-retryable' error for cancellation, got: %v", err)
	}
}

func TestExecuteNilCallback(t *testing.T) {
	factory := &mockBrainFactory{brains: []*mockBrain{}}
	policy := NewSelectiveFallbackPolicy()
	exec := New(factory, policy)

	plan := router.RoutePlan{
		Models: []router.ModelTarget{
			{Name: "model1", Endpoint: "http://localhost:1", TimeoutMs: 5000},
		},
	}

	req := ExecuteRequest{
		Plan:          plan,
		Persona:       registry.Persona{Body: "Test"},
		Session:       npc.SessionContext{RecentTurns: []npc.Turn{}},
		UserMessage:   "Hello",
		DeltaCallback: nil, // Nil callback
	}

	err := exec.Execute(context.Background(), req)

	if err == nil {
		t.Fatal("Expected error for nil callback, got nil")
	}

	if !strings.Contains(err.Error(), "callback cannot be nil") {
		t.Errorf("Expected 'callback cannot be nil' in error, got: %v", err)
	}
}

func TestFallbackPolicySelective(t *testing.T) {
	policy := NewSelectiveFallbackPolicy()

	tests := []struct {
		name           string
		err            error
		shouldFallback bool
	}{
		{"network error", brain.ErrNetwork, true},
		{"timeout error", brain.ErrTimeout, true},
		{"rate limited", brain.ErrRateLimited, true},
		{"server error", brain.ErrServer, true},
		{"client error", brain.ErrClient, false},
		{"context canceled", context.Canceled, false},
		{"unknown error", errors.New("unknown"), false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := policy.ShouldFallback(tt.err)
			if result != tt.shouldFallback {
				t.Errorf("ShouldFallback(%v) = %v, want %v", tt.err, result, tt.shouldFallback)
			}
		})
	}
}

func TestFallbackPolicyAlways(t *testing.T) {
	policy := NewAlwaysFallbackPolicy()

	tests := []struct {
		name           string
		err            error
		shouldFallback bool
	}{
		{"network error", brain.ErrNetwork, true},
		{"timeout error", brain.ErrTimeout, true},
		{"client error", brain.ErrClient, true},
		{"server error", brain.ErrServer, true},
		{"unknown error", errors.New("unknown"), true},
		{"context canceled", context.Canceled, false}, // Never retry on cancellation
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := policy.ShouldFallback(tt.err)
			if result != tt.shouldFallback {
				t.Errorf("ShouldFallback(%v) = %v, want %v", tt.err, result, tt.shouldFallback)
			}
		})
	}
}

func TestFallbackPolicyNever(t *testing.T) {
	policy := NewNeverFallbackPolicy()

	tests := []struct {
		name string
		err  error
	}{
		{"network error", brain.ErrNetwork},
		{"timeout error", brain.ErrTimeout},
		{"client error", brain.ErrClient},
		{"server error", brain.ErrServer},
		{"context canceled", context.Canceled},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := policy.ShouldFallback(tt.err)
			if result != false {
				t.Errorf("ShouldFallback(%v) = %v, want false", tt.err, result)
			}
		})
	}
}

func TestNewFallbackPolicy(t *testing.T) {
	tests := []struct {
		name        string
		policyType  string
		expectError bool
	}{
		{"selective policy", "selective", false},
		{"always policy", "always", false},
		{"never policy", "never", false},
		{"empty defaults to selective", "", false},
		{"invalid policy", "invalid", true},
		{"unknown policy", "foobar", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			policy, err := NewFallbackPolicy(tt.policyType)
			if tt.expectError {
				if err == nil {
					t.Errorf("NewFallbackPolicy(%q) expected error, got nil", tt.policyType)
				}
				if policy != nil {
					t.Errorf("NewFallbackPolicy(%q) expected nil policy on error, got %v", tt.policyType, policy)
				}
			} else {
				if err != nil {
					t.Errorf("NewFallbackPolicy(%q) unexpected error: %v", tt.policyType, err)
				}
				if policy == nil {
					t.Errorf("NewFallbackPolicy(%q) expected policy, got nil", tt.policyType)
				}
			}
		})
	}
}
