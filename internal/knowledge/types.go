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
	ID              string          `yaml:"id"`
	Name            string          `yaml:"name"`
	World           string          `yaml:"world"`
	Domain          string          `yaml:"domain"`
	Category        string          `yaml:"category"`
	Summary         EntitySummary   `yaml:"summary"`
	CanonicalFacts  []Fact          `yaml:"canonical_facts"`
	Relations       EntityRelations `yaml:"relations,omitempty"`
	GraphEntityID   string          `yaml:"_graph_entity_id"`
	SourceDocuments []string        `yaml:"_source_documents,omitempty"`
	Tags            []string        `yaml:"tags,omitempty"`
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

// KnowledgeTier represents knowledge access levels (KAC v1.1).
// Hierarchy: public < private < insider < secret < forbidden
type KnowledgeTier string

const (
	TierPublic    KnowledgeTier = "public"
	TierPrivate   KnowledgeTier = "private"
	TierInsider   KnowledgeTier = "insider"
	TierSecret    KnowledgeTier = "secret"
	TierForbidden KnowledgeTier = "forbidden"

	// Legacy alias (mapped to private)
	TierRumors KnowledgeTier = "rumors" // Legacy: maps to private
)

// NormalizeTier converts legacy tier values to KAC v1.1 equivalents.
func NormalizeTier(tier KnowledgeTier) KnowledgeTier {
	switch tier {
	case TierRumors:
		return TierPrivate
	case TierPublic, TierPrivate, TierInsider, TierSecret, TierForbidden:
		return tier
	default:
		return TierPublic // Unknown defaults to public
	}
}

// ValidateTier checks if a tier value is valid (including legacy values).
func ValidateTier(tier KnowledgeTier) bool {
	switch tier {
	case TierPublic, TierPrivate, TierInsider, TierSecret, TierForbidden,
		TierRumors: // Accept legacy alias
		return true
	default:
		return false
	}
}

// TierLevel returns the numeric level for a tier (higher = more restricted).
// Hierarchy: public(0) < private(1) < insider(2) < secret(3) < forbidden(4)
func TierLevel(tier KnowledgeTier) int {
	// Normalize first to handle legacy values
	normalized := NormalizeTier(tier)
	switch normalized {
	case TierPublic:
		return 0
	case TierPrivate:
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

// Worldview defines the scope of graph knowledge available (KAC v1.1).
// MVP behavior: worldview is a no-op filter except for 'blind', until
// temporal/structural metadata exists in the graph.
type Worldview string

const (
	WorldviewModern   Worldview = "modern"   // Default: sees entire graph
	WorldviewAncient  Worldview = "ancient"  // Historical/pre-modern facts only (when metadata exists)
	WorldviewTimeless Worldview = "timeless" // Structural, non-event-based facts (when metadata exists)
	WorldviewLocal    Worldview = "local"    // Facts tied to NPC's own entities/region
	WorldviewBlind    Worldview = "blind"    // No graph facts unless explicitly added

	// Legacy aliases (mapped to KAC v1.1 equivalents)
	WorldviewPreModern  Worldview = "pre-modern" // Legacy: maps to ancient
	WorldviewIsolated   Worldview = "isolated"   // Legacy: maps to local
	WorldviewOmniscient Worldview = "omniscient" // Legacy: maps to modern
)

// ValidateWorldview checks if a worldview value is valid.
func ValidateWorldview(wv Worldview) bool {
	switch wv {
	case WorldviewModern, WorldviewAncient, WorldviewTimeless, WorldviewLocal, WorldviewBlind,
		WorldviewPreModern, WorldviewIsolated, WorldviewOmniscient, // Legacy aliases
		"":
		return true
	default:
		return false
	}
}

// NormalizeWorldview returns the worldview with default handling and legacy mapping.
func NormalizeWorldview(wv Worldview) Worldview {
	switch wv {
	case "":
		return WorldviewModern
	case WorldviewPreModern:
		return WorldviewAncient
	case WorldviewIsolated:
		return WorldviewLocal
	case WorldviewOmniscient:
		return WorldviewModern
	default:
		return wv
	}
}

// SelectedFact represents a fact selected for injection with metadata.
type SelectedFact struct {
	Fact
	EntityName string  // Display name of parent entity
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

	// EmbeddingIndexPath is the path to embeddings.idx for semantic search (optional)
	EmbeddingIndexPath string

	// EmbeddingProvider is the embedding provider for query embedding ("ollama" or "openai")
	EmbeddingProvider string

	// EmbeddingModelID is the embedding model identifier
	EmbeddingModelID string

	// EmbeddingBaseURL is the embedding provider base URL
	EmbeddingBaseURL string

	// EmbeddingAPIKey is the embedding provider API key (optional for ollama)
	EmbeddingAPIKey string

	// EmbeddingDimensions is the embedding vector dimensionality
	EmbeddingDimensions int

	// EnableResolutionMemory enables LCRM (Light Conversational Resolution Memory)
	EnableResolutionMemory bool

	// ResolutionMemoryBias is the score boost for facts from previously resolved entities
	// Default: 0.05 (small nudge, not a hard filter)
	ResolutionMemoryBias float64
}

// DefaultStoreConfig returns sensible defaults.
func DefaultStoreConfig() StoreConfig {
	return StoreConfig{
		EntitiesDir:            "data/entities",
		DefaultTier:            TierPublic,
		FactTokenBudget:        500,
		EmbeddingProvider:      "ollama",
		EmbeddingModelID:       "nomic-embed-text",
		EmbeddingBaseURL:       "http://localhost:11434",
		EmbeddingDimensions:    768,
		EnableResolutionMemory: false,
		ResolutionMemoryBias:   0.05,
	}
}

// ResolutionMemory stores the entities resolved in the previous answer.
// Used by LCRM to provide weak ranking bias for underspecified follow-ups.
//
// Memory is updated only after successful fact selection:
//   - Set to entity IDs that contributed facts
//   - Cleared when zero or multiple entities are resolved
//
// Memory is applied only when exactly one entity was previously resolved.
type ResolutionMemory struct {
	// LastResolvedEntities contains entity IDs from the previous answer.
	// Empty slice means no memory (fresh context or ambiguous).
	LastResolvedEntities []string
}

// Clear resets the resolution memory.
func (m *ResolutionMemory) Clear() {
	m.LastResolvedEntities = nil
}

// Set updates the memory with the given entity IDs.
func (m *ResolutionMemory) Set(entityIDs []string) {
	m.LastResolvedEntities = entityIDs
}

// IsEligible returns true if memory can be applied (exactly one entity).
func (m *ResolutionMemory) IsEligible() bool {
	return len(m.LastResolvedEntities) == 1
}

// GetSingleEntity returns the single remembered entity ID, or empty string if ineligible.
func (m *ResolutionMemory) GetSingleEntity() string {
	if m.IsEligible() {
		return m.LastResolvedEntities[0]
	}
	return ""
}
