package transport

import (
	"context"
	"net/http/httptest"
	"npc_service/internal/brain"
	"npc_service/internal/contextstore"
	"npc_service/internal/npc"
	"npc_service/internal/registry"
	"strings"
	"testing"

	"github.com/gorilla/websocket"
)

// Mock brain for multiple deltas
type multiDeltaBrain struct {
	deltas []string
}

func (m *multiDeltaBrain) Generate(
	ctx context.Context,
	persona registry.Persona,
	session npc.SessionContext,
	userMessage string,
	cb brain.DeltaCallback,
) error {
	for _, delta := range m.deltas {
		if err := cb(delta); err != nil {
			return err
		}
	}
	return nil
}

func setupWSTestServer(handler *WSHandler) (*httptest.Server, string) {
	server := httptest.NewServer(handler)
	wsURL := "ws" + strings.TrimPrefix(server.URL, "http")
	return server, wsURL
}

func TestWSHandler_Success(t *testing.T) {
	store := contextstore.NewInMemoryStore()
	reg := &mockRegistry{
		personas: map[string]registry.Persona{
			"test_npc": {ID: "test_npc", Name: "Test", Body: "Persona"},
		},
	}
	rtr, exec := newMockRouterExecutor("NPC response", nil)
	ttsStreamer := &mockTTS{}

	handler := &WSHandler{
		Store:    store,
		Reg:      reg,
		Router:   rtr,
		Executor: exec,
		TTS:      ttsStreamer,
	}

	server, wsURL := setupWSTestServer(handler)
	defer server.Close()

	// Connect WebSocket client
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("Failed to connect: %v", err)
	}
	defer conn.Close()

	// Send interact.request
	req := interactRequest{
		Type:        "interact.request",
		NPC:         "test_npc",
		SessionID:   "session-1",
		Message:     "Hello",
		StreamAudio: false,
	}

	if err := conn.WriteJSON(req); err != nil {
		t.Fatalf("Failed to send request: %v", err)
	}

	// Read text frame
	var textResp textFrame
	if err := conn.ReadJSON(&textResp); err != nil {
		t.Fatalf("Failed to read text frame: %v", err)
	}

	if textResp.Type != "interact.text" {
		t.Errorf("Frame type = %q, want %q", textResp.Type, "interact.text")
	}

	if textResp.Delta != "NPC response" {
		t.Errorf("Delta = %q, want %q", textResp.Delta, "NPC response")
	}

	// Read done frame
	var doneResp textFrame
	if err := conn.ReadJSON(&doneResp); err != nil {
		t.Fatalf("Failed to read done frame: %v", err)
	}

	if doneResp.Type != "interact.done" {
		t.Errorf("Done frame type = %q, want %q", doneResp.Type, "interact.done")
	}

	// Verify session was saved
	if store.Size() != 1 {
		t.Errorf("Store size = %d, want 1", store.Size())
	}

	ctx, ok := store.Get("session-1", "test_npc")
	if !ok {
		t.Fatal("Session not found")
	}

	if len(ctx.RecentTurns) != 2 {
		t.Errorf("len(RecentTurns) = %d, want 2", len(ctx.RecentTurns))
	}
}

func TestWSHandler_InvalidRequest(t *testing.T) {
	rtr, exec := newMockRouterExecutor("", nil)
	handler := &WSHandler{
		Store:    contextstore.NewInMemoryStore(),
		Reg:      &mockRegistry{},
		Router:   rtr,
		Executor: exec,
		TTS:      &mockTTS{},
	}

	server, wsURL := setupWSTestServer(handler)
	defer server.Close()

	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("Failed to connect: %v", err)
	}
	defer conn.Close()

	// Send invalid JSON
	if err := conn.WriteMessage(websocket.TextMessage, []byte("invalid json")); err != nil {
		t.Fatalf("Failed to send: %v", err)
	}

	// Should receive error frame
	var resp textFrame
	if err := conn.ReadJSON(&resp); err != nil {
		t.Fatalf("Failed to read response: %v", err)
	}

	if resp.Type != "error" {
		t.Errorf("Response type = %q, want %q", resp.Type, "error")
	}

	if resp.Code != "BAD_REQUEST" {
		t.Errorf("Error code = %q, want %q", resp.Code, "BAD_REQUEST")
	}
}

