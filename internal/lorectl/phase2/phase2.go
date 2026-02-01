package phase2

import (
	"context"
	"fmt"
	"log"
	"regexp"
	"strings"

	contextwindow "npc_service/internal/lorectl/context"
	"npc_service/internal/lorectl/models"
	"npc_service/internal/lorectl/phase1"
)

// OutputError marks malformed Phase 2 outputs.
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

var relationIDRegex = regexp.MustCompile(`^[0-9a-f]{16}_\d{4}$`)

// Phase2Prompt is the full Phase 2 LLM prompt
// Spec reference: Appendix C + Section 19.2
const Phase2Prompt = `You are a relation extraction engine.

Input:
A list of CLAIMS and a list of EVIDENCE strings.
Only use these inputs. Do NOT reference the original text.

Your task:
Extract ONLY relations that are explicitly supported by the provided EVIDENCE.

A relation is a triple:
<subject> <verb> <object>

Rules:
1. Subjects, verbs, and objects MUST be copied exactly as words that appear in the EVIDENCE or CLAIMS.
2. Do NOT invent names, verbs, entities, or actions.
3. If the EVIDENCE contains no action or no subject/object pairing, do NOT force a relation.
4. Use BE-verbs ("is", "are", "was", "were") ONLY when the evidence contains them.
5. Every relation MUST reference the specific EVIDENCE line that supports it.
6. You MUST output relations in this exact format:

<subject> | <verb> | <object> || "<verbatim substring>"

7. Do not output CLAIMS.
8. Do not output EVIDENCE.
9. Do not summarize.
10. Do not add commentary.
11. You MUST output the raw evidence string exactly as it appears in the text.
12. You MUST NOT output byte offsets.

If no relations exist, output:

RELATIONS:

---
CLAIMS:
%s

EVIDENCE:
%s
`

// RunPhase2 executes Phase 2 on a chunk's claims
// Spec reference: Section 3 (Phase 2)
// Phase 10.2: Extended with context window extraction
func RunPhase2(ctx context.Context, client LLMClient, chunk models.Chunk, claims []models.Claim, chunkMeta *models.ChunkMetadata, contextCfg contextwindow.Config) ([]models.Relation, error) {
	claimsSection := buildClaimsSection(claims)
	evidenceSection := buildEvidenceSection(claims)

	prompt := fmt.Sprintf(Phase2Prompt, claimsSection, evidenceSection)

	raw, err := client.Generate(ctx, prompt)
	if err != nil {
		return nil, fmt.Errorf("LLM generate: %w", err)
	}

	relations, err := ParseRelationsOutput(raw, chunk, chunkMeta, contextCfg)
	if err != nil {
		return nil, OutputError{Err: fmt.Errorf("parse output: %w", err)}
	}

	relations, err = AssignRelations(chunk.ChunkID, relations, claims)
	if err != nil {
		return nil, OutputError{Err: fmt.Errorf("assign relations: %w", err)}
	}

	return relations, nil
}

// RunPhase2Legacy executes Phase 2 without context windows (backward compatibility)
func RunPhase2Legacy(ctx context.Context, client LLMClient, chunk models.Chunk, claims []models.Claim) ([]models.Relation, error) {
	// Call new function with nil metadata and disabled context
	return RunPhase2(ctx, client, chunk, claims, nil, contextwindow.Config{Enabled: false})
}

// buildClaimsSection formats claims for LLM prompt
func buildClaimsSection(claims []models.Claim) string {
	lines := make([]string, 0, len(claims))
	for _, claim := range claims {
		lines = append(lines, fmt.Sprintf("- %s", claim.ClaimText))
	}
	return strings.Join(lines, "\n")
}

// buildEvidenceSection formats evidence for LLM prompt
func buildEvidenceSection(claims []models.Claim) string {
	lines := make([]string, 0, len(claims))
	for _, claim := range claims {
		lines = append(lines, fmt.Sprintf("- %s", claim.Evidence))
	}
	return strings.Join(lines, "\n")
}

// ParseRelationsOutput parses Phase 2 LLM output
// Spec reference: Section 3 (Phase 2)
func ParseRelationsOutput(raw string, chunk models.Chunk, chunkMeta *models.ChunkMetadata, contextCfg contextwindow.Config) ([]models.Relation, error) {
	lines := strings.Split(raw, "\n")

	relationsStart := -1
	for i, line := range lines {
		if strings.TrimSpace(line) == "RELATIONS:" {
			relationsStart = i
			break
		}
	}

	if relationsStart == -1 {
		return nil, fmt.Errorf("RELATIONS: section not found")
	}

	var relations []models.Relation
	for i := relationsStart + 1; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		if line == "" {
			continue
		}
		if strings.HasSuffix(line, ":") {
			break
		}

		relation, err := parseRelationLine(line, chunk, chunkMeta, contextCfg)
		if err != nil {
			return nil, fmt.Errorf("parse relation line: %w", err)
		}
		relations = append(relations, relation)
	}

	return relations, nil
}

