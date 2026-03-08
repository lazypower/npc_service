package graph

import (
	"npc_service/internal/lorectl/models"
	"npc_service/internal/lorectl/normalize"
)

// DeduplicateClaims identifies and merges duplicate claims.
//
// Per spec §8.4, two claims within a doc MAY dedupe if:
//   - similarity(canonical_claim_text) >= 0.92 (token Jaccard)
//   - evidence signature similarity >= 0.85 (3-gram Jaccard)
//
// Returns the deduplicated claims and a mapping from duplicate IDs to canonical IDs.
func DeduplicateClaims(claims []models.Claim, cfg AssemblyConfig) ([]models.Claim, map[string]string) {
	if !cfg.DeduplicationEnabled || len(claims) < 2 {
		return claims, nil
	}

	// Find duplicate groups
	duplicateMap := make(map[string]string)       // duplicate ID -> canonical ID
	canonical := make(map[string]models.Claim)    // canonical ID -> merged claim
	mergedDuplicates := make(map[string][]string) // canonical ID -> list of duplicate IDs

	for i, claim := range claims {
		foundCanonical := ""

		// Check against existing canonical claims
		for canonID, canonClaim := range canonical {
			if isDuplicate(claim, canonClaim, cfg) {
				foundCanonical = canonID
				break
			}
		}

		if foundCanonical != "" {
			// This claim is a duplicate
			duplicateMap[claim.ClaimID] = foundCanonical
			mergedDuplicates[foundCanonical] = append(mergedDuplicates[foundCanonical], claim.ClaimID)
		} else {
			// This claim is canonical (first occurrence)
			canonical[claim.ClaimID] = claims[i]
		}
	}

	// Build result list with merged info
	result := make([]models.Claim, 0, len(canonical))
	for id, claim := range canonical {
		// Add duplicate IDs to claim metadata if we had any
		// Note: The caller will handle setting Duplicates on ClaimNode
		_ = mergedDuplicates[id]
		result = append(result, claim)
	}

	return result, duplicateMap
}

// isDuplicate checks if claim is a duplicate of canonClaim.
func isDuplicate(claim, canonClaim models.Claim, cfg AssemblyConfig) bool {
	// Use the normalize package's IsDuplicateClaim with custom thresholds
	canonA := normalize.CanonicalClaimText(claim.ClaimText)
	canonB := normalize.CanonicalClaimText(canonClaim.ClaimText)
	canonEvidenceA := normalize.CanonicalEvidenceQuote(claim.Evidence)
	canonEvidenceB := normalize.CanonicalEvidenceQuote(canonClaim.Evidence)

	// Check claim text similarity
	claimSimilarity := normalize.TokenJaccard(canonA, canonB)
	if claimSimilarity < cfg.ClaimSimilarityThreshold {
		return false
	}

	// Check evidence signature similarity
	evidenceSimilarity := normalize.TrigramJaccard(canonEvidenceA, canonEvidenceB)
	return evidenceSimilarity >= cfg.EvidenceSimilarityThreshold
}

// MergeDuplicates applies the duplicate mapping to update claim references.
//
// This updates relation references to point to canonical claims.
func MergeDuplicates(g *Graph, duplicateMap map[string]string) {
	if len(duplicateMap) == 0 {
		return
	}

	// Update duplicate references in canonical claims
	for dupID, canonID := range duplicateMap {
		if canon, ok := g.Claims[canonID]; ok {
			canon.Duplicates = append(canon.Duplicates, dupID)
		}
	}

	// Update relations to point to canonical claims
	for _, rel := range g.Relations {
		if canonID, ok := duplicateMap[rel.SourceClaimID]; ok {
			// Update source to canonical
			oldSource := rel.SourceClaimID
			rel.SourceClaimID = canonID

			// Update adjacency
			if oldClaim, ok := g.Claims[oldSource]; ok {
				removeRelation(&oldClaim.OutgoingRelations, rel.RelationID)
			}
			if newClaim, ok := g.Claims[canonID]; ok {
				newClaim.OutgoingRelations = append(newClaim.OutgoingRelations, rel.RelationID)
			}
		}

		if canonID, ok := duplicateMap[rel.TargetClaimID]; ok {
			// Update target to canonical
			oldTarget := rel.TargetClaimID
			rel.TargetClaimID = canonID

			// Update adjacency
			if oldClaim, ok := g.Claims[oldTarget]; ok {
				removeRelation(&oldClaim.IncomingRelations, rel.RelationID)
			}
			if newClaim, ok := g.Claims[canonID]; ok {
				newClaim.IncomingRelations = append(newClaim.IncomingRelations, rel.RelationID)
			}
		}
	}

	// Remove duplicate claims from graph (keep only canonical)
	for dupID := range duplicateMap {
		delete(g.Claims, dupID)
	}
}

// removeRelation removes a relation ID from a slice.
func removeRelation(rels *[]string, relID string) {
	for i, r := range *rels {
		if r == relID {
			*rels = append((*rels)[:i], (*rels)[i+1:]...)
			return
		}
	}
}

// FindDuplicatePairs returns all pairs of claims that are duplicates.
// Useful for reporting/debugging without actually merging.
func FindDuplicatePairs(claims []models.Claim, cfg AssemblyConfig) []DuplicatePair {
	var pairs []DuplicatePair

	for i := 0; i < len(claims); i++ {
		for j := i + 1; j < len(claims); j++ {
			if isDuplicate(claims[i], claims[j], cfg) {
				canonA := normalize.CanonicalClaimText(claims[i].ClaimText)
				canonB := normalize.CanonicalClaimText(claims[j].ClaimText)
				canonEvidenceA := normalize.CanonicalEvidenceQuote(claims[i].Evidence)
				canonEvidenceB := normalize.CanonicalEvidenceQuote(claims[j].Evidence)

				pairs = append(pairs, DuplicatePair{
					ClaimAID:           claims[i].ClaimID,
					ClaimBID:           claims[j].ClaimID,
					ClaimSimilarity:    normalize.TokenJaccard(canonA, canonB),
					EvidenceSimilarity: normalize.TrigramJaccard(canonEvidenceA, canonEvidenceB),
				})
			}
		}
	}

	return pairs
}

// DuplicatePair represents a pair of duplicate claims.
type DuplicatePair struct {
	ClaimAID           string  `json:"claim_a_id"`
	ClaimBID           string  `json:"claim_b_id"`
	ClaimSimilarity    float64 `json:"claim_similarity"`
	EvidenceSimilarity float64 `json:"evidence_similarity"`
}
