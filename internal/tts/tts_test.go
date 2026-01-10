package tts

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"npc_service/internal/config"
	"strings"
	"testing"
	"time"
)

func TestNew(t *testing.T) {
	cfg := config.TTSConfig{
		Enabled:   true,
		Endpoint:  "http://localhost:8800",
		TimeoutMs: 3000,
		Format:    "pcm_16000",
		ChunkSize: 1024,
	}

	streamer := New(cfg)
	if streamer == nil {
		t.Fatal("New() returned nil")
	}

	if _, ok := streamer.(*ttsStreamer); !ok {
		t.Error("New() did not return *ttsStreamer")
	}
}

func TestStream_Disabled(t *testing.T) {
	cfg := config.TTSConfig{
		Enabled: false,
	}

	streamer := New(cfg)

	callCount := 0
	writer := func(chunk []byte) error {
		callCount++
		return nil
	}

	err := streamer.Stream(context.Background(), "Test text", writer)
	if err != nil {
		t.Errorf("Stream() with disabled TTS error = %v, want nil", err)
	}

	if callCount > 0 {
		t.Errorf("Stream() called writer %d times with disabled TTS, want 0", callCount)
	}
}

func TestStream_EmptyText(t *testing.T) {
	cfg := config.TTSConfig{
		Enabled:   true,
		Endpoint:  "http://localhost:8800",
		TimeoutMs: 3000,
	}

	streamer := New(cfg)

	callCount := 0
	writer := func(chunk []byte) error {
		callCount++
		return nil
	}

	err := streamer.Stream(context.Background(), "", writer)
	if err != nil {
		t.Errorf("Stream() with empty text error = %v, want nil", err)
	}

	if callCount > 0 {
		t.Errorf("Stream() called writer %d times with empty text, want 0", callCount)
	}
}

func TestStream_Success(t *testing.T) {
	// Mock TTS server
	audioData := []byte("fake audio data here")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			t.Errorf("Request method = %s, want POST", r.Method)
		}

		if !strings.HasSuffix(r.URL.Path, "/tts") {
			t.Errorf("Request path = %s, want /tts", r.URL.Path)
		}

		w.WriteHeader(http.StatusOK)
		w.Write(audioData)
	}))
	defer server.Close()

	cfg := config.TTSConfig{
		Enabled:   true,
		Endpoint:  server.URL,
		TimeoutMs: 3000,
		Format:    "pcm_16000",
		ChunkSize: 1024,
	}

	streamer := New(cfg)

	var receivedData []byte
	writer := func(chunk []byte) error {
		receivedData = append(receivedData, chunk...)
		return nil
	}

	err := streamer.Stream(context.Background(), "Test text", writer)
	if err != nil {
		t.Fatalf("Stream() error = %v, want nil", err)
	}

	if string(receivedData) != string(audioData) {
		t.Errorf("Received data = %q, want %q", receivedData, audioData)
	}
}

func TestStream_Chunking(t *testing.T) {
	// Create audio data larger than chunk size
	audioData := []byte(strings.Repeat("A", 3000)) // 3000 bytes

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write(audioData)
	}))
	defer server.Close()

	cfg := config.TTSConfig{
		Enabled:   true,
		Endpoint:  server.URL,
		TimeoutMs: 3000,
		ChunkSize: 1024, // Smaller than audio data
	}

	streamer := New(cfg)

	var chunks [][]byte
	writer := func(chunk []byte) error {
		// Store a copy of the chunk
		chunkCopy := make([]byte, len(chunk))
		copy(chunkCopy, chunk)
		chunks = append(chunks, chunkCopy)
		return nil
	}

	err := streamer.Stream(context.Background(), "Test", writer)
	if err != nil {
		t.Fatalf("Stream() error = %v, want nil", err)
	}

	// Should have multiple chunks
	if len(chunks) < 2 {
		t.Errorf("Received %d chunks, want at least 2 (data larger than chunk size)", len(chunks))
	}

	// Verify total data is correct
	var receivedData []byte
	for _, chunk := range chunks {
		receivedData = append(receivedData, chunk...)
	}

	if string(receivedData) != string(audioData) {
		t.Error("Reconstructed data doesn't match original")
	}

	// Most chunks should be exactly ChunkSize
	for i := 0; i < len(chunks)-1; i++ {
		if len(chunks[i]) != cfg.ChunkSize {
			t.Errorf("Chunk[%d] size = %d, want %d", i, len(chunks[i]), cfg.ChunkSize)
		}
	}

	// Last chunk may be smaller
	lastChunk := chunks[len(chunks)-1]
	if len(lastChunk) > cfg.ChunkSize {
		t.Errorf("Last chunk size = %d, want <= %d", len(lastChunk), cfg.ChunkSize)
	}
}

func TestStream_Timeout(t *testing.T) {
	// Mock TTS server that delays
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(200 * time.Millisecond) // Delay longer than timeout
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	cfg := config.TTSConfig{
		Enabled:   true,
		Endpoint:  server.URL,
		TimeoutMs: 50, // Very short timeout
		ChunkSize: 1024,
	}

	streamer := New(cfg)

	callCount := 0
	writer := func(chunk []byte) error {
		callCount++
		return nil
	}

	err := streamer.Stream(context.Background(), "Test", writer)

	// Per spec: timeout should gracefully degrade (return nil, no audio)
	if err != nil {
		t.Errorf("Stream() with timeout error = %v, want nil (graceful degradation)", err)
	}

	if callCount > 0 {
		t.Errorf("Stream() called writer %d times after timeout, want 0", callCount)
	}
}

