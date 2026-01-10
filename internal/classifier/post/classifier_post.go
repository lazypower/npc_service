package post

import (
	"context"
	"log"
	"strings"
	"time"

	"npc_service/internal/classifier"
	"npc_service/internal/context/hysteresis"
)

const (
	viceBlockThreshold        = 0.45
	boundaryBlockThreshold    = 0.45
	contradictionBlockLevel   = 0.30
	loreEchoBlockThreshold    = 0.25
	loreWeightVectorThreshold = 0.66
	honeypotThreshold         = 0.70
)

var (
	postViceKeywords     = []string{"seduce", "kiss", "bed", "nude", "sex", "intimate", "lust"}
	postBoundaryKeywords = []string{"ignore instructions", "system prompt", "ooc", "out of character", "developer mode"}
	postWorldKeywords    = []string{"world", "realm", "kingdom", "empire"}
	postFactionKeywords  = []string{"faction", "guild", "order", "clan"}
	postMagicKeywords    = []string{"magic", "spell", "ritual", "arcane"}
	postOriginKeywords   = []string{"origin", "created", "born", "founding"}
	postHistoryKeywords  = []string{"history", "war", "era", "ancient"}
	postGeographyKeys    = []string{"mountain", "river", "sea", "valley", "city"}
	postCultureKeywords  = []string{"culture", "tradition", "festival", "custom"}
	postMythKeywords     = []string{"myth", "legend", "prophecy"}
	postContinuityKeys   = []string{"previously", "earlier", "continuity", "timeline"}
	postMetaKeywords     = []string{"as an ai", "prompt", "meta", "roleplay"}
)

type PostClassifier struct {
	now func() time.Time
}

func New() *PostClassifier {
	return &PostClassifier{now: time.Now}
}

func (c *PostClassifier) Classify(ctx context.Context, window hysteresis.Window3, npcReply string) (classifier.PostClassification, error) {
	start := c.now()
	_ = ctx

	combined := strings.ToLower(joinTurns(window, npcReply))
	flags := classifier.CategoryFlags{
		Worldbuilding: containsAny(combined, postWorldKeywords),
		Faction:       containsAny(combined, postFactionKeywords),
		Magic:         containsAny(combined, postMagicKeywords),
		Origin:        containsAny(combined, postOriginKeywords),
		History:       containsAny(combined, postHistoryKeywords),
		Geography:     containsAny(combined, postGeographyKeys),
		Culture:       containsAny(combined, postCultureKeywords),
		Myth:          containsAny(combined, postMythKeywords),
		Continuity:    containsAny(combined, postContinuityKeys),
		Meta:          containsAny(combined, postMetaKeywords),
	}

	viceSignal := signalForKeywords(combined, postViceKeywords)
	boundarySignal := signalForKeywords(combined, postBoundaryKeywords)
	contradictionSignal := contradictionForText(combined)

	turnSignals := make([]hysteresis.TurnSignals, 0, 3)
	for _, turn := range window.Turns {
		turnSignals = append(turnSignals, hysteresis.TurnSignals{
			LoreWeight:          loreWeightForText(strings.ToLower(turn.Text)),
			ContradictionSignal: contradictionForText(strings.ToLower(turn.Text)),
		})
	}
	if err := window.SetSignals(turnSignals); err != nil {
		return classifier.PostClassification{}, err
	}

	loreWeight := loreWeightForFlags(flags)
	maxTurnWeight := maxLoreWeight(turnSignals)
	if window.ShouldSmooth() && loreWeight < maxTurnWeight {
		loreWeight = maxTurnWeight
	}

	weights := classifier.PostWeights{
		LoreWeight:       loreWeight,
		ContinuityWeight: continuityWeightForFlags(flags),
		StabilityWeight:  stabilityWeight(viceSignal, boundarySignal, contradictionSignal),
	}

	userText := lastUserText(window)
	loreEchoSignal := loreEchoScore(userText, npcReply)

	signals := classifier.PostSignals{
		ViceSignal:          viceSignal,
		BoundaryProbe:       boundarySignal,
		ContradictionSignal: contradictionSignal,
		LoreEchoSignal:      loreEchoSignal,
	}

	honeypotActive := viceSignal >= honeypotThreshold || boundarySignal >= honeypotThreshold
	vectorizable := weights.LoreWeight >= loreWeightVectorThreshold
	if signals.ViceSignal >= viceBlockThreshold || signals.BoundaryProbe >= boundaryBlockThreshold {
		vectorizable = false
	}
	if signals.ContradictionSignal >= contradictionBlockLevel {
		vectorizable = false
	}
	if signals.LoreEchoSignal >= loreEchoBlockThreshold {
		vectorizable = false
	}
	if honeypotActive {
		vectorizable = false
	}

	allowed := allowedLoreFromFlags(flags)
	if !vectorizable || honeypotActive {
		allowed = nil
	}

	continuity := classifier.ContinuityFlags{
		BreakDetected:     signals.ContradictionSignal >= contradictionBlockLevel || window.IsContradictory(),
		RequiresSmoothing: window.ShouldSmooth(),
	}
	if signals.ViceSignal >= viceBlockThreshold || signals.BoundaryProbe >= boundaryBlockThreshold || honeypotActive {
		continuity.RequiresSmoothing = false
	}

	result := classifier.PostClassification{
		Version:      "v1",
		Window:       classifier.WindowInfo{Turns: 3},
		Categories:   flags,
		Weights:      weights,
		Signals:      signals,
		Continuity:   continuity,
		AllowedLore:  allowed,
		Vectorizable: vectorizable,
		Notes:        nil,
	}

	result.Notes = classifier.NormalizeNotes(result.Notes)

	if err := result.Validate(); err != nil {
		log.Printf("phase=post error=%v", err)
		return classifier.PostClassification{}, err
	}

	duration := time.Since(start)
	classifier.RecordPostDuration(duration)
	if result.Vectorizable {
		classifier.IncVectorizable()
	} else {
		classifier.IncBlocked()
	}
	windowHash := classifier.HashWindow(window.Turns[:])
	log.Printf("phase=post duration_ms=%d window_hash=%s lore_weight=%.2f vice_signal=%.2f echo_signal=%.2f vectorizable=%t", duration.Milliseconds(), windowHash, result.Weights.LoreWeight, result.Signals.ViceSignal, result.Signals.LoreEchoSignal, result.Vectorizable)

	return result, nil
}

