package metadata

import (
	"strings"
	"unicode"
)

// ResolveNounNameHint determines noun_name_hint from metadata
// Priority:
//  1. Last element of heading_path containing a capitalized token
//  2. first_proper_noun from raw text
//  3. top_level_title
//  4. Empty string (no hint available)
func ResolveNounNameHint(headingPath []string, firstProperNoun, topLevelTitle string) string {
	// Priority 1: Last heading with capitalized token
	for i := len(headingPath) - 1; i >= 0; i-- {
		heading := headingPath[i]
		if hasCapitalizedToken(heading) {
			return extractCapitalizedToken(heading)
		}
	}

	// Priority 2: First proper noun
	if firstProperNoun != "" {
		return firstProperNoun
	}

	// Priority 3: Top-level title
	if topLevelTitle != "" && hasCapitalizedToken(topLevelTitle) {
		return extractCapitalizedToken(topLevelTitle)
	}

	// Priority 4: No hint available
	return ""
}

// hasCapitalizedToken checks if string contains a capitalized word
func hasCapitalizedToken(s string) bool {
	words := strings.Fields(s)
	for _, word := range words {
		cleaned := strings.Trim(word, ".,;:!?\"'()[]{}—–-")
		if len(cleaned) > 0 && unicode.IsUpper(rune(cleaned[0])) {
			// Exclude common articles/prepositions
			lower := strings.ToLower(cleaned)
			if lower != "the" && lower != "a" && lower != "an" && lower != "of" && lower != "in" {
				return true
			}
		}
	}
	return false
}

// extractCapitalizedToken returns first capitalized word
func extractCapitalizedToken(s string) string {
	words := strings.Fields(s)
	for _, word := range words {
		cleaned := strings.Trim(word, ".,;:!?\"'()[]{}—–-")
		if len(cleaned) > 0 && unicode.IsUpper(rune(cleaned[0])) {
			lower := strings.ToLower(cleaned)
			if lower != "the" && lower != "a" && lower != "an" && lower != "of" && lower != "in" {
				return cleaned
			}
		}
	}
	return ""
}
