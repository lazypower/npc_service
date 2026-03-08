package phase1

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log"
	"regexp"
	"strings"
	"time"

	contextwindow "npc_service/internal/lorectl/context"
	"npc_service/internal/lorectl/metadata"
	"npc_service/internal/lorectl/models"

	"golang.org/x/text/unicode/norm"
)

// Note: phase1 uses its own SanitizeText/normalizeUnicode for evidence matching
// which includes lowercasing. The normalize package provides v2.2 normalization
// without lowercasing. Evidence matching in phase1 relies on the lowercased
// comparison for case-insensitive matching.

// OutputError marks malformed Phase 1 outputs.
type OutputError struct {
	Err error
}

func (e OutputError) Error() string {
	return e.Err.Error()
}

func (e OutputError) Unwrap() error {
	return e.Err
}

// LLMClient interface for dependency injection
type LLMClient interface {
	Generate(ctx context.Context, prompt string) (string, error)
}

var claimIDRegex = regexp.MustCompile(`^[0-9a-f]{16}$`)

// ClaimParseResult holds both successful claims and failures from parsing
type ClaimParseResult struct {
	Claims   []models.Claim
	Failures []models.FailedClaim
}

var markdownImageRegex = regexp.MustCompile(`!\[([^\]]*)\]\([^)]+\)`)
var markdownLinkRegex = regexp.MustCompile(`\[([^\]]+)\]\([^)]+\)`)
var markdownHeadingRegex = regexp.MustCompile(`(?m)^\s{0,3}#+\s*`)
var markdownBoldAsteriskRegex = regexp.MustCompile(`\*\*([^*]+)\*\*`)
var markdownBoldUnderscoreRegex = regexp.MustCompile(`__([^_]+)__`)
var markdownItalicAsteriskRegex = regexp.MustCompile(`\*([^*]+)\*`)
var markdownItalicUnderscoreRegex = regexp.MustCompile(`_([^_]+)_`)

var unicodeStripChars = map[rune]struct{}{
	'\u200B': {},
	'\u200C': {},
	'\u200D': {},
	'\u2060': {},
	'\u00AD': {},
}

// SanitizeText normalizes text for deterministic hashing and offsets.
func SanitizeText(input string) string {
	return normalizeUnicode(input)
}

var debugEvidenceChecks bool

// SetDebug enables or disables debug logging for evidence validation.
func SetDebug(enabled bool) {
	debugEvidenceChecks = enabled
}

// Phase1Prompt is the full Phase 1 LLM prompt
// Spec reference: Appendix B + Section 19.1
const Phase1Prompt = `Your task: Read the provided text and extract ONLY statements that are explicitly present in the text.
Do NOT infer, interpret, summarize, or add missing information.

Output MUST follow this exact format:

CLAIMS:
- <claim text> | <verbatim substring from the text that supports the claim> | <full original sentence>
- <claim text> | <verbatim substring from the text that supports the claim> | <full original sentence>

RULES:
1. Only extract claims explicitly present in the text.
2. Evidence must be a direct substring copied from the text.
3. Full sentence must be the complete sentence containing the evidence.
4. If the text provides no claims, return CLAIMS: with no bullets.
5. Use bullet lists exactly as shown. No numbering.
6. Do not output ANY text outside the specified format.
7. Do not add explanations, apologies, or commentary.
8. Do not infer missing subjects, verbs, or objects. Use only what appears in the text.
9. Split multi-fact sentences into multiple bullet points.

Evidence must be the SMALLEST POSSIBLE continuous substring that supports the claim.
Do NOT output entire sentences as evidence.
Do NOT normalize grammar, spacing, punctuation, or casing.
Do NOT merge multiple separate text spans into one.
Only output ONE contiguous substring that appears exactly, byte-for-byte, in the raw input.
If no such substring exists, OMIT THE CLAIM.

For each claim, include the full original sentence containing the evidence.
Format:
CLAIMS:
- <claim> | <evidence> | <full sentence>

---
<document>
%s
</document>`

