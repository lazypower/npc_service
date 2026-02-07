package loreengine

import (
	"regexp"
	"strings"
)

var (
	// nonWordChars matches non-word characters except spaces and hyphens
	nonWordChars = regexp.MustCompile(`[^\w\s-]`)

	// multiSpaces matches multiple consecutive spaces
	multiSpaces = regexp.MustCompile(`\s+`)
)

// NormalizeEntityID converts a canonical_name to a slug ID.
//
// Rules:
//   - Strip angle brackets <>
//   - Lowercase
//   - Drop punctuation (except hyphens)
//   - Trim whitespace
//   - Collapse whitespace → hyphens
func NormalizeEntityID(canonicalName string) string {
	s := canonicalName

	// Strip angle brackets (may appear as <name> in graph)
	s = strings.Trim(s, "<>")

	// Lowercase
	s = strings.ToLower(s)

	// Drop punctuation except hyphens
	s = nonWordChars.ReplaceAllString(s, "")

	// Trim whitespace
	s = strings.TrimSpace(s)

	// Collapse whitespace → hyphens
	s = multiSpaces.ReplaceAllString(s, "-")

	return s
}

// CleanDisplayName removes LLM pollution from display names.
//
// Cleans:
//   - Angle brackets: <name> → name
//   - Surrounding quotes: "name" or 'name' → name
//   - Excessive whitespace
func CleanDisplayName(name string) string {
	s := name

	// Trim whitespace first (may be outside brackets)
	s = strings.TrimSpace(s)

	// Strip angle brackets
	s = strings.Trim(s, "<>")

	// Strip surrounding quotes (but not internal ones)
	s = strings.Trim(s, `"'`)

	// Final whitespace cleanup and collapse multiple spaces
	s = strings.TrimSpace(s)
	s = multiSpaces.ReplaceAllString(s, " ")

	return s
}

// IsGarbageEntity returns true if the entity appears to be LLM extraction noise.
// This is a lexical hygiene filter, not semantic reasoning.
//
// Rejects:
//   - Common pronouns, articles, stop words
//   - Possessive fragments (their-*)
//   - Vague adjectives (*-ish, neutral-*, rare-*)
//   - Abstract nouns without anchors (character, sound, word, patterns)
//   - Clause remnants (of-*, through-*, known-as-*, *-by-*)
func IsGarbageEntity(canonicalName string) bool {
	// Clean and lowercase for comparison
	name := strings.ToLower(strings.TrimSpace(canonicalName))
	name = strings.Trim(name, "<>\"'")

	// Too short to be meaningful
	if len(name) <= 2 {
		return true
	}

	// Check exact matches first (stop words)
	if garbageWords[name] {
		return true
	}

	// Check prefix patterns (possessive fragments, clause remnants)
	for _, prefix := range garbagePrefixes {
		if strings.HasPrefix(name, prefix) {
			return true
		}
	}

	// Check suffix patterns (vague adjectives)
	for _, suffix := range garbageSuffixes {
		if strings.HasSuffix(name, suffix) {
			return true
		}
	}

	// Check contains patterns (clause remnants in middle)
	for _, contains := range garbageContains {
		if strings.Contains(name, contains) {
			return true
		}
	}

	return false
}

// garbageWords are exact-match stop words and abstract nouns
var garbageWords = map[string]bool{
	// Pronouns
	"my": true, "your": true, "his": true, "her": true, "its": true,
	"our": true, "their": true, "me": true, "you": true, "him": true,
	"them": true, "us": true, "we": true, "they": true, "it": true,
	// Articles and demonstratives
	"the": true, "a": true, "an": true, "this": true, "that": true,
	"these": true, "those": true, "which": true, "who": true, "whom": true,
	// Question words
	"what": true, "where": true, "when": true, "why": true, "how": true,
	// Quantifiers
	"all": true, "some": true, "any": true, "no": true, "none": true,
	"each": true, "every": true, "both": true, "few": true, "many": true,
	"most": true, "other": true, "such": true, "only": true,
	// Adverbs
	"same": true, "so": true, "than": true, "too": true, "very": true,
	"just": true, "also": true, "now": true, "here": true, "there": true,
	// Conjunctions and prepositions
	"and": true, "but": true, "or": true, "nor": true, "for": true,
	"yet": true, "with": true, "from": true, "into": true, "onto": true,
	"upon": true, "about": true, "above": true, "below": true,
	// Verbs
	"are": true, "is": true, "was": true, "were": true, "be": true,
	"been": true, "being": true, "have": true, "has": true, "had": true,
	"do": true, "does": true, "did": true, "will": true, "would": true,
	"could": true, "should": true, "may": true, "might": true, "must": true,
	"shall": true, "can": true, "need": true, "dare": true, "ought": true,
	// Boolean/misc
	"not": true, "yes": true, "true": true, "false": true,
	// Abstract nouns without anchors (linguistic artifacts)
	"character": true, "sound": true, "word": true, "patterns": true,
	"pattern": true, "structure": true, "concept": true, "idea": true,
	"thing": true, "stuff": true, "way": true, "kind": true, "type": true,
	"form": true, "nature": true, "manner": true, "aspect": true,
	"philosophy": true, "belief": true, "practice": true,
	// Vague single-word adjectives
	"expensive": true, "rare": true, "common": true, "special": true,
	"important": true, "significant": true, "consequential": true,
}

