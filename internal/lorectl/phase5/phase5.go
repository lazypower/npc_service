package phase5

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"npc_service/internal/lorectl/graph"
	"npc_service/internal/lorectl/models"
	"npc_service/internal/lorectl/phase3"
	"npc_service/internal/lorectl/phase4"
)

// RunPhase5 executes the full Phase 5 pipeline:
// 1. Load resolved entities from Phase 4
// 2. Load claims from workspace
// 3. Load relations from workspace
// 4. Link claims to entities
// 5. Assemble graph with deduplication and conflict detection
// 6. Add entity nodes and relations
// 7. Write output
func RunPhase5(entities []phase4.ResolvedEntity, claims []models.Claim, relations []models.Relation, cfg Config) (*KnowledgeGraph, BuildStats, error) {
	stats := BuildStats{
		InputEntities:  len(entities),
		InputClaims:    len(claims),
		InputRelations: len(relations),
	}

	// Create entity linker
	linker := NewEntityLinker(entities)

	// Link claims to entities
	claimLinks := linker.LinkClaims(claims)
	relationLinks := linker.LinkRelations(relations)

	// Combine links
	allLinks := append(claimLinks, relationLinks...)
	stats.EntityLinksAdded = len(allLinks)

	// Build link indexes
	linkIndex := BuildLinkIndex(allLinks)
	entityRefIndex := BuildEntityRefIndex(allLinks)

	// Derive entity relations
	entityRelations := linker.DeriveEntityRelations(relations, linkIndex)

	// Assemble base graph using existing assembler
	assemblerCfg := graph.AssemblyConfig{
		DeduplicationEnabled:     cfg.DeduplicationEnabled,
		ClaimSimilarityThreshold: cfg.ClaimSimilarityThreshold,
		ConflictDetectionEnabled: cfg.ConflictDetectionEnabled,
		RecomputeIDs:             false, // IDs already computed in earlier phases
	}
	assembler := graph.NewAssembler(assemblerCfg)
	assemblyResult := assembler.AssembleWithMetadata("", claims, relations)
	baseGraph := assemblyResult.Graph

	// Remap entity links to use canonical claim IDs after deduplication
	// This ensures ClaimRefs point to claims that exist in the graph
	if len(assemblyResult.DuplicateMap) > 0 {
		allLinks = remapEntityLinks(allLinks, assemblyResult.DuplicateMap)
		// Rebuild indexes with remapped links
		linkIndex = BuildLinkIndex(allLinks)
		entityRefIndex = BuildEntityRefIndex(allLinks)
	}

	stats.ClaimsMerged = baseGraph.Stats.DuplicatesMerged
	stats.ConflictsFound = baseGraph.Stats.TotalConflicts

	// Build knowledge graph with entities
	kg := &KnowledgeGraph{
		Graph:         baseGraph,
		SchemaVersion: SchemaVersion,
		GraphID:       generateGraphID(entities, claims, relations),
		Provenance: GraphProvenance{
			RunID:          GenerateRunID(),
			BuildTimestamp: time.Now().UTC().Format(time.RFC3339),
			LorectlVersion: SchemaVersion,
		},
		Entities:        make(map[string]*EntityNode),
		EntityLinks:     allLinks,
		EntityRelations: entityRelations,
	}

	// Build allow-list index for quick lookup
	allowList := make(map[string]bool)
	for _, id := range cfg.AllowListedEntities {
		allowList[id] = true
	}

	// Build entity-to-relations index for pruning decisions
	entityHasRelation := make(map[string]bool)
	for _, rel := range entityRelations {
		entityHasRelation[rel.SourceEntityID] = true
		entityHasRelation[rel.TargetEntityID] = true
	}

	// Add entity nodes with admission check
	for _, e := range entities {
		claimRefs := entityRefIndex[e.EntityID]

		// Entity Admission Rule:
		// An entity MAY be admitted only if at least one is true:
		// 1. It has ≥1 surviving canonical_fact (claim ref resolves in graph)
		// 2. OR it has ≥1 surviving relation
		// 3. OR it is explicitly allow-listed
		if cfg.EntityPruningEnabled {
			survivingFacts := countSurvivingFacts(claimRefs, kg.Claims)
			hasRelation := entityHasRelation[e.EntityID]
			isAllowListed := allowList[e.EntityID]

			if survivingFacts == 0 && !hasRelation && !isAllowListed {
				stats.EntitiesPruned++
				continue // Entity does not earn existence
			}
		}

		node := &EntityNode{
			ResolvedEntity: e,
			ClaimRefs:      claimRefs,
		}

		// Collect related entities
		relatedSet := make(map[string]bool)
		for _, rel := range entityRelations {
			if rel.SourceEntityID == e.EntityID {
				relatedSet[rel.TargetEntityID] = true
			}
			if rel.TargetEntityID == e.EntityID {
				relatedSet[rel.SourceEntityID] = true
			}
		}
		for relatedID := range relatedSet {
			node.RelatedEntities = append(node.RelatedEntities, relatedID)
		}

		kg.Entities[e.EntityID] = node
	}

	// Compute extended stats
	kg.ExtendedStats = computeExtendedStats(kg)

	stats.OutputClaims = len(kg.Claims)
	stats.OutputRelations = len(kg.Relations)
	stats.OutputEntities = len(kg.Entities)

	return kg, stats, nil
}

