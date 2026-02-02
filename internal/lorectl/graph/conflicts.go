package graph

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"

	"npc_service/internal/lorectl/embedding"
	"npc_service/internal/lorectl/models"
	"npc_service/internal/lorectl/normalize"
)

// ClaimStatus represents the assertion status of a claim.
type ClaimStatus string

const (
	StatusAsserted  ClaimStatus = "asserted"
	StatusNegated   ClaimStatus = "negated"
	StatusUncertain ClaimStatus = "uncertain"
)

// DetectConflicts identifies potential contradictions in claims.
//
// Per spec §8.6, contradiction groups when:
//   - high embedding similarity >= threshold
//   - claim_status opposite (asserted vs negated)
//   - shared anchors (entities or tokens)
//
// Conflicts are surfaced but not automatically resolved.
func DetectConflicts(claims []models.Claim, cfg AssemblyConfig) []ConflictGroup {
	if !cfg.ConflictDetectionEnabled || len(claims) < 2 {
		return nil
	}

	var conflicts []ConflictGroup

	// Check all pairs
	for i := 0; i < len(claims); i++ {
		for j := i + 1; j < len(claims); j++ {
			if isConflict(claims[i], claims[j], cfg) {
				conflict := ConflictGroup{
					GroupID:  generateConflictID(claims[i].ClaimID, claims[j].ClaimID),
					ClaimIDs: []string{claims[i].ClaimID, claims[j].ClaimID},
					Reason:   determineConflictReason(claims[i], claims[j], cfg),
				}

				// Add similarity if embeddings available
				if len(claims[i].Embedding) > 0 && len(claims[j].Embedding) > 0 {
					conflict.Similarity = embedding.CosineSimilarity(claims[i].Embedding, claims[j].Embedding)
				}

				conflicts = append(conflicts, conflict)
			}
		}
	}

	// Merge overlapping conflict groups
	conflicts = mergeConflictGroups(conflicts)

	return conflicts
}

// isConflict determines if two claims are in conflict.
func isConflict(a, b models.Claim, cfg AssemblyConfig) bool {
	// Must have opposite status
	statusA := parseClaimStatus(a)
	statusB := parseClaimStatus(b)

	if !areOppositeStatuses(statusA, statusB) {
		return false
	}

	// Must have shared anchors (entities or significant tokens)
	if !hasSharedAnchors(a, b) {
		return false
	}

	// Check embedding similarity if available
	if len(a.Embedding) > 0 && len(b.Embedding) > 0 {
		similarity := embedding.CosineSimilarity(a.Embedding, b.Embedding)
		return similarity >= cfg.ConflictEmbeddingSimilarity
	}

	// Fallback to text similarity if no embeddings
	canonA := normalize.CanonicalClaimText(a.ClaimText)
	canonB := normalize.CanonicalClaimText(b.ClaimText)
	textSimilarity := normalize.TokenJaccard(canonA, canonB)

	return textSimilarity >= 0.5 // Lower threshold for text-based conflict detection
}

// parseClaimStatus extracts the claim status from metadata.
func parseClaimStatus(claim models.Claim) ClaimStatus {
	// Check for explicit status in claim text patterns
	text := strings.ToLower(claim.ClaimText)

	// Negation patterns
	negationPatterns := []string{
		"is not", "are not", "was not", "were not",
		"does not", "do not", "did not",
		"cannot", "can't", "won't", "wouldn't",
		"never", "no longer", "isn't", "aren't",
		"wasn't", "weren't", "doesn't", "don't",
	}

	for _, pattern := range negationPatterns {
		if strings.Contains(text, pattern) {
			return StatusNegated
		}
	}

	// Uncertainty patterns
	uncertainPatterns := []string{
		"might", "may", "could", "possibly",
		"perhaps", "uncertain", "unclear",
		"allegedly", "reportedly", "supposedly",
	}

	for _, pattern := range uncertainPatterns {
		if strings.Contains(text, pattern) {
			return StatusUncertain
		}
	}

	return StatusAsserted
}

