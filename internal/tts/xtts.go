package tts

import (
	"context"
	"errors"

	"npc_service/internal/config"
)

// XTTSAdapter is a placeholder for XTTS (Coqui XTTS) engine.
// Not implemented in Phase 8 - reserved for future expansion.
type XTTSAdapter struct {
	cfg config.TTSConfig
}

// NewXTTSAdapter creates a new XTTS adapter stub.
func NewXTTSAdapter(cfg config.TTSConfig) *XTTSAdapter {
	return &XTTSAdapter{cfg: cfg}
}

// Synthesize is not implemented in Phase 8.
func (x *XTTSAdapter) Synthesize(ctx context.Context, text string) ([]byte, error) {
	return nil, errors.New("xtts adapter not implemented in Phase 8")
}

// Stream is not implemented in Phase 8.
func (x *XTTSAdapter) Stream(ctx context.Context, text string) (<-chan StreamChunk, error) {
	ch := make(chan StreamChunk)
	close(ch)
	return ch, errors.New("xtts adapter not implemented in Phase 8")
}
