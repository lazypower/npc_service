package candidates

import (
	"sort"
)

// LocalityCandidates generates candidate pairs based on chunk proximity.
//
// Per spec §6.2:
//   - Claims in same chunk → always candidate
//   - Claims in same doc within ±N chunks → candidate
//
// This exploits the observation that related claims tend to appear
// close together in the source document.
func LocalityCandidates(claims []ClaimInfo, window int) []Pair {
	if len(claims) < 2 {
		return nil
	}

	// Build chunk index mapping
	chunkToIndices := make(map[string][]int)
	for i, claim := range claims {
		chunkToIndices[claim.ChunkID] = append(chunkToIndices[claim.ChunkID], i)
	}

	// Get unique chunks sorted by index
	type chunkEntry struct {
		chunkID    string
		chunkIndex int
		claimIdxs  []int
	}

	var chunks []chunkEntry
	seen := make(map[string]bool)
	for _, claim := range claims {
		if !seen[claim.ChunkID] {
			seen[claim.ChunkID] = true
			chunks = append(chunks, chunkEntry{
				chunkID:    claim.ChunkID,
				chunkIndex: claim.ChunkIndex,
				claimIdxs:  chunkToIndices[claim.ChunkID],
			})
		}
	}

	// Sort chunks by index
	sort.Slice(chunks, func(i, j int) bool {
		return chunks[i].chunkIndex < chunks[j].chunkIndex
	})

	// Build chunk position map for distance calculation
	chunkPosition := make(map[string]int)
	for i, chunk := range chunks {
		chunkPosition[chunk.chunkID] = i
	}

	var pairs []Pair
	pairSet := make(map[[2]int]bool)

	// Generate pairs within each chunk (distance = 0)
	for _, chunk := range chunks {
		idxs := chunk.claimIdxs
		for i := 0; i < len(idxs); i++ {
			for j := i + 1; j < len(idxs); j++ {
				a, b := idxs[i], idxs[j]
				if a > b {
					a, b = b, a
				}
				key := [2]int{a, b}
				if !pairSet[key] {
					pairSet[key] = true
					pairs = append(pairs, Pair{
						ClaimAIndex:   a,
						ClaimBIndex:   b,
						Source:        SourceLocality,
						ChunkDistance: 0,
					})
				}
			}
		}
	}

	// Generate pairs between nearby chunks (within window based on actual chunk indices)
	for i, chunkA := range chunks {
		for j := i + 1; j < len(chunks); j++ {
			chunkB := chunks[j]
			// Use actual chunk index distance, not position in slice
			distance := chunkB.chunkIndex - chunkA.chunkIndex
			if distance < 0 {
				distance = -distance
			}

			// Skip if outside window
			if distance > window {
				continue
			}

			// Generate all pairs between claims in chunkA and chunkB
			for _, idxA := range chunkA.claimIdxs {
				for _, idxB := range chunkB.claimIdxs {
					a, b := idxA, idxB
					if a > b {
						a, b = b, a
					}
					key := [2]int{a, b}
					if !pairSet[key] {
						pairSet[key] = true
						pairs = append(pairs, Pair{
							ClaimAIndex:   a,
							ClaimBIndex:   b,
							Source:        SourceLocality,
							ChunkDistance: distance,
						})
					}
				}
			}
		}
	}

	return pairs
}

// ChunkDistance calculates the distance in chunks between two claims.
func ChunkDistance(claims []ClaimInfo, idxA, idxB int) int {
	if idxA < 0 || idxA >= len(claims) || idxB < 0 || idxB >= len(claims) {
		return -1
	}

	claimA := claims[idxA]
	claimB := claims[idxB]

	if claimA.ChunkID == claimB.ChunkID {
		return 0
	}

	diff := claimA.ChunkIndex - claimB.ChunkIndex
	if diff < 0 {
		return -diff
	}
	return diff
}
