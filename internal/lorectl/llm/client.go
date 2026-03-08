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
	"regexp"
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

// GenerateRequest represents an Ollama generation request
type GenerateRequest struct {
	Model   string          `json:"model"`
	Prompt  string          `json:"prompt"`
	Options GenerateOptions `json:"options"`
	Stream  bool            `json:"stream"`
}

// GenerateResponse represents an Ollama generation response
type GenerateResponse struct {
	Text       string `json:"text"`
	Response   string `json:"response"`
	Model      string `json:"model"`
	Tokens     int    `json:"tokens"`
	DoneReason string `json:"done_reason,omitempty"` // "stop", "length", etc.
	Thinking   string `json:"thinking,omitempty"`    // qwen3 thinking mode content
}

// ChatRequest represents an OpenAI-compatible /v1/chat/completions request
type ChatRequest struct {
	Model       string        `json:"model"`
	Messages    []ChatMessage `json:"messages"`
	MaxTokens   int           `json:"max_tokens"`
	Temperature float64       `json:"temperature"`
	TopP        float64       `json:"top_p"`
	Seed        *int          `json:"seed,omitempty"`
}

// ChatMessage represents a single message in a chat completions request
type ChatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// ChatResponse represents an OpenAI-compatible /v1/chat/completions response
type ChatResponse struct {
	Choices []ChatChoice `json:"choices"`
}

// ChatChoice represents a single chat completion choice
type ChatChoice struct {
	Message ChatMessage `json:"message"`
}

// isOpenAICompat returns true if the base URL indicates an OpenAI-compatible server.
func (c *Client) isOpenAICompat() bool {
	return strings.Contains(c.BaseURL, "/v1")
}

// Generate sends a prompt to the LLM and returns the response.
// Auto-detects OpenAI-compatible mode when BaseURL contains /v1.
// Spec reference: Section 7.3 (temperature=0, top_p=1)
func (c *Client) Generate(ctx context.Context, prompt string) (string, error) {
	if c.isOpenAICompat() {
		return c.generateOpenAI(ctx, prompt)
	}
	return c.generateOllama(ctx, prompt)
}

func (c *Client) generateOllama(ctx context.Context, prompt string) (string, error) {
	temperature := c.Temperature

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

	endpoint := strings.TrimRight(c.BaseURL, "/") + "/api/generate"
	if c.Debug {
		log.Printf("LLM request [ollama] to %s\n", endpoint)
		log.Printf("LLM request body: %s\n", string(body))
	}

	respBody, err := c.doRequest(ctx, endpoint, body)
	if err != nil {
		return "", err
	}

	var genResp GenerateResponse
	if err := json.Unmarshal(respBody, &genResp); err != nil {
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

const chatSystemMessage = "You are a structured data extraction assistant. Follow the output format exactly. Do not explain your reasoning."

func (c *Client) generateOpenAI(ctx context.Context, prompt string) (string, error) {
	temperature := c.Temperature

	req := ChatRequest{
		Model: c.Model,
		Messages: []ChatMessage{
			{Role: "system", Content: chatSystemMessage},
			{Role: "user", Content: prompt},
		},
		MaxTokens:   4000,
		Temperature: temperature,
		TopP:        1.0,
		Seed:        c.Seed,
	}

	body, err := json.Marshal(req)
	if err != nil {
		return "", fmt.Errorf("marshal request: %w", err)
	}

	endpoint := strings.TrimRight(c.BaseURL, "/") + "/chat/completions"
	if c.Debug {
		log.Printf("LLM request [openai-compat] to %s\n", endpoint)
		log.Printf("LLM request body: %s\n", string(body))
	}

	respBody, err := c.doRequest(ctx, endpoint, body)
	if err != nil {
		return "", err
	}

	var chatResp ChatResponse
	if err := json.Unmarshal(respBody, &chatResp); err != nil {
		return "", fmt.Errorf("decode response: %w", err)
	}

	if len(chatResp.Choices) == 0 || chatResp.Choices[0].Message.Content == "" {
		return "", fmt.Errorf("empty LLM response: no choices returned")
	}

	// Safety net: strip any leaked chat template tokens
	return stripChatTemplate(chatResp.Choices[0].Message.Content), nil
}

var chatTemplateTokenRe = regexp.MustCompile(`<\|[^|]+\|>`)

// stripChatTemplate removes chat template artifacts leaked by /v1/completions
// models. Takes content after the last <|message|> marker, strips remaining
// template tokens, and trims whitespace.
func stripChatTemplate(s string) string {
	if idx := strings.LastIndex(s, "<|message|>"); idx != -1 {
		s = s[idx+len("<|message|>"):]
	}
	s = chatTemplateTokenRe.ReplaceAllString(s, "")
	return strings.TrimSpace(s)
}

// doRequest sends a POST request and returns the response body.
func (c *Client) doRequest(ctx context.Context, endpoint string, body []byte) ([]byte, error) {
	reqCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	httpReq, err := http.NewRequestWithContext(reqCtx, "POST", endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	httpReq.Header.Set("Content-Type", "application/json")
	if c.APIKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+c.APIKey)
	}

	signalCtx, stopSignal := signal.NotifyContext(reqCtx, os.Interrupt)
	defer stopSignal()
	httpReq = httpReq.WithContext(signalCtx)

	resp, err := c.HTTPClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("send request: %w", err)
	}
	defer func() {
		cancel()
		_ = signalCtx
		if resp.Body != nil {
			resp.Body.Close()
		}
	}()

	if resp.StatusCode != http.StatusOK {
		errBody, _ := io.ReadAll(resp.Body)
		if c.Debug {
			log.Printf("LLM error response: %s\n", string(errBody))
		}
		return nil, fmt.Errorf("LLM error %d: %s", resp.StatusCode, string(errBody))
	}

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}
	if c.Debug {
		log.Printf("LLM response body: %s\n", string(respBody))
	}

	return respBody, nil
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
