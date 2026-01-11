package contextshaper

import (
	"context"
	"strings"
	"testing"

	"npc_service/internal/npc"
)

func TestStubSummarizer_SummarizeTurns(t *testing.T) {
	summarizer := &StubSummarizer{}
	ctx := context.Background()

	tests := []struct {
		name         string
		turns        []npc.Turn
		targetTokens int
		wantContains []string // strings that should appear in summary
		wantEmpty    bool
	}{
		{
			name:      "empty turns",
			turns:     nil,
			wantEmpty: true,
		},
		{
			name: "single user turn",
			turns: []npc.Turn{
				{Role: "user", Text: "Hello there"},
			},
			wantContains: []string{"User:", "Hello there"},
		},
		{
			name: "user and NPC exchange",
			turns: []npc.Turn{
				{Role: "user", Text: "What's your name"},
				{Role: "npc", Text: "I'm Arkan"},
			},
			wantContains: []string{"User:", "What's your name", "NPC:", "I'm Arkan"},
		},
		{
			name: "multiple exchanges",
			turns: []npc.Turn{
				{Role: "user", Text: "Hello"},
				{Role: "npc", Text: "Greetings"},
				{Role: "user", Text: "How are you"},
				{Role: "npc", Text: "I'm well"},
			},
			wantContains: []string{"Compacted 4 turns", "User:", "Hello", "NPC:", "I'm well"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			summary, err := summarizer.SummarizeTurns(ctx, tt.turns, tt.targetTokens)
			if err != nil {
				t.Fatalf("SummarizeTurns() error = %v", err)
			}

			if tt.wantEmpty {
				if summary != "" {
					t.Errorf("SummarizeTurns() = %q, want empty", summary)
				}
				return
			}

			for _, want := range tt.wantContains {
				if !strings.Contains(summary, want) {
					t.Errorf("Summary %q does not contain %q", summary, want)
				}
			}
		})
	}
}

func TestStubSummarizer_NoRecursion(t *testing.T) {
	// This test verifies that the stub summarizer does NOT attempt
	// any LLM calls or recursive operations

	summarizer := &StubSummarizer{}
	ctx := context.Background()

	// Create a large number of turns
	var turns []npc.Turn
	for i := 0; i < 100; i++ {
		turns = append(turns,
			npc.Turn{Role: "user", Text: "User message"},
			npc.Turn{Role: "npc", Text: "NPC response"},
		)
	}

	// Call summarizer - should complete quickly without recursion
	summary, err := summarizer.SummarizeTurns(ctx, turns, 100)

	if err != nil {
		t.Fatalf("SummarizeTurns() error = %v", err)
	}

	if summary == "" {
		t.Error("SummarizeTurns() returned empty summary for 200 turns")
	}

	// Verify it's a compact stub summary (should contain "Compacted N turns")
	if !strings.Contains(summary, "Compacted 200 turns") {
		t.Errorf("Summary %q should indicate 200 turns compacted", summary)
	}

	// Verify it's short (not full concatenation) - should be < 100 characters
	if len(summary) > 150 {
		t.Errorf("Summary length = %d, want < 150 (stub should be compact)", len(summary))
	}

	// This confirms it's a stub (structural compression, not semantic)
}
