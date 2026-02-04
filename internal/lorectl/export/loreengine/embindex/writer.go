package embindex

import (
	"encoding/binary"
	"fmt"
	"io"
	"os"
)

// IndexWriter writes embedding entries to a binary index file.
type IndexWriter struct {
	file       *os.File
	config     IndexConfig
	numEntries uint32
	headerPos  int64 // Position of NumEntries in header for backpatching
}

// NewWriter creates a new index writer at the given path.
func NewWriter(path string, cfg IndexConfig) (*IndexWriter, error) {
	f, err := os.Create(path)
	if err != nil {
		return nil, fmt.Errorf("embindex: create file: %w", err)
	}

	w := &IndexWriter{
		file:   f,
		config: cfg,
	}

	if err := w.writeHeader(); err != nil {
		f.Close()
		os.Remove(path)
		return nil, err
	}

	return w, nil
}

// writeHeader writes the index header to the file.
func (w *IndexWriter) writeHeader() error {
	// Magic bytes
	if _, err := w.file.Write([]byte(MagicBytes)); err != nil {
		return fmt.Errorf("embindex: write magic: %w", err)
	}

	// Version
	if err := binary.Write(w.file, ByteOrder, FormatVersion); err != nil {
		return fmt.Errorf("embindex: write version: %w", err)
	}

	// ModelName (length-prefixed string)
	if err := writeString(w.file, w.config.ModelName); err != nil {
		return fmt.Errorf("embindex: write model name: %w", err)
	}

	// ModelVersion (length-prefixed string)
	if err := writeString(w.file, w.config.ModelVersion); err != nil {
		return fmt.Errorf("embindex: write model version: %w", err)
	}

	// Dimensions
	if err := binary.Write(w.file, ByteOrder, uint32(w.config.Dimensions)); err != nil {
		return fmt.Errorf("embindex: write dimensions: %w", err)
	}

	// Fingerprint (padded/truncated to FingerprintSize)
	fp := make([]byte, FingerprintSize)
	copy(fp, []byte(w.config.Fingerprint))
	if _, err := w.file.Write(fp); err != nil {
		return fmt.Errorf("embindex: write fingerprint: %w", err)
	}

	// Record position for NumEntries (will backpatch on Close)
	pos, err := w.file.Seek(0, io.SeekCurrent)
	if err != nil {
		return fmt.Errorf("embindex: get position: %w", err)
	}
	w.headerPos = pos

	// NumEntries (placeholder, will be backpatched)
	if err := binary.Write(w.file, ByteOrder, uint32(0)); err != nil {
		return fmt.Errorf("embindex: write num entries: %w", err)
	}

	return nil
}

// WriteEntry writes a single fact embedding to the index.
func (w *IndexWriter) WriteEntry(factID string, embedding []float32) error {
	if len(embedding) != w.config.Dimensions {
		return fmt.Errorf("embindex: expected %d dimensions, got %d",
			w.config.Dimensions, len(embedding))
	}

	// FactID (length-prefixed string)
	if err := writeString(w.file, factID); err != nil {
		return fmt.Errorf("embindex: write fact id: %w", err)
	}

	// Embedding (raw float32 values)
	for _, v := range embedding {
		if err := binary.Write(w.file, ByteOrder, v); err != nil {
			return fmt.Errorf("embindex: write embedding: %w", err)
		}
	}

	w.numEntries++
	return nil
}

// NumEntries returns the number of entries written so far.
func (w *IndexWriter) NumEntries() uint32 {
	return w.numEntries
}

// Close finalizes the index by backpatching the entry count and closing the file.
func (w *IndexWriter) Close() error {
	// Backpatch NumEntries in header
	if _, err := w.file.Seek(w.headerPos, io.SeekStart); err != nil {
		w.file.Close()
		return fmt.Errorf("embindex: seek to header: %w", err)
	}

	if err := binary.Write(w.file, ByteOrder, w.numEntries); err != nil {
		w.file.Close()
		return fmt.Errorf("embindex: backpatch num entries: %w", err)
	}

	return w.file.Close()
}

// writeString writes a length-prefixed string to the writer.
func writeString(w io.Writer, s string) error {
	// Write length as uint32
	if err := binary.Write(w, ByteOrder, uint32(len(s))); err != nil {
		return err
	}
	// Write string bytes
	if _, err := w.Write([]byte(s)); err != nil {
		return err
	}
	return nil
}
