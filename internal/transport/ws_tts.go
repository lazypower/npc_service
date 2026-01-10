// internal/transport/ws_tts.go
package transport

import (
	"log"
	"net/http"

	"github.com/gorilla/websocket"

	"npc_service/internal/tts"
)

// WSTTSHandler handles WebSocket connections for streaming TTS.
// Endpoint: ws://host/tts/stream
type WSTTSHandler struct {
	TTS tts.TTSAdapter
}

type wsTTSMessage struct {
	Text string `json:"text"`
}

type wsTTSError struct {
	Error string `json:"error"`
}

var ttsUpgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

// ServeHTTP upgrades to WebSocket and handles TTS streaming
func (h *WSTTSHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// Upgrade to WebSocket
	conn, err := ttsUpgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("WebSocket upgrade failed: %v", err)
		return
	}
	defer conn.Close()

	// Read text message from client
	var msg wsTTSMessage
	if err := conn.ReadJSON(&msg); err != nil {
		log.Printf("Failed to read TTS message: %v", err)
		h.sendError(conn, "Invalid JSON")
		return
	}

	// Validate text
	if msg.Text == "" {
		h.sendError(conn, "Text is required")
		return
	}

	// Check text length (max 5000 chars for safety)
	if len(msg.Text) > 5000 {
		h.sendError(conn, "Text too long (max 5000 characters)")
		return
	}

	// Stream audio chunks
	ctx := r.Context()
	ch, err := h.TTS.Stream(ctx, msg.Text)
	if err != nil {
		log.Printf("TTS stream failed: %v", err)
		h.sendError(conn, "TTS stream failed")
		return
	}

	// Read chunks from channel and send as binary frames
	for chunk := range ch {
		if chunk.Err != nil {
			log.Printf("TTS chunk error: %v", chunk.Err)
			h.sendError(conn, "TTS synthesis error")
			return
		}

		if len(chunk.Data) > 0 {
			if err := conn.WriteMessage(websocket.BinaryMessage, chunk.Data); err != nil {
				log.Printf("Failed to write audio chunk: %v", err)
				return
			}
		}
	}

	// Send completion message (done)
	doneMsg := map[string]bool{"done": true}
	if err := conn.WriteJSON(doneMsg); err != nil {
		log.Printf("Failed to write done message: %v", err)
	}
}

// sendError sends an error message as JSON text frame
func (h *WSTTSHandler) sendError(conn *websocket.Conn, message string) {
	errMsg := wsTTSError{Error: message}
	_ = conn.WriteJSON(errMsg)
}
