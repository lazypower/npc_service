package workspace

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"npc_service/internal/lorectl/models"
)

func withTempWorkspace(t *testing.T) {
	t.Helper()

	cwd, err := os.Getwd()
	if err != nil {
		t.Fatalf("get working dir: %v", err)
	}
	tmpDir := t.TempDir()
	if err := os.Chdir(tmpDir); err != nil {
		t.Fatalf("chdir temp dir: %v", err)
	}
	t.Cleanup(func() {
		_ = os.Chdir(cwd)
	})
}

func TestInitWorkspace(t *testing.T) {
	withTempWorkspace(t)

	if err := InitWorkspace(); err != nil {
		t.Fatalf("init workspace: %v", err)
	}

	if _, err := os.Stat(WorkspaceDir); err != nil {
		t.Fatalf("workspace dir missing: %v", err)
	}
	if _, err := os.Stat(ChunksDir); err != nil {
		t.Fatalf("chunks dir missing: %v", err)
	}
}

func TestWriteReadChunkMetadata(t *testing.T) {
	withTempWorkspace(t)
	if err := InitWorkspace(); err != nil {
		t.Fatalf("init workspace: %v", err)
	}

	meta := &models.ChunkMetadata{
		SchemaVersion:         models.SchemaVersion,
		ChunkID:               "0123456789abcdef",
		EligibleForExtraction: true,
		Reason:                "deterministic test",
		Confidence:            90,
		OffsetBytes:           10,
		OffsetTokens:          2,
		LengthTokens:          5,
	}

	if err := WriteChunkMetadata(meta); err != nil {
		t.Fatalf("write chunk metadata: %v", err)
	}

	read, err := ReadChunkMetadata(meta.ChunkID)
	if err != nil {
		t.Fatalf("read chunk metadata: %v", err)
	}

	if read.SchemaVersion != models.SchemaVersion {
		t.Fatalf("schema version mismatch: %s", read.SchemaVersion)
	}
	if read.Reason != meta.Reason || read.Confidence != meta.Confidence {
		t.Fatalf("unexpected metadata contents: %+v", read)
	}

	if _, err := os.Stat(filepath.Join(ChunksDir, meta.ChunkID+".json.tmp")); !os.IsNotExist(err) {
		t.Fatalf("expected temp file to be removed")
	}
}

func TestWriteReadClaimsAndRelations(t *testing.T) {
	withTempWorkspace(t)
	if err := InitWorkspace(); err != nil {
		t.Fatalf("init workspace: %v", err)
	}

	chunkID := "abcdef0123456789"
	claims := []models.Claim{{
		ClaimID:          "aabbccddeeff0011",
		ChunkID:          chunkID,
		ClaimText:        "The sky is blue",
		Evidence:         "sky is blue",
		OffsetStartBytes: 4,
		OffsetEndBytes:   15,
		FullSentence:     "The sky is blue.",
	}}
	relations := []models.Relation{{
		RelationID:       "abcdef0123456789_0000",
		ChunkID:          chunkID,
		ClaimID:          "aabbccddeeff0011",
		Subject:          "sky",
		Verb:             "is",
		Object:           "blue",
		Evidence:         "sky is blue",
		OffsetStartBytes: 4,
		OffsetEndBytes:   15,
	}}

	if err := WriteClaims(chunkID, claims); err != nil {
		t.Fatalf("write claims: %v", err)
	}
	if err := WriteRelations(chunkID, relations); err != nil {
		t.Fatalf("write relations: %v", err)
	}

	readClaims, err := ReadClaims(chunkID)
	if err != nil {
		t.Fatalf("read claims: %v", err)
	}
	if len(readClaims) != 1 || readClaims[0].ClaimID != claims[0].ClaimID {
		t.Fatalf("unexpected claims readback: %+v", readClaims)
	}

	readRelations, err := ReadRelations(chunkID)
	if err != nil {
		t.Fatalf("read relations: %v", err)
	}
	if len(readRelations) != 1 || readRelations[0].RelationID != relations[0].RelationID {
		t.Fatalf("unexpected relations readback: %+v", readRelations)
	}
}

