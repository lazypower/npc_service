package phase5

import (
	"strings"

	"npc_service/internal/lorectl/models"
	"npc_service/internal/lorectl/phase4"
)

// EntityLinker links claims to resolved entities.
type EntityLinker struct {
	entities    []phase4.ResolvedEntity
	entityIndex map[string]*phase4.ResolvedEntity // canonical_name -> entity
	aliasIndex  map[string]*phase4.ResolvedEntity // alias -> entity
}

// NewEntityLinker creates a new entity linker.
func NewEntityLinker(entities []phase4.ResolvedEntity) *EntityLinker {
	linker := &EntityLinker{
		entities:    entities,
		entityIndex: make(map[string]*phase4.ResolvedEntity),
		aliasIndex:  make(map[string]*phase4.ResolvedEntity),
	}

	// Build indexes
	for i := range entities {
		e := &entities[i]
		normalized := normalizeForMatching(e.CanonicalName)
		linker.entityIndex[normalized] = e

		// Index aliases
		for _, alias := range e.Aliases {
			normalizedAlias := normalizeForMatching(alias)
			linker.aliasIndex[normalizedAlias] = e
		}

		// Also index display name
		normalizedDisplay := normalizeForMatching(e.DisplayName)
		if normalizedDisplay != normalized {
			linker.aliasIndex[normalizedDisplay] = e
		}
	}

	return linker
}

// LinkClaims creates entity links for a list of claims.
func (l *EntityLinker) LinkClaims(claims []models.Claim) []EntityLink {
	var links []EntityLink

	for _, claim := range claims {
		claimLinks := l.linkClaim(claim)
		links = append(links, claimLinks...)
	}

	return links
}

// linkClaim creates entity links for a single claim.
func (l *EntityLinker) linkClaim(claim models.Claim) []EntityLink {
	var links []EntityLink
	seen := make(map[string]bool)

	// Link from NounNameHint
	if claim.NounNameHint != "" {
		if entity := l.findEntity(claim.NounNameHint); entity != nil {
			if !seen[entity.EntityID] {
				links = append(links, EntityLink{
					ClaimID:  claim.ClaimID,
					EntityID: entity.EntityID,
					Role:     "subject",
				})
				seen[entity.EntityID] = true
			}
		}
	}

	// Scan claim text for entity mentions
	textMentions := l.findMentionsInText(claim.ClaimText)
	for _, entity := range textMentions {
		if !seen[entity.EntityID] {
			links = append(links, EntityLink{
				ClaimID:  claim.ClaimID,
				EntityID: entity.EntityID,
				Role:     "mention",
			})
			seen[entity.EntityID] = true
		}
	}

	return links
}

// LinkRelations creates entity links from relation subjects/objects.
func (l *EntityLinker) LinkRelations(relations []models.Relation) []EntityLink {
	var links []EntityLink
	seen := make(map[string]bool) // "claimID:entityID" -> seen

	for _, rel := range relations {
		// Link subject
		if rel.Subject != "" {
			if entity := l.findEntity(rel.Subject); entity != nil {
				key := rel.ClaimID + ":" + entity.EntityID
				if !seen[key] {
					links = append(links, EntityLink{
						ClaimID:  rel.ClaimID,
						EntityID: entity.EntityID,
						Role:     "subject",
					})
					seen[key] = true
				}
			}
		}

		// Link object
		if rel.Object != "" {
			if entity := l.findEntity(rel.Object); entity != nil {
				key := rel.ClaimID + ":" + entity.EntityID
				if !seen[key] {
					links = append(links, EntityLink{
						ClaimID:  rel.ClaimID,
						EntityID: entity.EntityID,
						Role:     "object",
					})
					seen[key] = true
				}
			}
		}
	}

	return links
}

// findEntity looks up an entity by name.
func (l *EntityLinker) findEntity(name string) *phase4.ResolvedEntity {
	normalized := normalizeForMatching(name)

	// Try canonical names first
	if e, ok := l.entityIndex[normalized]; ok {
		return e
	}

	// Try aliases
	if e, ok := l.aliasIndex[normalized]; ok {
		return e
	}

	// Try partial match (for multi-word names)
	for canonicalName, e := range l.entityIndex {
		if strings.Contains(normalized, canonicalName) || strings.Contains(canonicalName, normalized) {
			return e
		}
	}

	return nil
}

