package tts

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"npc_service/internal/config"
	"npc_service/internal/tts/voices"
)

// testWAV returns a minimal valid WAV file (44-byte header + silence data).
func testWAV(dataBytes int) []byte {
	headerSize := 44
	total := headerSize + dataBytes
	wav := make([]byte, total)
	copy(wav[0:4], "RIFF")
	putTestLE32(wav[4:8], uint32(total-8))
	copy(wav[8:12], "WAVE")
	copy(wav[12:16], "fmt ")
	putTestLE32(wav[16:20], 16)
	putTestLE16(wav[20:22], 1)  // PCM
	putTestLE16(wav[22:24], 1)  // mono
	putTestLE32(wav[24:28], 24000)
	putTestLE32(wav[28:32], 48000)
	putTestLE16(wav[32:34], 2)
	putTestLE16(wav[34:36], 16)
	copy(wav[36:40], "data")
	putTestLE32(wav[40:44], uint32(dataBytes))
	return wav
}

func putTestLE16(b []byte, v uint16) {
	b[0] = byte(v)
	b[1] = byte(v >> 8)
}

func putTestLE32(b []byte, v uint32) {
	b[0] = byte(v)
	b[1] = byte(v >> 8)
	b[2] = byte(v >> 16)
	b[3] = byte(v >> 24)
}

func setupTestLibrary(t *testing.T) *voices.Library {
	t.Helper()
	dir := t.TempDir()

	wav := testWAV(100)
	if err := os.WriteFile(filepath.Join(dir, "test_voice.wav"), wav, 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "test_voice.txt"), []byte("Hello world."), 0644); err != nil {
		t.Fatal(err)
	}

	lib, err := voices.NewLibrary(dir)
	if err != nil {
		t.Fatalf("NewLibrary: %v", err)
	}
	return lib
}

func TestFishAdapter_Synthesize_Success(t *testing.T) {
	responseWAV := testWAV(200)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			t.Errorf("expected POST, got %s", r.Method)
		}
		if r.URL.Path != "/v1/tts" {
			t.Errorf("expected /v1/tts, got %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "audio/wav")
		w.Write(responseWAV)
	}))
	defer server.Close()

	lib := setupTestLibrary(t)

	cfg := config.TTSConfig{
		Voice: "test_voice",
		Fish: struct {
			BackendURL   string  `mapstructure:"backend_url"`
			VoicesDir    string  `mapstructure:"voices_dir"`
			TimeoutS     int     `mapstructure:"timeout_s"`
			DefaultSpeed float64 `mapstructure:"default_speed"`
		}{
			BackendURL:   server.URL,
			TimeoutS:     5,
			DefaultSpeed: 1.0,
		},
	}

	adapter := NewFishAdapter(cfg, lib)
	result, err := adapter.Synthesize(context.Background(), "Hello there.")
	if err != nil {
		t.Fatalf("Synthesize: %v", err)
	}

	if len(result) < 44 {
		t.Fatal("result too short for valid WAV")
	}
	if string(result[0:4]) != "RIFF" {
		t.Error("result does not start with RIFF header")
	}
}

func TestFishAdapter_Synthesize_EmptyText(t *testing.T) {
	lib := setupTestLibrary(t)
	cfg := config.TTSConfig{Voice: "test_voice"}
	adapter := NewFishAdapter(cfg, lib)

	result, err := adapter.Synthesize(context.Background(), "")
	if err != nil {
		t.Fatalf("Synthesize empty: %v", err)
	}
	if result != nil {
		t.Error("expected nil result for empty text")
	}
}

func TestFishAdapter_Synthesize_VoiceNotFound(t *testing.T) {
	lib := setupTestLibrary(t)
	cfg := config.TTSConfig{Voice: "nonexistent_voice"}
	adapter := NewFishAdapter(cfg, lib)

	_, err := adapter.Synthesize(context.Background(), "Hello.")
	if err == nil {
		t.Fatal("expected error for missing voice")
	}
}

