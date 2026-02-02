//go:build integration

package lorectl

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"npc_service/internal/lorectl/chunk"
	contextwindow "npc_service/internal/lorectl/context"
	"npc_service/internal/lorectl/llm"
	"npc_service/internal/lorectl/models"
	"npc_service/internal/lorectl/phase0"
	"npc_service/internal/lorectl/phase1"
	"npc_service/internal/lorectl/phase2"
	"npc_service/internal/lorectl/workspace"
)

func TestEndToEndExtraction(t *testing.T) {
	if os.Getenv("LORECTL_TEST_LLM") != "1" {
		t.Skip("Skipping integration test (set LORECTL_TEST_LLM=1 to run)")
	}

	tmpDir := t.TempDir()
	if err := os.Chdir(tmpDir); err != nil {
		t.Fatalf("chdir: %v", err)
	}

	if err := workspace.InitWorkspace(); err != nil {
		t.Fatalf("InitWorkspace: %v", err)
	}

	content := "The city of Ornata stands tall. It was founded in 1204."
	path := filepath.Join(tmpDir, "simple.md")
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatalf("write file: %v", err)
	}

	chunks, err := chunk.ChunkDocument(path, models.DefaultChunkSize)
	if err != nil {
		t.Fatalf("chunk document: %v", err)
	}

	client := llm.NewClient(llm.Config{
		BaseURL: "http://localhost:11434",
		Model:   "llama3",
		APIKey:  os.Getenv("LORECTL_LLM_API_KEY"),
	})

	ctx := context.Background()

	for _, chk := range chunks {
		meta, err := phase0.RunPhase0(ctx, client, chk)
		if err != nil {
			t.Fatalf("phase0: %v", err)
		}
		if err := workspace.WriteChunkMetadata(meta); err != nil {
			t.Fatalf("write phase0: %v", err)
		}
		if !meta.EligibleForExtraction {
			continue
		}

		claims, err := phase1.RunPhase1(ctx, client, chk)
		if err != nil {
			t.Fatalf("phase1: %v", err)
		}
		if err := workspace.WriteClaims(chk.ChunkID, claims); err != nil {
			t.Fatalf("write claims: %v", err)
		}
		if len(claims) == 0 {
			continue
		}

		relations, err := phase2.RunPhase2(ctx, client, chk, claims, nil, contextwindow.Config{Enabled: false})
		if err != nil {
			t.Fatalf("phase2: %v", err)
		}
		if err := workspace.WriteRelations(chk.ChunkID, relations); err != nil {
			t.Fatalf("write relations: %v", err)
		}
	}
}
