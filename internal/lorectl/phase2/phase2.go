package phase2

import (
	"context"
	"fmt"
	"log"
	"regexp"
	"strings"
	"time"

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

// ParseResult holds both successful relations and failures from parsing
type ParseResult struct {
	Relations []models.Relation
	Failures  []models.FailedRelation
}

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

// RunPhase2WithQueue executes Phase 2, collecting failures into a queue instead of failing
// Returns successful relations and a list of failures for later processing
func RunPhase2WithQueue(ctx context.Context, client LLMClient, chunk models.Chunk, claims []models.Claim, chunkMeta *models.ChunkMetadata, contextCfg contextwindow.Config) (*ParseResult, error) {
	claimsSection := buildClaimsSection(claims)
	evidenceSection := buildEvidenceSection(claims)

	prompt := fmt.Sprintf(Phase2Prompt, claimsSection, evidenceSection)

	raw, err := client.Generate(ctx, prompt)
	if err != nil {
		return nil, fmt.Errorf("LLM generate: %w", err)
	}

	result, err := ParseRelationsOutputWithQueue(raw, chunk, chunkMeta, contextCfg)
	if err != nil {
		return nil, OutputError{Err: fmt.Errorf("parse output: %w", err)}
	}

	// Assign relations (only the successful ones)
	if len(result.Relations) > 0 {
		result.Relations, err = AssignRelations(chunk.ChunkID, result.Relations, claims)
		if err != nil {
			return nil, OutputError{Err: fmt.Errorf("assign relations: %w", err)}
		}
	}

	return result, nil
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

// ParseRelationsOutput parses Phase 2 LLM output (legacy - fails on first error)
// Spec reference: Section 3 (Phase 2)
func ParseRelationsOutput(raw string, chunk models.Chunk, chunkMeta *models.ChunkMetadata, contextCfg contextwindow.Config) ([]models.Relation, error) {
	result, err := ParseRelationsOutputWithQueue(raw, chunk, chunkMeta, contextCfg)
	if err != nil {
		return nil, err
	}
	// Legacy behavior: fail if any relations failed to parse
	if len(result.Failures) > 0 {
		return nil, fmt.Errorf("parse relation line: %s", result.Failures[0].Error)
	}
	return result.Relations, nil
}

// ParseRelationsOutputWithQueue parses Phase 2 LLM output, collecting failures into a queue
// instead of failing on the first error. Returns both successful relations and failures.
func ParseRelationsOutputWithQueue(raw string, chunk models.Chunk, chunkMeta *models.ChunkMetadata, contextCfg contextwindow.Config) (*ParseResult, error) {
	lines := strings.Split(raw, "\n")

	relationsStart := -1
	for i, line := range lines {
		if strings.TrimSpace(line) == "RELATIONS:" {
			relationsStart = i
			break
		}
	}

	if relationsStart == -1 {
		// Fallback: detect headerless relation lines by format
		// Valid relation lines contain | and ||
		hasRelationLines := false
		for _, line := range lines {
			trimmed := strings.TrimSpace(line)
			if trimmed != "" && strings.Contains(trimmed, "|") && strings.Contains(trimmed, "||") {
				hasRelationLines = true
				break
			}
		}
		if !hasRelationLines {
			return nil, fmt.Errorf("RELATIONS: section not found")
		}
		log.Printf("WARNING: RELATIONS: header not found, falling back to headerless parsing")
		relationsStart = -1 // parse from line 0 (loop starts at relationsStart+1=0)
	}

	result := &ParseResult{
		Relations: []models.Relation{},
		Failures:  []models.FailedRelation{},
	}

	now := time.Now().UTC().Format(time.RFC3339)

	for i := relationsStart + 1; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		if line == "" {
			continue
		}
		// Skip separator lines (---, ===, etc.)
		if strings.Trim(line, "-=") == "" {
			continue
		}
		if strings.HasSuffix(line, ":") {
			break
		}

		relation, err := parseRelationLine(line, chunk, chunkMeta, contextCfg)
		if err != nil {
			// Queue the failure instead of failing entirely
			phase := "parse"
			if strings.Contains(err.Error(), "evidence not found") {
				phase = "evidence_match"
			}
			result.Failures = append(result.Failures, models.FailedRelation{
				ChunkID:   chunk.ChunkID,
				RawLine:   line,
				Error:     err.Error(),
				Phase:     phase,
				Attempts:  1,
				Timestamp: now,
			})
			log.Printf("WARNING: Failed to parse relation, queued for review: %v", err)
			continue
		}
		result.Relations = append(result.Relations, relation)
	}

	return result, nil
}

// parseRelationLine parses a single relation line
// Format: <subject> | <verb> | <object> || "<evidence>"
// Also handles: <subject> | <verb> | <object> | "<evidence>" (single pipe fallback)
func parseRelationLine(line string, chunk models.Chunk, chunkMeta *models.ChunkMetadata, contextCfg contextwindow.Config) (models.Relation, error) {
	var triple, evidenceRaw string

	// Try double-pipe separator first (preferred format)
	if strings.Contains(line, "||") {
		parts := strings.SplitN(line, "||", 2)
		triple = strings.TrimSpace(parts[0])
		evidenceRaw = strings.Trim(strings.TrimSpace(parts[1]), `"`)
	} else {
		// Fallback: single pipe format - last part is evidence, first 3 are triple
		// Format: subject | verb | object | "evidence"
		parts := strings.Split(line, "|")
		if len(parts) >= 4 {
			// Rejoin first 3 parts as triple, last part is evidence
			triple = strings.TrimSpace(parts[0]) + " | " + strings.TrimSpace(parts[1]) + " | " + strings.TrimSpace(parts[2])
			evidenceRaw = strings.Trim(strings.TrimSpace(parts[len(parts)-1]), `"`)
			log.Printf("WARNING: Relation used single-pipe format, parsed as: triple=%q evidence=%q", triple, evidenceRaw)
		} else if len(parts) == 3 {
			// Check if the third part contains embedded quoted evidence
			// Format: subject | verb | object "evidence"
			thirdPart := strings.TrimSpace(parts[2])
			if quoteIdx := strings.Index(thirdPart, `"`); quoteIdx != -1 {
				// Found a quote - split object and evidence
				objectPart := strings.TrimSpace(thirdPart[:quoteIdx])
				evidenceRaw = strings.Trim(thirdPart[quoteIdx:], `"`)
				triple = strings.TrimSpace(parts[0]) + " | " + strings.TrimSpace(parts[1]) + " | " + objectPart
				log.Printf("WARNING: Relation had embedded evidence in object, parsed as: triple=%q evidence=%q", triple, evidenceRaw)
			} else {
				// No evidence provided - try to find it in chunk content
				subject := strings.TrimSpace(parts[0])
				verb := strings.TrimSpace(parts[1])
				object := strings.TrimSpace(parts[2])
				triple = subject + " | " + verb + " | " + object

				// Try to find a sentence containing all three components
				evidenceRaw = findEvidenceForTriple(chunk.Content, subject, verb, object)
				if evidenceRaw == "" {
					return models.Relation{}, fmt.Errorf("no evidence provided and could not find matching text for triple: %s | %s | %s", subject, verb, object)
				}
				log.Printf("WARNING: No evidence provided, inferred from chunk: triple=%q evidence=%q", triple, evidenceRaw)
			}
		} else {
			return models.Relation{}, fmt.Errorf("expected triple || evidence format, got %d pipe-separated parts", len(parts))
		}
	}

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

// findEvidenceForTriple searches chunk content for a sentence containing subject, verb, and object.
// Returns the best matching sentence or empty string if not found.
func findEvidenceForTriple(content, subject, verb, object string) string {
	contentLower := strings.ToLower(content)
	subjectLower := strings.ToLower(subject)
	verbLower := strings.ToLower(verb)
	objectLower := strings.ToLower(object)

	// Split content into sentences (simple heuristic: split on . ! ?)
	sentences := splitIntoSentences(content)

	// Find sentences containing all three components
	for _, sentence := range sentences {
		sentenceLower := strings.ToLower(sentence)
		if strings.Contains(sentenceLower, subjectLower) &&
			strings.Contains(sentenceLower, verbLower) &&
			strings.Contains(sentenceLower, objectLower) {
			return strings.TrimSpace(sentence)
		}
	}

	// Fallback: find sentence containing subject and object (verb might be inflected differently)
	for _, sentence := range sentences {
		sentenceLower := strings.ToLower(sentence)
		if strings.Contains(sentenceLower, subjectLower) &&
			strings.Contains(sentenceLower, objectLower) {
			return strings.TrimSpace(sentence)
		}
	}

	// Last resort: find any sentence containing subject or object
	for _, sentence := range sentences {
		sentenceLower := strings.ToLower(sentence)
		if strings.Contains(sentenceLower, subjectLower) || strings.Contains(sentenceLower, objectLower) {
			return strings.TrimSpace(sentence)
		}
	}

	// Check if content itself contains the components (might be single sentence)
	if strings.Contains(contentLower, subjectLower) && strings.Contains(contentLower, objectLower) {
		// Return first 200 chars as evidence
		if len(content) > 200 {
			return strings.TrimSpace(content[:200])
		}
		return strings.TrimSpace(content)
	}

	return ""
}

// splitIntoSentences splits text into sentences using simple punctuation rules.
func splitIntoSentences(text string) []string {
	var sentences []string
	var current strings.Builder

	for i, r := range text {
		current.WriteRune(r)
		if r == '.' || r == '!' || r == '?' {
			// Check if it's end of sentence (not abbreviation like "Dr.")
			if i+1 < len(text) && (text[i+1] == ' ' || text[i+1] == '\n') {
				sentences = append(sentences, current.String())
				current.Reset()
			}
		}
	}
	// Add remaining text as final sentence
	if current.Len() > 0 {
		sentences = append(sentences, current.String())
	}
	return sentences
}

// findEvidenceOffsets locates evidence in chunk content using exact match with fuzzy fallback
func findEvidenceOffsets(content, evidence string) (int, int, error) {
	cleanContent := phase1.SanitizeText(content)
	cleanEvidence := phase1.SanitizeText(evidence)

	// Try exact match first
	evidenceIdx := strings.Index(cleanContent, cleanEvidence)
	if evidenceIdx != -1 {
		if strings.Count(cleanContent, cleanEvidence) > 1 {
			log.Printf("WARNING: Evidence appears multiple times in chunk; using first occurrence at offset %d", evidenceIdx)
		}
		return evidenceIdx, evidenceIdx + len(cleanEvidence), nil
	}

	// Fallback to fuzzy matching (70% word overlap)
	fuzzyIdx, fuzzyLen, similarity := findFuzzyMatch(cleanContent, cleanEvidence, 0.70)
	if fuzzyIdx != -1 {
		log.Printf("WARNING: Phase 2 using fuzzy match (%.1f%% word overlap) for evidence at offset %d", similarity*100, fuzzyIdx)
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
