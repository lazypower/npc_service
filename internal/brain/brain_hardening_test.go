package brain

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"npc_service/internal/config"
	"npc_service/internal/npc"
	"npc_service/internal/registry"
)

func TestGenerateNilCallback(t *testing.T) {
	cfg := config.LLMConfig{
		Endpoint:  "http://localhost:11434/v1",
		Model:     "test-model",
		TimeoutMs: 5000,
	}
	brain := New(cfg)

	persona := registry.Persona{Body: "Test persona"}
	session := npc.SessionContext{RecentTurns: []npc.Turn{}}

	err := brain.Generate(context.Background(), persona, session, "Hello", nil)

	if !errors.Is(err, ErrNilCallback) {
		t.Errorf("Expected ErrNilCallback, got %v", err)
	}
}

func TestGenerateEmptyMessage(t *testing.T) {
	cfg := config.LLMConfig{
		Endpoint:  "http://localhost:11434/v1",
		Model:     "test-model",
		TimeoutMs: 5000,
	}
	brain := New(cfg)

	persona := registry.Persona{Body: "Test persona"}
	session := npc.SessionContext{RecentTurns: []npc.Turn{}}
	callback := func(delta string) error { return nil }

	tests := []struct {
		name    string
		message string
	}{
		{"empty string", ""},
		{"whitespace only", "   "},
		{"tabs and spaces", "\t  \n  "},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := brain.Generate(context.Background(), persona, session, tt.message, callback)
			if !errors.Is(err, ErrEmptyMessage) {
				t.Errorf("Expected ErrEmptyMessage for %q, got %v", tt.message, err)
			}
		})
	}
}

func TestGenerateErrorCategories(t *testing.T) {
	tests := []struct {
		name           string
		statusCode     int
		expectedError  error
		errorSubstring string
	}{
		{"rate limited", 429, ErrRateLimited, "429"},
		{"server error 500", 500, ErrServer, "500"},
		{"server error 502", 502, ErrServer, "502"},
		{"server error 503", 503, ErrServer, "503"},
		{"server error 504", 504, ErrServer, "504"},
		{"client error 400", 400, ErrClient, "400"},
		{"client error 401", 401, ErrClient, "401"},
		{"client error 403", 403, ErrClient, "403"},
		{"client error 404", 404, ErrClient, "404"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Create mock server
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tt.statusCode)
			}))
			defer server.Close()

			cfg := config.LLMConfig{
				Endpoint:  server.URL,
				Model:     "test-model",
				TimeoutMs: 5000,
			}
			brain := New(cfg)

			persona := registry.Persona{Body: "Test persona"}
			session := npc.SessionContext{RecentTurns: []npc.Turn{}}
			callback := func(delta string) error { return nil }

			err := brain.Generate(context.Background(), persona, session, "test message", callback)

			if err == nil {
				t.Fatal("Expected error, got nil")
			}

			if !errors.Is(err, tt.expectedError) {
				t.Errorf("Expected error type %v, got %v", tt.expectedError, err)
			}

			if !strings.Contains(err.Error(), tt.errorSubstring) {
				t.Errorf("Expected error to contain %q, got %q", tt.errorSubstring, err.Error())
			}
		})
	}
}

func TestGenerateTimeout(t *testing.T) {
	// Create a slow server that delays longer than the timeout
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(200 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	cfg := config.LLMConfig{
		Endpoint:  server.URL,
		Model:     "test-model",
		TimeoutMs: 50, // Very short timeout
	}
	brain := New(cfg)

	persona := registry.Persona{Body: "Test persona"}
	session := npc.SessionContext{RecentTurns: []npc.Turn{}}
	callback := func(delta string) error { return nil }

	err := brain.Generate(context.Background(), persona, session, "test message", callback)

	if err == nil {
		t.Fatal("Expected timeout error, got nil")
	}

	if !errors.Is(err, ErrTimeout) {
		t.Errorf("Expected ErrTimeout, got %v", err)
	}

	if !strings.Contains(err.Error(), "timed out") {
		t.Errorf("Expected error message to contain 'timed out', got %q", err.Error())
	}
}

func TestGenerateCancellation(t *testing.T) {
	// Create a server that waits
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(200 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	cfg := config.LLMConfig{
		Endpoint:  server.URL,
		Model:     "test-model",
		TimeoutMs: 5000,
	}
	brain := New(cfg)

	persona := registry.Persona{Body: "Test persona"}
	session := npc.SessionContext{RecentTurns: []npc.Turn{}}
	callback := func(delta string) error { return nil }

	// Create cancellable context
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // Cancel immediately

	err := brain.Generate(ctx, persona, session, "test message", callback)

	if err == nil {
		t.Fatal("Expected cancellation error, got nil")
	}

	if !errors.Is(err, context.Canceled) {
		t.Errorf("Expected context.Canceled, got %v", err)
	}
}

func TestStreamResponseLargeSSELine(t *testing.T) {
	// Create a large JSON payload (>64KB but <1MB)
	largeContent := strings.Repeat("a", 100*1024) // 100KB of 'a's

	// Mock SSE response with large data line
	sseData := `data: {"choices":[{"delta":{"content":"` + largeContent + `"}}]}` + "\n"
	sseData += "data: [DONE]\n"

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(sseData))
	}))
	defer server.Close()

	cfg := config.LLMConfig{
		Endpoint:  server.URL,
		Model:     "test-model",
		TimeoutMs: 5000,
	}
	brain := New(cfg)

	persona := registry.Persona{Body: "Test persona"}
	session := npc.SessionContext{RecentTurns: []npc.Turn{}}

	receivedContent := ""
	callback := func(delta string) error {
		receivedContent += delta
		return nil
	}

	err := brain.Generate(context.Background(), persona, session, "test message", callback)

	if err != nil {
		t.Fatalf("Expected no error for large SSE line, got %v", err)
	}

	if receivedContent != largeContent {
		t.Errorf("Expected to receive %d chars, got %d", len(largeContent), len(receivedContent))
	}
}

func TestGenerateNetworkError(t *testing.T) {
	// Use invalid endpoint to trigger network error
	cfg := config.LLMConfig{
		Endpoint:  "http://invalid-host-that-does-not-exist.local:9999",
		Model:     "test-model",
		TimeoutMs: 1000,
	}
	brain := New(cfg)

	persona := registry.Persona{Body: "Test persona"}
	session := npc.SessionContext{RecentTurns: []npc.Turn{}}
	callback := func(delta string) error { return nil }

	err := brain.Generate(context.Background(), persona, session, "test message", callback)

	if err == nil {
		t.Fatal("Expected network error, got nil")
	}

	// Should be either ErrNetwork or ErrTimeout (depending on DNS resolution speed)
	if !errors.Is(err, ErrNetwork) && !errors.Is(err, ErrTimeout) {
		t.Errorf("Expected ErrNetwork or ErrTimeout, got %v", err)
	}
}
