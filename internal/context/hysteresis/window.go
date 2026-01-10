package hysteresis

import (
	"fmt"

	"npc_service/internal/npc"
)

const (
	contradictionThreshold = 0.30
	loreWeightThreshold    = 0.66
)

type TurnSignals struct {
	LoreWeight          float64
	ContradictionSignal float64
}

type Window3 struct {
	Turns   [3]npc.Turn
	Signals [3]TurnSignals
}

func NewWindow3(turns []npc.Turn) Window3 {
	window := Window3{}
	trimmed := turns
	if len(trimmed) > 3 {
		trimmed = trimmed[len(trimmed)-3:]
	}

	padding := make([]npc.Turn, 0, 3)
	missing := 3 - len(trimmed)
	for i := 0; i < missing; i++ {
		padding = append(padding, npc.Turn{Role: "system", Text: ""})
	}

	padded := append(padding, trimmed...)
	copy(window.Turns[:], padded)
	return window
}

func (w *Window3) SetSignals(signals []TurnSignals) error {
	if len(signals) != 3 {
		return fmt.Errorf("expected 3 turn signals, got %d", len(signals))
	}

	copy(w.Signals[:], signals)
	return nil
}

func (w Window3) IsContradictory() bool {
	for _, signal := range w.Signals {
		if signal.ContradictionSignal >= contradictionThreshold {
			return true
		}
	}
	return false
}

func (w Window3) ShouldSmooth() bool {
	strong := 0
	for _, signal := range w.Signals {
		if signal.LoreWeight >= loreWeightThreshold {
			strong++
		}
	}
	return strong >= 2
}
