// Package phase5 implements knowledge graph construction.
//
// Phase 5 assembles the final knowledge graph from:
// - Resolved entities (Phase 4)
// - Claims (Phase 1)
// - Relations (Phase 2)
//
// The output is a queryable graph with entities as first-class nodes.
package phase5

import (
	"npc_service/internal/lorectl/graph"
	"npc_service/internal/lorectl/phase4"
)

const (
	// SchemaVersion for Phase 5 outputs
	SchemaVersion = "0.5.0"

	// GraphFilename is the output filename
	GraphFilename = "graph.json"
)

// KnowledgeGraph extends the base graph with entity nodes.
type KnowledgeGraph struct {
	*graph.Graph

	// SchemaVersion for the output format
	SchemaVersion string `json:"schema_version"`

	// GraphID is a unique identifier for this graph
	GraphID string `json:"graph_id"`

	// Provenance tracks how this graph was built
	Provenance GraphProvenance `json:"provenance"`

	// Entities indexed by entity_id
	Entities map[string]*EntityNode `json:"entities"`

	// EntityLinks connects claims to entities
	EntityLinks []EntityLink `json:"entity_links"`

	// EntityRelations are derived entity-to-entity relations
	EntityRelations []EntityRelation `json:"entity_relations,omitempty"`

	// ExtendedStats includes entity statistics
	ExtendedStats ExtendedGraphStats `json:"extended_stats"`
}

// EntityNode represents an entity in the knowledge graph.
type EntityNode struct {
	phase4.ResolvedEntity

	// ClaimRefs are claim IDs that reference this entity
	ClaimRefs []string `json:"claim_refs,omitempty"`

	// RelatedEntities are entity IDs connected via relations
	RelatedEntities []string `json:"related_entities,omitempty"`
}

// EntityLink connects a claim to an entity.
type EntityLink struct {
	ClaimID  string `json:"claim_id"`
	EntityID string `json:"entity_id"`
	Role     string `json:"role"` // "subject", "object", "mention"
}

// EntityRelation represents a derived relation between entities.
type EntityRelation struct {
	RelationID     string `json:"relation_id"`
	SourceEntityID string `json:"source_entity_id"`
	TargetEntityID string `json:"target_entity_id"`
	RelationType   string `json:"relation_type"`
	DerivedFrom    string `json:"derived_from"` // Claim relation ID
	Evidence       string `json:"evidence,omitempty"`
}

// GraphProvenance tracks the build history of the graph.
type GraphProvenance struct {
	RunID              string   `json:"run_id"`
	BuildTimestamp     string   `json:"build_timestamp"`
	DocumentsProcessed []string `json:"documents_processed"`
	LorectlVersion     string   `json:"lorectl_version"`
	Phase4RunID        string   `json:"phase4_run_id,omitempty"`
}

// ExtendedGraphStats includes entity statistics.
type ExtendedGraphStats struct {
	graph.GraphStats

	TotalEntities    int            `json:"total_entities"`
	TotalEntityLinks int            `json:"total_entity_links"`
	EntityTypes      map[string]int `json:"entity_types"`
	EntitiesWithRefs int            `json:"entities_with_refs"`
	OrphanEntities   int            `json:"orphan_entities"`
}

// Config configures Phase 5 graph construction.
type Config struct {
	// DeduplicationEnabled enables claim deduplication
	DeduplicationEnabled bool `json:"deduplication_enabled"`

	// ClaimSimilarityThreshold for deduplication
	ClaimSimilarityThreshold float64 `json:"claim_similarity_threshold"`

	// ConflictDetectionEnabled enables contradiction detection
	ConflictDetectionEnabled bool `json:"conflict_detection_enabled"`

	// IncludeOrphanClaims includes claims with no relations
	IncludeOrphanClaims bool `json:"include_orphan_claims"`

	// IncludeOrphanEntities includes entities with no claim references
	// DEPRECATED: Use EntityPruningEnabled instead
	IncludeOrphanEntities bool `json:"include_orphan_entities"`

	// EntityPruningEnabled removes entities that have no surviving facts or relations
	// This is the recommended setting for clean exports
	EntityPruningEnabled bool `json:"entity_pruning_enabled"`

	// AllowListedEntities are entity IDs that survive pruning regardless of facts
	// Use for world roots, faction roots, or other structural entities
	AllowListedEntities []string `json:"allow_listed_entities,omitempty"`

	// ExportFormats specifies which formats to export
	ExportFormats []string `json:"export_formats"`
}

// DefaultConfig returns the default Phase 5 configuration.
func DefaultConfig() Config {
	return Config{
		DeduplicationEnabled:     true,
		ClaimSimilarityThreshold: 0.92,
		ConflictDetectionEnabled: true,
		IncludeOrphanClaims:      true,
		IncludeOrphanEntities:    false, // deprecated, use EntityPruningEnabled
		EntityPruningEnabled:     true,  // recommended: prune entities without facts
		AllowListedEntities:      nil,
		ExportFormats:            []string{"json", "summary", "mermaid", "dot"},
	}
}

// BuildStats contains statistics about the graph build process.
type BuildStats struct {
	InputClaims      int `json:"input_claims"`
	InputRelations   int `json:"input_relations"`
	InputEntities    int `json:"input_entities"`
	OutputClaims     int `json:"output_claims"`
	OutputRelations  int `json:"output_relations"`
	OutputEntities   int `json:"output_entities"`
	EntityLinksAdded int `json:"entity_links_added"`
	ClaimsMerged     int `json:"claims_merged"`
	ConflictsFound   int `json:"conflicts_found"`
	EntitiesPruned   int `json:"entities_pruned"` // entities removed due to no surviving facts
}

// GraphOutput is the file output structure for Phase 5.
type GraphOutput struct {
	SchemaVersion string          `json:"schema_version"`
	Graph         *KnowledgeGraph `json:"graph"`
	BuildStats    BuildStats      `json:"build_stats"`
}

// OutputError represents a Phase 5 output error.
type OutputError struct {
	Message string
}

func (e OutputError) Error() string {
	return e.Message
}
