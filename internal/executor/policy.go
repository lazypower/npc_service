package executor

import (
	"context"
	"errors"
	"log"

	"npc_service/internal/brain"
)

// FallbackPolicy determines which errors should trigger fallback to next model
type FallbackPolicy interface {
	ShouldFallback(err error) bool
}

// selectiveFallbackPolicy implements the recommended retry logic
type selectiveFallbackPolicy struct{}

// NewSelectiveFallbackPolicy creates the default fallback policy
func NewSelectiveFallbackPolicy() FallbackPolicy {
	return &selectiveFallbackPolicy{}
}

func (p *selectiveFallbackPolicy) ShouldFallback(err error) bool {
	// Fallback on known retryable errors
	if errors.Is(err, brain.ErrNetwork) ||
		errors.Is(err, brain.ErrTimeout) ||
		errors.Is(err, brain.ErrRateLimited) ||
		errors.Is(err, brain.ErrServer) {
		return true
	}

	// Don't fallback on client errors (bad request, auth, etc.)
	if errors.Is(err, brain.ErrClient) {
		return false
	}

	// Don't fallback on user cancellation
	if errors.Is(err, context.Canceled) {
		return false
	}

	// Unknown errors: fail loud (log and don't fallback)
	log.Printf("Unknown error type encountered, not falling back: %v", err)
	return false
}

// TODO: Additional policies (always, never, configurable) deferred to Phase 6
