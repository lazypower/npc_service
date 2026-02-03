package contextshaper

import (
	"strings"

	"npc_service/internal/npc"
)

// BuildPrompt constructs the final LLM prompt from shaped context.
//
// IMPORTANT: This function is OUTSIDE the Shaper to maintain separation
// of concerns. The Shaper handles token budgets and compaction; BuildPrompt
// handles prompt formatting.
//
// This allows prompt structure to vary (e.g., for different models or use cases)
// without coupling to the shaping logic.
//
// Prompt structure:
//
//	<<SYSTEM>>
//	{persona}
//
//	<<KNOWLEDGE>>
//	{facts grouped by entity}
//
//	<<SUMMARY>>
//	{summary}
//
//	<<RECENT TURNS>>
//	{turns}
//
//	<<USER>>
//	{userMsg}
//
// Sections are omitted if empty (e.g., no summary in first conversation, no knowledge selected).
func BuildPrompt(persona string, session *npc.SessionContext, userMsg string) string {
	var sections []string

	// System section (persona)
	if persona != "" {
		sections = append(sections, "<<SYSTEM>>", persona)
	}

	// Knowledge section (if facts selected)
	facts, _ := session.GetSelectedKnowledge()
	if len(facts) > 0 {
		sections = append(sections, "", "<<KNOWLEDGE>>")
		// Group facts by entity for readability
		byEntity := make(map[string][]string)
		var entityOrder []string
		for _, f := range facts {
			if _, seen := byEntity[f.EntityName]; !seen {
				entityOrder = append(entityOrder, f.EntityName)
			}
			byEntity[f.EntityName] = append(byEntity[f.EntityName], f.Text)
		}
		for _, entityName := range entityOrder {
			sections = append(sections, "["+entityName+"]")
			for _, text := range byEntity[entityName] {
				sections = append(sections, "- "+text)
			}
		}
	}

	// Summary section (if available)
	summary, _ := session.GetSummary()
	if summary != "" {
		sections = append(sections, "", "<<SUMMARY>>", summary)
	}

	// Recent turns section
	turns := session.GetTurns()
	if len(turns) > 0 {
		sections = append(sections, "", "<<RECENT TURNS>>")
		for _, turn := range turns {
			role := "User"
			if turn.Role == "npc" {
				role = "NPC"
			}
			sections = append(sections, role+": "+turn.Text)
		}
	}

	// User message section
	if userMsg != "" {
		sections = append(sections, "", "<<USER>>", userMsg)
	}

	return strings.Join(sections, "\n")
}
