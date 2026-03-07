package phase4

import (
	"context"
	"sort"
	"strings"

	"npc_service/internal/lorectl/embedding"
	"npc_service/internal/lorectl/phase3"
)

// Resolver handles entity resolution using similarity metrics
type Resolver struct {
	cfg              Config
	embeddingService *embedding.Service
}

// NewResolver creates a new entity resolver
func NewResolver(cfg Config, embeddingService *embedding.Service) *Resolver {
	return &Resolver{
		cfg:              cfg,
		embeddingService: embeddingService,
	}
}

// ResolveEntities performs entity resolution on a list of entities
func (r *Resolver) ResolveEntities(ctx context.Context, entities []phase3.Entity) ([]ResolvedEntity, ResolutionStats, error) {
	if len(entities) == 0 {
		return nil, ResolutionStats{}, nil
	}

	stats := ResolutionStats{
		InputEntities: len(entities),
	}

	// Step 1: Resolve within-document using string similarity
	uf := r.clusterByStringSimilarity(entities)

	// Step 2: If embeddings enabled, refine with embedding similarity
	var embeddings [][]float32
	if r.cfg.UseEmbeddings && r.embeddingService != nil {
		var err error
		embeddings, err = r.computeEntityEmbeddings(ctx, entities)
		if err != nil {
			// Log warning but continue without embeddings
			embeddings = nil
		} else {
			stats.EmbeddingsUsed = len(embeddings)
			r.refineWithEmbeddings(entities, embeddings, uf)
		}
	}

	// Step 3: Build resolved entities from clusters
	clusters := uf.GetClusters()
	resolved := make([]ResolvedEntity, 0, len(clusters))

	for _, clusterIndices := range clusters {
		clusterEntities := make([]phase3.Entity, len(clusterIndices))
		for i, idx := range clusterIndices {
			clusterEntities[i] = entities[idx]
		}

		// Select canonical representative
		re := r.mergeCluster(clusterEntities, embeddings, clusterIndices)
		resolved = append(resolved, re)

		if len(clusterIndices) > 1 {
			stats.ClustersMerged++
		} else {
			stats.Singletons++
		}
	}

	// Sort by canonical name for deterministic output
	sort.Slice(resolved, func(i, j int) bool {
		return resolved[i].CanonicalName < resolved[j].CanonicalName
	})

	stats.OutputEntities = len(resolved)
	return resolved, stats, nil
}

// clusterByStringSimilarity clusters entities using token/trigram Jaccard
func (r *Resolver) clusterByStringSimilarity(entities []phase3.Entity) *UnionFind {
	n := len(entities)

	similarityFunc := func(i, j int) float64 {
		nameA := entities[i].CanonicalName
		nameB := entities[j].CanonicalName

		// Use combined similarity (60% token, 40% trigram)
		return CombinedSimilarity(nameA, nameB, 0.6)
	}

	return ClusterEntitiesBySimilarity(n, similarityFunc, r.cfg.WithinDocThreshold)
}

// computeEntityEmbeddings generates embeddings for all entities
func (r *Resolver) computeEntityEmbeddings(ctx context.Context, entities []phase3.Entity) ([][]float32, error) {
	// Build embedding input: canonical name + context snippets
	texts := make([]string, len(entities))
	for i, e := range entities {
		texts[i] = r.buildEmbeddingInput(e)
	}

	return r.embeddingService.EmbedBatch(ctx, texts)
}

// buildEmbeddingInput creates the text to embed for an entity
func (r *Resolver) buildEmbeddingInput(e phase3.Entity) string {
	var parts []string
	parts = append(parts, e.DisplayName)

	// Add context snippets up to configured limit
	snippetCount := r.cfg.EmbeddingContextSnippets
	if snippetCount > len(e.ContextSnippets) {
		snippetCount = len(e.ContextSnippets)
	}
	for i := 0; i < snippetCount; i++ {
		parts = append(parts, e.ContextSnippets[i])
	}

	return strings.Join(parts, " ")
}

// refineWithEmbeddings further clusters entities using embedding similarity
func (r *Resolver) refineWithEmbeddings(entities []phase3.Entity, embeddings [][]float32, uf *UnionFind) {
	if len(embeddings) != len(entities) {
		return
	}

	n := len(entities)
	for i := 0; i < n; i++ {
		for j := i + 1; j < n; j++ {
			// Skip if already in same cluster
			if uf.Connected(i, j) {
				continue
			}

			// Check embedding similarity
			sim := embedding.CosineSimilarity(embeddings[i], embeddings[j])
			if float64(sim) >= r.cfg.CrossDocThreshold {
				uf.Union(i, j)
			}
		}
	}
}

// mergeCluster creates a ResolvedEntity from a cluster of entities
func (r *Resolver) mergeCluster(cluster []phase3.Entity, embeddings [][]float32, indices []int) ResolvedEntity {
	if len(cluster) == 0 {
		return ResolvedEntity{}
	}

	// Select the entity with most mentions as canonical
	canonical := cluster[0]
	maxMentions := len(cluster[0].Mentions)
	canonicalIdx := 0

	for i, e := range cluster[1:] {
		if len(e.Mentions) > maxMentions {
			canonical = e
			maxMentions = len(e.Mentions)
			canonicalIdx = i + 1
		}
	}

	// Collect all aliases (unique display names)
	aliasSet := make(map[string]struct{})
	for _, e := range cluster {
		if e.DisplayName != canonical.DisplayName {
			aliasSet[e.DisplayName] = struct{}{}
		}
	}
	aliases := make([]string, 0, len(aliasSet))
	for alias := range aliasSet {
		aliases = append(aliases, alias)
	}
	sort.Strings(aliases)

	// Collect all merged entity IDs
	mergedFrom := make([]string, 0, len(cluster))
	for _, e := range cluster {
		if e.EntityID != canonical.EntityID {
			mergedFrom = append(mergedFrom, e.EntityID)
		}
	}
	sort.Strings(mergedFrom)

	// Count total mentions
	totalMentions := 0
	for _, e := range cluster {
		totalMentions += len(e.Mentions)
	}

	// Collect unique documents (from chunk IDs - extract doc prefix if available)
	// For now, we'll leave this empty as it requires document tracking
	var documents []string

	// Get embedding for canonical entity if available
	var emb []float32
	if embeddings != nil && canonicalIdx < len(indices) && indices[canonicalIdx] < len(embeddings) {
		emb = embeddings[indices[canonicalIdx]]
	}

	return ResolvedEntity{
		EntityID:      canonical.EntityID,
		CanonicalName: canonical.CanonicalName,
		DisplayName:   canonical.DisplayName,
		Type:          string(canonical.Type),
		Aliases:       aliases,
		MergedFrom:    mergedFrom,
		TotalMentions: totalMentions,
		Documents:     documents,
		Embedding:     emb,
	}
}

// ResolveWithoutEmbeddings performs resolution using only string similarity
func ResolveWithoutEmbeddings(entities []phase3.Entity, cfg Config) ([]ResolvedEntity, ResolutionStats) {
	resolver := NewResolver(cfg, nil)
	resolved, stats, _ := resolver.ResolveEntities(context.Background(), entities)
	return resolved, stats
}
