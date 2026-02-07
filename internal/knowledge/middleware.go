package knowledge

import (
	"context"
	"log"
)

// Middleware handles knowledge extraction and fact selection.
// It runs BEFORE the context shaper to:
// 1. Extract entity mentions from conversation
// 2. Select relevant facts within token budget
// 3. Store selected facts for prompt injection
//
// The shaper then operates on a REDUCED token budget (total - knowledge budget).
type Middleware struct {
	store        *Store
	selector     *Selector
	tokenBudget  int
	enableMemory bool
	memoryBias   float64
}

// MiddlewareConfig configures the knowledge middleware.
type MiddlewareConfig struct {
	TokenBudget  int
	EnableMemory bool
	MemoryBias   float64
}

// NewMiddleware creates a knowledge middleware.
// tokenBudget is the TOTAL budget for the entire knowledge block (including overhead).
// Budget is clamped to 0 if negative.
func NewMiddleware(store *Store, tokenBudget int) *Middleware {
	return NewMiddlewareWithConfig(store, MiddlewareConfig{
		TokenBudget:  tokenBudget,
		EnableMemory: false,
		MemoryBias:   0.05,
	})
}

// NewMiddlewareWithConfig creates a knowledge middleware with full configuration.
func NewMiddlewareWithConfig(store *Store, cfg MiddlewareConfig) *Middleware {
	// Clamp budget to non-negative
	if cfg.TokenBudget < 0 {
		cfg.TokenBudget = 0
	}

	tokenizer := NewSimpleTokenizer(1.1)
	selector := NewSelector(store, tokenizer, cfg.TokenBudget)

	// Configure LCRM on selector
	if cfg.EnableMemory {
		selector.WithResolutionMemory(true, cfg.MemoryBias)
	}

	return &Middleware{
		store:        store,
		selector:     selector,
		tokenBudget:  cfg.TokenBudget,
		enableMemory: cfg.EnableMemory,
		memoryBias:   cfg.MemoryBias,
	}
}

// KnowledgeContext holds the result of knowledge processing.
type KnowledgeContext struct {
	// SelectedFacts are facts to inject into the prompt
	SelectedFacts []SelectedFact

	// UsedTokens is the token count of selected facts
	UsedTokens int

	// MentionedEntities are entities found in the conversation
	MentionedEntities []string

	// ResolvedEntityIDs are the unique entity IDs that contributed facts.
	// Used by LCRM to update resolution memory after a successful answer.
	ResolvedEntityIDs []string
}

// Process extracts mentions and selects facts.
//
// Parameters:
//   - ctx: context for cancellation
//   - history: recent conversation turns (text only)
//   - userMsg: current user message
//   - npcConfig: NPC's knowledge access config (from persona frontmatter)
//
// Returns KnowledgeContext with selected facts and token usage.
func (m *Middleware) Process(
	ctx context.Context,
	history []string,
	userMsg string,
	npcConfig *NPCKnowledgeConfig,
) (*KnowledgeContext, error) {
	return m.ProcessWithMemory(ctx, history, userMsg, npcConfig, nil)
}

// ProcessWithMemory extracts mentions and selects facts with LCRM support.
//
// Parameters:
//   - ctx: context for cancellation
//   - history: recent conversation turns (text only)
//   - userMsg: current user message
//   - npcConfig: NPC's knowledge access config (from persona frontmatter)
//   - memory: resolution memory from previous turn (can be nil)
//
// Returns KnowledgeContext with selected facts, token usage, and resolved entity IDs.
// The caller should update session memory based on ResolvedEntityIDs.
func (m *Middleware) ProcessWithMemory(
	ctx context.Context,
	history []string,
	userMsg string,
	npcConfig *NPCKnowledgeConfig,
	memory *ResolutionMemory,
) (*KnowledgeContext, error) {
	// Select facts within budget, with optional memory bias
	var facts []SelectedFact
	if m.enableMemory && memory != nil {
		facts = m.selector.SelectFactsWithMemory(ctx, history, userMsg, npcConfig, memory)
	} else {
		facts = m.selector.SelectFactsWithHistoryAndContext(ctx, history, userMsg, npcConfig)
	}

	// Calculate used tokens
	used := 0
	for _, f := range facts {
		used += f.TokenCount
	}

	// Collect unique entity IDs that contributed facts
	var entityIDs []string
	seen := make(map[string]bool)
	for _, f := range facts {
		if !seen[f.EntityID] {
			entityIDs = append(entityIDs, f.EntityID)
			seen[f.EntityID] = true
		}
	}

	// Log LCRM memory update decision
	if m.enableMemory {
		switch len(entityIDs) {
		case 0:
			log.Printf("[LCRM] memory_update: clear (no entities resolved)")
		case 1:
			log.Printf("[LCRM] memory_update: set entity=%q", entityIDs[0])
		default:
			log.Printf("[LCRM] memory_update: clear (multiple entities: %v)", entityIDs)
		}
	}

	return &KnowledgeContext{
		SelectedFacts:     facts,
		UsedTokens:        used,
		MentionedEntities: entityIDs,
		ResolvedEntityIDs: entityIDs,
	}, nil
}

// TokenBudget returns the configured token budget for knowledge.
func (m *Middleware) TokenBudget() int {
	return m.tokenBudget
}

// Store returns the underlying knowledge store.
func (m *Middleware) Store() *Store {
	return m.store
}

// IsEnabled returns true if knowledge middleware is active.
func (m *Middleware) IsEnabled() bool {
	return m.store != nil && m.store.Count() > 0
}

// MemoryEnabled returns true if LCRM is enabled.
func (m *Middleware) MemoryEnabled() bool {
	return m.enableMemory
}

// Selector returns the underlying selector for advanced use.
func (m *Middleware) Selector() *Selector {
	return m.selector
}
