package loreengine

import (
	"context"
	"fmt"
	"log"
	"path/filepath"
	"sort"

	"npc_service/internal/lorectl/embedding"
	"npc_service/internal/lorectl/export/loreengine/embindex"
	"npc_service/internal/lorectl/graph"
	"npc_service/internal/lorectl/phase5"
)

// Converter transforms a Phase 5 KnowledgeGraph into loreengine Entity files.
type Converter struct {
	config       ExportConfig
	embeddingSvc *embedding.Service
}

// NewConverter creates a new converter with the given config.
func NewConverter(cfg ExportConfig) *Converter {
	return &Converter{config: cfg}
}

// WithEmbeddingService configures the converter to generate an embedding index.
func (c *Converter) WithEmbeddingService(svc *embedding.Service) *Converter {
	c.embeddingSvc = svc
	return c
}

// Convert transforms a KnowledgeGraph into a slice of loreengine Entities.
func (c *Converter) Convert(kg *phase5.KnowledgeGraph) ([]Entity, ExportStats) {
	stats := ExportStats{}

	var entities []Entity

	for graphID, entityNode := range kg.Entities {
		// Skip orphan entities if configured
		if !c.config.IncludeOrphans && len(entityNode.ClaimRefs) == 0 {
			stats.EntitiesSkipped++
			continue
		}

		// Skip garbage entities (LLM extraction noise)
		if IsGarbageEntity(entityNode.CanonicalName) {
			stats.EntitiesSkipped++
			continue
		}

		entity, factCount := c.convertEntity(graphID, entityNode, kg)

		// Safety net: skip entities with no facts (should be pruned in Phase 5)
		// This catches any that slip through due to unresolved claim refs
		if factCount == 0 {
			log.Printf("Skipping entity %q: no facts (safety net - should be pruned upstream)", entity.ID)
			stats.EntitiesSkipped++
			continue
		}

		entities = append(entities, entity)

		stats.EntitiesExported++
		stats.FactsExported += factCount
	}

	// Process entity relations
	for _, entRel := range kg.EntityRelations {
		c.addRelationToEntity(entRel, entities, kg)
		stats.RelationsExported++
	}

	// Sort entities by ID for deterministic output
	sort.Slice(entities, func(i, j int) bool {
		return entities[i].ID < entities[j].ID
	})

	return entities, stats
}

// GenerateEmbeddingIndex creates an embeddings.idx file for the given entities.
// This should be called after Convert() with the converted entities.
func (c *Converter) GenerateEmbeddingIndex(ctx context.Context, entities []Entity) (int, error) {
	if c.embeddingSvc == nil {
		return 0, fmt.Errorf("embedding service not configured")
	}

	if !c.config.GenerateEmbeddingIndex {
		return 0, nil
	}

	// Collect all facts with their IDs and texts
	type factInfo struct {
		graphClaimID string
		text         string
	}

	var facts []factInfo
	for _, entity := range entities {
		for _, fact := range entity.CanonicalFacts {
			if fact.GraphClaimID != "" && fact.Text != "" {
				facts = append(facts, factInfo{
					graphClaimID: fact.GraphClaimID,
					text:         fact.Text,
				})
			}
		}
	}

	if len(facts) == 0 {
		log.Printf("No facts to embed")
		return 0, nil
	}

	log.Printf("Generating embeddings for %d facts...", len(facts))

	// Extract texts for batch embedding
	texts := make([]string, len(facts))
	for i, f := range facts {
		texts[i] = f.text
	}

	// Batch embed all texts
	embeddings, err := c.embeddingSvc.EmbedBatch(ctx, texts)
	if err != nil {
		return 0, fmt.Errorf("embed facts: %w", err)
	}

	// Create the index writer
	indexPath := filepath.Join(c.config.OutputDir, "embeddings.idx")
	cfg := embindex.IndexConfig{
		ModelName:    c.embeddingSvc.ModelID(),
		ModelVersion: c.config.EmbeddingModelVersion,
		Dimensions:   c.embeddingSvc.Dimensions(),
		Fingerprint:  c.embeddingSvc.Fingerprint(),
	}

	writer, err := embindex.NewWriter(indexPath, cfg)
	if err != nil {
		return 0, fmt.Errorf("create index writer: %w", err)
	}

	// Write all entries
	for i, f := range facts {
		if err := writer.WriteEntry(f.graphClaimID, embeddings[i]); err != nil {
			writer.Close()
			return 0, fmt.Errorf("write entry %s: %w", f.graphClaimID, err)
		}
	}

	if err := writer.Close(); err != nil {
		return 0, fmt.Errorf("close index writer: %w", err)
	}

	log.Printf("Wrote embedding index with %d entries to %s", len(facts), indexPath)
	return len(facts), nil
}

