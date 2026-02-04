package knowledge

import (
	"context"
	"sort"
	"strings"
)

const (
	// KnowledgeSectionOverhead is the estimated token cost for the <<KNOWLEDGE>> header
	// and formatting. This is subtracted from the budget to ensure total output fits.
	KnowledgeSectionOverhead = 10

	// PerEntityOverhead is the estimated token cost per entity header "[EntityName]".
	PerEntityOverhead = 3

	// PerFactOverhead is the estimated token cost per fact line prefix "- ".
	PerFactOverhead = 1
)

// Selector handles budget-aware fact selection.
type Selector struct {
	store            *Store
	tokenizer        Tokenizer
	tokenBudget      int // total budget INCLUDING overhead
	semanticSearcher *SemanticSearcher
}

// Tokenizer estimates token count for text.
type Tokenizer interface {
	EstimateTokens(text string) int
}

// SimpleTokenizer is a basic word-based tokenizer (matches contextshaper).
type SimpleTokenizer struct {
	safetyMargin float64 // e.g., 1.1 for 10% buffer
}

// NewSimpleTokenizer creates a tokenizer with safety margin.
func NewSimpleTokenizer(safetyMargin float64) *SimpleTokenizer {
	if safetyMargin <= 0 {
		safetyMargin = 1.1
	}
	return &SimpleTokenizer{safetyMargin: safetyMargin}
}

// EstimateTokens estimates token count from word count with safety margin.
func (t *SimpleTokenizer) EstimateTokens(text string) int {
	words := len(strings.Fields(text))
	// Apply safety margin (overestimate)
	return int(float64(words) * t.safetyMargin)
}

// NewSelector creates a fact selector with token budgeting.
// tokenBudget is the TOTAL budget for the entire knowledge block (including overhead).
// Budget is clamped to 0 if negative.
func NewSelector(store *Store, tokenizer Tokenizer, tokenBudget int) *Selector {
	if tokenizer == nil {
		tokenizer = NewSimpleTokenizer(1.1)
	}
	// Clamp budget to non-negative
	if tokenBudget < 0 {
		tokenBudget = 0
	}
	return &Selector{
		store:       store,
		tokenizer:   tokenizer,
		tokenBudget: tokenBudget,
	}
}

// WithSemanticSearcher adds semantic search capability to the selector.
func (s *Selector) WithSemanticSearcher(searcher *SemanticSearcher) *Selector {
	s.semanticSearcher = searcher
	return s
}

// SemanticEnabled returns true if semantic ranking is available.
func (s *Selector) SemanticEnabled() bool {
	return s.semanticSearcher != nil && s.semanticSearcher.Enabled()
}

// SelectFacts selects facts within the token budget.
//
// Process:
// 1. Extract mentions from text
// 2. Resolve to entities (sorted by GraphEntityID for determinism)
// 3. Filter facts by NPC access level
// 4. Select facts up to token budget (accounting for overhead)
//
// The token budget is treated as the TOTAL budget for the entire <<KNOWLEDGE>>
// block including section header, entity headers, and fact prefixes.
//
// Note: This method does not use semantic ranking. For semantic-aware selection,
// use SelectFactsWithContext instead.
func (s *Selector) SelectFacts(texts []string, npcConfig *NPCKnowledgeConfig) []SelectedFact {
	return s.selectFactsInternal(context.Background(), texts, npcConfig, false)
}

// SelectFactsWithContext selects facts with semantic ranking if available.
// The query is used for embedding-based similarity scoring.
func (s *Selector) SelectFactsWithContext(ctx context.Context, texts []string, npcConfig *NPCKnowledgeConfig) []SelectedFact {
	return s.selectFactsInternal(ctx, texts, npcConfig, true)
}

