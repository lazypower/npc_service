package salvage

import (
	"encoding/json"
	"regexp"
	"strings"
)

// JSON format parser for claims and relations.
//
// Claims JSON format:
//   [
//     {
//       "claim_text": "...",
//       "evidence_quote": "...",
//       "extract_confidence": "low|medium|high",
//       "claim_status": "asserted|negated|uncertain",
//       "entities_hint": ["...", "..."],
//       "tags": ["...", "..."],
//       "temporal_hint": "..."
//     }
//   ]
//
// Relations JSON format:
//   {
//     "relation_type": "...",
//     "direction": "->|<-|undirected",
//     "llm_vote": "yes|no|uncertain",
//     "rationale_short": "..."
//   }

var (
	// jsonArrayRegex finds JSON arrays in text
	jsonArrayRegex = regexp.MustCompile(`\[[\s\S]*?\]`)

	// jsonObjectRegex finds JSON objects in text
	jsonObjectRegex = regexp.MustCompile(`\{[\s\S]*?\}`)
)

// jsonClaim is the JSON representation of a claim.
type jsonClaim struct {
	ClaimText         string      `json:"claim_text"`
	EvidenceQuote     string      `json:"evidence_quote"`
	ExtractConfidence string      `json:"extract_confidence"`
	ClaimStatus       string      `json:"claim_status"`
	EntitiesHint      interface{} `json:"entities_hint"` // can be array or comma-separated string
	Tags              interface{} `json:"tags"`          // can be array or comma-separated string
	TemporalHint      string      `json:"temporal_hint"`
}

// jsonRelation is the JSON representation of a relation decision.
type jsonRelation struct {
	RelationType   string `json:"relation_type"`
	Direction      string `json:"direction"`
	LLMVote        string `json:"llm_vote"`
	RationaleShort string `json:"rationale_short"`
}

// ParseJSONClaims attempts to parse claims from JSON format.
// Returns claims and any parsing errors encountered.
func ParseJSONClaims(text string) ([]Claim, []string) {
	var claims []Claim
	var errors []string

	// Try to find and parse JSON array
	text = strings.TrimSpace(text)

	// First, try to parse the whole text as a JSON array
	var jsonClaims []jsonClaim
	if err := json.Unmarshal([]byte(text), &jsonClaims); err == nil {
		for _, jc := range jsonClaims {
			claims = append(claims, convertJSONClaim(jc))
		}
		return claims, nil
	}

	// Try to find JSON array within text
	matches := jsonArrayRegex.FindAllString(text, -1)
	for _, match := range matches {
		var arr []jsonClaim
		if err := json.Unmarshal([]byte(match), &arr); err != nil {
			continue
		}

		for _, jc := range arr {
			claims = append(claims, convertJSONClaim(jc))
		}

		if len(claims) > 0 {
			return claims, nil
		}
	}

	// Try to find individual JSON objects
	objMatches := jsonObjectRegex.FindAllString(text, -1)
	for _, match := range objMatches {
		var jc jsonClaim
		if err := json.Unmarshal([]byte(match), &jc); err != nil {
			continue
		}

		if jc.ClaimText != "" || jc.EvidenceQuote != "" {
			claims = append(claims, convertJSONClaim(jc))
		}
	}

	if len(claims) == 0 {
		errors = append(errors, "no valid JSON claims found")
	}

	return claims, errors
}

// convertJSONClaim converts a jsonClaim to a Claim.
func convertJSONClaim(jc jsonClaim) Claim {
	claim := Claim{
		ClaimText:         jc.ClaimText,
		EvidenceQuote:     jc.EvidenceQuote,
		ExtractConfidence: parseConfidence(jc.ExtractConfidence),
		ClaimStatus:       parseClaimStatus(jc.ClaimStatus),
		EntitiesHint:      parseStringOrArray(jc.EntitiesHint),
		Tags:              parseStringOrArray(jc.Tags),
		TemporalHint:      jc.TemporalHint,
		ParseQuality:      ParseQualityClean,
	}

	// Validate required fields
	if claim.ClaimText == "" || claim.EvidenceQuote == "" {
		claim.ParseQuality = ParseQualityPartial
	}

	return claim
}