func TestSchemaVersionValidation(t *testing.T) {
	withTempWorkspace(t)
	if err := InitWorkspace(); err != nil {
		t.Fatalf("init workspace: %v", err)
	}

	chunkID := "badversion"
	invalidMeta := map[string]any{
		"schema_version": "0.2",
		"chunk_id":       chunkID,
	}
	metaPath := filepath.Join(ChunksDir, chunkID+".json")
	metaBytes, err := json.Marshal(invalidMeta)
	if err != nil {
		t.Fatalf("marshal invalid meta: %v", err)
	}
	if err := os.WriteFile(metaPath, metaBytes, 0644); err != nil {
		t.Fatalf("write invalid meta: %v", err)
	}

	if _, err := ReadChunkMetadata(chunkID); err == nil {
		t.Fatalf("expected schema version error for chunk metadata")
	}

	claimsWrapper := models.ClaimsArray{SchemaVersion: "0.2", Claims: []models.Claim{}}
	claimsBytes, err := json.Marshal(claimsWrapper)
	if err != nil {
		t.Fatalf("marshal invalid claims: %v", err)
	}
	if err := os.WriteFile(filepath.Join(ChunksDir, chunkID+"_claims.json"), claimsBytes, 0644); err != nil {
		t.Fatalf("write invalid claims: %v", err)
	}
	if _, err := ReadClaims(chunkID); err == nil {
		t.Fatalf("expected schema version error for claims")
	}

	relationsWrapper := models.RelationsArray{SchemaVersion: "0.2", Relations: []models.Relation{}}
	relationsBytes, err := json.Marshal(relationsWrapper)
	if err != nil {
		t.Fatalf("marshal invalid relations: %v", err)
	}
	if err := os.WriteFile(filepath.Join(ChunksDir, chunkID+"_relations.json"), relationsBytes, 0644); err != nil {
		t.Fatalf("write invalid relations: %v", err)
	}
	if _, err := ReadRelations(chunkID); err == nil {
		t.Fatalf("expected schema version error for relations")
	}
}

func TestWriteDocumentManifests(t *testing.T) {
	withTempWorkspace(t)
	if err := InitWorkspace(); err != nil {
		t.Fatalf("init workspace: %v", err)
	}

	chunksDoc := &models.DocumentChunks{
		SchemaVersion: models.SchemaVersion,
		Document:      "doc.md",
		Chunks: []models.ChunkManifestEntry{{
			ChunkID:      "abcdef0123456789",
			OffsetBytes:  0,
			OffsetTokens: 0,
			LengthTokens: 10,
		}},
	}
	if err := WriteDocumentChunks(chunksDoc); err != nil {
		t.Fatalf("write document chunks: %v", err)
	}

	claimsDoc := &models.DocumentClaims{
		SchemaVersion: models.SchemaVersion,
		Document:      "doc.md",
		Claims: []models.ClaimManifestEntry{{
			ClaimID: "aabbccddeeff0011",
			ChunkID: "abcdef0123456789",
		}},
	}
	if err := WriteDocumentClaims(claimsDoc); err != nil {
		t.Fatalf("write document claims: %v", err)
	}

	relationsDoc := &models.DocumentRelations{
		SchemaVersion: models.SchemaVersion,
		Document:      "doc.md",
		Relations: []models.RelationManifestEntry{{
			RelationID: "abcdef0123456789_0000",
			ChunkID:    "abcdef0123456789",
			ClaimID:    "aabbccddeeff0011",
		}},
	}
	if err := WriteDocumentRelations(relationsDoc); err != nil {
		t.Fatalf("write document relations: %v", err)
	}

	paths := []string{"file.chunks.json", "file.claims.json", "file.relations.json"}
	for _, name := range paths {
		if _, err := os.Stat(filepath.Join(WorkspaceDir, name)); err != nil {
			t.Fatalf("expected %s to exist: %v", name, err)
		}
	}
}

func TestWriteDocumentManifestSchemaValidation(t *testing.T) {
	withTempWorkspace(t)
	if err := InitWorkspace(); err != nil {
		t.Fatalf("init workspace: %v", err)
	}

	cases := []struct {
		name string
		err  error
	}{
		{
			name: "chunks",
			err:  WriteDocumentChunks(&models.DocumentChunks{SchemaVersion: "0.2"}),
		},
		{
			name: "claims",
			err:  WriteDocumentClaims(&models.DocumentClaims{SchemaVersion: "0.2"}),
		},
		{
			name: "relations",
			err:  WriteDocumentRelations(&models.DocumentRelations{SchemaVersion: "0.2"}),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.err == nil {
				t.Fatalf("expected schema version error for %s", tc.name)
			}
		})
	}
}

func TestWriteClaimsAtomicCleanup(t *testing.T) {
	withTempWorkspace(t)
	if err := InitWorkspace(); err != nil {
		t.Fatalf("init workspace: %v", err)
	}

	chunkID := "atomiccleanup"
	if err := WriteClaims(chunkID, []models.Claim{}); err != nil {
		t.Fatalf("write claims: %v", err)
	}

	entries, err := os.ReadDir(ChunksDir)
	if err != nil {
		t.Fatalf("read chunks dir: %v", err)
	}
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".tmp") {
			t.Fatalf("unexpected temp file left behind: %s", entry.Name())
		}
	}
}
