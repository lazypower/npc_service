package llm

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestNewClientDefaultsTimeout(t *testing.T) {
	client := NewClient(Config{BaseURL: "http://example.com", Model: "test"})
	if client.HTTPClient == nil {
		t.Fatalf("expected http client")
	}
	if client.HTTPClient.Timeout != 60*time.Second {
		t.Fatalf("expected default timeout 60s, got %v", client.HTTPClient.Timeout)
	}
}

func TestMockClientGenerate(t *testing.T) {
	mock := NewMockClient()
	mock.SetResponse("hello", "world")

	resp, err := mock.Generate(context.Background(), "hello there")
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if resp != "world" {
		t.Fatalf("expected response world, got %s", resp)
	}
}

func TestIsOpenAICompat(t *testing.T) {
	tests := []struct {
		name    string
		baseURL string
		want    bool
	}{
		{"ollama default", "http://localhost:11434", false},
		{"openai compat", "http://192.168.3.183:8080/v1", true},
		{"openai with trailing slash", "http://localhost:8080/v1/", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := &Client{BaseURL: tt.baseURL}
			if got := c.isOpenAICompat(); got != tt.want {
				t.Errorf("isOpenAICompat() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestGenerateOllamaPayload(t *testing.T) {
	var received GenerateRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/generate" {
			t.Errorf("expected path /api/generate, got %s", r.URL.Path)
		}
		body, _ := io.ReadAll(r.Body)
		json.Unmarshal(body, &received)

		json.NewEncoder(w).Encode(GenerateResponse{Response: "test output"})
	}))
	defer srv.Close()

	seed := 42
	c := NewClient(Config{
		BaseURL: srv.URL, // no /v1 → Ollama mode
		Model:   "qwen3:8b",
		Seed:    &seed,
	})

	resp, err := c.Generate(context.Background(), "extract claims")
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if resp != "test output" {
		t.Fatalf("expected 'test output', got %q", resp)
	}

	// Verify Ollama payload structure
	if received.Model != "qwen3:8b" {
		t.Errorf("model = %q, want %q", received.Model, "qwen3:8b")
	}
	if received.Stream != false {
		t.Errorf("stream = %v, want false", received.Stream)
	}
	if received.Options.NumPredict != 4000 {
		t.Errorf("num_predict = %d, want 4000", received.Options.NumPredict)
	}
	if received.Options.TopP != 1.0 {
		t.Errorf("top_p = %f, want 1.0", received.Options.TopP)
	}
	if *received.Options.Seed != 42 {
		t.Errorf("seed = %d, want 42", *received.Options.Seed)
	}
	// qwen3 model should get /no_think appended
	if received.Prompt != "extract claims /no_think" {
		t.Errorf("prompt = %q, want %q", received.Prompt, "extract claims /no_think")
	}
}