func TestWSHandler_WrongType(t *testing.T) {
	rtr, exec := newMockRouterExecutor("", nil)
	handler := &WSHandler{
		Store:    contextstore.NewInMemoryStore(),
		Reg:      &mockRegistry{},
		Router:   rtr,
		Executor: exec,
		TTS:      &mockTTS{},
	}

	server, wsURL := setupWSTestServer(handler)
	defer server.Close()

	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("Failed to connect: %v", err)
	}
	defer conn.Close()

	// Send valid JSON but wrong type
	wrongReq := map[string]string{"type": "wrong.type"}
	if err := conn.WriteJSON(wrongReq); err != nil {
		t.Fatalf("Failed to send: %v", err)
	}

	// Should receive error frame
	var resp textFrame
	if err := conn.ReadJSON(&resp); err != nil {
		t.Fatalf("Failed to read response: %v", err)
	}

	if resp.Type != "error" {
		t.Errorf("Response type = %q, want %q", resp.Type, "error")
	}
}

func TestWSHandler_UnknownNPC(t *testing.T) {
	rtr, exec := newMockRouterExecutor("", nil)
	handler := &WSHandler{
		Store:    contextstore.NewInMemoryStore(),
		Reg:      &mockRegistry{personas: map[string]registry.Persona{}},
		Router:   rtr,
		Executor: exec,
		TTS:      &mockTTS{},
	}

	server, wsURL := setupWSTestServer(handler)
	defer server.Close()

	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("Failed to connect: %v", err)
	}
	defer conn.Close()

	req := interactRequest{
		Type:      "interact.request",
		NPC:       "unknown",
		SessionID: "session-1",
		Message:   "Hello",
	}

	if err := conn.WriteJSON(req); err != nil {
		t.Fatalf("Failed to send: %v", err)
	}

	// Should receive error frame
	var resp textFrame
	if err := conn.ReadJSON(&resp); err != nil {
		t.Fatalf("Failed to read response: %v", err)
	}

	if resp.Type != "error" {
		t.Errorf("Response type = %q, want %q", resp.Type, "error")
	}

	if resp.Code != "NPC_NOT_FOUND" {
		t.Errorf("Error code = %q, want %q", resp.Code, "NPC_NOT_FOUND")
	}
}

func TestWSHandler_WithAudio(t *testing.T) {
	store := contextstore.NewInMemoryStore()
	reg := &mockRegistry{
		personas: map[string]registry.Persona{
			"npc": {ID: "npc"},
		},
	}
	rtr, exec := newMockRouterExecutor("Response", nil)
	audioData := []byte("audio chunk")
	ttsStreamer := &mockTTS{data: audioData}

	handler := &WSHandler{
		Store:    store,
		Reg:      reg,
		Router:   rtr,
		Executor: exec,
		TTS:      ttsStreamer,
	}

	server, wsURL := setupWSTestServer(handler)
	defer server.Close()

	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("Failed to connect: %v", err)
	}
	defer conn.Close()

	req := interactRequest{
		Type:        "interact.request",
		NPC:         "npc",
		SessionID:   "session-1",
		Message:     "Hello",
		StreamAudio: true,
	}

	if err := conn.WriteJSON(req); err != nil {
		t.Fatalf("Failed to send: %v", err)
	}

	// Read text frame
	var textResp textFrame
	if err := conn.ReadJSON(&textResp); err != nil {
		t.Fatalf("Failed to read text frame: %v", err)
	}

	if textResp.Type != "interact.text" {
		t.Errorf("Text frame type = %q, want %q", textResp.Type, "interact.text")
	}

	// Read binary frame (audio)
	msgType, audioResp, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("Failed to read audio frame: %v", err)
	}

	if msgType != websocket.BinaryMessage {
		t.Errorf("Message type = %d, want %d (binary)", msgType, websocket.BinaryMessage)
	}

	if string(audioResp) != string(audioData) {
		t.Errorf("Audio data = %q, want %q", audioResp, audioData)
	}

	// Read done frame
	var doneResp textFrame
	if err := conn.ReadJSON(&doneResp); err != nil {
		t.Fatalf("Failed to read done frame: %v", err)
	}

	if doneResp.Type != "interact.done" {
		t.Errorf("Done frame type = %q, want %q", doneResp.Type, "interact.done")
	}
}

