// internal/npc/persona.go
package npc

import "time"

// Turn represents a single conversational exchange
type Turn struct {
	Role string // "user" | "npc"
	Text string
}

// SessionContext holds the conversation state for a single NPC session
type SessionContext struct {
	NPCID       string
	LastSeen    time.Time
	RecentTurns []Turn
}

// ContextKey generates the composite key for the context store
// Format: sessionID::npcID
func ContextKey(sessionID, npcID string) string {
	return sessionID + "::" + npcID
}
