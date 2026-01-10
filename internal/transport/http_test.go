package transport

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"npc_service/internal/brain"
	"npc_service/internal/contextstore"
	"npc_service/internal/npc"
	"npc_service/internal/registry"
	"npc_service/internal/tts"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Mock Brain
type mockBrain struct {
	response string
	err      error
}

func (m *mockBrain) Generate(
	ctx context.Context,
	persona registry.Persona,
	session npc.SessionContext,
	userMessage string,
	cb brain.DeltaCallback,
) error {
	if m.err != nil {
		return m.err
	}
	if m.response != "" {
		cb(m.response)
	}
	return nil
}

// Mock TTS
type mockTTS struct {
	data []byte
	err  error
}

func (m *mockTTS) Stream(ctx context.Context, text string, write tts.BinaryWriter) error {
	if m.err != nil {
		return m.err
	}
	if len(m.data) > 0 {
		write(m.data)
	}
	return nil
}

// Mock Registry
type mockRegistry struct {
	personas map[string]registry.Persona
}

func (m *mockRegistry) Get(npcID string) (registry.Persona, bool) {
	p, ok := m.personas[npcID]
	return p, ok
}

func (m *mockRegistry) List() []registry.Persona {
	result := make([]registry.Persona, 0, len(m.personas))
	for _, p := range m.personas {
		result = append(result, p)
	}
	return result
}

func TestHTTPHandler_Success(t *testing.T) {
	store := contextstore.NewInMemoryStore()
	reg := &mockRegistry{
		personas: map[string]registry.Persona{
			"test_npc": {ID: "test_npc", Name: "Test NPC", Body: "Test persona"},
		},
	}
	rtr, exec := newMockRouterExecutor("NPC response here", nil)
	ttsStreamer := &mockTTS{data: []byte("audio")}

	handler := &HTTPHandler{
		Store:     store,
		Reg:       reg,
		Router:    rtr,
		Executor:  exec,
		TTS:       ttsStreamer,
		AudioDir:  t.TempDir(),
		ServerURL: "http://localhost:8080",
	}

	reqBody := httpRequest{
		NPC:       "test_npc",
		SessionID: "session-1",
		Message:   "Hello",
	}

	body, _ := json.Marshal(reqBody)
	req := httptest.NewRequest("POST", "/v1/interact", bytes.NewReader(body))
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Status code = %d, want %d", w.Code, http.StatusOK)
	}

	var resp httpResponse
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("Failed to decode response: %v", err)
	}

	if resp.NPC != "test_npc" {
		t.Errorf("Response NPC = %q, want %q", resp.NPC, "test_npc")
	}

	if resp.SessionID != "session-1" {
		t.Errorf("Response SessionID = %q, want %q", resp.SessionID, "session-1")
	}

	if resp.Text != "NPC response here" {
		t.Errorf("Response Text = %q, want %q", resp.Text, "NPC response here")
	}

	// Should have audio URL
	if resp.AudioURL == nil {
		t.Error("Response AudioURL is nil, want URL")
	} else if !strings.Contains(*resp.AudioURL, "/audio/") {
		t.Errorf("AudioURL = %q, want to contain '/audio/'", *resp.AudioURL)
	}

	// Verify session was saved
	if store.Size() != 1 {
		t.Errorf("Store size = %d, want 1", store.Size())
	}

	ctx, ok := store.Get("session-1", "test_npc")
	if !ok {
		t.Fatal("Session not found in store")
	}

	if len(ctx.RecentTurns) != 2 {
		t.Errorf("len(RecentTurns) = %d, want 2 (user + npc)", len(ctx.RecentTurns))
	}
}

func TestHTTPHandler_MethodNotAllowed(t *testing.T) {
	handler := &HTTPHandler{}

	req := httptest.NewRequest("GET", "/v1/interact", nil)
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	if w.Code != http.StatusMethodNotAllowed {
		t.Errorf("Status code = %d, want %d", w.Code, http.StatusMethodNotAllowed)
	}
}

func TestHTTPHandler_InvalidJSON(t *testing.T) {
	handler := &HTTPHandler{}

	req := httptest.NewRequest("POST", "/v1/interact", strings.NewReader("invalid json"))
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("Status code = %d, want %d", w.Code, http.StatusBadRequest)
	}
}

