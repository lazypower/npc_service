package phase0

import (
	"context"
	"fmt"
	"log"
	"strconv"
	"strings"

	"npc_service/internal/lorectl/metadata"
	"npc_service/internal/lorectl/models"
	"npc_service/internal/lorectl/phase1"
)

// OutputError marks malformed Phase 0 outputs.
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

// Phase0Prompt is the full Phase 0 LLM prompt
// Spec reference: Appendix A
const Phase0Prompt = `ABSOLUTE RULES — DO NOT BREAK:
- Do NOT extract information
- Do NOT summarize the text
- Do NOT list or restate any facts from the text
- Do NOT rewrite or paraphrase content
- Do NOT classify or describe the document
- Do NOT provide examples from the text
- Do NOT include quotes from the text
- Do NOT offer analysis beyond the required fields
- Do NOT infer meaning
- Do NOT interpret lists or fragments as claims
- Do NOT treat names bullets or descriptors as factual statements if they lack verbs
- Ignore headings and titles when determining eligibility. Only evaluate full sentences that contain verbs.

OUTPUT FORMAT REQUIREMENTS — DO NOT BREAK:
- Each field must be on its own line
- Never include commas
- Never include quotes
- Never place multiple fields on the same line
- The reason must be less than 12 words
- The reason must not contain punctuation of any kind
- Output must contain EXACTLY three lines and NOTHING else

eligible_for_extraction: true
reason: <short reason under 12 words>
confidence: <integer 0-100>

When evaluating eligibility, analyze all sentences inside <document>, not only the first line or heading.
---
<document>
%s
</document>`

// RunPhase0 executes Phase 0 on a chunk
// Spec reference: Section 3 (Phase 0)
func RunPhase0(ctx context.Context, client LLMClient, chunk models.Chunk) (*models.ChunkMetadata, error) {
	prompt := fmt.Sprintf(Phase0Prompt, phase1.SanitizeText(chunk.Content))

	raw, err := client.Generate(ctx, prompt)
	if err != nil {
		return nil, fmt.Errorf("LLM generate: %w", err)
	}

	meta, err := ParsePhase0Output(raw, chunk)
	if err != nil {
		return nil, OutputError{Err: fmt.Errorf("parse output: %w", err)}
	}

	if err := ValidatePhase0Output(meta); err != nil {
		return nil, OutputError{Err: fmt.Errorf("validate output: %w", err)}
	}

	return meta, nil
}

// RunPhase0WithMetadata executes Phase 0 with raw metadata binding
// Phase 10.1: NEW function for dual-pass integration
// Phase 10.3: Extended with frontmatter binding
func RunPhase0WithMetadata(ctx context.Context, client LLMClient, chunk models.Chunk, rawMeta *metadata.RawMetadata) (*models.ChunkMetadata, error) {
	// Existing Phase 0 logic (unchanged)
	prompt := fmt.Sprintf(Phase0Prompt, phase1.SanitizeText(chunk.Content))
	raw, err := client.Generate(ctx, prompt)
	if err != nil {
		return nil, fmt.Errorf("LLM generate: %w", err)
	}

	meta, err := ParsePhase0Output(raw, chunk)
	if err != nil {
		return nil, OutputError{Err: fmt.Errorf("parse output: %w", err)}
	}

	// Phase 10.1: Bind raw metadata
	meta.SanitizedHash = chunk.ChunkID // Chunk ID is sanitized hash
	meta.RawHash = rawMeta.RawHash
	meta.FilePath = rawMeta.FilePath
	meta.HeadingPath = rawMeta.HeadingPath
	meta.TopLevelTitle = rawMeta.TopLevelTitle
	meta.FirstProperNoun = rawMeta.FirstProperNoun
	meta.RawText = rawMeta.RawText
	meta.SanitizedText = chunk.Content

	// Phase 10.3: Bind frontmatter when present
	if rawMeta.Frontmatter != nil {
		fm := rawMeta.Frontmatter
		meta.DocumentID = fm.ID
		meta.DocumentType = fm.Type
		meta.DocumentTitle = fm.Title
		meta.DocumentTier = fm.Tier // Already normalized by ExtractFrontmatter
		meta.DocumentWorld = fm.World
		meta.DocumentTimeline = fm.Timeline // May be empty, that's ok
		meta.DocumentAliases = fm.Aliases
		meta.DocumentTags = fm.Tags
		meta.DocumentSource = fm.Source
	}

	if err := ValidatePhase0Output(meta); err != nil {
		return nil, OutputError{Err: fmt.Errorf("validate output: %w", err)}
	}

	return meta, nil
}

