package transport

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"npc_service/internal/contextstore"
	"npc_service/internal/registry"
)

// TestWSHandler_PersistentConnection verifies the WebSocket stays alive for multiple requests
func TestWSHandler_PersistentConnection(t *testing.T) {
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
	rtr, mockExec := newMockRouterExecutor("", nil)

	handler := &WSHandler{
		Store:    store,
		Reg:      reg,
		Router:   rtr,
		Executor: mockExec,
	}

	// Start test server
	server := httptest.NewServer(handler)
	defer server.Close()

	// Connect WebSocket client
	wsURL := "ws" + strings.TrimPrefix(server.URL, "http")
	ws, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("Failed to connect WebSocket: %v", err)
	}
	defer ws.Close()

	// Test Case: Send 3 sequential requests on the same connection
	requests := []struct {
		message          string
		expectedResponse string
	}{
		{"First message", "Response 1"},
		{"Second message", "Response 2"},
		{"Third message", "Response 3"},
	}

	for i, tc := range requests {
		// Update mock response for this request
		mockExec.response = tc.expectedResponse

		// Send interact.request
		req := interactRequest{
			Type:      "interact.request",
			NPC:       "test-npc",
			SessionID: "persistent-session",
			Message:   tc.message,
		}

		if err := ws.WriteJSON(req); err != nil {
			t.Fatalf("Request %d: Failed to send: %v", i+1, err)
		}

		// Read response frames until interact.done
		var textDeltas []string
		var gotDone bool

		ws.SetReadDeadline(time.Now().Add(2 * time.Second))
		for {
			var frame textFrame
			if err := ws.ReadJSON(&frame); err != nil {
				t.Fatalf("Request %d: Failed to read frame: %v", i+1, err)
			}

			switch frame.Type {
			case "interact.text":
				textDeltas = append(textDeltas, frame.Delta)
			case "interact.done":
				gotDone = true
			case "error":
				t.Fatalf("Request %d: Got error frame: %s - %s", i+1, frame.Code, frame.Msg)
			}

			if gotDone {
				break
			}
		}

		// Verify response
		fullText := strings.Join(textDeltas, "")
		if fullText != tc.expectedResponse {
			t.Errorf("Request %d: Expected response %q, got %q", i+1, tc.expectedResponse, fullText)
		}

		if !gotDone {
			t.Errorf("Request %d: Did not receive interact.done", i+1)
		}

		t.Logf("Request %d: Successfully completed", i+1)
	}

	// Verify session has all 6 turns (3 user + 3 npc)
	ctx, ok := store.Get("persistent-session", "test-npc")
	if !ok {
		t.Fatal("Session not found in store")
	}

	turns := ctx.GetTurns()
	if len(turns) != 6 {
		t.Errorf("Expected 6 turns, got %d", len(turns))
	}
}

// TestWSHandler_ValidationErrorKeepsConnectionAlive verifies bad requests don't close the connection
func TestWSHandler_ValidationErrorKeepsConnectionAlive(t *testing.T) {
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
	rtr, mockExec := newMockRouterExecutor("Good response", nil)

	handler := &WSHandler{
		Store:    store,
		Reg:      reg,
		Router:   rtr,
		Executor: mockExec,
	}

	server := httptest.NewServer(handler)
	defer server.Close()

	wsURL := "ws" + strings.TrimPrefix(server.URL, "http")
	ws, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("Failed to connect WebSocket: %v", err)
	}
	defer ws.Close()

	// Send invalid request (missing message)
	invalidReq := map[string]interface{}{
		"type":       "interact.request",
		"npc":        "test-npc",
		"session_id": "test",
		// missing "message" field
	}

	if err := ws.WriteJSON(invalidReq); err != nil {
		t.Fatalf("Failed to send invalid request: %v", err)
	}

	// Should receive error frame
	var errorFrame textFrame
	ws.SetReadDeadline(time.Now().Add(1 * time.Second))
	if err := ws.ReadJSON(&errorFrame); err != nil {
		t.Fatalf("Failed to read error frame: %v", err)
	}

	if errorFrame.Type != "error" {
		t.Errorf("Expected error frame, got %s", errorFrame.Type)
	}

	// Connection should still be alive - send valid request
	validReq := interactRequest{
		Type:      "interact.request",
		NPC:       "test-npc",
		SessionID: "test",
		Message:   "Hello",
	}

	if err := ws.WriteJSON(validReq); err != nil {
		t.Fatalf("Failed to send valid request after error: %v", err)
	}

	// Should receive response
	var gotDone bool
	ws.SetReadDeadline(time.Now().Add(2 * time.Second))
	for {
		var frame textFrame
		if err := ws.ReadJSON(&frame); err != nil {
			t.Fatalf("Failed to read frame: %v", err)
		}

		if frame.Type == "interact.done" {
			gotDone = true
			break
		}
	}

	if !gotDone {
		t.Error("Did not receive interact.done after valid request")
	}

	t.Log("Connection stayed alive after validation error - success!")
}

