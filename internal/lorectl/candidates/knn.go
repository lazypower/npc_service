package candidates

import (
	"sort"
)

// SemanticKNN generates candidate pairs based on embedding similarity.
//
// Per spec §6.2:
//   - For each claim, find top-K neighbors by cosine similarity
//   - Only include pairs with similarity >= threshold
//
// This is a brute-force O(n²) implementation suitable for MVP.
// For large datasets, consider approximate nearest neighbor (ANN) algorithms.
func SemanticKNN(claims []ClaimInfo, k int, threshold float32) []Pair {
	if len(claims) < 2 {
		return nil
	}

	// Count claims with embeddings
	withEmbeddings := 0
	for _, claim := range claims {
		if len(claim.Embedding) > 0 {
			withEmbeddings++
		}
	}

	if withEmbeddings < 2 {
		return nil
	}

	// For each claim, find its k nearest neighbors
	type neighbor struct {
		index      int
		similarity float32
	}

	pairSet := make(map[[2]int]float32) // key -> max similarity

	for i, claimA := range claims {
		if len(claimA.Embedding) == 0 {
			continue
		}

		// Compute similarity with all other claims
		var neighbors []neighbor
		for j, claimB := range claims {
			if i == j || len(claimB.Embedding) == 0 {
				continue
			}

			sim := CosineSimilarity(claimA.Embedding, claimB.Embedding)
			if sim >= threshold {
				neighbors = append(neighbors, neighbor{index: j, similarity: sim})
			}
		}

		// Sort by similarity (descending) and take top-K
		sort.Slice(neighbors, func(a, b int) bool {
			return neighbors[a].similarity > neighbors[b].similarity
		})

		if len(neighbors) > k {
			neighbors = neighbors[:k]
		}

		// Add pairs (using canonical ordering)
		for _, n := range neighbors {
			a, b := i, n.index
			if a > b {
				a, b = b, a
			}
			key := [2]int{a, b}

			// Keep the maximum similarity if pair exists
			if existing, ok := pairSet[key]; !ok || n.similarity > existing {
				pairSet[key] = n.similarity
			}
		}
	}

	// Convert to pairs
	pairs := make([]Pair, 0, len(pairSet))
	for key, sim := range pairSet {
		pairs = append(pairs, Pair{
			ClaimAIndex: key[0],
			ClaimBIndex: key[1],
			Similarity:  sim,
			Source:      SourceSemantic,
		})
	}

	// Sort by similarity (descending) for consistent ordering
	sort.Slice(pairs, func(i, j int) bool {
		return pairs[i].Similarity > pairs[j].Similarity
	})

	return pairs
}

// CosineSimilarity computes the cosine similarity between two vectors.
// Returns a value between -1 and 1, where 1 means identical.
func CosineSimilarity(a, b []float32) float32 {
	if len(a) != len(b) || len(a) == 0 {
		return 0
	}

	var dotProduct, normA, normB float32
	for i := range a {
		dotProduct += a[i] * b[i]
		normA += a[i] * a[i]
		normB += b[i] * b[i]
	}

	if normA == 0 || normB == 0 {
		return 0
	}

	return dotProduct / (sqrt(normA) * sqrt(normB))
}

// sqrt is a simple square root for float32 using Newton's method.
func sqrt(x float32) float32 {
	if x <= 0 {
		return 0
	}
	z := x / 2
	for i := 0; i < 10; i++ {
		z = z - (z*z-x)/(2*z)
	}
	return z
}

// FindTopKSimilar finds the k most similar claims to the given embedding.
// Useful for single-query similarity searches.
func FindTopKSimilar(query []float32, claims []ClaimInfo, k int, threshold float32) []struct {
	Index      int
	Similarity float32
} {
	if len(query) == 0 || len(claims) == 0 {
		return nil
	}

	type scored struct {
		index      int
		similarity float32
	}

	var results []scored
	for i, claim := range claims {
		if len(claim.Embedding) == 0 {
			continue
		}

		sim := CosineSimilarity(query, claim.Embedding)
		if sim >= threshold {
			results = append(results, scored{index: i, similarity: sim})
		}
	}

	// Sort by similarity (descending)
	sort.Slice(results, func(i, j int) bool {
		return results[i].similarity > results[j].similarity
	})

	if len(results) > k {
		results = results[:k]
	}

	// Convert to output format
	output := make([]struct {
		Index      int
		Similarity float32
	}, len(results))

	for i, r := range results {
		output[i].Index = r.index
		output[i].Similarity = r.similarity
	}

	return output
}
