package embindex

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWriterReaderRoundTrip(t *testing.T) {
	// Create temp directory
	tmpDir, err := os.MkdirTemp("", "embindex-test-*")
	if err != nil {
		t.Fatalf("create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	indexPath := filepath.Join(tmpDir, "test.idx")

	// Test data
	cfg := IndexConfig{
		ModelName:    "nomic-embed-text",
		ModelVersion: "v1.0",
		Dimensions:   4, // Small for testing
		Fingerprint:  "abc123",
	}

	entries := []Entry{
		{FactID: "claim-001", Embedding: []float32{0.1, 0.2, 0.3, 0.4}},
		{FactID: "claim-002", Embedding: []float32{0.5, 0.6, 0.7, 0.8}},
		{FactID: "claim-003", Embedding: []float32{-0.1, -0.2, -0.3, -0.4}},
	}

	// Write index
	writer, err := NewWriter(indexPath, cfg)
	if err != nil {
		t.Fatalf("new writer: %v", err)
	}

	for _, entry := range entries {
		if err := writer.WriteEntry(entry.FactID, entry.Embedding); err != nil {
			t.Fatalf("write entry %s: %v", entry.FactID, err)
		}
	}

	if writer.NumEntries() != uint32(len(entries)) {
		t.Errorf("writer num entries: got %d, want %d", writer.NumEntries(), len(entries))
	}

	if err := writer.Close(); err != nil {
		t.Fatalf("close writer: %v", err)
	}

	// Read index
	reader, err := OpenIndex(indexPath)
	if err != nil {
		t.Fatalf("open index: %v", err)
	}
	defer reader.Close()

	// Verify header
	header := reader.Header()
	if string(header.Magic[:]) != MagicBytes {
		t.Errorf("magic: got %q, want %q", header.Magic, MagicBytes)
	}
	if header.Version != FormatVersion {
		t.Errorf("version: got %d, want %d", header.Version, FormatVersion)
	}
	if header.ModelName != cfg.ModelName {
		t.Errorf("model name: got %q, want %q", header.ModelName, cfg.ModelName)
	}
	if header.ModelVersion != cfg.ModelVersion {
		t.Errorf("model version: got %q, want %q", header.ModelVersion, cfg.ModelVersion)
	}
	if header.Dimensions != uint32(cfg.Dimensions) {
		t.Errorf("dimensions: got %d, want %d", header.Dimensions, cfg.Dimensions)
	}
	if header.Fingerprint != cfg.Fingerprint {
		t.Errorf("fingerprint: got %q, want %q", header.Fingerprint, cfg.Fingerprint)
	}
	if header.NumEntries != uint32(len(entries)) {
		t.Errorf("num entries: got %d, want %d", header.NumEntries, len(entries))
	}

	// Verify entries
	for _, expected := range entries {
		emb, ok := reader.Get(expected.FactID)
		if !ok {
			t.Errorf("entry %q not found", expected.FactID)
			continue
		}

		if len(emb) != len(expected.Embedding) {
			t.Errorf("entry %q embedding length: got %d, want %d",
				expected.FactID, len(emb), len(expected.Embedding))
			continue
		}

		for i, v := range expected.Embedding {
			if emb[i] != v {
				t.Errorf("entry %q embedding[%d]: got %v, want %v",
					expected.FactID, i, emb[i], v)
			}
		}
	}

	// Verify non-existent entry
	if _, ok := reader.Get("nonexistent"); ok {
		t.Error("expected non-existent entry to return false")
	}
}

func TestWriterDimensionMismatch(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "embindex-test-*")
	if err != nil {
		t.Fatalf("create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	indexPath := filepath.Join(tmpDir, "test.idx")

	cfg := IndexConfig{
		ModelName:    "test-model",
		ModelVersion: "v1.0",
		Dimensions:   4,
		Fingerprint:  "test",
	}

	writer, err := NewWriter(indexPath, cfg)
	if err != nil {
		t.Fatalf("new writer: %v", err)
	}
	defer writer.Close()

	// Try to write wrong dimension embedding
	wrongDimEmbedding := []float32{0.1, 0.2, 0.3} // 3 instead of 4
	err = writer.WriteEntry("claim-001", wrongDimEmbedding)
	if err == nil {
		t.Error("expected error for dimension mismatch, got nil")
	}
}

func TestReaderInvalidMagic(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "embindex-test-*")
	if err != nil {
		t.Fatalf("create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	indexPath := filepath.Join(tmpDir, "bad.idx")

	// Write file with invalid magic
	if err := os.WriteFile(indexPath, []byte("BAAD1234"), 0644); err != nil {
		t.Fatalf("write bad file: %v", err)
	}

	_, err = OpenIndex(indexPath)
	if err == nil {
		t.Error("expected error for invalid magic, got nil")
	}
}

func TestReaderNonExistentFile(t *testing.T) {
	_, err := OpenIndex("/nonexistent/path/to/index.idx")
	if err == nil {
		t.Error("expected error for non-existent file, got nil")
	}
}

func TestReaderAll(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "embindex-test-*")
	if err != nil {
		t.Fatalf("create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	indexPath := filepath.Join(tmpDir, "test.idx")

	cfg := IndexConfig{
		ModelName:    "test-model",
		ModelVersion: "v1.0",
		Dimensions:   2,
		Fingerprint:  "test",
	}

	writer, err := NewWriter(indexPath, cfg)
	if err != nil {
		t.Fatalf("new writer: %v", err)
	}

	writer.WriteEntry("claim-a", []float32{1.0, 2.0})
	writer.WriteEntry("claim-b", []float32{3.0, 4.0})
	writer.Close()

	reader, err := OpenIndex(indexPath)
	if err != nil {
		t.Fatalf("open index: %v", err)
	}
	defer reader.Close()

	all := reader.All()
	if len(all) != 2 {
		t.Errorf("all entries: got %d, want 2", len(all))
	}

	// Verify it's a copy (modifying shouldn't affect reader)
	delete(all, "claim-a")

	// Original should still have it
	if _, ok := reader.Get("claim-a"); !ok {
		t.Error("original should still have claim-a after modifying copy")
	}
}

func TestEmptyIndex(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "embindex-test-*")
	if err != nil {
		t.Fatalf("create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	indexPath := filepath.Join(tmpDir, "empty.idx")

	cfg := IndexConfig{
		ModelName:    "test-model",
		ModelVersion: "v1.0",
		Dimensions:   4,
		Fingerprint:  "test",
	}

	// Write empty index
	writer, err := NewWriter(indexPath, cfg)
	if err != nil {
		t.Fatalf("new writer: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close writer: %v", err)
	}

	// Read empty index
	reader, err := OpenIndex(indexPath)
	if err != nil {
		t.Fatalf("open index: %v", err)
	}
	defer reader.Close()

	if reader.NumEntries() != 0 {
		t.Errorf("num entries: got %d, want 0", reader.NumEntries())
	}

	all := reader.All()
	if len(all) != 0 {
		t.Errorf("all entries: got %d, want 0", len(all))
	}
}

func TestLongStrings(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "embindex-test-*")
	if err != nil {
		t.Fatalf("create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	indexPath := filepath.Join(tmpDir, "test.idx")

	// Long model name and fact ID
	longModelName := "this-is-a-very-long-model-name-that-exceeds-normal-lengths-" +
		"and-contains-lots-of-hyphens-to-simulate-real-world-model-identifiers"
	longFactID := "claim-" + string(make([]byte, 200))
	for i := range longFactID {
		if i >= 6 { // After "claim-"
			longFactID = longFactID[:i] + string('a'+(byte(i)%26)) + longFactID[i+1:]
		}
	}

	cfg := IndexConfig{
		ModelName:    longModelName,
		ModelVersion: "v1.0.0-beta.1+build.12345",
		Dimensions:   2,
		Fingerprint:  "1234567890abcdef",
	}

	writer, err := NewWriter(indexPath, cfg)
	if err != nil {
		t.Fatalf("new writer: %v", err)
	}

	if err := writer.WriteEntry(longFactID, []float32{0.1, 0.2}); err != nil {
		t.Fatalf("write entry: %v", err)
	}
	writer.Close()

	reader, err := OpenIndex(indexPath)
	if err != nil {
		t.Fatalf("open index: %v", err)
	}
	defer reader.Close()

	header := reader.Header()
	if header.ModelName != longModelName {
		t.Errorf("long model name not preserved")
	}

	emb, ok := reader.Get(longFactID)
	if !ok {
		t.Error("long fact ID not found")
	}
	if emb[0] != 0.1 || emb[1] != 0.2 {
		t.Errorf("embedding values incorrect: %v", emb)
	}
}
