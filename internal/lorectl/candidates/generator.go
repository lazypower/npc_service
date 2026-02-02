package candidates

import (
	"sort"
)

// Generate produces candidate pairs for relation confirmation.
//
// The generator combines multiple strategies:
//   1. Locality bias - claims in nearby chunks
//   2. Semantic kNN - claims with similar embeddings
//
// Pairs are deduplicated and capped at max_pairs_per_doc.
//
// Spec reference: lorectl-v2.md §6.2
func Generate(claims []ClaimInfo, cfg Config) Result {
	result := Result{
		TotalClaims: len(claims),
	}

	if len(claims) < 2 {
		return result
	}

	// Track all pairs by key
	pairMap := make(map[[2]int]*Pair)

	// Step 1: Generate locality candidates
	if cfg.IncludeLocality {
		localityPairs := LocalityCandidates(claims, cfg.LocalityChunkWindow)
		for _, p := range localityPairs {
			key := [2]int{p.ClaimAIndex, p.ClaimBIndex}
			pairMap[key] = &Pair{
				ClaimAIndex:   p.ClaimAIndex,
				ClaimBIndex:   p.ClaimBIndex,
				Source:        SourceLocality,
				ChunkDistance: p.ChunkDistance,
			}
		}
		result.LocalityPairs = len(localityPairs)
	}

	// Step 2: Generate semantic candidates
	if cfg.IncludeSemantic {
		semanticPairs := SemanticKNN(claims, cfg.TopK, cfg.SimilarityThreshold)
		for _, p := range semanticPairs {
			key := [2]int{p.ClaimAIndex, p.ClaimBIndex}
			if existing, ok := pairMap[key]; ok {
				// Pair exists from locality - mark as both
				existing.Source = SourceBoth
				existing.Similarity = p.Similarity
				result.BothPairs++
				result.LocalityPairs-- // Adjust count
			} else {
				pairMap[key] = &Pair{
					ClaimAIndex: p.ClaimAIndex,
					ClaimBIndex: p.ClaimBIndex,
					Similarity:  p.Similarity,
					Source:      SourceSemantic,
				}
			}
		}
		result.SemanticPairs = len(semanticPairs) - result.BothPairs
	}

	// Convert map to slice
	pairs := make([]Pair, 0, len(pairMap))
	for _, p := range pairMap {
		pairs = append(pairs, *p)
	}

	// Sort pairs by priority:
	// 1. Both sources first
	// 2. Then by similarity (descending)
	// 3. Then by chunk distance (ascending)
	sort.Slice(pairs, func(i, j int) bool {
		// Priority by source
		sourcePriority := map[Source]int{SourceBoth: 0, SourceSemantic: 1, SourceLocality: 2}
		if sourcePriority[pairs[i].Source] != sourcePriority[pairs[j].Source] {
			return sourcePriority[pairs[i].Source] < sourcePriority[pairs[j].Source]
		}

		// Then by similarity (descending)
		if pairs[i].Similarity != pairs[j].Similarity {
			return pairs[i].Similarity > pairs[j].Similarity
		}

		// Then by chunk distance (ascending)
		return pairs[i].ChunkDistance < pairs[j].ChunkDistance
	})

	// Apply max pairs cap
	if cfg.MaxPairsPerDoc > 0 && len(pairs) > cfg.MaxPairsPerDoc {
		pairs = pairs[:cfg.MaxPairsPerDoc]
		result.TruncatedByMaxPairs = true
	}

	result.Pairs = pairs
	return result
}

// GenerateFromClaims is a convenience function that extracts ClaimInfo from claims.
// This is useful when working directly with models.Claim slices.
func GenerateFromClaims(claims []ClaimInfo, cfg Config) Result {
	return Generate(claims, cfg)
}

// MergeResults merges multiple candidate results (e.g., from parallel processing).
func MergeResults(results []Result, maxPairs int) Result {
	merged := Result{}

	for _, r := range results {
		merged.TotalClaims += r.TotalClaims
		merged.LocalityPairs += r.LocalityPairs
		merged.SemanticPairs += r.SemanticPairs
		merged.BothPairs += r.BothPairs
		merged.Pairs = append(merged.Pairs, r.Pairs...)
	}

	// Deduplicate pairs
	pairSet := make(map[[2]int]Pair)
	for _, p := range merged.Pairs {
		key := [2]int{p.ClaimAIndex, p.ClaimBIndex}
		if existing, ok := pairSet[key]; !ok {
			pairSet[key] = p
		} else {
			// Keep the one with higher similarity or both source
			if p.Source == SourceBoth || p.Similarity > existing.Similarity {
				pairSet[key] = p
			}
		}
	}

	merged.Pairs = make([]Pair, 0, len(pairSet))
	for _, p := range pairSet {
		merged.Pairs = append(merged.Pairs, p)
	}

	// Sort and cap
	sort.Slice(merged.Pairs, func(i, j int) bool {
		if merged.Pairs[i].Source != merged.Pairs[j].Source {
			sourcePriority := map[Source]int{SourceBoth: 0, SourceSemantic: 1, SourceLocality: 2}
			return sourcePriority[merged.Pairs[i].Source] < sourcePriority[merged.Pairs[j].Source]
		}
		return merged.Pairs[i].Similarity > merged.Pairs[j].Similarity
	})

	if maxPairs > 0 && len(merged.Pairs) > maxPairs {
		merged.Pairs = merged.Pairs[:maxPairs]
		merged.TruncatedByMaxPairs = true
	}

	return merged
}

// EstimateBruteForce returns the number of pairs that brute-force would generate.
func EstimateBruteForce(numClaims int) int {
	if numClaims < 2 {
		return 0
	}
	return numClaims * (numClaims - 1) / 2
}

// ComputeReductionRatio calculates how much the candidate generation reduced pairs.
// Returns a value between 0 and 1, where 0.9 means 90% reduction.
func ComputeReductionRatio(result Result) float64 {
	bruteForce := EstimateBruteForce(result.TotalClaims)
	if bruteForce == 0 {
		return 0
	}
	return 1.0 - float64(len(result.Pairs))/float64(bruteForce)
}
