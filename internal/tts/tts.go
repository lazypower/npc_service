// internal/tts/tts.go
package tts

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"npc_service/internal/config"
)

// BinaryWriter is called for each audio chunk
type BinaryWriter func([]byte) error

// Streamer handles text-to-speech streaming
type Streamer interface {
	Stream(ctx context.Context, text string, write BinaryWriter) error
}

type ttsStreamer struct {
	cfg    config.TTSConfig
	client *http.Client
}

type ttsRequest struct {
	Text   string `json:"text"`
	Format string `json:"format,omitempty"`
}

// New creates a new TTS streamer
func New(cfg config.TTSConfig) Streamer {
	return &ttsStreamer{
		cfg: cfg,
		client: &http.Client{
			Timeout: time.Duration(cfg.TimeoutMs) * time.Millisecond,
		},
	}
}

// Stream sends text to TTS service and streams audio chunks back
func (t *ttsStreamer) Stream(parent context.Context, text string, write BinaryWriter) error {
	// If TTS is disabled, silently skip
	if !t.cfg.Enabled {
		return nil
	}

	// Skip empty text
	if text == "" {
		return nil
	}

	ctx, cancel := context.WithTimeout(parent, time.Duration(t.cfg.TimeoutMs)*time.Millisecond)
	defer cancel()

	// Prepare request
	reqBody := ttsRequest{
		Text:   text,
		Format: t.cfg.Format,
	}

	bodyBytes, err := json.Marshal(reqBody)
	if err != nil {
		return fmt.Errorf("failed to marshal TTS request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", t.cfg.Endpoint+"/tts", bytes.NewReader(bodyBytes))
	if err != nil {
		return fmt.Errorf("failed to create TTS request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	// Execute request
	resp, err := t.client.Do(req)
	if err != nil {
		// Timeout or connection error - gracefully degrade (no audio)
		return nil
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		// TTS service error - gracefully degrade
		return nil
	}

	// Stream audio in chunks
	return t.streamAudio(resp.Body, write)
}

// streamAudio reads audio data and sends it in chunks
func (t *ttsStreamer) streamAudio(body io.Reader, write BinaryWriter) error {
	buf := make([]byte, t.cfg.ChunkSize)

	for {
		n, err := body.Read(buf)
		if n > 0 {
			// Send chunk (may be smaller than ChunkSize)
			chunk := make([]byte, n)
			copy(chunk, buf[:n])

			if writeErr := write(chunk); writeErr != nil {
				return writeErr
			}
		}

		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("failed to read audio: %w", err)
		}
	}

	return nil
}
