// internal/transport/http.go
package transport

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"time"

	"npc_service/internal/contextstore"
	"npc_service/internal/executor"
	"npc_service/internal/npc"
	"npc_service/internal/registry"
	"npc_service/internal/router"
)

// HTTPHandler handles HTTP POST requests for NPC interactions
type HTTPHandler struct {
	Store    contextstore.Store
	Reg      registry.Registry
	Router   router.Router
	Executor executor.Executor
	// TTS       tts.Streamer // TODO Phase 8: Replace with tts.TTSAdapter
	AudioDir  string // Directory to store audio files
	ServerURL string // Base URL for audio file access
}

type httpRequest struct {
	NPC       string `json:"npc"`
	SessionID string `json:"session_id"`
	Message   string `json:"message"`
}

type httpResponse struct {
	NPC       string  `json:"npc"`
	SessionID string  `json:"session_id"`
	Text      string  `json:"text"`
	AudioURL  *string `json:"audio_url,omitempty"`
}

// ServeHTTP handles POST /v1/interact
func (h *HTTPHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// Parse request
	var req httpRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}

	// Validate NPC exists
	persona, ok := h.Reg.Get(req.NPC)
	if !ok {
		http.Error(w, "Unknown NPC", http.StatusNotFound)
		return
	}

	// Fetch or create session context
	ctxObj, ok := h.Store.Get(req.SessionID, req.NPC)
	if !ok {
		ctxObj = &npc.SessionContext{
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

	// Plan the route
	plan, err := h.Router.Plan(router.RouteRequest{
		PersonaID: req.NPC,
		SessionID: req.SessionID,
	})
	if err != nil {
		log.Printf("Route planning failed for %s: %v", req.NPC, err)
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
		UserMessage: req.Message,
		DeltaCallback: func(delta string) error {
			fullResponse += delta
			return nil
		},
	})

	// Prepare response
	resp := httpResponse{
		NPC:       req.NPC,
		SessionID: req.SessionID,
		Text:      fullResponse,
	}

	// Only save context if LLM generation succeeded
	if err == nil && fullResponse != "" {
		ctxObj.RecentTurns = append(ctxObj.RecentTurns, npc.Turn{
			Role: "npc",
			Text: fullResponse,
		})
		h.Store.Put(req.SessionID, req.NPC, ctxObj)

		// Optionally generate TTS audio file (disabled until Phase 8 Step 12)
		// if audioURL, err := h.generateAudioFile(ctx, req.NPC, req.SessionID, fullResponse); err == nil {
		// 	resp.AudioURL = &audioURL
		// }
	} else if err != nil {
		log.Printf("HTTP LLM generation error: %v", err)
	}

	// Send JSON response
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}

// generateAudioFile creates an audio file from text and returns the URL
// TODO Phase 8 Step 12: Reimplement with tts.TTSAdapter
func (h *HTTPHandler) generateAudioFile(ctx context.Context, npcID, sessionID, text string) (string, error) {
	return "", fmt.Errorf("TTS not yet integrated in Phase 8")

	// Old implementation commented out - will be replaced in Step 12
	// // Ensure audio directory exists
	// if h.AudioDir == "" {
	// 	return "", fmt.Errorf("audio directory not configured")
	// }
	//
	// if err := os.MkdirAll(h.AudioDir, 0755); err != nil {
	// 	return "", fmt.Errorf("failed to create audio directory: %w", err)
	// }
	//
	// // Generate filename
	// timestamp := time.Now().Unix()
	// filename := fmt.Sprintf("%s-%s-%d.pcm", npcID, sessionID, timestamp)
	// filepath := filepath.Join(h.AudioDir, filename)
	//
	// // Buffer audio data
	// var audioBuffer bytes.Buffer
	// err := h.TTS.Stream(ctx, text, func(chunk []byte) error {
	// 	_, err := audioBuffer.Write(chunk)
	// 	return err
	// })
	//
	// if err != nil || audioBuffer.Len() == 0 {
	// 	return "", fmt.Errorf("TTS generation failed or empty")
	// }
	//
	// // Write to file
	// if err := os.WriteFile(filepath, audioBuffer.Bytes(), 0644); err != nil {
	// 	return "", fmt.Errorf("failed to write audio file: %w", err)
	// }
	//
	// // Return URL
	// url := h.ServerURL + "/audio/" + filename
	// return url, nil
}
