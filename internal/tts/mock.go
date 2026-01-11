package tts

import (
	"context"
	"encoding/binary"
	"time"

	"npc_service/internal/config"
)

// MockAdapter provides deterministic TTS behavior for testing.
// It generates minimal valid WAV files with silence.
// Stateless and concurrency-safe.
type MockAdapter struct {
	cfg config.TTSConfig
}

// NewMockAdapter creates a new mock TTS adapter.
func NewMockAdapter(cfg config.TTSConfig) *MockAdapter {
	return &MockAdapter{cfg: cfg}
}

// Synthesize returns a minimal valid WAV file with 100ms of silence.
// The WAV format is deterministic for reproducible tests.
func (m *MockAdapter) Synthesize(ctx context.Context, text string) ([]byte, error) {
	if text == "" {
		return nil, nil
	}

	// Check context cancellation
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	default:
	}

	// Simulate processing delay (10ms)
	time.Sleep(10 * time.Millisecond)

	return m.generateWAV(100), nil
}

// Stream emits 5 fake WAV chunks with 20ms delay between them.
// Total audio duration: 100ms (5 chunks * 20ms each).
func (m *MockAdapter) Stream(ctx context.Context, text string) (<-chan StreamChunk, error) {
	ch := make(chan StreamChunk, 5)

	if text == "" {
		close(ch)
		return ch, nil
	}

	go func() {
		defer close(ch)

		// Emit 5 chunks
		for i := 0; i < 5; i++ {
			// Check context cancellation
			select {
			case <-ctx.Done():
				ch <- StreamChunk{Err: ctx.Err()}
				return
			default:
			}

			// Simulate streaming delay (20ms per chunk)
			time.Sleep(20 * time.Millisecond)

			// Generate chunk (20ms of audio)
			chunk := m.generateWAV(20)
			ch <- StreamChunk{Data: chunk}
		}
	}()

	return ch, nil
}

// generateWAV creates a minimal valid WAV file with the specified duration in milliseconds.
// The WAV contains silence (zero samples) for deterministic testing.
//
// WAV format structure:
//   - RIFF header (12 bytes)
//   - fmt chunk (24 bytes)
//   - data chunk header (8 bytes)
//   - PCM data (numSamples * 2 bytes for 16-bit mono)
func (m *MockAdapter) generateWAV(durationMs int) []byte {
	sampleRate := m.cfg.SampleRate
	if sampleRate == 0 {
		sampleRate = 24000 // Default to 24kHz
	}

	numSamples := (sampleRate * durationMs) / 1000
	dataSize := numSamples * 2 // 16-bit samples = 2 bytes each

	// Total WAV file size
	wav := make([]byte, 44+dataSize)

	// RIFF header
	copy(wav[0:4], "RIFF")
	binary.LittleEndian.PutUint32(wav[4:8], uint32(36+dataSize)) // File size - 8
	copy(wav[8:12], "WAVE")

	// fmt chunk
	copy(wav[12:16], "fmt ")
	binary.LittleEndian.PutUint32(wav[16:20], 16)                   // fmt chunk size
	binary.LittleEndian.PutUint16(wav[20:22], 1)                    // PCM format
	binary.LittleEndian.PutUint16(wav[22:24], 1)                    // Mono
	binary.LittleEndian.PutUint32(wav[24:28], uint32(sampleRate))   // Sample rate
	binary.LittleEndian.PutUint32(wav[28:32], uint32(sampleRate*2)) // Byte rate
	binary.LittleEndian.PutUint16(wav[32:34], 2)                    // Block align
	binary.LittleEndian.PutUint16(wav[34:36], 16)                   // Bits per sample

	// data chunk
	copy(wav[36:40], "data")
	binary.LittleEndian.PutUint32(wav[40:44], uint32(dataSize))

	// PCM data: silence (all zeros) - already zero-initialized by make()

	return wav
}
