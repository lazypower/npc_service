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
	"npc_service/internal/knowledge"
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

// KnowledgeMiddleware defines the interface for knowledge processing.
type KnowledgeMiddleware interface {
	Process(ctx context.Context, history []string, userMsg string, npcConfig *knowledge.NPCKnowledgeConfig) (*knowledge.KnowledgeContext, error)
	ProcessWithMemory(ctx context.Context, history []string, userMsg string, npcConfig *knowledge.NPCKnowledgeConfig, memory *knowledge.ResolutionMemory) (*knowledge.KnowledgeContext, error)
	TokenBudget() int
	IsEnabled() bool
	MemoryEnabled() bool
}

// DebugConfig holds debug options for the executor.
type DebugConfig struct {
	LogPrompts bool // Log full LLM prompts to stdout
}

type executor struct {
	queue               *LLMQueue
	policy              FallbackPolicy
	shaper              *contextshaper.Shaper
	preClassifier       PreClassifier
	postQueue           PostQueue
	knowledgeMiddleware KnowledgeMiddleware
	debug               DebugConfig
}

// New creates a new Executor with the given queue, policy, and shaper.
// knowledgeMiddleware can be nil if knowledge system is disabled.
func New(queue *LLMQueue, policy FallbackPolicy, shaper *contextshaper.Shaper, preClassifier PreClassifier, postQueue PostQueue, knowledgeMiddleware KnowledgeMiddleware, debug DebugConfig) Executor {
	return &executor{
		queue:               queue,
		policy:              policy,
		shaper:              shaper,
		preClassifier:       preClassifier,
		postQueue:           postQueue,
		knowledgeMiddleware: knowledgeMiddleware,
		debug:               debug,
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

	// NOTE: User turn is NOT added here. It's added after successful LLM generation
	// to avoid duplication. The shaper and buildWindow() handle the current message
	// via the userMsg parameter, not via turns.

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

	// 0. Knowledge middleware (runs BEFORE shaper per Pattern A)
	// Knowledge reserves budget up-front, shaper gets reduced budget
	knowledgeBudgetUsed := 0
	if e.knowledgeMiddleware != nil && e.knowledgeMiddleware.IsEnabled() {
		// Extract NPC knowledge config from persona frontmatter
		npcKnowledge := registry.GetKnowledgeConfig(req.Persona)

		// Build history from turns for mention detection
		turns := req.Session.GetTurns()
		history := make([]string, len(turns))
		for i, t := range turns {
			history[i] = t.Text
		}

		// Build resolution memory from session (for LCRM)
		var memory *knowledge.ResolutionMemory
		if e.knowledgeMiddleware.MemoryEnabled() {
			lastResolved := req.Session.GetResolutionMemory()
			memory = &knowledge.ResolutionMemory{LastResolvedEntities: lastResolved}
		}

		kctx, err := e.knowledgeMiddleware.ProcessWithMemory(ctx, history, req.UserMessage, npcKnowledge, memory)
		if err != nil {
			log.Printf("knowledge middleware error (non-fatal): %v", err)
		} else if kctx != nil {
			// Update resolution memory based on results (LCRM)
			if e.knowledgeMiddleware.MemoryEnabled() {
				switch len(kctx.ResolvedEntityIDs) {
				case 0:
					// No entities resolved - clear memory
					req.Session.ClearResolutionMemory()
				case 1:
					// Single entity - remember it
					req.Session.SetResolutionMemory(kctx.ResolvedEntityIDs)
				default:
					// Multiple entities - ambiguous, clear memory
					req.Session.ClearResolutionMemory()
				}
			}

			if len(kctx.SelectedFacts) > 0 {
				// Store selected facts in session for BuildPrompt
				sessionFacts := make([]npc.SelectedFact, len(kctx.SelectedFacts))
				for i, f := range kctx.SelectedFacts {
					sessionFacts[i] = npc.SelectedFact{
						EntityName: f.EntityName,
						Text:       f.Text,
						TokenCount: f.TokenCount,
					}
				}
				req.Session.SetSelectedKnowledge(sessionFacts, kctx.UsedTokens)
				knowledgeBudgetUsed = e.knowledgeMiddleware.TokenBudget() // reserve full budget
				log.Printf("[Knowledge] selected %d facts using %d tokens (budget: %d)",
					len(kctx.SelectedFacts), kctx.UsedTokens, knowledgeBudgetUsed)
			}
		}
	}

	// 1. Shape context (with reduced budget if knowledge is active)
	// Shaper gets: MaxContextTokens - knowledgeBudgetUsed
	reducedBudget := 0 // 0 means use default
	if knowledgeBudgetUsed > 0 {
		reducedBudget = e.shaper.MaxContextTokens() - knowledgeBudgetUsed
		if reducedBudget < 0 {
			reducedBudget = 0 // clamp to 0
		}
	}
	if err := e.shaper.ShapeWithBudget(ctx, req.Session, req.Persona.Body, req.UserMessage, reducedBudget); err != nil {
		return "", fmt.Errorf("context shaping failed: %w", err)
	}
	prompt := contextshaper.BuildPrompt(req.Persona.Body, req.Session, req.UserMessage)

	// Debug: log full prompt if enabled
	if e.debug.LogPrompts {
		log.Printf("[DEBUG PROMPT] session=%s npc=%s\n%s\n[END PROMPT]",
			req.SessionID, req.Persona.ID, prompt)
	}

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

			// STEP: Append BOTH turns after successful generation (thread-safe)
			// User turn first, then NPC turn, to maintain chronological order
			req.Session.AddTurn("user", req.UserMessage, 0)
			req.Session.AddTurn("npc", full, 0)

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
