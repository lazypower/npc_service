package brain

import (
	"context"
	"net/http"
	"net/http/httptest"
	"npc_service/internal/config"
	"npc_service/internal/npc"
	"npc_service/internal/registry"
	"strings"
	"testing"
	"time"
)

func TestNew(t *testing.T) {
	cfg := config.LLMConfig{
		Endpoint:  "http://localhost:11434/v1",
		Model:     "test-model",
		TimeoutMs: 8000,
	}

	brain := New(cfg)
	if brain == nil {
		t.Fatal("New() returned nil")
	}

	// Verify it's the correct type
	if _, ok := brain.(*llmBrain); !ok {
		t.Error("New() did not return *llmBrain")
	}
}

func TestBuildPrompt_Order(t *testing.T) {
	cfg := config.LLMConfig{
		SystemPrompt:     "System prompt here",
		MaxContextTokens: 1024,
	}

	brain := New(cfg).(*llmBrain)

	persona := registry.Persona{
		ID:   "test",
		Body: "Persona description",
	}

	session := npc.SessionContext{
		RecentTurns: []npc.Turn{
			{Role: "user", Text: "Previous user message"},
			{Role: "npc", Text: "Previous NPC response"},
		},
	}

	userMessage := "Current user message"

	messages := brain.buildPrompt(persona, session, userMessage)

	// Verify order: SYSTEM → PERSONA → CONTEXT → USER
	expectedOrder := []struct {
		role    string
		content string
	}{
		{"system", "System prompt here"},
		{"system", "Persona description"},
		{"user", "Previous user message"},
		{"assistant", "Previous NPC response"},
		{"user", "Current user message"},
	}

	if len(messages) != len(expectedOrder) {
		t.Fatalf("buildPrompt() returned %d messages, want %d", len(messages), len(expectedOrder))
	}

	for i, expected := range expectedOrder {
		if messages[i].Role != expected.role {
			t.Errorf("Message[%d].Role = %q, want %q", i, messages[i].Role, expected.role)
		}
		if messages[i].Content != expected.content {
			t.Errorf("Message[%d].Content = %q, want %q", i, messages[i].Content, expected.content)
		}
	}
}

func TestBuildPrompt_EmptySystemPrompt(t *testing.T) {
	cfg := config.LLMConfig{
		SystemPrompt:     "",
		MaxContextTokens: 1024,
	}

	brain := New(cfg).(*llmBrain)

	persona := registry.Persona{Body: "Persona"}
	session := npc.SessionContext{}

	messages := brain.buildPrompt(persona, session, "Message")

	// Should have: PERSONA + USER (no SYSTEM)
	if len(messages) != 2 {
		t.Errorf("buildPrompt() with empty system prompt returned %d messages, want 2", len(messages))
	}

	if messages[0].Role != "system" || messages[0].Content != "Persona" {
		t.Error("First message should be persona (as system)")
	}

	if messages[1].Role != "user" {
		t.Error("Second message should be user")
	}
}

func TestBuildPrompt_EmptyPersona(t *testing.T) {
	cfg := config.LLMConfig{
		SystemPrompt:     "System",
		MaxContextTokens: 1024,
	}

	brain := New(cfg).(*llmBrain)

	persona := registry.Persona{Body: ""}
	session := npc.SessionContext{}

	messages := brain.buildPrompt(persona, session, "Message")

	// Should have: SYSTEM + USER (no PERSONA)
	if len(messages) != 2 {
		t.Errorf("buildPrompt() with empty persona returned %d messages, want 2", len(messages))
	}

	if messages[0].Content != "System" {
		t.Error("First message should be system prompt")
	}
}

func TestBuildPrompt_NoContext(t *testing.T) {
	cfg := config.LLMConfig{
		SystemPrompt:     "System",
		MaxContextTokens: 1024,
	}

	brain := New(cfg).(*llmBrain)

	persona := registry.Persona{Body: "Persona"}
	session := npc.SessionContext{RecentTurns: nil}

	messages := brain.buildPrompt(persona, session, "Message")

	// Should have: SYSTEM + PERSONA + USER (no CONTEXT)
	if len(messages) != 3 {
		t.Errorf("buildPrompt() with no context returned %d messages, want 3", len(messages))
	}
}

