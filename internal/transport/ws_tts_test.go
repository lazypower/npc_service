package transport

import (
	"context"
	"net/http/httptest"
	"npc_service/internal/tts"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestWSTTSHandler_Success(t *testing.T) {
	wavChunk1 := []byte("chunk1")
	wavChunk2 := []byte("chunk2")
	wavChunk3 := []byte("chunk3")

	adapter := &mockTTSAdapter{
		streamFunc: func(ctx context.Context, text string) (<-chan tts.StreamChunk, error) {
			if text != "Hello world" {
				t.Errorf("Stream text = %q, want %q", text, "Hello world")
			}

			ch := make(chan tts.StreamChunk, 3)
			ch <- tts.StreamChunk{Data: wavChunk1}
			ch <- tts.StreamChunk{Data: wavChunk2}
			ch <- tts.StreamChunk{Data: wavChunk3}
			close(ch)
			return ch, nil
		},
	}

	handler := &WSTTSHandler{TTS: adapter}
	server := httptest.NewServer(handler)
	defer server.Close()

	// Connect WebSocket
	wsURL := "ws" + strings.TrimPrefix(server.URL, "http")
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("Failed to dial WebSocket: %v", err)
	}
	defer conn.Close()

	// Send text message
	msg := wsTTSMessage{Text: "Hello world"}
	if err := conn.WriteJSON(msg); err != nil {
		t.Fatalf("Failed to write message: %v", err)
	}

	// Read binary chunks
	var receivedChunks [][]byte
	for i := 0; i < 3; i++ {
		msgType, data, err := conn.ReadMessage()
		if err != nil {
			t.Fatalf("Failed to read chunk %d: %v", i, err)
		}

		if msgType != websocket.BinaryMessage {
			t.Errorf("Chunk %d message type = %d, want %d (binary)", i, msgType, websocket.BinaryMessage)
		}

		receivedChunks = append(receivedChunks, data)
	}

	// Verify chunks
	if len(receivedChunks) != 3 {
		t.Fatalf("Received %d chunks, want 3", len(receivedChunks))
	}

	if string(receivedChunks[0]) != "chunk1" {
		t.Errorf("Chunk 0 = %q, want %q", receivedChunks[0], "chunk1")
	}
	if string(receivedChunks[1]) != "chunk2" {
		t.Errorf("Chunk 1 = %q, want %q", receivedChunks[1], "chunk2")
	}
	if string(receivedChunks[2]) != "chunk3" {
		t.Errorf("Chunk 2 = %q, want %q", receivedChunks[2], "chunk3")
	}

	// Read done message
	var doneResp map[string]bool
	if err := conn.ReadJSON(&doneResp); err != nil {
		t.Fatalf("Failed to read done message: %v", err)
	}

	if !doneResp["done"] {
		t.Errorf("Done message = %v, want {\"done\": true}", doneResp)
	}
}

func TestWSTTSHandler_EmptyText(t *testing.T) {
	adapter := &mockTTSAdapter{}
	handler := &WSTTSHandler{TTS: adapter}
	server := httptest.NewServer(handler)
	defer server.Close()

	// Connect WebSocket
	wsURL := "ws" + strings.TrimPrefix(server.URL, "http")
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("Failed to dial WebSocket: %v", err)
	}
	defer conn.Close()

	// Send empty text
	msg := wsTTSMessage{Text: ""}
	if err := conn.WriteJSON(msg); err != nil {
		t.Fatalf("Failed to write message: %v", err)
	}

	// Should receive error
	var errResp wsTTSError
	if err := conn.ReadJSON(&errResp); err != nil {
		t.Fatalf("Failed to read error: %v", err)
	}

	if !strings.Contains(errResp.Error, "required") {
		t.Errorf("Error message = %q, want to contain %q", errResp.Error, "required")
	}
}

func TestWSTTSHandler_TextTooLong(t *testing.T) {
	adapter := &mockTTSAdapter{}
	handler := &WSTTSHandler{TTS: adapter}
	server := httptest.NewServer(handler)
	defer server.Close()

	// Connect WebSocket
	wsURL := "ws" + strings.TrimPrefix(server.URL, "http")
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("Failed to dial WebSocket: %v", err)
	}
	defer conn.Close()

	// Send text that's too long
	longText := strings.Repeat("a", 5001)
	msg := wsTTSMessage{Text: longText}
	if err := conn.WriteJSON(msg); err != nil {
		t.Fatalf("Failed to write message: %v", err)
	}

	// Should receive error
	var errResp wsTTSError
	if err := conn.ReadJSON(&errResp); err != nil {
		t.Fatalf("Failed to read error: %v", err)
	}

	if !strings.Contains(errResp.Error, "too long") {
		t.Errorf("Error message = %q, want to contain %q", errResp.Error, "too long")
	}
}

func TestWSTTSHandler_StreamError(t *testing.T) {
	adapter := &mockTTSAdapter{
		streamFunc: func(ctx context.Context, text string) (<-chan tts.StreamChunk, error) {
			ch := make(chan tts.StreamChunk, 2)
			ch <- tts.StreamChunk{Data: []byte("chunk1")}
			ch <- tts.StreamChunk{Err: context.Canceled} // Error in stream
			close(ch)
			return ch, nil
		},
	}

	handler := &WSTTSHandler{TTS: adapter}
	server := httptest.NewServer(handler)
	defer server.Close()

	// Connect WebSocket
	wsURL := "ws" + strings.TrimPrefix(server.URL, "http")
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("Failed to dial WebSocket: %v", err)
	}
	defer conn.Close()

	// Send text message
	msg := wsTTSMessage{Text: "Hello"}
	if err := conn.WriteJSON(msg); err != nil {
		t.Fatalf("Failed to write message: %v", err)
	}

	// Read first chunk (should succeed)
	msgType, data, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("Failed to read first chunk: %v", err)
	}

	if msgType != websocket.BinaryMessage {
		t.Errorf("Message type = %d, want %d (binary)", msgType, websocket.BinaryMessage)
	}

	if string(data) != "chunk1" {
		t.Errorf("First chunk = %q, want %q", data, "chunk1")
	}

	// Should receive error after first chunk
	var errResp wsTTSError
	if err := conn.ReadJSON(&errResp); err != nil {
		t.Fatalf("Failed to read error: %v", err)
	}

	if errResp.Error == "" {
		t.Error("Expected error message, got empty string")
	}
}

