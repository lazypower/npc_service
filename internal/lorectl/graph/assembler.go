package graph

import (
	"log"
	"strings"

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

	// Step 4: Build entity index and add relations
	entityIndex := buildEntityIndex(g, relations, duplicateMap)

	linked, dropped := 0, 0
	for _, rel := range relations {
		sourceID := rel.ClaimID
		if canonical, ok := duplicateMap[sourceID]; ok {
			sourceID = canonical
		}
		if _, ok := g.Claims[sourceID]; !ok {
			dropped++
			continue
		}

		targetID := resolveTarget(rel, sourceID, entityIndex, g)
		if targetID == "" {
			dropped++
			continue
		}

		if a.config.RecomputeIDs {
			direction := extractDirection(rel)
			rel.RelationID = normalize.ComputeRelationID(sourceID, targetID, rel.Verb, direction)
		}

		g.AddRelation(rel, sourceID, targetID, extractDirection(rel))
		linked++
	}
	if dropped > 0 {
		log.Printf("graph: linked %d relations, dropped %d (no target match)", linked, dropped)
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

	entityIndex := buildEntityIndex(g, relations, nil)

	for _, rel := range relations {
		sourceID := rel.ClaimID
		if _, ok := g.Claims[sourceID]; !ok {
			continue
		}

		targetID := resolveTarget(rel, sourceID, entityIndex, g)
		if targetID == "" {
			continue
		}

		g.AddRelation(rel, sourceID, targetID, extractDirection(rel))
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

// entityIndex maps normalized entity text to the set of claim IDs that mention it.
type entityIndex map[string][]string

// buildEntityIndex scans all relations and claim text to build a reverse map
// from entity mentions to claim IDs. This enables resolving free-text
// Subject/Object fields back to actual claims in the graph.
func buildEntityIndex(g *Graph, relations []models.Relation, duplicateMap map[string]string) entityIndex {
	idx := make(entityIndex)

	// Index entities mentioned in relations (Subject/Object → source claim)
	for _, rel := range relations {
		claimID := rel.ClaimID
		if duplicateMap != nil {
			if canonical, ok := duplicateMap[claimID]; ok {
				claimID = canonical
			}
		}
		if _, ok := g.Claims[claimID]; !ok {
			continue
		}

		subj := normalize.CanonicalClaimText(rel.Subject)
		obj := normalize.CanonicalClaimText(rel.Object)

		idx[subj] = appendUnique(idx[subj], claimID)
		idx[obj] = appendUnique(idx[obj], claimID)
	}

	// Index claim text so claims not sourcing a relation can still be targets
	for _, node := range g.Claims {
		canonical := normalize.CanonicalClaimText(node.ClaimText)
		tokens := strings.Fields(canonical)
		// Register NounNameHint as an entity key
		if node.NounNameHint != "" {
			hint := normalize.CanonicalClaimText(node.NounNameHint)
			idx[hint] = appendUnique(idx[hint], node.ClaimID)
		}
		// Register multi-word subsequences (2-4 tokens) for substring matching
		for width := 2; width <= 4 && width <= len(tokens); width++ {
			for i := 0; i <= len(tokens)-width; i++ {
				phrase := strings.Join(tokens[i:i+width], " ")
				idx[phrase] = appendUnique(idx[phrase], node.ClaimID)
			}
		}
	}

	return idx
}

// resolveTarget finds the best target claim ID for a relation.
// Resolution strategy (in priority order):
//  1. Object text matches an indexed entity exactly
//  2. Object text is a substring of another claim's text
//  3. Subject entity is shared with another claim (co-reference link)
//  4. Token Jaccard fuzzy match on Object text against claim text
func resolveTarget(rel models.Relation, sourceID string, idx entityIndex, g *Graph) string {
	obj := normalize.CanonicalClaimText(rel.Object)
	subj := normalize.CanonicalClaimText(rel.Subject)

	// 1. Direct index lookup — Object text matches an indexed entity
	if candidates, ok := idx[obj]; ok {
		for _, cid := range candidates {
			if cid != sourceID {
				return cid
			}
		}
	}

	// 2. Substring match — Object text appears inside a claim's canonical text
	for _, node := range g.Claims {
		if node.ClaimID == sourceID {
			continue
		}
		canonical := normalize.CanonicalClaimText(node.ClaimText)
		if strings.Contains(canonical, obj) {
			return node.ClaimID
		}
	}

	// 3. Subject co-reference — another claim shares this relation's Subject entity.
	// This links "greybrim station | is | waystation" to "greybrim station | lies south of | mountains"
	// via the shared "greybrim station" Subject.
	if candidates, ok := idx[subj]; ok && len(candidates) > 1 {
		for _, cid := range candidates {
			if cid != sourceID {
				return cid
			}
		}
	}

	// 4. Token Jaccard similarity — fuzzy match against claim text
	const minSimilarity = 0.50
	bestID := ""
	bestScore := 0.0
	for _, node := range g.Claims {
		if node.ClaimID == sourceID {
			continue
		}
		score := normalize.TokenJaccard(obj, node.ClaimText)
		if score > bestScore && score >= minSimilarity {
			bestScore = score
			bestID = node.ClaimID
		}
	}

	return bestID
}

func appendUnique(slice []string, val string) []string {
	for _, s := range slice {
		if s == val {
			return slice
		}
	}
	return append(slice, val)
}

// extractDirection determines the direction from relation metadata.
func extractDirection(rel models.Relation) string {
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
	entityIndex := buildEntityIndex(g, allRelations, duplicateMap)

	for _, rel := range allRelations {
		sourceID := rel.ClaimID
		if canonical, ok := duplicateMap[sourceID]; ok {
			sourceID = canonical
		}
		if _, ok := g.Claims[sourceID]; !ok {
			continue
		}

		targetID := resolveTarget(rel, sourceID, entityIndex, g)
		if targetID == "" {
			continue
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
