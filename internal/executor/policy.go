package executor

import (
	"context"
	"errors"
	"fmt"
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

// alwaysFallbackPolicy attempts all models regardless of error type
type alwaysFallbackPolicy struct{}

// NewAlwaysFallbackPolicy creates a policy that always retries
func NewAlwaysFallbackPolicy() FallbackPolicy {
	return &alwaysFallbackPolicy{}
}

func (p *alwaysFallbackPolicy) ShouldFallback(err error) bool {
	// Don't retry on user cancellation
	if errors.Is(err, context.Canceled) {
		return false
	}
	// Fallback on all other errors
	return true
}

// neverFallbackPolicy fails on first error without attempting fallback
type neverFallbackPolicy struct{}

// NewNeverFallbackPolicy creates a policy that never retries
func NewNeverFallbackPolicy() FallbackPolicy {
	return &neverFallbackPolicy{}
}

func (p *neverFallbackPolicy) ShouldFallback(err error) bool {
	return false
}

// NewFallbackPolicy creates a fallback policy based on the policy type string
func NewFallbackPolicy(policyType string) (FallbackPolicy, error) {
	switch policyType {
	case "selective":
		return NewSelectiveFallbackPolicy(), nil
	case "always":
		return NewAlwaysFallbackPolicy(), nil
	case "never":
		return NewNeverFallbackPolicy(), nil
	case "":
		// Default to selective if not specified
		return NewSelectiveFallbackPolicy(), nil
	default:
		return nil, fmt.Errorf("unknown fallback policy: %q (valid options: selective, always, never)", policyType)
	}
}
