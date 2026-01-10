package npc

import (
	"testing"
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
