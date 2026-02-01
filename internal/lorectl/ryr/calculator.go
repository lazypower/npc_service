package ryr

import (
	"npc_service/internal/lorectl/models"
)

// Calculator computes Relation Yield Ratio
type Calculator struct {
	MinRYR        float64 // Minimum acceptable RYR
	RetryAttempts int     // Max retry attempts on low RYR
}

// NewCalculator creates RYR calculator with config
func NewCalculator(minRYR float64, retryAttempts int) *Calculator {
	return &Calculator{
		MinRYR:        minRYR,
		RetryAttempts: retryAttempts,
	}
}

// ComputeRYR calculates RYR = relations_count / claims_count
// Returns: RYR value, passed (bool), metadata
func (c *Calculator) ComputeRYR(chunkID string, claims []models.Claim, relations []models.Relation) *models.RYRMetadata {
	claimsCount := len(claims)
	relationsCount := len(relations)

	// Handle edge case: zero claims
	var ryr float64
	if claimsCount == 0 {
		ryr = 0.0 // No claims = no relations expected
	} else {
		ryr = float64(relationsCount) / float64(claimsCount)
	}

	passed := ryr >= c.MinRYR || claimsCount == 0 // Zero claims always pass

	return &models.RYRMetadata{
		ChunkID:        chunkID,
		ClaimsCount:    claimsCount,
		RelationsCount: relationsCount,
		RYR:            ryr,
		Threshold:      c.MinRYR,
		Passed:         passed,
		Attempts:       1, // Initial attempt
		LowConfidence:  false,
	}
}

// InterpretRYR provides human-readable interpretation
func InterpretRYR(ryr float64) string {
	switch {
	case ryr < 0.05:
		return "catastrophic under-extraction"
	case ryr < 0.15:
		return "suspiciously low"
	case ryr < 0.30:
		return "typical descriptive text"
	case ryr < 0.60:
		return "high-quality relation extraction"
	default:
		return "potential hallucination or over-linking"
	}
}
