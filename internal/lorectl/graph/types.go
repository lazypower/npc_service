// Package graph provides graph assembly, querying, and export for the lore graph.
//
// The graph is assembled from extracted claims and confirmed relations,
// with deduplication and conflict detection.
//
// Spec reference: lorectl-v2.md §8 (Graph Assembly)
package graph

import (
	"npc_service/internal/lorectl/models"
)

// Graph represents the assembled lore graph for a document or corpus.
type Graph struct {
	// DocID is the primary document ID (for single-doc graphs).
	DocID string `json:"doc_id,omitempty"`

	// Claims indexed by claim_id.
	Claims map[string]*ClaimNode `json:"claims"`

	// Relations indexed by relation_id.
	Relations map[string]*RelationEdge `json:"relations"`

	// Conflicts detected during assembly.
	Conflicts []ConflictGroup `json:"conflicts,omitempty"`

	// Stats about the graph.
	Stats GraphStats `json:"stats"`
}

// ClaimNode represents a claim in the graph with adjacency info.
type ClaimNode struct {
	models.Claim

	// IncomingRelations are relation IDs where this claim is the target.
	IncomingRelations []string `json:"incoming_relations,omitempty"`

	// OutgoingRelations are relation IDs where this claim is the source.
	OutgoingRelations []string `json:"outgoing_relations,omitempty"`

	// DuplicateOf points to the canonical claim ID if this was merged.
	DuplicateOf string `json:"duplicate_of,omitempty"`

	// Duplicates lists claim IDs that were merged into this canonical claim.
	Duplicates []string `json:"duplicates,omitempty"`

	// ConflictGroups lists conflict group IDs this claim belongs to.
	ConflictGroups []string `json:"conflict_groups,omitempty"`
}

// RelationEdge represents a relation in the graph.
type RelationEdge struct {
	models.Relation

	// SourceClaimID is the source claim for this relation.
	SourceClaimID string `json:"source_claim_id"`

	// TargetClaimID is the target claim for this relation.
	TargetClaimID string `json:"target_claim_id"`

	// Direction indicates the relation direction.
	Direction string `json:"direction"` // "->", "<-", "undirected"
}

// ConflictGroup represents a set of potentially contradicting claims.
type ConflictGroup struct {
	// GroupID is a unique identifier for this conflict group.
	GroupID string `json:"group_id"`

	// ClaimIDs are the claims involved in this conflict.
	ClaimIDs []string `json:"claim_ids"`

	// Reason explains why these claims are in conflict.
	Reason string `json:"reason"`

	// Similarity is the embedding similarity between the conflicting claims.
	Similarity float32 `json:"similarity,omitempty"`

	// Resolved indicates if this conflict has been manually resolved.
	Resolved bool `json:"resolved,omitempty"`

	// Resolution is the resolution notes if resolved.
	Resolution string `json:"resolution,omitempty"`
}

// GraphStats contains statistics about the graph.
type GraphStats struct {
	TotalClaims         int `json:"total_claims"`
	TotalRelations      int `json:"total_relations"`
	TotalConflicts      int `json:"total_conflicts"`
	DuplicatesMerged    int `json:"duplicates_merged"`
	OrphanClaims        int `json:"orphan_claims"`         // Claims with no relations
	ConnectedComponents int `json:"connected_components"`  // Number of disconnected subgraphs
}

// AssemblyConfig configures graph assembly behavior.
type AssemblyConfig struct {
	// DeduplicationEnabled enables claim deduplication.
	DeduplicationEnabled bool `json:"deduplication_enabled"`

	// ClaimSimilarityThreshold for deduplication (default 0.92).
	ClaimSimilarityThreshold float64 `json:"claim_similarity_threshold"`

	// EvidenceSimilarityThreshold for deduplication (default 0.85).
	EvidenceSimilarityThreshold float64 `json:"evidence_similarity_threshold"`

	// ConflictDetectionEnabled enables contradiction detection.
	ConflictDetectionEnabled bool `json:"conflict_detection_enabled"`

	// ConflictEmbeddingSimilarity threshold (default 0.85).
	ConflictEmbeddingSimilarity float32 `json:"conflict_embedding_similarity"`

	// RecomputeIDs regenerates claim/relation IDs using v2.2 algorithm.
	RecomputeIDs bool `json:"recompute_ids"`
}