// GenerateRunID creates a unique run identifier.
func GenerateRunID() string {
	timestamp := time.Now().UTC().Format("20060102T150405Z")
	randomBytes := make([]byte, 4)
	nano := time.Now().UnixNano()
	randomBytes[0] = byte(nano >> 24)
	randomBytes[1] = byte(nano >> 16)
	randomBytes[2] = byte(nano >> 8)
	randomBytes[3] = byte(nano)
	hash := sha256.Sum256(randomBytes)
	return fmt.Sprintf("%s-%s", timestamp, hex.EncodeToString(hash[:4]))
}

// generateGraphID creates a deterministic ID for the graph.
func generateGraphID(entities []phase4.ResolvedEntity, claims []models.Claim, relations []models.Relation) string {
	h := sha256.New()

	// Hash entity IDs
	for _, e := range entities {
		h.Write([]byte(e.EntityID))
	}

	// Hash claim IDs
	for _, c := range claims {
		h.Write([]byte(c.ClaimID))
	}

	// Hash relation IDs
	for _, r := range relations {
		h.Write([]byte(r.RelationID))
	}

	return hex.EncodeToString(h.Sum(nil)[:16])
}

// computeExtendedStats calculates extended statistics.
func computeExtendedStats(kg *KnowledgeGraph) ExtendedGraphStats {
	stats := ExtendedGraphStats{
		GraphStats:       kg.Stats,
		TotalEntities:    len(kg.Entities),
		TotalEntityLinks: len(kg.EntityLinks),
		EntityTypes:      make(map[string]int),
	}

	for _, e := range kg.Entities {
		stats.EntityTypes[e.Type]++
		if len(e.ClaimRefs) > 0 {
			stats.EntitiesWithRefs++
		} else {
			stats.OrphanEntities++
		}
	}

	return stats
}

// WriteGraphOutput writes the Phase 5 output files.
func WriteGraphOutput(kg *KnowledgeGraph, stats BuildStats, outputDir string, formats []string) error {
	// Write main graph JSON
	output := GraphOutput{
		SchemaVersion: SchemaVersion,
		Graph:         kg,
		BuildStats:    stats,
	}

	data, err := json.MarshalIndent(output, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal graph: %w", err)
	}

	outputPath := filepath.Join(outputDir, GraphFilename)
	tmpPath := outputPath + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0644); err != nil {
		return fmt.Errorf("write temp file: %w", err)
	}
	if err := os.Rename(tmpPath, outputPath); err != nil {
		os.Remove(tmpPath)
		return fmt.Errorf("rename temp file: %w", err)
	}

	// Write additional export formats
	for _, format := range formats {
		if format == "json" {
			continue // Already written
		}

		var exportData []byte
		var ext string

		switch format {
		case "dot":
			exportData = []byte(kg.ToDOT())
			ext = ".dot"
		case "mermaid":
			exportData = []byte(kg.ToMermaid())
			ext = ".mermaid"
		case "summary":
			exportData = []byte(kg.Summary())
			ext = ".summary.txt"
		case "csv":
			nodes, edges, err := kg.ToCSV()
			if err != nil {
				continue
			}
			// Write separate files
			nodesPath := filepath.Join(outputDir, "graph_nodes.csv")
			edgesPath := filepath.Join(outputDir, "graph_edges.csv")
			os.WriteFile(nodesPath, nodes, 0644)
			os.WriteFile(edgesPath, edges, 0644)
			continue
		default:
			continue
		}

		if exportData != nil {
			exportPath := filepath.Join(outputDir, "graph"+ext)
			os.WriteFile(exportPath, exportData, 0644)
		}
	}

	return nil
}

// ReadGraphOutput reads a Phase 5 output file.
func ReadGraphOutput(inputPath string) (*GraphOutput, error) {
	data, err := os.ReadFile(inputPath)
	if err != nil {
		return nil, fmt.Errorf("read file: %w", err)
	}

	var output GraphOutput
	if err := json.Unmarshal(data, &output); err != nil {
		return nil, fmt.Errorf("unmarshal graph: %w", err)
	}

	return &output, nil
}

