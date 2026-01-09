// internal/transport/ws.go
package transport

import (
	"encoding/json"
	"log"
	"net/http"
	"time"

	"github.com/gorilla/websocket"

	"npc_service/internal/brain"
	"npc_service/internal/contextstore"
	"npc_service/internal/npc"
	"npc_service/internal/registry"
	"npc_service/internal/tts"
)

// WSHandler handles WebSocket connections for NPC interactions
type WSHandler struct {
	Store contextstore.Store
	Reg   registry.Registry
	Brain brain.Brain
	TTS   tts.Streamer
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

	// Generate LLM response with streaming
	ctx := r.Context()
	var fullResponse string
	var generationErr error

	generationErr = h.Brain.Generate(ctx, persona, ctxObj, req.Message, func(delta string) error {
		// 1. Send text frame
		if err := conn.WriteJSON(textFrame{
			Type:  "interact.text",
			Delta: delta,
		}); err != nil {
			return err
		}

		// 2. Stream audio chunks if requested
		if req.StreamAudio {
			_ = h.TTS.Stream(ctx, delta, func(audioChunk []byte) error {
				// Send binary frame
				return conn.WriteMessage(websocket.BinaryMessage, audioChunk)
			})
		}

		// 3. Accumulate full response
		fullResponse += delta
		return nil
	})

	// Only save context if LLM generation succeeded
	// Per spec: LLM timeout should NOT save to context
	if generationErr == nil && fullResponse != "" {
		ctxObj.RecentTurns = append(ctxObj.RecentTurns, npc.Turn{
			Role: "npc",
			Text: fullResponse,
		})
		h.Store.Put(req.SessionID, req.NPC, ctxObj)
	} else if generationErr != nil {
		log.Printf("LLM generation error: %v", generationErr)
	}

	// Send done frame
	_ = conn.WriteJSON(textFrame{Type: "interact.done"})
}
