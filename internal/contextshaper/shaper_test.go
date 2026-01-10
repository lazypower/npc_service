package contextshaper

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"npc_service/internal/config"
	"npc_service/internal/npc"
)

func TestShaper_EmptySession(t *testing.T) {
	cfg := config.ContextConfig{
		RawTurns:            4,
		MaxContextTokens:    2048,
		SummaryTargetTokens: 256,
	}

	shaper := New(cfg, &SimpleTokenizer{}, &StubSummarizer{})
	session := &npc.SessionContext{NPCID: "test"}

	persona := "You are a helpful NPC"
	userMsg := "Hello"

	err := shaper.Shape(context.Background(), session, persona, userMsg)
	if err != nil {
		t.Fatalf("Shape() error = %v, want nil", err)
	}

	// Empty session should not be compacted
	summary, _ := session.GetSummary()
	if summary != "" {
		t.Errorf("Empty session got summary %q, want empty", summary)
	}
}

func TestShaper_UnderBudget(t *testing.T) {
	cfg := config.ContextConfig{
		RawTurns:            4,
		MaxContextTokens:    2048,
		SummaryTargetTokens: 256,
	}

	shaper := New(cfg, &SimpleTokenizer{}, &StubSummarizer{})
	session := &npc.SessionContext{NPCID: "test"}

	// Add a few turns (well under budget)
	session.AddTurn("user", "Hello", 2)
	session.AddTurn("npc", "Greetings", 2)
	session.AddTurn("user", "How are you", 3)

	persona := "You are a tavern keeper"
	userMsg := "What drinks do you have"

	err := shaper.Shape(context.Background(), session, persona, userMsg)
	if err != nil {
		t.Fatalf("Shape() error = %v, want nil", err)
	}

	// Should not compact when under budget
	summary, _ := session.GetSummary()
	if summary != "" {
		t.Errorf("Under-budget session got summary %q, want empty", summary)
	}

	// All turns should remain
	turns := session.GetTurns()
	if len(turns) != 3 {
		t.Errorf("Got %d turns, want 3 (no compaction)", len(turns))
	}
}

func TestShaper_CompactionTriggered(t *testing.T) {
	cfg := config.ContextConfig{
		RawTurns:            2, // keep only last 2 turns
		MaxContextTokens:    50, // tight budget to force compaction
		SummaryTargetTokens: 10,
	}

	shaper := New(cfg, &SimpleTokenizer{}, &StubSummarizer{})
	session := &npc.SessionContext{NPCID: "test"}

	// Add many turns to exceed budget
	for i := 0; i < 10; i++ {
		session.AddTurn("user", "Message from user", 3)
		session.AddTurn("npc", "Response from NPC", 3)
	}

	persona := "NPC"
	userMsg := "Hi"

	err := shaper.Shape(context.Background(), session, persona, userMsg)
	if err != nil {
		t.Fatalf("Shape() error = %v, want nil", err)
	}

	// Should have created a summary
	summary, _ := session.GetSummary()
	if summary == "" {
		t.Error("Compaction triggered but no summary created")
	}

	// Should have dropped turns
	turns := session.GetTurns()
	if len(turns) > 2 {
		t.Errorf("Got %d turns after compaction, want <= 2 (raw tail)", len(turns))
	}

	// Check DroppedTurns counter
	droppedTurns, totalCompactions := session.GetCompactionStats()
	if droppedTurns == 0 {
		t.Error("DroppedTurns = 0, want > 0 after compaction")
	}
	if totalCompactions != 1 {
		t.Errorf("TotalCompactions = %d, want 1", totalCompactions)
	}
}

func TestShaper_RawTailPreservation(t *testing.T) {
	cfg := config.ContextConfig{
		RawTurns:            3,
		MaxContextTokens:    40, // budget that works after compaction
		SummaryTargetTokens: 10,
	}

	shaper := New(cfg, &SimpleTokenizer{}, &StubSummarizer{})
	session := &npc.SessionContext{NPCID: "test"}

	// Add 10 turns (50 tokens) to definitely exceed budget
	for i := 1; i <= 10; i++ {
		session.AddTurn("user", fmt.Sprintf("User turn %d", i), 5)
	}

	persona := "NPC"
	userMsg := "Hi"

	err := shaper.Shape(context.Background(), session, persona, userMsg)
	if err != nil {
		t.Fatalf("Shape() error = %v, want nil", err)
	}

	// Should keep last 3 turns (turns 4, 5, 6)
	turns := session.GetTurns()
	if len(turns) != 3 {
		t.Fatalf("Got %d turns, want 3 (raw tail)", len(turns))
	}

	// Verify it's the LAST 3 turns (turns 8, 9, 10)
	if len(turns) != 3 {
		t.Fatalf("Expected exactly 3 turns in raw tail, got %d", len(turns))
	}
	
	// Check that it's the most recent turns
	if !strings.Contains(turns[0].Text, "turn 8") {
		t.Errorf("First turn in raw tail = %q, want 'User turn 8'", turns[0].Text)
	}
	if !strings.Contains(turns[2].Text, "turn 10") {
		t.Errorf("Last turn in raw tail = %q, want 'User turn 10'", turns[2].Text)
	}

	// Older turns (1-7) should be in summary
	summary, _ := session.GetSummary()
	if !strings.Contains(summary, "Compacted 7 turns") {
		t.Errorf("Summary %q should indicate 7 turns were compacted", summary)
	}
}

