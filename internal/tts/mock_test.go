package tts

import (
	"context"
	"encoding/binary"
	"testing"
	"time"

	"npc_service/internal/config"
)

func TestMockAdapter_Synthesize_Success(t *testing.T) {
	cfg := config.TTSConfig{
		SampleRate: 24000,
	}

	adapter := NewMockAdapter(cfg)

	wav, err := adapter.Synthesize(context.Background(), "Hello world")
	if err != nil {
		t.Fatalf("Synthesize() error = %v, want nil", err)
	}

	if len(wav) == 0 {
		t.Fatal("Synthesize() returned empty WAV")
	}

	// Verify WAV header
	validateWAVHeader(t, wav, 24000)
}

func TestMockAdapter_Synthesize_EmptyText(t *testing.T) {
	cfg := config.TTSConfig{
		SampleRate: 24000,
	}

	adapter := NewMockAdapter(cfg)

	wav, err := adapter.Synthesize(context.Background(), "")
	if err != nil {
		t.Fatalf("Synthesize() with empty text error = %v, want nil", err)
	}

	if wav != nil {
		t.Errorf("Synthesize() with empty text returned %d bytes, want nil", len(wav))
	}
}

func TestMockAdapter_Synthesize_ContextCanceled(t *testing.T) {
	cfg := config.TTSConfig{
		SampleRate: 24000,
	}

	adapter := NewMockAdapter(cfg)

	ctx, cancel := context.WithCancel(context.Background())
	cancel() // Cancel immediately

	_, err := adapter.Synthesize(ctx, "Test")
	if err != context.Canceled {
		t.Errorf("Synthesize() with canceled context error = %v, want %v", err, context.Canceled)
	}
}

func TestMockAdapter_Synthesize_DefaultSampleRate(t *testing.T) {
	cfg := config.TTSConfig{
		SampleRate: 0, // Zero should default to 24000
	}

	adapter := NewMockAdapter(cfg)

	wav, err := adapter.Synthesize(context.Background(), "Test")
	if err != nil {
		t.Fatalf("Synthesize() error = %v, want nil", err)
	}

	// Verify sample rate in WAV header is 24000
	if len(wav) < 28 {
		t.Fatal("WAV too short to contain sample rate")
	}

	sampleRate := binary.LittleEndian.Uint32(wav[24:28])
	if sampleRate != 24000 {
		t.Errorf("WAV sample rate = %d, want 24000 (default)", sampleRate)
	}
}

func TestMockAdapter_Stream_Success(t *testing.T) {
	cfg := config.TTSConfig{
		SampleRate: 24000,
	}

	adapter := NewMockAdapter(cfg)

	ch, err := adapter.Stream(context.Background(), "Hello world")
	if err != nil {
		t.Fatalf("Stream() error = %v, want nil", err)
	}

	var chunks []StreamChunk
	for chunk := range ch {
		chunks = append(chunks, chunk)
	}

	// Should emit 5 chunks
	if len(chunks) != 5 {
		t.Errorf("Stream() emitted %d chunks, want 5", len(chunks))
	}

	// All chunks should have data, no errors
	for i, chunk := range chunks {
		if chunk.Err != nil {
			t.Errorf("Chunk[%d] has error: %v", i, chunk.Err)
		}
		if len(chunk.Data) == 0 {
			t.Errorf("Chunk[%d] has empty data", i)
		}

		// Verify each chunk is a valid WAV
		validateWAVHeader(t, chunk.Data, 24000)
	}
}

