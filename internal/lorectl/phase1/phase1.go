package phase1

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log"
	"regexp"
	"strings"

	contextwindow "npc_service/internal/lorectl/context"
	"npc_service/internal/lorectl/metadata"
	"npc_service/internal/lorectl/models"

	"golang.org/x/text/unicode/norm"
)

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
		case '\u201C', '\u201D':
			builder.WriteRune('"')
		case '\u2018', '\u2019':
			builder.WriteRune('\'')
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

// ParseClaimsOutput parses Phase 1 LLM output
// Spec reference: Section 3 (Phase 1), Section 19.2
func ParseClaimsOutput(raw string, chunk models.Chunk, chunkMeta *models.ChunkMetadata, contextCfg contextwindow.Config) ([]models.Claim, error) {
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

	var claims []models.Claim
	for i := claimsStart + 1; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		if line == "" {
			continue
		}
		if strings.HasSuffix(line, ":") {
			break
		}
		if !strings.HasPrefix(line, "- ") {
			return nil, fmt.Errorf("invalid claim line (missing bullet): %s", line)
		}

		claim, err := parseClaimLine(line[2:], chunk, chunkMeta, contextCfg)
		if err != nil {
			return nil, fmt.Errorf("parse claim line: %w", err)
		}
		if err := ValidateClaim(claim); err != nil {
			return nil, fmt.Errorf("validate claim: %w", err)
		}

		claims = append(claims, claim)
	}

	return claims, nil
}

// parseClaimLine parses a single claim line
// Format: <claim> | <evidence> | <full sentence>
func parseClaimLine(line string, chunk models.Chunk, chunkMeta *models.ChunkMetadata, contextCfg contextwindow.Config) (models.Claim, error) {
	parts := strings.Split(line, "|")
	if len(parts) != 3 {
		return models.Claim{}, fmt.Errorf("expected 3 parts, got %d", len(parts))
	}

	claimTextRaw := strings.TrimSpace(parts[0])
	evidenceRaw := strings.TrimSpace(parts[1])
	fullSentenceRaw := strings.TrimSpace(parts[2])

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

	chunkRaw, chunkNorm, evidenceRawNorm, evidenceNorm := normalizeEvidenceInputs(chunk.Content, evidenceRaw)
	startNorm, endNorm, matched := matchEvidence(chunk.Content, evidenceRaw)
	if debugEvidenceChecks {
		log.Printf("Phase 1 evidence check: evidence_raw=%q evidence_norm=%q chunk_raw=%q chunk_norm=%q matched=%t", evidenceRawNorm, evidenceNorm, chunkRaw, chunkNorm, matched)
	}
	if !matched {
		if debugEvidenceChecks {
			log.Printf("Phase 1 evidence mismatch: evidence_raw=%q evidence_norm=%q chunk_raw=%q chunk_norm=%q", evidenceRawNorm, evidenceNorm, chunkRaw, chunkNorm)
		}
		return models.Claim{}, fmt.Errorf("evidence not found in chunk: %s", evidenceRawNorm)
	}
	_ = startNorm
	_ = endNorm

	offsetStart, offsetEnd, err := findEvidenceOffsets(chunk.Content, evidence, fullSentence)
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
	}, nil
}

// findEvidenceOffsets locates evidence in chunk content
// Spec reference: Section 19.2, 19.3
func findEvidenceOffsets(content, evidence, fullSentence string) (int, int, error) {
	if fullSentence != "" {
		sentenceIdx := strings.Index(content, fullSentence)
		if sentenceIdx != -1 {
			sentenceContent := content[sentenceIdx : sentenceIdx+len(fullSentence)]
			evidenceIdx := strings.Index(sentenceContent, evidence)
			if evidenceIdx != -1 {
				offsetStart := sentenceIdx + evidenceIdx
				offsetEnd := offsetStart + len(evidence)
				if strings.Count(content, evidence) > 1 {
					log.Printf("WARNING: Evidence appears multiple times in chunk; using first occurrence at offset %d", offsetStart)
				}
				return offsetStart, offsetEnd, nil
			}
			log.Printf("WARNING: Evidence not found in full_sentence, falling back to direct chunk search")
		}
	}

	evidenceIdx := strings.Index(content, evidence)
	if evidenceIdx == -1 {
		return 0, 0, fmt.Errorf("evidence not found in chunk: %s", evidence)
	}

	secondOccurrence := strings.Index(content[evidenceIdx+1:], evidence)
	if secondOccurrence != -1 {
		log.Printf("WARNING: Evidence appears multiple times in chunk; using first occurrence at offset %d", evidenceIdx)
	}

	offsetStart := evidenceIdx
	offsetEnd := offsetStart + len(evidence)
	return offsetStart, offsetEnd, nil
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