// LoadInputsFromWorkspace loads all inputs needed for Phase 5.
func LoadInputsFromWorkspace(workspaceDir string) ([]phase4.ResolvedEntity, []models.Claim, []models.Relation, error) {
	// Load resolved entities from Phase 4
	resolvedPath := filepath.Join(workspaceDir, phase4.ResolvedEntitiesFilename)
	resolvedOutput, err := phase4.ReadResolvedEntitiesOutput(resolvedPath)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("load resolved entities: %w", err)
	}

	// Load claims from Phase 3 (which includes all claims from Phase 1)
	claims, err := loadAllClaims(workspaceDir)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("load claims: %w", err)
	}

	// Load relations from Phase 2
	relations, err := phase3.LoadRelationsFromWorkspace(workspaceDir)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("load relations: %w", err)
	}

	return resolvedOutput.Entities, claims, relations, nil
}

// loadAllClaims loads all claims from the workspace.
func loadAllClaims(workspaceDir string) ([]models.Claim, error) {
	return phase3.LoadClaimsFromWorkspace(workspaceDir)
}

// GetEntityByID finds an entity by ID in the knowledge graph.
func (kg *KnowledgeGraph) GetEntityByID(entityID string) *EntityNode {
	return kg.Entities[entityID]
}

// GetEntityByName finds an entity by canonical name.
func (kg *KnowledgeGraph) GetEntityByName(name string) *EntityNode {
	normalized := normalizeForMatching(name)
	for _, e := range kg.Entities {
		if normalizeForMatching(e.CanonicalName) == normalized {
			return e
		}
	}
	return nil
}

// GetEntitiesByType returns all entities of a given type.
func (kg *KnowledgeGraph) GetEntitiesByType(entityType string) []*EntityNode {
	var result []*EntityNode
	for _, e := range kg.Entities {
		if e.Type == entityType {
			result = append(result, e)
		}
	}
	return result
}

// GetClaimsForEntity returns all claims that reference an entity.
func (kg *KnowledgeGraph) GetClaimsForEntity(entityID string) []*graph.ClaimNode {
	entity := kg.Entities[entityID]
	if entity == nil {
		return nil
	}

	var claims []*graph.ClaimNode
	for _, claimID := range entity.ClaimRefs {
		if claim := kg.Claims[claimID]; claim != nil {
			claims = append(claims, claim)
		}
	}
	return claims
}

// GetRelatedEntities returns entities related to the given entity.
func (kg *KnowledgeGraph) GetRelatedEntities(entityID string) []*EntityNode {
	entity := kg.Entities[entityID]
	if entity == nil {
		return nil
	}

	var related []*EntityNode
	for _, relatedID := range entity.RelatedEntities {
		if e := kg.Entities[relatedID]; e != nil {
			related = append(related, e)
		}
	}
	return related
}

// ExtendedSummary returns a text summary including entity information.
func (kg *KnowledgeGraph) ExtendedSummary() string {
	summary := kg.Summary()

	summary += "\n=== Entities ===\n\n"
	summary += fmt.Sprintf("Total Entities: %d\n", kg.ExtendedStats.TotalEntities)
	summary += fmt.Sprintf("Entity Links: %d\n", kg.ExtendedStats.TotalEntityLinks)
	summary += fmt.Sprintf("Entities with Claims: %d\n", kg.ExtendedStats.EntitiesWithRefs)
	summary += fmt.Sprintf("Orphan Entities: %d\n", kg.ExtendedStats.OrphanEntities)

	summary += "\nEntity Types:\n"
	for t, count := range kg.ExtendedStats.EntityTypes {
		summary += fmt.Sprintf("  %s: %d\n", t, count)
	}

	if len(kg.EntityRelations) > 0 {
		summary += fmt.Sprintf("\nEntity Relations: %d\n", len(kg.EntityRelations))
	}

	return summary
}

// remapEntityLinks updates entity links to use canonical claim IDs.
// This is necessary after deduplication, which may merge duplicate claims
// into a single canonical claim. Without remapping, ClaimRefs would point
// to claim IDs that no longer exist in the graph.
func remapEntityLinks(links []EntityLink, duplicateMap map[string]string) []EntityLink {
	remapped := make([]EntityLink, len(links))
	for i, link := range links {
		remapped[i] = link
		// If this claim was merged into a canonical claim, use the canonical ID
		if canonicalID, ok := duplicateMap[link.ClaimID]; ok {
			remapped[i].ClaimID = canonicalID
		}
	}
	return remapped
}

// countSurvivingFacts counts how many claim refs resolve to actual claims in the graph.
// This is used for entity admission - entities must have ≥1 surviving fact to exist.
func countSurvivingFacts(claimRefs []string, claims map[string]*graph.ClaimNode) int {
	count := 0
	for _, ref := range claimRefs {
		if _, ok := claims[ref]; ok {
			count++
		}
	}
	return count
}
