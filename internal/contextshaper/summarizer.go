package contextshaper

import (
	"context"
	"fmt"

	"npc_service/internal/npc"
)

// Summarizer generates compressed summaries of conversation turns.
type Summarizer interface {
	SummarizeTurns(ctx context.Context, turns []npc.Turn, targetTokens int) (string, error)
}

// StubSummarizer provides a simple concatenation-based summarizer.
// This is a placeholder for Phase 7. It does NOT use LLM-based compression.
//
// CRITICAL: This implementation does NOT call the LLM to avoid recursive
// summarization loops. It performs simple structural concatenation only.
//
// Future phases will implement proper LLM-based summarization with the
// compression prompt specified in the Phase 7 design document.
type StubSummarizer struct{}

// SummarizeTurns creates a simple compressed summary of turns.
//
// IMPORTANT: This is a stub implementation that does NOT use LLM compression.
// It performs simple structural compression: first/last turns + turn count.
// This avoids creating huge summaries that defeat the purpose of compaction.
//
// This avoids recursive LLM calls which could cause infinite loops or
// resource exhaustion during context shaping.
func (s *StubSummarizer) SummarizeTurns(ctx context.Context, turns []npc.Turn, targetTokens int) (string, error) {
	if len(turns) == 0 {
		return "", nil
	}

	// For stub: create a minimal summary
	// Format: "Compacted N turns: [first turn] ... [last turn]"
	
	first := turns[0]
	last := turns[len(turns)-1]
	
	firstRole := "User"
	if first.Role == "npc" {
		firstRole = "NPC"
	}
	
	lastRole := "User"
	if last.Role == "npc" {
		lastRole = "NPC"
	}
	
	// Truncate turn text if too long
	firstText := first.Text
	if len(firstText) > 50 {
		firstText = firstText[:47] + "..."
	}
	
	lastText := last.Text
	if len(lastText) > 50 {
		lastText = lastText[:47] + "..."
	}
	
	summary := fmt.Sprintf("Compacted %d turns: %s: %s ... %s: %s",
		len(turns), firstRole, firstText, lastRole, lastText)

	// Note: This stub creates a very short summary regardless of targetTokens.
	// Future LLM-based implementation will use targetTokens to guide compression.

	return summary, nil
}

// Summarization Prompt Template (for future LLM-based implementation)
//
// When implementing LLM-based summarization in Phase 8 or 9, use this prompt:
//
//	You are Asterine's Context Compressor.
//	Summarize previous conversation turns.
//
//	KEEP:
//	- goals, tasks, themes
//	- commitments and constraints
//	- ongoing narrative state
//	- NPC personality expressions
//	- emotional tone shifts
//
//	DROP:
//	- filler
//	- chit-chat
//	- redundant restatements
//	- exact wording (unless critical)
//
//	FORMAT:
//	Return a single dense paragraph (no bullet points).
//	Target size: {targetTokens} tokens
//
// WARNING: LLM-based summarization requires careful handling to avoid
// recursive calls during context shaping. Implement circuit breakers and
// depth limits to prevent infinite loops.