func TestBuildPrompt_RoleMapping(t *testing.T) {
	cfg := config.LLMConfig{MaxContextTokens: 1024}
	brain := New(cfg).(*llmBrain)

	session := npc.SessionContext{
		RecentTurns: []npc.Turn{
			{Role: "user", Text: "User text"},
			{Role: "npc", Text: "NPC text"},
			{Role: "user", Text: "User again"},
		},
	}

	messages := brain.buildPrompt(registry.Persona{}, session, "Current")

	// Find context messages (skip USER at end)
	contextMessages := messages[:len(messages)-1]

	expectedRoles := []string{"user", "assistant", "user"}
	for i, role := range expectedRoles {
		if contextMessages[i].Role != role {
			t.Errorf("Context message[%d].Role = %q, want %q", i, contextMessages[i].Role, role)
		}
	}
}

func TestTruncateTurns_UnderBudget(t *testing.T) {
	cfg := config.LLMConfig{MaxContextTokens: 1000} // 1000 tokens = 4000 chars
	brain := New(cfg).(*llmBrain)

	turns := []npc.Turn{
		{Role: "user", Text: "Short"},    // 5 chars
		{Role: "npc", Text: "Response"},  // 8 chars
		{Role: "user", Text: "Another"},  // 7 chars
	}

	result := brain.truncateTurns(turns)

	if len(result) != len(turns) {
		t.Errorf("truncateTurns() returned %d turns, want %d (all turns fit)", len(result), len(turns))
	}

	for i, turn := range result {
		if turn.Text != turns[i].Text {
			t.Errorf("Turn[%d].Text = %q, want %q", i, turn.Text, turns[i].Text)
		}
	}
}

func TestTruncateTurns_OverBudget(t *testing.T) {
	cfg := config.LLMConfig{MaxContextTokens: 10} // 10 tokens = 40 chars
	brain := New(cfg).(*llmBrain)

	turns := []npc.Turn{
		{Role: "user", Text: "First message with 30 chars"},   // 30 chars - should be dropped
		{Role: "npc", Text: "Second message"},                 // 14 chars - should be kept
		{Role: "user", Text: "Third message is 25char"},       // 25 chars - should be kept
	}

	result := brain.truncateTurns(turns)

	// Should keep only the last 2 turns (14 + 25 = 39 chars < 40)
	if len(result) != 2 {
		t.Errorf("truncateTurns() returned %d turns, want 2", len(result))
	}

	if result[0].Text != "Second message" {
		t.Errorf("Result[0].Text = %q, want %q", result[0].Text, "Second message")
	}

	if result[1].Text != "Third message is 25char" {
		t.Errorf("Result[1].Text = %q, want %q", result[1].Text, "Third message is 25char")
	}
}

func TestTruncateTurns_EmptyTurns(t *testing.T) {
	cfg := config.LLMConfig{MaxContextTokens: 100}
	brain := New(cfg).(*llmBrain)

	result := brain.truncateTurns(nil)

	if len(result) != 0 {
		t.Errorf("truncateTurns(nil) returned %d turns, want 0", len(result))
	}

	result = brain.truncateTurns([]npc.Turn{})

	if len(result) != 0 {
		t.Errorf("truncateTurns([]) returned %d turns, want 0", len(result))
	}
}

func TestTruncateTurns_SingleLargeTurn(t *testing.T) {
	cfg := config.LLMConfig{MaxContextTokens: 10} // 10 tokens = 40 chars
	brain := New(cfg).(*llmBrain)

	// Single turn that exceeds budget
	turns := []npc.Turn{
		{Role: "user", Text: strings.Repeat("A", 100)}, // 100 chars > 40
	}

	result := brain.truncateTurns(turns)

	// Should return empty (turn doesn't fit)
	if len(result) != 0 {
		t.Errorf("truncateTurns() with oversized turn returned %d turns, want 0", len(result))
	}
}

