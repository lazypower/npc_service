package tts

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"npc_service/internal/config"
)

// Kokoro-specific errors
var (
	ErrKokoroTimeout     = errors.New("kokoro tts timeout")
	ErrKokoroUnavailable = errors.New("kokoro service unavailable")
	ErrInvalidWAV        = errors.New("invalid wav response")
)

// KokoroAdapter implements TTSAdapter for Kokoro FastAPI service.
// Stateless and concurrency-safe - each request uses local variables only.
type KokoroAdapter struct {
	cfg    config.TTSConfig
	client *http.Client
}

// kokoroRequest is the JSON request body sent to Kokoro API
type kokoroRequest struct {
	Text   string `json:"text"`
	Voice  string `json:"voice"`
	Format string `json:"format"`
}

// NewKokoroAdapter creates a new Kokoro TTS adapter.
func NewKokoroAdapter(cfg config.TTSConfig) *KokoroAdapter {
	timeout := 10 * time.Second
	if cfg.Kokoro.TimeoutS > 0 {
		timeout = time.Duration(cfg.Kokoro.TimeoutS) * time.Second
	}

	return &KokoroAdapter{
		cfg: cfg,
		client: &http.Client{
			Timeout: timeout,
		},
	}
}

// Synthesize converts text to speech using Kokoro and returns the complete WAV audio.
// This is a non-streaming implementation that waits for the full response.
func (k *KokoroAdapter) Synthesize(ctx context.Context, text string) ([]byte, error) {
	if text == "" {
		return nil, nil
	}

	// Build request body
	reqBody := kokoroRequest{
		Text:   text,
		Voice:  k.cfg.Voice,
		Format: "wav",
	}

	bodyBytes, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal kokoro request: %w", err)
	}

	// Create HTTP request
	url := k.cfg.Kokoro.BaseURL + "/tts"
	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, fmt.Errorf("failed to create kokoro request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	// Execute request
	resp, err := k.client.Do(req)
	if err != nil {
		// Check if timeout
		if ctx.Err() == context.DeadlineExceeded {
			return nil, ErrKokoroTimeout
		}
		return nil, fmt.Errorf("%w: %v", ErrKokoroUnavailable, err)
	}
	defer resp.Body.Close()

	// Check HTTP status
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("kokoro returned status %d", resp.StatusCode)
	}

	// Read full response body
	wavData, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read kokoro response: %w", err)
	}

	// Basic WAV validation (check RIFF header)
	if len(wavData) < 44 || string(wavData[0:4]) != "RIFF" {
		return nil, ErrInvalidWAV
	}

	return wavData, nil
}

// Stream converts text to speech using Kokoro and streams WAV chunks on a channel.
// The returned channel is closed when synthesis completes or fails.
// If an error occurs, the last chunk will have Err set.
func (k *KokoroAdapter) Stream(ctx context.Context, text string) (<-chan StreamChunk, error) {
	ch := make(chan StreamChunk, 8) // Buffered to avoid blocking

	if text == "" {
		close(ch)
		return ch, nil
	}

	// Build request body
	reqBody := kokoroRequest{
		Text:   text,
		Voice:  k.cfg.Voice,
		Format: "wav",
	}

	bodyBytes, err := json.Marshal(reqBody)
	if err != nil {
		close(ch)
		return ch, fmt.Errorf("failed to marshal kokoro request: %w", err)
	}

	// Create HTTP request
	url := k.cfg.Kokoro.BaseURL + "/tts"
	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(bodyBytes))
	if err != nil {
		close(ch)
		return ch, fmt.Errorf("failed to create kokoro request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	// Execute request in goroutine
	go func() {
		defer close(ch)

		resp, err := k.client.Do(req)
		if err != nil {
			// Check if timeout
			if ctx.Err() == context.DeadlineExceeded {
				ch <- StreamChunk{Err: ErrKokoroTimeout}
			} else {
				ch <- StreamChunk{Err: fmt.Errorf("%w: %v", ErrKokoroUnavailable, err)}
			}
			return
		}
		defer resp.Body.Close()

		// Check HTTP status
		if resp.StatusCode != http.StatusOK {
			ch <- StreamChunk{Err: fmt.Errorf("kokoro returned status %d", resp.StatusCode)}
			return
		}

		// Stream audio in 4KB chunks
		buf := make([]byte, 4096)
		for {
			// Check context cancellation
			select {
			case <-ctx.Done():
				ch <- StreamChunk{Err: ctx.Err()}
				return
			default:
			}

			n, err := resp.Body.Read(buf)
			if n > 0 {
				// Send chunk (copy to avoid data race)
				chunk := make([]byte, n)
				copy(chunk, buf[:n])
				ch <- StreamChunk{Data: chunk}
			}

			if err == io.EOF {
				// Normal end of stream
				return
			}
			if err != nil {
				ch <- StreamChunk{Err: fmt.Errorf("failed to read kokoro stream: %w", err)}
				return
			}
		}
	}()

	return ch, nil
}
