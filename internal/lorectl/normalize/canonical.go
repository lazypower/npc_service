// Package normalize - canonical.go
//
// Canonicalization functions for deterministic ID generation.
// These functions produce identity-stable text that is used as input
// to hash functions for claim_id and relation_id computation.
//
// Spec reference: lorectl-v2.md §8 (Graph Assembly)
package normalize

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"strings"
	"unicode"
)

// punctuationRegex matches punctuation except intra-word ' and -
var punctuationRegex = regexp.MustCompile(`[^\p{L}\p{N}\s'\-]`)

// multiSpaceRegex matches multiple whitespace characters
var multiSpaceRegex = regexp.MustCompile(`\s+`)

// CanonicalClaimText produces identity-stable claim text.
//
// Transformations per spec §8.1:
//   - lowercase
//   - collapse whitespace
//   - strip punctuation except intra-word ' and -
//   - trim
//
// This is used as input to claim_id hash computation.
func CanonicalClaimText(claimText string) string {
	// Lowercase
	text := strings.ToLower(claimText)

	// Strip punctuation except intra-word ' and -
	text = stripPunctuation(text)

	// Collapse whitespace
	text = multiSpaceRegex.ReplaceAllString(text, " ")

	// Trim
	text = strings.TrimSpace(text)

	return text
}

// CanonicalEvidenceQuote produces identity-stable evidence text.
//
// Similar normalization pipeline to CanonicalClaimText per spec §8.2.
// This is used as input to claim_id hash computation.
func CanonicalEvidenceQuote(evidence string) string {
	// Same transformations as claim text
	return CanonicalClaimText(evidence)
}

// stripPunctuation removes punctuation while preserving intra-word ' and -.
func stripPunctuation(text string) string {
	var builder strings.Builder
	builder.Grow(len(text))

	runes := []rune(text)
	for i, r := range runes {
		// Always keep letters, digits, and whitespace
		if unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsSpace(r) {
			builder.WriteRune(r)
			continue
		}

		// Keep ' and - only if they're intra-word
		if r == '\'' || r == '-' {
			// Check if it's between two letters
			prevIsLetter := i > 0 && unicode.IsLetter(runes[i-1])
			nextIsLetter := i < len(runes)-1 && unicode.IsLetter(runes[i+1])
			if prevIsLetter && nextIsLetter {
				builder.WriteRune(r)
			}
			continue
		}

		// Skip all other punctuation
	}

	return builder.String()
}

// ComputeClaimID generates the v2.2 claim fingerprint.
//
// Per spec §8.3:
//
//	claim_id = hash("v2.2" + doc_id + canonical_claim_text + canonical_evidence_quote)
//
// The ID is 16 hex characters (64 bits).
//
// IMPORTANT: Claim IDs MUST NOT depend on evidence matcher success (offsets).
func ComputeClaimID(docID, claimText, evidenceQuote string) string {
	canonical := CanonicalClaimText(claimText)
	canonicalEvidence := CanonicalEvidenceQuote(evidenceQuote)

	h := sha256.New()
	h.Write([]byte("v2.2"))
	h.Write([]byte(docID))
	h.Write([]byte(canonical))
	h.Write([]byte(canonicalEvidence))

	return hex.EncodeToString(h.Sum(nil)[:8])
}

// ComputeRelationID generates the v2.2 relation fingerprint.
//
// Per spec §8.5:
//
//	relation_id = hash("v2.2" + source_claim_id + target_claim_id + relation_type + direction)
//
// The ID is 16 hex characters (64 bits).
func ComputeRelationID(sourceClaimID, targetClaimID, relationType, direction string) string {
	h := sha256.New()
	h.Write([]byte("v2.2"))
	h.Write([]byte(sourceClaimID))
	h.Write([]byte(targetClaimID))
	h.Write([]byte(relationType))
	h.Write([]byte(direction))

	return hex.EncodeToString(h.Sum(nil)[:8])
}

