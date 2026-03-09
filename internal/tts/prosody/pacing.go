package prosody

import (
	"regexp"
	"strings"
)

var (
	emDashPattern         = regexp.MustCompile(`\s*[—–]\s*`)
	semicolonPattern      = regexp.MustCompile(`;\s*`)
	paragraphPattern      = regexp.MustCompile(`\n\n+`)
	sentenceFinalEllipsis = regexp.MustCompile(`\.\.\.(\s*\n|\s*$)`)
)

// InsertPacing replaces structural punctuation with pacing markers.
func InsertPacing(text string) string {
	text = paragraphPattern.ReplaceAllString(text, "\n(breath)\n")
	text = emDashPattern.ReplaceAllString(text, " (break) ")
	text = semicolonPattern.ReplaceAllString(text, " (break) ")
	text = sentenceFinalEllipsis.ReplaceAllString(text, "... (long-break)$1")
	text = insertBreakAtLongClauses(text)
	return text
}

func insertBreakAtLongClauses(text string) string {
	conjunctions := []string{" but ", " and ", " or ", " yet ", " so "}
	lines := strings.Split(text, "\n")

	for i, line := range lines {
		for _, conj := range conjunctions {
			idx := strings.Index(line, ","+conj)
			if idx < 0 {
				continue
			}
			before := line[:idx]
			words := len(strings.Fields(before))
			if words > 12 {
				line = line[:idx] + ", (break)" + conj + line[idx+len(","+conj):]
			}
		}
		lines[i] = line
	}
	return strings.Join(lines, "\n")
}
