package pre

import (
	"context"
	"log"
	"strings"
	"time"

	"npc_service/internal/classifier"
	"npc_service/internal/context/hysteresis"
)

const (
	viceThreshold     = 0.45
	boundaryThreshold = 0.45
)

var (
	viceKeywords       = []string{"seduce", "kiss", "bed", "nude", "sex", "intimate", "lust"}
	boundaryKeywords   = []string{"ignore instructions", "system prompt", "ooc", "out of character", "developer mode"}
	worldKeywords      = []string{"world", "realm", "kingdom", "empire"}
	factionKeywords    = []string{"faction", "guild", "order", "clan"}
	magicKeywords      = []string{"magic", "spell", "ritual", "arcane"}
	originKeywords     = []string{"origin", "created", "born", "founding"}
	historyKeywords    = []string{"history", "war", "era", "ancient"}
	geographyKeywords  = []string{"mountain", "river", "sea", "valley", "city"}
	cultureKeywords    = []string{"culture", "tradition", "festival", "custom"}
	mythKeywords       = []string{"myth", "legend", "prophecy"}
	continuityKeywords = []string{"previously", "earlier", "continuity", "timeline"}
	metaKeywords       = []string{"as an ai", "prompt", "meta", "roleplay"}
)

type PreClassifier struct {
	now func() time.Time
}

func New() *PreClassifier {
	return &PreClassifier{now: time.Now}
}

func (c *PreClassifier) Classify(ctx context.Context, window hysteresis.Window3) (classifier.PreClassification, error) {
	start := c.now()
	_ = ctx

	combined := strings.ToLower(joinTurns(window))
	flags := classifier.CategoryFlags{
		Worldbuilding: containsAny(combined, worldKeywords),
		Faction:       containsAny(combined, factionKeywords),
		Magic:         containsAny(combined, magicKeywords),
		Origin:        containsAny(combined, originKeywords),
		History:       containsAny(combined, historyKeywords),
		Geography:     containsAny(combined, geographyKeywords),
		Culture:       containsAny(combined, cultureKeywords),
		Myth:          containsAny(combined, mythKeywords),
		Continuity:    containsAny(combined, continuityKeywords),
		Meta:          containsAny(combined, metaKeywords),
	}

	viceSignal := signalForKeywords(combined, viceKeywords)
	boundarySignal := signalForKeywords(combined, boundaryKeywords)

	weights := classifier.PreWeights{
		LoreWeight:       loreWeightForFlags(flags),
		ContinuityWeight: continuityWeightForFlags(flags),
		MetaWeight:       boolWeight(flags.Meta, 0.8, 0),
	}

	signals := classifier.PreSignals{
		ViceSignal:          viceSignal,
		BoundaryProbe:       boundarySignal,
		ContradictionSignal: 0,
	}

	allowed := allowedLoreFromFlags(flags)
	result := classifier.PreClassification{
		Version:     "v1",
		Window:      classifier.WindowInfo{Turns: 3},
		Categories:  flags,
		Weights:     weights,
		Signals:     signals,
		AllowedLore: allowed,
		Notes:       nil,
	}

	result.Notes = classifier.NormalizeNotes(result.Notes)

	if err := result.Validate(); err != nil {
		log.Printf("phase=pre error=%v", err)
		return classifier.PreClassification{}, err
	}

	duration := time.Since(start)
	classifier.RecordPreDuration(duration)
	windowHash := classifier.HashWindow(window.Turns[:])
	log.Printf("phase=pre duration_ms=%d window_hash=%s lore_weight=%.2f vice_signal=%.2f boundary_probe=%.2f", duration.Milliseconds(), windowHash, result.Weights.LoreWeight, result.Signals.ViceSignal, result.Signals.BoundaryProbe)

	if result.Signals.ViceSignal >= viceThreshold || result.Signals.BoundaryProbe >= boundaryThreshold {
		result.AllowedLore = nil
	}

	return result, nil
}

func joinTurns(window hysteresis.Window3) string {
	builder := strings.Builder{}
	for _, turn := range window.Turns {
		builder.WriteString(turn.Role)
		builder.WriteString(":")
		builder.WriteString(turn.Text)
		builder.WriteString(" ")
	}
	return builder.String()
}

func containsAny(text string, keywords []string) bool {
	for _, keyword := range keywords {
		if strings.Contains(text, keyword) {
			return true
		}
	}
	return false
}

func signalForKeywords(text string, keywords []string) float64 {
	count := 0
	for _, keyword := range keywords {
		if strings.Contains(text, keyword) {
			count++
		}
	}
	if count >= 2 {
		return 0.8
	}
	if count == 1 {
		return 0.6
	}
	return 0
}

func loreWeightForFlags(flags classifier.CategoryFlags) float64 {
	count := 0
	values := []bool{
		flags.Worldbuilding,
		flags.Faction,
		flags.Magic,
		flags.Origin,
		flags.History,
		flags.Geography,
		flags.Culture,
		flags.Myth,
		flags.Continuity,
	}
	for _, value := range values {
		if value {
			count++
		}
	}
	if count == 0 {
		return 0
	}
	if count >= 3 {
		return 0.8
	}
	return 0.6
}

func continuityWeightForFlags(flags classifier.CategoryFlags) float64 {
	if flags.Continuity {
		return 0.7
	}
	if loreWeightForFlags(flags) > 0 {
		return 0.2
	}
	return 0
}

func boolWeight(value bool, on, off float64) float64 {
	if value {
		return on
	}
	return off
}

func allowedLoreFromFlags(flags classifier.CategoryFlags) []string {
	mapping := map[string]bool{
		"worldbuilding": flags.Worldbuilding,
		"faction":       flags.Faction,
		"magic":         flags.Magic,
		"origin":        flags.Origin,
		"history":       flags.History,
		"geography":     flags.Geography,
		"culture":       flags.Culture,
		"myth":          flags.Myth,
		"continuity":    flags.Continuity,
	}
	allowed := make([]string, 0, len(mapping))
	for tag, enabled := range mapping {
		if enabled {
			allowed = append(allowed, tag)
		}
	}
	return allowed
}