// parseRelationLine parses a single relation line
// Format: <subject> | <verb> | <object> || "<evidence>"
func parseRelationLine(line string, chunk models.Chunk, chunkMeta *models.ChunkMetadata, contextCfg contextwindow.Config) (models.Relation, error) {
	parts := strings.Split(line, "||")
	if len(parts) != 2 {
		return models.Relation{}, fmt.Errorf("expected 2 parts (triple || evidence), got %d", len(parts))
	}

	triple := strings.TrimSpace(parts[0])
	evidenceRaw := strings.Trim(strings.TrimSpace(parts[1]), `"`)

	if evidenceRaw == "" {
		return models.Relation{}, fmt.Errorf("empty evidence in relation line")
	}

	evidence := phase1.SanitizeText(evidenceRaw)
	if evidence == "" {
		return models.Relation{}, fmt.Errorf("empty evidence after sanitization")
	}

	tripleParts := strings.Split(triple, "|")
	if len(tripleParts) != 3 {
		return models.Relation{}, fmt.Errorf("expected 3 parts in triple, got %d", len(tripleParts))
	}

	subject := strings.TrimSpace(tripleParts[0])
	verb := strings.TrimSpace(tripleParts[1])
	object := strings.TrimSpace(tripleParts[2])

	if subject == "" {
		return models.Relation{}, fmt.Errorf("empty subject in relation line")
	}
	if verb == "" {
		return models.Relation{}, fmt.Errorf("empty verb in relation line")
	}
	if object == "" {
		return models.Relation{}, fmt.Errorf("empty object in relation line")
	}

	subject = phase1.SanitizeText(subject)
	verb = phase1.SanitizeText(verb)
	object = phase1.SanitizeText(object)
	if subject == "" {
		return models.Relation{}, fmt.Errorf("empty subject after sanitization")
	}
	if verb == "" {
		return models.Relation{}, fmt.Errorf("empty verb after sanitization")
	}
	if object == "" {
		return models.Relation{}, fmt.Errorf("empty object after sanitization")
	}

	offsetStart, offsetEnd, err := findEvidenceOffsets(chunk.Content, evidence)
	if err != nil {
		return models.Relation{}, fmt.Errorf("find evidence offsets: %w", err)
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

	return models.Relation{
		ChunkID:          chunk.ChunkID,
		Subject:          subject,
		Verb:             verb,
		Object:           object,
		Evidence:         evidence,
		OffsetStartBytes: offsetStart,
		OffsetEndBytes:   offsetEnd,
		ContextWindow:    contextWindow, // Phase 10.2: NEW
	}, nil
}

// findEvidenceOffsets locates evidence in chunk content
func findEvidenceOffsets(content, evidence string) (int, int, error) {
	cleanContent := phase1.SanitizeText(content)
	cleanEvidence := phase1.SanitizeText(evidence)
	evidenceIdx := strings.Index(cleanContent, cleanEvidence)
	if evidenceIdx == -1 {
		return 0, 0, fmt.Errorf("evidence not found in chunk: %s", evidence)
	}

	if strings.Count(cleanContent, cleanEvidence) > 1 {
		log.Printf("WARNING: Evidence appears multiple times in chunk; using first occurrence at offset %d", evidenceIdx)
	}

	offsetStart := evidenceIdx
	offsetEnd := offsetStart + len(cleanEvidence)
	return offsetStart, offsetEnd, nil
}

// AssignRelations maps relations to claims deterministically
func AssignRelations(chunkID string, relations []models.Relation, claims []models.Claim) ([]models.Relation, error) {
	for i := range relations {
		relations[i].RelationID = buildRelationID(chunkID, i)
		if !relationIDRegex.MatchString(relations[i].RelationID) {
			return nil, fmt.Errorf("invalid relation ID format: %s", relations[i].RelationID)
		}
	}

	for i := range relations {
		claimID, err := findMatchingClaim(relations[i], claims)
		if err != nil {
			relations[i].ClaimID = fmt.Sprintf("%s_unassigned_%04d", chunkID, i)
			log.Printf("WARNING: Relation %s could not be mapped to any claim; marked as unassigned", relations[i].RelationID)
			continue
		}
		relations[i].ClaimID = claimID
	}

	for i := range relations {
		if err := ValidateRelation(relations[i]); err != nil {
			return nil, fmt.Errorf("validate relation: %w", err)
		}
	}

	return relations, nil
}

// buildRelationID generates deterministic relation ID
func buildRelationID(chunkID string, index int) string {
	return fmt.Sprintf("%s_%04d", chunkID, index)
}

// findMatchingClaim finds the claim that matches a relation's evidence
func findMatchingClaim(relation models.Relation, claims []models.Claim) (string, error) {
	for _, claim := range claims {
		if strings.Contains(claim.Evidence, relation.Evidence) {
			return claim.ClaimID, nil
		}
		if relation.OffsetStartBytes >= claim.OffsetStartBytes && relation.OffsetEndBytes <= claim.OffsetEndBytes {
			return claim.ClaimID, nil
		}
	}

	return "", fmt.Errorf("no matching claim found")
}

// ValidateRelation validates a single relation
func ValidateRelation(relation models.Relation) error {
	if !relationIDRegex.MatchString(relation.RelationID) {
		return fmt.Errorf("invalid relation_id format: %s", relation.RelationID)
	}
	if relation.ChunkID == "" {
		return fmt.Errorf("missing chunk_id")
	}
	if relation.ClaimID == "" {
		return fmt.Errorf("missing claim_id")
	}
	if relation.Subject == "" {
		return fmt.Errorf("missing subject")
	}
	if relation.Verb == "" {
		return fmt.Errorf("missing verb")
	}
	if relation.Object == "" {
		return fmt.Errorf("missing object")
	}
	if relation.Evidence == "" {
		return fmt.Errorf("missing evidence")
	}
	if relation.OffsetStartBytes < 0 || relation.OffsetEndBytes <= relation.OffsetStartBytes {
		return fmt.Errorf("invalid byte offsets: [%d, %d)", relation.OffsetStartBytes, relation.OffsetEndBytes)
	}

	return nil
}