func TestShaper_SummaryTruncation(t *testing.T) {
	cfg := config.ContextConfig{
		RawTurns:            2,
		MaxContextTokens:    100,
		SummaryTargetTokens: 10, // small target, will exceed 2x = 20
	}

	shaper := New(cfg, &SimpleTokenizer{}, &StubSummarizer{})
	session := &npc.SessionContext{NPCID: "test"}

	// First compaction: add many turns
	for i := 0; i < 20; i++ {
		session.AddTurn("user", "User message with lots of text to create a large summary", 11)
		session.AddTurn("npc", "NPC response with lots of text to create a large summary", 11)
	}

	persona := "NPC"
	userMsg := "Hi"

	// First compaction
	err := shaper.Shape(context.Background(), session, persona, userMsg)
	if err != nil {
		t.Fatalf("First Shape() error = %v", err)
	}

	summary1, tokens1 := session.GetSummary()
	
	// Summary should be truncated if it exceeds 2x target (20 tokens)
	// Note: Due to stub summarizer, summary will be large, triggering truncation
	if tokens1 > cfg.SummaryTargetTokens*2 {
		t.Errorf("Summary tokens = %d, want <= %d (2x target)", 
			tokens1, cfg.SummaryTargetTokens*2)
	}

	// If summary was truncated, it should start with "..."
	if tokens1 > cfg.SummaryTargetTokens {
		if !strings.HasPrefix(summary1, "...") {
			t.Error("Truncated summary should start with '...'")
		}
	}
}

func TestShaper_ImpossibleFit(t *testing.T) {
	cfg := config.ContextConfig{
		RawTurns:            1,
		MaxContextTokens:    10, // very small budget
		SummaryTargetTokens: 5,
	}

	shaper := New(cfg, &SimpleTokenizer{}, &StubSummarizer{})
	session := &npc.SessionContext{NPCID: "test"}

	// Persona + user message alone exceed budget
	persona := "You are a very verbose and talkative NPC with a long backstory"
	userMsg := "Tell me everything about your life story in great detail"

	err := shaper.Shape(context.Background(), session, persona, userMsg)
	
	if !errors.Is(err, ErrContextTooLarge) {
		t.Errorf("Shape() error = %v, want ErrContextTooLarge", err)
	}
}

func TestShaper_MultipleCompactions(t *testing.T) {
	cfg := config.ContextConfig{
		RawTurns:            2,
		MaxContextTokens:    50,
		SummaryTargetTokens: 10,
	}

	shaper := New(cfg, &SimpleTokenizer{}, &StubSummarizer{})
	session := &npc.SessionContext{NPCID: "test"}

	persona := "NPC"
	userMsg := "Hi"

	// First batch of turns
	for i := 0; i < 5; i++ {
		session.AddTurn("user", "Message", 3)
		session.AddTurn("npc", "Response", 3)
	}

	err := shaper.Shape(context.Background(), session, persona, userMsg)
	if err != nil {
		t.Fatalf("First compaction error = %v", err)
	}

	_, firstCompactions := session.GetCompactionStats()

	// Add more turns (will trigger another compaction)
	for i := 0; i < 5; i++ {
		session.AddTurn("user", "More messages", 3)
		session.AddTurn("npc", "More responses", 3)
	}

	err = shaper.Shape(context.Background(), session, persona, userMsg)
	if err != nil {
		t.Fatalf("Second compaction error = %v", err)
	}

	// TotalCompactions should increment
	droppedTurns, totalCompactions := session.GetCompactionStats()
	if totalCompactions <= firstCompactions {
		t.Errorf("TotalCompactions = %d after second compaction, want > %d",
			totalCompactions, firstCompactions)
	}

	// DroppedTurns should be cumulative
	if droppedTurns == 0 {
		t.Error("DroppedTurns should accumulate across compactions")
	}
}

func TestShaper_EdgeCase_SingleTurn(t *testing.T) {
	cfg := config.ContextConfig{
		RawTurns:            4,
		MaxContextTokens:    2048,
		SummaryTargetTokens: 256,
	}

	shaper := New(cfg, &SimpleTokenizer{}, &StubSummarizer{})
	session := &npc.SessionContext{NPCID: "test"}

	session.AddTurn("user", "Single message", 2)

	persona := "You are an NPC"
	userMsg := "Hello"

	err := shaper.Shape(context.Background(), session, persona, userMsg)
	if err != nil {
		t.Fatalf("Shape() error = %v, want nil", err)
	}

	// Should not compact a single turn
	turns := session.GetTurns()
	if len(turns) != 1 {
		t.Errorf("Got %d turns, want 1 (no compaction)", len(turns))
	}

	summary, _ := session.GetSummary()
	if summary != "" {
		t.Errorf("Single turn session got summary, want empty")
	}
}

func TestShaper_EdgeCase_HugeUserMessage(t *testing.T) {
	cfg := config.ContextConfig{
		RawTurns:            2,
		MaxContextTokens:    70, // tight budget given huge message
		SummaryTargetTokens: 20,
	}

	shaper := New(cfg, &SimpleTokenizer{}, &StubSummarizer{})
	session := &npc.SessionContext{NPCID: "test"}

	// Add several turns (each turn = 3 tokens, 5 turns = 30 tokens)
	for i := 0; i < 5; i++ {
		session.AddTurn("user", "Message here", 5)
		session.AddTurn("npc", "Response here", 5)
	}

	persona := "NPC"
	// Huge user message (~55 tokens with 10% buffer)
	userMsg := strings.Repeat("word ", 50)

	err := shaper.Shape(context.Background(), session, persona, userMsg)
	
	// Should compact older turns to make room for huge user message
	// or return ErrContextTooLarge if impossible
	if err != nil {
		if !errors.Is(err, ErrContextTooLarge) {
			t.Fatalf("Shape() error = %v, want nil or ErrContextTooLarge", err)
		}
		// ErrContextTooLarge is acceptable for this edge case
		return
	}

	// If it succeeded, verify compaction occurred
	summary, _ := session.GetSummary()
	if summary == "" {
		t.Error("Huge user message should trigger compaction")
	}
}
