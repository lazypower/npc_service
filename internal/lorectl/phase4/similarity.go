package phase4

import (
	"strings"
	"unicode"
)

// TokenJaccard computes Jaccard similarity between two strings based on word tokens
func TokenJaccard(a, b string) float64 {
	tokensA := tokenize(a)
	tokensB := tokenize(b)

	if len(tokensA) == 0 && len(tokensB) == 0 {
		return 1.0
	}
	if len(tokensA) == 0 || len(tokensB) == 0 {
		return 0.0
	}

	setA := make(map[string]struct{})
	for _, t := range tokensA {
		setA[t] = struct{}{}
	}

	setB := make(map[string]struct{})
	for _, t := range tokensB {
		setB[t] = struct{}{}
	}

	intersection := 0
	for t := range setA {
		if _, ok := setB[t]; ok {
			intersection++
		}
	}

	// Union = |A| + |B| - |intersection|
	union := len(setA) + len(setB) - intersection

	if union == 0 {
		return 0.0
	}

	return float64(intersection) / float64(union)
}

// TrigramJaccard computes Jaccard similarity based on character trigrams
func TrigramJaccard(a, b string) float64 {
	trigramsA := trigrams(a)
	trigramsB := trigrams(b)

	if len(trigramsA) == 0 && len(trigramsB) == 0 {
		return 1.0
	}
	if len(trigramsA) == 0 || len(trigramsB) == 0 {
		return 0.0
	}

	setA := make(map[string]struct{})
	for _, t := range trigramsA {
		setA[t] = struct{}{}
	}

	setB := make(map[string]struct{})
	for _, t := range trigramsB {
		setB[t] = struct{}{}
	}

	intersection := 0
	for t := range setA {
		if _, ok := setB[t]; ok {
			intersection++
		}
	}

	union := len(setA) + len(setB) - intersection

	if union == 0 {
		return 0.0
	}

	return float64(intersection) / float64(union)
}

// CombinedSimilarity computes a weighted combination of token and trigram Jaccard
func CombinedSimilarity(a, b string, tokenWeight float64) float64 {
	tokenSim := TokenJaccard(a, b)
	trigramSim := TrigramJaccard(a, b)
	return tokenWeight*tokenSim + (1-tokenWeight)*trigramSim
}

// tokenize splits a string into lowercase word tokens
func tokenize(s string) []string {
	s = strings.ToLower(s)
	var tokens []string
	var current strings.Builder

	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			current.WriteRune(r)
		} else {
			if current.Len() > 0 {
				tokens = append(tokens, current.String())
				current.Reset()
			}
		}
	}

	if current.Len() > 0 {
		tokens = append(tokens, current.String())
	}

	return tokens
}

// trigrams generates character trigrams from a string
func trigrams(s string) []string {
	s = strings.ToLower(s)
	// Pad with spaces for edge trigrams
	s = " " + s + " "

	runes := []rune(s)
	if len(runes) < 3 {
		return nil
	}

	result := make([]string, 0, len(runes)-2)
	for i := 0; i <= len(runes)-3; i++ {
		result = append(result, string(runes[i:i+3]))
	}

	return result
}

// NormalizedEditDistance computes normalized Levenshtein distance (0 = identical, 1 = completely different)
func NormalizedEditDistance(a, b string) float64 {
	a = strings.ToLower(a)
	b = strings.ToLower(b)

	if a == b {
		return 0.0
	}

	lenA := len([]rune(a))
	lenB := len([]rune(b))

	if lenA == 0 {
		return 1.0
	}
	if lenB == 0 {
		return 1.0
	}

	// Simple Levenshtein distance
	dist := levenshtein(a, b)
	maxLen := lenA
	if lenB > maxLen {
		maxLen = lenB
	}

	return float64(dist) / float64(maxLen)
}

// levenshtein computes the edit distance between two strings
func levenshtein(a, b string) int {
	runesA := []rune(a)
	runesB := []rune(b)

	lenA := len(runesA)
	lenB := len(runesB)

	if lenA == 0 {
		return lenB
	}
	if lenB == 0 {
		return lenA
	}

	// Create two rows for the DP table
	prev := make([]int, lenB+1)
	curr := make([]int, lenB+1)

	// Initialize first row
	for j := 0; j <= lenB; j++ {
		prev[j] = j
	}

	for i := 1; i <= lenA; i++ {
		curr[0] = i
		for j := 1; j <= lenB; j++ {
			cost := 0
			if runesA[i-1] != runesB[j-1] {
				cost = 1
			}
			curr[j] = min(
				prev[j]+1,      // deletion
				curr[j-1]+1,    // insertion
				prev[j-1]+cost, // substitution
			)
		}
		prev, curr = curr, prev
	}

	return prev[lenB]
}

func min(values ...int) int {
	m := values[0]
	for _, v := range values[1:] {
		if v < m {
			m = v
		}
	}
	return m
}