func TestHTTPHandler_UnknownNPC(t *testing.T) {
	reg := &mockRegistry{personas: map[string]registry.Persona{}}

	handler := &HTTPHandler{
		Reg: reg,
	}

	reqBody := httpRequest{
		NPC:       "unknown",
		SessionID: "session-1",
		Message:   "Hello",
	}

	body, _ := json.Marshal(reqBody)
	req := httptest.NewRequest("POST", "/v1/interact", bytes.NewReader(body))
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("Status code = %d, want %d", w.Code, http.StatusNotFound)
	}
}

func TestHTTPHandler_BrainError(t *testing.T) {
	store := contextstore.NewInMemoryStore()
	reg := &mockRegistry{
		personas: map[string]registry.Persona{
			"test_npc": {ID: "test_npc"},
		},
	}
	rtr, exec := newMockRouterExecutor("", errors.New("brain failed"))

	handler := &HTTPHandler{
		Store:    store,
		Reg:      reg,
		Router:   rtr,
		Executor: exec,
	}

	reqBody := httpRequest{
		NPC:       "test_npc",
		SessionID: "session-1",
		Message:   "Hello",
	}

	body, _ := json.Marshal(reqBody)
	req := httptest.NewRequest("POST", "/v1/interact", bytes.NewReader(body))
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	// Should still return 200 with empty text
	if w.Code != http.StatusOK {
		t.Errorf("Status code = %d, want %d", w.Code, http.StatusOK)
	}

	var resp httpResponse
	json.NewDecoder(w.Body).Decode(&resp)

	if resp.Text != "" {
		t.Errorf("Response Text = %q, want empty (brain failed)", resp.Text)
	}

	// Session should NOT be saved (per spec: brain error = no context save)
	if store.Size() != 0 {
		t.Errorf("Store size = %d, want 0 (brain error should not save context)", store.Size())
	}
}

