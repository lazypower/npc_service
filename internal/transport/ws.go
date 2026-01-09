// internal/transport/ws.go
package transport

import (
	"encoding/json"
	"log"
	"net/http"
	"time"

	"github.com/gorilla/websocket"

	"npc_service/internal/contextstore"
	"npc_service/internal/npc"
	"npc_service/internal/registry"
)

// WSHandler handles WebSocket connections for NPC interactions
type WSHandler struct {
	Store contextstore.Store
	Reg   registry.Registry
}

type interactRequest struct {
	Type        string `json:"type"`
	NPC         string `json:"npc"`
	SessionID   string `json:"session_id"`
	Message     string `json:"message"`
	StreamAudio bool   `json:"stream_audio"`
}

type textFrame struct {
	Type  string `json:"type"`  // "interact.text" | "interact.done" | "error"
	Delta string `json:"delta,omitempty"`
	Code  string `json:"code,omitempty"`
	Msg   string `json:"message,omitempty"`
}

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

// ServeHTTP handles WebSocket upgrade and message processing
func (h *WSHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("WebSocket upgrade failed: %v", err)
		return
	}
	defer conn.Close()

	// Read the interact.request message
	var req interactRequest
	_, data, err := conn.ReadMessage()
	if err != nil {
		log.Printf("Failed to read message: %v", err)
		return
	}

	if err := json.Unmarshal(data, &req); err != nil || req.Type != "interact.request" {
		_ = conn.WriteJSON(textFrame{
			Type: "error",
			Code: "BAD_REQUEST",
			Msg:  "invalid interact.request",
		})
		return
	}

	// Validate NPC exists
	persona, ok := h.Reg.Get(req.NPC)
	if !ok {
		_ = conn.WriteJSON(textFrame{
			Type: "error",
			Code: "NPC_NOT_FOUND",
			Msg:  "Unknown entity in this realm.",
		})
		return
	}

	// Fetch or create session context
	ctxObj, ok := h.Store.Get(req.SessionID, req.NPC)
	if !ok {
		ctxObj = npc.SessionContext{
			NPCID:       req.NPC,
			LastSeen:    time.Now(),
			RecentTurns: nil,
		}
	}
	h.Store.Touch(req.SessionID, req.NPC)

	// Append user turn
	ctxObj.RecentTurns = append(ctxObj.RecentTurns, npc.Turn{
		Role: "user",
		Text: req.Message,
	})

	// For now, echo back a simple response
	// In Commit 4, we'll replace this with actual LLM generation
	response := h.generateEchoResponse(persona, req.Message)

	// Send text frame
	if err := conn.WriteJSON(textFrame{
		Type:  "interact.text",
		Delta: response,
	}); err != nil {
		log.Printf("Failed to send text frame: %v", err)
		return
	}

	// Append NPC turn
	ctxObj.RecentTurns = append(ctxObj.RecentTurns, npc.Turn{
		Role: "npc",
		Text: response,
	})

	// Save updated context
	h.Store.Put(req.SessionID, req.NPC, ctxObj)

	// Send done frame
	_ = conn.WriteJSON(textFrame{Type: "interact.done"})
}

// generateEchoResponse creates a placeholder response until LLM integration
func (h *WSHandler) generateEchoResponse(persona registry.Persona, message string) string {
	return persona.Name + " acknowledges: \"" + message + "\""
}
