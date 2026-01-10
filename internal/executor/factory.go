package executor

import (
	"net/http"
	"time"

	"npc_service/internal/brain"
	"npc_service/internal/config"
	"npc_service/internal/router"
)

// BrainFactory creates Brain instances for specific model targets
type BrainFactory interface {
	NewBrain(target router.ModelTarget) brain.Brain
}

// httpBrainFactory creates brain instances with a shared HTTP client
type httpBrainFactory struct {
	client *http.Client
}

// NewHTTPBrainFactory creates a factory that reuses a single HTTP client
// for connection pooling and efficient resource usage
func NewHTTPBrainFactory() BrainFactory {
	return &httpBrainFactory{
		client: &http.Client{
			// Use a reasonable default timeout; individual requests
			// will set their own context timeouts
			Timeout: 60 * time.Second,
		},
	}
}

func (f *httpBrainFactory) NewBrain(target router.ModelTarget) brain.Brain {
	cfg := config.LLMConfig{
		Endpoint:  target.Endpoint,
		Model:     target.Name,
		TimeoutMs: target.TimeoutMs,
		// Note: SystemPrompt, MaxPersonaTokens, MaxContextTokens
		// would need to come from target if we extend ModelTarget later
		// For now, using target's available fields
		MaxContextTokens: target.MaxContextTokens,
		MaxPersonaTokens: target.MaxPersonaTokens,
	}

	// Create new brain instance (lightweight)
	// The expensive http.Client is shared via factory
	return brain.NewWithClient(cfg, f.client)
}
