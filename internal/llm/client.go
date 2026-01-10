package llm

import (
	"context"

	"npc_service/internal/npc"
	"npc_service/internal/registry"
	"npc_service/internal/router"
)

// DeltaCallback receives incremental text chunks during streaming generation.
// Return an error to abort generation immediately.
type DeltaCallback func(delta string) error

// GenerateRequest contains all parameters needed for LLM text generation.
type GenerateRequest struct {
	Ctx     context.Context
	Persona registry.Persona
	Session *npc.SessionContext // pointer to allow session mutations
	Target  router.ModelTarget
	Prompt  string
}

// Client defines the interface for streaming LLM text generation.
// Implementations must support context cancellation and typed error reporting.
type Client interface {
	// Generate streams text via the provided callback.
	// Returns typed errors for timeout, network, server, and model-missing scenarios.
	// Aborts immediately on callback error or context cancellation.
	Generate(req GenerateRequest, cb DeltaCallback) error
}