// convertEntity converts a single EntityNode to a loreengine Entity.
func (c *Converter) convertEntity(graphID string, node *phase5.EntityNode, kg *phase5.KnowledgeGraph) (Entity, int) {
	// Normalize canonical_name to slug ID
	slugID := NormalizeEntityID(node.CanonicalName)

	// Use display_name for Name, fallback to canonical_name
	// Clean LLM pollution (angle brackets, etc.)
	displayName := node.DisplayName
	if displayName == "" {
		displayName = node.CanonicalName
	}
	displayName = CleanDisplayName(displayName)

	// Map type to domain
	domain := DomainFromCategory(node.Type)

	// Collect and dedupe claim refs
	claimRefs := DedupeStrings(node.ClaimRefs)

	// Build canonical facts from claims
	facts := c.buildFacts(slugID, claimRefs, kg)

	// Build summary
	summary := EntitySummary{
		OneLiner:  GenerateOneLiner(facts, displayName),
		Paragraph: GenerateParagraph(facts, 5),
	}

	// Collect source documents from provenance
	var sourceDocs []string
	if kg.Provenance.DocumentsProcessed != nil {
		sourceDocs = kg.Provenance.DocumentsProcessed
	}
	// Also include documents from the entity if available
	if len(node.Documents) > 0 {
		sourceDocs = append(sourceDocs, node.Documents...)
		sourceDocs = DedupeStrings(sourceDocs)
	}

	entity := Entity{
		ID:              slugID,
		Name:            displayName,
		World:           c.config.World,
		Domain:          domain,
		Category:        node.Type,
		Summary:         summary,
		CanonicalFacts:  facts,
		GraphEntityID:   graphID,
		SourceDocuments: sourceDocs,
		Tags:            []string{"auto-generated"},
	}

	return entity, len(facts)
}

// buildFacts converts claim references to CanonicalFacts.
func (c *Converter) buildFacts(entitySlug string, claimRefs []string, kg *phase5.KnowledgeGraph) []CanonicalFact {
	var facts []CanonicalFact
	unresolved := 0

	for i, claimID := range claimRefs {
		claim, ok := kg.Claims[claimID]
		if !ok {
			unresolved++
			continue
		}

		factID := fmt.Sprintf("%s-%03d", entitySlug, i+1)

		// Phase 10.3: Use claim tier with public fallback
		tier := claim.Tier
		if tier == "" {
			tier = "public"
		}

		fact := CanonicalFact{
			ID:           factID,
			Text:         claim.ClaimText,
			Tier:         tier,
			GraphClaimID: claimID,
		}

		facts = append(facts, fact)
	}

	// Warn about unresolved claims - helps diagnose graph inconsistencies
	if unresolved > 0 {
		log.Printf("Warning: entity %q has %d unresolved claim refs (%d resolved)", entitySlug, unresolved, len(facts))
	}

	return facts
}

// addRelationToEntity adds entity relations to the appropriate entity.
func (c *Converter) addRelationToEntity(rel phase5.EntityRelation, entities []Entity, kg *phase5.KnowledgeGraph) {
	// Find source entity
	for i := range entities {
		if entities[i].GraphEntityID == rel.SourceEntityID {
			// Look up target entity info
			targetNode, ok := kg.Entities[rel.TargetEntityID]
			if !ok {
				continue
			}

			// Skip relations to garbage entities
			if IsGarbageEntity(targetNode.CanonicalName) {
				continue
			}

			targetSlug := NormalizeEntityID(targetNode.CanonicalName)

			// Clean relation type (remove angle brackets, etc.)
			relationType := CleanDisplayName(rel.RelationType)

			relatedEntity := RelatedEntity{
				Type:          relationType,
				ID:            targetSlug,
				Relation:      relationType,
				GraphEntityID: rel.TargetEntityID,
			}

			entities[i].Relations.Related = append(entities[i].Relations.Related, relatedEntity)
			break
		}
	}
}

// EntityLink helpers for building entity-claim associations
type claimEntityLink struct {
	ClaimID  string
	EntityID string
	Role     string
}

// BuildEntityIndex creates a lookup from graph entity ID to entity index.
func BuildEntityIndex(entities []Entity) map[string]int {
	idx := make(map[string]int)
	for i, e := range entities {
		idx[e.GraphEntityID] = i
	}
	return idx
}

// LoadGraph loads a Phase 5 graph from the workspace.
func LoadGraph(workspaceDir string) (*phase5.KnowledgeGraph, error) {
	graphPath := fmt.Sprintf("%s/%s", workspaceDir, phase5.GraphFilename)
	output, err := phase5.ReadGraphOutput(graphPath)
	if err != nil {
		return nil, fmt.Errorf("load graph: %w", err)
	}

	if output.Graph == nil {
		return nil, fmt.Errorf("graph is nil in output")
	}

	// Ensure embedded Graph is initialized
	if output.Graph.Graph == nil {
		output.Graph.Graph = &graph.Graph{
			Claims:    make(map[string]*graph.ClaimNode),
			Relations: make(map[string]*graph.RelationEdge),
		}
	}

	return output.Graph, nil
}