func TestWSHandler_BrainError_NoContextSave(t *testing.T) {
	store := contextstore.NewInMemoryStore()
	reg := &mockRegistry{
		personas: map[string]registry.Persona{
			"npc": {ID: "npc"},
		},
	}
	rtr, exec := newMockRouterExecutor("", context.DeadlineExceeded)

	handler := &WSHandler{
		Store:    store,
		Reg:      reg,
		Router:   rtr,
		Executor: exec,
		TTS:      &mockTTS{},
	}

	server, wsURL := setupWSTestServer(handler)
	defer server.Close()

	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("Failed to connect: %v", err)
	}
	defer conn.Close()

	req := interactRequest{
		Type:      "interact.request",
		NPC:       "npc",
		SessionID: "session-1",
		Message:   "Hello",
	}

	if err := conn.WriteJSON(req); err != nil {
		t.Fatalf("Failed to send: %v", err)
	}

	// Read done frame (brain error, no text frame)
	var doneResp textFrame
	if err := conn.ReadJSON(&doneResp); err != nil {
		t.Fatalf("Failed to read done frame: %v", err)
	}

	// Per spec: brain error should NOT save context
	if store.Size() != 0 {
		t.Errorf("Store size = %d, want 0 (brain error should not save)", store.Size())
	}
}

func TestWSHandler_SessionPersistence(t *testing.T) {
	store := contextstore.NewInMemoryStore()
	reg := &mockRegistry{
		personas: map[string]registry.Persona{
			"npc": {ID: "npc"},
		},
	}
	rtr, exec := newMockRouterExecutor("Response", nil)

	handler := &WSHandler{
		Store:    store,
		Reg:      reg,
		Router:   rtr,
		Executor: exec,
		TTS:      &mockTTS{},
	}

	server, wsURL := setupWSTestServer(handler)
	defer server.Close()

	// First connection
	conn1, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("Failed to connect: %v", err)
	}

	req := interactRequest{
		Type:      "interact.request",
		NPC:       "npc",
		SessionID: "persist-test",
		Message:   "First",
	}

	conn1.WriteJSON(req)
	// Drain responses
	var resp textFrame
	conn1.ReadJSON(&resp)
	conn1.ReadJSON(&resp)
	conn1.Close()

	// Second connection (same session)
	conn2, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("Failed to connect: %v", err)
	}
	defer conn2.Close()

	req.Message = "Second"
	conn2.WriteJSON(req)
	conn2.ReadJSON(&resp)
	conn2.ReadJSON(&resp)

	// Verify session has both interactions
	ctx, ok := store.Get("persist-test", "npc")
	if !ok {
		t.Fatal("Session not found")
	}

	if len(ctx.RecentTurns) != 4 {
		t.Errorf("len(RecentTurns) = %d, want 4", len(ctx.RecentTurns))
	}

	if ctx.RecentTurns[0].Text != "First" {
		t.Errorf("Turn[0].Text = %q, want %q", ctx.RecentTurns[0].Text, "First")
	}

	if ctx.RecentTurns[2].Text != "Second" {
		t.Errorf("Turn[2].Text = %q, want %q", ctx.RecentTurns[2].Text, "Second")
	}
}

func TestWSHandler_TouchUpdatesLastSeen(t *testing.T) {
	store := contextstore.NewInMemoryStore()
	reg := &mockRegistry{
		personas: map[string]registry.Persona{
			"npc": {ID: "npc"},
		},
	}
	rtr, exec := newMockRouterExecutor("Response", nil)

	handler := &WSHandler{
		Store:    store,
		Reg:      reg,
		Router:   rtr,
		Executor: exec,
		TTS:      &mockTTS{},
	}

	server, wsURL := setupWSTestServer(handler)
	defer server.Close()

	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("Failed to connect: %v", err)
	}
	defer conn.Close()

	req := interactRequest{
		Type:      "interact.request",
		NPC:       "npc",
		SessionID: "session-1",
		Message:   "Test",
	}

	conn.WriteJSON(req)

	// Drain responses
	var resp textFrame
	conn.ReadJSON(&resp)
	conn.ReadJSON(&resp)

	// Verify LastSeen was updated
	ctx, ok := store.Get("session-1", "npc")
	if !ok {
		t.Fatal("Session not found")
	}

	if ctx.LastSeen.IsZero() {
		t.Error("LastSeen was not updated")
	}
}

