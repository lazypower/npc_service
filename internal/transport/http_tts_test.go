package transport

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"npc_service/internal/tts"
	"strings"
	"testing"
)

// Mock TTS adapter for testing
type mockTTSAdapter struct {
	synthesizeFunc func(ctx context.Context, text string) ([]byte, error)
	streamFunc     func(ctx context.Context, text string) (<-chan tts.StreamChunk, error)
}

func (m *mockTTSAdapter) Synthesize(ctx context.Context, text string) ([]byte, error) {
	if m.synthesizeFunc != nil {
		return m.synthesizeFunc(ctx, text)
	}
	return []byte("RIFF....WAVEfmt ....data...."), nil
}

func (m *mockTTSAdapter) Stream(ctx context.Context, text string) (<-chan tts.StreamChunk, error) {
	if m.streamFunc != nil {
		return m.streamFunc(ctx, text)
	}
	ch := make(chan tts.StreamChunk)
	close(ch)
	return ch, nil
}

func TestHTTPTTSHandler_Success(t *testing.T) {
	wavData := []byte("RIFF....WAVEfmt ....data....")
	adapter := &mockTTSAdapter{
		synthesizeFunc: func(ctx context.Context, text string) ([]byte, error) {
			if text != "Hello world" {
				t.Errorf("Synthesize text = %q, want %q", text, "Hello world")
			}
			return wavData, nil
		},
	}

	handler := &HTTPTTSHandler{TTS: adapter}

	reqBody := httpTTSRequest{
		Text:   "Hello world",
		Stream: false,
	}
	body, _ := json.Marshal(reqBody)

	req := httptest.NewRequest("POST", "/tts/text", bytes.NewReader(body))
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Status code = %d, want %d", w.Code, http.StatusOK)
	}

	if ct := w.Header().Get("Content-Type"); ct != "audio/wav" {
		t.Errorf("Content-Type = %q, want %q", ct, "audio/wav")
	}

	if !bytes.Equal(w.Body.Bytes(), wavData) {
		t.Errorf("Response body = %q, want %q", w.Body.Bytes(), wavData)
	}
}

func TestHTTPTTSHandler_MethodNotAllowed(t *testing.T) {
	adapter := &mockTTSAdapter{}
	handler := &HTTPTTSHandler{TTS: adapter}

	req := httptest.NewRequest("GET", "/tts/text", nil)
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	if w.Code != http.StatusMethodNotAllowed {
		t.Errorf("Status code = %d, want %d", w.Code, http.StatusMethodNotAllowed)
	}
}

func TestHTTPTTSHandler_InvalidJSON(t *testing.T) {
	adapter := &mockTTSAdapter{}
	handler := &HTTPTTSHandler{TTS: adapter}

	req := httptest.NewRequest("POST", "/tts/text", strings.NewReader("invalid json"))
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("Status code = %d, want %d", w.Code, http.StatusBadRequest)
	}
}

func TestHTTPTTSHandler_EmptyText(t *testing.T) {
	adapter := &mockTTSAdapter{}
	handler := &HTTPTTSHandler{TTS: adapter}

	reqBody := httpTTSRequest{
		Text: "",
	}
	body, _ := json.Marshal(reqBody)

	req := httptest.NewRequest("POST", "/tts/text", bytes.NewReader(body))
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("Status code = %d, want %d", w.Code, http.StatusBadRequest)
	}

	if !strings.Contains(w.Body.String(), "Text is required") {
		t.Errorf("Error message = %q, want to contain %q", w.Body.String(), "Text is required")
	}
}

func TestHTTPTTSHandler_TextTooLong(t *testing.T) {
	adapter := &mockTTSAdapter{}
	handler := &HTTPTTSHandler{TTS: adapter}

	longText := strings.Repeat("a", 5001)
	reqBody := httpTTSRequest{
		Text: longText,
	}
	body, _ := json.Marshal(reqBody)

	req := httptest.NewRequest("POST", "/tts/text", bytes.NewReader(body))
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("Status code = %d, want %d", w.Code, http.StatusBadRequest)
	}

	if !strings.Contains(w.Body.String(), "Text too long") {
		t.Errorf("Error message = %q, want to contain %q", w.Body.String(), "Text too long")
	}
}

func TestHTTPTTSHandler_SynthesisError(t *testing.T) {
	adapter := &mockTTSAdapter{
		synthesizeFunc: func(ctx context.Context, text string) ([]byte, error) {
			return nil, errors.New("synthesis failed")
		},
	}
	handler := &HTTPTTSHandler{TTS: adapter}

	reqBody := httpTTSRequest{
		Text: "Hello",
	}
	body, _ := json.Marshal(reqBody)

	req := httptest.NewRequest("POST", "/tts/text", bytes.NewReader(body))
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	if w.Code != http.StatusInternalServerError {
		t.Errorf("Status code = %d, want %d", w.Code, http.StatusInternalServerError)
	}
}

func TestHTTPTTSHandler_EmptyAudio(t *testing.T) {
	adapter := &mockTTSAdapter{
		synthesizeFunc: func(ctx context.Context, text string) ([]byte, error) {
			return []byte{}, nil // Empty audio
		},
	}
	handler := &HTTPTTSHandler{TTS: adapter}

	reqBody := httpTTSRequest{
		Text: "Hello",
	}
	body, _ := json.Marshal(reqBody)

	req := httptest.NewRequest("POST", "/tts/text", bytes.NewReader(body))
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	if w.Code != http.StatusInternalServerError {
		t.Errorf("Status code = %d, want %d", w.Code, http.StatusInternalServerError)
	}

	if !strings.Contains(w.Body.String(), "empty audio") {
		t.Errorf("Error message = %q, want to contain %q", w.Body.String(), "empty audio")
	}
}

func TestHTTPTTSHandler_ContextCancellation(t *testing.T) {
	adapter := &mockTTSAdapter{
		synthesizeFunc: func(ctx context.Context, text string) ([]byte, error) {
			// Check if context is canceled
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			return []byte("audio"), nil
		},
	}
	handler := &HTTPTTSHandler{TTS: adapter}

	reqBody := httpTTSRequest{
		Text: "Hello",
	}
	body, _ := json.Marshal(reqBody)

	// Create request with canceled context
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	req := httptest.NewRequest("POST", "/tts/text", bytes.NewReader(body))
	req = req.WithContext(ctx)
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	if w.Code != http.StatusInternalServerError {
		t.Errorf("Status code = %d, want %d", w.Code, http.StatusInternalServerError)
	}
}

func TestHTTPTTSHandler_StreamFieldIgnored(t *testing.T) {
	callCount := 0
	adapter := &mockTTSAdapter{
		synthesizeFunc: func(ctx context.Context, text string) ([]byte, error) {
			callCount++
			return []byte("RIFF....WAVEfmt ....data...."), nil
		},
	}
	handler := &HTTPTTSHandler{TTS: adapter}

	// Test with stream: true (should be ignored and use Synthesize)
	reqBody := httpTTSRequest{
		Text:   "Hello",
		Stream: true,
	}
	body, _ := json.Marshal(reqBody)

	req := httptest.NewRequest("POST", "/tts/text", bytes.NewReader(body))
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Status code = %d, want %d", w.Code, http.StatusOK)
	}

	if callCount != 1 {
		t.Errorf("Synthesize called %d times, want 1", callCount)
	}
}
