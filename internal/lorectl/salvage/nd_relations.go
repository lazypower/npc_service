package salvage

import (
	"regexp"
	"strings"
)

// ND-Relations format parser
//
// Format:
//   RELATION:
//   relation_type: <type> | none
//   direction: -> | <- | undirected
//   llm_vote: yes | no | uncertain
//   rationale_short: <text>
//
// Blocks are separated by blank lines.

var (
	// relationBlockStartRegex matches RELATION: at the start of a line
	relationBlockStartRegex = regexp.MustCompile(`(?mi)^RELATION:\s*$`)
)

// ParseNDRelations parses ND-Relations format from LLM output.
// Returns relation decisions and any parsing errors encountered.
func ParseNDRelations(text string) ([]RelationDecision, []string) {
	var relations []RelationDecision
	var errors []string

	// Find all RELATION: block starts
	blockStarts := relationBlockStartRegex.FindAllStringIndex(text, -1)
	if len(blockStarts) == 0 {
		return nil, []string{"no RELATION: blocks found"}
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
		relation, err := parseNDRelationBlock(blockText)
		if err != nil {
			errors = append(errors, err.Error())
			continue
		}

		relations = append(relations, relation)
	}

	return relations, errors
}

// parseNDRelationBlock parses a single ND-Relations block.
func parseNDRelationBlock(block string) (RelationDecision, error) {
	relation := RelationDecision{
		Direction:    DirectionUndirected, // default
		LLMVote:      VoteNo,              // default
		ParseQuality: ParseQualityClean,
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
		case "relation_type":
			relation.RelationType = strings.ToLower(value)
			foundRequired["relation_type"] = true

		case "direction":
			switch value {
			case "->":
				relation.Direction = DirectionForward
			case "<-":
				relation.Direction = DirectionBackward
			case "undirected":
				relation.Direction = DirectionUndirected
			default:
				// Try to parse common variations
				lower := strings.ToLower(value)
				if strings.Contains(lower, "forward") || value == ">" {
					relation.Direction = DirectionForward
				} else if strings.Contains(lower, "backward") || value == "<" {
					relation.Direction = DirectionBackward
				}
			}
			foundRequired["direction"] = true

		case "llm_vote":
			switch strings.ToLower(value) {
			case "yes":
				relation.LLMVote = VoteYes
			case "no":
				relation.LLMVote = VoteNo
			case "uncertain":
				relation.LLMVote = VoteUncertain
			}
			foundRequired["llm_vote"] = true

		case "rationale_short":
			relation.RationaleShort = value
			foundRequired["rationale_short"] = true
		}
	}

	// Check for required fields
	allRequired := foundRequired["relation_type"] &&
		foundRequired["direction"] &&
		foundRequired["llm_vote"] &&
		foundRequired["rationale_short"]

	if !allRequired {
		relation.ParseQuality = ParseQualityPartial
	}

	return relation, nil
}

// ContainsNDRelations checks if text contains ND-Relations format markers.
func ContainsNDRelations(text string) bool {
	return relationBlockStartRegex.MatchString(text)
}