// ParseJSONRelations attempts to parse relations from JSON format.
// Returns relation decisions and any parsing errors encountered.
func ParseJSONRelations(text string) ([]RelationDecision, []string) {
	var relations []RelationDecision
	var errors []string

	text = strings.TrimSpace(text)

	// Try to parse as a single object first
	var jr jsonRelation
	if err := json.Unmarshal([]byte(text), &jr); err == nil && jr.RelationType != "" {
		relations = append(relations, convertJSONRelation(jr))
		return relations, nil
	}

	// Try to parse as an array
	var jsonRelations []jsonRelation
	if err := json.Unmarshal([]byte(text), &jsonRelations); err == nil {
		for _, jr := range jsonRelations {
			relations = append(relations, convertJSONRelation(jr))
		}
		return relations, nil
	}

	// Try to find JSON within text
	objMatches := jsonObjectRegex.FindAllString(text, -1)
	for _, match := range objMatches {
		var jr jsonRelation
		if err := json.Unmarshal([]byte(match), &jr); err != nil {
			continue
		}

		if jr.RelationType != "" {
			relations = append(relations, convertJSONRelation(jr))
		}
	}

	if len(relations) == 0 {
		errors = append(errors, "no valid JSON relations found")
	}

	return relations, errors
}

// convertJSONRelation converts a jsonRelation to a RelationDecision.
func convertJSONRelation(jr jsonRelation) RelationDecision {
	relation := RelationDecision{
		RelationType:   strings.ToLower(jr.RelationType),
		Direction:      parseDirection(jr.Direction),
		LLMVote:        parseLLMVote(jr.LLMVote),
		RationaleShort: jr.RationaleShort,
		ParseQuality:   ParseQualityClean,
	}

	// Validate required fields
	if relation.RelationType == "" || relation.RationaleShort == "" {
		relation.ParseQuality = ParseQualityPartial
	}

	return relation
}

// parseConfidence parses a confidence string.
func parseConfidence(s string) ExtractConfidence {
	switch strings.ToLower(s) {
	case "low":
		return ConfidenceLow
	case "high":
		return ConfidenceHigh
	default:
		return ConfidenceMedium
	}
}

// parseClaimStatus parses a claim status string.
func parseClaimStatus(s string) ClaimStatus {
	switch strings.ToLower(s) {
	case "negated":
		return StatusNegated
	case "uncertain":
		return StatusUncertain
	default:
		return StatusAsserted
	}
}

// parseDirection parses a direction string.
func parseDirection(s string) Direction {
	switch s {
	case "->":
		return DirectionForward
	case "<-":
		return DirectionBackward
	default:
		return DirectionUndirected
	}
}

// parseLLMVote parses an LLM vote string.
func parseLLMVote(s string) LLMVote {
	switch strings.ToLower(s) {
	case "yes":
		return VoteYes
	case "uncertain":
		return VoteUncertain
	default:
		return VoteNo
	}
}

// parseStringOrArray handles fields that can be either an array or comma-separated string.
func parseStringOrArray(v interface{}) []string {
	if v == nil {
		return nil
	}

	switch val := v.(type) {
	case []interface{}:
		result := make([]string, 0, len(val))
		for _, item := range val {
			if s, ok := item.(string); ok {
				result = append(result, strings.TrimSpace(s))
			}
		}
		return result

	case []string:
		return val

	case string:
		return parseCommaSeparated(val)

	default:
		return nil
	}
}

// ContainsJSON checks if text likely contains JSON format.
func ContainsJSON(text string) bool {
	trimmed := strings.TrimSpace(text)
	return strings.HasPrefix(trimmed, "[") || strings.HasPrefix(trimmed, "{")
}
