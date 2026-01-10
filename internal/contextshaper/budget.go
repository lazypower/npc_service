// Package contextshaper implements hybrid context management for LLM prompts.
// It maintains a "raw tail" of recent conversation turns and compacts older
// turns into a summary, ensuring prompts stay within token budgets.
package contextshaper

import "npc_service/internal/npc"

// TokenBudget represents the token allocation across prompt components.
type TokenBudget struct {
	Persona     int // tokens in persona/system prompt
	Summary     int // tokens in summary of older turns
	RawTurns    int // tokens in raw tail (recent N turns)
	UserMessage int // tokens in current user message
	Total       int // sum of all components
}

// CalculateBudget computes token allocation across all prompt components.
// Uses the provided tokenizer to estimate token counts.
func CalculateBudget(persona, summary string, turns []npc.Turn, userMsg string, tokenizer Tokenizer) TokenBudget {
	budget := TokenBudget{
		Persona:     tokenizer.EstimateTokens(persona),
		Summary:     tokenizer.EstimateTokens(summary),
		UserMessage: tokenizer.EstimateTokens(userMsg),
	}

	// Sum up tokens from all raw turns
	for _, turn := range turns {
		budget.RawTurns += turn.Tokens
	}

	budget.Total = budget.Persona + budget.Summary + budget.RawTurns + budget.UserMessage
	return budget
}

// IsOverBudget checks if the token budget exceeds the maximum allowed.
func IsOverBudget(budget TokenBudget, maxTokens int) bool {
	return budget.Total > maxTokens
}
