package loreengine

import (
	"context"
	"fmt"
	"log"

	"npc_service/internal/lorectl/embedding"
)

// Export runs the full export pipeline: load graph → convert → write.
func Export(workspaceDir string, cfg ExportConfig) (ExportStats, error) {
	return ExportWithEmbedding(context.Background(), workspaceDir, cfg, nil)
}

// ExportWithEmbedding runs the full export pipeline with optional embedding generation.
func ExportWithEmbedding(ctx context.Context, workspaceDir string, cfg ExportConfig, embeddingSvc *embedding.Service) (ExportStats, error) {
	// Load graph from workspace
	log.Printf("Loading graph from %s...", workspaceDir)
	kg, err := LoadGraph(workspaceDir)
	if err != nil {
		return ExportStats{}, fmt.Errorf("load graph: %w", err)
	}

	if kg.Entities == nil || len(kg.Entities) == 0 {
		return ExportStats{}, fmt.Errorf("no entities in graph")
	}

	log.Printf("Found %d entities in graph", len(kg.Entities))

	// Convert to loreengine format
	converter := NewConverter(cfg)
	if embeddingSvc != nil {
		converter.WithEmbeddingService(embeddingSvc)
	}
	entities, stats := converter.Convert(kg)

	if len(entities) == 0 {
		return stats, fmt.Errorf("no entities to export (all skipped)")
	}

	// Validate all entities before writing - fail fast on invalid entities
	validationErrs := ValidateEntities(entities)
	if len(validationErrs) > 0 {
		for _, err := range validationErrs {
			log.Printf("Validation error: %v", err)
			stats.Errors = append(stats.Errors, err.Error())
		}
		return stats, fmt.Errorf("validation failed: %d invalid entities (see errors above)", len(validationErrs))
	}

	// Write to output directory
	writer := NewWriter(cfg.OutputDir)

	log.Printf("Writing %d entities to %s...", len(entities), cfg.OutputDir)
	if err := writer.WriteAll(entities); err != nil {
		return stats, fmt.Errorf("write entities: %w", err)
	}

	// Write index file
	if err := writer.WriteIndex(entities); err != nil {
		log.Printf("Warning: failed to write index: %v", err)
		stats.Errors = append(stats.Errors, fmt.Sprintf("write index: %v", err))
	}

	// Generate embedding index if configured
	if cfg.GenerateEmbeddingIndex && embeddingSvc != nil {
		embCount, err := converter.GenerateEmbeddingIndex(ctx, entities)
		if err != nil {
			log.Printf("Warning: failed to generate embedding index: %v", err)
			stats.Errors = append(stats.Errors, fmt.Sprintf("embedding index: %v", err))
		} else {
			stats.EmbeddingsGenerated = embCount
		}
	}

	return stats, nil
}

// ExportWithDefaults runs export with default configuration.
func ExportWithDefaults(workspaceDir, outputDir, world string) (ExportStats, error) {
	cfg := DefaultExportConfig()
	if outputDir != "" {
		cfg.OutputDir = outputDir
	}
	if world != "" {
		cfg.World = world
	}

	return Export(workspaceDir, cfg)
}
