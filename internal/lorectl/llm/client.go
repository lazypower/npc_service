package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"time"
)

// LLMClient interface for dependency injection
type LLMClient interface {
	Generate(ctx context.Context, prompt string) (string, error)
}

// Client represents an LLM backend client
type Client struct {
	BaseURL     string
	Model       string
	APIKey      string
	Temperature float64
	Seed        *int
	HTTPClient  *http.Client
	Debug       bool
}

var _ LLMClient = (*Client)(nil)

// Config holds LLM configuration
type Config struct {
	BaseURL     string
	Model       string
	APIKey      string
	Timeout     time.Duration
	Debug       bool
	Temperature float64
	Seed        *int
}

// NewClient creates a new LLM client
func NewClient(cfg Config) *Client {
	if cfg.Timeout == 0 {
		cfg.Timeout = 60 * time.Second
	}

	return &Client{
		BaseURL:     cfg.BaseURL,
		Model:       cfg.Model,
		APIKey:      cfg.APIKey,
		Temperature: cfg.Temperature,
		Seed:        cfg.Seed,
		Debug:       cfg.Debug,
		HTTPClient: &http.Client{
			Timeout: cfg.Timeout,
		},
	}
}

// GenerateOptions represents Ollama's options object
type GenerateOptions struct {
	Temperature float64 `json:"temperature"`
	TopP        float64 `json:"top_p"`
	Seed        *int    `json:"seed,omitempty"`
	NumPredict  int     `json:"num_predict,omitempty"`
}

// GenerateRequest represents an LLM generation request
type GenerateRequest struct {
	Model   string          `json:"model"`
	Prompt  string          `json:"prompt"`
	Options GenerateOptions `json:"options"`
	Stream  bool            `json:"stream"`
}

// GenerateResponse represents an LLM generation response
type GenerateResponse struct {
	Text       string `json:"text"`
	Response   string `json:"response"`
	Model      string `json:"model"`
	Tokens     int    `json:"tokens"`
	DoneReason string `json:"done_reason,omitempty"` // "stop", "length", etc.
	Thinking   string `json:"thinking,omitempty"`    // qwen3 thinking mode content
}

// Generate sends a prompt to the LLM and returns the response
// Spec reference: Section 7.3 (temperature=0, top_p=1)
func (c *Client) Generate(ctx context.Context, prompt string) (string, error) {
	temperature := c.Temperature
	if temperature == 0 {
		temperature = 0.0
	}

	// Disable qwen3's "thinking mode" to prevent token exhaustion on reasoning
	// before producing output. Add /no_think suffix to prompts for qwen3 models.
	effectivePrompt := prompt
	if strings.Contains(strings.ToLower(c.Model), "qwen3") {
		effectivePrompt = prompt + " /no_think"
	}

	// Use 4000 tokens to give headroom for complex extraction tasks
	req := GenerateRequest{
		Model:  c.Model,
		Prompt: effectivePrompt,
		Options: GenerateOptions{
			Temperature: temperature,
			TopP:        1.0,
			Seed:        c.Seed,
			NumPredict:  4000,
		},
		Stream: false,
	}

	body, err := json.Marshal(req)
	if err != nil {
		return "", fmt.Errorf("marshal request: %w", err)
	}

	if c.Debug {
		log.Printf("LLM request to %s/generate\n", c.BaseURL)
		log.Printf("LLM request body: %s\n", string(body))
	}

	reqCtx, cancel := context.WithCancel(ctx)

	httpReq, err := http.NewRequestWithContext(reqCtx, "POST", c.BaseURL+"/generate", bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("create request: %w", err)
	}

	httpReq.Header.Set("Content-Type", "application/json")
	if c.APIKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+c.APIKey)
	}

	signalCtx, stopSignal := signal.NotifyContext(reqCtx, os.Interrupt)
	defer stopSignal()
	httpReq = httpReq.WithContext(signalCtx)
	defer cancel()

	resp, err := c.HTTPClient.Do(httpReq)
	if err != nil {
		return "", fmt.Errorf("send request: %w", err)
	}
	defer func() {
		cancel()
		_ = signalCtx
		if resp.Body != nil {
			resp.Body.Close()
		}
	}()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		if c.Debug {
			log.Printf("LLM error response: %s\n", string(body))
		}
		return "", fmt.Errorf("LLM error %d: %s", resp.StatusCode, string(body))
	}

	body, err = io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("read response: %w", err)
	}
	if c.Debug {
		log.Printf("LLM response body: %s\n", string(body))
	}

	var genResp GenerateResponse
	if err := json.Unmarshal(body, &genResp); err != nil {
		return "", fmt.Errorf("decode response: %w", err)
	}

	if genResp.Text != "" {
		return genResp.Text, nil
	}
	if genResp.Response != "" {
		return genResp.Response, nil
	}

	// Provide more informative error when model exhausts tokens during thinking
	if genResp.DoneReason == "length" && genResp.Thinking != "" {
		return "", fmt.Errorf("empty LLM response: model exhausted %d tokens during thinking phase (done_reason=length)", req.Options.NumPredict)
	}
	if genResp.DoneReason == "length" {
		return "", fmt.Errorf("empty LLM response: token limit reached (done_reason=length)")
	}

	return "", fmt.Errorf("empty LLM response")
}

// MockClient provides a mock LLM for testing
type MockClient struct {
	Responses map[string]string // prompt prefix -> response
}

var _ LLMClient = (*MockClient)(nil)

// NewMockClient creates a new mock client with default responses
func NewMockClient() *MockClient {
	return &MockClient{
		Responses: make(map[string]string),
	}
}

// Generate returns a canned response for testing
func (m *MockClient) Generate(ctx context.Context, prompt string) (string, error) {
	// Match by prompt prefix
	for prefix, response := range m.Responses {
		if len(prompt) >= len(prefix) && prompt[:len(prefix)] == prefix {
			return response, nil
		}
	}
	return "", fmt.Errorf("no mock response for prompt")
}

// SetResponse sets a mock response for a prompt prefix
func (m *MockClient) SetResponse(promptPrefix, response string) {
	m.Responses[promptPrefix] = response
}
