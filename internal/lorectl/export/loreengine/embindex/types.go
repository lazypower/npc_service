// Package embindex provides binary embedding index I/O for semantic search.
//
// The binary format is optimized for brute-force scan at manageable fact counts:
//
//	Header (fixed):
//	  Magic:        4 bytes   "EMBX"
//	  Version:      uint32    1
//	  ModelName:    string    length-prefixed
//	  ModelVersion: string    length-prefixed
//	  Dimensions:   uint32    768
//	  Fingerprint:  16 bytes  SHA256(provider:model:dimensions)[:16]
//	  NumEntries:   uint32    count of fact embeddings
//
//	Entries (repeated NumEntries times):
//	  FactID:     string       length-prefixed (GraphClaimID)
//	  Embedding:  []float32    dimensions × 4 bytes
package embindex

import (
	"encoding/binary"
	"errors"
)

const (
	// MagicBytes identifies an embedding index file.
	MagicBytes = "EMBX"

	// FormatVersion is the current binary format version.
	FormatVersion uint32 = 1

	// FingerprintSize is the number of bytes for the fingerprint.
	FingerprintSize = 16
)

var (
	// ErrInvalidMagic indicates the file doesn't have the expected magic bytes.
	ErrInvalidMagic = errors.New("embindex: invalid magic bytes")

	// ErrUnsupportedVersion indicates the format version is not supported.
	ErrUnsupportedVersion = errors.New("embindex: unsupported format version")

	// ErrDimensionMismatch indicates embedding dimensions don't match expected.
	ErrDimensionMismatch = errors.New("embindex: dimension mismatch")

	// ErrFingerprintMismatch indicates the model fingerprint doesn't match.
	ErrFingerprintMismatch = errors.New("embindex: fingerprint mismatch")

	// ErrCorruptedIndex indicates the index file is corrupted.
	ErrCorruptedIndex = errors.New("embindex: corrupted index data")
)

// ByteOrder is the byte order used for binary encoding.
var ByteOrder = binary.LittleEndian

// IndexHeader contains metadata about the embedding index.
type IndexHeader struct {
	// Magic is the file identifier (always "EMBX").
	Magic [4]byte

	// Version is the format version number.
	Version uint32

	// ModelName is the embedding model name (e.g., "nomic-embed-text").
	ModelName string

	// ModelVersion is the model version (e.g., "v1.0").
	ModelVersion string

	// Dimensions is the number of dimensions per embedding vector.
	Dimensions uint32

	// Fingerprint is a truncated hash for model configuration validation.
	Fingerprint string

	// NumEntries is the number of fact embeddings in the index.
	NumEntries uint32
}

// IndexConfig provides configuration for creating a new index.
type IndexConfig struct {
	// ModelName is the embedding model name.
	ModelName string

	// ModelVersion is the model version string.
	ModelVersion string

	// Dimensions is the embedding vector dimensionality.
	Dimensions int

	// Fingerprint is the provider fingerprint for validation.
	Fingerprint string
}

// Entry represents a single fact embedding in the index.
type Entry struct {
	// FactID is the GraphClaimID for this fact.
	FactID string

	// Embedding is the vector representation.
	Embedding []float32
}
