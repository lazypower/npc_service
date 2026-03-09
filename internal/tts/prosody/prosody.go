package prosody

import (
	"regexp"
	"strings"
	"unicode"
)

// LanePalette defines the emotion markers available for a lane.
type LanePalette struct {
	Primary     []string // default rotation markers for declarative sentences
	Question    []string // applied to ? sentences
	Exclamation []string // applied to ! sentences
	Short       []string // applied to sentences < shortThreshold words
}

const shortThreshold = 8

var lanePalettes = map[string]LanePalette{
	"companion": {
		Primary:     []string{"(calm)", "(happy)", "(satisfied)", "(relaxed)"},
		Question:    []string{"(curious)", "(happy)"},
		Exclamation: []string{"(excited)", "(delighted)"},
		Short:       []string{"(calm)", "(happy)"},
	},
	"intimate": {
		Primary:     []string{"(soft tone)", "(calm)", "(moved)", "(grateful)"},
		Question:    []string{"(uncertain)", "(soft tone)"},
		Exclamation: []string{"(moved)", "(surprised)"},
		Short:       []string{"(soft tone)", "(whispering)"},
	},
	"playful": {
		Primary:     []string{"(excited)", "(happy)", "(delighted)", "(sarcastic)"},
		Question:    []string{"(curious)", "(surprised)"},
		Exclamation: []string{"(excited)", "(delighted)"},
		Short:       []string{"(happy)", "(sarcastic)"},
	},
	"supportive": {
		Primary:     []string{"(empathetic)", "(calm)", "(compassionate)", "(hopeful)"},
		Question:    []string{"(empathetic)", "(curious)"},
		Exclamation: []string{"(hopeful)", "(optimistic)"},
		Short:       []string{"(calm)", "(compassionate)"},
	},
	"technical": {
		Primary:     []string{"(confident)", "(calm)", "(determined)"},
		Question:    []string{"(curious)", "(confident)"},
		Exclamation: []string{"(satisfied)", "(confident)"},
		Short:       []string{"(confident)", "(calm)"},
	},
	"reflective": {
		Primary:     []string{"(calm)", "(nostalgic)", "(moved)", "(uncertain)"},
		Question:    []string{"(uncertain)", "(curious)"},
		Exclamation: []string{"(moved)", "(hopeful)"},
		Short:       []string{"(calm)", "(nostalgic)"},
	},
	"upset": {
		Primary:     []string{"(frustrated)", "(upset)", "(disappointed)", "(worried)"},
		Question:    []string{"(worried)", "(confused)"},
		Exclamation: []string{"(frustrated)", "(upset)"},
		Short:       []string{"(sad)", "(frustrated)"},
	},
}

type effectRule struct {
	pattern     *regexp.Regexp
	replacement string
}

var effectRules = []effectRule{
	// Asterisk conventions (highest priority)
	{regexp.MustCompile(`(?i)\*crying\*|\*cries\*`), "(crying loudly)"},
	{regexp.MustCompile(`(?i)\*sobbing?\*|\*sobs?\*`), "(sobbing)"},
	{regexp.MustCompile(`(?i)\*gasps?\*`), "(gasping)"},
	{regexp.MustCompile(`(?i)\*groans?\*`), "(groaning)"},
	{regexp.MustCompile(`(?i)\*yawns?\*`), "(yawning)"},
	{regexp.MustCompile(`(?i)\*panting\*|\*pants?\*`), "(panting)"},
	{regexp.MustCompile(`(?i)\*snoring\*`), "(snoring)"},
	{regexp.MustCompile(`(?i)\*sighs?\*`), "(sighing)"},

	// Laughter
	{regexp.MustCompile(`(?i)\b(a?ha){3,}\b`), "(laughing)"},
	{regexp.MustCompile(`(?i)\blmao\b`), "(laughing)"},
	{regexp.MustCompile(`(?i)\b(a?ha){2}\b`), "(chuckling)"},
	{regexp.MustCompile(`(?i)\bheh\b`), "(chuckling)"},
	{regexp.MustCompile(`(?i)\blol\b`), "(chuckling)"},

	// Groaning cues
	{regexp.MustCompile(`(?i)\bugh+\b`), "(groaning)"},

	// Snoring
	{regexp.MustCompile(`(?i)\bz{3,}\b`), "(snoring)"},
}

var laneAliases = map[string]string{
	"thoughtful": "reflective",
	"excited":    "playful",
}

// AnnotateText runs the full annotation pipeline on text for a given lane.
// Returns the annotated text as a single string.
func AnnotateText(text, lane string) string {
	return strings.Join(AnnotateSentences(text, lane), " ")
}

// AnnotateSentences runs the full annotation pipeline and returns individual
// annotated sentences.
func AnnotateSentences(text, lane string) []string {
	if lane == "" {
		return []string{text}
	}
	if canonical, ok := laneAliases[lane]; ok {
		lane = canonical
	}
	palette, ok := lanePalettes[lane]
	if !ok {
		return []string{text}
	}

	// Step 0: Clean structural artifacts
	text = CleanForSpeech(text)

	// Step 1: Pacing insertion
	text = InsertPacing(text)

	// Step 2: Effect substitution
	text = SubstituteEffects(text)

	// Step 3: Split into sentences
	sentences := SplitSentences(text)
	if len(sentences) == 0 {
		return []string{text}
	}

	// Step 4: Break long sentences into breath groups
	var breathGroups []string
	for _, s := range sentences {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		if s == "(long-break)" || s == "(breath)" {
			breathGroups = append(breathGroups, s)
			continue
		}
		breathGroups = append(breathGroups, SplitBreathGroups(s)...)
	}

	// Step 5: Apply emotion prefixes
	var result []string
	counters := &markerCounters{}
	for _, s := range breathGroups {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}

		// Fold pacing markers into adjacent text
		if s == "(long-break)" || s == "(breath)" {
			if len(result) > 0 {
				result[len(result)-1] += " " + s
			}
			continue
		}

		marker := selectMarker(s, palette, counters)
		result = append(result, marker+" "+s)
	}

	return result
}

// SubstituteEffects replaces textual cues with effect markers.
func SubstituteEffects(text string) string {
	for _, rule := range effectRules {
		text = rule.pattern.ReplaceAllString(text, rule.replacement)
	}
	return text
}

type markerCounters struct {
	primary     int
	question    int
	exclamation int
	short       int
}

func selectMarker(sentence string, palette LanePalette, c *markerCounters) string {
	trimmed := strings.TrimRightFunc(sentence, unicode.IsSpace)

	if strings.HasSuffix(trimmed, "?") && len(palette.Question) > 0 {
		marker := palette.Question[c.question%len(palette.Question)]
		c.question++
		return marker
	}
	if strings.HasSuffix(trimmed, "!") && len(palette.Exclamation) > 0 {
		marker := palette.Exclamation[c.exclamation%len(palette.Exclamation)]
		c.exclamation++
		return marker
	}

	wordCount := len(strings.Fields(stripMarkers(trimmed)))
	if wordCount < shortThreshold && wordCount > 0 && len(palette.Short) > 0 {
		marker := palette.Short[c.short%len(palette.Short)]
		c.short++
		return marker
	}

	if len(palette.Primary) == 0 {
		return ""
	}
	marker := palette.Primary[c.primary%len(palette.Primary)]
	c.primary++
	return marker
}

func stripMarkers(text string) string {
	return regexp.MustCompile(`\([^)]+\)\s*`).ReplaceAllString(text, "")
}
