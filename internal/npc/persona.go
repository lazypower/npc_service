// internal/npc/persona.go
package npc

import (
	"sync"
	"time"
)

// Turn represents a single conversational exchange
type Turn struct {
	Role   string // "user" | "npc"
	Text   string
	Tokens int // cached token count for this turn
}

// SelectedFact is a minimal fact struct for session storage.
// Matches knowledge.SelectedFact fields needed for prompt injection.
type SelectedFact struct {
	EntityName string
	Text       string
	TokenCount int
}

// SessionContext holds the conversation state for a single NPC session.
//
// IMPORTANT: SessionContext is not thread-safe without acquiring its embedded mutex.
// All mutations must hold the lock to prevent race conditions during concurrent access
// from shaping, executor writes, and cleanup goroutines.
type SessionContext struct {
	mu sync.RWMutex // protects all fields below

	NPCID       string
	LastSeen    time.Time
	RecentTurns []Turn // full conversation turns (older ones get compacted into summary)

	// Hybrid context shaping fields (Phase 7)
	SummaryHistory     string    // compressed synopsis of older compacted turns
	SummaryTokens      int       // token count of the summary
	DroppedTurns       int       // how many turns have been compacted into summary
	LastCompactionTime time.Time // when the last compaction occurred
	TotalCompactions   int       // total number of compactions performed

	// Knowledge middleware fields
	SelectedKnowledge []SelectedFact // facts to inject into prompt
	KnowledgeTokens   int            // token count of selected facts

	// LCRM (Light Conversational Resolution Memory)
	LastResolvedEntities []string // entity IDs from previous answer (for ranking bias)
}

// AddTurn appends a new turn to the conversation history.
// This method is thread-safe and acquires the session lock.
func (s *SessionContext) AddTurn(role, content string, tokens int) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.RecentTurns = append(s.RecentTurns, Turn{
		Role:   role,
		Text:   content,
		Tokens: tokens,
	})
	s.LastSeen = time.Now()
}

// NeedsCompaction checks if the session needs context shaping based on token budget.
// This method is thread-safe and acquires a read lock.
func (s *SessionContext) NeedsCompaction(maxTokens int) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()

	totalTokens := s.SummaryTokens
	for _, turn := range s.RecentTurns {
		totalTokens += turn.Tokens
	}
	return totalTokens > maxTokens
}

// GetOlderTurns returns a copy of the older turns (all except the last keepN).
// This method is thread-safe and acquires a read lock.
// Returns a copy to prevent external mutations.
func (s *SessionContext) GetOlderTurns(keepN int) []Turn {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if len(s.RecentTurns) <= keepN {
		return nil
	}

	olderCount := len(s.RecentTurns) - keepN
	older := make([]Turn, olderCount)
	copy(older, s.RecentTurns[:olderCount])
	return older
}

// GetRawTail returns a copy of the last keepN turns (the "raw tail").
// This method is thread-safe and acquires a read lock.
// Returns a copy to prevent external mutations.
func (s *SessionContext) GetRawTail(keepN int) []Turn {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if len(s.RecentTurns) <= keepN {
		// Return all turns if we have fewer than keepN
		tail := make([]Turn, len(s.RecentTurns))
		copy(tail, s.RecentTurns)
		return tail
	}

	startIdx := len(s.RecentTurns) - keepN
	tail := make([]Turn, keepN)
	copy(tail, s.RecentTurns[startIdx:])
	return tail
}

// UpdateSummary atomically updates the summary and related metadata.
// This method is thread-safe and acquires the session lock.
// It also trims the RecentTurns slice to remove compacted turns.
func (s *SessionContext) UpdateSummary(summary string, tokens, droppedCount int) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.SummaryHistory = summary
	s.SummaryTokens = tokens
	s.DroppedTurns += droppedCount
	s.LastCompactionTime = time.Now()
	s.TotalCompactions++

	// Remove the compacted turns from RecentTurns
	if droppedCount > 0 && droppedCount <= len(s.RecentTurns) {
		s.RecentTurns = s.RecentTurns[droppedCount:]
	}
}

// GetTurns returns a copy of all recent turns.
// This method is thread-safe and acquires a read lock.
func (s *SessionContext) GetTurns() []Turn {
	s.mu.RLock()
	defer s.mu.RUnlock()

	turns := make([]Turn, len(s.RecentTurns))
	copy(turns, s.RecentTurns)
	return turns
}

// GetSummary returns the current summary and its token count.
// This method is thread-safe and acquires a read lock.
func (s *SessionContext) GetSummary() (string, int) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.SummaryHistory, s.SummaryTokens
}

// GetCompactionStats returns compaction statistics for observability.
// This method is thread-safe and acquires a read lock.
func (s *SessionContext) GetCompactionStats() (droppedTurns, totalCompactions int) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.DroppedTurns, s.TotalCompactions
}

// SetSelectedKnowledge stores the knowledge facts selected for this turn.
// This method is thread-safe and acquires the session lock.
func (s *SessionContext) SetSelectedKnowledge(facts []SelectedFact, tokens int) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.SelectedKnowledge = facts
	s.KnowledgeTokens = tokens
}

// GetSelectedKnowledge returns the knowledge facts selected for prompt injection.
// This method is thread-safe and acquires a read lock.
func (s *SessionContext) GetSelectedKnowledge() ([]SelectedFact, int) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	facts := make([]SelectedFact, len(s.SelectedKnowledge))
	copy(facts, s.SelectedKnowledge)
	return facts, s.KnowledgeTokens
}

// SetResolutionMemory stores the entity IDs resolved in this answer.
// This method is thread-safe and acquires the session lock.
func (s *SessionContext) SetResolutionMemory(entityIDs []string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.LastResolvedEntities = entityIDs
}

// GetResolutionMemory returns the entity IDs from the previous answer.
// This method is thread-safe and acquires a read lock.
func (s *SessionContext) GetResolutionMemory() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if len(s.LastResolvedEntities) == 0 {
		return nil
	}
	ids := make([]string, len(s.LastResolvedEntities))
	copy(ids, s.LastResolvedEntities)
	return ids
}

// ClearResolutionMemory clears the resolution memory.
// This method is thread-safe and acquires the session lock.
func (s *SessionContext) ClearResolutionMemory() {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.LastResolvedEntities = nil
}

// ContextKey generates the composite key for the context store
// Format: sessionID::npcID
func ContextKey(sessionID, npcID string) string {
	return sessionID + "::" + npcID
}