// CleanMarkdown removes common markdown syntax for evidence matching.
func CleanMarkdown(input string) string {
	cleaned := markdownImageRegex.ReplaceAllString(input, "$1")
	cleaned = markdownLinkRegex.ReplaceAllString(cleaned, "$1")
	cleaned = markdownHeadingRegex.ReplaceAllString(cleaned, "")
	cleaned = markdownBoldAsteriskRegex.ReplaceAllString(cleaned, "$1")
	cleaned = markdownBoldUnderscoreRegex.ReplaceAllString(cleaned, "$1")
	cleaned = markdownItalicAsteriskRegex.ReplaceAllString(cleaned, "$1")
	cleaned = markdownItalicUnderscoreRegex.ReplaceAllString(cleaned, "$1")
	cleaned = strings.ReplaceAll(cleaned, "*", "")
	cleaned = strings.ReplaceAll(cleaned, "_", "")
	return cleaned
}

func normalizeUnicode(input string) string {
	cleaned := CleanMarkdown(input)
	cleaned = strings.ReplaceAll(cleaned, "\r\n", "\n")
	cleaned = strings.ReplaceAll(cleaned, "\r", "\n")
	normalized := norm.NFKC.String(cleaned)
	var builder strings.Builder
	builder.Grow(len(normalized))
	for _, r := range normalized {
		if _, found := unicodeStripChars[r]; found {
			continue
		}
		switch r {
		case '\u00A0':
			builder.WriteRune(' ')
		case '\u2013', '\u2014', '\u2015':
			builder.WriteRune('-')
		case '\u201C', '\u201D', '\u2018', '\u2019', '\'':
			// Normalize all quote types to double quote for consistent matching
			builder.WriteRune('"')
		default:
			builder.WriteRune(r)
		}
	}
	collapsed := strings.Join(strings.Fields(builder.String()), " ")
	return strings.ToLower(collapsed)
}

func normalizeEvidenceInputs(chunk, evidence string) (string, string, string, string) {
	chunkRaw := chunk
	evidenceRaw := evidence
	chunkNorm := SanitizeText(chunk)
	evidenceNorm := SanitizeText(evidence)
	return chunkRaw, chunkNorm, evidenceRaw, evidenceNorm
}

// stripLLMQuotes removes leading/trailing quotes that LLMs often add around verbatim evidence.
// This handles both regular quotes and fancy quotes that get normalized to regular quotes.
func stripLLMQuotes(s string) string {
	// First normalize fancy quotes to regular quotes for consistent stripping
	s = strings.ReplaceAll(s, "\u201C", "\"") // left double quote
	s = strings.ReplaceAll(s, "\u201D", "\"") // right double quote
	s = strings.ReplaceAll(s, "\u2018", "'")  // left single quote
	s = strings.ReplaceAll(s, "\u2019", "'")  // right single quote

	// Strip matching quotes
	if len(s) >= 2 {
		if (s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'') {
			return s[1 : len(s)-1]
		}
	}
	return s
}

func matchEvidence(chunk, evidence string) (int, int, bool) {
	_, chunkNorm, _, evidenceNorm := normalizeEvidenceInputs(chunk, evidence)
	if evidenceNorm == "" || chunkNorm == "" {
		return 0, 0, false
	}

	idx := strings.Index(chunkNorm, evidenceNorm)
	if idx == -1 {
		return 0, 0, false
	}

	return idx, idx + len(evidenceNorm), true
}

// RunPhase1 executes Phase 1 on a chunk
// Spec reference: Section 3 (Phase 1)
func RunPhase1(ctx context.Context, client LLMClient, chunk models.Chunk) ([]models.Claim, error) {
	prompt := fmt.Sprintf(Phase1Prompt, chunk.Content)

	raw, err := client.Generate(ctx, prompt)
	if err != nil {
		return nil, fmt.Errorf("LLM generate: %w", err)
	}

	// Call new function with nil metadata and disabled context for backward compatibility
	claims, err := ParseClaimsOutput(raw, chunk, nil, contextwindow.Config{Enabled: false})
	if err != nil {
		return nil, OutputError{Err: fmt.Errorf("parse output: %w", err)}
	}

	return claims, nil
}

// ParseClaimsOutput parses Phase 1 LLM output (legacy - fails on first error)
// Spec reference: Section 3 (Phase 1), Section 19.2
func ParseClaimsOutput(raw string, chunk models.Chunk, chunkMeta *models.ChunkMetadata, contextCfg contextwindow.Config) ([]models.Claim, error) {
	result, err := ParseClaimsOutputWithQueue(raw, chunk, chunkMeta, contextCfg)
	if err != nil {
		return nil, err
	}
	// Legacy behavior: fail if any claims failed to parse
	if len(result.Failures) > 0 {
		return nil, fmt.Errorf("parse claim line: %s", result.Failures[0].Error)
	}
	return result.Claims, nil
}

