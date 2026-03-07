package graph

import (
	"sort"
	"strings"

	"npc_service/internal/lorectl/embedding"
)

// QueryEngine provides query operations on the graph.
type QueryEngine struct {
	graph *Graph
}

// NewQueryEngine creates a new query engine for the given graph.
func NewQueryEngine(g *Graph) *QueryEngine {
	return &QueryEngine{graph: g}
}

// GetClaim returns a claim by ID.
func (q *QueryEngine) GetClaim(claimID string) *ClaimNode {
	return q.graph.Claims[claimID]
}

// GetRelation returns a relation by ID.
func (q *QueryEngine) GetRelation(relationID string) *RelationEdge {
	return q.graph.Relations[relationID]
}

// GetClaimsByEntity returns all claims mentioning the given entity.
func (q *QueryEngine) GetClaimsByEntity(entity string) []*ClaimNode {
	entity = strings.ToLower(entity)
	var results []*ClaimNode

	for _, claim := range q.graph.Claims {
		// Check NounNameHint
		if strings.Contains(strings.ToLower(claim.NounNameHint), entity) {
			results = append(results, claim)
			continue
		}

		// Check claim text
		if strings.Contains(strings.ToLower(claim.ClaimText), entity) {
			results = append(results, claim)
		}
	}

	return results
}

// GetRelatedClaims returns all claims connected to the given claim via relations.
func (q *QueryEngine) GetRelatedClaims(claimID string) []*ClaimNode {
	claim := q.graph.Claims[claimID]
	if claim == nil {
		return nil
	}

	seen := make(map[string]bool)
	var results []*ClaimNode

	// Outgoing relations -> target claims
	for _, relID := range claim.OutgoingRelations {
		if rel, ok := q.graph.Relations[relID]; ok {
			if !seen[rel.TargetClaimID] {
				seen[rel.TargetClaimID] = true
				if target := q.graph.Claims[rel.TargetClaimID]; target != nil {
					results = append(results, target)
				}
			}
		}
	}

	// Incoming relations -> source claims
	for _, relID := range claim.IncomingRelations {
		if rel, ok := q.graph.Relations[relID]; ok {
			if !seen[rel.SourceClaimID] {
				seen[rel.SourceClaimID] = true
				if source := q.graph.Claims[rel.SourceClaimID]; source != nil {
					results = append(results, source)
				}
			}
		}
	}

	return results
}

// GetClaimsByRelationType returns all relations of the given type.
func (q *QueryEngine) GetClaimsByRelationType(relType string) []*RelationEdge {
	relType = strings.ToLower(relType)
	var results []*RelationEdge

	for _, rel := range q.graph.Relations {
		if strings.ToLower(rel.Verb) == relType {
			results = append(results, rel)
		}
	}

	return results
}

// GetConflicts returns all conflict groups.
func (q *QueryEngine) GetConflicts() []ConflictGroup {
	return q.graph.Conflicts
}

// GetConflictsForClaim returns conflict groups containing the given claim.
func (q *QueryEngine) GetConflictsForClaim(claimID string) []ConflictGroup {
	var results []ConflictGroup

	for _, conflict := range q.graph.Conflicts {
		for _, id := range conflict.ClaimIDs {
			if id == claimID {
				results = append(results, conflict)
				break
			}
		}
	}

	return results
}

// SearchClaims performs a text search over claim texts.
func (q *QueryEngine) SearchClaims(query string) []*ClaimNode {
	query = strings.ToLower(query)
	var results []*ClaimNode

	for _, claim := range q.graph.Claims {
		if strings.Contains(strings.ToLower(claim.ClaimText), query) {
			results = append(results, claim)
		}
	}

	return results
}

// SimilarClaims returns claims similar to the given claim by embedding.
func (q *QueryEngine) SimilarClaims(claimID string, topK int, threshold float32) []SimilarResult {
	claim := q.graph.Claims[claimID]
	if claim == nil || len(claim.Embedding) == 0 {
		return nil
	}

	var results []SimilarResult

	for id, other := range q.graph.Claims {
		if id == claimID || len(other.Embedding) == 0 {
			continue
		}

		similarity := embedding.CosineSimilarity(claim.Embedding, other.Embedding)
		if similarity >= threshold {
			results = append(results, SimilarResult{
				Claim:      other,
				Similarity: similarity,
			})
		}
	}

	// Sort by similarity descending
	sort.Slice(results, func(i, j int) bool {
		return results[i].Similarity > results[j].Similarity
	})

	if topK > 0 && len(results) > topK {
		results = results[:topK]
	}

	return results
}

// SimilarResult represents a claim with its similarity score.
type SimilarResult struct {
	Claim      *ClaimNode `json:"claim"`
	Similarity float32    `json:"similarity"`
}

