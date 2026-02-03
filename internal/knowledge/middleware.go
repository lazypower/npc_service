package knowledge

import (
	"context"
)

// Middleware handles knowledge extraction and fact selection.
// It runs BEFORE the context shaper to:
// 1. Extract entity mentions from conversation
// 2. Select relevant facts within token budget
// 3. Store selected facts for prompt injection
//
// The shaper then operates on a REDUCED token budget (total - knowledge budget).
type Middleware struct {
	store       *Store
	selector    *Selector
	tokenBudget int
}

// NewMiddleware creates a knowledge middleware.
// tokenBudget is the TOTAL budget for the entire knowledge block (including overhead).
// Budget is clamped to 0 if negative.
func NewMiddleware(store *Store, tokenBudget int) *Middleware {
	// Clamp budget to non-negative
	if tokenBudget < 0 {
		tokenBudget = 0
	}

	tokenizer := NewSimpleTokenizer(1.1)
	selector := NewSelector(store, tokenizer, tokenBudget)

	return &Middleware{
		store:       store,
		selector:    selector,
		tokenBudget: tokenBudget,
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
	// Select facts within budget
	facts := m.selector.SelectFactsWithHistory(history, userMsg, npcConfig)

	// Calculate used tokens
	used := 0
	for _, f := range facts {
		used += f.TokenCount
	}

	// Collect mentioned entity IDs
	var entityIDs []string
	seen := make(map[string]bool)
	for _, f := range facts {
		if !seen[f.EntityID] {
			entityIDs = append(entityIDs, f.EntityID)
			seen[f.EntityID] = true
		}
	}

	return &KnowledgeContext{
		SelectedFacts:     facts,
		UsedTokens:        used,
		MentionedEntities: entityIDs,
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
