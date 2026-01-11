package contextshaper

import (
	"testing"

	"npc_service/internal/npc"
)

func TestCalculateBudget(t *testing.T) {
	tokenizer := &SimpleTokenizer{}

	tests := []struct {
		name         string
		persona      string
		summary      string
		turns        []npc.Turn
		userMsg      string
		wantPersona  int
		wantSummary  int
		wantRawTurns int
		wantUser     int
	}{
		{
			name:         "empty inputs",
			persona:      "",
			summary:      "",
			turns:        nil,
			userMsg:      "",
			wantPersona:  0,
			wantSummary:  0,
			wantRawTurns: 0,
			wantUser:     0,
		},
		{
			name:        "only persona",
			persona:     "You are a helpful NPC",
			summary:     "",
			turns:       nil,
			userMsg:     "",
			wantPersona: 6, // "You are a helpful NPC" = 5 words * 1.1 = 5.5 ~= 6
		},
		{
			name:    "persona + turns + user",
			persona: "You are an NPC",
			turns: []npc.Turn{
				{Role: "user", Text: "Hello", Tokens: 2},
				{Role: "npc", Text: "Hi there", Tokens: 3},
			},
			userMsg:      "How are you",
			wantPersona:  5, // 4 words * 1.1 = 4.4 ~= 5
			wantRawTurns: 5, // 2 + 3 from turns
			wantUser:     4, // 3 words * 1.1 = 3.3 ~= 4
		},
		{
			name:    "all components",
			persona: "You are a tavern keeper",
			summary: "User asked about rooms",
			turns: []npc.Turn{
				{Role: "user", Text: "What drinks do you have", Tokens: 6},
				{Role: "npc", Text: "We have ale and wine", Tokens: 6},
			},
			userMsg:      "I'll take the ale",
			wantPersona:  6,  // 5 words * 1.1 = 5.5 ~= 6
			wantSummary:  5,  // 4 words * 1.1 = 4.4 ~= 5
			wantRawTurns: 12, // 6 + 6 from turns
			wantUser:     5,  // 4 words * 1.1 = 4.4 ~= 5
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			budget := CalculateBudget(tt.persona, tt.summary, tt.turns, tt.userMsg, tokenizer)

			if budget.Persona != tt.wantPersona {
				t.Errorf("Persona tokens = %d, want %d", budget.Persona, tt.wantPersona)
			}
			if budget.Summary != tt.wantSummary {
				t.Errorf("Summary tokens = %d, want %d", budget.Summary, tt.wantSummary)
			}
			if budget.RawTurns != tt.wantRawTurns {
				t.Errorf("RawTurns tokens = %d, want %d", budget.RawTurns, tt.wantRawTurns)
			}
			if budget.UserMessage != tt.wantUser {
				t.Errorf("UserMessage tokens = %d, want %d", budget.UserMessage, tt.wantUser)
			}

			expectedTotal := tt.wantPersona + tt.wantSummary + tt.wantRawTurns + tt.wantUser
			if budget.Total != expectedTotal {
				t.Errorf("Total = %d, want %d", budget.Total, expectedTotal)
			}
		})
	}
}

func TestIsOverBudget(t *testing.T) {
	tests := []struct {
		name      string
		budget    TokenBudget
		maxTokens int
		want      bool
	}{
		{
			name:      "under budget",
			budget:    TokenBudget{Total: 50},
			maxTokens: 100,
			want:      false,
		},
		{
			name:      "exactly at budget",
			budget:    TokenBudget{Total: 100},
			maxTokens: 100,
			want:      false,
		},
		{
			name:      "over budget",
			budget:    TokenBudget{Total: 101},
			maxTokens: 100,
			want:      true,
		},
		{
			name:      "zero max tokens",
			budget:    TokenBudget{Total: 1},
			maxTokens: 0,
			want:      true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := IsOverBudget(tt.budget, tt.maxTokens)
			if got != tt.want {
				t.Errorf("IsOverBudget() = %v, want %v", got, tt.want)
			}
		})
	}
}
