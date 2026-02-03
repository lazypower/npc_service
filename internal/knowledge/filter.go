package knowledge

import (
	"strings"
)

// NPCKnowledgeConfig defines what an NPC knows (from persona frontmatter).
// Fields marked "v0.2+" are parsed but not yet used in v0.1.
type NPCKnowledgeConfig struct {
	// DefaultLevel is the default knowledge tier for this NPC
	DefaultLevel KnowledgeTier `yaml:"default_level,omitempty"`

	// Entities are explicit entity access overrides
	Entities []NPCEntityAccess `yaml:"entities,omitempty"`

	// Rules are pattern-based access rules
	Rules []NPCKnowledgeRule `yaml:"rules,omitempty"`

	// v0.2+: Taboos are topics the NPC refuses to discuss
	Taboos []string `yaml:"taboos,omitempty"`

	// v0.2+: EmotionalColoring affects how the NPC presents facts
	EmotionalColoring map[string]string `yaml:"emotional_coloring,omitempty"`
}

// NPCEntityAccess defines access to a specific entity.
type NPCEntityAccess struct {
	EntityID string        `yaml:"entity_id"`
	Level    KnowledgeTier `yaml:"level"`

	// v0.2+: AllowedFacts restricts to specific fact IDs (whitelist)
	AllowedFacts []string `yaml:"allowed_facts,omitempty"`

	// v0.2+: ForbiddenFacts excludes specific fact IDs (blacklist)
	ForbiddenFacts []string `yaml:"forbidden_facts,omitempty"`
}

// NPCKnowledgeRule defines pattern-based access.
type NPCKnowledgeRule struct {
	MatchCategory string        `yaml:"match_category,omitempty"`
	MatchDomain   string        `yaml:"match_domain,omitempty"`
	MatchWorld    string        `yaml:"match_world,omitempty"`    // v0.2+
	MatchTags     []string      `yaml:"match_tags,omitempty"`     // v0.2+: any tag match
	Level         KnowledgeTier `yaml:"level"`
}

// Filter applies NPC knowledge permissions to select accessible facts.
type Filter struct {
	npcConfig  *NPCKnowledgeConfig
	defaultTier KnowledgeTier
}

// NewFilter creates a filter for an NPC's knowledge access.
func NewFilter(npcConfig *NPCKnowledgeConfig, defaultTier KnowledgeTier) *Filter {
	if npcConfig == nil {
		npcConfig = &NPCKnowledgeConfig{}
	}
	if npcConfig.DefaultLevel == "" {
		npcConfig.DefaultLevel = defaultTier
	}
	return &Filter{
		npcConfig:   npcConfig,
		defaultTier: defaultTier,
	}
}

// GetAccessLevel returns the access level for an entity.
func (f *Filter) GetAccessLevel(entity *Entity) KnowledgeTier {
	// Check explicit entity access first
	for _, access := range f.npcConfig.Entities {
		if access.EntityID == entity.ID || access.EntityID == entity.GraphEntityID {
			return access.Level
		}
	}

	// Check rules
	for _, rule := range f.npcConfig.Rules {
		if rule.MatchCategory != "" && strings.EqualFold(rule.MatchCategory, entity.Category) {
			return rule.Level
		}
		if rule.MatchDomain != "" && strings.EqualFold(rule.MatchDomain, entity.Domain) {
			return rule.Level
		}
	}

	// Return NPC default
	return f.npcConfig.DefaultLevel
}

// FilterFacts returns facts from an entity that the NPC can access.
func (f *Filter) FilterFacts(entity *Entity) []Fact {
	accessLevel := f.GetAccessLevel(entity)

	var accessible []Fact
	for _, fact := range entity.CanonicalFacts {
		factTier := KnowledgeTier(fact.Tier)
		if factTier == "" {
			factTier = TierPublic // Default to public if no tier specified
		}

		// NPC can see facts at or below their access level
		if CanAccess(accessLevel, factTier) {
			accessible = append(accessible, fact)
		}
	}

	return accessible
}

// FilterEntitiesAndFacts filters multiple entities and returns accessible facts.
func (f *Filter) FilterEntitiesAndFacts(entities []*Entity) []SelectedFact {
	var selected []SelectedFact

	for _, entity := range entities {
		facts := f.FilterFacts(entity)
		for _, fact := range facts {
			selected = append(selected, SelectedFact{
				Fact:       fact,
				EntityName: entity.Name,
				Score:      1.0, // v0.1: all matches are equal
			})
		}
	}

	return selected
}
