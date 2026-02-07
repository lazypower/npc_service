package knowledge

import (
	"strings"
)

// NPCKnowledgeConfig defines what an NPC knows (from persona frontmatter).
// Schema v1 compliant.
type NPCKnowledgeConfig struct {
	// DefaultLevel governs fallback visibility (schema v1)
	DefaultLevel KnowledgeTier `yaml:"default_level,omitempty" json:"default_level,omitempty"`

	// Worldview defines temporal/cultural boundary (schema v1)
	Worldview Worldview `yaml:"worldview,omitempty" json:"worldview,omitempty"`

	// Entities are per-entity knowledge permissions (schema v1)
	Entities []NPCEntityAccess `yaml:"entities,omitempty" json:"entities,omitempty"`

	// Rules are higher-order factual gating rules (schema v1)
	Rules []NPCKnowledgeRule `yaml:"rules,omitempty" json:"rules,omitempty"`
}

// Normalize applies defaults and normalizes legacy values.
func (c *NPCKnowledgeConfig) Normalize() {
	c.DefaultLevel = NormalizeTier(c.DefaultLevel)
	if c.DefaultLevel == "" {
		c.DefaultLevel = TierPublic
	}
	c.Worldview = NormalizeWorldview(c.Worldview)
	for i := range c.Entities {
		c.Entities[i].Level = NormalizeTier(c.Entities[i].Level)
	}
}

// NPCEntityAccess defines access to a specific entity (schema v1).
type NPCEntityAccess struct {
	// EntityID is the lore entity this knowledge refers to (required)
	EntityID string `yaml:"entity_id" json:"entity_id"`

	// Level is the access level: public/private/insider/forbidden (required)
	Level KnowledgeTier `yaml:"level" json:"level"`

	// AllowedFacts whitelists specific fact keys this NPC may reference
	AllowedFacts []string `yaml:"allowed_facts,omitempty" json:"allowed_facts,omitempty"`

	// ForbiddenFacts blacklists specific fact keys this NPC must ignore
	ForbiddenFacts []string `yaml:"forbidden_facts,omitempty" json:"forbidden_facts,omitempty"`
}

// NPCKnowledgeRule defines pattern-based factual gating (schema v1).
type NPCKnowledgeRule struct {
	// MatchWorld filters by worlds/domains
	MatchWorld []string `yaml:"match_world,omitempty" json:"match_world,omitempty"`

	// MatchTags filters by NPC or entity tags
	MatchTags []string `yaml:"match_tags,omitempty" json:"match_tags,omitempty"`

	// Allow explicitly permits fact categories, tags, or IDs
	Allow []string `yaml:"allow,omitempty" json:"allow,omitempty"`

	// Deny explicitly forbids fact categories, tags, or IDs
	Deny []string `yaml:"deny,omitempty" json:"deny,omitempty"`
}

// LegacyNPCKnowledgeRule is the old rule format for backward compatibility.
type LegacyNPCKnowledgeRule struct {
	MatchCategory string        `yaml:"match_category,omitempty"`
	MatchDomain   string        `yaml:"match_domain,omitempty"`
	MatchWorld    string        `yaml:"match_world,omitempty"`
	MatchTags     []string      `yaml:"match_tags,omitempty"`
	Level         KnowledgeTier `yaml:"level,omitempty"`
}

// ToSchemaV1 converts a legacy rule to schema v1 format.
func (r *LegacyNPCKnowledgeRule) ToSchemaV1() NPCKnowledgeRule {
	rule := NPCKnowledgeRule{
		MatchTags: r.MatchTags,
	}

	// Convert single match_world string to list
	if r.MatchWorld != "" {
		rule.MatchWorld = []string{r.MatchWorld}
	}

	// Convert match_category/match_domain to MatchWorld for compatibility
	if r.MatchCategory != "" {
		rule.MatchWorld = append(rule.MatchWorld, r.MatchCategory)
	}
	if r.MatchDomain != "" {
		rule.MatchWorld = append(rule.MatchWorld, r.MatchDomain)
	}

	// Convert level to allow list (best effort)
	if r.Level != "" {
		// Legacy level-based rules become broad allow rules
		rule.Allow = []string{string(NormalizeTier(r.Level))}
	}

	return rule
}

// Filter applies NPC knowledge permissions to select accessible facts.
type Filter struct {
	npcConfig   *NPCKnowledgeConfig
	defaultTier KnowledgeTier
}

