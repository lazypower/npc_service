package embindex

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"os"
)

// IndexReader reads embedding entries from a binary index file.
type IndexReader struct {
	data    []byte                 // File contents (memory-mapped would be better for large files)
	header  IndexHeader            // Parsed header
	entries map[string][]float32   // factID → embedding
}

// OpenIndex opens and reads an embedding index file.
func OpenIndex(path string) (*IndexReader, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("embindex: read file: %w", err)
	}

	r := &IndexReader{
		data:    data,
		entries: make(map[string][]float32),
	}

	if err := r.parse(); err != nil {
		return nil, err
	}

	return r, nil
}

// parse reads and validates the index header and entries.
func (r *IndexReader) parse() error {
	buf := bytes.NewReader(r.data)

	// Read magic bytes
	magic := make([]byte, 4)
	if _, err := io.ReadFull(buf, magic); err != nil {
		return fmt.Errorf("embindex: read magic: %w", err)
	}
	if string(magic) != MagicBytes {
		return ErrInvalidMagic
	}
	copy(r.header.Magic[:], magic)

	// Read version
	if err := binary.Read(buf, ByteOrder, &r.header.Version); err != nil {
		return fmt.Errorf("embindex: read version: %w", err)
	}
	if r.header.Version != FormatVersion {
		return fmt.Errorf("%w: got %d, expected %d",
			ErrUnsupportedVersion, r.header.Version, FormatVersion)
	}

	// Read model name
	modelName, err := readString(buf)
	if err != nil {
		return fmt.Errorf("embindex: read model name: %w", err)
	}
	r.header.ModelName = modelName

	// Read model version
	modelVersion, err := readString(buf)
	if err != nil {
		return fmt.Errorf("embindex: read model version: %w", err)
	}
	r.header.ModelVersion = modelVersion

	// Read dimensions
	if err := binary.Read(buf, ByteOrder, &r.header.Dimensions); err != nil {
		return fmt.Errorf("embindex: read dimensions: %w", err)
	}

	// Read fingerprint
	fp := make([]byte, FingerprintSize)
	if _, err := io.ReadFull(buf, fp); err != nil {
		return fmt.Errorf("embindex: read fingerprint: %w", err)
	}
	// Trim trailing zeros from fingerprint
	r.header.Fingerprint = string(bytes.TrimRight(fp, "\x00"))

	// Read num entries
	if err := binary.Read(buf, ByteOrder, &r.header.NumEntries); err != nil {
		return fmt.Errorf("embindex: read num entries: %w", err)
	}

	// Read entries
	for i := uint32(0); i < r.header.NumEntries; i++ {
		factID, err := readString(buf)
		if err != nil {
			return fmt.Errorf("embindex: read entry %d fact id: %w", i, err)
		}

		embedding := make([]float32, r.header.Dimensions)
		for j := uint32(0); j < r.header.Dimensions; j++ {
			if err := binary.Read(buf, ByteOrder, &embedding[j]); err != nil {
				return fmt.Errorf("embindex: read entry %d embedding[%d]: %w", i, j, err)
			}
		}

		r.entries[factID] = embedding
	}

	return nil
}

// Get returns the embedding for a fact ID, or nil if not found.
func (r *IndexReader) Get(factID string) ([]float32, bool) {
	emb, ok := r.entries[factID]
	return emb, ok
}

// All returns all fact embeddings as a map.
func (r *IndexReader) All() map[string][]float32 {
	// Return a copy to prevent modification
	result := make(map[string][]float32, len(r.entries))
	for k, v := range r.entries {
		result[k] = v
	}
	return result
}

// Header returns the index header metadata.
func (r *IndexReader) Header() IndexHeader {
	return r.header
}

// NumEntries returns the number of entries in the index.
func (r *IndexReader) NumEntries() int {
	return len(r.entries)
}

// Close releases resources held by the reader.
func (r *IndexReader) Close() error {
	// For now, just clear references. With mmap, we'd unmap here.
	r.data = nil
	r.entries = nil
	return nil
}

// readString reads a length-prefixed string from the reader.
func readString(r io.Reader) (string, error) {
	var length uint32
	if err := binary.Read(r, ByteOrder, &length); err != nil {
		return "", err
	}

	// Sanity check length to prevent allocation attacks
	if length > 1024*1024 { // 1MB max string length
		return "", fmt.Errorf("embindex: string length %d exceeds limit", length)
	}

	buf := make([]byte, length)
	if _, err := io.ReadFull(r, buf); err != nil {
		return "", err
	}

	return string(buf), nil
}
