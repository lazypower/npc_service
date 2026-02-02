package salvage

import (
	"regexp"
	"strings"
)

// ND-Claims format parser
//
// Format:
//   CLAIM:
//   claim_text: <value>
//   evidence_quote: <value>
//   extract_confidence: low|medium|high
//   claim_status: asserted|negated|uncertain
//   entities_hint: comma, separated
//   tags: comma, separated
//   temporal_hint: <value>
//
// Blocks are separated by blank lines.

var (
	// claimBlockRegex matches CLAIM: at the start of a line
	claimBlockStartRegex = regexp.MustCompile(`(?mi)^CLAIM:\s*$`)

	// keyValueRegex matches key: value pairs
	keyValueRegex = regexp.MustCompile(`(?m)^([a-z_]+):\s*(.*)$`)
)

// ParseNDClaims parses ND-Claims format from LLM output.
// Returns claims and any parsing errors encountered.
func ParseNDClaims(text string) ([]Claim, []string) {
	var claims []Claim
	var errors []string

	// Find all CLAIM: block starts
	blockStarts := claimBlockStartRegex.FindAllStringIndex(text, -1)
	if len(blockStarts) == 0 {
		return nil, []string{"no CLAIM: blocks found"}
	}

	// Extract each block
	for i, start := range blockStarts {
		// Determine block end
		var blockEnd int
		if i+1 < len(blockStarts) {
			blockEnd = blockStarts[i+1][0]
		} else {
			blockEnd = len(text)
		}

		blockText := text[start[1]:blockEnd]
		claim, err := parseNDClaimBlock(blockText)
		if err != nil {
			errors = append(errors, err.Error())
			continue
		}

		claims = append(claims, claim)
	}

	return claims, errors
}

// parseNDClaimBlock parses a single ND-Claims block.
func parseNDClaimBlock(block string) (Claim, error) {
	claim := Claim{
		ExtractConfidence: ConfidenceMedium, // default
		ClaimStatus:       StatusAsserted,   // default
		ParseQuality:      ParseQualityClean,
	}

	// Extract all key: value pairs
	matches := keyValueRegex.FindAllStringSubmatch(block, -1)
	foundRequired := make(map[string]bool)

	for _, match := range matches {
		if len(match) != 3 {
			continue
		}

		key := strings.TrimSpace(match[1])
		value := strings.TrimSpace(match[2])

		switch key {
		case "claim_text":
			claim.ClaimText = value
			foundRequired["claim_text"] = true

		case "evidence_quote":
			claim.EvidenceQuote = value
			foundRequired["evidence_quote"] = true

		case "extract_confidence":
			switch strings.ToLower(value) {
			case "low":
				claim.ExtractConfidence = ConfidenceLow
			case "medium":
				claim.ExtractConfidence = ConfidenceMedium
			case "high":
				claim.ExtractConfidence = ConfidenceHigh
			}
			foundRequired["extract_confidence"] = true

		case "claim_status":
			switch strings.ToLower(value) {
			case "asserted":
				claim.ClaimStatus = StatusAsserted
			case "negated":
				claim.ClaimStatus = StatusNegated
			case "uncertain":
				claim.ClaimStatus = StatusUncertain
			}
			foundRequired["claim_status"] = true

		case "entities_hint":
			claim.EntitiesHint = parseCommaSeparated(value)

		case "tags":
			claim.Tags = parseCommaSeparated(value)

		case "temporal_hint":
			claim.TemporalHint = value
		}
	}

	// Check for required fields
	if !foundRequired["claim_text"] || claim.ClaimText == "" {
		claim.ParseQuality = ParseQualityPartial
	}
	if !foundRequired["evidence_quote"] || claim.EvidenceQuote == "" {
		claim.ParseQuality = ParseQualityPartial
	}

	// If missing optional confidence/status, mark as partial
	if !foundRequired["extract_confidence"] || !foundRequired["claim_status"] {
		if claim.ParseQuality == ParseQualityClean {
			claim.ParseQuality = ParseQualityPartial
		}
	}

	return claim, nil
}

// parseCommaSeparated splits a comma-separated string into trimmed parts.
func parseCommaSeparated(value string) []string {
	if value == "" {
		return nil
	}

	parts := strings.Split(value, ",")
	result := make([]string, 0, len(parts))

	for _, part := range parts {
		trimmed := strings.TrimSpace(part)
		if trimmed != "" {
			result = append(result, trimmed)
		}
	}

	return result
}

// ContainsNDClaims checks if text contains ND-Claims format markers.
func ContainsNDClaims(text string) bool {
	return claimBlockStartRegex.MatchString(text)
}
