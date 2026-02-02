package phase3

import (
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"strings"
	"unicode"

	"npc_service/internal/lorectl/models"
)

// CollectEntityMentions extracts all entity mentions from relations and claims
// Returns a map from canonical name to list of mentions
func CollectEntityMentions(relations []models.Relation, claims []models.Claim, cfg Config) map[string][]EntityMention {
	mentions := make(map[string][]EntityMention)

	// Collect from relation subjects and objects
	for _, rel := range relations {
		if rel.Subject != "" {
			canonical := canonicalizeEntityName(rel.Subject)
			if canonical != "" {
				mentions[canonical] = append(mentions[canonical], EntityMention{
					ChunkID:    rel.ChunkID,
					ClaimID:    rel.ClaimID,
					RelationID: rel.RelationID,
					Role:       MentionRoleSubject,
					RawText:    rel.Subject,
					Context:    truncateContext(rel.Evidence, cfg.MaxContextLen),
				})
			}
		}

		if rel.Object != "" {
			canonical := canonicalizeEntityName(rel.Object)
			if canonical != "" {
				mentions[canonical] = append(mentions[canonical], EntityMention{
					ChunkID:    rel.ChunkID,
					ClaimID:    rel.ClaimID,
					RelationID: rel.RelationID,
					Role:       MentionRoleObject,
					RawText:    rel.Object,
					Context:    truncateContext(rel.Evidence, cfg.MaxContextLen),
				})
			}
		}
	}

	// Collect noun_name_hints from claims
	for _, claim := range claims {
		if claim.NounNameHint != "" {
			canonical := canonicalizeEntityName(claim.NounNameHint)
			if canonical != "" {
				// Only add if not already present from relations
				mentions[canonical] = append(mentions[canonical], EntityMention{
					ChunkID: claim.ChunkID,
					ClaimID: claim.ClaimID,
					Role:    MentionRoleHint,
					RawText: claim.NounNameHint,
					Context: truncateContext(claim.Evidence, cfg.MaxContextLen),
				})
			}
		}
	}

	return mentions
}

// BuildEntitiesFromMentions converts mention map to Entity slice (without classification)
func BuildEntitiesFromMentions(mentions map[string][]EntityMention, cfg Config) []Entity {
	entities := make([]Entity, 0, len(mentions))

	for canonical, mentionList := range mentions {
		if len(mentionList) == 0 {
			continue
		}

		// Select display name (most common raw text form)
		displayName := selectDisplayName(mentionList)

		// Collect unique context snippets
		snippets := collectContextSnippets(mentionList, cfg.MaxSnippets)

		// Deduplicate mentions by (chunk_id, role, raw_text)
		dedupedMentions := deduplicateMentions(mentionList)

		entity := Entity{
			EntityID:                 computeEntityID(canonical),
			CanonicalName:            canonical,
			DisplayName:              displayName,
			Type:                     cfg.DefaultType, // Will be updated by classification
			Mentions:                 dedupedMentions,
			ContextSnippets:          snippets,
			ClassificationConfidence: "pending",
		}

		entities = append(entities, entity)
	}

	// Sort by canonical name for deterministic output
	sort.Slice(entities, func(i, j int) bool {
		return entities[i].CanonicalName < entities[j].CanonicalName
	})

	return entities
}

// canonicalizeEntityName produces a normalized form for deduplication
func canonicalizeEntityName(name string) string {
	// Trim whitespace
	name = strings.TrimSpace(name)

	// Skip empty or very short names
	if len(name) < 2 {
		return ""
	}

	// Skip purely numeric strings
	if isNumeric(name) {
		return ""
	}

	// Lowercase for canonical form
	canonical := strings.ToLower(name)

	// Collapse whitespace
	canonical = strings.Join(strings.Fields(canonical), " ")

	// Remove leading articles for comparison (but keep in display)
	canonical = strings.TrimPrefix(canonical, "the ")
	canonical = strings.TrimPrefix(canonical, "a ")
	canonical = strings.TrimPrefix(canonical, "an ")

	return canonical
}

// computeEntityID generates a deterministic ID from canonical name
func computeEntityID(canonicalName string) string {
	hash := sha256.Sum256([]byte(canonicalName))
	return hex.EncodeToString(hash[:8]) // 16 hex chars
}

// selectDisplayName picks the most representative raw text form
func selectDisplayName(mentions []EntityMention) string {
	// Count occurrences of each raw form
	counts := make(map[string]int)
	for _, m := range mentions {
		counts[m.RawText]++
	}

	// Find the most common form
	var bestName string
	var bestCount int
	for name, count := range counts {
		if count > bestCount || (count == bestCount && name < bestName) {
			bestName = name
			bestCount = count
		}
	}

	return bestName
}

// collectContextSnippets gathers unique context strings
func collectContextSnippets(mentions []EntityMention, maxSnippets int) []string {
	seen := make(map[string]struct{})
	var snippets []string

	for _, m := range mentions {
		if m.Context == "" {
			continue
		}
		if _, exists := seen[m.Context]; exists {
			continue
		}
		seen[m.Context] = struct{}{}
		snippets = append(snippets, m.Context)
		if len(snippets) >= maxSnippets {
			break
		}
	}

	return snippets
}

// deduplicateMentions removes duplicate mentions based on (chunk_id, role, raw_text)
func deduplicateMentions(mentions []EntityMention) []EntityMention {
	type key struct {
		chunkID string
		role    MentionRole
		rawText string
	}

	seen := make(map[key]struct{})
	var result []EntityMention

	for _, m := range mentions {
		k := key{m.ChunkID, m.Role, m.RawText}
		if _, exists := seen[k]; exists {
			continue
		}
		seen[k] = struct{}{}
		result = append(result, m)
	}

	return result
}

// truncateContext limits context length while preserving word boundaries
func truncateContext(context string, maxLen int) string {
	if len(context) <= maxLen {
		return context
	}

	// Find last space before maxLen
	truncated := context[:maxLen]
	lastSpace := strings.LastIndex(truncated, " ")
	if lastSpace > maxLen/2 {
		truncated = truncated[:lastSpace]
	}

	return truncated + "..."
}

// isNumeric checks if a string contains only digits
func isNumeric(s string) bool {
	for _, r := range s {
		if !unicode.IsDigit(r) {
			return false
		}
	}
	return true
}

// GetMentionCount returns total mentions across all entities
func GetMentionCount(entities []Entity) int {
	count := 0
	for _, e := range entities {
		count += len(e.Mentions)
	}
	return count
}

// FilterEntitiesByMinMentions removes entities with too few mentions
func FilterEntitiesByMinMentions(entities []Entity, minMentions int) []Entity {
	var result []Entity
	for _, e := range entities {
		if len(e.Mentions) >= minMentions {
			result = append(result, e)
		}
	}
	return result
}
