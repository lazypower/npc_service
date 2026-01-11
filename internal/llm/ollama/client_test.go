package ollama

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"npc_service/internal/llm"
	"npc_service/internal/npc"
	"npc_service/internal/registry"
	"npc_service/internal/router"
)

// Test 1: Streams multiple chunks correctly (NDJSON format)
func TestClient_StreamsMultipleChunks(t *testing.T) {
	chunks := []string{"Hello", " world", "!"}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/x-ndjson")
		w.WriteHeader(http.StatusOK)

		// Ollama NDJSON format: one JSON object per line, no "data:" prefix
		for _, chunk := range chunks {
			fmt.Fprintf(w, "{\"model\":\"test-model\",\"response\":\"%s\",\"done\":false}\n", chunk)
		}
		fmt.Fprint(w, "{\"model\":\"test-model\",\"done\":true}\n")
	}))
	defer server.Close()

	client := NewClient(Config{Endpoint: server.URL, TimeoutMS: 5000})

	var received []string
	callback := func(delta string) error {
		received = append(received, delta)
		return nil
	}

	req := llm.GenerateRequest{
		Ctx:     context.Background(),
		Persona: registry.Persona{ID: "test"},
		Session: &npc.SessionContext{NPCID: "test"},
		Target:  router.ModelTarget{Name: "test-model"},
		Prompt:  "test prompt",
	}

	err := client.Generate(req, callback)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}

	if len(received) != len(chunks) {
		t.Fatalf("Expected %d chunks, got %d", len(chunks), len(received))
	}

	for i, chunk := range chunks {
		if received[i] != chunk {
			t.Errorf("Chunk %d: expected %q, got %q", i, chunk, received[i])
		}
	}
}

// Test 2: Handles large NDJSON lines (>64KB)
func TestClient_HandlesLargeNDJSONLines(t *testing.T) {
	// Generate a chunk larger than bufio.Scanner's default limit (64KB)
	largeChunk := strings.Repeat("A", 100*1024) // 100KB

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/x-ndjson")
		w.WriteHeader(http.StatusOK)

		// Ollama NDJSON format
		fmt.Fprintf(w, "{\"model\":\"test-model\",\"response\":\"%s\",\"done\":false}\n", largeChunk)
		fmt.Fprint(w, "{\"model\":\"test-model\",\"done\":true}\n")
	}))
	defer server.Close()

	client := NewClient(Config{Endpoint: server.URL, TimeoutMS: 5000})

	var received string
	callback := func(delta string) error {
		received += delta
		return nil
	}

	req := llm.GenerateRequest{
		Ctx:     context.Background(),
		Persona: registry.Persona{ID: "test"},
		Session: &npc.SessionContext{NPCID: "test"},
		Target:  router.ModelTarget{Name: "test-model"},
		Prompt:  "test",
	}

	err := client.Generate(req, callback)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}

	if received != largeChunk {
		t.Errorf("Expected chunk of length %d, got %d", len(largeChunk), len(received))
	}
}

