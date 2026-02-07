package tts

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"npc_service/internal/config"
)

func TestKokoroAdapter_Synthesize_Success(t *testing.T) {
	// Mock Kokoro server
	wavData := generateMockWAV(100)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Verify request
		if r.Method != "POST" {
			t.Errorf("Request method = %s, want POST", r.Method)
		}
		if !strings.HasSuffix(r.URL.Path, "/tts") {
			t.Errorf("Request path = %s, want /tts", r.URL.Path)
		}

		// Verify request body
		var req kokoroRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("Failed to decode request: %v", err)
		}
		if req.Text != "Hello world" {
			t.Errorf("Request text = %q, want %q", req.Text, "Hello world")
		}
		if req.Format != "wav" {
			t.Errorf("Request format = %q, want %q", req.Format, "wav")
		}

		// Return WAV
		w.WriteHeader(http.StatusOK)
		w.Write(wavData)
	}))
	defer server.Close()

	cfg := config.TTSConfig{
		Voice:      "test_voice",
		SampleRate: 24000,
		Kokoro: struct {
			BaseURL  string `mapstructure:"base_url"`
			TimeoutS int    `mapstructure:"timeout_s"`
		}{
			BaseURL:  server.URL,
			TimeoutS: 5,
		},
	}

	adapter := NewKokoroAdapter(cfg)

	wav, err := adapter.Synthesize(context.Background(), "Hello world")
	if err != nil {
		t.Fatalf("Synthesize() error = %v, want nil", err)
	}

	if len(wav) == 0 {
		t.Fatal("Synthesize() returned empty WAV")
	}

	if string(wav[0:4]) != "RIFF" {
		t.Errorf("WAV header = %q, want RIFF", wav[0:4])
	}
}

func TestKokoroAdapter_Synthesize_EmptyText(t *testing.T) {
	cfg := config.TTSConfig{
		Kokoro: struct {
			BaseURL  string `mapstructure:"base_url"`
			TimeoutS int    `mapstructure:"timeout_s"`
		}{
			BaseURL:  "http://localhost:8000",
			TimeoutS: 5,
		},
	}

	adapter := NewKokoroAdapter(cfg)

	wav, err := adapter.Synthesize(context.Background(), "")
	if err != nil {
		t.Fatalf("Synthesize() with empty text error = %v, want nil", err)
	}

	if wav != nil {
		t.Errorf("Synthesize() with empty text returned %d bytes, want nil", len(wav))
	}
}

func TestKokoroAdapter_Synthesize_ServerError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	cfg := config.TTSConfig{
		Voice: "test_voice",
		Kokoro: struct {
			BaseURL  string `mapstructure:"base_url"`
			TimeoutS int    `mapstructure:"timeout_s"`
		}{
			BaseURL:  server.URL,
			TimeoutS: 5,
		},
	}

	adapter := NewKokoroAdapter(cfg)

	_, err := adapter.Synthesize(context.Background(), "Test")
	if err == nil {
		t.Error("Synthesize() with server error returned nil, want error")
	}
}

func TestKokoroAdapter_Synthesize_Timeout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(200 * time.Millisecond) // Delay longer than timeout
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	cfg := config.TTSConfig{
		Voice: "test_voice",
		Kokoro: struct {
			BaseURL  string `mapstructure:"base_url"`
			TimeoutS int    `mapstructure:"timeout_s"`
		}{
			BaseURL:  server.URL,
			TimeoutS: 0, // Will use default 10s, but context timeout will trigger first
		},
	}

	adapter := NewKokoroAdapter(cfg)

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	_, err := adapter.Synthesize(ctx, "Test")
	if err == nil {
		t.Error("Synthesize() with timeout returned nil, want error")
	}
}

