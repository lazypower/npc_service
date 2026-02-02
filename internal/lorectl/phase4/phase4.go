package phase4

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"npc_service/internal/lorectl/embedding"
	"npc_service/internal/lorectl/phase3"
)

const (
	// SchemaVersion for Phase 4 outputs
	SchemaVersion = "0.5.0"

	// ResolvedEntitiesFilename is the output filename
	ResolvedEntitiesFilename = "resolved_entities.json"
)

// RunPhase4 executes the full Phase 4 pipeline:
// 1. Load entities from Phase 3
// 2. Compute embeddings (if enabled)
// 3. Cluster by string similarity (within-doc)
// 4. Refine with embedding similarity (cross-doc)
// 5. Merge clusters into resolved entities
func RunPhase4(ctx context.Context, entities []phase3.Entity, embeddingService *embedding.Service, cfg Config) ([]ResolvedEntity, ResolutionStats, error) {
	if len(entities) == 0 {
		return nil, ResolutionStats{}, nil
	}

	resolver := NewResolver(cfg, embeddingService)
	return resolver.ResolveEntities(ctx, entities)
}

// RunPhase4WithoutEmbeddings runs Phase 4 using only string similarity
func RunPhase4WithoutEmbeddings(entities []phase3.Entity, cfg Config) ([]ResolvedEntity, ResolutionStats) {
	return ResolveWithoutEmbeddings(entities, cfg)
}

// GenerateRunID creates a unique run identifier
func GenerateRunID() string {
	timestamp := time.Now().UTC().Format("20060102T150405Z")
	randomBytes := make([]byte, 4)
	// Use current time nanoseconds as pseudo-random
	nano := time.Now().UnixNano()
	randomBytes[0] = byte(nano >> 24)
	randomBytes[1] = byte(nano >> 16)
	randomBytes[2] = byte(nano >> 8)
	randomBytes[3] = byte(nano)
	hash := sha256.Sum256(randomBytes)
	return fmt.Sprintf("%s-%s", timestamp, hex.EncodeToString(hash[:4]))
}

// WriteResolvedEntitiesOutput writes the Phase 4 output file
func WriteResolvedEntitiesOutput(resolved []ResolvedEntity, stats ResolutionStats, outputDir string) error {
	output := ResolvedEntitiesOutput{
		SchemaVersion:   SchemaVersion,
		ResolutionRunID: GenerateRunID(),
		Entities:        resolved,
		Stats:           stats,
	}

	data, err := json.MarshalIndent(output, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal resolved entities: %w", err)
	}

	outputPath := filepath.Join(outputDir, ResolvedEntitiesFilename)

	// Write atomically via temp file
	tmpPath := outputPath + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0644); err != nil {
		return fmt.Errorf("write temp file: %w", err)
	}

	if err := os.Rename(tmpPath, outputPath); err != nil {
		os.Remove(tmpPath)
		return fmt.Errorf("rename temp file: %w", err)
	}

	return nil
}

// ReadResolvedEntitiesOutput reads a Phase 4 output file
func ReadResolvedEntitiesOutput(inputPath string) (*ResolvedEntitiesOutput, error) {
	data, err := os.ReadFile(inputPath)
	if err != nil {
		return nil, fmt.Errorf("read file: %w", err)
	}

	var output ResolvedEntitiesOutput
	if err := json.Unmarshal(data, &output); err != nil {
		return nil, fmt.Errorf("unmarshal resolved entities: %w", err)
	}

	return &output, nil
}

// LoadEntitiesFromPhase3 loads entities from Phase 3 output
func LoadEntitiesFromPhase3(workspaceDir string) ([]phase3.Entity, error) {
	entitiesPath := filepath.Join(workspaceDir, phase3.EntitiesFilename)

	output, err := phase3.ReadEntitiesOutput(entitiesPath)
	if err != nil {
		return nil, fmt.Errorf("read phase 3 output: %w", err)
	}

	return output.Entities, nil
}

// GetResolvedEntityByID finds a resolved entity by ID
func GetResolvedEntityByID(entities []ResolvedEntity, entityID string) *ResolvedEntity {
	for i := range entities {
		if entities[i].EntityID == entityID {
			return &entities[i]
		}
	}
	return nil
}

// GetResolvedEntityByName finds a resolved entity by canonical name
func GetResolvedEntityByName(entities []ResolvedEntity, name string) *ResolvedEntity {
	// Normalize for comparison
	name = normalizeForComparison(name)
	for i := range entities {
		if normalizeForComparison(entities[i].CanonicalName) == name {
			return &entities[i]
		}
	}
	return nil
}

// GetResolvedEntitiesByType filters resolved entities by type
func GetResolvedEntitiesByType(entities []ResolvedEntity, entityType string) []ResolvedEntity {
	var result []ResolvedEntity
	for _, e := range entities {
		if e.Type == entityType {
			result = append(result, e)
		}
	}
	return result
}

// FindMergedInto returns the resolved entity that contains the given original entity ID
func FindMergedInto(entities []ResolvedEntity, originalID string) *ResolvedEntity {
	for i := range entities {
		if entities[i].EntityID == originalID {
			return &entities[i]
		}
		for _, merged := range entities[i].MergedFrom {
			if merged == originalID {
				return &entities[i]
			}
		}
	}
	return nil
}

// normalizeForComparison normalizes a string for comparison
func normalizeForComparison(s string) string {
	// Use the same tokenization as similarity functions
	tokens := tokenize(s)
	return joinTokens(tokens)
}

func joinTokens(tokens []string) string {
	if len(tokens) == 0 {
		return ""
	}
	result := tokens[0]
	for _, t := range tokens[1:] {
		result += " " + t
	}
	return result
}

// ComputeResolutionSummary creates a summary of resolution results
type ResolutionSummary struct {
	TotalResolved     int            `json:"total_resolved"`
	TotalMerged       int            `json:"total_merged"`
	TypeDistribution  map[string]int `json:"type_distribution"`
	LargestCluster    int            `json:"largest_cluster"`
	AverageAliases    float64        `json:"average_aliases"`
}

// ComputeSummary generates summary statistics
func ComputeSummary(entities []ResolvedEntity) ResolutionSummary {
	summary := ResolutionSummary{
		TotalResolved:    len(entities),
		TypeDistribution: make(map[string]int),
	}

	totalAliases := 0
	for _, e := range entities {
		summary.TypeDistribution[e.Type]++
		totalAliases += len(e.Aliases)

		clusterSize := 1 + len(e.MergedFrom)
		if clusterSize > summary.LargestCluster {
			summary.LargestCluster = clusterSize
		}

		if len(e.MergedFrom) > 0 {
			summary.TotalMerged++
		}
	}

	if len(entities) > 0 {
		summary.AverageAliases = float64(totalAliases) / float64(len(entities))
	}

	return summary
}
