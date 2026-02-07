package knowledge

import (
	"strings"
)

// NPCKnowledgeConfig defines what an NPC knows (from persona frontmatter).
// KAC v1.1 compliant.
type NPCKnowledgeConfig struct {
	// DefaultLevel governs fallback visibility (KAC v1.1)
	DefaultLevel KnowledgeTier `yaml:"default_level,omitempty" json:"default_level,omitempty"`

	// Worldview defines scope of graph knowledge (KAC v1.1)
	// MVP: only 'blind' has behavior; others are no-op until temporal metadata exists
	Worldview Worldview `yaml:"worldview,omitempty" json:"worldview,omitempty"`

	// Entities are per-entity knowledge permissions (KAC v1.1)
	Entities []NPCEntityAccess `yaml:"entities,omitempty" json:"entities,omitempty"`

	// Rules are higher-order factual gating rules (KAC v1.1)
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

// NPCEntityAccess defines access to a specific entity (KAC v1.1).
type NPCEntityAccess struct {
	// EntityID is the lore entity this knowledge refers to (required)
	EntityID string `yaml:"entity_id" json:"entity_id"`

	// Level is the tier ceiling: public/private/insider/secret/forbidden
	Level KnowledgeTier `yaml:"level" json:"level"`

	// AllowedFacts whitelists specific fact IDs (forces visibility)
	AllowedFacts []string `yaml:"allowed_facts,omitempty" json:"allowed_facts,omitempty"`

	// Deny blacklists specific fact IDs (KAC v1.1 naming)
	Deny []string `yaml:"deny,omitempty" json:"deny,omitempty"`

	// ForbiddenFacts is legacy alias for Deny (deprecated)
	ForbiddenFacts []string `yaml:"forbidden_facts,omitempty" json:"forbidden_facts,omitempty"`
}

// GetDenyList returns the combined deny list (Deny + legacy ForbiddenFacts).
func (a *NPCEntityAccess) GetDenyList() []string {
	if len(a.ForbiddenFacts) == 0 {
		return a.Deny
	}
	if len(a.Deny) == 0 {
		return a.ForbiddenFacts
	}
	// Merge both lists
	combined := make([]string, 0, len(a.Deny)+len(a.ForbiddenFacts))
	combined = append(combined, a.Deny...)
	combined = append(combined, a.ForbiddenFacts...)
	return combined
}

// NPCKnowledgeRule defines pattern-based factual gating (KAC v1.1).
type NPCKnowledgeRule struct {
	// MatchWorld filters by worlds/domains
	MatchWorld []string `yaml:"match_world,omitempty" json:"match_world,omitempty"`

	// MatchTags filters by NPC or entity tags
	MatchTags []string `yaml:"match_tags,omitempty" json:"match_tags,omitempty"`

	// Allow explicitly permits fact categories, tags, or IDs (priority 2)
	Allow []string `yaml:"allow,omitempty" json:"allow,omitempty"`

	// Deny explicitly forbids fact categories, tags, or IDs (priority 6)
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

// IsFactAllowed checks if a fact is accessible following KAC v1.1 priority order:
//  1. Manual NPC facts (N/A - not in graph)
//  2. Rule allow → forces visibility
//  3. Entity-level allows → forces visibility (if specified, acts as whitelist)
//  4. Worldview → can block (only 'blind' in MVP)
//  5. Entity-level deny → blocks fact
//  6. Rule deny → blocks fact
//  7. default_level / entity level → tier ceiling
//  8. final fallback = hidden
func (f *Filter) IsFactAllowed(entity *Entity, fact *Fact) bool {
	access := f.GetEntityAccess(entity.ID)
	if access == nil {
		access = f.GetEntityAccess(entity.GraphEntityID)
	}

	// Priority 2: Rule allow - forces visibility
	if f.isFactInRuleAllow(entity, fact) {
		return true
	}

	// Priority 3: Entity-level allows - forces visibility
	// If allowed_facts is specified, it acts as a whitelist
	if access != nil && len(access.AllowedFacts) > 0 {
		for _, a := range access.AllowedFacts {
			if fact.ID == a {
				return true // Explicitly allowed, skip all other checks
			}
		}
		// Whitelist specified but fact not in it - deny
		return false
	}

	// Priority 4: Worldview - can block
	// MVP: only 'blind' blocks; others are no-op until temporal metadata exists
	if f.npcConfig.Worldview == WorldviewBlind {
		// Blind worldview blocks unless entity is explicitly listed
		if access == nil {
			return false
		}
		// Entity is listed, continue to other checks
	}

	// Priority 5: Entity-level deny - blocks fact
	if access != nil {
		for _, denied := range access.GetDenyList() {
			if fact.ID == denied {
				return false
			}
		}
	}

	// Priority 6: Rule deny - blocks fact
	if f.isFactInRuleDeny(entity, fact) {
		return false
	}

	// Priority 7: Tier ceiling (default_level or entity level)
	accessLevel := f.GetAccessLevel(entity)
	factTier := NormalizeTier(KnowledgeTier(fact.Tier))
	if factTier == "" {
		factTier = TierPublic
	}
	if !CanAccess(accessLevel, factTier) {
		return false
	}

	// Priority 8: Default = visible
	return true
}

// isFactInRuleAllow checks if any rule explicitly allows this fact.
func (f *Filter) isFactInRuleAllow(entity *Entity, fact *Fact) bool {
	for _, rule := range f.npcConfig.Rules {
		if !f.ruleMatchesEntity(rule, entity) {
			continue
		}
		for _, a := range rule.Allow {
			if fact.ID == a || strings.EqualFold(fact.Tier, a) {
				return true
			}
		}
	}
	return false
}

// isFactInRuleDeny checks if any rule explicitly denies this fact.
func (f *Filter) isFactInRuleDeny(entity *Entity, fact *Fact) bool {
	for _, rule := range f.npcConfig.Rules {
		if !f.ruleMatchesEntity(rule, entity) {
			continue
		}
		for _, d := range rule.Deny {
			if fact.ID == d || strings.EqualFold(fact.Tier, d) {
				return true
			}
			// Check if deny matches entity category
			if strings.EqualFold(entity.Category, d) {
				return true
			}
		}
	}
	return false
}

// ruleMatchesEntity checks if a rule's match criteria apply to an entity.
func (f *Filter) ruleMatchesEntity(rule NPCKnowledgeRule, entity *Entity) bool {
	// Check world match
	worldMatches := len(rule.MatchWorld) == 0
	for _, w := range rule.MatchWorld {
		if strings.EqualFold(w, entity.World) || strings.EqualFold(w, entity.Domain) {
			worldMatches = true
			break
		}
	}
	if !worldMatches {
		return false
	}

	// Check tag match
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

	return tagMatches
}

// FilterFacts returns facts from an entity that the NPC can access.
// Implements KAC v1.1 priority order via IsFactAllowed.
func (f *Filter) FilterFacts(entity *Entity) []Fact {
	// Check if entity is accessible at all
	// For 'forbidden' default_level, entity must be explicitly listed
	if f.npcConfig.DefaultLevel == TierForbidden {
		access := f.GetEntityAccess(entity.ID)
		if access == nil {
			access = f.GetEntityAccess(entity.GraphEntityID)
		}
		if access == nil {
			return nil // Not explicitly listed, NPC knows nothing about this entity
		}
	}

	var accessible []Fact
	for i := range entity.CanonicalFacts {
		fact := &entity.CanonicalFacts[i]

		// IsFactAllowed implements full KAC v1.1 priority chain
		if f.IsFactAllowed(entity, fact) {
			accessible = append(accessible, *fact)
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
