package phase1

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log"
	"regexp"
	"strings"

	"npc_service/internal/lorectl/models"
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

For each claim, include the full original sentence containing the evidence.
Format:
CLAIMS:
- <claim> | <evidence> | <full sentence>

---
<document>
%s
</document>`

// RunPhase1 executes Phase 1 on a chunk
// Spec reference: Section 3 (Phase 1)
func RunPhase1(ctx context.Context, client LLMClient, chunk models.Chunk) ([]models.Claim, error) {
	prompt := fmt.Sprintf(Phase1Prompt, chunk.Content)

	raw, err := client.Generate(ctx, prompt)
	if err != nil {
		return nil, fmt.Errorf("LLM generate: %w", err)
	}

	claims, err := ParseClaimsOutput(raw, chunk)
	if err != nil {
		return nil, OutputError{Err: fmt.Errorf("parse output: %w", err)}
	}

	return claims, nil
}

// ParseClaimsOutput parses Phase 1 LLM output
// Spec reference: Section 3 (Phase 1), Section 19.2
func ParseClaimsOutput(raw string, chunk models.Chunk) ([]models.Claim, error) {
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

		claim, err := parseClaimLine(line[2:], chunk)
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
func parseClaimLine(line string, chunk models.Chunk) (models.Claim, error) {
	parts := strings.Split(line, "|")
	if len(parts) != 3 {
		return models.Claim{}, fmt.Errorf("expected 3 parts, got %d", len(parts))
	}

	claimText := strings.TrimSpace(parts[0])
	evidence := strings.TrimSpace(parts[1])
	fullSentence := strings.TrimSpace(parts[2])

	if claimText == "" {
		return models.Claim{}, fmt.Errorf("empty claim_text in claim line")
	}
	if evidence == "" {
		return models.Claim{}, fmt.Errorf("empty evidence in claim line")
	}
	if fullSentence == "" {
		return models.Claim{}, fmt.Errorf("empty full_sentence in claim line")
	}

	offsetStart, offsetEnd, err := findEvidenceOffsets(chunk.Content, evidence, fullSentence)
	if err != nil {
		return models.Claim{}, fmt.Errorf("find evidence offsets: %w", err)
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
