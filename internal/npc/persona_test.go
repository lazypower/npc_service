package npc

import (
	"sync"
	"testing"
	"time"
)

func TestContextKey(t *testing.T) {
	tests := []struct {
		name      string
		sessionID string
		npcID     string
		want      string
	}{
		{
			name:      "basic key generation",
			sessionID: "session-123",
			npcID:     "arkan",
			want:      "session-123::arkan",
		},
		{
			name:      "empty session ID",
			sessionID: "",
			npcID:     "arkan",
			want:      "::arkan",
		},
		{
			name:      "empty NPC ID",
			sessionID: "session-123",
			npcID:     "",
			want:      "session-123::",
		},
		{
			name:      "both empty",
			sessionID: "",
			npcID:     "",
			want:      "::",
		},
		{
			name:      "special characters",
			sessionID: "player-1@game:room",
			npcID:     "npc-with-dash",
			want:      "player-1@game:room::npc-with-dash",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ContextKey(tt.sessionID, tt.npcID)
			if got != tt.want {
				t.Errorf("ContextKey(%q, %q) = %q, want %q", tt.sessionID, tt.npcID, got, tt.want)
			}
		})
	}
}

func TestContextKeyUniqueness(t *testing.T) {
	// Ensure different combinations produce unique keys
	key1 := ContextKey("session1", "npc1")
	key2 := ContextKey("session1", "npc2")
	key3 := ContextKey("session2", "npc1")
	key4 := ContextKey("session2", "npc2")

	keys := map[string]bool{
		key1: true,
		key2: true,
		key3: true,
		key4: true,
	}

	if len(keys) != 4 {
		t.Errorf("Expected 4 unique keys, got %d", len(keys))
	}
}

func TestSessionContext_AddTurn(t *testing.T) {
	ctx := &SessionContext{NPCID: "test-npc"}
	
	ctx.AddTurn("user", "Hello", 2)
	
	turns := ctx.GetTurns()
	if len(turns) != 1 {
		t.Fatalf("Expected 1 turn, got %d", len(turns))
	}
	
	if turns[0].Role != "user" {
		t.Errorf("Expected role 'user', got %q", turns[0].Role)
	}
	if turns[0].Text != "Hello" {
		t.Errorf("Expected text 'Hello', got %q", turns[0].Text)
	}
	if turns[0].Tokens != 2 {
		t.Errorf("Expected tokens 2, got %d", turns[0].Tokens)
	}
}