// areOppositeStatuses checks if two statuses are in opposition.
func areOppositeStatuses(a, b ClaimStatus) bool {
	if a == StatusAsserted && b == StatusNegated {
		return true
	}
	if a == StatusNegated && b == StatusAsserted {
		return true
	}
	return false
}

// hasSharedAnchors checks if claims share significant tokens or entities.
func hasSharedAnchors(a, b models.Claim) bool {
	// Extract entities from NounNameHint if available
	entitiesA := extractEntities(a)
	entitiesB := extractEntities(b)

	// Check for shared entities
	for _, ea := range entitiesA {
		for _, eb := range entitiesB {
			if strings.EqualFold(ea, eb) {
				return true
			}
		}
	}

	// Fallback to significant token overlap
	tokensA := extractSignificantTokens(a.ClaimText)
	tokensB := extractSignificantTokens(b.ClaimText)

	shared := 0
	for ta := range tokensA {
		if tokensB[ta] {
			shared++
		}
	}

	// Require at least 2 shared significant tokens
	return shared >= 2
}

// extractEntities gets entities from claim metadata.
func extractEntities(claim models.Claim) []string {
	if claim.NounNameHint == "" {
		return nil
	}

	// Split by common separators
	parts := strings.FieldsFunc(claim.NounNameHint, func(r rune) bool {
		return r == ',' || r == ';' || r == '|'
	})

	var entities []string
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			entities = append(entities, p)
		}
	}

	return entities
}

// extractSignificantTokens gets non-stopword tokens from text.
func extractSignificantTokens(text string) map[string]bool {
	stopwords := map[string]bool{
		"a": true, "an": true, "the": true, "is": true, "are": true,
		"was": true, "were": true, "be": true, "been": true, "being": true,
		"have": true, "has": true, "had": true, "do": true, "does": true,
		"did": true, "will": true, "would": true, "could": true, "should": true,
		"may": true, "might": true, "must": true, "shall": true,
		"to": true, "of": true, "in": true, "for": true, "on": true,
		"with": true, "at": true, "by": true, "from": true, "as": true,
		"into": true, "through": true, "during": true, "before": true,
		"after": true, "above": true, "below": true, "between": true,
		"and": true, "or": true, "but": true, "if": true, "then": true,
		"than": true, "so": true, "that": true, "this": true, "these": true,
		"those": true, "it": true, "its": true, "they": true, "them": true,
		"their": true, "he": true, "she": true, "his": true, "her": true,
		"we": true, "our": true, "you": true, "your": true, "not": true,
	}

	tokens := make(map[string]bool)
	words := strings.Fields(strings.ToLower(text))

	for _, word := range words {
		// Remove punctuation
		word = strings.Trim(word, ".,!?;:'\"()[]{}–—-")
		if len(word) > 2 && !stopwords[word] {
			tokens[word] = true
		}
	}

	return tokens
}

// determineConflictReason generates a human-readable conflict reason.
func determineConflictReason(a, b models.Claim, cfg AssemblyConfig) string {
	statusA := parseClaimStatus(a)
	statusB := parseClaimStatus(b)

	var parts []string

	// Status opposition
	parts = append(parts, fmt.Sprintf("opposite assertion status (%s vs %s)", statusA, statusB))

	// Shared anchors
	entitiesA := extractEntities(a)
	entitiesB := extractEntities(b)

	var sharedEntities []string
	for _, ea := range entitiesA {
		for _, eb := range entitiesB {
			if strings.EqualFold(ea, eb) {
				sharedEntities = append(sharedEntities, ea)
			}
		}
	}

	if len(sharedEntities) > 0 {
		parts = append(parts, fmt.Sprintf("shared entities: %s", strings.Join(sharedEntities, ", ")))
	}

	// Embedding similarity
	if len(a.Embedding) > 0 && len(b.Embedding) > 0 {
		similarity := embedding.CosineSimilarity(a.Embedding, b.Embedding)
		parts = append(parts, fmt.Sprintf("embedding similarity: %.2f", similarity))
	}

	return strings.Join(parts, "; ")
}