func TestHTTPHandler_SessionPersistence(t *testing.T) {
	store := contextstore.NewInMemoryStore()
	reg := &mockRegistry{
		personas: map[string]registry.Persona{
			"npc": {ID: "npc"},
		},
	}
	rtr, exec := newMockRouterExecutor("Response", nil)

	handler := &HTTPHandler{
		Store:     store,
		Reg:       reg,
		Router:    rtr,
		Executor:  exec,
		TTS:       &mockTTS{},
		AudioDir:  "",
		ServerURL: "",
	}

	// First request
	reqBody := httpRequest{NPC: "npc", SessionID: "s1", Message: "First"}
	body, _ := json.Marshal(reqBody)
	req := httptest.NewRequest("POST", "/v1/interact", bytes.NewReader(body))
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	// Second request (same session)
	reqBody.Message = "Second"
	body, _ = json.Marshal(reqBody)
	req = httptest.NewRequest("POST", "/v1/interact", bytes.NewReader(body))
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	// Check session has both interactions
	ctx, ok := store.Get("s1", "npc")
	if !ok {
		t.Fatal("Session not found")
	}

	// Should have 4 turns: user1, npc1, user2, npc2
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

func TestHTTPHandler_NoAudioURL_WhenTTSFails(t *testing.T) {
	store := contextstore.NewInMemoryStore()
	reg := &mockRegistry{
		personas: map[string]registry.Persona{
			"npc": {ID: "npc"},
		},
	}
	rtr, exec := newMockRouterExecutor("Response", nil)
	ttsStreamer := &mockTTS{err: errors.New("tts failed")}

	handler := &HTTPHandler{
		Store:     store,
		Reg:       reg,
		Router:    rtr,
		Executor:  exec,
		TTS:       ttsStreamer,
		AudioDir:  t.TempDir(),
		ServerURL: "http://localhost:8080",
	}

	reqBody := httpRequest{NPC: "npc", SessionID: "s1", Message: "Test"}
	body, _ := json.Marshal(reqBody)
	req := httptest.NewRequest("POST", "/v1/interact", bytes.NewReader(body))
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	var resp httpResponse
	json.NewDecoder(w.Body).Decode(&resp)

	// Should have text but no audio URL
	if resp.Text != "Response" {
		t.Errorf("Response Text = %q, want %q", resp.Text, "Response")
	}

	if resp.AudioURL != nil {
		t.Errorf("Response AudioURL = %v, want nil (TTS failed)", *resp.AudioURL)
	}
}

func TestHTTPHandler_NoAudioURL_WhenNoAudioDir(t *testing.T) {
	store := contextstore.NewInMemoryStore()
	reg := &mockRegistry{
		personas: map[string]registry.Persona{
			"npc": {ID: "npc"},
		},
	}
	rtr, exec := newMockRouterExecutor("Response", nil)
	ttsStreamer := &mockTTS{data: []byte("audio")}

	handler := &HTTPHandler{
		Store:     store,
		Reg:       reg,
		Router:    rtr,
		Executor:  exec,
		TTS:       ttsStreamer,
		AudioDir:  "", // No audio directory configured
		ServerURL: "http://localhost:8080",
	}

	reqBody := httpRequest{NPC: "npc", SessionID: "s1", Message: "Test"}
	body, _ := json.Marshal(reqBody)
	req := httptest.NewRequest("POST", "/v1/interact", bytes.NewReader(body))
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	var resp httpResponse
	json.NewDecoder(w.Body).Decode(&resp)

	if resp.AudioURL != nil {
		t.Errorf("Response AudioURL = %v, want nil (no audio dir)", *resp.AudioURL)
	}
}

func TestHTTPHandler_AudioFileGeneration(t *testing.T) {
	tmpDir := t.TempDir()

	store := contextstore.NewInMemoryStore()
	reg := &mockRegistry{
		personas: map[string]registry.Persona{
			"npc": {ID: "npc"},
		},
	}
	rtr, exec := newMockRouterExecutor("Response", nil)
	audioData := []byte("fake audio data")
	ttsStreamer := &mockTTS{data: audioData}

	handler := &HTTPHandler{
		Store:     store,
		Reg:       reg,
		Router:    rtr,
		Executor:  exec,
		TTS:       ttsStreamer,
		AudioDir:  tmpDir,
		ServerURL: "http://localhost:8080",
	}

	reqBody := httpRequest{NPC: "npc", SessionID: "s1", Message: "Test"}
	body, _ := json.Marshal(reqBody)
	req := httptest.NewRequest("POST", "/v1/interact", bytes.NewReader(body))
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	var resp httpResponse
	json.NewDecoder(w.Body).Decode(&resp)

	// Should have audio URL
	if resp.AudioURL == nil {
		t.Fatal("Response AudioURL is nil")
	}

	// Extract filename from URL
	parts := strings.Split(*resp.AudioURL, "/")
	filename := parts[len(parts)-1]

	// Verify file exists
	audioFilePath := filepath.Join(tmpDir, filename)
	if _, err := os.Stat(audioFilePath); os.IsNotExist(err) {
		t.Errorf("Audio file %q does not exist", audioFilePath)
	}

	// Verify file content
	content, err := os.ReadFile(audioFilePath)
	if err != nil {
		t.Fatalf("Failed to read audio file: %v", err)
	}

	if string(content) != string(audioData) {
		t.Errorf("Audio file content = %q, want %q", content, audioData)
	}
}

func TestHTTPHandler_TouchUpdatesSession(t *testing.T) {
	store := contextstore.NewInMemoryStore()
	reg := &mockRegistry{
		personas: map[string]registry.Persona{
			"npc": {ID: "npc"},
		},
	}
	rtr, exec := newMockRouterExecutor("Response", nil)

	handler := &HTTPHandler{
		Store:    store,
		Reg:      reg,
		Router:   rtr,
		Executor: exec,
		TTS:      &mockTTS{},
	}

	reqBody := httpRequest{NPC: "npc", SessionID: "s1", Message: "Test"}
	body, _ := json.Marshal(reqBody)
	req := httptest.NewRequest("POST", "/v1/interact", bytes.NewReader(body))
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	ctx, ok := store.Get("s1", "npc")
	if !ok {
		t.Fatal("Session not found")
	}

	// LastSeen should be recent
	if ctx.LastSeen.IsZero() {
		t.Error("LastSeen is zero")
	}
}

func TestHTTPHandler_ContentType(t *testing.T) {
	reg := &mockRegistry{
		personas: map[string]registry.Persona{
			"npc": {ID: "npc"},
		},
	}
	rtr, exec := newMockRouterExecutor("Response", nil)

	handler := &HTTPHandler{
		Store:    contextstore.NewInMemoryStore(),
		Reg:      reg,
		Router:   rtr,
		Executor: exec,
		TTS:      &mockTTS{},
	}

	reqBody := httpRequest{NPC: "npc", SessionID: "s1", Message: "Test"}
	body, _ := json.Marshal(reqBody)
	req := httptest.NewRequest("POST", "/v1/interact", bytes.NewReader(body))
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	contentType := w.Header().Get("Content-Type")
	if contentType != "application/json" {
		t.Errorf("Content-Type = %q, want %q", contentType, "application/json")
	}
}