// garbagePrefixes catch possessive fragments and clause remnants
// Include both hyphenated and space variants since canonical names may use either
var garbagePrefixes = []string{
	"their-", "their ",   // possessive fragments
	"his-", "his ",       // possessive fragments
	"her-", "her ",       // possessive fragments
	"its-", "its ",       // possessive fragments
	"my-", "my ",         // possessive fragments
	"our-", "our ",       // possessive fragments
	"your-", "your ",     // possessive fragments
	"of-", "of ",         // clause remnants (of-ore, of-the)
	"through-", "through ", // clause remnants
	"known-as-",          // clause remnants (colloquially-known-as-the-iron-mongers)
	"called-",            // clause remnants
	"named-",             // clause remnants
	"catalogued-",        // clause remnants (firmly-catalogued-as-the-beshat)
	"a-",                 // article remnants
	"the-",               // article remnants
	"an-",                // article remnants
}

// garbageSuffixes catch vague adjectives and clause remnants
var garbageSuffixes = []string{
	"-ish",        // vague adjectives (rare-ish)
	"-like",       // vague adjectives
	"-ness",       // abstract noun suffixes often junk
	"-by-design",  // clause remnants (neutral-by-design)
	"-by-nature",  // clause remnants
	"-in-nature",  // clause remnants
}

// garbageContains catch clause remnants in the middle
var garbageContains = []string{
	"-known-as-",     // clause remnants
	"-catalogued-as-", // clause remnants
	"-referred-to-as-", // clause remnants
}

// DomainFromCategory maps entity category to domain.
func DomainFromCategory(category string) string {
	mapping := map[string]string{
		"person":      "characters",
		"group":       "factions",
		"location":    "geography",
		"item":        "artifacts",
		"concept":     "metaphysics",
		"event":       "history",
		"creature":    "bestiary",
		"time_period": "history",
		"term":        "culture",
	}

	if domain, ok := mapping[strings.ToLower(category)]; ok {
		return domain
	}
	return "misc"
}

// DedupeStrings removes duplicate strings from a slice.
func DedupeStrings(items []string) []string {
	seen := make(map[string]bool)
	result := make([]string, 0, len(items))

	for _, item := range items {
		if !seen[item] {
			seen[item] = true
			result = append(result, item)
		}
	}

	return result
}

// GenerateOneLiner creates a one-liner summary from the first fact.
func GenerateOneLiner(facts []CanonicalFact, entityName string) string {
	if len(facts) == 0 {
		return entityName
	}

	// Use first fact, truncated if needed
	text := facts[0].Text
	if len(text) > 100 {
		text = text[:97] + "..."
	}
	return text
}

// GenerateParagraph creates a paragraph summary from facts.
func GenerateParagraph(facts []CanonicalFact, maxFacts int) string {
	if len(facts) == 0 {
		return ""
	}

	if maxFacts <= 0 || maxFacts > len(facts) {
		maxFacts = len(facts)
	}
	if maxFacts > 5 {
		maxFacts = 5 // Cap at 5 facts for summary
	}

	var sentences []string
	for i := 0; i < maxFacts; i++ {
		text := facts[i].Text
		// Ensure it ends with punctuation
		if !strings.HasSuffix(text, ".") && !strings.HasSuffix(text, "!") && !strings.HasSuffix(text, "?") {
			text += "."
		}
		sentences = append(sentences, text)
	}

	return strings.Join(sentences, " ")
}