func TestSessionContext_NeedsCompaction(t *testing.T) {
	tests := []struct {
		name       string
		turns      []Turn
		summary    string
		summaryTok int
		maxTokens  int
		want       bool
	}{
		{
			name:      "empty session, under budget",
			maxTokens: 100,
			want:      false,
		},
		{
			name: "small session, under budget",
			turns: []Turn{
				{Role: "user", Text: "Hi", Tokens: 10},
				{Role: "npc", Text: "Hello", Tokens: 10},
			},
			maxTokens: 100,
			want:      false,
		},
		{
			name: "session over budget",
			turns: []Turn{
				{Role: "user", Text: "Long message", Tokens: 60},
				{Role: "npc", Text: "Long response", Tokens: 50},
			},
			maxTokens: 100,
			want:      true,
		},
		{
			name: "summary plus turns over budget",
			turns: []Turn{
				{Role: "user", Text: "Message", Tokens: 30},
			},
			summary:    "Previous conversation",
			summaryTok: 80,
			maxTokens:  100,
			want:       true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := &SessionContext{
				NPCID:          "test",
				RecentTurns:    tt.turns,
				SummaryHistory: tt.summary,
				SummaryTokens:  tt.summaryTok,
			}
			
			got := ctx.NeedsCompaction(tt.maxTokens)
			if got != tt.want {
				t.Errorf("NeedsCompaction() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestSessionContext_GetOlderTurns(t *testing.T) {
	ctx := &SessionContext{
		NPCID: "test",
		RecentTurns: []Turn{
			{Role: "user", Text: "1", Tokens: 1},
			{Role: "npc", Text: "2", Tokens: 1},
			{Role: "user", Text: "3", Tokens: 1},
			{Role: "npc", Text: "4", Tokens: 1},
			{Role: "user", Text: "5", Tokens: 1},
		},
	}

	tests := []struct {
		name      string
		keepN     int
		wantCount int
		wantFirst string // text of first turn in result
	}{
		{
			name:      "keep last 2, get 3 older",
			keepN:     2,
			wantCount: 3,
			wantFirst: "1",
		},
		{
			name:      "keep last 3, get 2 older",
			keepN:     3,
			wantCount: 2,
			wantFirst: "1",
		},
		{
			name:      "keep all (5), get none",
			keepN:     5,
			wantCount: 0,
		},
		{
			name:      "keep more than available, get none",
			keepN:     10,
			wantCount: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			older := ctx.GetOlderTurns(tt.keepN)
			
			if len(older) != tt.wantCount {
				t.Errorf("GetOlderTurns(%d) returned %d turns, want %d", tt.keepN, len(older), tt.wantCount)
			}
			
			if tt.wantCount > 0 && older[0].Text != tt.wantFirst {
				t.Errorf("First older turn text = %q, want %q", older[0].Text, tt.wantFirst)
			}
		})
	}
}

func TestSessionContext_GetRawTail(t *testing.T) {
	ctx := &SessionContext{
		NPCID: "test",
		RecentTurns: []Turn{
			{Role: "user", Text: "1", Tokens: 1},
			{Role: "npc", Text: "2", Tokens: 1},
			{Role: "user", Text: "3", Tokens: 1},
			{Role: "npc", Text: "4", Tokens: 1},
			{Role: "user", Text: "5", Tokens: 1},
		},
	}

	tests := []struct {
		name      string
		keepN     int
		wantCount int
		wantLast  string // text of last turn in result
	}{
		{
			name:      "get last 2",
			keepN:     2,
			wantCount: 2,
			wantLast:  "5",
		},
		{
			name:      "get last 3",
			keepN:     3,
			wantCount: 3,
			wantLast:  "5",
		},
		{
			name:      "get all",
			keepN:     5,
			wantCount: 5,
			wantLast:  "5",
		},
		{
			name:      "request more than available",
			keepN:     10,
			wantCount: 5,
			wantLast:  "5",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tail := ctx.GetRawTail(tt.keepN)
			
			if len(tail) != tt.wantCount {
				t.Errorf("GetRawTail(%d) returned %d turns, want %d", tt.keepN, len(tail), tt.wantCount)
			}
			
			if len(tail) > 0 && tail[len(tail)-1].Text != tt.wantLast {
				t.Errorf("Last tail turn text = %q, want %q", tail[len(tail)-1].Text, tt.wantLast)
			}
		})
	}
}

func TestSessionContext_UpdateSummary(t *testing.T) {
	ctx := &SessionContext{
		NPCID: "test",
		RecentTurns: []Turn{
			{Role: "user", Text: "1", Tokens: 1},
			{Role: "npc", Text: "2", Tokens: 1},
			{Role: "user", Text: "3", Tokens: 1},
			{Role: "npc", Text: "4", Tokens: 1},
			{Role: "user", Text: "5", Tokens: 1},
		},
	}

	before := time.Now()
	ctx.UpdateSummary("Summary of turns 1-3", 20, 3)
	after := time.Now()

	// Check summary fields
	summary, tokens := ctx.GetSummary()
	if summary != "Summary of turns 1-3" {
		t.Errorf("SummaryHistory = %q, want %q", summary, "Summary of turns 1-3")
	}
	if tokens != 20 {
		t.Errorf("SummaryTokens = %d, want 20", tokens)
	}

	ctx.mu.RLock()
	if ctx.DroppedTurns != 3 {
		t.Errorf("DroppedTurns = %d, want 3", ctx.DroppedTurns)
	}
	if ctx.TotalCompactions != 1 {
		t.Errorf("TotalCompactions = %d, want 1", ctx.TotalCompactions)
	}
	if ctx.LastCompactionTime.Before(before) || ctx.LastCompactionTime.After(after) {
		t.Errorf("LastCompactionTime not in expected range")
	}

	// Check that turns were trimmed
	if len(ctx.RecentTurns) != 2 {
		t.Errorf("RecentTurns length = %d, want 2 (after trimming 3)", len(ctx.RecentTurns))
	}
	if len(ctx.RecentTurns) > 0 && ctx.RecentTurns[0].Text != "4" {
		t.Errorf("First remaining turn = %q, want '4'", ctx.RecentTurns[0].Text)
	}
	ctx.mu.RUnlock()
}

func TestSessionContext_ConcurrentAccess(t *testing.T) {
	ctx := &SessionContext{NPCID: "test"}
	
	var wg sync.WaitGroup
	iterations := 100

	// Spawn multiple goroutines adding turns
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for j := 0; j < iterations; j++ {
				ctx.AddTurn("user", "message", 10)
			}
		}(i)
	}

	// Spawn goroutines reading turns
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < iterations; j++ {
				_ = ctx.GetTurns()
				_ = ctx.NeedsCompaction(1000)
			}
		}()
	}

	// Spawn goroutines getting tail/older
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < iterations; j++ {
				_ = ctx.GetRawTail(5)
				_ = ctx.GetOlderTurns(5)
			}
		}()
	}

	wg.Wait()

	// Verify we have the expected number of turns
	turns := ctx.GetTurns()
	expected := 10 * iterations
	if len(turns) != expected {
		t.Errorf("After concurrent AddTurn, got %d turns, want %d", len(turns), expected)
	}
}

func TestSessionContext_GetTurnsCopy(t *testing.T) {
	ctx := &SessionContext{
		NPCID: "test",
		RecentTurns: []Turn{
			{Role: "user", Text: "original", Tokens: 1},
		},
	}

	// Get a copy
	turns := ctx.GetTurns()
	
	// Mutate the copy
	turns[0].Text = "modified"
	
	// Verify original is unchanged
	original := ctx.GetTurns()
	if original[0].Text != "original" {
		t.Errorf("Original turn was mutated! Got %q, want 'original'", original[0].Text)
	}
}
