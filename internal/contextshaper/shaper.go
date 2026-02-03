package contextshaper

import (
	"context"
	"errors"
	"fmt"
	"log"

	"npc_service/internal/config"
	"npc_service/internal/npc"
)

var (
	// ErrContextTooLarge is returned when the context cannot fit within token budget
	// even after maximal compaction.
	ErrContextTooLarge = errors.New("context too large to fit in token budget")

	// ErrSummaryTruncated indicates that summary was truncated due to unbounded growth.
	// This is a warning condition, not a fatal error.
	ErrSummaryTruncated = errors.New("summary truncated due to unbounded growth")
)

// Shaper manages hybrid context shaping for LLM prompts.
// It maintains a raw tail of recent turns and compacts older turns into summaries.
//
// IMPORTANT: Shaper does NOT build prompts. Use BuildPrompt() separately after shaping.
// This separation prevents coupling and allows prompt construction to vary independently.
type Shaper struct {
	config     config.ContextConfig
	tokenizer  Tokenizer
	summarizer Summarizer
}

// New creates a new Shaper with the given configuration and dependencies.
//
// The tokenizer and summarizer are injected to allow different implementations
// (stub vs production) and to facilitate testing.
func New(cfg config.ContextConfig, tokenizer Tokenizer, summarizer Summarizer) *Shaper {
	return &Shaper{
		config:     cfg,
		tokenizer:  tokenizer,
		summarizer: summarizer,
	}
}

// MaxContextTokens returns the configured maximum context token budget.
func (s *Shaper) MaxContextTokens() int {
	return s.config.MaxContextTokens
}

// Shape applies context shaping to the session.
// It compacts older turns into a summary if needed to stay within token budget.
//
// This method modifies the session in-place via thread-safe methods:
//   - Reads turns/summary via session.GetTurns(), session.GetSummary()
//   - Updates via session.UpdateSummary() (atomic, mutex-protected)
//
// CRITICAL CONSTRAINTS ENFORCED:
//   - All session mutations use mutex-protected methods
//   - Summary truncation prevents unbounded growth (max = 2x target)
//   - Hard token caps strictly enforced (returns ErrContextTooLarge if impossible)
//   - NO recursive summarization (stub summarizer used in Phase 7)
//   - Safety buffer applied via tokenizer (10% overestimate)
//
// Returns:
//   - nil if shaping succeeded
//   - ErrContextTooLarge if persona + userMsg alone exceed budget
//   - Other errors from summarizer
func (s *Shaper) Shape(ctx context.Context, session *npc.SessionContext, persona, userMsg string) error {
	return s.ShapeWithBudget(ctx, session, persona, userMsg, s.config.MaxContextTokens)
}

// ShapeWithBudget applies context shaping with a custom token budget.
// Use this when knowledge middleware has reserved part of the total budget.
// If budgetOverride <= 0, falls back to the configured MaxContextTokens.
func (s *Shaper) ShapeWithBudget(ctx context.Context, session *npc.SessionContext, persona, userMsg string, budgetOverride int) error {
	maxTokens := budgetOverride
	if maxTokens <= 0 {
		maxTokens = s.config.MaxContextTokens
	}

	// Calculate initial token budget
	turns := session.GetTurns()
	summary, _ := session.GetSummary()

	initialBudget := CalculateBudget(persona, summary, turns, userMsg, s.tokenizer)

	// Check if compaction needed
	if !IsOverBudget(initialBudget, maxTokens) {
		// Under budget, no compaction needed
		return nil
	}

	// Extract older turns and raw tail
	// Only compact if we have more turns than raw_turns config
	if len(turns) <= s.config.RawTurns {
		// All turns fit in raw tail, but still over budget
		// This means persona + all turns + userMsg exceed budget
		// No compaction possible
		return fmt.Errorf("%w: persona=%d + all_turns=%d + user=%d = %d > %d (no older turns to compact)",
			ErrContextTooLarge,
			initialBudget.Persona,
			initialBudget.RawTurns,
			initialBudget.UserMessage,
			initialBudget.Total,
			maxTokens)
	}

	olderTurns := session.GetOlderTurns(s.config.RawTurns)

	// Generate summary of older turns
	newSummary, err := s.summarizer.SummarizeTurns(ctx, olderTurns, s.config.SummaryTargetTokens)
	if err != nil {
		return fmt.Errorf("summarization failed: %w", err)
	}

	// Append to existing summary (if any)
	if summary != "" {
		newSummary = summary + "; " + newSummary
	}

	// Calculate summary tokens
	newSummaryTokens := s.tokenizer.EstimateTokens(newSummary)

	// CRITICAL: Check for unbounded growth and truncate if needed
	maxSummaryTokens := s.config.SummaryTargetTokens * 2 // soft limit
	wasTruncated := false

	if newSummaryTokens > maxSummaryTokens {
		// Truncate to most recent portion
		// Simple strategy: keep only the second half of the summary
		// (This is structural truncation, not semantic compression)
		halfPoint := len(newSummary) / 2
		newSummary = "..." + newSummary[halfPoint:]
		newSummaryTokens = s.tokenizer.EstimateTokens(newSummary)
		wasTruncated = true

		log.Printf("[Context] summary truncated: exceeded %d tokens (limit %d)",
			maxSummaryTokens, maxSummaryTokens)
	}

	// CRITICAL: Perform atomic update via mutex-protected method
	// This ensures SummaryHistory and DroppedTurns are updated together
	session.UpdateSummary(newSummary, newSummaryTokens, len(olderTurns))

	// Recalculate budget after compaction
	remainingTurns := session.GetTurns() // now trimmed by UpdateSummary
	finalBudget := CalculateBudget(persona, newSummary, remainingTurns, userMsg, s.tokenizer)

	// Log compaction results
	log.Printf("[Context] tokens_before=%d tokens_after=%d compacted=%d raw_tail=%d truncated=%v",
		initialBudget.Total, finalBudget.Total, len(olderTurns), len(remainingTurns), wasTruncated)

	// CRITICAL: Enforce hard cap
	if IsOverBudget(finalBudget, maxTokens) {
		// Still over budget after compaction
		// Check if we can drop more turns (beyond raw tail)
		if s.config.RawTurns > 0 && len(remainingTurns) > 1 {
			// Could implement aggressive truncation here, but for Phase 7
			// we return an error to signal the issue clearly
			return fmt.Errorf("%w: after compaction still %d > %d (persona=%d summary=%d raw=%d user=%d)",
				ErrContextTooLarge,
				finalBudget.Total,
				maxTokens,
				finalBudget.Persona,
				finalBudget.Summary,
				finalBudget.RawTurns,
				finalBudget.UserMessage)
		}

		// Hard cap enforcement: reject if impossible to fit
		return fmt.Errorf("%w: minimum context (persona + summary + 1 turn + user) exceeds budget",
			ErrContextTooLarge)
	}

	return nil
}