func TestWSTTSHandler_InvalidJSON(t *testing.T) {
	adapter := &mockTTSAdapter{}
	handler := &WSTTSHandler{TTS: adapter}
	server := httptest.NewServer(handler)
	defer server.Close()

	// Connect WebSocket
	wsURL := "ws" + strings.TrimPrefix(server.URL, "http")
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("Failed to dial WebSocket: %v", err)
	}
	defer conn.Close()

	// Send invalid JSON
	if err := conn.WriteMessage(websocket.TextMessage, []byte("invalid json")); err != nil {
		t.Fatalf("Failed to write message: %v", err)
	}

	// Should receive error
	var errResp wsTTSError
	if err := conn.ReadJSON(&errResp); err != nil {
		t.Fatalf("Failed to read error: %v", err)
	}

	if !strings.Contains(errResp.Error, "Invalid JSON") {
		t.Errorf("Error message = %q, want to contain %q", errResp.Error, "Invalid JSON")
	}
}

func TestWSTTSHandler_LargeStream(t *testing.T) {
	// Generate many chunks to test buffering
	const chunkCount = 50

	adapter := &mockTTSAdapter{
		streamFunc: func(ctx context.Context, text string) (<-chan tts.StreamChunk, error) {
			ch := make(chan tts.StreamChunk, chunkCount)
			for i := 0; i < chunkCount; i++ {
				data := []byte{byte(i)}
				ch <- tts.StreamChunk{Data: data}
			}
			close(ch)
			return ch, nil
		},
	}

	handler := &WSTTSHandler{TTS: adapter}
	server := httptest.NewServer(handler)
	defer server.Close()

	// Connect WebSocket
	wsURL := "ws" + strings.TrimPrefix(server.URL, "http")
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("Failed to dial WebSocket: %v", err)
	}
	defer conn.Close()

	// Send text message
	msg := wsTTSMessage{Text: "Large text"}
	if err := conn.WriteJSON(msg); err != nil {
		t.Fatalf("Failed to write message: %v", err)
	}

	// Read all chunks
	receivedCount := 0
	for i := 0; i < chunkCount; i++ {
		msgType, _, err := conn.ReadMessage()
		if err != nil {
			t.Fatalf("Failed to read chunk %d: %v", i, err)
		}

		if msgType != websocket.BinaryMessage {
			t.Errorf("Chunk %d message type = %d, want %d (binary)", i, msgType, websocket.BinaryMessage)
		}

		receivedCount++
	}

	if receivedCount != chunkCount {
		t.Errorf("Received %d chunks, want %d", receivedCount, chunkCount)
	}

	// Read done message
	var doneResp map[string]bool
	if err := conn.ReadJSON(&doneResp); err != nil {
		t.Fatalf("Failed to read done message: %v", err)
	}

	if !doneResp["done"] {
		t.Errorf("Done message = %v, want {\"done\": true}", doneResp)
	}
}

func TestWSTTSHandler_EmptyChunksSkipped(t *testing.T) {
	adapter := &mockTTSAdapter{
		streamFunc: func(ctx context.Context, text string) (<-chan tts.StreamChunk, error) {
			ch := make(chan tts.StreamChunk, 5)
			ch <- tts.StreamChunk{Data: []byte("chunk1")}
			ch <- tts.StreamChunk{Data: []byte{}} // Empty chunk
			ch <- tts.StreamChunk{Data: nil}      // Nil chunk
			ch <- tts.StreamChunk{Data: []byte("chunk2")}
			close(ch)
			return ch, nil
		},
	}

	handler := &WSTTSHandler{TTS: adapter}
	server := httptest.NewServer(handler)
	defer server.Close()

	// Connect WebSocket
	wsURL := "ws" + strings.TrimPrefix(server.URL, "http")
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("Failed to dial WebSocket: %v", err)
	}
	defer conn.Close()

	// Send text message
	msg := wsTTSMessage{Text: "Hello"}
	if err := conn.WriteJSON(msg); err != nil {
		t.Fatalf("Failed to write message: %v", err)
	}

	// Should only receive 2 non-empty chunks
	var chunks [][]byte
	
	// Set read deadline to avoid hanging
	conn.SetReadDeadline(time.Now().Add(1 * time.Second))

	for {
		msgType, data, err := conn.ReadMessage()
		if err != nil {
			// Timeout or connection closed - check if we got done message
			break
		}

		if msgType == websocket.BinaryMessage {
			chunks = append(chunks, data)
		} else if msgType == websocket.TextMessage {
			// Done message
			break
		}
	}

	if len(chunks) != 2 {
		t.Errorf("Received %d non-empty chunks, want 2", len(chunks))
	}

	if string(chunks[0]) != "chunk1" {
		t.Errorf("Chunk 0 = %q, want %q", chunks[0], "chunk1")
	}
	if string(chunks[1]) != "chunk2" {
		t.Errorf("Chunk 1 = %q, want %q", chunks[1], "chunk2")
	}
}