func TestKokoroAdapter_Synthesize_InvalidWAV(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("not a valid WAV file"))
	}))
	defer server.Close()

	cfg := config.TTSConfig{
		Voice: "test_voice",
		Kokoro: struct {
			BaseURL  string `mapstructure:"base_url"`
			TimeoutS int    `mapstructure:"timeout_s"`
		}{
			BaseURL:  server.URL,
			TimeoutS: 5,
		},
	}

	adapter := NewKokoroAdapter(cfg)

	_, err := adapter.Synthesize(context.Background(), "Test")
	if err != ErrInvalidWAV {
		t.Errorf("Synthesize() with invalid WAV error = %v, want %v", err, ErrInvalidWAV)
	}
}

func TestKokoroAdapter_Stream_Success(t *testing.T) {
	// Mock Kokoro server that chunks response
	wavData := generateMockWAV(1000) // Large WAV to trigger chunking
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write(wavData)
	}))
	defer server.Close()

	cfg := config.TTSConfig{
		Voice:      "test_voice",
		SampleRate: 24000,
		Kokoro: struct {
			BaseURL  string `mapstructure:"base_url"`
			TimeoutS int    `mapstructure:"timeout_s"`
		}{
			BaseURL:  server.URL,
			TimeoutS: 5,
		},
	}

	adapter := NewKokoroAdapter(cfg)

	ch, err := adapter.Stream(context.Background(), "Hello world")
	if err != nil {
		t.Fatalf("Stream() error = %v, want nil", err)
	}

	var receivedData []byte
	var chunks int
	for chunk := range ch {
		chunks++
		if chunk.Err != nil {
			t.Errorf("Chunk error: %v", chunk.Err)
		}
		receivedData = append(receivedData, chunk.Data...)
	}

	if chunks == 0 {
		t.Error("Stream() emitted 0 chunks, want > 0")
	}

	if len(receivedData) != len(wavData) {
		t.Errorf("Received %d bytes, want %d", len(receivedData), len(wavData))
	}
}

func TestKokoroAdapter_Stream_EmptyText(t *testing.T) {
	cfg := config.TTSConfig{
		Kokoro: struct {
			BaseURL  string `mapstructure:"base_url"`
			TimeoutS int    `mapstructure:"timeout_s"`
		}{
			BaseURL:  "http://localhost:8000",
			TimeoutS: 5,
		},
	}

	adapter := NewKokoroAdapter(cfg)

	ch, err := adapter.Stream(context.Background(), "")
	if err != nil {
		t.Fatalf("Stream() with empty text error = %v, want nil", err)
	}

	// Channel should be closed immediately with no chunks
	count := 0
	for range ch {
		count++
	}

	if count != 0 {
		t.Errorf("Stream() with empty text emitted %d chunks, want 0", count)
	}
}

func TestKokoroAdapter_Stream_ServerError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	cfg := config.TTSConfig{
		Voice: "test_voice",
		Kokoro: struct {
			BaseURL  string `mapstructure:"base_url"`
			TimeoutS int    `mapstructure:"timeout_s"`
		}{
			BaseURL:  server.URL,
			TimeoutS: 5,
		},
	}

	adapter := NewKokoroAdapter(cfg)

	ch, err := adapter.Stream(context.Background(), "Test")
	if err != nil {
		t.Fatalf("Stream() error = %v, want nil", err)
	}

	// Should receive error chunk
	var gotErr error
	for chunk := range ch {
		if chunk.Err != nil {
			gotErr = chunk.Err
		}
	}

	if gotErr == nil {
		t.Error("Stream() with server error did not emit error chunk")
	}
}

