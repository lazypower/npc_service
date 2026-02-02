package resume

import (
	"os"
	"path/filepath"
	"testing"

	"npc_service/internal/lorectl/models"
	"npc_service/internal/lorectl/workspace"
)

func TestCheckChunkStatusMissing(t *testing.T) {
	withTempWorkspace(t, func() {
		status, err := CheckChunkStatus("missing")
		if err != nil {
			t.Fatalf("check status: %v", err)
		}
		if status.Phase0Complete {
			t.Fatalf("expected phase0 incomplete")
		}
	})
}

func TestCheckChunkStatusIneligible(t *testing.T) {
	withTempWorkspace(t, func() {
		meta := &models.ChunkMetadata{
			SchemaVersion:         models.SchemaVersion,
			ChunkID:               "chunk",
			EligibleForExtraction: false,
			Reason:                "no claims",
			Confidence:            10,
		}
		if err := workspace.WriteChunkMetadata(meta); err != nil {
			t.Fatalf("write meta: %v", err)
		}

		status, err := CheckChunkStatus("chunk")
		if err != nil {
			t.Fatalf("check status: %v", err)
		}
		if !status.Phase0Complete || status.EligibleForPhase1 {
			t.Fatalf("expected ineligible chunk")
		}
	})
}

func TestCheckChunkStatusZeroClaims(t *testing.T) {
	withTempWorkspace(t, func() {
		meta := &models.ChunkMetadata{
			SchemaVersion:         models.SchemaVersion,
			ChunkID:               "chunk",
			EligibleForExtraction: true,
			Reason:                "claims",
			Confidence:            50,
		}
		if err := workspace.WriteChunkMetadata(meta); err != nil {
			t.Fatalf("write meta: %v", err)
		}
		if err := workspace.WriteClaims("chunk", nil); err != nil {
			t.Fatalf("write claims: %v", err)
		}

		status, err := CheckChunkStatus("chunk")
		if err != nil {
			t.Fatalf("check status: %v", err)
		}
		if !status.Phase1Complete || status.HasClaims {
			t.Fatalf("expected zero claims")
		}
	})
}

func TestCheckChunkStatusComplete(t *testing.T) {
	withTempWorkspace(t, func() {
		meta := &models.ChunkMetadata{
			SchemaVersion:         models.SchemaVersion,
			ChunkID:               "chunk",
			EligibleForExtraction: true,
			Reason:                "claims",
			Confidence:            50,
		}
		if err := workspace.WriteChunkMetadata(meta); err != nil {
			t.Fatalf("write meta: %v", err)
		}

		claims := []models.Claim{{
			ClaimID:          "aabbccddeeff0011",
			ChunkID:          "chunk",
			ClaimText:        "Sky is blue",
			Evidence:         "Sky is blue",
			OffsetStartBytes: 0,
			OffsetEndBytes:   11,
			FullSentence:     "Sky is blue.",
		}}
		if err := workspace.WriteClaims("chunk", claims); err != nil {
			t.Fatalf("write claims: %v", err)
		}

		relations := []models.Relation{{
			RelationID:       "chunk_0000",
			ClaimID:          "aabbccddeeff0011",
			ChunkID:          "chunk",
			Subject:          "Sky",
			Verb:             "is",
			Object:           "blue",
			Evidence:         "Sky is blue",
			OffsetStartBytes: 0,
			OffsetEndBytes:   11,
		}}
		if err := workspace.WriteRelations("chunk", relations); err != nil {
			t.Fatalf("write relations: %v", err)
		}

		status, err := CheckChunkStatus("chunk")
		if err != nil {
			t.Fatalf("check status: %v", err)
		}
		if !status.Phase2Complete {
			t.Fatalf("expected phase2 complete")
		}
	})
}

func TestCheckChunkStatusCorrupted(t *testing.T) {
	withTempWorkspace(t, func() {
		path := filepath.Join(workspace.ChunksDir, "chunk.json")
		if err := os.WriteFile(path, []byte("{bad"), 0644); err != nil {
			t.Fatalf("write corrupt file: %v", err)
		}
		if _, err := CheckChunkStatus("chunk"); err == nil {
			t.Fatalf("expected error for corrupt file")
		}
	})
}

func withTempWorkspace(t *testing.T, fn func()) {
	t.Helper()
	root := t.TempDir()
	previousDir, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	if err := os.Chdir(root); err != nil {
		t.Fatalf("chdir: %v", err)
	}
	if err := workspace.InitWorkspace(); err != nil {
		t.Fatalf("init workspace: %v", err)
	}
	t.Cleanup(func() {
		_ = os.Chdir(previousDir)
	})

	fn()
}
