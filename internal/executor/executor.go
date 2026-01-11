package executor

import (
	"context"
	"errors"
	"fmt"
	"io"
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
	Execute(ctx context.Context, req ExecuteRequest) (string, error)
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
func (e *executor) Execute(ctx context.Context, req ExecuteRequest) (string, error) {
    if req.DeltaCallback == nil {
        return "", fmt.Errorf("delta callback cannot be nil")
    }

    var responseBuilder strings.Builder
    var deltaEmitted atomic.Bool
    var firstErr error

    wrappedCallback := func(delta string) error {
        deltaEmitted.Store(true)
        responseBuilder.WriteString(delta)
        return req.DeltaCallback(delta)
    }

		if e.preClassifier != nil {
		    window := buildWindow(req.Session, req.UserMessage)
		    if _, err := e.preClassifier.Classify(ctx, window); err != nil {
		        log.Printf("pre-classifier error: %v", err)
		    }
		}

    // 1. Shape context
    if err := e.shaper.Shape(ctx, req.Session, req.Persona.Body, req.UserMessage); err != nil {
        return "", fmt.Errorf("context shaping failed: %w", err)
    }
    prompt := contextshaper.BuildPrompt(req.Persona.Body, req.Session, req.UserMessage)

    for i, target := range req.Plan.Models {

        llmReq := llm.GenerateRequest{
            Ctx:     ctx,
            Persona: req.Persona,
            Session: req.Session,
            Target:  target,
            Prompt:  prompt,
        }

        // 2. Create LLM task with NDJSON parsing
        task := &LLMTask{
            Req:      llmReq,
            Callback: wrappedCallback,
            ResultCh: make(chan error, 1),
        }

        err := e.queue.Enqueue(task)

				if err == nil {
				    full := responseBuilder.String()

						// Do NOT require non-empty string for success.
						// If deltaEmitted is true, we treat it as a valid response.
						if !deltaEmitted.Load() {
						    return "", fmt.Errorf("LLM returned no streamed output")
						}
				
						// Non-blocking read of worker completion
						select {
						case workerErr := <-task.ResultCh:
						    if workerErr != nil {
						        log.Printf("worker reported error after streaming: %v", workerErr)
						    }
						default:
						    // Worker still running or will finish later — don't block streaming
						}

				    if e.postQueue != nil {
                window := buildWindow(req.Session, req.UserMessage)
                job := classifierqueue.PostClassificationJob{
                    SessionID: req.SessionID,
                    Window:    window,
                    NPCReply:  full,
                    Persona:   req.Persona,
                }
                go e.postQueue.Enqueue(job)	
				    }
				    return full, nil
				}

        // Remember the first error
        if firstErr == nil {
            firstErr = err
        }

        // 3. NEW FALLBACK LOGIC:
        if deltaEmitted.Load() {
				    // Categorize the error:
				    isRecoverable :=
				        errors.Is(err, io.EOF) ||
				        errors.Is(err, io.ErrUnexpectedEOF) ||
				        strings.Contains(err.Error(), "connection reset") ||
				        strings.Contains(err.Error(), "broken pipe") ||
				        strings.Contains(err.Error(), "unexpected EOF")
				
				    if isRecoverable {
				        log.Printf("treating recoverable trailing error as success: %v", err)
				        return responseBuilder.String(), nil
				    }
				
				    // Non-recoverable: evaluate fallback eligibility
				    if e.policy.ShouldFallback(err) && i < len(req.Plan.Models)-1 {
				        log.Printf("partial response but LLM failed; attempting fallback: %v", err)

						    // CLEAR BUILT STATE BEFORE NEXT ATTEMPT
						    responseBuilder.Reset()
						    deltaEmitted.Store(false)

				        continue
				    }
				
				    // If fallback not allowed → success anyway
				    log.Printf("partial response but non-retryable error; returning partial: %v", err)
				    return responseBuilder.String(), nil
				}

        if !e.policy.ShouldFallback(err) {
				    responseBuilder.Reset()
				    deltaEmitted.Store(false)
            return "", fmt.Errorf("non-retryable error: %w", err)
        }

        if i == len(req.Plan.Models)-1 {
				    responseBuilder.Reset()
    				deltaEmitted.Store(false)
            return "", fmt.Errorf("all models failed, first error: %w", firstErr)
        }

        log.Printf("Model %s failed (%v), trying fallback to %s",
            target.Name, err, req.Plan.Models[i+1].Name)
    }

    return responseBuilder.String(), firstErr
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