func TestWSHandler_MultipleNPCsSameSession(t *testing.T) {
	store := contextstore.NewInMemoryStore()
	reg := &mockRegistry{
		personas: map[string]registry.Persona{
			"npc1": {ID: "npc1"},
			"npc2": {ID: "npc2"},
		},
	}
	rtr, exec := newMockRouterExecutor("Response", nil)

	handler := &WSHandler{
		Store:    store,
		Reg:      reg,
		Router:   rtr,
		Executor: exec,
		TTS:      &mockTTS{},
	}

	server, wsURL := setupWSTestServer(handler)
	defer server.Close()

	// Same session, different NPCs
	for _, npcID := range []string{"npc1", "npc2"} {
		conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
		if err != nil {
			t.Fatalf("Failed to connect: %v", err)
		}

		req := interactRequest{
			Type:      "interact.request",
			NPC:       npcID,
			SessionID: "shared-session",
			Message:   "Test",
		}

		conn.WriteJSON(req)

		// Drain responses
		var resp textFrame
		conn.ReadJSON(&resp)
		conn.ReadJSON(&resp)

		conn.Close()
	}

	// Should have 2 separate contexts
	if store.Size() != 2 {
		t.Errorf("Store size = %d, want 2 (same session, different NPCs)", store.Size())
	}

	_, ok1 := store.Get("shared-session", "npc1")
	_, ok2 := store.Get("shared-session", "npc2")

	if !ok1 || !ok2 {
		t.Error("Both NPC contexts should exist for same session")
	}
}

func TestWSHandler_StreamingMultipleDeltas(t *testing.T) {
	store := contextstore.NewInMemoryStore()
	reg := &mockRegistry{
		personas: map[string]registry.Persona{
			"npc": {ID: "npc"},
		},
	}

	rtr, exec := newMockRouterExecutorMultiDelta([]string{"Hello", " ", "world"})

	handler := &WSHandler{
		Store:    store,
		Reg:      reg,
		Router:   rtr,
		Executor: exec,
		TTS:      &mockTTS{},
	}

	server, wsURL := setupWSTestServer(handler)
	defer server.Close()

	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("Failed to connect: %v", err)
	}
	defer conn.Close()

	req := interactRequest{
		Type:      "interact.request",
		NPC:       "npc",
		SessionID: "session-1",
		Message:   "Test",
	}

	conn.WriteJSON(req)

	// Read multiple text frames
	expectedDeltas := []string{"Hello", " ", "world"}
	receivedDeltas := []string{}
	for i := 0; i < len(expectedDeltas); i++ {
		var resp textFrame
		if err := conn.ReadJSON(&resp); err != nil {
			t.Fatalf("Failed to read frame %d: %v", i, err)
		}

		if resp.Type == "interact.text" {
			receivedDeltas = append(receivedDeltas, resp.Delta)
		}
	}

	// Read done frame
	var doneResp textFrame
	conn.ReadJSON(&doneResp)

	// Verify all deltas received
	if len(receivedDeltas) != len(expectedDeltas) {
		t.Errorf("Received %d deltas, want %d", len(receivedDeltas), len(expectedDeltas))
	}

	for i, delta := range receivedDeltas {
		if delta != expectedDeltas[i] {
			t.Errorf("Delta[%d] = %q, want %q", i, delta, expectedDeltas[i])
		}
	}

	// Verify full response saved
	ctx, _ := store.Get("session-1", "npc")
	fullText := ""
	for _, d := range expectedDeltas {
		fullText += d
	}

	if ctx.RecentTurns[1].Text != fullText {
		t.Errorf("Saved NPC turn = %q, want %q", ctx.RecentTurns[1].Text, fullText)
	}
}
