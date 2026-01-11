// internal/transport/npc_message.go
package transport

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"time"

	"npc_service/internal/contextstore"
	"npc_service/internal/executor"
	"npc_service/internal/npc"
	"npc_service/internal/registry"
	"npc_service/internal/router"
	"npc_service/internal/tts"
)

// NPCMessageHandler handles the simplified POST /npc/message endpoint
type NPCMessageHandler struct {
	Store    contextstore.Store
	Reg      registry.Registry
	Router   router.Router
	Executor executor.Executor
	TTS      tts.TTSAdapter
}

type npcMessageRequest struct {
	SessionID string `json:"session_id"`
	Text      string `json:"text"`
}

type npcMessageResponse struct {
	Text  string `json:"text"`
	Audio []byte `json:"audio"` // null or wav bytes
}

// ServeHTTP handles POST /npc/message
func (h *NPCMessageHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// Parse request
	var req npcMessageRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}

	// Validate required fields
	if req.SessionID == "" {
		http.Error(w, "session_id is required", http.StatusBadRequest)
		return
	}
	if req.Text == "" {
		http.Error(w, "text is required", http.StatusBadRequest)
		return
	}

	// Use first available NPC (or make it configurable via query param)
	// For now, we'll use the first NPC in the registry
	personas := h.Reg.List()
	if len(personas) == 0 {
		http.Error(w, "No NPCs available", http.StatusInternalServerError)
		return
	}
	npcID := personas[0].ID
	persona := personas[0]

	// Fetch or create session context
	ctxObj, ok := h.Store.Get(req.SessionID, npcID)
	if !ok {
		ctxObj = &npc.SessionContext{
			NPCID:       npcID,
			LastSeen:    time.Now(),
			RecentTurns: nil,
		}
	}
	h.Store.Touch(req.SessionID, npcID)

	// Append user turn
	ctxObj.RecentTurns = append(ctxObj.RecentTurns, npc.Turn{
		Role: "user",
		Text: req.Text,
	})

	// Plan the route
	plan, err := h.Router.Plan(router.RouteRequest{
		PersonaID: npcID,
		SessionID: req.SessionID,
	})
	if err != nil {
		log.Printf("Route planning failed for %s: %v", npcID, err)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	// Generate LLM response (buffered, non-streaming)
	ctx := r.Context()
	var fullResponse string

	fullResponse, err = h.Executor.Execute(ctx, executor.ExecuteRequest{
		Plan:        plan,
		Persona:     persona,
		Session:     ctxObj,
		SessionID:   req.SessionID,
		UserMessage: req.Text,
		DeltaCallback: func(delta string) error {
			fullResponse += delta
			return nil
		},
	})

	if err != nil {
		log.Printf("LLM generation error: %v", err)
		http.Error(w, "Failed to generate response", http.StatusInternalServerError)
		return
	}

	// Only save context if LLM generation succeeded
	if fullResponse != "" {
		ctxObj.RecentTurns = append(ctxObj.RecentTurns, npc.Turn{
			Role: "npc",
			Text: fullResponse,
		})
		h.Store.Put(req.SessionID, npcID, ctxObj)
	}

	// Prepare response
	resp := npcMessageResponse{
		Text:  fullResponse,
		Audio: nil,
	}

	// Generate TTS audio if adapter is available
	if h.TTS != nil {
		audioBytes, err := h.generateAudio(ctx, fullResponse)
		if err != nil {
			log.Printf("TTS generation failed: %v (continuing without audio)", err)
		} else {
			resp.Audio = audioBytes
		}
	}

	// Send JSON response
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}

// generateAudio creates WAV audio from text
func (h *NPCMessageHandler) generateAudio(ctx context.Context, text string) ([]byte, error) {
	return h.TTS.Synthesize(ctx, text)
}