func TestKokoroAdapter_Stream_ContextCanceled(t *testing.T) {
	// Server that streams slowly
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		flusher, ok := w.(http.Flusher)
		if !ok {
			t.Fatal("ResponseWriter does not support flushing")
		}

		// Write some data, then delay
		w.Write([]byte("RIFF"))
		flusher.Flush()
		time.Sleep(200 * time.Millisecond)
		w.Write([]byte("rest of wav"))
	}))
	defer server.Close()

	cfg := config.TTSConfig{
		Voice: "test_voice",
		Kokoro: struct {
			BaseURL  string `mapstructure:"base_url"`
			TimeoutS int    `mapstructure:"timeout_s"`
		}{
			BaseURL:  server.URL,
			TimeoutS: 5,
		},
	}

	adapter := NewKokoroAdapter(cfg)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	ch, err := adapter.Stream(ctx, "Test")
	if err != nil {
		t.Fatalf("Stream() error = %v, want nil", err)
	}

	// Cancel context after receiving first chunk
	gotFirstChunk := false
	var gotErr error
	for chunk := range ch {
		if chunk.Data != nil && !gotFirstChunk {
			gotFirstChunk = true
			cancel() // Cancel context mid-stream
		}
		if chunk.Err != nil {
			gotErr = chunk.Err
		}
	}

	if !gotFirstChunk {
		t.Error("Did not receive first chunk before cancellation")
	}

	if gotErr == nil {
		t.Error("Stream() did not emit error after context cancellation")
	}
	// Error may be wrapped, just check that it's present
}

func TestKokoroAdapter_Stream_LargeResponse(t *testing.T) {
	// Generate large WAV (>1MB)
	largeWAV := generateMockWAV(100000) // ~100KB (still reasonable for test)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write(largeWAV)
	}))
	defer server.Close()

	cfg := config.TTSConfig{
		Voice: "test_voice",
		Kokoro: struct {
			BaseURL  string `mapstructure:"base_url"`
			TimeoutS int    `mapstructure:"timeout_s"`
		}{
			BaseURL:  server.URL,
			TimeoutS: 5,
		},
	}

	adapter := NewKokoroAdapter(cfg)

	ch, err := adapter.Stream(context.Background(), "Long text")
	if err != nil {
		t.Fatalf("Stream() error = %v, want nil", err)
	}

	var receivedData []byte
	var chunks int
	for chunk := range ch {
		chunks++
		if chunk.Err != nil {
			t.Fatalf("Chunk error: %v", chunk.Err)
		}
		receivedData = append(receivedData, chunk.Data...)
	}

	// Should have multiple chunks for large response
	if chunks < 2 {
		t.Errorf("Stream() emitted %d chunks for large response, want >= 2", chunks)
	}

	if len(receivedData) != len(largeWAV) {
		t.Errorf("Received %d bytes, want %d", len(receivedData), len(largeWAV))
	}
}

func TestKokoroAdapter_Stream_ChunkSize(t *testing.T) {
	// Verify chunks are approximately 4KB
	wavData := generateMockWAV(10000) // ~10KB
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write(wavData)
	}))
	defer server.Close()

	cfg := config.TTSConfig{
		Voice: "test_voice",
		Kokoro: struct {
			BaseURL  string `mapstructure:"base_url"`
			TimeoutS int    `mapstructure:"timeout_s"`
		}{
			BaseURL:  server.URL,
			TimeoutS: 5,
		},
	}

	adapter := NewKokoroAdapter(cfg)

	ch, err := adapter.Stream(context.Background(), "Test")
	if err != nil {
		t.Fatalf("Stream() error = %v, want nil", err)
	}

	var chunkSizes []int
	for chunk := range ch {
		if chunk.Err != nil {
			t.Fatalf("Chunk error: %v", chunk.Err)
		}
		chunkSizes = append(chunkSizes, len(chunk.Data))
	}

	// Most chunks should be 4KB (4096 bytes)
	// Last chunk may be smaller
	for i := 0; i < len(chunkSizes)-1; i++ {
		if chunkSizes[i] != 4096 {
			// Allow some variation for test environment
			if chunkSizes[i] < 3000 || chunkSizes[i] > 5000 {
				t.Errorf("Chunk[%d] size = %d, want ~4096", i, chunkSizes[i])
			}
		}
	}
}