// ParseClaimsOutputWithQueue parses Phase 1 LLM output, collecting failures into a queue
// instead of failing on the first error. Returns both successful claims and failures.
func ParseClaimsOutputWithQueue(raw string, chunk models.Chunk, chunkMeta *models.ChunkMetadata, contextCfg contextwindow.Config) (*ClaimParseResult, error) {
	lines := strings.Split(raw, "\n")

	claimsStart := -1
	for i, line := range lines {
		if strings.TrimSpace(line) == "CLAIMS:" {
			claimsStart = i
			break
		}
	}

	if claimsStart == -1 {
		return nil, fmt.Errorf("CLAIMS: section not found")
	}

	result := &ClaimParseResult{
		Claims:   []models.Claim{},
		Failures: []models.FailedClaim{},
	}

	now := time.Now().UTC().Format(time.RFC3339)

	for i := claimsStart + 1; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		if line == "" {
			continue
		}
		if strings.HasSuffix(line, ":") {
			break
		}

		// Handle missing bullet gracefully
		claimContent := line
		if strings.HasPrefix(line, "- ") {
			claimContent = line[2:]
		} else if strings.HasPrefix(line, "-") {
			claimContent = line[1:]
		} else {
			// Queue as failure - missing bullet format
			result.Failures = append(result.Failures, models.FailedClaim{
				ChunkID:   chunk.ChunkID,
				RawLine:   line,
				Error:     "invalid claim line (missing bullet)",
				Phase:     "parse",
				Attempts:  1,
				Timestamp: now,
			})
			log.Printf("WARNING: Failed to parse claim, queued for review: missing bullet format")
			continue
		}

		claim, err := parseClaimLine(claimContent, chunk, chunkMeta, contextCfg)
		if err != nil {
			// Determine failure phase
			phase := "parse"
			if strings.Contains(err.Error(), "evidence not found") {
				phase = "evidence_match"
			}
			result.Failures = append(result.Failures, models.FailedClaim{
				ChunkID:   chunk.ChunkID,
				RawLine:   line,
				Error:     err.Error(),
				Phase:     phase,
				Attempts:  1,
				Timestamp: now,
			})
			log.Printf("WARNING: Failed to parse claim, queued for review: %v", err)
			continue
		}

		if err := ValidateClaim(claim); err != nil {
			result.Failures = append(result.Failures, models.FailedClaim{
				ChunkID:   chunk.ChunkID,
				RawLine:   line,
				Error:     fmt.Sprintf("validation: %v", err),
				Phase:     "validate",
				Attempts:  1,
				Timestamp: now,
			})
			log.Printf("WARNING: Failed to validate claim, queued for review: %v", err)
			continue
		}

		result.Claims = append(result.Claims, claim)
	}

	return result, nil
}

