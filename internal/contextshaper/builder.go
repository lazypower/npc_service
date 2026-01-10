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
//	<<SUMMARY>>
//	{summary}
//
//	<<RECENT TURNS>>
//	{turns}
//
//	<<USER>>
//	{userMsg}
//
// Sections are omitted if empty (e.g., no summary in first conversation).
func BuildPrompt(persona string, session *npc.SessionContext, userMsg string) string {
	var sections []string

	// System section (persona)
	if persona != "" {
		sections = append(sections, "<<SYSTEM>>", persona)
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