// generateMockWAV creates a minimal valid WAV file for testing
func generateMockWAV(durationMs int) []byte {
	// Simple WAV header + silence
	sampleRate := 24000
	numSamples := (sampleRate * durationMs) / 1000
	dataSize := numSamples * 2

	wav := make([]byte, 44+dataSize)
	copy(wav[0:4], "RIFF")
	// File size in header
	wav[4] = byte((36 + dataSize) & 0xFF)
	wav[5] = byte(((36 + dataSize) >> 8) & 0xFF)
	wav[6] = byte(((36 + dataSize) >> 16) & 0xFF)
	wav[7] = byte(((36 + dataSize) >> 24) & 0xFF)
	copy(wav[8:12], "WAVE")
	copy(wav[12:16], "fmt ")
	// fmt chunk size = 16
	wav[16] = 16
	// PCM format = 1
	wav[20] = 1
	// Mono = 1
	wav[22] = 1
	// Sample rate
	wav[24] = byte(sampleRate & 0xFF)
	wav[25] = byte((sampleRate >> 8) & 0xFF)
	wav[26] = byte((sampleRate >> 16) & 0xFF)
	wav[27] = byte((sampleRate >> 24) & 0xFF)
	// Byte rate
	byteRate := sampleRate * 2
	wav[28] = byte(byteRate & 0xFF)
	wav[29] = byte((byteRate >> 8) & 0xFF)
	wav[30] = byte((byteRate >> 16) & 0xFF)
	wav[31] = byte((byteRate >> 24) & 0xFF)
	// Block align = 2
	wav[32] = 2
	// Bits per sample = 16
	wav[34] = 16
	copy(wav[36:40], "data")
	// Data size
	wav[40] = byte(dataSize & 0xFF)
	wav[41] = byte((dataSize >> 8) & 0xFF)
	wav[42] = byte((dataSize >> 16) & 0xFF)
	wav[43] = byte((dataSize >> 24) & 0xFF)
	// Data: silence (already zero)

	return wav
}

func TestKokoroAdapter_Synthesize_ContextCanceled(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Check if context was canceled
		select {
		case <-r.Context().Done():
			return
		case <-time.After(100 * time.Millisecond):
			w.WriteHeader(http.StatusOK)
			w.Write(generateMockWAV(100))
		}
	}))
	defer server.Close()

	cfg := config.TTSConfig{
		Voice: "test_voice",
		Kokoro: struct {
			BaseURL  string `mapstructure:"base_url"`
			TimeoutS int    `mapstructure:"timeout_s"`
		}{
			BaseURL:  server.URL,
			TimeoutS: 5,
		},
	}

	adapter := NewKokoroAdapter(cfg)

	ctx, cancel := context.WithCancel(context.Background())
	cancel() // Cancel immediately

	_, err := adapter.Synthesize(ctx, "Test")
	if err == nil {
		t.Error("Synthesize() with canceled context returned nil, want error")
	}
}

func TestKokoroAdapter_Synthesize_RequestFormat(t *testing.T) {
	var receivedReq kokoroRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		json.Unmarshal(body, &receivedReq)

		w.WriteHeader(http.StatusOK)
		w.Write(generateMockWAV(100))
	}))
	defer server.Close()

	cfg := config.TTSConfig{
		Voice: "my_voice",
		Kokoro: struct {
			BaseURL  string `mapstructure:"base_url"`
			TimeoutS int    `mapstructure:"timeout_s"`
		}{
			BaseURL:  server.URL,
			TimeoutS: 5,
		},
	}

	adapter := NewKokoroAdapter(cfg)

	adapter.Synthesize(context.Background(), "Test text")

	if receivedReq.Text != "Test text" {
		t.Errorf("Request text = %q, want %q", receivedReq.Text, "Test text")
	}
	if receivedReq.Voice != "my_voice" {
		t.Errorf("Request voice = %q, want %q", receivedReq.Voice, "my_voice")
	}
	if receivedReq.Format != "wav" {
		t.Errorf("Request format = %q, want %q", receivedReq.Format, "wav")
	}
}
