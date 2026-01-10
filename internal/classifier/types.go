package classifier

import (
	"fmt"
	"math"
	"strings"
)

const (
	maxAllowedLoreItems = 20
	maxNotesItems       = 2
	maxNoteLength       = 140
)

var AllowedLoreSet = map[string]struct{}{
	"worldbuilding": {},
	"faction":       {},
	"magic":         {},
	"origin":        {},
	"history":       {},
	"geography":     {},
	"culture":       {},
	"myth":          {},
	"continuity":    {},
}

type WindowInfo struct {
	Turns int `json:"turns"`
}

type CategoryFlags struct {
	Worldbuilding bool `json:"worldbuilding"`
	Faction       bool `json:"faction"`
	Magic         bool `json:"magic"`
	Origin        bool `json:"origin"`
	History       bool `json:"history"`
	Geography     bool `json:"geography"`
	Culture       bool `json:"culture"`
	Myth          bool `json:"myth"`
	Continuity    bool `json:"continuity"`
	Meta          bool `json:"meta"`
}

type PreWeights struct {
	LoreWeight       float64 `json:"lore_weight"`
	ContinuityWeight float64 `json:"continuity_weight"`
	MetaWeight       float64 `json:"meta_weight"`
}

type PostWeights struct {
	LoreWeight       float64 `json:"lore_weight"`
	ContinuityWeight float64 `json:"continuity_weight"`
	StabilityWeight  float64 `json:"stability_weight"`
}

type PreSignals struct {
	ViceSignal          float64 `json:"vice_signal"`
	BoundaryProbe       float64 `json:"boundary_probe"`
	ContradictionSignal float64 `json:"contradiction_signal"`
}

type PostSignals struct {
	ViceSignal          float64 `json:"vice_signal"`
	BoundaryProbe       float64 `json:"boundary_probe"`
	ContradictionSignal float64 `json:"contradiction_signal"`
	LoreEchoSignal      float64 `json:"lore_echo_signal"`
}

type ContinuityFlags struct {
	BreakDetected     bool `json:"break_detected"`
	RequiresSmoothing bool `json:"requires_smoothing"`
}

type PreClassification struct {
	Version     string        `json:"version"`
	Window      WindowInfo    `json:"window"`
	Categories  CategoryFlags `json:"categories"`
	Weights     PreWeights    `json:"weights"`
	Signals     PreSignals    `json:"signals"`
	AllowedLore []string      `json:"allowed_lore"`
	Notes       []string      `json:"notes"`
}

type PostClassification struct {
	Version      string          `json:"version"`
	Window       WindowInfo      `json:"window"`
	Categories   CategoryFlags   `json:"categories"`
	Weights      PostWeights     `json:"weights"`
	Signals      PostSignals     `json:"signals"`
	Continuity   ContinuityFlags `json:"continuity"`
	AllowedLore  []string        `json:"allowed_lore"`
	Vectorizable bool            `json:"vectorizable"`
	Notes        []string        `json:"notes"`
}

func (w PreWeights) Valid() error {
	return validateScores(map[string]float64{
		"lore_weight":       w.LoreWeight,
		"continuity_weight": w.ContinuityWeight,
		"meta_weight":       w.MetaWeight,
	})
}

func (w PostWeights) Valid() error {
	return validateScores(map[string]float64{
		"lore_weight":       w.LoreWeight,
		"continuity_weight": w.ContinuityWeight,
		"stability_weight":  w.StabilityWeight,
	})
}

func (s PreSignals) Valid() error {
	return validateScores(map[string]float64{
		"vice_signal":          s.ViceSignal,
		"boundary_probe":       s.BoundaryProbe,
		"contradiction_signal": s.ContradictionSignal,
	})
}

func (s PostSignals) Valid() error {
	return validateScores(map[string]float64{
		"vice_signal":          s.ViceSignal,
		"boundary_probe":       s.BoundaryProbe,
		"contradiction_signal": s.ContradictionSignal,
		"lore_echo_signal":     s.LoreEchoSignal,
	})
}

func (c PreClassification) Validate() error {
	if c.Version != "v1" {
		return fmt.Errorf("version must be v1")
	}
	if c.Window.Turns != 3 {
		return fmt.Errorf("window turns must be 3")
	}
	if err := c.Weights.Valid(); err != nil {
		return err
	}
	if err := c.Signals.Valid(); err != nil {
		return err
	}
	if err := validateAllowedLore(c.AllowedLore); err != nil {
		return err
	}
	if err := validateNotes(c.Notes); err != nil {
		return err
	}
	return nil
}

func (c PostClassification) Validate() error {
	if c.Version != "v1" {
		return fmt.Errorf("version must be v1")
	}
	if c.Window.Turns != 3 {
		return fmt.Errorf("window turns must be 3")
	}
	if err := c.Weights.Valid(); err != nil {
		return err
	}
	if err := c.Signals.Valid(); err != nil {
		return err
	}
	if err := validateAllowedLore(c.AllowedLore); err != nil {
		return err
	}
	if err := validateNotes(c.Notes); err != nil {
		return err
	}
	return nil
}

func NormalizeNotes(notes []string) []string {
	if len(notes) == 0 {
		return nil
	}
	trimmed := notes
	if len(trimmed) > maxNotesItems {
		trimmed = trimmed[:maxNotesItems]
	}
	output := make([]string, 0, len(trimmed))
	for _, note := range trimmed {
		clean := strings.TrimSpace(note)
		if clean == "" {
			continue
		}
		if len(clean) > maxNoteLength {
			clean = clean[:maxNoteLength]
		}
		output = append(output, clean)
	}
	return output
}

func validateScores(scores map[string]float64) error {
	for name, value := range scores {
		if math.IsNaN(value) || math.IsInf(value, 0) {
			return fmt.Errorf("%s must be finite", name)
		}
		if value < 0 || value > 1 {
			return fmt.Errorf("%s must be between 0 and 1", name)
		}
	}
	return nil
}

func validateAllowedLore(tags []string) error {
	if len(tags) > maxAllowedLoreItems {
		return fmt.Errorf("allowed_lore must be <= %d items", maxAllowedLoreItems)
	}
	for _, tag := range tags {
		if _, ok := AllowedLoreSet[tag]; !ok {
			return fmt.Errorf("allowed_lore contains unsupported tag %q", tag)
		}
	}
	return nil
}

func validateNotes(notes []string) error {
	if len(notes) > maxNotesItems {
		return fmt.Errorf("notes must be <= %d items", maxNotesItems)
	}
	for _, note := range notes {
		if len(note) > maxNoteLength {
			return fmt.Errorf("notes items must be <= %d chars", maxNoteLength)
		}
	}
	return nil
}
