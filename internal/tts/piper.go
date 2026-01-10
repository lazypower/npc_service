package tts

import (
	"context"
	"errors"

	"npc_service/internal/config"
)

// PiperAdapter is a placeholder for Piper TTS engine.
// Not implemented in Phase 8 - reserved for future expansion.
type PiperAdapter struct {
	cfg config.TTSConfig
}

// NewPiperAdapter creates a new Piper TTS adapter stub.
func NewPiperAdapter(cfg config.TTSConfig) *PiperAdapter {
	return &PiperAdapter{cfg: cfg}
}

// Synthesize is not implemented in Phase 8.
func (p *PiperAdapter) Synthesize(ctx context.Context, text string) ([]byte, error) {
	return nil, errors.New("piper adapter not implemented in Phase 8")
}

// Stream is not implemented in Phase 8.
func (p *PiperAdapter) Stream(ctx context.Context, text string) (<-chan StreamChunk, error) {
	ch := make(chan StreamChunk)
	close(ch)
	return ch, errors.New("piper adapter not implemented in Phase 8")
}
