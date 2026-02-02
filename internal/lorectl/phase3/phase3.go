package phase3

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"npc_service/internal/lorectl/models"
)

const (
	// SchemaVersion for Phase 3 outputs
	SchemaVersion = "0.5.0"

	// EntitiesFilename is the output filename
	EntitiesFilename = "entities.json"
)

// RunPhase3 executes the full Phase 3 pipeline:
// 1. Collect entity mentions from relations and claims
// 2. Build entity list with context
// 3. Classify entities via LLM
// 4. Return classified entities
func RunPhase3(ctx context.Context, client LLMClient, relations []models.Relation, claims []models.Claim, cfg Config) ([]Entity, error) {
	// Step 1: Collect all entity mentions
	mentionMap := CollectEntityMentions(relations, claims, cfg)

	if len(mentionMap) == 0 {
		return []Entity{}, nil
	}

	// Step 2: Build entity list from mentions
	entities := BuildEntitiesFromMentions(mentionMap, cfg)

	if len(entities) == 0 {
		return []Entity{}, nil
	}

	// Step 3: Classify entities via LLM (or skip if configured)
	classified, err := ClassifyEntities(ctx, client, entities, cfg)
	if err != nil {
		return nil, fmt.Errorf("classify entities: %w", err)
	}

	return classified, nil
}

// RunPhase3WithoutLLM runs Phase 3 without LLM classification
// Useful for testing the collection/deduplication logic
func RunPhase3WithoutLLM(relations []models.Relation, claims []models.Claim, cfg Config) []Entity {
	mentionMap := CollectEntityMentions(relations, claims, cfg)

	if len(mentionMap) == 0 {
		return []Entity{}
	}

	entities := BuildEntitiesFromMentions(mentionMap, cfg)
	return ClassifyWithoutLLM(entities, cfg.DefaultType)
}

// WriteEntitiesOutput writes the Phase 3 output file
func WriteEntitiesOutput(entities []Entity, document string, outputDir string) error {
	output := EntitiesOutput{
		SchemaVersion: SchemaVersion,
		Document:      document,
		Entities:      entities,
	}

	data, err := json.MarshalIndent(output, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal entities: %w", err)
	}

	outputPath := filepath.Join(outputDir, EntitiesFilename)

	// Write atomically via temp file
	tmpPath := outputPath + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0644); err != nil {
		return fmt.Errorf("write temp file: %w", err)
	}

	if err := os.Rename(tmpPath, outputPath); err != nil {
		os.Remove(tmpPath) // Clean up on failure
		return fmt.Errorf("rename temp file: %w", err)
	}

	return nil
}

// ReadEntitiesOutput reads a Phase 3 output file
func ReadEntitiesOutput(inputPath string) (*EntitiesOutput, error) {
	data, err := os.ReadFile(inputPath)
	if err != nil {
		return nil, fmt.Errorf("read file: %w", err)
	}

	var output EntitiesOutput
	if err := json.Unmarshal(data, &output); err != nil {
		return nil, fmt.Errorf("unmarshal entities: %w", err)
	}

	return &output, nil
}

// LoadRelationsFromWorkspace loads all relations from workspace chunks
func LoadRelationsFromWorkspace(workspaceDir string) ([]models.Relation, error) {
	chunksDir := filepath.Join(workspaceDir, "chunks")
	pattern := filepath.Join(chunksDir, "*_relations.json")

	files, err := filepath.Glob(pattern)
	if err != nil {
		return nil, fmt.Errorf("glob relations files: %w", err)
	}

	var allRelations []models.Relation
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", file, err)
		}

		var relArray models.RelationsArray
		if err := json.Unmarshal(data, &relArray); err != nil {
			return nil, fmt.Errorf("unmarshal %s: %w", file, err)
		}

		allRelations = append(allRelations, relArray.Relations...)
	}

	return allRelations, nil
}

// LoadClaimsFromWorkspace loads all claims from workspace chunks
func LoadClaimsFromWorkspace(workspaceDir string) ([]models.Claim, error) {
	chunksDir := filepath.Join(workspaceDir, "chunks")
	pattern := filepath.Join(chunksDir, "*_claims.json")

	files, err := filepath.Glob(pattern)
	if err != nil {
		return nil, fmt.Errorf("glob claims files: %w", err)
	}

	var allClaims []models.Claim
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", file, err)
		}

		var claimArray models.ClaimsArray
		if err := json.Unmarshal(data, &claimArray); err != nil {
			return nil, fmt.Errorf("unmarshal %s: %w", file, err)
		}

		allClaims = append(allClaims, claimArray.Claims...)
	}

	return allClaims, nil
}

// EntityStats contains summary statistics for Phase 3 output
type EntityStats struct {
	TotalEntities    int            `json:"total_entities"`
	TotalMentions    int            `json:"total_mentions"`
	TypeCounts       map[string]int `json:"type_counts"`
	ConfidenceCounts map[string]int `json:"confidence_counts"`
	AvgMentions      float64        `json:"avg_mentions_per_entity"`
}

// ComputeStats calculates statistics for a set of entities
func ComputeStats(entities []Entity) EntityStats {
	stats := EntityStats{
		TotalEntities:    len(entities),
		TypeCounts:       make(map[string]int),
		ConfidenceCounts: make(map[string]int),
	}

	totalMentions := 0
	for _, e := range entities {
		stats.TypeCounts[string(e.Type)]++
		stats.ConfidenceCounts[e.ClassificationConfidence]++
		totalMentions += len(e.Mentions)
	}

	stats.TotalMentions = totalMentions
	if len(entities) > 0 {
		stats.AvgMentions = float64(totalMentions) / float64(len(entities))
	}

	return stats
}

// GetEntitiesByType filters entities by type
func GetEntitiesByType(entities []Entity, entityType EntityType) []Entity {
	var result []Entity
	for _, e := range entities {
		if e.Type == entityType {
			result = append(result, e)
		}
	}
	return result
}

// GetEntityByID finds an entity by its ID
func GetEntityByID(entities []Entity, entityID string) *Entity {
	for i := range entities {
		if entities[i].EntityID == entityID {
			return &entities[i]
		}
	}
	return nil
}

// GetEntityByName finds an entity by canonical name
func GetEntityByName(entities []Entity, name string) *Entity {
	canonical := canonicalizeEntityName(name)
	for i := range entities {
		if entities[i].CanonicalName == canonical {
			return &entities[i]
		}
	}
	return nil
}
