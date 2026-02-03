package transport

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"npc_service/internal/contextstore"
	"npc_service/internal/registry"
)

func TestNPCMessageHandler_BasicRequest(t *testing.T) {
	// Setup test registry
	tmpDir := t.TempDir()
	personaFile := filepath.Join(tmpDir, "test-npc.md")
	personaContent := `---
id: test-npc
name: Test NPC
---
You are a test NPC`
	if err := os.WriteFile(personaFile, []byte(personaContent), 0644); err != nil {
		t.Fatal(err)
	}

	reg, err := registry.NewFileRegistry(tmpDir)
	if err != nil {
		t.Fatalf("Failed to create registry: %v", err)
	}

	store := contextstore.NewInMemoryStore()
	rtr, mockExec := newMockRouterExecutor("Hello traveler!", nil)

	handler := &NPCMessageHandler{
		Store:    store,
		Reg:      reg,
		Router:   rtr,
		Executor: mockExec,
		TTS:      nil, // No TTS for this test
	}

	// Create request
	reqBody := npcMessageRequest{
		SessionID: "test-session",
		NPCID:     "test-npc",
		Text:      "Hello!",
	}
	bodyBytes, _ := json.Marshal(reqBody)

	req := httptest.NewRequest(http.MethodPost, "/npc/message", bytes.NewReader(bodyBytes))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	// Execute
	handler.ServeHTTP(w, req)

	// Assert
	if w.Code != http.StatusOK {
		body, _ := io.ReadAll(w.Body)
		t.Fatalf("Expected status 200, got %d. Body: %s", w.Code, body)
	}

	var resp npcMessageResponse
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("Failed to decode response: %v", err)
	}

	if resp.Text != "Hello traveler!" {
		t.Errorf("Expected text 'Hello traveler!', got %q", resp.Text)
	}

	if resp.Audio != nil {
		t.Errorf("Expected audio to be null, got %v", resp.Audio)
	}
}

func TestNPCMessageHandler_SessionPersistence(t *testing.T) {
	// Setup test registry
	tmpDir := t.TempDir()
	personaFile := filepath.Join(tmpDir, "npc1.md")
	personaContent := `---
id: npc1
name: NPC 1
---
Test persona`
	if err := os.WriteFile(personaFile, []byte(personaContent), 0644); err != nil {
		t.Fatal(err)
	}

	reg, err := registry.NewFileRegistry(tmpDir)
	if err != nil {
		t.Fatalf("Failed to create registry: %v", err)
	}

	store := contextstore.NewInMemoryStore()
	rtr, mockExec := newMockRouterExecutor("Response", nil)

	handler := &NPCMessageHandler{
		Store:    store,
		Reg:      reg,
		Router:   rtr,
		Executor: mockExec,
		TTS:      nil,
	}

	sessionID := "persist-test"

	// First request
	reqBody1 := npcMessageRequest{SessionID: sessionID, NPCID: "npc1", Text: "First message"}
	bodyBytes1, _ := json.Marshal(reqBody1)
	req1 := httptest.NewRequest(http.MethodPost, "/npc/message", bytes.NewReader(bodyBytes1))
	w1 := httptest.NewRecorder()
	handler.ServeHTTP(w1, req1)

	// Second request (same session)
	reqBody2 := npcMessageRequest{SessionID: sessionID, NPCID: "npc1", Text: "Second message"}
	bodyBytes2, _ := json.Marshal(reqBody2)
	req2 := httptest.NewRequest(http.MethodPost, "/npc/message", bytes.NewReader(bodyBytes2))
	w2 := httptest.NewRecorder()
	handler.ServeHTTP(w2, req2)

	// Verify session has 4 turns (2 user, 2 npc)
	ctx, ok := store.Get(sessionID, "npc1")
	if !ok {
		t.Fatal("Session not found in store")
	}

	turns := ctx.GetTurns()
	if len(turns) != 4 {
		t.Errorf("Expected 4 turns, got %d", len(turns))
	}

	// Verify turn order
	if turns[0].Role != "user" || turns[0].Text != "First message" {
		t.Errorf("Turn 0 mismatch: %+v", turns[0])
	}
	if turns[2].Role != "user" || turns[2].Text != "Second message" {
		t.Errorf("Turn 2 mismatch: %+v", turns[2])
	}
}

func TestNPCMessageHandler_MissingFields(t *testing.T) {
	handler := &NPCMessageHandler{}

	tests := []struct {
		name       string
		body       string
		wantStatus int
		wantError  string
	}{
		{
			name:       "missing session_id",
			body:       `{"npc_id":"test","text":"hello"}`,
			wantStatus: http.StatusBadRequest,
			wantError:  "session_id is required",
		},
		{
			name:       "missing npc_id",
			body:       `{"session_id":"test","text":"hello"}`,
			wantStatus: http.StatusBadRequest,
			wantError:  "npc_id is required",
		},
		{
			name:       "missing text",
			body:       `{"session_id":"test","npc_id":"test"}`,
			wantStatus: http.StatusBadRequest,
			wantError:  "text is required",
		},
		{
			name:       "invalid json",
			body:       `{invalid`,
			wantStatus: http.StatusBadRequest,
			wantError:  "Invalid JSON",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/npc/message", bytes.NewReader([]byte(tt.body)))
			w := httptest.NewRecorder()

			handler.ServeHTTP(w, req)

			if w.Code != tt.wantStatus {
				t.Errorf("Expected status %d, got %d", tt.wantStatus, w.Code)
			}
		})
	}
}

func TestNPCMessageHandler_MethodNotAllowed(t *testing.T) {
	handler := &NPCMessageHandler{}

	req := httptest.NewRequest(http.MethodGet, "/npc/message", nil)
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	if w.Code != http.StatusMethodNotAllowed {
		t.Errorf("Expected status 405, got %d", w.Code)
	}
}
