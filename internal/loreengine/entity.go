// Package loreengine provides canonical lore entity schema, validation, and normalization.
package loreengine

// Entity represents a lore entity with all metadata, facts, and relationships.
type Entity struct {
	ID       string `yaml:"id"`
	Name     string `yaml:"name"`
	World    string `yaml:"world"`
	Domain   string `yaml:"domain"`
	Category string `yaml:"category"`

	Summary SummarySection `yaml:"summary"`

	Facts     []CanonicalFact      `yaml:"canonical_facts,omitempty"`
	Conflicts []ConflictingAccount `yaml:"unreliable_or_conflicting_accounts,omitempty"`
	Timeline  *TimelineSection     `yaml:"timeline,omitempty"`

	Relations    *RelationsSection              `yaml:"relations,omitempty"`
	Perspectives map[string]PerspectiveOverride `yaml:"perspective_overrides,omitempty"`

	Tags  []string      `yaml:"tags,omitempty"`
	Notes *NotesSection `yaml:"notes,omitempty"`
}

// SummarySection contains the one-liner and paragraph summary.
type SummarySection struct {
	OneLiner  string `yaml:"one_liner"`
	Paragraph string `yaml:"paragraph"`
}

// CanonicalFact represents a single fact with an ID and text.
type CanonicalFact struct {
	ID   string `yaml:"id"`
	Text string `yaml:"text"`
}

// ConflictingAccount represents an unreliable or conflicting source with a claim.
type ConflictingAccount struct {
	Source      string           `yaml:"source"`
	Claim       string           `yaml:"claim"`
	Reliability ReliabilityLevel `yaml:"reliability"`
}

// ReliabilityLevel represents the reliability of a conflicting account.
type ReliabilityLevel string

const (
	ReliabilityNone   ReliabilityLevel = "none"
	ReliabilityLow    ReliabilityLevel = "low"
	ReliabilityMedium ReliabilityLevel = "medium"
	ReliabilityHigh   ReliabilityLevel = "high"
)

// TimelineSection contains timeline information for an entity.
type TimelineSection struct {
	Created       string         `yaml:"created,omitempty"`
	FirstRecorded string         `yaml:"first_recorded,omitempty"`
	KeyEpochs     []TimelineItem `yaml:"key_epochs,omitempty"`
}

// TimelineItem represents a single timeline event.
type TimelineItem struct {
	Epoch       string `yaml:"epoch"`
	Description string `yaml:"description"`
}

// RelationsSection contains all relationships to other entities.
type RelationsSection struct {
	Parents  []string       `yaml:"parents,omitempty"`
	Children []string       `yaml:"children,omitempty"`
	Related  []RelationLink `yaml:"related,omitempty"`
}

// RelationLink represents a typed relationship to another entity.
type RelationLink struct {
	Type     string `yaml:"type"`
	ID       string `yaml:"id"`
	Relation string `yaml:"relation"`
}

// PerspectiveOverride represents how an NPC views this entity.
type PerspectiveOverride struct {
	KnowledgeLevel    KnowledgeLevel `yaml:"knowledge_level"`
	EmotionalColoring string         `yaml:"emotional_coloring,omitempty"`
	Taboos            []string       `yaml:"taboos,omitempty"`
	AllowedTruths     []string       `yaml:"allowed_truths,omitempty"`
	ForbiddenTruths   []string       `yaml:"forbidden_truths,omitempty"`
	MemoryFragments   []string       `yaml:"memory_fragments,omitempty"`
}

// KnowledgeLevel represents how much an NPC knows about an entity.
type KnowledgeLevel string

const (
	KnowledgeNone    KnowledgeLevel = "none"
	KnowledgePartial KnowledgeLevel = "partial"
	KnowledgeFull    KnowledgeLevel = "full"
)

// NotesSection contains GM-only notes.
type NotesSection struct {
	GMOnly string `yaml:"gm_only"`
}