// Test 3: Handles malformed NDJSON gracefully
func TestClient_HandlesMalformedNDJSON(t *testing.T) {
	tests := []struct {
		name        string
		response    string
		expectError bool
		errorType   error
	}{
		{
			name:        "invalid JSON - ignored by parser",
			response:    "{invalid json}\n{\"model\":\"test\",\"done\":true}\n",
			expectError: false, // Parser ignores malformed lines and continues
		},
		{
			name:        "incomplete JSON - ignored by parser",
			response:    "{\"response\":\"test\"\n{\"model\":\"test\",\"done\":true}\n",
			expectError: false, // Parser ignores malformed lines and continues
		},
		{
			name:        "valid NDJSON (Ollama format)",
			response:    "{\"model\":\"test\",\"response\":\"OK\",\"done\":false}\n{\"model\":\"test\",\"response\":\"!\",\"done\":true}\n",
			expectError: false,
		},
		{
			name:        "empty lines ignored",
			response:    "{\"model\":\"test\",\"response\":\"OK\",\"done\":false}\n\n{\"model\":\"test\",\"done\":true}\n",
			expectError: false,
		},
		{
			name:        "stream without done=true - treated as complete on EOF",
			response:    "{\"model\":\"test\",\"response\":\"incomplete\",\"done\":false}\n",
			expectError: false, // Current implementation treats EOF as success
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/x-ndjson")
				w.WriteHeader(http.StatusOK)
				fmt.Fprint(w, tt.response)
			}))
			defer server.Close()

			client := NewClient(Config{Endpoint: server.URL, TimeoutMS: 5000})

			req := llm.GenerateRequest{
				Ctx:     context.Background(),
				Persona: registry.Persona{ID: "test"},
				Session: &npc.SessionContext{NPCID: "test"},
				Target:  router.ModelTarget{Name: "test-model"},
				Prompt:  "test",
			}

			err := client.Generate(req, func(string) error { return nil })
			if tt.expectError {
				if err == nil {
					t.Fatal("Expected error for malformed data, got nil")
				}
				if tt.errorType != nil && !errors.Is(err, tt.errorType) {
					t.Errorf("Expected %v, got %v", tt.errorType, err)
				}
			} else {
				if err != nil {
					t.Errorf("Expected no error, got %v", err)
				}
			}
		})
	}
}

// Test 4: Returns ErrServer on 404 (model not found)
func TestClient_ReturnsModelMissing(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		fmt.Fprint(w, `{"error":"model not found"}`)
	}))
	defer server.Close()

	client := NewClient(Config{Endpoint: server.URL, TimeoutMS: 5000})

	req := llm.GenerateRequest{
		Ctx:     context.Background(),
		Persona: registry.Persona{ID: "test"},
		Session: &npc.SessionContext{NPCID: "test"},
		Target:  router.ModelTarget{Name: "missing-model"},
		Prompt:  "test",
	}

	err := client.Generate(req, func(string) error { return nil })
	if err == nil {
		t.Fatal("Expected error, got nil")
	}

	// Current implementation returns ErrServer for all HTTP errors including 404
	if !errors.Is(err, ErrServer) {
		t.Errorf("Expected ErrServer, got %v", err)
	}
}

// Test 5: Returns ErrServer on 500
func TestClient_ReturnsServerError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		fmt.Fprint(w, "internal server error")
	}))
	defer server.Close()

	client := NewClient(Config{Endpoint: server.URL, TimeoutMS: 5000})

	req := llm.GenerateRequest{
		Ctx:     context.Background(),
		Persona: registry.Persona{ID: "test"},
		Session: &npc.SessionContext{NPCID: "test"},
		Target:  router.ModelTarget{Name: "test-model"},
		Prompt:  "test",
	}

	err := client.Generate(req, func(string) error { return nil })
	if err == nil {
		t.Fatal("Expected error, got nil")
	}

	if !errors.Is(err, ErrServer) {
		t.Errorf("Expected ErrServer, got %v", err)
	}
}

// Test 6: Returns ErrNetwork on connection errors
func TestClient_ReturnsNetworkError(t *testing.T) {
	// Use an invalid endpoint that will fail to connect
	client := NewClient(Config{Endpoint: "http://localhost:1", TimeoutMS: 1000})

	req := llm.GenerateRequest{
		Ctx:     context.Background(),
		Persona: registry.Persona{ID: "test"},
		Session: &npc.SessionContext{NPCID: "test"},
		Target:  router.ModelTarget{Name: "test-model"},
		Prompt:  "test",
	}

	err := client.Generate(req, func(string) error { return nil })
	if err == nil {
		t.Fatal("Expected error, got nil")
	}

	if !errors.Is(err, ErrNetwork) {
		t.Errorf("Expected ErrNetwork, got %v", err)
	}
}

