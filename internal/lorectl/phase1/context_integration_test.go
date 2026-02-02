package phase1

import (
	"context"
	"strings"
	"testing"

	contextwindow "npc_service/internal/lorectl/context"
	"npc_service/internal/lorectl/models"
)

// mockLLMClient for testing
type mockLLMClient struct {
	response string
}

func (m *mockLLMClient) Generate(ctx context.Context, prompt string) (string, error) {
	return m.response, nil
}

func TestRunPhase1WithMetadata_ContextWindow(t *testing.T) {
	// Mock LLM client
	client := &mockLLMClient{
		response: `CLAIMS:
- The fox is quick | quick | The quick brown fox jumps over the lazy dog.`,
	}

	// Chunk with sanitized content
	chunk := models.Chunk{
		ChunkID: "abc12345",
		Content: "the quick brown fox jumps over the lazy dog.",
	}

	// Chunk metadata with raw text
	chunkMeta := &models.ChunkMetadata{
		ChunkID:       "abc12345",
		RawText:       "## Heading\n\nThe **quick** brown fox jumps over the lazy dog.",
		SanitizedText: "the quick brown fox jumps over the lazy dog.",
	}

	// Context config
	contextCfg := contextwindow.Config{
		Enabled:   true,
		PreBytes:  20,
		PostBytes: 20,
	}

	// Run Phase 1
	claims, err := RunPhase1WithMetadata(context.Background(), client, chunk, chunkMeta, contextCfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Verify context window extracted
	if len(claims) != 1 {
		t.Fatalf("expected 1 claim, got %d", len(claims))
	}

	claim := claims[0]
	if claim.ContextWindow == "" {
		t.Errorf("expected non-empty context window")
	}

	// Context window should contain raw markdown (not sanitized)
	if !strings.Contains(claim.ContextWindow, "**quick**") {
		t.Errorf("context window should preserve markdown: %q", claim.ContextWindow)
	}

	// Context window should include surrounding text
	if !strings.Contains(claim.ContextWindow, "Heading") {
		t.Errorf("context window should include heading: %q", claim.ContextWindow)
	}
}

func TestRunPhase1WithMetadata_ContextDisabled(t *testing.T) {
	// Mock LLM client
	client := &mockLLMClient{
		response: `CLAIMS:
- The fox is quick | quick | The quick brown fox jumps over the lazy dog.`,
	}

	chunk := models.Chunk{
		ChunkID: "abc12345",
		Content: "the quick brown fox jumps over the lazy dog.",
	}

	chunkMeta := &models.ChunkMetadata{
		ChunkID:       "abc12345",
		RawText:       "The quick brown fox jumps over the lazy dog.",
		SanitizedText: "the quick brown fox jumps over the lazy dog.",
	}

	// Context disabled
	contextCfg := contextwindow.Config{Enabled: false}

	claims, err := RunPhase1WithMetadata(context.Background(), client, chunk, chunkMeta, contextCfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Context window should be empty when disabled
	if len(claims) != 1 {
		t.Fatalf("expected 1 claim, got %d", len(claims))
	}

	if claims[0].ContextWindow != "" {
		t.Errorf("expected empty context window when disabled, got %q", claims[0].ContextWindow)
	}
}

func TestContextWindow_NoHashingImpact(t *testing.T) {
	// Verify that context windows do not affect claim_id computation

	client := &mockLLMClient{
		response: `CLAIMS:
- The fox is quick | quick | The quick brown fox.`,
	}

	chunk := models.Chunk{
		ChunkID: "abc12345",
		Content: "the quick brown fox.",
	}

	// Run Phase 1 WITHOUT context windows
	chunkMetaEmpty := &models.ChunkMetadata{
		ChunkID:       "abc12345",
		RawText:       "",
		SanitizedText: "the quick brown fox.",
	}
	claims1, err := RunPhase1WithMetadata(
		context.Background(),
		client,
		chunk,
		chunkMetaEmpty,
		contextwindow.Config{Enabled: false},
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Run Phase 1 WITH context windows
	chunkMeta := &models.ChunkMetadata{
		ChunkID:       "abc12345",
		RawText:       "## Heading\n\nThe **quick** brown fox.",
		SanitizedText: "the quick brown fox.",
	}

	claims2, err := RunPhase1WithMetadata(
		context.Background(),
		client,
		chunk,
		chunkMeta,
		contextwindow.Config{Enabled: true, PreBytes: 20, PostBytes: 20},
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Claim IDs should be identical
	if len(claims1) != 1 || len(claims2) != 1 {
		t.Fatalf("expected 1 claim in each run")
	}

	if claims1[0].ClaimID != claims2[0].ClaimID {
		t.Errorf("claim_id changed with context windows: %s != %s",
			claims1[0].ClaimID, claims2[0].ClaimID)
	}

	// All identity fields should match
	if claims1[0].ClaimText != claims2[0].ClaimText {
		t.Errorf("claim_text changed")
	}
	if claims1[0].Evidence != claims2[0].Evidence {
		t.Errorf("evidence changed")
	}
	if claims1[0].OffsetStartBytes != claims2[0].OffsetStartBytes {
		t.Errorf("offset_start_bytes changed")
	}
	if claims1[0].OffsetEndBytes != claims2[0].OffsetEndBytes {
		t.Errorf("offset_end_bytes changed")
	}
}
