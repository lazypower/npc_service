// internal/transport/npc_message.go
package transport

import (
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
	NPCID     string `json:"npc_id"`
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
	if req.NPCID == "" {
		http.Error(w, "npc_id is required", http.StatusBadRequest)
		return
	}
	if req.Text == "" {
		http.Error(w, "text is required", http.StatusBadRequest)
		return
	}

	// Look up the requested NPC
	persona, ok := h.Reg.Get(req.NPCID)
	if !ok {
		http.Error(w, "NPC not found: "+req.NPCID, http.StatusNotFound)
		return
	}
	npcID := persona.ID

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

	// NOTE: User turn is appended by executor, not here, to avoid duplication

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

	// Save context if LLM generation succeeded
	// NOTE: Turns are appended by executor, not here, to avoid duplication
	if fullResponse != "" {
		h.Store.Put(req.SessionID, npcID, ctxObj)
	}

	// Prepare response
	resp := npcMessageResponse{
		Text:  fullResponse,
		Audio: nil,
	}

	// Generate TTS audio if adapter is available and NPC has a voice
	if h.TTS != nil && persona.Voice != "" {
		adapter := h.adapterForPersona(persona)
		audioBytes, err := adapter.Synthesize(ctx, fullResponse)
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

// adapterForPersona returns a TTS adapter configured for the given NPC's voice settings.
// If the adapter supports per-voice cloning (Fish), it returns a clone with the NPC's
// voice, speed, and pitch. Otherwise returns the base adapter.
func (h *NPCMessageHandler) adapterForPersona(persona registry.Persona) tts.TTSAdapter {
	if fish, ok := h.TTS.(*tts.FishAdapter); ok {
		return fish.WithVoice(persona.Voice, persona.VoiceSpeed, persona.VoicePitch)
	}
	return h.TTS
}
