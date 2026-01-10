// internal/brain/brain.go
package brain

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"npc_service/internal/config"
	"npc_service/internal/npc"
	"npc_service/internal/registry"
)

// DeltaCallback is called for each text chunk from the LLM
type DeltaCallback func(textDelta string) error

// Brain generates NPC responses using an LLM
type Brain interface {
	Generate(
		ctx context.Context,
		persona registry.Persona,
		session npc.SessionContext,
		userMessage string,
		cb DeltaCallback,
	) error
}

// PromptSegment represents a single structured piece of the prompt.
// Segments are built independently and flattened to chatMessage only at the final step.
type PromptSegment struct {
	Role string // "system", "user", or "assistant"
	Text string // The content of this segment
}

type llmBrain struct {
	cfg    config.LLMConfig
	client *http.Client
}

// New creates a new Brain instance
func New(cfg config.LLMConfig) Brain {
	return &llmBrain{
		cfg: cfg,
		client: &http.Client{
			Timeout: time.Duration(cfg.TimeoutMs) * time.Millisecond,
		},
	}
}

// OpenAI-compatible chat completion request/response structures
type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatRequest struct {
	Model    string        `json:"model"`
	Messages []chatMessage `json:"messages"`
	Stream   bool          `json:"stream"`
}

type chatStreamResponse struct {
	Choices []struct {
		Delta struct {
			Content string `json:"content"`
		} `json:"delta"`
	} `json:"choices"`
}

// Generate creates an NPC response using the LLM
func (b *llmBrain) Generate(
	parent context.Context,
	persona registry.Persona,
	session npc.SessionContext,
	userMessage string,
	cb DeltaCallback,
) error {
	ctx, cancel := context.WithTimeout(parent, time.Duration(b.cfg.TimeoutMs)*time.Millisecond)
	defer cancel()

	// Build structured prompt segments
	segments := b.buildPromptSegments(persona, session, userMessage)

	// Flatten to chatMessage at final step
	messages := flattenSegments(segments)

	// Prepare the request
	reqBody := chatRequest{
		Model:    b.cfg.Model,
		Messages: messages,
		Stream:   true,
	}

	bodyBytes, err := json.Marshal(reqBody)
	if err != nil {
		return fmt.Errorf("failed to marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", b.cfg.Endpoint+"/chat/completions", bytes.NewReader(bodyBytes))
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	// Execute the request
	resp, err := b.client.Do(req)
	if err != nil {
		// Timeout or connection error - return fallback
		return b.sendFallback(cb)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("LLM returned status %d", resp.StatusCode)
	}

	// Stream the response
	return b.streamResponse(resp.Body, cb)
}

// buildPromptSegments assembles structured segments in the correct order:
// SYSTEM → PERSONA → CONTEXT → USER
// Segments are kept structured until the final flattening step.
func (b *llmBrain) buildPromptSegments(
	persona registry.Persona,
	session npc.SessionContext,
	userMessage string,
) []PromptSegment {
	segments := make([]PromptSegment, 0)

	// 1. SYSTEM prompt
	if b.cfg.SystemPrompt != "" {
		segments = append(segments, PromptSegment{
			Role: "system",
			Text: b.cfg.SystemPrompt,
		})
	}

	// 2. PERSONA (as system message)
	if persona.Body != "" {
		segments = append(segments, PromptSegment{
			Role: "system",
			Text: persona.Body,
		})
	}

	// 3. CONTEXT (truncated turns)
	truncatedTurns := b.truncateTurns(session.RecentTurns)
	for _, turn := range truncatedTurns {
		role := "user"
		if turn.Role == "npc" {
			role = "assistant"
		}
		segments = append(segments, PromptSegment{
			Role: role,
			Text: turn.Text,
		})
	}

	// 4. USER message (current)
	segments = append(segments, PromptSegment{
		Role: "user",
		Text: userMessage,
	})

	return segments
}

// flattenSegments converts structured PromptSegments to chatMessages.
// This is the single point where we go from structured to stringly-typed.
func flattenSegments(segments []PromptSegment) []chatMessage {
	messages := make([]chatMessage, len(segments))
	for i, seg := range segments {
		messages[i] = chatMessage{
			Role:    seg.Role,
			Content: seg.Text,
		}
	}
	return messages
}

// buildPrompt is kept for backward compatibility with tests.
// It wraps the new structured approach.
func (b *llmBrain) buildPrompt(
	persona registry.Persona,
	session npc.SessionContext,
	userMessage string,
) []chatMessage {
	segments := b.buildPromptSegments(persona, session, userMessage)
	return flattenSegments(segments)
}

// truncateTurns drops oldest turns until we're under the token budget.
//
// STUB: This is a simplified placeholder implementation.
// Token estimation uses a rough heuristic (~4 characters per token) instead of
// proper tokenization. Future improvements should:
//   - Use model-specific tokenizers (e.g., tiktoken for OpenAI models)
//   - Account for role/formatting overhead in token counts
//   - Consider per-segment token limits (system, persona, context separately)
//   - Provide configurable truncation strategies (oldest-first, sliding window, etc.)
func (b *llmBrain) truncateTurns(turns []npc.Turn) []npc.Turn {
	// STUB: Simplified token estimation
	const charsPerToken = 4
	maxChars := b.cfg.MaxContextTokens * charsPerToken

	// Calculate total characters
	totalChars := 0
	for _, turn := range turns {
		totalChars += len(turn.Text)
	}

	// If under budget, return as-is
	if totalChars <= maxChars {
		return turns
	}

	// STUB: Simple oldest-first truncation
	// Drop oldest turns until we fit
	result := make([]npc.Turn, 0, len(turns))
	currentChars := 0

	for i := len(turns) - 1; i >= 0; i-- {
		turnChars := len(turns[i].Text)
		if currentChars+turnChars > maxChars {
			break
		}
		result = append([]npc.Turn{turns[i]}, result...)
		currentChars += turnChars
	}

	return result
}

// streamResponse processes the SSE stream from the LLM
func (b *llmBrain) streamResponse(body io.Reader, cb DeltaCallback) error {
	scanner := bufio.NewScanner(body)
	for scanner.Scan() {
		line := scanner.Text()

		// SSE format: "data: {...}"
		if !strings.HasPrefix(line, "data: ") {
			continue
		}

		data := strings.TrimPrefix(line, "data: ")
		if data == "[DONE]" {
			break
		}

		var chunk chatStreamResponse
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			continue
		}

		if len(chunk.Choices) > 0 && chunk.Choices[0].Delta.Content != "" {
			if err := cb(chunk.Choices[0].Delta.Content); err != nil {
				return err
			}
		}
	}

	return scanner.Err()
}

// sendFallback sends a fallback response when LLM fails
func (b *llmBrain) sendFallback(cb DeltaCallback) error {
	fallback := "_[The NPC stares at you blankly, lost in thought.]_"
	return cb(fallback)
}