// findMentionsInText scans text for entity mentions.
func (l *EntityLinker) findMentionsInText(text string) []*phase4.ResolvedEntity {
	var found []*phase4.ResolvedEntity
	seen := make(map[string]bool)

	normalizedText := normalizeForMatching(text)

	// Check each entity
	for _, e := range l.entities {
		if seen[e.EntityID] {
			continue
		}

		// Check canonical name
		if strings.Contains(normalizedText, normalizeForMatching(e.CanonicalName)) {
			found = append(found, &e)
			seen[e.EntityID] = true
			continue
		}

		// Check display name
		if strings.Contains(normalizedText, normalizeForMatching(e.DisplayName)) {
			found = append(found, &e)
			seen[e.EntityID] = true
			continue
		}

		// Check aliases
		for _, alias := range e.Aliases {
			if strings.Contains(normalizedText, normalizeForMatching(alias)) {
				found = append(found, &e)
				seen[e.EntityID] = true
				break
			}
		}
	}

	return found
}

// DeriveEntityRelations creates entity-to-entity relations from claim relations.
func (l *EntityLinker) DeriveEntityRelations(relations []models.Relation, linkIndex map[string][]EntityLink) []EntityRelation {
	var entityRels []EntityRelation
	seen := make(map[string]bool) // "source:target:type" -> seen

	for _, rel := range relations {
		// Find entities linked to this claim's subject and object
		sourceEntities := l.findLinkedEntities(rel.ClaimID, "subject", linkIndex)
		targetEntities := l.findLinkedEntities(rel.ClaimID, "object", linkIndex)

		// Also try to resolve subject/object directly to entities
		if len(sourceEntities) == 0 && rel.Subject != "" {
			if e := l.findEntity(rel.Subject); e != nil {
				sourceEntities = append(sourceEntities, e.EntityID)
			}
		}
		if len(targetEntities) == 0 && rel.Object != "" {
			if e := l.findEntity(rel.Object); e != nil {
				targetEntities = append(targetEntities, e.EntityID)
			}
		}

		// Create entity relations
		for _, srcID := range sourceEntities {
			for _, tgtID := range targetEntities {
				if srcID == tgtID {
					continue
				}

				key := srcID + ":" + tgtID + ":" + rel.Verb
				if seen[key] {
					continue
				}
				seen[key] = true

				entityRels = append(entityRels, EntityRelation{
					RelationID:     generateEntityRelationID(srcID, tgtID, rel.Verb),
					SourceEntityID: srcID,
					TargetEntityID: tgtID,
					RelationType:   rel.Verb,
					DerivedFrom:    rel.RelationID,
					Evidence:       rel.Evidence,
				})
			}
		}
	}

	return entityRels
}

// findLinkedEntities finds entities linked to a claim with a specific role.
func (l *EntityLinker) findLinkedEntities(claimID, role string, linkIndex map[string][]EntityLink) []string {
	links, ok := linkIndex[claimID]
	if !ok {
		return nil
	}

	var entityIDs []string
	for _, link := range links {
		if link.Role == role {
			entityIDs = append(entityIDs, link.EntityID)
		}
	}
	return entityIDs
}

// normalizeForMatching normalizes text for entity matching.
func normalizeForMatching(s string) string {
	s = strings.ToLower(s)
	s = strings.TrimSpace(s)

	// Remove common articles
	s = strings.TrimPrefix(s, "the ")
	s = strings.TrimPrefix(s, "a ")
	s = strings.TrimPrefix(s, "an ")

	return s
}

// generateEntityRelationID generates a deterministic ID for entity relations.
func generateEntityRelationID(sourceID, targetID, relType string) string {
	// Use a simple format: "er_<source>_<target>_<type>"
	// Truncate IDs to keep it reasonable
	src := sourceID
	if len(src) > 8 {
		src = src[:8]
	}
	tgt := targetID
	if len(tgt) > 8 {
		tgt = tgt[:8]
	}
	rt := strings.ReplaceAll(relType, " ", "_")
	if len(rt) > 16 {
		rt = rt[:16]
	}
	return "er_" + src + "_" + tgt + "_" + rt
}

// BuildLinkIndex creates an index of entity links by claim ID.
func BuildLinkIndex(links []EntityLink) map[string][]EntityLink {
	index := make(map[string][]EntityLink)
	for _, link := range links {
		index[link.ClaimID] = append(index[link.ClaimID], link)
	}
	return index
}

// BuildEntityRefIndex creates an index of claim IDs by entity ID.
func BuildEntityRefIndex(links []EntityLink) map[string][]string {
	index := make(map[string][]string)
	for _, link := range links {
		index[link.EntityID] = append(index[link.EntityID], link.ClaimID)
	}
	return index
}