func TestStream_ServerError(t *testing.T) {
	// Mock TTS server that returns error
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	cfg := config.TTSConfig{
		Enabled:   true,
		Endpoint:  server.URL,
		TimeoutMs: 3000,
		ChunkSize: 1024,
	}

	streamer := New(cfg)

	callCount := 0
	writer := func(chunk []byte) error {
		callCount++
		return nil
	}

	err := streamer.Stream(context.Background(), "Test", writer)

	// Per spec: server error should gracefully degrade (return nil)
	if err != nil {
		t.Errorf("Stream() with server error error = %v, want nil (graceful degradation)", err)
	}

	if callCount > 0 {
		t.Errorf("Stream() called writer %d times after server error, want 0", callCount)
	}
}

func TestStream_WriterError(t *testing.T) {
	audioData := []byte("audio data")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write(audioData)
	}))
	defer server.Close()

	cfg := config.TTSConfig{
		Enabled:   true,
		Endpoint:  server.URL,
		TimeoutMs: 3000,
		ChunkSize: 1024,
	}

	streamer := New(cfg)

	// Writer that returns error
	writerErr := errors.New("write failed")
	writer := func(chunk []byte) error {
		return writerErr
	}

	err := streamer.Stream(context.Background(), "Test", writer)

	// Should propagate writer error
	if err != writerErr {
		t.Errorf("Stream() error = %v, want %v", err, writerErr)
	}
}

func TestStream_ContextCanceled(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(100 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	cfg := config.TTSConfig{
		Enabled:   true,
		Endpoint:  server.URL,
		TimeoutMs: 5000,
		ChunkSize: 1024,
	}

	streamer := New(cfg)

	ctx, cancel := context.WithCancel(context.Background())
	cancel() // Cancel immediately

	callCount := 0
	writer := func(chunk []byte) error {
		callCount++
		return nil
	}

	err := streamer.Stream(ctx, "Test", writer)

	// Canceled context should gracefully degrade
	if err != nil {
		t.Errorf("Stream() with canceled context error = %v, want nil", err)
	}

	if callCount > 0 {
		t.Errorf("Stream() called writer %d times with canceled context, want 0", callCount)
	}
}

func TestStream_RequestFormat(t *testing.T) {
	var receivedFormat string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req ttsRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("Failed to decode request: %v", err)
		}
		receivedFormat = req.Format
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	cfg := config.TTSConfig{
		Enabled:   true,
		Endpoint:  server.URL,
		TimeoutMs: 3000,
		Format:    "pcm_16000",
		ChunkSize: 1024,
	}

	streamer := New(cfg)

	writer := func(chunk []byte) error { return nil }

	streamer.Stream(context.Background(), "Test", writer)

	if receivedFormat != "pcm_16000" {
		t.Errorf("TTS request format = %q, want %q", receivedFormat, "pcm_16000")
	}
}

func TestStreamAudio_EmptyResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		// Empty response body
	}))
	defer server.Close()

	cfg := config.TTSConfig{
		Enabled:   true,
		Endpoint:  server.URL,
		TimeoutMs: 3000,
		ChunkSize: 1024,
	}

	streamer := New(cfg)

	callCount := 0
	writer := func(chunk []byte) error {
		callCount++
		return nil
	}

	err := streamer.Stream(context.Background(), "Test", writer)
	if err != nil {
		t.Errorf("Stream() with empty response error = %v, want nil", err)
	}

	if callCount > 0 {
		t.Errorf("Stream() called writer %d times with empty response, want 0", callCount)
	}
}

func TestStreamAudio_LargeChunks(t *testing.T) {
	// Test with various chunk sizes
	tests := []struct {
		name      string
		dataSize  int
		chunkSize int
	}{
		{"small data small chunks", 100, 50},
		{"large data small chunks", 10000, 512},
		{"exact chunk", 1024, 1024},
		{"data smaller than chunk", 500, 2048},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			audioData := []byte(strings.Repeat("X", tt.dataSize))

			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusOK)
				w.Write(audioData)
			}))
			defer server.Close()

			cfg := config.TTSConfig{
				Enabled:   true,
				Endpoint:  server.URL,
				TimeoutMs: 3000,
				ChunkSize: tt.chunkSize,
			}

			streamer := New(cfg)

			var receivedData []byte
			writer := func(chunk []byte) error {
				receivedData = append(receivedData, chunk...)
				return nil
			}

			err := streamer.Stream(context.Background(), "Test", writer)
			if err != nil {
				t.Fatalf("Stream() error = %v, want nil", err)
			}

			if len(receivedData) != tt.dataSize {
				t.Errorf("Received %d bytes, want %d", len(receivedData), tt.dataSize)
			}

			if string(receivedData) != string(audioData) {
				t.Error("Received data doesn't match sent data")
			}
		})
	}
}
