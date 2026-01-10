// Package tts provides engine-agnostic text-to-speech synthesis.
//
// Phase 8 introduces an adapter-based architecture supporting multiple TTS engines:
//   - Kokoro (local, streaming, primary)
//   - Mock (deterministic testing)
//   - OpenAI (non-streaming stub)
//   - Piper (stub, not implemented)
//   - XTTS (stub, not implemented)
//
// All adapters output WAV format in Phase 8. Future phases may add mp3/opus transcoding.
//
// Design principles:
//   - Local-first: Kokoro FastAPI as default engine
//   - Adapters are stateless and concurrency-safe
//   - Streaming-first: WAV chunks via WebSocket
//   - WAV-only in Phase 8: no transcoding, no CPU overhead
//   - Router-managed policy: engine selection via configuration
package tts

import "context"

// StreamChunk represents a chunk of audio data during streaming synthesis.
// The last chunk may carry an error if synthesis failed.
type StreamChunk struct {
	Data []byte // Raw WAV bytes (or empty if Err is set)
	Err  error  // Error that occurred during synthesis (last chunk only)
}

// TTSAdapter defines the interface for text-to-speech engines.
// All adapters must be stateless, concurrency-safe, and free of shared mutable state.
// Each request operates independently using only local variables.
type TTSAdapter interface {
	// Synthesize converts text to speech and returns the complete WAV audio.
	// Returns error if synthesis fails or times out.
	// For large texts, prefer Stream() to reduce latency.
	Synthesize(ctx context.Context, text string) ([]byte, error)

	// Stream converts text to speech and sends WAV chunks on a channel.
	// The returned channel is closed when synthesis completes or fails.
	// If an error occurs, the last chunk will have Err set.
	// The channel must be fully consumed to avoid goroutine leaks.
	Stream(ctx context.Context, text string) (<-chan StreamChunk, error)
}
