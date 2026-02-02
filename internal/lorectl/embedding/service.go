package embedding

import (
	"context"
	"fmt"

	"npc_service/internal/lorectl/normalize"
)

// Service provides embedding operations with caching.
type Service struct {
	provider Provider
	cache    *Cache
	config   Config
}

// NewService creates a new embedding service.
func NewService(cfg Config) (*Service, error) {
	provider, err := NewProvider(cfg)
	if err != nil {
		return nil, fmt.Errorf("create provider: %w", err)
	}

	var cache *Cache
	if cfg.CacheEnabled {
		cache, err = NewCache(cfg.CacheDir, provider.Fingerprint())
		if err != nil {
			return nil, fmt.Errorf("create cache: %w", err)
		}
	}

	return &Service{
		provider: provider,
		cache:    cache,
		config:   cfg,
	}, nil
}

// Embed generates an embedding for text, using cache if available.
func (s *Service) Embed(ctx context.Context, text string) ([]float32, error) {
	// Use canonical text for consistent caching
	canonical := normalize.CanonicalClaimText(text)

	if s.cache != nil {
		embedding, fromCache, err := s.cache.GetOrCompute(ctx, canonical, s.provider)
		if err != nil {
			return nil, err
		}
		_ = fromCache // could be used for metrics
		return embedding, nil
	}

	return s.provider.Embed(ctx, canonical)
}

// EmbedBatch generates embeddings for multiple texts.
func (s *Service) EmbedBatch(ctx context.Context, texts []string) ([][]float32, error) {
	if len(texts) == 0 {
		return nil, nil
	}

	// Canonicalize all texts
	canonical := make([]string, len(texts))
	for i, text := range texts {
		canonical[i] = normalize.CanonicalClaimText(text)
	}

	// Check cache for each text
	results := make([][]float32, len(texts))
	toCompute := make([]int, 0) // indices that need computation
	toComputeTexts := make([]string, 0)

	if s.cache != nil {
		for i, text := range canonical {
			if embedding, ok := s.cache.Get(text); ok {
				results[i] = embedding
			} else {
				toCompute = append(toCompute, i)
				toComputeTexts = append(toComputeTexts, text)
			}
		}
	} else {
		for i := range canonical {
			toCompute = append(toCompute, i)
		}
		toComputeTexts = canonical
	}

	// Compute missing embeddings
	if len(toComputeTexts) > 0 {
		embeddings, err := s.provider.EmbedBatch(ctx, toComputeTexts)
		if err != nil {
			return nil, fmt.Errorf("compute embeddings: %w", err)
		}

		for j, embedding := range embeddings {
			idx := toCompute[j]
			results[idx] = embedding

			// Store in cache
			if s.cache != nil {
				_ = s.cache.Set(canonical[idx], embedding)
			}
		}
	}

	return results, nil
}

// EmbedClaims generates embeddings for a batch of claim texts.
// Returns embeddings in the same order as claims.
func (s *Service) EmbedClaims(ctx context.Context, claimTexts []string) ([][]float32, error) {
	return s.EmbedBatch(ctx, claimTexts)
}

// ComputeSimilarity computes cosine similarity between two embeddings.
func (s *Service) ComputeSimilarity(a, b []float32) float32 {
	return CosineSimilarity(a, b)
}

// Fingerprint returns the provider fingerprint.
func (s *Service) Fingerprint() string {
	return s.provider.Fingerprint()
}

// ModelID returns the model identifier.
func (s *Service) ModelID() string {
	return s.provider.ModelID()
}

// Dimensions returns the embedding dimensionality.
func (s *Service) Dimensions() int {
	return s.provider.Dimensions()
}

// CacheStats returns cache statistics if caching is enabled.
func (s *Service) CacheStats() (total int, valid int, err error) {
	if s.cache == nil {
		return 0, 0, nil
	}
	return s.cache.Stats()
}

// InvalidateCache invalidates stale cache entries.
func (s *Service) InvalidateCache() error {
	if s.cache == nil {
		return nil
	}
	return s.cache.Invalidate()
}

// ClearCache removes all cache entries.
func (s *Service) ClearCache() error {
	if s.cache == nil {
		return nil
	}
	return s.cache.Clear()
}
