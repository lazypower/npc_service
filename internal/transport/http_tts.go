// internal/transport/http_tts.go
package transport

import (
	"encoding/json"
	"log"
	"net/http"

	"npc_service/internal/tts"
)

// HTTPTTSHandler handles HTTP POST requests for TTS synthesis.
// Endpoint: POST /tts/text
type HTTPTTSHandler struct {
	TTS tts.TTSAdapter
}

type httpTTSRequest struct {
	Text   string `json:"text"`
	Stream bool   `json:"stream"` // Ignored in HTTP (always non-streaming)
}

// ServeHTTP handles POST /tts/text
func (h *HTTPTTSHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// Parse request
	var req httpTTSRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}

	// Validate text
	if req.Text == "" {
		http.Error(w, "Text is required", http.StatusBadRequest)
		return
	}

	// Check text length (max 5000 chars for safety)
	if len(req.Text) > 5000 {
		http.Error(w, "Text too long (max 5000 characters)", http.StatusBadRequest)
		return
	}

	// Synthesize audio
	ctx := r.Context()
	wavData, err := h.TTS.Synthesize(ctx, req.Text)
	if err != nil {
		log.Printf("TTS synthesis failed: %v", err)
		http.Error(w, "TTS synthesis failed", http.StatusInternalServerError)
		return
	}

	if len(wavData) == 0 {
		http.Error(w, "TTS returned empty audio", http.StatusInternalServerError)
		return
	}

	// Return WAV audio
	w.Header().Set("Content-Type", "audio/wav")
	w.WriteHeader(http.StatusOK)
	w.Write(wavData)
}
