package salvage

import (
	"regexp"
	"strings"
)

// Regex salvage parser - last resort extraction for malformed output.
//
// This parser attempts to extract claims and relations from text that
// doesn't match the expected JSON or ND-block formats. It uses loose
// pattern matching to find key-value pairs that look like claims or relations.
//
// All output from this parser is marked as ParseQualityDirty.

var (
	// Loose patterns for claim-like content
	claimTextPatterns = []*regexp.Regexp{
		regexp.MustCompile(`(?i)claim[_\s]*text\s*[:=]\s*["']?(.+?)["']?\s*(?:\n|$)`),
		regexp.MustCompile(`(?i)claim\s*[:=]\s*["']?(.+?)["']?\s*(?:\n|$)`),
	}

	evidencePatterns = []*regexp.Regexp{
		regexp.MustCompile(`(?i)evidence[_\s]*quote\s*[:=]\s*["']?(.+?)["']?\s*(?:\n|$)`),
		regexp.MustCompile(`(?i)evidence\s*[:=]\s*["']?(.+?)["']?\s*(?:\n|$)`),
		regexp.MustCompile(`(?i)quote\s*[:=]\s*["']?(.+?)["']?\s*(?:\n|$)`),
	}

	// Loose patterns for relation-like content
	relationTypePatterns = []*regexp.Regexp{
		regexp.MustCompile(`(?i)relation[_\s]*type\s*[:=]\s*["']?(\w+)["']?`),
		regexp.MustCompile(`(?i)relation\s*[:=]\s*["']?(\w+)["']?`),
		regexp.MustCompile(`(?i)type\s*[:=]\s*["']?(\w+)["']?`),
	}

	directionPatterns = []*regexp.Regexp{
		regexp.MustCompile(`(?i)direction\s*[:=]\s*["']?(->|<-|undirected|forward|backward)["']?`),
	}

	votePatterns = []*regexp.Regexp{
		regexp.MustCompile(`(?i)(?:llm[_\s]*)?vote\s*[:=]\s*["']?(yes|no|uncertain)["']?`),
	}

	rationalePatterns = []*regexp.Regexp{
		regexp.MustCompile(`(?i)rationale[_\s]*short\s*[:=]\s*["']?(.+?)["']?\s*(?:\n|$)`),
		regexp.MustCompile(`(?i)rationale\s*[:=]\s*["']?(.+?)["']?\s*(?:\n|$)`),
		regexp.MustCompile(`(?i)reason\s*[:=]\s*["']?(.+?)["']?\s*(?:\n|$)`),
	}

	// Bullet point patterns for extracting claim-like content from lists
	bulletClaimPattern = regexp.MustCompile(`(?m)^[-*•]\s*(.+?)\s*\|\s*(.+?)(?:\s*\|.+)?$`)
)

// RegexSalvageClaims attempts to extract claims using loose pattern matching.
// Returns claims with ParseQualityDirty.
func RegexSalvageClaims(text string) ([]Claim, []string) {
	var claims []Claim
	var errors []string

	// Strategy 1: Look for explicit key-value patterns
	claimTexts := extractWithPatterns(text, claimTextPatterns)
	evidenceQuotes := extractWithPatterns(text, evidencePatterns)

	// Pair them up if we found both
	if len(claimTexts) > 0 && len(evidenceQuotes) > 0 {
		count := len(claimTexts)
		if len(evidenceQuotes) < count {
			count = len(evidenceQuotes)
		}

		for i := 0; i < count; i++ {
			claim := Claim{
				ClaimText:         claimTexts[i],
				EvidenceQuote:     evidenceQuotes[i],
				ExtractConfidence: ConfidenceLow, // salvaged claims get low confidence
				ClaimStatus:       StatusAsserted,
				ParseQuality:      ParseQualityDirty,
			}
			claims = append(claims, claim)
		}
	}

	// Strategy 2: Look for bullet point format (- claim | evidence)
	bulletMatches := bulletClaimPattern.FindAllStringSubmatch(text, -1)
	for _, match := range bulletMatches {
		if len(match) >= 3 {
			claim := Claim{
				ClaimText:         strings.TrimSpace(match[1]),
				EvidenceQuote:     strings.TrimSpace(match[2]),
				ExtractConfidence: ConfidenceLow,
				ClaimStatus:       StatusAsserted,
				ParseQuality:      ParseQualityDirty,
			}
			claims = append(claims, claim)
		}
	}

	if len(claims) == 0 {
		errors = append(errors, "regex salvage found no claim-like content")
	}

	return claims, errors
}

// RegexSalvageRelations attempts to extract relations using loose pattern matching.
// Returns relations with ParseQualityDirty.
func RegexSalvageRelations(text string) ([]RelationDecision, []string) {
	var relations []RelationDecision
	var errors []string

	// Look for relation type
	relTypes := extractWithPatterns(text, relationTypePatterns)
	directions := extractWithPatterns(text, directionPatterns)
	votes := extractWithPatterns(text, votePatterns)
	rationales := extractWithPatterns(text, rationalePatterns)

	// If we found at least a relation type, construct a relation
	if len(relTypes) > 0 {
		relation := RelationDecision{
			RelationType:   strings.ToLower(relTypes[0]),
			Direction:      DirectionUndirected,
			LLMVote:        VoteNo,
			RationaleShort: "",
			ParseQuality:   ParseQualityDirty,
		}

		if len(directions) > 0 {
			relation.Direction = parseDirection(directions[0])
		}

		if len(votes) > 0 {
			relation.LLMVote = parseLLMVote(votes[0])
		}

		if len(rationales) > 0 {
			relation.RationaleShort = rationales[0]
		}

		relations = append(relations, relation)
	}

	if len(relations) == 0 {
		errors = append(errors, "regex salvage found no relation-like content")
	}

	return relations, errors
}

// extractWithPatterns tries multiple regex patterns and returns all matches.
func extractWithPatterns(text string, patterns []*regexp.Regexp) []string {
	var results []string
	seen := make(map[string]bool)

	for _, pattern := range patterns {
		matches := pattern.FindAllStringSubmatch(text, -1)
		for _, match := range matches {
			if len(match) >= 2 {
				value := strings.TrimSpace(match[1])
				if value != "" && !seen[value] {
					seen[value] = true
					results = append(results, value)
				}
			}
		}
	}

	return results
}