// parseClaimLine parses a single claim line
// Format: <claim> | <evidence> | <full sentence>
func parseClaimLine(line string, chunk models.Chunk, chunkMeta *models.ChunkMetadata, contextCfg contextwindow.Config) (models.Claim, error) {
	// First try splitting on " | " (pipe with spaces) for cleaner parsing
	parts := strings.Split(line, " | ")
	if len(parts) < 3 {
		// Fall back to splitting on just "|"
		parts = strings.Split(line, "|")
	}

	if len(parts) < 3 {
		return models.Claim{}, fmt.Errorf("expected 3 parts, got %d", len(parts))
	}

	// If we got more than 3 parts, the evidence or full_sentence contained pipes
	// Assume format: claim | evidence (with pipes) | full_sentence
	// The full_sentence is typically the last part, so join middle parts as evidence
	if len(parts) > 3 {
		// Last part is full_sentence, first is claim, everything else is evidence
		claimPart := parts[0]
		fullSentencePart := parts[len(parts)-1]
		evidencePart := strings.Join(parts[1:len(parts)-1], "|")
		parts = []string{claimPart, evidencePart, fullSentencePart}
	}

	claimTextRaw := strings.TrimSpace(parts[0])
	evidenceRaw := stripLLMQuotes(strings.TrimSpace(parts[1]))
	fullSentenceRaw := stripLLMQuotes(strings.TrimSpace(parts[2]))

	if claimTextRaw == "" {
		return models.Claim{}, fmt.Errorf("empty claim_text in claim line")
	}
	if evidenceRaw == "" {
		return models.Claim{}, fmt.Errorf("empty evidence in claim line")
	}
	if fullSentenceRaw == "" {
		return models.Claim{}, fmt.Errorf("empty full_sentence in claim line")
	}

	claimText := SanitizeText(claimTextRaw)
	evidence := SanitizeText(evidenceRaw)
	fullSentence := SanitizeText(fullSentenceRaw)
	if claimText == "" {
		return models.Claim{}, fmt.Errorf("empty claim_text after sanitization")
	}
	if evidence == "" {
		return models.Claim{}, fmt.Errorf("empty evidence after sanitization")
	}
	if fullSentence == "" {
		return models.Claim{}, fmt.Errorf("empty full_sentence after sanitization")
	}

	// Find evidence offsets using exact match first, then fuzzy matching fallback
	offsetStart, offsetEnd, err := findEvidenceOffsets(chunk.Content, evidenceRaw, fullSentenceRaw)
	if err != nil {
		return models.Claim{}, fmt.Errorf("find evidence offsets: %w", err)
	}

	// Phase 10.2: Extract context window from raw_text
	var contextWindow string
	if chunkMeta != nil && chunkMeta.RawText != "" {
		contextWindow = contextwindow.ExtractWindowSafe(
			chunkMeta.RawText,
			offsetStart,
			offsetEnd,
			contextCfg,
		)
	}

	claimID := computeClaimID(claimText, offsetStart, offsetEnd)
	if !claimIDRegex.MatchString(claimID) {
		return models.Claim{}, fmt.Errorf("invalid claim ID format: %s", claimID)
	}

	// Phase 10.3: Inherit tier/world/timeline from chunk metadata
	var tier, world, timeline string
	if chunkMeta != nil {
		tier = chunkMeta.DocumentTier
		world = chunkMeta.DocumentWorld
		timeline = chunkMeta.DocumentTimeline
	}
	if tier == "" {
		tier = "public" // Default tier
	}

	return models.Claim{
		ClaimID:          claimID,
		ChunkID:          chunk.ChunkID,
		ClaimText:        claimText,
		Evidence:         evidence,
		OffsetStartBytes: offsetStart,
		OffsetEndBytes:   offsetEnd,
		FullSentence:     fullSentence,
		NounNameHint:     "",
		ContextWindow:    contextWindow, // Phase 10.2: NEW
		Tier:             tier,          // Phase 10.3: NEW
		World:            world,         // Phase 10.3: NEW
		Timeline:         timeline,      // Phase 10.3: NEW
	}, nil
}

// normalizeQuotes converts all quote types to a canonical form for matching.
// This handles LLM returning single quotes when source has double quotes or vice versa.
func normalizeQuotes(s string) string {
	// Normalize all quote types to straight double quote
	s = strings.ReplaceAll(s, "\u201C", "\"") // left double quote
	s = strings.ReplaceAll(s, "\u201D", "\"") // right double quote
	s = strings.ReplaceAll(s, "\u2018", "'")  // left single quote -> straight single
	s = strings.ReplaceAll(s, "\u2019", "'")  // right single quote -> straight single
	// Convert all single quotes to double for canonical matching
	s = strings.ReplaceAll(s, "'", "\"")
	return s
}

