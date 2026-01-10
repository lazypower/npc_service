package ollama

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"syscall"
	"time"

	"npc_service/internal/llm"
)

// Config holds Ollama client configuration.
type Config struct {
	Endpoint   string // e.g., "http://localhost:11434"
	TimeoutMS  int    // Per-request timeout
	MaxRetries int    // Not used yet, reserved for future
}

// Client implements llm.Client for Ollama's /api/generate endpoint.
type Client struct {
	endpoint   string
	httpClient *http.Client
	timeout    time.Duration
}

// NewClient creates an Ollama client with the given configuration.
func NewClient(cfg Config) *Client {
	return &Client{
		endpoint: strings.TrimSuffix(cfg.Endpoint, "/"),
		httpClient: &http.Client{
			// No timeout at HTTP client level - we use context timeouts
			Timeout: 0,
		},
		timeout: time.Duration(cfg.TimeoutMS) * time.Millisecond,
	}
}

// ollamaRequest is the JSON payload for POST /api/generate.
type ollamaRequest struct {
	Model  string `json:"model"`
	Prompt string `json:"prompt"`
	Stream bool   `json:"stream"`
}

// Generate implements llm.Client.Generate.
func (c *Client) Generate(req llm.GenerateRequest, cb llm.DeltaCallback) error {
	// Create child context with timeout (for detecting model stalls)
	ctx, cancel := context.WithTimeout(req.Ctx, c.timeout)
	defer cancel()

	// Build request payload
	payload := ollamaRequest{
		Model:  req.Target.Name,
		Prompt: req.Prompt,
		Stream: true,
	}

	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("%w: failed to marshal request: %v", ErrServer, err)
	}

	// Create HTTP request
	httpReq, err := http.NewRequestWithContext(ctx, "POST", c.endpoint+"/api/generate", bytes.NewReader(payloadBytes))
	if err != nil {
		return fmt.Errorf("%w: failed to create request: %v", ErrServer, err)
	}

	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "text/event-stream")

	// Execute request
	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return c.classifyError(ctx, req.Ctx, err)
	}
	defer resp.Body.Close()

	// Handle HTTP errors
	if resp.StatusCode != http.StatusOK {
		bodyBytes, _ := io.ReadAll(resp.Body)
		bodyStr := string(bodyBytes)

		switch resp.StatusCode {
		case http.StatusNotFound:
			// Check if it's a "model not found" error
			if strings.Contains(bodyStr, "model") && strings.Contains(bodyStr, "not found") {
				return fmt.Errorf("%w: model %s", ErrModelMissing, req.Target.Name)
			}
			return fmt.Errorf("%w: 404 from Ollama: %s", ErrServer, bodyStr)
		case http.StatusInternalServerError, http.StatusServiceUnavailable, http.StatusBadGateway:
			return fmt.Errorf("%w: HTTP %d from Ollama: %s", ErrServer, resp.StatusCode, bodyStr)
		default:
			return fmt.Errorf("%w: HTTP %d from Ollama: %s", ErrServer, resp.StatusCode, bodyStr)
		}
	}

	// Parse SSE stream
	err = parseSSEStream(resp.Body, cb)
	if err != nil {
		return c.classifyError(ctx, req.Ctx, err)
	}

	return nil
}

// classifyError maps low-level errors to typed error sentinels.
func (c *Client) classifyError(childCtx, parentCtx context.Context, err error) error {
	// If error is already typed, return as-is
	if err == ErrTimeout || err == ErrNetwork || err == ErrServer || err == ErrModelMissing {
		return err
	}

	// If error is already wrapped with one of our error types, return as-is
	if errors.Is(err, ErrTimeout) || errors.Is(err, ErrNetwork) || errors.Is(err, ErrServer) || errors.Is(err, ErrModelMissing) {
		return err
	}

	// Check if error contains deadline exceeded (could be wrapped in url.Error, etc.)
	if errors.Is(err, context.DeadlineExceeded) {
		// Check which context expired
		if childCtx.Err() == context.DeadlineExceeded {
			// Child context timeout - this is a model timeout
			return ErrTimeout
		}
		// Parent context timeout - pass through
		if parentCtx.Err() == context.DeadlineExceeded {
			return parentCtx.Err()
		}
		// Deadline exceeded but unclear which context - default to timeout
		return ErrTimeout
	}

	// Check for context cancellation
	if errors.Is(err, context.Canceled) {
		// Parent was canceled - pass through
		if parentCtx.Err() == context.Canceled {
			return parentCtx.Err()
		}
		// Child was canceled (shouldn't happen unless parent also canceled)
		return childCtx.Err()
	}

	// Double-check context state as fallback
	if childCtx.Err() != nil {
		if childCtx.Err() == context.DeadlineExceeded {
			return ErrTimeout
		}
		if parentCtx.Err() != nil {
			return parentCtx.Err()
		}
		return childCtx.Err()
	}

	if parentCtx.Err() != nil {
		return parentCtx.Err()
	}

	// Network-level errors
	if isNetworkError(err) {
		return fmt.Errorf("%w: %v", ErrNetwork, err)
	}

	// Unknown error - pass through unchanged (could be callback error or other custom error)
	return err
}

// isNetworkError checks if an error is a network-level failure.
func isNetworkError(err error) bool {
	// Exclude deadline exceeded and canceled (those are context errors, not network errors)
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return false
	}

	// Check for syscall errors (ECONNRESET, etc.)
	var opErr *net.OpError
	if errors.As(err, &opErr) {
		// Exclude context errors even when wrapped in OpError
		if errors.Is(opErr.Err, context.DeadlineExceeded) || errors.Is(opErr.Err, context.Canceled) {
			return false
		}
		if opErr.Err == syscall.ECONNRESET || opErr.Err == syscall.ECONNREFUSED {
			return true
		}
	}

	// Check for net.Error (after excluding context errors)
	var netErr net.Error
	if ok := errors.As(err, &netErr); ok {
		// net.Error includes deadline errors, but we've already excluded those above
		// Double-check here just to be sure
		if netErr.Timeout() {
			// This is a timeout - check if it's a context timeout
			if errors.Is(err, context.DeadlineExceeded) {
				return false
			}
		}
		return true
	}

	// Check for EOF (unexpected connection close)
	if err == io.EOF || err == io.ErrUnexpectedEOF {
		return true
	}

	return false
}
