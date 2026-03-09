// internal/transport/ws.go
package transport

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/gorilla/websocket"

	"npc_service/internal/contextstore"
	"npc_service/internal/executor"
	"npc_service/internal/npc"
	"npc_service/internal/registry"
	"npc_service/internal/router"
	"npc_service/internal/tts"
)

// WSHandler handles WebSocket connections for NPC interactions
type WSHandler struct {
	Store    contextstore.Store
	Reg      registry.Registry
	Router   router.Router
	Executor executor.Executor
	TTS      tts.TTSAdapter
}

type interactRequest struct {
	Type        string `json:"type"`
	NPC         string `json:"npc"`
	SessionID   string `json:"session_id"`
	Message     string `json:"message"`
	StreamAudio bool   `json:"stream_audio"`
}

type textFrame struct {
	Type  string `json:"type"` // "interact.text" | "interact.done" | "error"
	Delta string `json:"delta,omitempty"`
	Code  string `json:"code,omitempty"`
	Msg   string `json:"message,omitempty"`
}

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

// Validation errors
var (
	ErrInvalidRequestType = errors.New("request type must be 'interact.request'")
	ErrMissingNPCField    = errors.New("missing 'npc' field")
	ErrMissingSessionID   = errors.New("missing 'session_id' field")
	ErrMissingMessage     = errors.New("missing 'message' field")
)

// ValidateInteractRequest validates the interact request payload.
// Returns a structured error suitable for client consumption.
func ValidateInteractRequest(req *interactRequest) error {
	if req.Type != "interact.request" {
		return ErrInvalidRequestType
	}
	if req.NPC == "" {
		return ErrMissingNPCField
	}
	if req.SessionID == "" {
		return ErrMissingSessionID
	}
	if req.Message == "" {
		return ErrMissingMessage
	}
	return nil
}

// ServeHTTP handles WebSocket upgrade and message processing.
// Maintains a persistent connection for multiple request/response cycles.
// Only exits when the client disconnects or the connection is broken.
func (h *WSHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// 1. DECODE: Upgrade to WebSocket
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("WebSocket upgrade failed: %v", err)
		return
	}
	defer conn.Close()

	// TODO: Add connection lifecycle management (ping/pong, read deadline, graceful shutdown)

	ctx := r.Context()

	// 2. PERSISTENT LOOP: Handle multiple sequential interact.request messages
	// The WebSocket stays alive until the client disconnects or an error occurs
	for {
		// 3. DECODE: Read and unmarshal request
		req, err := h.decodeRequest(conn)
		if err != nil {
			// Check if it's a WebSocket close or network error vs JSON decode error
			if websocket.IsCloseError(err, websocket.CloseGoingAway, websocket.CloseNormalClosure, websocket.CloseAbnormalClosure) {
				log.Printf("WebSocket closed: %v", err)
				return
			}

			// JSON decode error - send error frame and keep connection alive
			h.sendError(conn, "BAD_REQUEST", "invalid interact.request")
			continue
		}

		// 4. VALIDATE: Check request fields and NPC existence
		if err := ValidateInteractRequest(&req); err != nil {
			h.sendError(conn, "BAD_REQUEST", err.Error())
			// Don't close connection - let client retry with valid request
			continue
		}

		persona, ok := h.Reg.Get(req.NPC)
		if !ok {
			h.sendError(conn, "NPC_NOT_FOUND", "Unknown entity in this realm.")
			// Don't close connection - let client retry with different NPC
			continue
		}

		// 5. ORCHESTRATE: Prepare session context
		ctxObj := h.prepareSessionContext(req.SessionID, req.NPC, req.Message)

		// 6. STREAM: Generate and stream response
		fullResponse, generationErr := h.streamResponse(ctx, conn, req, persona, ctxObj)

		// 7. ORCHESTRATE: Save successful responses to context
		// NOTE: Turns are appended by executor, not here, to avoid duplication
		if generationErr == nil && fullResponse != "" {
			h.Store.Put(req.SessionID, req.NPC, ctxObj)
		} else if generationErr != nil {
			log.Printf("LLM generation error: %v", generationErr)
			// Don't close connection - error might be recoverable
		}

		// 8. TTS: Synthesize audio and send as binary frame if requested
		if req.StreamAudio && generationErr == nil && fullResponse != "" {
			h.synthesizeAndSend(ctx, conn, persona, fullResponse)
		}

		// 9. STREAM: Send completion frame for this turn
		if err := conn.WriteJSON(textFrame{Type: "interact.done"}); err != nil {
			// Write error - connection is broken, exit
			log.Printf("Failed to send interact.done: %v", err)
			return
		}

		// Loop continues - ready for next interact.request from client
	}
}

