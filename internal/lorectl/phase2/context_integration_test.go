package phase2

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

func TestRunPhase2_ContextWindow(t *testing.T) {
	// Mock LLM client
	client := &mockLLMClient{
		response: `RELATIONS:
fox | jumps over | dog || "quick brown fox jumps over the lazy dog"`,
	}

	chunk := models.Chunk{
		ChunkID: "abcdef0123456789",
		Content: "the quick brown fox jumps over the lazy dog.",
	}

	chunkMeta := &models.ChunkMetadata{
		ChunkID:       "abcdef0123456789",
		RawText:       "## Animals\n\nThe **quick** brown fox jumps over the lazy dog.",
		SanitizedText: "the quick brown fox jumps over the lazy dog.",
	}

	claims := []models.Claim{
		{
			ClaimID:          "claim001",
			ChunkID:          "abcdef0123456789",
			Evidence:         "quick brown fox jumps over the lazy dog",
			OffsetStartBytes: 4,
			OffsetEndBytes:   44,
		},
	}

	contextCfg := contextwindow.Config{
		Enabled:   true,
		PreBytes:  15,
		PostBytes: 15,
	}

	relations, err := RunPhase2(context.Background(), client, chunk, claims, chunkMeta, contextCfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(relations) != 1 {
		t.Fatalf("expected 1 relation, got %d", len(relations))
	}

	relation := relations[0]
	if relation.ContextWindow == "" {
		t.Errorf("expected non-empty context window")
	}

	// Context window should preserve raw markdown
	if !strings.Contains(relation.ContextWindow, "**quick**") {
		t.Errorf("context window should preserve markdown: %q", relation.ContextWindow)
	}
}

func TestRunPhase2_ContextDisabled(t *testing.T) {
	// Mock LLM client
	client := &mockLLMClient{
		response: `RELATIONS:
fox | jumps over | dog || "quick brown fox jumps over the lazy dog"`,
	}

	chunk := models.Chunk{
		ChunkID: "abcdef0123456789",
		Content: "the quick brown fox jumps over the lazy dog.",
	}

	chunkMeta := &models.ChunkMetadata{
		ChunkID:       "abcdef0123456789",
		RawText:       "The quick brown fox jumps over the lazy dog.",
		SanitizedText: "the quick brown fox jumps over the lazy dog.",
	}

	claims := []models.Claim{
		{
			ClaimID:          "claim001",
			ChunkID:          "abcdef0123456789",
			Evidence:         "quick brown fox jumps over the lazy dog",
			OffsetStartBytes: 4,
			OffsetEndBytes:   44,
		},
	}

	// Context disabled
	contextCfg := contextwindow.Config{Enabled: false}

	relations, err := RunPhase2(context.Background(), client, chunk, claims, chunkMeta, contextCfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Context window should be empty when disabled
	if len(relations) != 1 {
		t.Fatalf("expected 1 relation, got %d", len(relations))
	}

	if relations[0].ContextWindow != "" {
		t.Errorf("expected empty context window when disabled, got %q", relations[0].ContextWindow)
	}
}