// GetOrphanClaims returns claims with no relations.
func (q *QueryEngine) GetOrphanClaims() []*ClaimNode {
	var results []*ClaimNode

	for _, claim := range q.graph.Claims {
		if len(claim.IncomingRelations) == 0 && len(claim.OutgoingRelations) == 0 {
			results = append(results, claim)
		}
	}

	return results
}

// GetClaimNeighborhood returns the claim and all directly connected claims.
type ClaimNeighborhood struct {
	Center     *ClaimNode           `json:"center"`
	Incoming   []*RelationWithClaim `json:"incoming"`
	Outgoing   []*RelationWithClaim `json:"outgoing"`
	Conflicts  []ConflictGroup      `json:"conflicts,omitempty"`
	Duplicates []*ClaimNode         `json:"duplicates,omitempty"`
}

// RelationWithClaim pairs a relation with its connected claim.
type RelationWithClaim struct {
	Relation *RelationEdge `json:"relation"`
	Claim    *ClaimNode    `json:"claim"`
}

// GetClaimNeighborhood returns the full neighborhood of a claim.
func (q *QueryEngine) GetClaimNeighborhood(claimID string) *ClaimNeighborhood {
	claim := q.graph.Claims[claimID]
	if claim == nil {
		return nil
	}

	neighborhood := &ClaimNeighborhood{
		Center:    claim,
		Conflicts: q.GetConflictsForClaim(claimID),
	}

	// Incoming relations
	for _, relID := range claim.IncomingRelations {
		if rel := q.graph.Relations[relID]; rel != nil {
			if source := q.graph.Claims[rel.SourceClaimID]; source != nil {
				neighborhood.Incoming = append(neighborhood.Incoming, &RelationWithClaim{
					Relation: rel,
					Claim:    source,
				})
			}
		}
	}

	// Outgoing relations
	for _, relID := range claim.OutgoingRelations {
		if rel := q.graph.Relations[relID]; rel != nil {
			if target := q.graph.Claims[rel.TargetClaimID]; target != nil {
				neighborhood.Outgoing = append(neighborhood.Outgoing, &RelationWithClaim{
					Relation: rel,
					Claim:    target,
				})
			}
		}
	}

	// Duplicates
	for _, dupID := range claim.Duplicates {
		if dup := q.graph.Claims[dupID]; dup != nil {
			neighborhood.Duplicates = append(neighborhood.Duplicates, dup)
		}
	}

	return neighborhood
}

// TraversePath finds a path between two claims if one exists.
func (q *QueryEngine) TraversePath(fromID, toID string, maxDepth int) []string {
	if maxDepth <= 0 {
		maxDepth = 10
	}

	if fromID == toID {
		return []string{fromID}
	}

	// BFS to find shortest path
	type node struct {
		id   string
		path []string
	}

	visited := make(map[string]bool)
	queue := []node{{id: fromID, path: []string{fromID}}}

	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]

		if visited[current.id] {
			continue
		}
		visited[current.id] = true

		if len(current.path) > maxDepth {
			continue
		}

		claim := q.graph.Claims[current.id]
		if claim == nil {
			continue
		}

		// Check neighbors
		for _, relID := range claim.OutgoingRelations {
			if rel := q.graph.Relations[relID]; rel != nil {
				nextID := rel.TargetClaimID
				if nextID == toID {
					return append(current.path, nextID)
				}
				if !visited[nextID] {
					queue = append(queue, node{
						id:   nextID,
						path: append(append([]string{}, current.path...), nextID),
					})
				}
			}
		}

		for _, relID := range claim.IncomingRelations {
			if rel := q.graph.Relations[relID]; rel != nil {
				nextID := rel.SourceClaimID
				if nextID == toID {
					return append(current.path, nextID)
				}
				if !visited[nextID] {
					queue = append(queue, node{
						id:   nextID,
						path: append(append([]string{}, current.path...), nextID),
					})
				}
			}
		}
	}

	return nil // No path found
}

// GetStats returns the graph statistics.
func (q *QueryEngine) GetStats() GraphStats {
	return q.graph.Stats
}

// ListAllClaims returns all claims in the graph.
func (q *QueryEngine) ListAllClaims() []*ClaimNode {
	claims := make([]*ClaimNode, 0, len(q.graph.Claims))
	for _, claim := range q.graph.Claims {
		claims = append(claims, claim)
	}
	return claims
}

// ListAllRelations returns all relations in the graph.
func (q *QueryEngine) ListAllRelations() []*RelationEdge {
	relations := make([]*RelationEdge, 0, len(q.graph.Relations))
	for _, rel := range q.graph.Relations {
		relations = append(relations, rel)
	}
	return relations
}