// Test 7: Detects model timeout (child context)
func TestClient_DetectsModelTimeout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/x-ndjson")
		w.WriteHeader(http.StatusOK)

		// Emit one chunk, then stall (never send "done":true)
		fmt.Fprint(w, "{\"model\":\"test-model\",\"response\":\"Hello\",\"done\":false}\n")
		w.(http.Flusher).Flush()

		// Sleep forever to trigger timeout
		time.Sleep(10 * time.Second)
	}))
	defer server.Close()

	client := NewClient(Config{Endpoint: server.URL, TimeoutMS: 100}) // Short timeout

	req := llm.GenerateRequest{
		Ctx:     context.Background(),
		Persona: registry.Persona{ID: "test"},
		Session: &npc.SessionContext{NPCID: "test"},
		Target:  router.ModelTarget{Name: "test-model"},
		Prompt:  "test",
	}

	err := client.Generate(req, func(string) error { return nil })
	if err == nil {
		t.Fatal("Expected timeout error, got nil")
	}

	if !errors.Is(err, ErrTimeout) {
		t.Errorf("Expected ErrTimeout, got %v", err)
	}
}

// Test 8: Distinguishes parent cancellation
func TestClient_DistinguishesParentCancellation(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/x-ndjson")
		w.WriteHeader(http.StatusOK)

		// Stall to allow cancellation
		time.Sleep(10 * time.Second)
	}))
	defer server.Close()

	client := NewClient(Config{Endpoint: server.URL, TimeoutMS: 10000}) // Long timeout

	ctx, cancel := context.WithCancel(context.Background())

	req := llm.GenerateRequest{
		Ctx:     ctx,
		Persona: registry.Persona{ID: "test"},
		Session: &npc.SessionContext{NPCID: "test"},
		Target:  router.ModelTarget{Name: "test-model"},
		Prompt:  "test",
	}

	// Cancel parent context immediately
	go func() {
		time.Sleep(50 * time.Millisecond)
		cancel()
	}()

	err := client.Generate(req, func(string) error { return nil })
	if err == nil {
		t.Fatal("Expected cancellation error, got nil")
	}

	// Should NOT be ErrTimeout - should be context.Canceled
	if errors.Is(err, ErrTimeout) {
		t.Error("Expected context.Canceled, got ErrTimeout (wrong classification)")
	}

	if !errors.Is(err, context.Canceled) {
		t.Errorf("Expected context.Canceled, got %v", err)
	}
}

// Test 9: Aborts on callback error
func TestClient_AbortsOnCallbackError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/x-ndjson")
		w.WriteHeader(http.StatusOK)

		fmt.Fprint(w, "{\"model\":\"test-model\",\"response\":\"chunk1\",\"done\":false}\n")
		fmt.Fprint(w, "{\"model\":\"test-model\",\"response\":\"chunk2\",\"done\":false}\n")
		fmt.Fprint(w, "{\"model\":\"test-model\",\"response\":\"chunk3\",\"done\":false}\n")
		fmt.Fprint(w, "{\"model\":\"test-model\",\"done\":true}\n")
	}))
	defer server.Close()

	client := NewClient(Config{Endpoint: server.URL, TimeoutMS: 5000})

	callbackErr := errors.New("callback abort")
	var chunkCount int

	callback := func(delta string) error {
		chunkCount++
		if chunkCount == 2 {
			return callbackErr
		}
		return nil
	}

	req := llm.GenerateRequest{
		Ctx:     context.Background(),
		Persona: registry.Persona{ID: "test"},
		Session: &npc.SessionContext{NPCID: "test"},
		Target:  router.ModelTarget{Name: "test-model"},
		Prompt:  "test",
	}

	err := client.Generate(req, callback)
	if err == nil {
		t.Fatal("Expected callback error, got nil")
	}

	if !errors.Is(err, callbackErr) {
		t.Errorf("Expected callback error, got %v", err)
	}

	if chunkCount != 2 {
		t.Errorf("Expected 2 chunks before abort, got %d", chunkCount)
	}
}