// DefaultAssemblyConfig returns the default assembly configuration.
func DefaultAssemblyConfig() AssemblyConfig {
	return AssemblyConfig{
		DeduplicationEnabled:        true,
		ClaimSimilarityThreshold:    0.92,
		EvidenceSimilarityThreshold: 0.85,
		ConflictDetectionEnabled:    true,
		ConflictEmbeddingSimilarity: 0.85,
		RecomputeIDs:                true,
	}
}

// NewGraph creates an empty graph.
func NewGraph(docID string) *Graph {
	return &Graph{
		DocID:     docID,
		Claims:    make(map[string]*ClaimNode),
		Relations: make(map[string]*RelationEdge),
	}
}

// AddClaim adds a claim to the graph.
func (g *Graph) AddClaim(claim models.Claim) {
	node := &ClaimNode{Claim: claim}
	g.Claims[claim.ClaimID] = node
}

// AddRelation adds a relation to the graph.
func (g *Graph) AddRelation(rel models.Relation, sourceID, targetID, direction string) {
	edge := &RelationEdge{
		Relation:      rel,
		SourceClaimID: sourceID,
		TargetClaimID: targetID,
		Direction:     direction,
	}
	g.Relations[rel.RelationID] = edge

	// Update adjacency
	if source, ok := g.Claims[sourceID]; ok {
		source.OutgoingRelations = append(source.OutgoingRelations, rel.RelationID)
	}
	if target, ok := g.Claims[targetID]; ok {
		target.IncomingRelations = append(target.IncomingRelations, rel.RelationID)
	}
}

// AddConflict adds a conflict group to the graph.
func (g *Graph) AddConflict(conflict ConflictGroup) {
	g.Conflicts = append(g.Conflicts, conflict)

	// Update claim references
	for _, claimID := range conflict.ClaimIDs {
		if claim, ok := g.Claims[claimID]; ok {
			claim.ConflictGroups = append(claim.ConflictGroups, conflict.GroupID)
		}
	}
}

// ComputeStats calculates graph statistics.
func (g *Graph) ComputeStats() {
	g.Stats.TotalClaims = len(g.Claims)
	g.Stats.TotalRelations = len(g.Relations)
	g.Stats.TotalConflicts = len(g.Conflicts)

	// Count orphans and duplicates
	orphans := 0
	merged := 0
	for _, claim := range g.Claims {
		if len(claim.IncomingRelations) == 0 && len(claim.OutgoingRelations) == 0 {
			orphans++
		}
		merged += len(claim.Duplicates)
	}
	g.Stats.OrphanClaims = orphans
	g.Stats.DuplicatesMerged = merged

	// Count connected components using union-find
	g.Stats.ConnectedComponents = g.countConnectedComponents()
}

// countConnectedComponents uses BFS to count disconnected subgraphs.
func (g *Graph) countConnectedComponents() int {
	if len(g.Claims) == 0 {
		return 0
	}

	visited := make(map[string]bool)
	components := 0

	for claimID := range g.Claims {
		if visited[claimID] {
			continue
		}

		// BFS from this claim
		components++
		queue := []string{claimID}

		for len(queue) > 0 {
			current := queue[0]
			queue = queue[1:]

			if visited[current] {
				continue
			}
			visited[current] = true

			claim := g.Claims[current]
			if claim == nil {
				continue
			}

			// Add connected claims via relations
			for _, relID := range claim.OutgoingRelations {
				if rel, ok := g.Relations[relID]; ok {
					if !visited[rel.TargetClaimID] {
						queue = append(queue, rel.TargetClaimID)
					}
				}
			}
			for _, relID := range claim.IncomingRelations {
				if rel, ok := g.Relations[relID]; ok {
					if !visited[rel.SourceClaimID] {
						queue = append(queue, rel.SourceClaimID)
					}
				}
			}
		}
	}

	return components
}
