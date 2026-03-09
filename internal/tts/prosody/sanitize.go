package prosody

import (
	"regexp"
	"strings"
)

var (
	numberedListPattern = regexp.MustCompile(`(?m)^\s*\d+\.\s*`)
	bulletPattern       = regexp.MustCompile(`(?m)^\s*[•\-\*]\s*`)
	tabBulletPattern    = regexp.MustCompile(`(?m)^\s*\t[•\-\*]\s*`)
	horizontalRule      = regexp.MustCompile(`(?m)^\s*(-{3,}|—{3,}|⸻+)\s*$`)
	tabPattern          = regexp.MustCompile(`\t`)
	multiSpacePattern   = regexp.MustCompile(`  +`)
)

// CleanForSpeech strips structural formatting and non-ASCII characters
// that would confuse TTS or trigger non-English latent space paths.
func CleanForSpeech(text string) string {
	text = horizontalRule.ReplaceAllString(text, "")
	text = numberedListPattern.ReplaceAllString(text, "")
	text = bulletPattern.ReplaceAllString(text, "")
	text = tabBulletPattern.ReplaceAllString(text, "")
	text = tabPattern.ReplaceAllString(text, " ")

	var cleaned strings.Builder
	cleaned.Grow(len(text))
	for _, r := range text {
		if r == '\n' || (r >= ' ' && r <= '~') {
			cleaned.WriteRune(r)
		}
	}
	text = cleaned.String()

	text = multiSpacePattern.ReplaceAllString(text, " ")

	return text
}