func TestTruncateTurns_PreservesOrder(t *testing.T) {
	cfg := config.LLMConfig{MaxContextTokens: 50} // 200 chars
	brain := New(cfg).(*llmBrain)

	turns := []npc.Turn{
		{Role: "user", Text: strings.Repeat("1", 60)},
		{Role: "npc", Text: strings.Repeat("2", 60)},
		{Role: "user", Text: strings.Repeat("3", 60)},
		{Role: "npc", Text: strings.Repeat("4", 60)},
	}

	result := brain.truncateTurns(turns)

	// Should keep last 3 turns (60+60+60=180 < 200)
	if len(result) != 3 {
		t.Errorf("truncateTurns() returned %d turns, want 3", len(result))
	}

	// Verify order is preserved
	if !strings.HasPrefix(result[0].Text, "2") {
		t.Error("First result turn is not the second input turn")
	}
	if !strings.HasPrefix(result[1].Text, "3") {
		t.Error("Second result turn is not the third input turn")
	}
	if !strings.HasPrefix(result[2].Text, "4") {
		t.Error("Third result turn is not the fourth input turn")
	}
}

func TestStreamResponse_ValidSSE(t *testing.T) {
	cfg := config.LLMConfig{}
	brain := New(cfg).(*llmBrain)

	// Mock SSE stream
	sseData := `data: {"choices":[{"delta":{"content":"Hello"}}]}
data: {"choices":[{"delta":{"content":" world"}}]}
data: {"choices":[{"delta":{"content":"!"}}]}
data: [DONE]
`

	var received []string
	callback := func(delta string) error {
		received = append(received, delta)
		return nil
	}

	err := brain.streamResponse(strings.NewReader(sseData), callback)
	if err != nil {
		t.Fatalf("streamResponse() error = %v, want nil", err)
	}

	expected := []string{"Hello", " world", "!"}
	if len(received) != len(expected) {
		t.Fatalf("Received %d deltas, want %d", len(received), len(expected))
	}

	for i, want := range expected {
		if received[i] != want {
			t.Errorf("Delta[%d] = %q, want %q", i, received[i], want)
		}
	}
}

func TestStreamResponse_EmptyContent(t *testing.T) {
	cfg := config.LLMConfig{}
	brain := New(cfg).(*llmBrain)

	// SSE with empty content (should be skipped)
	sseData := `data: {"choices":[{"delta":{"content":""}}]}
data: {"choices":[{"delta":{"content":"Text"}}]}
data: [DONE]
`

	var received []string
	callback := func(delta string) error {
		received = append(received, delta)
		return nil
	}

	brain.streamResponse(strings.NewReader(sseData), callback)

	// Should only receive "Text", empty content skipped
	if len(received) != 1 || received[0] != "Text" {
		t.Errorf("Received %v, want [\"Text\"]", received)
	}
}

func TestStreamResponse_InvalidJSON(t *testing.T) {
	cfg := config.LLMConfig{}
	brain := New(cfg).(*llmBrain)

	// SSE with invalid JSON (should be skipped)
	sseData := `data: {invalid json}
data: {"choices":[{"delta":{"content":"Valid"}}]}
data: [DONE]
`

	var received []string
	callback := func(delta string) error {
		received = append(received, delta)
		return nil
	}

	brain.streamResponse(strings.NewReader(sseData), callback)

	// Should only receive "Valid"
	if len(received) != 1 || received[0] != "Valid" {
		t.Errorf("Received %v, want [\"Valid\"]", received)
	}
}

func TestStreamResponse_NoDataPrefix(t *testing.T) {
	cfg := config.LLMConfig{}
	brain := New(cfg).(*llmBrain)

	// Lines without "data: " prefix should be skipped
	sseData := `This line has no prefix
data: {"choices":[{"delta":{"content":"Valid"}}]}
Another line without prefix
data: [DONE]
`

	var received []string
	callback := func(delta string) error {
		received = append(received, delta)
		return nil
	}

	brain.streamResponse(strings.NewReader(sseData), callback)

	if len(received) != 1 || received[0] != "Valid" {
		t.Errorf("Received %v, want [\"Valid\"]", received)
	}
}