func TestGenerateChatCompletionsPayload(t *testing.T) {
	var received ChatRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Errorf("expected path /v1/chat/completions, got %s", r.URL.Path)
		}
		body, _ := io.ReadAll(r.Body)
		json.Unmarshal(body, &received)

		json.NewEncoder(w).Encode(ChatResponse{
			Choices: []ChatChoice{{Message: ChatMessage{Role: "assistant", Content: "chat output"}}},
		})
	}))
	defer srv.Close()

	seed := 42
	c := NewClient(Config{
		BaseURL: srv.URL + "/v1", // /v1 → OpenAI-compat mode
		Model:   "gpt-oss-120b.gguf",
		Seed:    &seed,
	})

	resp, err := c.Generate(context.Background(), "extract claims")
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if resp != "chat output" {
		t.Fatalf("expected 'chat output', got %q", resp)
	}

	// Verify chat completions payload structure
	if received.Model != "gpt-oss-120b.gguf" {
		t.Errorf("model = %q, want %q", received.Model, "gpt-oss-120b.gguf")
	}
	if received.MaxTokens != 4000 {
		t.Errorf("max_tokens = %d, want 4000", received.MaxTokens)
	}
	if received.TopP != 1.0 {
		t.Errorf("top_p = %f, want 1.0", received.TopP)
	}
	if *received.Seed != 42 {
		t.Errorf("seed = %d, want 42", *received.Seed)
	}
	// Verify messages structure
	if len(received.Messages) != 2 {
		t.Fatalf("expected 2 messages, got %d", len(received.Messages))
	}
	if received.Messages[0].Role != "system" {
		t.Errorf("messages[0].role = %q, want %q", received.Messages[0].Role, "system")
	}
	if received.Messages[0].Content != chatSystemMessage {
		t.Errorf("messages[0].content = %q, want system message", received.Messages[0].Content)
	}
	if received.Messages[1].Role != "user" {
		t.Errorf("messages[1].role = %q, want %q", received.Messages[1].Role, "user")
	}
	if received.Messages[1].Content != "extract claims" {
		t.Errorf("messages[1].content = %q, want %q", received.Messages[1].Content, "extract claims")
	}
}

func TestGenerateChatEmptyChoices(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(ChatResponse{Choices: []ChatChoice{}})
	}))
	defer srv.Close()

	c := NewClient(Config{BaseURL: srv.URL + "/v1", Model: "test"})
	_, err := c.Generate(context.Background(), "test")
	if err == nil {
		t.Fatal("expected error for empty choices")
	}
}

func TestGenerateChatAuthHeader(t *testing.T) {
	var authHeader string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authHeader = r.Header.Get("Authorization")
		json.NewEncoder(w).Encode(ChatResponse{
			Choices: []ChatChoice{{Message: ChatMessage{Role: "assistant", Content: "ok"}}},
		})
	}))
	defer srv.Close()

	c := NewClient(Config{BaseURL: srv.URL + "/v1", Model: "test", APIKey: "sk-test-key"})
	_, err := c.Generate(context.Background(), "test")
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if authHeader != "Bearer sk-test-key" {
		t.Errorf("auth header = %q, want %q", authHeader, "Bearer sk-test-key")
	}
}

func TestStripChatTemplate(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "clean output unchanged",
			input: "eligible_for_extraction: true\nreason: contains verbs\nconfidence: 95",
			want:  "eligible_for_extraction: true\nreason: contains verbs\nconfidence: 95",
		},
		{
			name:  "strips after last message marker",
			input: "\n\nWe need to determine...\n\neligible_for_extraction: true\nreason: contains verbs\nconfidence: 95\n\nCheck format...\n\nNow produce final answer.<|end|><|start|>assistant<|channel|>final<|message|>eligible_for_extraction: true\nreason: contains verbs\nconfidence: 95",
			want:  "eligible_for_extraction: true\nreason: contains verbs\nconfidence: 95",
		},
		{
			name:  "strips remaining template tokens",
			input: "some text <|end|> more text",
			want:  "some text  more text",
		},
		{
			name:  "trims whitespace",
			input: "  <|end|><|message|>  hello  \n  ",
			want:  "hello",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := stripChatTemplate(tt.input)
			if got != tt.want {
				t.Errorf("stripChatTemplate() =\n%q\nwant:\n%q", got, tt.want)
			}
		})
	}
}

func TestGenerateChatStripsChatTemplate(t *testing.T) {
	raw := "reasoning...<|end|><|start|>assistant<|channel|>final<|message|>the answer"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(ChatResponse{
			Choices: []ChatChoice{{Message: ChatMessage{Role: "assistant", Content: raw}}},
		})
	}))
	defer srv.Close()

	c := NewClient(Config{BaseURL: srv.URL + "/v1", Model: "test"})
	resp, err := c.Generate(context.Background(), "test")
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if resp != "the answer" {
		t.Errorf("expected stripped response %q, got %q", "the answer", resp)
	}
}
