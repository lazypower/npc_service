// Package loreengine exports knowledge graph to loreengine entity format.
package loreengine

// Entity is the loreengine entity format for NPC knowledge.
type Entity struct {
	// ID is the human-readable slug (derived from canonical_name)
	ID string `yaml:"id"`

	// Name is the display name
	Name string `yaml:"name"`

	// World is the world this entity belongs to (from config)
	World string `yaml:"world"`

	// Domain categorizes the entity (factions, characters, geography, etc.)
	Domain string `yaml:"domain"`

	// Category is the entity type (person, group, location, etc.)
	Category string `yaml:"category"`

	// Summary provides quick descriptions
	Summary EntitySummary `yaml:"summary"`

	// CanonicalFacts are the facts associated with this entity
	CanonicalFacts []CanonicalFact `yaml:"canonical_facts"`

	// Relations to other entities
	Relations EntityRelations `yaml:"relations,omitempty"`

	// GraphEntityID is the opaque hash ID for graph joins
	GraphEntityID string `yaml:"_graph_entity_id"`

	// SourceDocuments tracks provenance
	SourceDocuments []string `yaml:"_source_documents,omitempty"`

	// Tags for categorization
	Tags []string `yaml:"tags,omitempty"`
}

// EntitySummary provides quick descriptions of the entity.
type EntitySummary struct {
	OneLiner  string `yaml:"one_liner"`
	Paragraph string `yaml:"paragraph,omitempty"`
}

// CanonicalFact represents a single fact about an entity.
type CanonicalFact struct {
	// ID is human-readable (entity-slug-index)
	ID string `yaml:"id"`

	// Text is the fact content
	Text string `yaml:"text"`

	// Tier is the knowledge tier (public, rumors, insider, secret)
	Tier string `yaml:"_tier,omitempty"`

	// GraphClaimID is the opaque hash for graph joins
	GraphClaimID string `yaml:"_graph_claim_id"`
}

// EntityRelations groups related entities.
type EntityRelations struct {
	Related []RelatedEntity `yaml:"related,omitempty"`
}

// RelatedEntity represents a relation to another entity.
type RelatedEntity struct {
	Type     string `yaml:"type"`
	ID       string `yaml:"id"`
	Relation string `yaml:"relation"`

	// GraphEntityID for graph joins
	GraphEntityID string `yaml:"_graph_entity_id,omitempty"`
}

// ExportConfig configures the loreengine export.
type ExportConfig struct {
	// OutputDir is the directory to write entity files
	OutputDir string

	// World is the default world value
	World string

	// IncludeOrphans includes entities with no claims
	IncludeOrphans bool

	// GenerateEmbeddingIndex enables generation of embeddings.idx
	GenerateEmbeddingIndex bool

	// EmbeddingModelVersion is an optional version string for the model (e.g., "v1.0")
	EmbeddingModelVersion string
}

// DefaultExportConfig returns default export configuration.
func DefaultExportConfig() ExportConfig {
	return ExportConfig{
		OutputDir:      "data/entities",
		World:          "default",
		IncludeOrphans: false,
	}
}

// ExportStats tracks export statistics.
type ExportStats struct {
	EntitiesExported    int
	FactsExported       int
	RelationsExported   int
	EntitiesSkipped     int
	EmbeddingsGenerated int
	Errors              []string
}
