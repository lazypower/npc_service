package hysteresis

import (
	"testing"

	"npc_service/internal/npc"
)

func TestNewWindow3PadsMissingTurns(t *testing.T) {
	turns := []npc.Turn{{Role: "user", Text: "Hello"}}
	window := NewWindow3(turns)

	if window.Turns[0].Role != "system" || window.Turns[1].Role != "system" {
		t.Fatalf("expected system padding in first two turns")
	}

	if window.Turns[2].Role != "user" || window.Turns[2].Text != "Hello" {
		t.Fatalf("expected final turn to match input")
	}
}

func TestNewWindow3UsesLastThreeTurns(t *testing.T) {
	turns := []npc.Turn{
		{Role: "user", Text: "one"},
		{Role: "npc", Text: "two"},
		{Role: "user", Text: "three"},
		{Role: "npc", Text: "four"},
	}
	window := NewWindow3(turns)

	if window.Turns[0].Text != "two" || window.Turns[1].Text != "three" || window.Turns[2].Text != "four" {
		t.Fatalf("expected window to include the last three turns")
	}
}

func TestSetSignalsRequiresThreeEntries(t *testing.T) {
	window := NewWindow3(nil)

	if err := window.SetSignals([]TurnSignals{{LoreWeight: 0.5}}); err == nil {
		t.Fatalf("expected error for invalid signal length")
	}

	signals := []TurnSignals{
		{LoreWeight: 0.7},
		{LoreWeight: 0.1},
		{LoreWeight: 0.9},
	}

	if err := window.SetSignals(signals); err != nil {
		t.Fatalf("expected valid signals, got error: %v", err)
	}
}

func TestIsContradictoryUsesThreshold(t *testing.T) {
	window := NewWindow3(nil)
	signals := []TurnSignals{
		{ContradictionSignal: 0.1},
		{ContradictionSignal: 0.29},
		{ContradictionSignal: 0.30},
	}

	if err := window.SetSignals(signals); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !window.IsContradictory() {
		t.Fatalf("expected contradiction to be detected")
	}
}

func TestShouldSmoothRequiresTwoStrongTurns(t *testing.T) {
	window := NewWindow3(nil)
	signals := []TurnSignals{
		{LoreWeight: 0.7},
		{LoreWeight: 0.2},
		{LoreWeight: 0.8},
	}

	if err := window.SetSignals(signals); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !window.ShouldSmooth() {
		t.Fatalf("expected smoothing to be required")
	}
}

func TestShouldSmoothRejectsSingleStrongTurn(t *testing.T) {
	window := NewWindow3(nil)
	signals := []TurnSignals{
		{LoreWeight: 0.65},
		{LoreWeight: 0.2},
		{LoreWeight: 0.7},
	}

	if err := window.SetSignals(signals); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if window.ShouldSmooth() {
		t.Fatalf("expected smoothing to be false with only one strong turn")
	}
}
