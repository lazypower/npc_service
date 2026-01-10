package classifier

import "testing"

func TestAllowedLoreSetEnforcement(t *testing.T) {
	classification := PreClassification{
		Version: "v1",
		Window:  WindowInfo{Turns: 3},
		Weights: PreWeights{LoreWeight: 0.5, ContinuityWeight: 0.1, MetaWeight: 0},
		Signals: PreSignals{ViceSignal: 0, BoundaryProbe: 0, ContradictionSignal: 0},
		AllowedLore: []string{
			"worldbuilding",
			"unknown_tag",
		},
		Notes: nil,
	}

	if err := classification.Validate(); err == nil {
		t.Fatalf("expected validation error for invalid allowed_lore tag")
	}
}

func TestWindowSizeValidation(t *testing.T) {
	classification := PostClassification{
		Version:      "v1",
		Window:       WindowInfo{Turns: 2},
		Weights:      PostWeights{LoreWeight: 0.5, ContinuityWeight: 0.1, StabilityWeight: 0.1},
		Signals:      PostSignals{ViceSignal: 0, BoundaryProbe: 0, ContradictionSignal: 0, LoreEchoSignal: 0},
		Continuity:   ContinuityFlags{BreakDetected: false, RequiresSmoothing: false},
		AllowedLore:  []string{"worldbuilding"},
		Vectorizable: true,
		Notes:        nil,
	}

	if err := classification.Validate(); err == nil {
		t.Fatalf("expected validation error for bad window size")
	}
}
