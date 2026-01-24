package ryr

import (
	"npc_service/internal/lorectl/models"
	"testing"
)

func TestComputeRYR(t *testing.T) {
	calc := NewCalculator(0.10, 3)

	tests := []struct {
		name           string
		claimsCount    int
		relationsCount int
		expectedRYR    float64
		expectedPass   bool
	}{
		{
			name:           "high RYR",
			claimsCount:    10,
			relationsCount: 5,
			expectedRYR:    0.5,
			expectedPass:   true,
		},
		{
			name:           "low RYR",
			claimsCount:    10,
			relationsCount: 0,
			expectedRYR:    0.0,
			expectedPass:   false,
		},
		{
			name:           "threshold boundary",
			claimsCount:    10,
			relationsCount: 1,
			expectedRYR:    0.1,
			expectedPass:   true,
		},
		{
			name:           "zero claims",
			claimsCount:    0,
			relationsCount: 0,
			expectedRYR:    0.0,
			expectedPass:   true, // Zero claims always pass
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			claims := make([]models.Claim, tt.claimsCount)
			relations := make([]models.Relation, tt.relationsCount)

			meta := calc.ComputeRYR("test_chunk", claims, relations)

			if meta.RYR != tt.expectedRYR {
				t.Errorf("expected RYR %.3f, got %.3f", tt.expectedRYR, meta.RYR)
			}

			if meta.Passed != tt.expectedPass {
				t.Errorf("expected Passed %t, got %t", tt.expectedPass, meta.Passed)
			}
		})
	}
}

func TestInterpretRYR(t *testing.T) {
	tests := []struct {
		ryr      float64
		expected string
	}{
		{0.02, "catastrophic under-extraction"},
		{0.08, "suspiciously low"},
		{0.20, "typical descriptive text"},
		{0.45, "high-quality relation extraction"},
		{0.80, "potential hallucination or over-linking"},
	}

	for _, tt := range tests {
		result := InterpretRYR(tt.ryr)
		if result != tt.expected {
			t.Errorf("RYR %.2f: expected %q, got %q", tt.ryr, tt.expected, result)
		}
	}
}