func TestFishAdapter_Synthesize_ServerError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte("internal error"))
	}))
	defer server.Close()

	lib := setupTestLibrary(t)
	cfg := config.TTSConfig{
		Voice: "test_voice",
		Fish: struct {
			BackendURL   string  `mapstructure:"backend_url"`
			VoicesDir    string  `mapstructure:"voices_dir"`
			TimeoutS     int     `mapstructure:"timeout_s"`
			DefaultSpeed float64 `mapstructure:"default_speed"`
		}{
			BackendURL: server.URL,
			TimeoutS:   5,
		},
	}

	adapter := NewFishAdapter(cfg, lib)
	_, err := adapter.Synthesize(context.Background(), "Hello.")
	if err == nil {
		t.Fatal("expected error for server error response")
	}
}

func TestFishAdapter_Stream_Success(t *testing.T) {
	responseWAV := testWAV(200)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "audio/wav")
		w.Write(responseWAV)
	}))
	defer server.Close()

	lib := setupTestLibrary(t)
	cfg := config.TTSConfig{
		Voice: "test_voice",
		Fish: struct {
			BackendURL   string  `mapstructure:"backend_url"`
			VoicesDir    string  `mapstructure:"voices_dir"`
			TimeoutS     int     `mapstructure:"timeout_s"`
			DefaultSpeed float64 `mapstructure:"default_speed"`
		}{
			BackendURL:   server.URL,
			TimeoutS:     5,
			DefaultSpeed: 1.0,
		},
	}

	adapter := NewFishAdapter(cfg, lib)
	ch, err := adapter.Stream(context.Background(), "Hello there.")
	if err != nil {
		t.Fatalf("Stream: %v", err)
	}

	var chunks int
	for chunk := range ch {
		if chunk.Err != nil {
			t.Fatalf("stream chunk error: %v", chunk.Err)
		}
		if len(chunk.Data) > 0 {
			chunks++
		}
	}

	if chunks == 0 {
		t.Error("expected at least one chunk from stream")
	}
}

func TestFishAdapter_Stream_EmptyText(t *testing.T) {
	lib := setupTestLibrary(t)
	cfg := config.TTSConfig{Voice: "test_voice"}
	adapter := NewFishAdapter(cfg, lib)

	ch, err := adapter.Stream(context.Background(), "")
	if err != nil {
		t.Fatalf("Stream empty: %v", err)
	}

	for chunk := range ch {
		t.Errorf("unexpected chunk: %+v", chunk)
	}
}

func TestFishAdapter_Stream_VoiceNotFound(t *testing.T) {
	lib := setupTestLibrary(t)
	cfg := config.TTSConfig{Voice: "missing"}
	adapter := NewFishAdapter(cfg, lib)

	_, err := adapter.Stream(context.Background(), "Hello.")
	if err == nil {
		t.Fatal("expected error for missing voice")
	}
}

func TestFishAdapter_Stream_ServerError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer server.Close()

	lib := setupTestLibrary(t)
	cfg := config.TTSConfig{
		Voice: "test_voice",
		Fish: struct {
			BackendURL   string  `mapstructure:"backend_url"`
			VoicesDir    string  `mapstructure:"voices_dir"`
			TimeoutS     int     `mapstructure:"timeout_s"`
			DefaultSpeed float64 `mapstructure:"default_speed"`
		}{
			BackendURL: server.URL,
			TimeoutS:   5,
		},
	}

	adapter := NewFishAdapter(cfg, lib)
	ch, err := adapter.Stream(context.Background(), "Hello.")
	if err != nil {
		t.Fatalf("Stream: %v", err)
	}

	var gotError bool
	for chunk := range ch {
		if chunk.Err != nil {
			gotError = true
		}
	}
	if !gotError {
		t.Error("expected error chunk from stream with failing server")
	}
}

func TestChunkText(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected int // expected number of chunks
	}{
		{
			name:     "single sentence",
			input:    "Hello world.",
			expected: 1,
		},
		{
			name:     "two sentences",
			input:    "Hello world. How are you?",
			expected: 2,
		},
		{
			name:     "empty input",
			input:    "",
			expected: 0,
		},
		{
			name:     "whitespace only",
			input:    "   ",
			expected: 0,
		},
		{
			name:     "no punctuation",
			input:    "Hello world",
			expected: 1,
		},
		{
			name:     "multiple sentences",
			input:    "First sentence. Second sentence! Third sentence?",
			expected: 3,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			chunks := chunkText(tt.input)
			if len(chunks) != tt.expected {
				t.Errorf("chunkText(%q) = %d chunks %v, want %d", tt.input, len(chunks), chunks, tt.expected)
			}
		})
	}
}
