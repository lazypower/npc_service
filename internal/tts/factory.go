package tts

import (
	"fmt"
	"strings"

	"npc_service/internal/config"
	"npc_service/internal/tts/voices"
)

// NewAdapter creates a TTSAdapter based on the engine specified in configuration.
// For the "fish" engine, use NewFishAdapterFromConfig to get both the adapter and
// voice library, or pass a pre-created library to NewFishAdapter directly.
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
	case "fish":
		adapter, _, err := NewFishAdapterFromConfig(cfg)
		return adapter, err
	default:
		return nil, fmt.Errorf("unknown TTS engine: %s", cfg.Engine)
	}
}

// NewFishAdapterFromConfig creates a Fish adapter and its voice library from config.
// Returns both so the library can be shared with the voice management API.
func NewFishAdapterFromConfig(cfg config.TTSConfig) (TTSAdapter, *voices.Library, error) {
	library, err := voices.NewLibrary(cfg.Fish.VoicesDir)
	if err != nil {
		return nil, nil, fmt.Errorf("loading voice library for fish engine: %w", err)
	}
	return NewFishAdapter(cfg, library), library, nil
}
