package graph

import (
	"npc_service/internal/lorectl/models"
	"npc_service/internal/lorectl/normalize"
)

// Assembler builds a graph from claims and relations.
type Assembler struct {
	config AssemblyConfig
}

// NewAssembler creates a new graph assembler with the given configuration.
func NewAssembler(cfg AssemblyConfig) *Assembler {
	return &Assembler{config: cfg}
}

// AssemblyResult contains the assembled graph and deduplication metadata.
type AssemblyResult struct {
	Graph        *Graph
	DuplicateMap map[string]string // maps duplicate claim ID -> canonical claim ID
}

// Assemble builds a complete graph from claims and relations.
//
// The assembly process:
// 1. Optionally recompute IDs using v2.2 algorithm
// 2. Deduplicate claims (if enabled)
// 3. Build graph structure with claims and relations
// 4. Detect conflicts (if enabled)
// 5. Compute statistics
func (a *Assembler) Assemble(docID string, claims []models.Claim, relations []models.Relation) *Graph {
	result := a.AssembleWithMetadata(docID, claims, relations)
	return result.Graph
}

// AssembleWithMetadata builds a graph and returns deduplication metadata.
// Use this when you need to remap references (e.g., entity links) after deduplication.
func (a *Assembler) AssembleWithMetadata(docID string, claims []models.Claim, relations []models.Relation) AssemblyResult {
	// Step 1: Recompute IDs if configured
	if a.config.RecomputeIDs {
		claims = a.recomputeClaimIDs(docID, claims)
	}

	// Step 2: Deduplicate claims
	deduped, duplicateMap := DeduplicateClaims(claims, a.config)

	// Step 3: Build graph
	g := NewGraph(docID)

	// Add claims
	for _, claim := range deduped {
		g.AddClaim(claim)
	}

	// Apply duplicate mapping
	MergeDuplicates(g, duplicateMap)

	// Step 4: Add relations (with updated claim references)
	for _, rel := range relations {
		sourceID := rel.ClaimID
		targetID := extractTargetFromRelation(rel)

		// Update references if they point to duplicates
		if canonical, ok := duplicateMap[sourceID]; ok {
			sourceID = canonical
		}
		if canonical, ok := duplicateMap[targetID]; ok {
			targetID = canonical
		}

		// Skip if either claim doesn't exist in graph
		if _, ok := g.Claims[sourceID]; !ok {
			continue
		}
		if targetID != "" {
			if _, ok := g.Claims[targetID]; !ok {
				continue
			}
		}

		// Recompute relation ID if configured
		if a.config.RecomputeIDs && targetID != "" {
			direction := extractDirection(rel)
			rel.RelationID = normalize.ComputeRelationID(sourceID, targetID, rel.Verb, direction)
		}

		g.AddRelation(rel, sourceID, targetID, extractDirection(rel))
	}

	// Step 5: Detect conflicts
	if a.config.ConflictDetectionEnabled {
		// Convert claims back to slice for conflict detection
		claimSlice := make([]models.Claim, 0, len(g.Claims))
		for _, node := range g.Claims {
			claimSlice = append(claimSlice, node.Claim)
		}

		conflicts := DetectConflicts(claimSlice, a.config)
		for _, conflict := range conflicts {
			g.AddConflict(conflict)
		}
	}

	// Step 6: Compute stats
	g.ComputeStats()

	return AssemblyResult{
		Graph:        g,
		DuplicateMap: duplicateMap,
	}
}

// AssembleFromNodes builds a graph from pre-processed claim nodes.
// Use this when claims already have correct IDs and deduplication is not needed.
func (a *Assembler) AssembleFromNodes(docID string, nodes []*ClaimNode, relations []models.Relation) *Graph {
	g := NewGraph(docID)

	for _, node := range nodes {
		g.Claims[node.ClaimID] = node
	}

	for _, rel := range relations {
		sourceID := rel.ClaimID
		targetID := extractTargetFromRelation(rel)
		direction := extractDirection(rel)

		if _, ok := g.Claims[sourceID]; !ok {
			continue
		}
		if targetID != "" {
			if _, ok := g.Claims[targetID]; !ok {
				continue
			}
		}

		g.AddRelation(rel, sourceID, targetID, direction)
	}

	g.ComputeStats()
	return g
}

// recomputeClaimIDs regenerates claim IDs using the v2.2 algorithm.
func (a *Assembler) recomputeClaimIDs(docID string, claims []models.Claim) []models.Claim {
	result := make([]models.Claim, len(claims))

	for i, claim := range claims {
		result[i] = claim

		// Store canonical forms
		result[i].CanonicalClaimText = normalize.CanonicalClaimText(claim.ClaimText)
		result[i].CanonicalEvidence = normalize.CanonicalEvidenceQuote(claim.Evidence)

		// Compute v2.2 ID
		result[i].ClaimID = normalize.ComputeClaimID(docID, claim.ClaimText, claim.Evidence)
	}

	return result
}

// extractTargetFromRelation determines the target claim ID from a relation.
//
// The current relation model uses Subject/Object, so we need to determine
// which is the "target" based on direction.
func extractTargetFromRelation(rel models.Relation) string {
	// For now, use Object as target
	// In the future, this might be enhanced based on relation structure
	return rel.Object
}

// extractDirection determines the direction from relation metadata.
func extractDirection(rel models.Relation) string {
	// Default to forward direction
	// Could be enhanced to parse from relation metadata
	return "->"
}

// AssembleMultiDoc builds a graph from multiple documents.
func (a *Assembler) AssembleMultiDoc(docClaims map[string][]models.Claim, docRelations map[string][]models.Relation) *Graph {
	g := NewGraph("")

	allClaims := make([]models.Claim, 0)
	allRelations := make([]models.Relation, 0)

	// Collect all claims and relations
	for docID, claims := range docClaims {
		if a.config.RecomputeIDs {
			claims = a.recomputeClaimIDs(docID, claims)
		}
		allClaims = append(allClaims, claims...)
	}

	for _, relations := range docRelations {
		allRelations = append(allRelations, relations...)
	}

	// Deduplicate across all documents
	deduped, duplicateMap := DeduplicateClaims(allClaims, a.config)

	// Add claims
	for _, claim := range deduped {
		g.AddClaim(claim)
	}

	// Apply duplicate mapping
	MergeDuplicates(g, duplicateMap)

	// Add relations
	for _, rel := range allRelations {
		sourceID := rel.ClaimID
		targetID := extractTargetFromRelation(rel)

		if canonical, ok := duplicateMap[sourceID]; ok {
			sourceID = canonical
		}
		if canonical, ok := duplicateMap[targetID]; ok {
			targetID = canonical
		}

		if _, ok := g.Claims[sourceID]; !ok {
			continue
		}
		if targetID != "" {
			if _, ok := g.Claims[targetID]; !ok {
				continue
			}
		}

		g.AddRelation(rel, sourceID, targetID, extractDirection(rel))
	}

	// Detect conflicts
	if a.config.ConflictDetectionEnabled {
		claimSlice := make([]models.Claim, 0, len(g.Claims))
		for _, node := range g.Claims {
			claimSlice = append(claimSlice, node.Claim)
		}
		conflicts := DetectConflicts(claimSlice, a.config)
		for _, conflict := range conflicts {
			g.AddConflict(conflict)
		}
	}

	g.ComputeStats()
	return g
}

// QuickAssemble is a convenience function for simple graph assembly with defaults.
func QuickAssemble(docID string, claims []models.Claim, relations []models.Relation) *Graph {
	assembler := NewAssembler(DefaultAssemblyConfig())
	return assembler.Assemble(docID, claims, relations)
}