// generateConflictID creates a unique ID for a conflict group.
func generateConflictID(claimIDs ...string) string {
	h := sha256.New()
	h.Write([]byte("conflict"))
	for _, id := range claimIDs {
		h.Write([]byte(id))
	}
	return "conflict_" + hex.EncodeToString(h.Sum(nil)[:6])
}

// mergeConflictGroups combines overlapping conflict groups.
func mergeConflictGroups(groups []ConflictGroup) []ConflictGroup {
	if len(groups) <= 1 {
		return groups
	}

	// Build claim to group mapping
	claimToGroups := make(map[string][]int)
	for i, g := range groups {
		for _, claimID := range g.ClaimIDs {
			claimToGroups[claimID] = append(claimToGroups[claimID], i)
		}
	}

	// Find connected components of groups
	visited := make(map[int]bool)
	var merged []ConflictGroup

	for i := range groups {
		if visited[i] {
			continue
		}

		// BFS to find all connected groups
		component := []int{i}
		queue := []int{i}
		visited[i] = true

		for len(queue) > 0 {
			current := queue[0]
			queue = queue[1:]

			for _, claimID := range groups[current].ClaimIDs {
				for _, groupIdx := range claimToGroups[claimID] {
					if !visited[groupIdx] {
						visited[groupIdx] = true
						queue = append(queue, groupIdx)
						component = append(component, groupIdx)
					}
				}
			}
		}

		// Merge all groups in this component
		if len(component) == 1 {
			merged = append(merged, groups[component[0]])
		} else {
			// Collect all unique claim IDs
			claimSet := make(map[string]bool)
			var reasons []string

			for _, idx := range component {
				for _, claimID := range groups[idx].ClaimIDs {
					claimSet[claimID] = true
				}
				reasons = append(reasons, groups[idx].Reason)
			}

			var claimIDs []string
			for id := range claimSet {
				claimIDs = append(claimIDs, id)
			}

			merged = append(merged, ConflictGroup{
				GroupID:  generateConflictID(claimIDs...),
				ClaimIDs: claimIDs,
				Reason:   strings.Join(reasons, " | "),
			})
		}
	}

	return merged
}

// ConflictReport generates a detailed report of conflicts.
type ConflictReport struct {
	TotalConflicts  int              `json:"total_conflicts"`
	TotalClaims     int              `json:"total_claims_in_conflict"`
	ConflictDetails []ConflictDetail `json:"conflict_details"`
}

// ConflictDetail provides full details about a conflict.
type ConflictDetail struct {
	ConflictGroup
	Claims []ClaimSummary `json:"claims"`
}

// ClaimSummary is a brief claim representation for reports.
type ClaimSummary struct {
	ClaimID   string      `json:"claim_id"`
	ClaimText string      `json:"claim_text"`
	Status    ClaimStatus `json:"status"`
	Evidence  string      `json:"evidence"`
}

// GenerateConflictReport creates a detailed conflict report.
func GenerateConflictReport(g *Graph) ConflictReport {
	report := ConflictReport{
		TotalConflicts: len(g.Conflicts),
	}

	claimsInConflict := make(map[string]bool)

	for _, conflict := range g.Conflicts {
		detail := ConflictDetail{
			ConflictGroup: conflict,
		}

		for _, claimID := range conflict.ClaimIDs {
			claimsInConflict[claimID] = true

			if claim, ok := g.Claims[claimID]; ok {
				detail.Claims = append(detail.Claims, ClaimSummary{
					ClaimID:   claimID,
					ClaimText: claim.ClaimText,
					Status:    parseClaimStatus(claim.Claim),
					Evidence:  claim.Evidence,
				})
			}
		}

		report.ConflictDetails = append(report.ConflictDetails, detail)
	}

	report.TotalClaims = len(claimsInConflict)
	return report
}
