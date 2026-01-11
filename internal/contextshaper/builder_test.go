package contextshaper

import (
	"strings"
	"testing"

	"npc_service/internal/npc"
)

func TestBuildPrompt(t *testing.T) {
	tests := []struct {
		name           string
		persona        string
		turns          []npc.Turn
		summary        string
		userMsg        string
		wantSections   []string
		wantNotContain []string
	}{
		{
			name:         "empty prompt",
			persona:      "",
			turns:        nil,
			summary:      "",
			userMsg:      "",
			wantSections: []string{}, // should be mostly empty
		},
		{
			name:           "only persona",
			persona:        "You are a tavern keeper",
			turns:          nil,
			summary:        "",
			userMsg:        "",
			wantSections:   []string{"<<SYSTEM>>", "You are a tavern keeper"},
			wantNotContain: []string{"<<SUMMARY>>", "<<RECENT TURNS>>", "<<USER>>"},
		},
		{
			name:    "persona and user message",
			persona: "You are a sage",
			turns:   nil,
			summary: "",
			userMsg: "What is the meaning of life",
			wantSections: []string{
				"<<SYSTEM>>",
				"You are a sage",
				"<<USER>>",
				"What is the meaning of life",
			},
			wantNotContain: []string{"<<SUMMARY>>", "<<RECENT TURNS>>"},
		},
		{
			name:    "all sections present",
			persona: "You are Arkan",
			turns: []npc.Turn{
				{Role: "user", Text: "Hello", Tokens: 1},
				{Role: "npc", Text: "Greetings", Tokens: 1},
			},
			summary: "Previous conversation about rooms",
			userMsg: "What drinks do you have",
			wantSections: []string{
				"<<SYSTEM>>",
				"You are Arkan",
				"<<SUMMARY>>",
				"Previous conversation about rooms",
				"<<RECENT TURNS>>",
				"User: Hello",
				"NPC: Greetings",
				"<<USER>>",
				"What drinks do you have",
			},
		},
		{
			name:    "no summary section when empty",
			persona: "You are a guard",
			turns: []npc.Turn{
				{Role: "user", Text: "Who goes there", Tokens: 3},
			},
			summary: "", // empty summary should be omitted
			userMsg: "I seek passage",
			wantSections: []string{
				"<<SYSTEM>>",
				"<<RECENT TURNS>>",
				"User: Who goes there",
				"<<USER>>",
			},
			wantNotContain: []string{"<<SUMMARY>>"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Create session with the test data
			session := &npc.SessionContext{
				NPCID:       "test",
				RecentTurns: tt.turns,
			}
			if tt.summary != "" {
				summaryTokens := len(strings.Fields(tt.summary))
				session.UpdateSummary(tt.summary, summaryTokens, 0)
			}

			prompt := BuildPrompt(tt.persona, session, tt.userMsg)

			// Check for expected sections
			for _, want := range tt.wantSections {
				if !strings.Contains(prompt, want) {
					t.Errorf("Prompt does not contain expected section %q\nPrompt:\n%s", want, prompt)
				}
			}

			// Check that unwanted sections are not present
			for _, notWant := range tt.wantNotContain {
				if strings.Contains(prompt, notWant) {
					t.Errorf("Prompt contains unexpected section %q\nPrompt:\n%s", notWant, prompt)
				}
			}
		})
	}
}

func TestBuildPrompt_TurnFormatting(t *testing.T) {
	session := &npc.SessionContext{
		NPCID: "test",
		RecentTurns: []npc.Turn{
			{Role: "user", Text: "First message", Tokens: 2},
			{Role: "npc", Text: "First response", Tokens: 2},
			{Role: "user", Text: "Second message", Tokens: 2},
			{Role: "npc", Text: "Second response", Tokens: 2},
		},
	}

	prompt := BuildPrompt("", session, "")

	// Verify turns appear in order
	userIdx1 := strings.Index(prompt, "User: First message")
	npcIdx1 := strings.Index(prompt, "NPC: First response")
	userIdx2 := strings.Index(prompt, "User: Second message")
	npcIdx2 := strings.Index(prompt, "NPC: Second response")

	if userIdx1 == -1 || npcIdx1 == -1 || userIdx2 == -1 || npcIdx2 == -1 {
		t.Fatalf("Not all turns found in prompt:\n%s", prompt)
	}

	// Verify order: user1 < npc1 < user2 < npc2
	if !(userIdx1 < npcIdx1 && npcIdx1 < userIdx2 && userIdx2 < npcIdx2) {
		t.Errorf("Turns not in expected order:\nuser1=%d npc1=%d user2=%d npc2=%d\nPrompt:\n%s",
			userIdx1, npcIdx1, userIdx2, npcIdx2, prompt)
	}
}
