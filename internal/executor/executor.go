package executor

import (
	"context"
	"fmt"
	"log"
	"sync/atomic"

	"npc_service/internal/llm"
	"npc_service/internal/npc"
	"npc_service/internal/registry"
	"npc_service/internal/router"
)

// Executor orchestrates LLM generation with fallback support
type Executor interface {
	Execute(ctx context.Context, req ExecuteRequest) error
}

// ExecuteRequest contains domain objects needed for generation
type ExecuteRequest struct {
	Plan          router.RoutePlan
	Persona       registry.Persona
	Session       npc.SessionContext
	UserMessage   string
	DeltaCallback llm.DeltaCallback
}

type executor struct {
	queue  *LLMQueue
	policy FallbackPolicy
}

// New creates a new Executor with the given queue and policy
func New(queue *LLMQueue, policy FallbackPolicy) Executor {
	return &executor{
		queue:  queue,
		policy: policy,
	}
}

// Execute attempts generation using the route plan, with fallback logic
func (e *executor) Execute(ctx context.Context, req ExecuteRequest) error {
	// Validate request
	if req.DeltaCallback == nil {
		return fmt.Errorf("delta callback cannot be nil")
	}

	var firstErr error

	// Track if any deltas have been emitted (concurrency-safe)
	var deltaEmitted atomic.Bool

	// Wrap callback to track streaming state
	wrappedCallback := func(delta string) error {
		deltaEmitted.Store(true)
		return req.DeltaCallback(delta)
	}

	// Try each model in the plan
	for i, target := range req.Plan.Models {
		// Build prompt (simplified for now - production would use persona + context)
		prompt := buildPrompt(req.Persona, req.Session, req.UserMessage)

		// Create LLM request
		llmReq := llm.GenerateRequest{
			Ctx:     ctx,
			Persona: req.Persona,
			Session: req.Session,
			Target:  target,
			Prompt:  prompt,
		}

		// Create task
		task := &LLMTask{
			Req:      llmReq,
			Callback: wrappedCallback,
			ResultCh: make(chan error, 1),
		}

		// Enqueue and wait for result
		err := e.queue.Enqueue(task)

		if err == nil {
			return nil // Success
		}

		// Capture first error for reporting
		if firstErr == nil {
			firstErr = err
		}

		// Fallback rules:

		// 1. Don't fallback if we've already streamed content to client
		if deltaEmitted.Load() {
			return fmt.Errorf("generation failed after streaming: %w", err)
		}

		// 2. Don't fallback if policy says this error is not retryable
		if !e.policy.ShouldFallback(err) {
			return fmt.Errorf("non-retryable error: %w", err)
		}

		// 3. Don't fallback if this was the last model
		if i == len(req.Plan.Models)-1 {
			return fmt.Errorf("all models failed, first error: %w", firstErr)
		}

		// Log and try next model
		log.Printf("Model %s failed (%v), trying fallback to %s",
			target.Name, err, req.Plan.Models[i+1].Name)
	}

	// Should never reach here
	return firstErr
}

// buildPrompt constructs the full LLM prompt from persona, session, and user message
// STUB: Production implementation would handle token budgets, context truncation, etc.
func buildPrompt(persona registry.Persona, session npc.SessionContext, userMessage string) string {
	// Simple prompt construction for now
	prompt := persona.Body + "\n\n"

	// Add recent turns (if any)
	for _, turn := range session.RecentTurns {
		role := "User"
		if turn.Role == "npc" {
			role = "Assistant"
		}
		prompt += fmt.Sprintf("%s: %s\n", role, turn.Text)
	}

	// Add current user message
	prompt += fmt.Sprintf("User: %s\nAssistant:", userMessage)

	return prompt
}