// ComputeDocID generates a stable document identifier from a normalized path.
//
// This is used as the doc_id component in claim_id computation.
func ComputeDocID(normalizedPath string) string {
	h := sha256.Sum256([]byte(normalizedPath))
	return hex.EncodeToString(h[:8])
}

// TokenJaccard computes Jaccard similarity over lowercase alphanumeric tokens.
//
// Used for claim deduplication per spec §8.4:
//
//	similarity(canonical_claim_text) >= 0.92
func TokenJaccard(a, b string) float64 {
	tokensA := tokenize(a)
	tokensB := tokenize(b)

	if len(tokensA) == 0 && len(tokensB) == 0 {
		return 1.0
	}
	if len(tokensA) == 0 || len(tokensB) == 0 {
		return 0.0
	}

	setA := make(map[string]bool)
	for _, t := range tokensA {
		setA[t] = true
	}

	setB := make(map[string]bool)
	for _, t := range tokensB {
		setB[t] = true
	}

	intersection := 0
	for t := range setA {
		if setB[t] {
			intersection++
		}
	}

	union := len(setA) + len(setB) - intersection
	if union == 0 {
		return 1.0
	}

	return float64(intersection) / float64(union)
}

// TrigramJaccard computes Jaccard similarity over character 3-grams.
//
// Used for evidence signature similarity per spec §8.4:
//
//	evidence signature similarity >= 0.85
func TrigramJaccard(a, b string) float64 {
	trigramsA := trigrams(a)
	trigramsB := trigrams(b)

	if len(trigramsA) == 0 && len(trigramsB) == 0 {
		return 1.0
	}
	if len(trigramsA) == 0 || len(trigramsB) == 0 {
		return 0.0
	}

	setA := make(map[string]bool)
	for _, t := range trigramsA {
		setA[t] = true
	}

	setB := make(map[string]bool)
	for _, t := range trigramsB {
		setB[t] = true
	}

	intersection := 0
	for t := range setA {
		if setB[t] {
			intersection++
		}
	}

	union := len(setA) + len(setB) - intersection
	if union == 0 {
		return 1.0
	}

	return float64(intersection) / float64(union)
}

// tokenize splits text into lowercase alphanumeric tokens.
func tokenize(text string) []string {
	text = strings.ToLower(text)
	var tokens []string
	var current strings.Builder

	for _, r := range text {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			current.WriteRune(r)
		} else if current.Len() > 0 {
			tokens = append(tokens, current.String())
			current.Reset()
		}
	}

	if current.Len() > 0 {
		tokens = append(tokens, current.String())
	}

	return tokens
}

// trigrams generates all 3-character sequences from text.
func trigrams(text string) []string {
	// Normalize for comparison
	text = strings.ToLower(text)
	text = multiSpaceRegex.ReplaceAllString(text, " ")
	text = strings.TrimSpace(text)

	runes := []rune(text)
	if len(runes) < 3 {
		if len(runes) > 0 {
			return []string{string(runes)}
		}
		return nil
	}

	result := make([]string, 0, len(runes)-2)
	for i := 0; i <= len(runes)-3; i++ {
		result = append(result, string(runes[i:i+3]))
	}

	return result
}

// IsDuplicateClaim checks if two claims should be deduplicated.
//
// Per spec §8.4, two claims within a doc MAY dedupe if:
//   - similarity(canonical_claim_text) >= 0.92
//   - evidence signature similarity >= 0.85
func IsDuplicateClaim(claimTextA, evidenceA, claimTextB, evidenceB string) bool {
	// Canonicalize
	canonA := CanonicalClaimText(claimTextA)
	canonB := CanonicalClaimText(claimTextB)
	canonEvidenceA := CanonicalEvidenceQuote(evidenceA)
	canonEvidenceB := CanonicalEvidenceQuote(evidenceB)

	// Check claim text similarity
	claimSimilarity := TokenJaccard(canonA, canonB)
	if claimSimilarity < 0.92 {
		return false
	}

	// Check evidence signature similarity
	evidenceSimilarity := TrigramJaccard(canonEvidenceA, canonEvidenceB)
	return evidenceSimilarity >= 0.85
}