// ParsePhase0Output parses Phase 0 LLM output
// Spec reference: Section 3 (Phase 0 Output Format)
func ParsePhase0Output(raw string, chunk models.Chunk) (*models.ChunkMetadata, error) {
	lines := strings.Split(strings.TrimSpace(raw), "\n")

	// Filter empty lines
	var nonEmpty []string
	for _, line := range lines {
		if strings.TrimSpace(line) != "" {
			nonEmpty = append(nonEmpty, strings.TrimSpace(line))
		}
	}

	if len(nonEmpty) != 3 {
		return nil, fmt.Errorf("expected 3 lines, got %d", len(nonEmpty))
	}

	// Parse eligible_for_extraction
	eligible, err := parseField(nonEmpty[0], "eligible_for_extraction")
	if err != nil {
		return nil, err
	}
	eligibleBool := eligible == "true"

	// Parse reason
	reason, err := parseField(nonEmpty[1], "reason")
	if err != nil {
		return nil, err
	}

	// Truncate reason if too long (Section 18.4)
	words := strings.Fields(reason)
	if len(words) > 12 {
		reason = strings.Join(words[:12], " ")
		log.Printf("WARNING: Reason truncated to 12 words")
	}

	// Parse confidence
	confidenceStr, err := parseField(nonEmpty[2], "confidence")
	if err != nil {
		return nil, err
	}
	confidence, err := strconv.Atoi(confidenceStr)
	if err != nil {
		return nil, fmt.Errorf("parse confidence: %w", err)
	}
	if confidence < 0 || confidence > 100 {
		return nil, fmt.Errorf("confidence out of range: %d", confidence)
	}

	return &models.ChunkMetadata{
		SchemaVersion:         models.SchemaVersion,
		ChunkID:               chunk.ChunkID,
		EligibleForExtraction: eligibleBool,
		Reason:                reason,
		Confidence:            confidence,
		OffsetBytes:           chunk.OffsetBytes,
		OffsetTokens:          chunk.OffsetTokens,
		LengthTokens:          chunk.LengthTokens,
	}, nil
}

// parseField extracts value from "key: value" line
func parseField(line, expectedKey string) (string, error) {
	parts := strings.SplitN(line, ":", 2)
	if len(parts) != 2 {
		return "", fmt.Errorf("invalid line format: %s", line)
	}

	key := strings.TrimSpace(parts[0])
	value := strings.TrimSpace(parts[1])

	if key != expectedKey {
		return "", fmt.Errorf("expected key %s, got %s", expectedKey, key)
	}

	return value, nil
}

// ValidatePhase0Output validates parsed Phase 0 output
func ValidatePhase0Output(meta *models.ChunkMetadata) error {
	if meta.SchemaVersion != models.SchemaVersion {
		return fmt.Errorf("invalid schema version: %s", meta.SchemaVersion)
	}

	if meta.ChunkID == "" {
		return fmt.Errorf("missing chunk_id")
	}

	if meta.Confidence < 0 || meta.Confidence > 100 {
		return fmt.Errorf("confidence out of range: %d", meta.Confidence)
	}

	if meta.Reason == "" {
		return fmt.Errorf("missing reason")
	}

	return nil
}
