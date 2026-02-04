package knowledge

import (
	"os"
	"path/filepath"
	"testing"

	"npc_service/internal/lorectl/export/loreengine/embindex"
)

func TestLoadEmbeddingIndex(t *testing.T) {
	// Create temp directory
	tmpDir, err := os.MkdirTemp("", "emb-index-test-*")
	if err != nil {
		t.Fatalf("create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	indexPath := filepath.Join(tmpDir, "embeddings.idx")

	// Create test index
	cfg := embindex.IndexConfig{
		ModelName:    "nomic-embed-text",
		ModelVersion: "v1.0",
		Dimensions:   4,
		Fingerprint:  "testfp123456",
	}

	writer, err := embindex.NewWriter(indexPath, cfg)
	if err != nil {
		t.Fatalf("new writer: %v", err)
	}

	writer.WriteEntry("claim-001", []float32{0.1, 0.2, 0.3, 0.4})
	writer.WriteEntry("claim-002", []float32{0.5, 0.6, 0.7, 0.8})
	writer.Close()

	// Load the index
	idx, err := LoadEmbeddingIndex(indexPath)
	if err != nil {
		t.Fatalf("load embedding index: %v", err)
	}

	// Verify it's enabled
	if !idx.Enabled() {
		t.Error("expected index to be enabled")
	}

	// Verify dimensions
	if idx.Dimensions() != 4 {
		t.Errorf("dimensions: got %d, want 4", idx.Dimensions())
	}

	// Verify model name
	if idx.ModelName() != "nomic-embed-text" {
		t.Errorf("model name: got %q, want %q", idx.ModelName(), "nomic-embed-text")
	}

	// Verify fingerprint
	if idx.Fingerprint() != "testfp123456" {
		t.Errorf("fingerprint: got %q, want %q", idx.Fingerprint(), "testfp123456")
	}

	// Verify num entries
	if idx.NumEntries() != 2 {
		t.Errorf("num entries: got %d, want 2", idx.NumEntries())
	}

	// Get embedding
	emb, ok := idx.GetFactEmbedding("claim-001")
	if !ok {
		t.Error("expected to find claim-001")
	}
	if emb[0] != 0.1 {
		t.Errorf("embedding[0]: got %v, want 0.1", emb[0])
	}

	// Get non-existent
	_, ok = idx.GetFactEmbedding("nonexistent")
	if ok {
		t.Error("expected not to find nonexistent")
	}
}

func TestLoadEmbeddingIndexEmptyPath(t *testing.T) {
	idx, err := LoadEmbeddingIndex("")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if idx.Enabled() {
		t.Error("expected disabled index for empty path")
	}

	if idx.Dimensions() != 0 {
		t.Errorf("dimensions should be 0, got %d", idx.Dimensions())
	}

	if idx.ModelName() != "" {
		t.Errorf("model name should be empty, got %q", idx.ModelName())
	}

	if idx.NumEntries() != 0 {
		t.Errorf("num entries should be 0, got %d", idx.NumEntries())
	}

	// GetFactEmbedding should return false
	_, ok := idx.GetFactEmbedding("any")
	if ok {
		t.Error("expected false for disabled index")
	}
}

func TestLoadEmbeddingIndexNonExistent(t *testing.T) {
	_, err := LoadEmbeddingIndex("/nonexistent/path/embeddings.idx")
	if err == nil {
		t.Error("expected error for non-existent file")
	}
}

func TestValidateAgainstProvider(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "emb-index-test-*")
	if err != nil {
		t.Fatalf("create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	indexPath := filepath.Join(tmpDir, "embeddings.idx")

	cfg := embindex.IndexConfig{
		ModelName:    "nomic-embed-text",
		ModelVersion: "v1.0",
		Dimensions:   768,
		Fingerprint:  "correctfp",
	}

	writer, err := embindex.NewWriter(indexPath, cfg)
	if err != nil {
		t.Fatalf("new writer: %v", err)
	}
	writer.WriteEntry("claim-001", make([]float32, 768))
	writer.Close()

	idx, err := LoadEmbeddingIndex(indexPath)
	if err != nil {
		t.Fatalf("load: %v", err)
	}

	// Test matching fingerprint and dimensions
	err = idx.ValidateAgainstProvider("correctfp", "nomic-embed-text", 768)
	if err != nil {
		t.Errorf("expected no error for matching provider, got: %v", err)
	}

	// Test mismatched fingerprint
	err = idx.ValidateAgainstProvider("wrongfp", "other-model", 768)
	if err == nil {
		t.Error("expected error for fingerprint mismatch")
	}

	// Test mismatched dimensions
	err = idx.ValidateAgainstProvider("correctfp", "nomic-embed-text", 512)
	if err == nil {
		t.Error("expected error for dimension mismatch")
	}
}

func TestAllEmbeddings(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "emb-index-test-*")
	if err != nil {
		t.Fatalf("create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	indexPath := filepath.Join(tmpDir, "embeddings.idx")

	cfg := embindex.IndexConfig{
		ModelName:    "test",
		ModelVersion: "v1",
		Dimensions:   2,
		Fingerprint:  "fp",
	}

	writer, err := embindex.NewWriter(indexPath, cfg)
	if err != nil {
		t.Fatalf("new writer: %v", err)
	}
	writer.WriteEntry("a", []float32{1, 2})
	writer.WriteEntry("b", []float32{3, 4})
	writer.Close()

	idx, err := LoadEmbeddingIndex(indexPath)
	if err != nil {
		t.Fatalf("load: %v", err)
	}

	all := idx.AllEmbeddings()
	if len(all) != 2 {
		t.Errorf("expected 2 entries, got %d", len(all))
	}

	// Verify it's a copy
	delete(all, "a")

	// Original should still have it
	emb, ok := idx.GetFactEmbedding("a")
	if !ok {
		t.Error("original should still have 'a' after modifying copy")
	}
	if emb[0] != 1 {
		t.Errorf("expected embedding[0]=1, got %v", emb[0])
	}
}

func TestDisabledIndexAllEmbeddings(t *testing.T) {
	idx, _ := LoadEmbeddingIndex("")
	all := idx.AllEmbeddings()
	if all != nil {
		t.Errorf("expected nil for disabled index, got %v", all)
	}
}
