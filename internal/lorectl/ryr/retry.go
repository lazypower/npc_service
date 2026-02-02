package ryr

import (
	"context"
	"log"
	"npc_service/internal/lorectl/models"
)

// LLMClient interface for Phase 2 retry
type LLMClient interface {
	Generate(ctx context.Context, prompt string) (string, error)
}

// RetryPhase2 retries Phase 2 extraction on low RYR
// Returns: final relations, RYR metadata, error
func (c *Calculator) RetryPhase2(
	ctx context.Context,
	client LLMClient,
	chunk models.Chunk,
	claims []models.Claim,
	initialRelations []models.Relation,
	phase2Func func(context.Context, LLMClient, models.Chunk, []models.Claim) ([]models.Relation, error),
) ([]models.Relation, *models.RYRMetadata, error) {

	// Compute initial RYR
	ryrMeta := c.ComputeRYR(chunk.ChunkID, claims, initialRelations)

	// If passed, return immediately
	if ryrMeta.Passed {
		return initialRelations, ryrMeta, nil
	}

	// Log warning
	log.Printf("WARNING: Low relation yield detected (RYR=%.3f, threshold=%.3f). Retrying Phase 2 (attempt 1/%d).",
		ryrMeta.RYR, c.MinRYR, c.RetryAttempts)

	// Retry loop
	relations := initialRelations
	for attempt := 2; attempt <= c.RetryAttempts; attempt++ {
		// Retry Phase 2
		retryRelations, err := phase2Func(ctx, client, chunk, claims)
		if err != nil {
			log.Printf("WARNING: Phase 2 retry attempt %d/%d failed: %v", attempt, c.RetryAttempts, err)
			continue
		}

		// Recompute RYR
		ryrMeta = c.ComputeRYR(chunk.ChunkID, claims, retryRelations)
		ryrMeta.Attempts = attempt

		// Check if passed
		if ryrMeta.Passed {
			log.Printf("INFO: Phase 2 retry succeeded (RYR=%.3f, attempt %d/%d).", ryrMeta.RYR, attempt, c.RetryAttempts)
			return retryRelations, ryrMeta, nil
		}

		log.Printf("WARNING: Low relation yield persists (RYR=%.3f). Retrying (attempt %d/%d).",
			ryrMeta.RYR, attempt, c.RetryAttempts)

		relations = retryRelations
	}

	// Exhausted retries
	log.Printf("WARNING: Phase 2 completed but relation yield remained low (RYR=%.3f after %d attempts). Marking chunk as low-confidence Phase 2.",
		ryrMeta.RYR, c.RetryAttempts)

	ryrMeta.LowConfidence = true
	return relations, ryrMeta, nil
}