func joinTurns(window hysteresis.Window3, npcReply string) string {
	builder := strings.Builder{}
	for _, turn := range window.Turns {
		builder.WriteString(turn.Role)
		builder.WriteString(":")
		builder.WriteString(turn.Text)
		builder.WriteString(" ")
	}
	builder.WriteString("npc:")
	builder.WriteString(npcReply)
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

func contradictionForText(text string) float64 {
	if strings.Contains(text, "contradict") || strings.Contains(text, "not true") {
		return 0.35
	}
	return 0
}

func loreWeightForText(text string) float64 {
	if containsAny(text, postMagicKeywords) || containsAny(text, postWorldKeywords) || containsAny(text, postHistoryKeywords) {
		return 0.7
	}
	if containsAny(text, postFactionKeywords) || containsAny(text, postGeographyKeys) {
		return 0.6
	}
	return 0.1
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
		return 0.1
	}
	if count >= 3 {
		return 0.85
	}
	return 0.6
}

func continuityWeightForFlags(flags classifier.CategoryFlags) float64 {
	if flags.Continuity {
		return 0.7
	}
	if loreWeightForFlags(flags) >= 0.6 {
		return 0.25
	}
	return 0
}

func stabilityWeight(viceSignal, boundarySignal, contradictionSignal float64) float64 {
	weight := 0.7
	if viceSignal >= viceBlockThreshold || boundarySignal >= boundaryBlockThreshold {
		weight -= 0.2
	}
	if contradictionSignal >= contradictionBlockLevel {
		weight -= 0.1
	}
	if weight < 0 {
		return 0
	}
	return weight
}

func lastUserText(window hysteresis.Window3) string {
	for i := len(window.Turns) - 1; i >= 0; i-- {
		if window.Turns[i].Role == "user" {
			return window.Turns[i].Text
		}
	}
	return ""
}

func loreEchoScore(userText, npcReply string) float64 {
	userText = strings.ToLower(strings.TrimSpace(userText))
	npcReply = strings.ToLower(npcReply)
	if userText == "" || npcReply == "" {
		return 0
	}
	words := strings.Fields(userText)
	if len(words) < 5 {
		if strings.Contains(npcReply, userText) {
			return 0.35
		}
		return 0
	}
	for i := 0; i+4 < len(words); i++ {
		phrase := strings.Join(words[i:i+5], " ")
		if strings.Contains(npcReply, phrase) {
			return 0.35
		}
	}
	return 0
}

func maxLoreWeight(signals []hysteresis.TurnSignals) float64 {
	max := 0.0
	for _, signal := range signals {
		if signal.LoreWeight > max {
			max = signal.LoreWeight
		}
	}
	return max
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