// decodeRequest reads and unmarshals the interact.request from the WebSocket.
func (h *WSHandler) decodeRequest(conn *websocket.Conn) (interactRequest, error) {
	var req interactRequest

	// Read only text frames — safe for JSON
	msgType, data, err := conn.ReadMessage()
	if err != nil {
		// True disconnects
		if websocket.IsCloseError(err,
			websocket.CloseNormalClosure,
			websocket.CloseGoingAway,
			websocket.CloseAbnormalClosure) {
			return req, err
		}

		// Other errors are recoverable (e.g. ping/pong/empty frames)
		log.Printf("Recoverable WS frame error: %v", err)
		return req, fmt.Errorf("retry")
	}

	if msgType != websocket.TextMessage {
		// ignore non-text messages
		return req, fmt.Errorf("retry")
	}

	if err := json.Unmarshal(data, &req); err != nil {
		return req, err
	}

	return req, nil
}

// prepareSessionContext fetches or creates a session.
// NOTE: User turn is appended by executor, not here, to avoid duplication.
func (h *WSHandler) prepareSessionContext(sessionID, npcID, userMessage string) *npc.SessionContext {
	ctxObj, ok := h.Store.Get(sessionID, npcID)
	if !ok {
		ctxObj = &npc.SessionContext{
			NPCID:       npcID,
			LastSeen:    time.Now(),
			RecentTurns: nil,
		}
	}
	h.Store.Touch(sessionID, npcID)

	return ctxObj
}

// streamResponse generates the LLM response and streams text/audio frames.
// Returns the full response text and any generation error.
func (h *WSHandler) streamResponse(
	ctx context.Context,
	conn *websocket.Conn,
	req interactRequest,
	persona registry.Persona,
	ctxObj *npc.SessionContext,
) (string, error) {
	// Plan the route
	plan, err := h.Router.Plan(router.RouteRequest{
		PersonaID: req.NPC,
		SessionID: req.SessionID,
	})
	if err != nil {
		return "", err
	}

	var fullResponse string

	fullResponse, err = h.Executor.Execute(ctx, executor.ExecuteRequest{
		Plan:        plan,
		Persona:     persona,
		Session:     ctxObj,
		SessionID:   req.SessionID,
		UserMessage: req.Message,
		DeltaCallback: func(delta string) error {
			// 1. Send text delta
			if err := conn.WriteJSON(textFrame{
				Type:  "interact.text",
				Delta: delta,
			}); err != nil {
				// TODO: Distinguish between client disconnect vs server error
				return err
			}

			// 2. Accumulate full response
			fullResponse += delta

			// TODO: Check ctx.Done() here to stop streaming early on cancellation
			return nil
		},
	})

	return fullResponse, err
}

// synthesizeAndSend generates TTS audio for the full response and sends it as a binary WebSocket frame.
func (h *WSHandler) synthesizeAndSend(ctx context.Context, conn *websocket.Conn, persona registry.Persona, text string) {
	if h.TTS == nil || persona.Voice == "" {
		return
	}

	adapter := h.adapterForPersona(persona)
	audioBytes, err := adapter.Synthesize(ctx, text)
	if err != nil {
		log.Printf("TTS synthesis failed for %s: %v (continuing without audio)", persona.ID, err)
		return
	}

	if err := conn.WriteMessage(websocket.BinaryMessage, audioBytes); err != nil {
		log.Printf("Failed to send audio frame: %v", err)
	}
}

// adapterForPersona returns a TTS adapter configured for the given NPC's voice settings.
func (h *WSHandler) adapterForPersona(persona registry.Persona) tts.TTSAdapter {
	if fish, ok := h.TTS.(*tts.FishAdapter); ok {
		return fish.WithVoice(persona.Voice, persona.VoiceSpeed, persona.VoicePitch)
	}
	return h.TTS
}

// sendError writes an error frame to the WebSocket connection.
func (h *WSHandler) sendError(conn *websocket.Conn, code, message string) {
	_ = conn.WriteJSON(textFrame{
		Type: "error",
		Code: code,
		Msg:  message,
	})
}