// findEvidenceOffsets locates evidence in chunk content using case-insensitive matching
// Spec reference: Section 19.2, 19.3
func findEvidenceOffsets(content, evidence, fullSentence string) (int, int, error) {
	// Use case-insensitive matching to handle LLM casing variations
	// Also normalize quotes to handle LLM changing quote types
	contentLower := normalizeQuotes(strings.ToLower(content))
	evidenceLower := normalizeQuotes(strings.ToLower(evidence))
	fullSentenceLower := normalizeQuotes(strings.ToLower(fullSentence))

	if fullSentence != "" {
		sentenceIdx := strings.Index(contentLower, fullSentenceLower)
		if sentenceIdx != -1 {
			sentenceContent := contentLower[sentenceIdx : sentenceIdx+len(fullSentenceLower)]
			evidenceIdx := strings.Index(sentenceContent, evidenceLower)
			if evidenceIdx != -1 {
				offsetStart := sentenceIdx + evidenceIdx
				offsetEnd := offsetStart + len(evidence)
				if strings.Count(contentLower, evidenceLower) > 1 {
					log.Printf("WARNING: Evidence appears multiple times in chunk; using first occurrence at offset %d", offsetStart)
				}
				return offsetStart, offsetEnd, nil
			}
			log.Printf("WARNING: Evidence not found in full_sentence, falling back to direct chunk search")
		}
	}

	// Try exact match first
	evidenceIdx := strings.Index(contentLower, evidenceLower)
	if evidenceIdx != -1 {
		secondOccurrence := strings.Index(contentLower[evidenceIdx+1:], evidenceLower)
		if secondOccurrence != -1 {
			log.Printf("WARNING: Evidence appears multiple times in chunk; using first occurrence at offset %d", evidenceIdx)
		}
		return evidenceIdx, evidenceIdx + len(evidence), nil
	}

	// Exact match failed - try fuzzy matching
	fuzzyIdx, fuzzyLen, similarity := findFuzzyMatch(contentLower, evidenceLower, 0.70)
	if fuzzyIdx != -1 {
		log.Printf("WARNING: Using fuzzy match (%.1f%% word overlap) for evidence at offset %d", similarity*100, fuzzyIdx)
		return fuzzyIdx, fuzzyIdx + fuzzyLen, nil
	}

	return 0, 0, fmt.Errorf("evidence not found in chunk: %s", evidence)
}

// findFuzzyMatch finds the best matching substring using word overlap (Jaccard similarity).
// Returns (startIndex, length, similarity) or (-1, 0, 0) if no match above threshold.
func findFuzzyMatch(content, evidence string, minSimilarity float64) (int, int, float64) {
	evidenceWords := tokenizeWords(evidence)
	if len(evidenceWords) == 0 {
		return -1, 0, 0
	}

	// Create a set of evidence words for fast lookup
	evidenceSet := make(map[string]bool)
	for _, w := range evidenceWords {
		evidenceSet[w] = true
	}

	// Sliding window approach: try different window sizes around evidence length
	contentWords := tokenizeWords(content)
	if len(contentWords) == 0 {
		return -1, 0, 0
	}

	bestIdx := -1
	bestLen := 0
	bestSimilarity := 0.0

	// Try window sizes from 80% to 120% of evidence word count
	minWindow := max(1, len(evidenceWords)*8/10)
	maxWindow := min(len(contentWords), len(evidenceWords)*12/10+2)

	for windowSize := minWindow; windowSize <= maxWindow; windowSize++ {
		for i := 0; i <= len(contentWords)-windowSize; i++ {
			windowWords := contentWords[i : i+windowSize]

			// Calculate Jaccard similarity
			windowSet := make(map[string]bool)
			for _, w := range windowWords {
				windowSet[w] = true
			}

			intersection := 0
			for w := range evidenceSet {
				if windowSet[w] {
					intersection++
				}
			}

			union := len(evidenceSet)
			for w := range windowSet {
				if !evidenceSet[w] {
					union++
				}
			}

			if union == 0 {
				continue
			}

			similarity := float64(intersection) / float64(union)
			if similarity > bestSimilarity && similarity >= minSimilarity {
				// Find byte position of this window in original content
				byteIdx := findWordBytePosition(content, contentWords, i)
				if byteIdx != -1 {
					// Calculate byte length of the window
					endWordIdx := i + windowSize - 1
					endByteIdx := findWordBytePosition(content, contentWords, endWordIdx)
					if endByteIdx != -1 {
						// Find end of the last word
						wordEnd := endByteIdx + len(contentWords[endWordIdx])
						bestIdx = byteIdx
						bestLen = wordEnd - byteIdx
						bestSimilarity = similarity
					}
				}
			}
		}
	}

	return bestIdx, bestLen, bestSimilarity
}

// tokenizeWords splits text into lowercase words, removing punctuation.
func tokenizeWords(text string) []string {
	var words []string
	var current strings.Builder

	for _, r := range strings.ToLower(text) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			current.WriteRune(r)
		} else if current.Len() > 0 {
			words = append(words, current.String())
			current.Reset()
		}
	}
	if current.Len() > 0 {
		words = append(words, current.String())
	}
	return words
}

