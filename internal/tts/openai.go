package tts

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"

	"npc_service/internal/config"
)

// OpenAIAdapter implements TTSAdapter for OpenAI TTS API.
// This is a basic stub implementation for Phase 8.
// Non-streaming only - streaming support deferred to future phase.
// Stateless and concurrency-safe.
type OpenAIAdapter struct {
	cfg    config.TTSConfig
	client *http.Client
	apiKey string
}

// openaiRequest is the JSON request body sent to OpenAI TTS API
type openaiRequest struct {
	Model string `json:"model"`
	Input string `json:"input"`
	Voice string `json:"voice"`
}

// NewOpenAIAdapter creates a new OpenAI TTS adapter.
func NewOpenAIAdapter(cfg config.TTSConfig) *OpenAIAdapter {
	// Read API key from environment variable
	apiKey := os.Getenv(cfg.OpenAI.APIKeyEnv)

	return &OpenAIAdapter{
		cfg:    cfg,
		apiKey: apiKey,
		client: &http.Client{
			Timeout: 30 * time.Second, // OpenAI default timeout
		},
	}
}

// Synthesize converts text to speech using OpenAI TTS API.
// Returns audio bytes (format depends on OpenAI API response).
// Note: This is a basic implementation - not fully tested in Phase 8.
func (o *OpenAIAdapter) Synthesize(ctx context.Context, text string) ([]byte, error) {
	if text == "" {
		return nil, nil
	}

	if o.apiKey == "" {
		return nil, errors.New("openai api key not configured")
	}

	// Build request body
	reqBody := openaiRequest{
		Model: o.cfg.OpenAI.Model,
		Input: text,
		Voice: o.cfg.OpenAI.Voice,
	}

	bodyBytes, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal openai request: %w", err)
	}

	// Create HTTP request
	url := "https://api.openai.com/v1/audio/speech"
	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, fmt.Errorf("failed to create openai request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+o.apiKey)

	// Execute request
	resp, err := o.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("openai tts request failed: %w", err)
	}
	defer resp.Body.Close()

	// Check HTTP status
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("openai returned status %d", resp.StatusCode)
	}

	// Read full response body
	audioData, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read openai response: %w", err)
	}

	return audioData, nil
}

// Stream is not supported in Phase 8 for OpenAI adapter.
// Returns error immediately.
func (o *OpenAIAdapter) Stream(ctx context.Context, text string) (<-chan StreamChunk, error) {
	ch := make(chan StreamChunk)
	close(ch)
	return ch, errors.New("streaming not supported for OpenAI adapter in Phase 8")
}
