package tts

import (
	"fmt"
	"strings"

	"npc_service/internal/config"
)

// NewAdapter creates a TTSAdapter based on the engine specified in configuration.
// Supported engines:
//   - "kokoro": Kokoro FastAPI (local, streaming, primary)
//   - "mock": Mock adapter for testing
//   - "openai": OpenAI TTS API (non-streaming stub)
//   - "piper": Piper TTS (stub, not implemented)
//   - "xtts": XTTS/Coqui (stub, not implemented)
//
// Returns error if the engine is unknown or unsupported.
func NewAdapter(cfg config.TTSConfig) (TTSAdapter, error) {
	engine := strings.ToLower(cfg.Engine)

	switch engine {
	case "kokoro":
		return NewKokoroAdapter(cfg), nil
	case "mock":
		return NewMockAdapter(cfg), nil
	case "openai":
		return NewOpenAIAdapter(cfg), nil
	case "piper":
		return NewPiperAdapter(cfg), nil
	case "xtts":
		return NewXTTSAdapter(cfg), nil
	default:
		return nil, fmt.Errorf("unknown TTS engine: %s", cfg.Engine)
	}
}