// findWordBytePosition finds the byte position of the nth word in content.
func findWordBytePosition(content string, words []string, wordIdx int) int {
	if wordIdx < 0 || wordIdx >= len(words) {
		return -1
	}

	targetWord := words[wordIdx]
	contentLower := strings.ToLower(content)
	wordCount := 0
	var current strings.Builder
	startIdx := 0

	for i, r := range contentLower {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			if current.Len() == 0 {
				startIdx = i
			}
			current.WriteRune(r)
		} else if current.Len() > 0 {
			if current.String() == targetWord && wordCount == wordIdx {
				return startIdx
			}
			wordCount++
			if wordCount > wordIdx {
				break
			}
			current.Reset()
		}
	}
	// Check last word
	if current.Len() > 0 && current.String() == targetWord && wordCount == wordIdx {
		return startIdx
	}
	return -1
}

// computeClaimID generates deterministic claim ID
// Spec reference: Section 18.2, 19.4
func computeClaimID(claimText string, offsetStart, offsetEnd int) string {
	data := fmt.Sprintf("%s%d%d", claimText, offsetStart, offsetEnd)
	hash := sha256.Sum256([]byte(data))
	return hex.EncodeToString(hash[:8])
}

// ValidateClaim validates a single claim
func ValidateClaim(claim models.Claim) error {
	if !claimIDRegex.MatchString(claim.ClaimID) {
		return fmt.Errorf("invalid claim_id format: %s", claim.ClaimID)
	}
	if claim.ChunkID == "" {
		return fmt.Errorf("missing chunk_id")
	}
	if claim.ClaimText == "" {
		return fmt.Errorf("missing claim_text")
	}
	if claim.Evidence == "" {
		return fmt.Errorf("missing evidence")
	}
	if claim.FullSentence == "" {
		return fmt.Errorf("missing full_sentence")
	}
	if claim.OffsetStartBytes < 0 || claim.OffsetEndBytes <= claim.OffsetStartBytes {
		return fmt.Errorf("invalid byte offsets: [%d, %d)", claim.OffsetStartBytes, claim.OffsetEndBytes)
	}

	return nil
}

// RunPhase1WithMetadata executes Phase 1 with noun hint resolution and context windows
// Phase 10.1: NEW function for dual-pass integration
// Phase 10.2: Extended with context window extraction
func RunPhase1WithMetadata(ctx context.Context, client LLMClient, chunk models.Chunk, chunkMeta *models.ChunkMetadata, contextCfg contextwindow.Config) ([]models.Claim, error) {
	// Existing Phase 1 logic (unchanged)
	prompt := fmt.Sprintf(Phase1Prompt, chunk.Content)
	raw, err := client.Generate(ctx, prompt)
	if err != nil {
		return nil, fmt.Errorf("LLM generate: %w", err)
	}

	// Phase 10.2: Pass context config to parser
	claims, err := ParseClaimsOutput(raw, chunk, chunkMeta, contextCfg)
	if err != nil {
		return nil, OutputError{Err: fmt.Errorf("parse output: %w", err)}
	}

	// Phase 10.1: Resolve noun name hint for each claim
	if chunkMeta != nil {
		nounHint := metadata.ResolveNounNameHint(
			chunkMeta.HeadingPath,
			chunkMeta.FirstProperNoun,
			chunkMeta.TopLevelTitle,
		)

		for i := range claims {
			claims[i].NounNameHint = nounHint
		}
	}

	return claims, nil
}

// RunPhase1WithMetadataAndQueue executes Phase 1, collecting failures into a queue instead of failing
// Returns successful claims and a list of failures for later processing
func RunPhase1WithMetadataAndQueue(ctx context.Context, client LLMClient, chunk models.Chunk, chunkMeta *models.ChunkMetadata, contextCfg contextwindow.Config) (*ClaimParseResult, error) {
	prompt := fmt.Sprintf(Phase1Prompt, chunk.Content)
	raw, err := client.Generate(ctx, prompt)
	if err != nil {
		return nil, fmt.Errorf("LLM generate: %w", err)
	}

	result, err := ParseClaimsOutputWithQueue(raw, chunk, chunkMeta, contextCfg)
	if err != nil {
		return nil, OutputError{Err: fmt.Errorf("parse output: %w", err)}
	}

	// Phase 10.1: Resolve noun name hint for each claim
	if chunkMeta != nil {
		nounHint := metadata.ResolveNounNameHint(
			chunkMeta.HeadingPath,
			chunkMeta.FirstProperNoun,
			chunkMeta.TopLevelTitle,
		)

		for i := range result.Claims {
			result.Claims[i].NounNameHint = nounHint
		}
	}

	return result, nil
}
