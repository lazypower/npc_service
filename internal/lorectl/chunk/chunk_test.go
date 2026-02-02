package chunk

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestComputeChunkIDDeterministic(t *testing.T) {
	content := "Hello World"
	// v2.2: Normalization no longer lowercases (that's canonicalization)
	expected := "a591a6d40bf42040"

	id := ComputeChunkID(content)
	if id != expected {
		t.Fatalf("expected chunk ID %s, got %s", expected, id)
	}

	second := ComputeChunkID(content)
	if second != id {
		t.Fatalf("expected deterministic chunk ID, got %s and %s", id, second)
	}
}

func TestValidateChunkID(t *testing.T) {
	cases := []struct {
		name    string
		chunkID string
		wantErr bool
	}{
		{name: "valid", chunkID: "abcdef0123456789"},
		{name: "short", chunkID: "abc", wantErr: true},
		{name: "non-hex", chunkID: "zzzzzzzzzzzzzzzz", wantErr: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateChunkID(tc.chunkID)
			if tc.wantErr && err == nil {
				t.Fatalf("expected error for chunk ID %q", tc.chunkID)
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestChunkDocumentSingleChunk(t *testing.T) {
	path := filepath.Join("..", "testdata", "small.md")
	chunks, err := ChunkDocument(path, 10000)
	if err != nil {
		t.Fatalf("chunk document: %v", err)
	}
	if len(chunks) != 1 {
		t.Fatalf("expected 1 chunk, got %d", len(chunks))
	}

	chunk := chunks[0]
	if err := ValidateChunkID(chunk.ChunkID); err != nil {
		t.Fatalf("invalid chunk ID: %v", err)
	}
	if chunk.OffsetBytes != 0 {
		t.Fatalf("expected offset 0, got %d", chunk.OffsetBytes)
	}
	if chunk.OffsetTokens != 0 {
		t.Fatalf("expected token offset 0, got %d", chunk.OffsetTokens)
	}
	if chunk.LengthTokens != len(chunk.Content)/4 {
		t.Fatalf("expected length tokens %d, got %d", len(chunk.Content)/4, chunk.LengthTokens)
	}

	// v2.2: Normalization preserves case (only canonicalization lowercases)
	if !strings.Contains(chunk.Content, "Small Document") || !strings.Contains(chunk.Content, "single-chunk") {
		t.Fatalf("expected chunk content to contain fixture text, got: %s", chunk.Content)
	}
	if chunk.ChunkID != ComputeChunkID(chunk.Content) {
		t.Fatalf("chunk ID should match computed hash")
	}
}

func TestChunkDocumentMultiChunkOffsets(t *testing.T) {
	path := filepath.Join("..", "testdata", "large.md")
	chunks, err := ChunkDocument(path, 50)
	if err != nil {
		t.Fatalf("chunk document: %v", err)
	}
	if len(chunks) < 2 {
		t.Fatalf("expected multiple chunks, got %d", len(chunks))
	}

	byteOffset := 0
	tokenOffset := 0
	for i, chunk := range chunks {
		t.Run(chunk.ChunkID, func(t *testing.T) {
			if chunk.OffsetBytes != byteOffset {
				t.Fatalf("chunk %d expected byte offset %d, got %d", i, byteOffset, chunk.OffsetBytes)
			}
			if chunk.OffsetTokens != tokenOffset {
				t.Fatalf("chunk %d expected token offset %d, got %d", i, tokenOffset, chunk.OffsetTokens)
			}
			if chunk.LengthTokens != len(chunk.Content)/4 {
				t.Fatalf("chunk %d expected token length %d, got %d", i, len(chunk.Content)/4, chunk.LengthTokens)
			}
			if chunk.ChunkID != ComputeChunkID(chunk.Content) {
				t.Fatalf("chunk %d ID mismatch", i)
			}
			if err := ValidateChunkID(chunk.ChunkID); err != nil {
				t.Fatalf("chunk %d invalid chunk ID: %v", i, err)
			}
		})

		byteOffset += len(chunk.Content)
		tokenOffset += len(chunk.Content) / 4
	}
}

func TestChunkDocumentEmptyFile(t *testing.T) {
	path := filepath.Join("..", "testdata", "empty.md")
	chunks, err := ChunkDocument(path, 10)
	if err != nil {
		t.Fatalf("chunk document: %v", err)
	}
	if len(chunks) != 1 {
		t.Fatalf("expected 1 chunk, got %d", len(chunks))
	}

	chunk := chunks[0]
	if chunk.Content != "" {
		t.Fatalf("expected empty chunk content, got %q", chunk.Content)
	}
	if chunk.ChunkID != "e3b0c44298fc1c14" {
		t.Fatalf("unexpected chunk ID for empty content: %s", chunk.ChunkID)
	}
	if chunk.OffsetBytes != 0 || chunk.OffsetTokens != 0 || chunk.LengthTokens != 0 {
		t.Fatalf("expected zero offsets and length, got bytes=%d tokens=%d length=%d", chunk.OffsetBytes, chunk.OffsetTokens, chunk.LengthTokens)
	}
}

func TestChunkDocumentUnicodeInput(t *testing.T) {
	path := filepath.Join("..", "testdata", "unicode.md")
	chunks, err := ChunkDocument(path, 10000)
	if err != nil {
		t.Fatalf("chunk document: %v", err)
	}
	if len(chunks) != 1 {
		t.Fatalf("expected 1 chunk, got %d", len(chunks))
	}

	chunk := chunks[0]
	if !strings.Contains(chunk.Content, "こんにちは世界") {
		t.Fatalf("expected unicode content to be preserved")
	}

	// v2.2: Normalization preserves case, heading markers are stripped
	if !strings.Contains(chunk.Content, "Unicode") && !strings.Contains(chunk.Content, "unicode") {
		t.Fatalf("expected heading text to be present, got: %s", chunk.Content)
	}
	if strings.Contains(chunk.Content, "# unicode test document") {
		t.Fatalf("expected markdown heading markers to be removed")
	}
	if err := ValidateChunkID(chunk.ChunkID); err != nil {
		t.Fatalf("invalid chunk ID: %v", err)
	}
}

func TestChunkDocumentSpecialChars(t *testing.T) {
	path := filepath.Join("..", "testdata", "special_chars.md")
	chunks, err := ChunkDocument(path, 10000)
	if err != nil {
		t.Fatalf("chunk document: %v", err)
	}
	if len(chunks) != 1 {
		t.Fatalf("expected 1 chunk, got %d", len(chunks))
	}

	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	if !strings.Contains(string(content), "Trademark") {
		t.Fatalf("expected fixture content to include Trademark")
	}
	// v2.2: Normalization preserves case
	if !strings.Contains(chunks[0].Content, "Trademark") && !strings.Contains(chunks[0].Content, "trademark") {
		t.Fatalf("expected chunk content to include Trademark, got: %s", chunks[0].Content)
	}
}