func TestMockAdapter_Stream_EmptyText(t *testing.T) {
	cfg := config.TTSConfig{
		SampleRate: 24000,
	}

	adapter := NewMockAdapter(cfg)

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

func TestMockAdapter_Stream_ContextCanceled(t *testing.T) {
	cfg := config.TTSConfig{
		SampleRate: 24000,
	}

	adapter := NewMockAdapter(cfg)

	ctx, cancel := context.WithCancel(context.Background())
	cancel() // Cancel immediately

	ch, err := adapter.Stream(ctx, "Test")
	if err != nil {
		t.Fatalf("Stream() error = %v, want nil", err)
	}

	// Should receive error chunk quickly
	select {
	case chunk := <-ch:
		if chunk.Err != context.Canceled {
			t.Errorf("First chunk error = %v, want %v", chunk.Err, context.Canceled)
		}
	case <-time.After(100 * time.Millisecond):
		t.Error("Stream() did not emit error chunk for canceled context")
	}
}

func TestMockAdapter_Stream_Timing(t *testing.T) {
	cfg := config.TTSConfig{
		SampleRate: 24000,
	}

	adapter := NewMockAdapter(cfg)

	start := time.Now()
	ch, err := adapter.Stream(context.Background(), "Test")
	if err != nil {
		t.Fatalf("Stream() error = %v, want nil", err)
	}

	// Consume all chunks
	count := 0
	for range ch {
		count++
	}

	elapsed := time.Since(start)

	// Should take at least 100ms (5 chunks * 20ms delay)
	// Allow some tolerance for test timing variations
	if elapsed < 90*time.Millisecond {
		t.Errorf("Stream() completed in %v, want >= 90ms", elapsed)
	}

	if count != 5 {
		t.Errorf("Stream() emitted %d chunks, want 5", count)
	}
}

func TestMockAdapter_GenerateWAV_VariousDurations(t *testing.T) {
	tests := []struct {
		name       string
		durationMs int
		sampleRate int
	}{
		{"10ms at 24kHz", 10, 24000},
		{"20ms at 24kHz", 20, 24000},
		{"100ms at 24kHz", 100, 24000},
		{"50ms at 16kHz", 50, 16000},
		{"100ms at 48kHz", 100, 48000},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := config.TTSConfig{
				SampleRate: tt.sampleRate,
			}

			adapter := NewMockAdapter(cfg)
			wav := adapter.generateWAV(tt.durationMs)

			// Verify WAV header
			validateWAVHeader(t, wav, tt.sampleRate)

			// Verify data size matches duration
			expectedSamples := (tt.sampleRate * tt.durationMs) / 1000
			expectedDataSize := expectedSamples * 2 // 16-bit samples

			if len(wav) < 44 {
				t.Fatalf("WAV size = %d, want >= 44", len(wav))
			}

			dataSize := int(binary.LittleEndian.Uint32(wav[40:44]))
			if dataSize != expectedDataSize {
				t.Errorf("WAV data size = %d, want %d", dataSize, expectedDataSize)
			}
		})
	}
}

// validateWAVHeader checks that a byte slice is a valid WAV file
func validateWAVHeader(t *testing.T, wav []byte, expectedSampleRate int) {
	t.Helper()

	if len(wav) < 44 {
		t.Fatalf("WAV size = %d, want >= 44 (minimum WAV header)", len(wav))
	}

	// Check RIFF header
	if string(wav[0:4]) != "RIFF" {
		t.Errorf("WAV header[0:4] = %q, want %q", wav[0:4], "RIFF")
	}

	if string(wav[8:12]) != "WAVE" {
		t.Errorf("WAV header[8:12] = %q, want %q", wav[8:12], "WAVE")
	}

	// Check fmt chunk
	if string(wav[12:16]) != "fmt " {
		t.Errorf("WAV fmt chunk = %q, want %q", wav[12:16], "fmt ")
	}

	// Check format (PCM = 1)
	format := binary.LittleEndian.Uint16(wav[20:22])
	if format != 1 {
		t.Errorf("WAV format = %d, want 1 (PCM)", format)
	}

	// Check channels (Mono = 1)
	channels := binary.LittleEndian.Uint16(wav[22:24])
	if channels != 1 {
		t.Errorf("WAV channels = %d, want 1 (mono)", channels)
	}

	// Check sample rate
	sampleRate := binary.LittleEndian.Uint32(wav[24:28])
	if sampleRate != uint32(expectedSampleRate) {
		t.Errorf("WAV sample rate = %d, want %d", sampleRate, expectedSampleRate)
	}

	// Check bits per sample (16-bit)
	bitsPerSample := binary.LittleEndian.Uint16(wav[34:36])
	if bitsPerSample != 16 {
		t.Errorf("WAV bits per sample = %d, want 16", bitsPerSample)
	}

	// Check data chunk
	if string(wav[36:40]) != "data" {
		t.Errorf("WAV data chunk = %q, want %q", wav[36:40], "data")
	}
}
