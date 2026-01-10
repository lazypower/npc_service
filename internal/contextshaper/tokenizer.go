package contextshaper

import "strings"

// Tokenizer estimates token counts for text.
// Different implementations may provide varying accuracy.
type Tokenizer interface {
	EstimateTokens(text string) int
}

// SimpleTokenizer provides a rough approximation of token counts.
// It uses word counting with a 10% safety buffer to account for inaccuracies.
//
// This is a stub implementation for Phase 7. Future phases will integrate
// with Ollama's tokenizer API for accurate counts.
type SimpleTokenizer struct{}

// EstimateTokens approximates token count using word count.
// Applies a 10% safety buffer to provide conservative estimates.
//
// Formula: words * 1.1 (rounded up)
// This tends to overestimate, which is safer than underestimating
// when enforcing token budgets.
func (t *SimpleTokenizer) EstimateTokens(text string) int {
	if text == "" {
		return 0
	}

	// Count words (split by whitespace)
	words := strings.Fields(text)
	wordCount := len(words)

	// Apply 10% safety buffer
	// Use integer arithmetic: (wordCount * 11) / 10 rounds up
	tokens := (wordCount*11 + 9) / 10

	return tokens
}
