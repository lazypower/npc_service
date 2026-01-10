package executor

import (
	"context"
	"fmt"
	"log"
	"strings"
	"sync/atomic"

	"npc_service/internal/classifier"
	classifierqueue "npc_service/internal/classifier/queue"
	"npc_service/internal/context/hysteresis"
	"npc_service/internal/contextshaper"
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
	Session       *npc.SessionContext // pointer to allow mutations by shaper
	SessionID     string
	UserMessage   string
	DeltaCallback llm.DeltaCallback
}

type PreClassifier interface {
	Classify(ctx context.Context, window hysteresis.Window3) (classifier.PreClassification, error)
}

type PostQueue interface {
	Enqueue(job classifierqueue.PostClassificationJob) error
}

type executor struct {
	queue         *LLMQueue
	policy        FallbackPolicy
	shaper        *contextshaper.Shaper
	preClassifier PreClassifier
	postQueue     PostQueue
}

// New creates a new Executor with the given queue, policy, and shaper
func New(queue *LLMQueue, policy FallbackPolicy, shaper *contextshaper.Shaper, preClassifier PreClassifier, postQueue PostQueue) Executor {
	return &executor{
		queue:         queue,
		policy:        policy,
		shaper:        shaper,
		preClassifier: preClassifier,
		postQueue:     postQueue,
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
	var responseBuilder strings.Builder

	// Build window and run pre-classification before shaping
	if e.preClassifier != nil {
		window := buildWindow(req.Session, req.UserMessage)
		if _, err := e.preClassifier.Classify(ctx, window); err != nil {
			log.Printf("Pre-classifier error session=%s npc=%s: %v", req.SessionID, req.Persona.ID, err)
		}
	}

	// Wrap callback to track streaming state
	wrappedCallback := func(delta string) error {
		deltaEmitted.Store(true)
		responseBuilder.WriteString(delta)
		return req.DeltaCallback(delta)
	}

	// Try each model in the plan
	for i, target := range req.Plan.Models {
		// Apply context shaping before building prompt
		// This compacts older turns into summary if needed
		shapeErr := e.shaper.Shape(ctx, req.Session, req.Persona.Body, req.UserMessage)
		if shapeErr != nil {
			return fmt.Errorf("context shaping failed: %w", shapeErr)
		}

		// Build prompt using shaped context
		prompt := contextshaper.BuildPrompt(req.Persona.Body, req.Session, req.UserMessage)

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
			if e.postQueue != nil && responseBuilder.Len() > 0 {
				window := buildWindow(req.Session, req.UserMessage)
				responseText := responseBuilder.String()
				job := classifierqueue.PostClassificationJob{
					SessionID: req.SessionID,
					Window:    window,
					NPCReply:  responseText,
					Persona:   req.Persona,
				}
				go func(job classifierqueue.PostClassificationJob) {
					if err := e.postQueue.Enqueue(job); err != nil {
						log.Printf("Post-classifier enqueue failed session=%s npc=%s: %v", req.SessionID, req.Persona.ID, err)
					}
				}(job)
			}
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

func buildWindow(session *npc.SessionContext, userMessage string) hysteresis.Window3 {
	if session == nil {
		return hysteresis.NewWindow3(nil)
	}
	turns := session.GetTurns()
	if len(turns) == 0 || turns[len(turns)-1].Role != "user" || turns[len(turns)-1].Text != userMessage {
		turns = append(turns, npc.Turn{Role: "user", Text: userMessage})
	}
	return hysteresis.NewWindow3(turns)
}
