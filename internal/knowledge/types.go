// Package knowledge provides lore entity loading and fact injection for NPCs.
//
// This package implements the router-side knowledge integration:
//   - Load loreengine entities from YAML files
//   - Index entities for fast lookup
//   - Extract entity mentions from conversation
//   - Filter facts based on NPC perspective/permissions
//   - Budget-aware fact selection for prompt injection
package knowledge

// Entity represents a loreengine entity loaded from YAML.
// This mirrors the loreengine export format but is optimized for runtime use.
type Entity struct {
	ID              string         `yaml:"id"`
	Name            string         `yaml:"name"`
	World           string         `yaml:"world"`
	Domain          string         `yaml:"domain"`
	Category        string         `yaml:"category"`
	Summary         EntitySummary  `yaml:"summary"`
	CanonicalFacts  []Fact         `yaml:"canonical_facts"`
	Relations       EntityRelations `yaml:"relations,omitempty"`
	GraphEntityID   string         `yaml:"_graph_entity_id"`
	SourceDocuments []string       `yaml:"_source_documents,omitempty"`
	Tags            []string       `yaml:"tags,omitempty"`
}

// EntitySummary provides quick descriptions.
type EntitySummary struct {
	OneLiner  string `yaml:"one_liner"`
	Paragraph string `yaml:"paragraph,omitempty"`
}

// Fact represents a single canonical fact about an entity.
type Fact struct {
	ID           string `yaml:"id"`
	Text         string `yaml:"text"`
	Tier         string `yaml:"_tier,omitempty"`
	GraphClaimID string `yaml:"_graph_claim_id"`

	// Runtime fields (not persisted)
	EntityID   string `yaml:"-"` // Backref to parent entity
	TokenCount int    `yaml:"-"` // Cached token count
}

// EntityRelations groups related entities.
type EntityRelations struct {
	Related []RelatedEntity `yaml:"related,omitempty"`
}

// RelatedEntity represents a relation to another entity.
type RelatedEntity struct {
	Type          string `yaml:"type"`
	ID            string `yaml:"id"`
	Relation      string `yaml:"relation"`
	GraphEntityID string `yaml:"_graph_entity_id,omitempty"`
}

// KnowledgeTier represents knowledge access levels.
type KnowledgeTier string

const (
	TierPublic    KnowledgeTier = "public"
	TierRumors    KnowledgeTier = "rumors"
	TierInsider   KnowledgeTier = "insider"
	TierSecret    KnowledgeTier = "secret"
	TierForbidden KnowledgeTier = "forbidden"
)

// TierLevel returns the numeric level for a tier (higher = more restricted).
func TierLevel(tier KnowledgeTier) int {
	switch tier {
	case TierPublic:
		return 0
	case TierRumors:
		return 1
	case TierInsider:
		return 2
	case TierSecret:
		return 3
	case TierForbidden:
		return 4
	default:
		return 0 // Unknown defaults to public
	}
}

// CanAccess returns true if the accessor tier can see facts at the target tier.
func CanAccess(accessorTier, factTier KnowledgeTier) bool {
	return TierLevel(accessorTier) >= TierLevel(factTier)
}

// SelectedFact represents a fact selected for injection with metadata.
type SelectedFact struct {
	Fact
	EntityName string // Display name of parent entity
	Score      float64 // Relevance score (for future semantic search)
}

// StoreConfig configures the knowledge store.
type StoreConfig struct {
	// EntitiesDir is the directory containing entity YAML files
	EntitiesDir string

	// DefaultTier is the default knowledge tier for NPCs without explicit config
	DefaultTier KnowledgeTier

	// FactTokenBudget is the max tokens for injected facts
	FactTokenBudget int
}

// DefaultStoreConfig returns sensible defaults.
func DefaultStoreConfig() StoreConfig {
	return StoreConfig{
		EntitiesDir:     "data/entities",
		DefaultTier:     TierPublic,
		FactTokenBudget: 500,
	}
}