// NewFilter creates a filter for an NPC's knowledge access.
func NewFilter(npcConfig *NPCKnowledgeConfig, defaultTier KnowledgeTier) *Filter {
	if npcConfig == nil {
		npcConfig = &NPCKnowledgeConfig{}
	}
	// Normalize the config
	npcConfig.Normalize()
	if npcConfig.DefaultLevel == "" {
		npcConfig.DefaultLevel = NormalizeTier(defaultTier)
	}
	return &Filter{
		npcConfig:   npcConfig,
		defaultTier: NormalizeTier(defaultTier),
	}
}

// GetAccessLevel returns the access level for an entity.
func (f *Filter) GetAccessLevel(entity *Entity) KnowledgeTier {
	// Check explicit entity access first
	for _, access := range f.npcConfig.Entities {
		if access.EntityID == entity.ID || access.EntityID == entity.GraphEntityID {
			return NormalizeTier(access.Level)
		}
	}

	// Return NPC default level
	return NormalizeTier(f.npcConfig.DefaultLevel)
}

// GetEntityAccess returns the entity access config if explicitly defined.
func (f *Filter) GetEntityAccess(entityID string) *NPCEntityAccess {
	for i := range f.npcConfig.Entities {
		if f.npcConfig.Entities[i].EntityID == entityID {
			return &f.npcConfig.Entities[i]
		}
	}
	return nil
}

// IsFactAllowed checks if a fact passes the rule filters.
func (f *Filter) IsFactAllowed(entity *Entity, fact *Fact) bool {
	// Check entity-level whitelist/blacklist first
	access := f.GetEntityAccess(entity.ID)
	if access == nil {
		access = f.GetEntityAccess(entity.GraphEntityID)
	}

	if access != nil {
		// If forbidden_facts contains this fact, deny
		for _, forbidden := range access.ForbiddenFacts {
			if fact.ID == forbidden {
				return false
			}
		}
		// If allowed_facts is non-empty, fact must be in the list
		if len(access.AllowedFacts) > 0 {
			allowed := false
			for _, a := range access.AllowedFacts {
				if fact.ID == a {
					allowed = true
					break
				}
			}
			if !allowed {
				return false
			}
		}
	}

	// Check global rules
	for _, rule := range f.npcConfig.Rules {
		// Check if rule matches this entity's world
		worldMatches := len(rule.MatchWorld) == 0
		for _, w := range rule.MatchWorld {
			if strings.EqualFold(w, entity.World) || strings.EqualFold(w, entity.Domain) {
				worldMatches = true
				break
			}
		}

		// Check if rule matches entity tags
		tagMatches := len(rule.MatchTags) == 0
		for _, t := range rule.MatchTags {
			for _, et := range entity.Tags {
				if strings.EqualFold(t, et) {
					tagMatches = true
					break
				}
			}
			if tagMatches {
				break
			}
		}

		// If rule matches, apply allow/deny
		if worldMatches && tagMatches {
			// Check deny list
			for _, d := range rule.Deny {
				if fact.ID == d || strings.EqualFold(fact.Tier, d) {
					return false
				}
				// Check if deny matches fact's category (using entity category as proxy)
				if strings.EqualFold(entity.Category, d) {
					return false
				}
			}
			// Allow list acts as whitelist if non-empty
			if len(rule.Allow) > 0 {
				for _, a := range rule.Allow {
					if fact.ID == a || strings.EqualFold(fact.Tier, a) {
						return true
					}
				}
				// If allow list is specified but fact not in it, continue checking other rules
			}
		}
	}

	return true
}

// FilterFacts returns facts from an entity that the NPC can access.
func (f *Filter) FilterFacts(entity *Entity) []Fact {
	accessLevel := f.GetAccessLevel(entity)

	// Forbidden worldview: NPC knows nothing unless explicitly listed
	if f.npcConfig.Worldview == WorldviewBlind {
		return nil
	}

	// Check if entity is explicitly listed (required for forbidden default_level)
	if f.npcConfig.DefaultLevel == TierForbidden {
		access := f.GetEntityAccess(entity.ID)
		if access == nil {
			access = f.GetEntityAccess(entity.GraphEntityID)
		}
		if access == nil {
			return nil // Not explicitly listed, NPC knows nothing
		}
	}

	var accessible []Fact
	for i := range entity.CanonicalFacts {
		fact := &entity.CanonicalFacts[i]
		factTier := NormalizeTier(KnowledgeTier(fact.Tier))
		if factTier == "" {
			factTier = TierPublic
		}

		// Check tier access
		if !CanAccess(accessLevel, factTier) {
			continue
		}

		// Check rule-based allow/deny
		if !f.IsFactAllowed(entity, fact) {
			continue
		}

		accessible = append(accessible, *fact)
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