func TestSendFallback(t *testing.T) {
	cfg := config.LLMConfig{}
	brain := New(cfg).(*llmBrain)

	var received string
	callback := func(delta string) error {
		received = delta
		return nil
	}

	err := brain.sendFallback(callback)
	if err != nil {
		t.Fatalf("sendFallback() error = %v, want nil", err)
	}

	expectedFallback := "_[The NPC stares at you blankly, lost in thought.]_"
	if received != expectedFallback {
		t.Errorf("Fallback = %q, want %q", received, expectedFallback)
	}
}

func TestGenerate_Success(t *testing.T) {
	// Mock LLM server
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Verify request
		if r.Method != "POST" {
			t.Errorf("Request method = %s, want POST", r.Method)
		}

		if !strings.HasSuffix(r.URL.Path, "/chat/completions") {
			t.Errorf("Request path = %s, want /chat/completions", r.URL.Path)
		}

		// Send SSE response
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`data: {"choices":[{"delta":{"content":"Response"}}]}
data: [DONE]
`))
	}))
	defer server.Close()

	cfg := config.LLMConfig{
		Endpoint:         server.URL,
		Model:            "test-model",
		TimeoutMs:        5000,
		SystemPrompt:     "System",
		MaxContextTokens: 1024,
	}

	brain := New(cfg)

	persona := registry.Persona{Body: "Persona"}
	session := npc.SessionContext{}

	var received string
	callback := func(delta string) error {
		received += delta
		return nil
	}

	err := brain.Generate(context.Background(), persona, session, "Test message", callback)
	if err != nil {
		t.Fatalf("Generate() error = %v, want nil", err)
	}

	if received != "Response" {
		t.Errorf("Received = %q, want %q", received, "Response")
	}
}

func TestGenerate_Timeout(t *testing.T) {
	// Mock LLM server that delays
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(200 * time.Millisecond) // Delay longer than timeout
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	cfg := config.LLMConfig{
		Endpoint:  server.URL,
		TimeoutMs: 50, // Very short timeout
	}

	brain := New(cfg)

	var received string
	callback := func(delta string) error {
		received = delta
		return nil
	}

	err := brain.Generate(context.Background(), registry.Persona{}, npc.SessionContext{}, "Test", callback)

	// Should not error (fallback is sent)
	if err != nil {
		t.Fatalf("Generate() with timeout error = %v, want nil (fallback)", err)
	}

	// Should receive fallback
	expectedFallback := "_[The NPC stares at you blankly, lost in thought.]_"
	if received != expectedFallback {
		t.Errorf("Received = %q, want fallback %q", received, expectedFallback)
	}
}

func TestGenerate_ServerError(t *testing.T) {
	// Mock LLM server that returns error
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	cfg := config.LLMConfig{
		Endpoint:  server.URL,
		TimeoutMs: 5000,
	}

	brain := New(cfg)

	callback := func(delta string) error { return nil }

	err := brain.Generate(context.Background(), registry.Persona{}, npc.SessionContext{}, "Test", callback)

	// Should return error (not fallback)
	if err == nil {
		t.Error("Generate() with server error returned nil, want error")
	}
}

func TestGenerate_ContextCanceled(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(100 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	cfg := config.LLMConfig{
		Endpoint:  server.URL,
		TimeoutMs: 5000,
	}

	brain := New(cfg)

	ctx, cancel := context.WithCancel(context.Background())
	cancel() // Cancel immediately

	var received string
	callback := func(delta string) error {
		received = delta
		return nil
	}

	brain.Generate(ctx, registry.Persona{}, npc.SessionContext{}, "Test", callback)

	// Should trigger fallback (context canceled = network error)
	expectedFallback := "_[The NPC stares at you blankly, lost in thought.]_"
	if received != expectedFallback {
		t.Errorf("Received = %q, want fallback", received)
	}
}