// selectFactsInternal is the core fact selection implementation.
func (s *Selector) selectFactsInternal(ctx context.Context, texts []string, npcConfig *NPCKnowledgeConfig, useSemantic bool) []SelectedFact {
	// No budget = no facts
	if s.tokenBudget <= 0 {
		return nil
	}

	// Extract mentions
	mentions := s.store.ExtractMentions(texts)
	if len(mentions) == 0 {
		return nil
	}

	// Resolve to entities
	entities := s.store.GetEntitiesForMentions(mentions)
	if len(entities) == 0 {
		return nil
	}

	// Sort entities by GraphEntityID for deterministic selection order
	sort.Slice(entities, func(i, j int) bool {
		return entities[i].GraphEntityID < entities[j].GraphEntityID
	})

	// Filter by NPC access
	filter := NewFilter(npcConfig, s.store.Config().DefaultTier)
	candidates := filter.FilterEntitiesAndFacts(entities)
	if len(candidates) == 0 {
		return nil
	}

	// Cache token counts (fact text only, overhead added separately)
	for i := range candidates {
		candidates[i].TokenCount = s.tokenizer.EstimateTokens(candidates[i].Text)
	}

	// Apply semantic ranking if enabled and requested
	if useSemantic && s.SemanticEnabled() {
		candidates = s.rankBySemanticSimilarity(ctx, texts, candidates)
	}

	// Calculate available budget after section overhead
	availableBudget := s.tokenBudget - KnowledgeSectionOverhead
	if availableBudget <= 0 {
		return nil
	}

	// Select within budget (greedy, in order)
	// Account for per-entity and per-fact overhead
	var selected []SelectedFact
	usedTokens := 0
	seenEntities := make(map[string]bool)

	for _, fact := range candidates {
		// Calculate overhead for this fact
		overhead := PerFactOverhead
		if !seenEntities[fact.EntityName] {
			overhead += PerEntityOverhead // first fact from this entity adds header
		}

		totalCost := fact.TokenCount + overhead
		if usedTokens+totalCost > availableBudget {
			continue // Skip facts that would exceed budget
		}

		selected = append(selected, fact)
		usedTokens += totalCost
		seenEntities[fact.EntityName] = true
	}

	return selected
}

// rankBySemanticSimilarity reorders candidates by semantic similarity to the query.
func (s *Selector) rankBySemanticSimilarity(ctx context.Context, texts []string, candidates []SelectedFact) []SelectedFact {
	if len(candidates) == 0 {
		return candidates
	}

	// Combine texts into a single query
	query := strings.Join(texts, " ")

	// Extract candidate claim IDs
	claimIDs := make([]string, len(candidates))
	for i, c := range candidates {
		claimIDs[i] = c.GraphClaimID
	}

	// Get semantic rankings
	ranked, err := s.semanticSearcher.RankFacts(ctx, query, claimIDs)
	if err != nil {
		// Fall back to original order on error
		return candidates
	}

	// Build a map from claim ID to semantic score
	scoreMap := make(map[string]float32, len(ranked))
	for _, r := range ranked {
		scoreMap[r.GraphClaimID] = r.Score
	}

	// Update scores in candidates and sort by score (descending)
	for i := range candidates {
		if score, ok := scoreMap[candidates[i].GraphClaimID]; ok {
			candidates[i].Score = float64(score)
		}
	}

	// Sort by semantic score descending, then by GraphClaimID for determinism
	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].Score != candidates[j].Score {
			return candidates[i].Score > candidates[j].Score
		}
		return candidates[i].GraphClaimID < candidates[j].GraphClaimID
	})

	return candidates
}

// SelectFactsFromUserMessage is a convenience method for single message.
func (s *Selector) SelectFactsFromUserMessage(userMsg string, npcConfig *NPCKnowledgeConfig) []SelectedFact {
	return s.SelectFacts([]string{userMsg}, npcConfig)
}

// SelectFactsFromUserMessageWithContext is a convenience method with semantic ranking.
func (s *Selector) SelectFactsFromUserMessageWithContext(ctx context.Context, userMsg string, npcConfig *NPCKnowledgeConfig) []SelectedFact {
	return s.SelectFactsWithContext(ctx, []string{userMsg}, npcConfig)
}

// SelectFactsWithHistory includes conversation history for mention detection.
func (s *Selector) SelectFactsWithHistory(history []string, userMsg string, npcConfig *NPCKnowledgeConfig) []SelectedFact {
	texts := append(history, userMsg)
	return s.SelectFacts(texts, npcConfig)
}

// SelectFactsWithHistoryAndContext includes history with semantic ranking.
func (s *Selector) SelectFactsWithHistoryAndContext(ctx context.Context, history []string, userMsg string, npcConfig *NPCKnowledgeConfig) []SelectedFact {
	texts := append(history, userMsg)
	return s.SelectFactsWithContext(ctx, texts, npcConfig)
}

// TokenBudget returns the configured token budget.
func (s *Selector) TokenBudget() int {
	return s.tokenBudget
}

// UsedTokens calculates total tokens for selected facts.
func UsedTokens(facts []SelectedFact, tokenizer Tokenizer) int {
	total := 0
	for _, f := range facts {
		if f.TokenCount > 0 {
			total += f.TokenCount
		} else {
			total += tokenizer.EstimateTokens(f.Text)
		}
	}
	return total
}
