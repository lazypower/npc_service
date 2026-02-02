package phase3

// EntityType represents the classification of an entity
type EntityType string

const (
	EntityTypePerson     EntityType = "person"
	EntityTypeGroup      EntityType = "group"
	EntityTypeLocation   EntityType = "location"
	EntityTypeItem       EntityType = "item"
	EntityTypeConcept    EntityType = "concept"
	EntityTypeEvent      EntityType = "event"
	EntityTypeCreature   EntityType = "creature"
	EntityTypeTimePeriod EntityType = "time_period"
)

// DefaultEntityTypes returns the standard entity type vocabulary
func DefaultEntityTypes() []EntityType {
	return []EntityType{
		EntityTypePerson,
		EntityTypeGroup,
		EntityTypeLocation,
		EntityTypeItem,
		EntityTypeConcept,
		EntityTypeEvent,
		EntityTypeCreature,
		EntityTypeTimePeriod,
	}
}

// IsValidEntityType checks if a string is a valid entity type
func IsValidEntityType(t string) bool {
	switch EntityType(t) {
	case EntityTypePerson, EntityTypeGroup, EntityTypeLocation,
		EntityTypeItem, EntityTypeConcept, EntityTypeEvent,
		EntityTypeCreature, EntityTypeTimePeriod:
		return true
	}
	return false
}

// MentionRole indicates how an entity was mentioned
type MentionRole string

const (
	MentionRoleSubject MentionRole = "subject"
	MentionRoleObject  MentionRole = "object"
	MentionRoleHint    MentionRole = "hint"
)

// EntityMention represents a single occurrence of an entity in the source
type EntityMention struct {
	ChunkID    string      `json:"chunk_id"`
	ClaimID    string      `json:"claim_id,omitempty"`
	RelationID string      `json:"relation_id,omitempty"`
	Role       MentionRole `json:"role"`
	RawText    string      `json:"raw_text"`
	Context    string      `json:"context,omitempty"`
}

// Entity represents a classified entity with all its mentions
type Entity struct {
	EntityID                 string          `json:"entity_id"`
	CanonicalName            string          `json:"canonical_name"`
	DisplayName              string          `json:"display_name"`
	Type                     EntityType      `json:"type"`
	Mentions                 []EntityMention `json:"mentions"`
	ContextSnippets          []string        `json:"context_snippets,omitempty"`
	ClassificationConfidence string          `json:"classification_confidence"` // high, medium, low
}

// EntitiesOutput represents the Phase 3 output file (entities.json)
type EntitiesOutput struct {
	SchemaVersion string   `json:"schema_version"`
	Document      string   `json:"document"`
	Entities      []Entity `json:"entities"`
}

// Config holds Phase 3 configuration options
type Config struct {
	EntityTypes     []EntityType // Allowed entity types
	DefaultType     EntityType   // Fallback type when uncertain
	BatchSize       int          // Entities per LLM call
	MaxContextLen   int          // Max chars per context snippet
	MaxSnippets     int          // Max context snippets per entity
	SkipClassify    bool         // Skip LLM classification (mark all as concept)
}

// DefaultConfig returns sensible defaults for Phase 3
func DefaultConfig() Config {
	return Config{
		EntityTypes:   DefaultEntityTypes(),
		DefaultType:   EntityTypeConcept,
		BatchSize:     50,
		MaxContextLen: 200,
		MaxSnippets:   5,
		SkipClassify:  false,
	}
}

// OutputError marks malformed Phase 3 outputs
type OutputError struct {
	Err error
}

func (e OutputError) Error() string {
	return e.Err.Error()
}

func (e OutputError) Unwrap() error {
	return e.Err
}
