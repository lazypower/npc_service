package phase4

import (
	"npc_service/internal/lorectl/phase3"
)

// ResolvedEntity represents an entity after cross-chunk/cross-document resolution
type ResolvedEntity struct {
	EntityID             string    `json:"entity_id"`
	CanonicalName        string    `json:"canonical_name"`
	DisplayName          string    `json:"display_name"`
	Type                 string    `json:"type"`
	Aliases              []string  `json:"aliases,omitempty"`
	MergedFrom           []string  `json:"merged_from,omitempty"`
	TotalMentions        int       `json:"total_mentions"`
	Documents            []string  `json:"documents,omitempty"`
	Embedding            []float32 `json:"embedding,omitempty"`
	EmbeddingFingerprint string    `json:"embedding_fingerprint,omitempty"`
}

// ResolutionStats tracks statistics from the resolution process
type ResolutionStats struct {
	InputEntities   int `json:"input_entities"`
	OutputEntities  int `json:"output_entities"`
	ClustersMerged  int `json:"clusters_merged"`
	Singletons      int `json:"singletons"`
	EmbeddingsUsed  int `json:"embeddings_used,omitempty"`
	CacheHits       int `json:"cache_hits,omitempty"`
}

// ResolvedEntitiesOutput represents the Phase 4 output file
type ResolvedEntitiesOutput struct {
	SchemaVersion   string            `json:"schema_version"`
	ResolutionRunID string            `json:"resolution_run_id"`
	Entities        []ResolvedEntity  `json:"entities"`
	Stats           ResolutionStats   `json:"resolution_stats"`
}

// Config holds Phase 4 configuration options
type Config struct {
	// String similarity threshold for within-document resolution
	WithinDocThreshold float64

	// Embedding similarity threshold for cross-document resolution
	CrossDocThreshold float64

	// Whether to use embeddings for resolution
	UseEmbeddings bool

	// Number of context snippets to include in embedding input
	EmbeddingContextSnippets int

	// Minimum mentions required to consider for cross-doc resolution
	MinMentionsForCrossDoc int
}

// DefaultConfig returns sensible defaults for Phase 4
func DefaultConfig() Config {
	return Config{
		WithinDocThreshold:       0.85,
		CrossDocThreshold:        0.88,
		UseEmbeddings:            true,
		EmbeddingContextSnippets: 3,
		MinMentionsForCrossDoc:   1,
	}
}

// EntityCluster represents a group of entities that have been resolved to the same identity
type EntityCluster struct {
	ID       int
	Entities []phase3.Entity
}

// OutputError marks malformed Phase 4 outputs
type OutputError struct {
	Err error
}

func (e OutputError) Error() string {
	return e.Err.Error()
}

func (e OutputError) Unwrap() error {
	return e.Err
}
