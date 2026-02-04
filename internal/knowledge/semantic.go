package knowledge

import (
	"context"
	"fmt"
	"log"
	"sort"

	"npc_service/internal/lorectl/embedding"
)

// SemanticSearcher provides semantic search over fact embeddings.
type SemanticSearcher struct {
	index    *EmbeddingIndex
	provider embedding.Provider
	enabled  bool
}

// ScoredFact represents a fact with its semantic similarity score.
type ScoredFact struct {
	GraphClaimID string
	Score        float32 // cosine similarity (higher = more similar)
}

// NewSemanticSearcher creates a new semantic searcher.
// If index is nil or disabled, or provider is nil, the searcher will be disabled.
func NewSemanticSearcher(index *EmbeddingIndex, provider embedding.Provider) *SemanticSearcher {
	s := &SemanticSearcher{
		index:    index,
		provider: provider,
		enabled:  false,
	}

	if index == nil || !index.Enabled() {
		log.Printf("Semantic search disabled: no embedding index loaded")
		return s
	}

	if provider == nil {
		log.Printf("Semantic search disabled: no embedding provider configured")
		return s
	}

	// Validate compatibility between index and provider
	if err := index.ValidateAgainstProvider(provider.Fingerprint(), provider.ModelID(), provider.Dimensions()); err != nil {
		log.Printf("Semantic search disabled: %v", err)
		return s
	}

	s.enabled = true
	log.Printf("Semantic search enabled: model=%s, dimensions=%d, facts=%d",
		provider.ModelID(), provider.Dimensions(), index.NumEntries())

	return s
}

// Enabled returns true if semantic search is available.
func (s *SemanticSearcher) Enabled() bool {
	return s.enabled
}

// SearchFacts returns the top-K most similar facts to the query.
// If semantic search is disabled, returns nil.
func (s *SemanticSearcher) SearchFacts(ctx context.Context, query string, k int) ([]ScoredFact, error) {
	if !s.enabled {
		return nil, nil
	}

	if k <= 0 {
		return nil, nil
	}

	// Embed the query
	queryEmb, err := s.provider.Embed(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("embed query: %w", err)
	}

	// Score all facts against the query
	allEmbeddings := s.index.AllEmbeddings()
	if len(allEmbeddings) == 0 {
		return nil, nil
	}

	scored := make([]ScoredFact, 0, len(allEmbeddings))
	for claimID, factEmb := range allEmbeddings {
		sim := embedding.CosineSimilarity(queryEmb, factEmb)
		scored = append(scored, ScoredFact{
			GraphClaimID: claimID,
			Score:        sim,
		})
	}

	// Sort by score descending
	sort.Slice(scored, func(i, j int) bool {
		if scored[i].Score != scored[j].Score {
			return scored[i].Score > scored[j].Score
		}
		// Tiebreak by claim ID for determinism
		return scored[i].GraphClaimID < scored[j].GraphClaimID
	})

	// Return top-K
	if k > len(scored) {
		k = len(scored)
	}

	return scored[:k], nil
}

// SearchFactsWithThreshold returns facts with similarity above the threshold.
func (s *SemanticSearcher) SearchFactsWithThreshold(ctx context.Context, query string, k int, threshold float32) ([]ScoredFact, error) {
	results, err := s.SearchFacts(ctx, query, k)
	if err != nil {
		return nil, err
	}

	// Filter by threshold
	filtered := make([]ScoredFact, 0, len(results))
	for _, sf := range results {
		if sf.Score >= threshold {
			filtered = append(filtered, sf)
		}
	}

	return filtered, nil
}

// RankFacts takes a set of candidate fact IDs and returns them ranked by similarity to the query.
// This is useful for reranking facts that were already filtered by other criteria.
func (s *SemanticSearcher) RankFacts(ctx context.Context, query string, candidateIDs []string) ([]ScoredFact, error) {
	if !s.enabled {
		// Return original order with zero scores
		result := make([]ScoredFact, len(candidateIDs))
		for i, id := range candidateIDs {
			result[i] = ScoredFact{GraphClaimID: id, Score: 0}
		}
		return result, nil
	}

	if len(candidateIDs) == 0 {
		return nil, nil
	}

	// Embed the query
	queryEmb, err := s.provider.Embed(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("embed query: %w", err)
	}

	// Score only the candidate facts
	scored := make([]ScoredFact, 0, len(candidateIDs))
	for _, claimID := range candidateIDs {
		factEmb, ok := s.index.GetFactEmbedding(claimID)
		if !ok {
			// Fact not in index, assign zero score
			scored = append(scored, ScoredFact{
				GraphClaimID: claimID,
				Score:        0,
			})
			continue
		}

		sim := embedding.CosineSimilarity(queryEmb, factEmb)
		scored = append(scored, ScoredFact{
			GraphClaimID: claimID,
			Score:        sim,
		})
	}

	// Sort by score descending
	sort.Slice(scored, func(i, j int) bool {
		if scored[i].Score != scored[j].Score {
			return scored[i].Score > scored[j].Score
		}
		// Tiebreak by claim ID for determinism
		return scored[i].GraphClaimID < scored[j].GraphClaimID
	})

	return scored, nil
}

// GetQueryEmbedding returns the embedding for a query string.
// Useful when you want to do custom similarity calculations.
func (s *SemanticSearcher) GetQueryEmbedding(ctx context.Context, query string) ([]float32, error) {
	if !s.enabled {
		return nil, fmt.Errorf("semantic search not enabled")
	}
	return s.provider.Embed(ctx, query)
}
