package classifier

import (
	"math"
	"strings"
	"testing"
)

func TestPreWeightsValid(t *testing.T) {
	weights := PreWeights{
		LoreWeight:       0.5,
		ContinuityWeight: 0.2,
		MetaWeight:       0.1,
	}

	if err := weights.Valid(); err != nil {
		t.Fatalf("expected valid weights, got error: %v", err)
	}
}

func TestPostWeightsValid(t *testing.T) {
	weights := PostWeights{
		LoreWeight:       0.7,
		ContinuityWeight: 0.3,
		StabilityWeight:  0.4,
	}

	if err := weights.Valid(); err != nil {
		t.Fatalf("expected valid weights, got error: %v", err)
	}
}

func TestSignalsValid(t *testing.T) {
	pre := PreSignals{
		ViceSignal:          0.2,
		BoundaryProbe:       0.1,
		ContradictionSignal: 0.3,
	}

	if err := pre.Valid(); err != nil {
		t.Fatalf("expected valid pre signals, got error: %v", err)
	}

	post := PostSignals{
		ViceSignal:          0.2,
		BoundaryProbe:       0.1,
		ContradictionSignal: 0.3,
		LoreEchoSignal:      0.2,
	}

	if err := post.Valid(); err != nil {
		t.Fatalf("expected valid post signals, got error: %v", err)
	}
}

func TestWeightValidationRejectsInvalidValues(t *testing.T) {
	cases := []struct {
		name  string
		value float64
	}{
		{"negative", -0.1},
		{"too-high", 1.1},
		{"nan", math.NaN()},
		{"inf", math.Inf(1)},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			weights := PreWeights{
				LoreWeight:       testCase.value,
				ContinuityWeight: 0.2,
				MetaWeight:       0.3,
			}

			if err := weights.Valid(); err == nil {
				t.Fatalf("expected error for %s value", testCase.name)
			}
		})
	}
}

func TestSignalValidationRejectsInvalidValues(t *testing.T) {
	cases := []struct {
		name  string
		value float64
	}{
		{"negative", -0.2},
		{"too-high", 2.0},
		{"nan", math.NaN()},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			signals := PostSignals{
				ViceSignal:          0.2,
				BoundaryProbe:       testCase.value,
				ContradictionSignal: 0.3,
				LoreEchoSignal:      0.1,
			}

			if err := signals.Valid(); err == nil {
				t.Fatalf("expected error for %s value", testCase.name)
			}
		})
	}
}

func TestNormalizeNotes(t *testing.T) {
	notes := []string{
		"  ok ",
		"second",
		"third",
	}

	normalized := NormalizeNotes(notes)
	if len(normalized) != 2 {
		t.Fatalf("expected 2 notes, got %d", len(normalized))
	}

	if normalized[0] != "ok" {
		t.Fatalf("expected trimmed note, got %q", normalized[0])
	}

	long := strings.Repeat("a", maxNoteLength+5)
	normalized = NormalizeNotes([]string{long})
	if len(normalized[0]) != maxNoteLength {
		t.Fatalf("expected truncated note length %d", maxNoteLength)
	}
}