// TestWSHandler_UnknownNPCKeepsConnectionAlive verifies unknown NPC errors don't close connection
func TestWSHandler_UnknownNPCKeepsConnectionAlive(t *testing.T) {
	tmpDir := t.TempDir()
	personaFile := filepath.Join(tmpDir, "known-npc.md")
	personaContent := `---
id: known-npc
name: Known NPC
---
Test`
	if err := os.WriteFile(personaFile, []byte(personaContent), 0644); err != nil {
		t.Fatal(err)
	}

	reg, err := registry.NewFileRegistry(tmpDir)
	if err != nil {
		t.Fatalf("Failed to create registry: %v", err)
	}

	store := contextstore.NewInMemoryStore()
	rtr, mockExec := newMockRouterExecutor("Response", nil)

	handler := &WSHandler{
		Store:    store,
		Reg:      reg,
		Router:   rtr,
		Executor: mockExec,
	}

	server := httptest.NewServer(handler)
	defer server.Close()

	wsURL := "ws" + strings.TrimPrefix(server.URL, "http")
	ws, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("Failed to connect WebSocket: %v", err)
	}
	defer ws.Close()

	// Request unknown NPC
	unknownReq := interactRequest{
		Type:      "interact.request",
		NPC:       "nonexistent-npc",
		SessionID: "test",
		Message:   "Hello",
	}

	if err := ws.WriteJSON(unknownReq); err != nil {
		t.Fatalf("Failed to send request: %v", err)
	}

	// Should receive error
	var errorFrame textFrame
	ws.SetReadDeadline(time.Now().Add(1 * time.Second))
	if err := ws.ReadJSON(&errorFrame); err != nil {
		t.Fatalf("Failed to read error: %v", err)
	}

	if errorFrame.Type != "error" || errorFrame.Code != "NPC_NOT_FOUND" {
		t.Errorf("Expected NPC_NOT_FOUND error, got %s/%s", errorFrame.Type, errorFrame.Code)
	}

	// Send valid request with known NPC
	validReq := interactRequest{
		Type:      "interact.request",
		NPC:       "known-npc",
		SessionID: "test",
		Message:   "Hello",
	}

	if err := ws.WriteJSON(validReq); err != nil {
		t.Fatalf("Failed to send valid request: %v", err)
	}

	// Should receive response
	var gotDone bool
	ws.SetReadDeadline(time.Now().Add(2 * time.Second))
	for {
		var frame textFrame
		if err := ws.ReadJSON(&frame); err != nil {
			t.Fatalf("Failed to read frame: %v", err)
		}

		if frame.Type == "interact.done" {
			gotDone = true
			break
		}
	}

	if !gotDone {
		t.Error("Did not receive response after NPC error")
	}

	t.Log("Connection stayed alive after NPC_NOT_FOUND error - success!")
}
