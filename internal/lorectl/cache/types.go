// Package cache provides LLM response caching for lorectl.
//
// The cache uses a composite key based on:
// - model_id
// - prompt_version
// - doc_id
// - chunk_id
// - normalized_chunk_hash
//
// This ensures cache invalidation when any component changes.
//
// Spec reference: lorectl-v2.md §10.1
package cache

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
)

// Key represents the cache key for an LLM response.
type Key struct {
	// ModelID is the LLM model identifier.
	ModelID string `json:"model_id"`

	// PromptVersion is the version of the prompt template.
	PromptVersion string `json:"prompt_version"`

	// DocID is the document identifier.
	DocID string `json:"doc_id"`

	// ChunkID is the chunk identifier within the document.
	ChunkID string `json:"chunk_id"`

	// NormalizedChunkHash is the hash of the normalized chunk content.
	NormalizedChunkHash string `json:"normalized_chunk_hash"`
}

// Hash computes a unique cache key hash.
func (k Key) Hash() string {
	h := sha256.New()
	h.Write([]byte(k.ModelID))
	h.Write([]byte("|"))
	h.Write([]byte(k.PromptVersion))
	h.Write([]byte("|"))
	h.Write([]byte(k.DocID))
	h.Write([]byte("|"))
	h.Write([]byte(k.ChunkID))
	h.Write([]byte("|"))
	h.Write([]byte(k.NormalizedChunkHash))
	return hex.EncodeToString(h.Sum(nil))
}

// String returns a human-readable representation of the key.
func (k Key) String() string {
	return fmt.Sprintf("Key{model=%s, prompt=%s, doc=%s, chunk=%s, hash=%s}",
		k.ModelID, k.PromptVersion, k.DocID, k.ChunkID, k.NormalizedChunkHash[:min(8, len(k.NormalizedChunkHash))])
}

// Entry represents a cached LLM response.
type Entry struct {
	// Key is the cache key.
	Key Key `json:"key"`

	// Response is the raw LLM response.
	Response string `json:"response"`

	// CachedAt is the Unix timestamp when this entry was cached.
	CachedAt int64 `json:"cached_at"`

	// TTLSeconds is the time-to-live in seconds (0 = no expiry).
	TTLSeconds int64 `json:"ttl_seconds,omitempty"`
}

// IsExpired returns true if the entry has exceeded its TTL.
func (e Entry) IsExpired(nowUnix int64) bool {
	if e.TTLSeconds <= 0 {
		return false
	}
	return nowUnix > e.CachedAt+e.TTLSeconds
}

// Versions tracks all version strings that affect cache validity.
type Versions struct {
	ModelID           string `json:"model_id"`
	PromptVersion     string `json:"prompt_version"`
	NormalizerVersion string `json:"normalizer_version"`
	ChunkerVersion    string `json:"chunker_version"`
}

// Fingerprint returns a combined fingerprint for version comparison.
func (v Versions) Fingerprint() string {
	h := sha256.New()
	h.Write([]byte(v.ModelID))
	h.Write([]byte("|"))
	h.Write([]byte(v.PromptVersion))
	h.Write([]byte("|"))
	h.Write([]byte(v.NormalizerVersion))
	h.Write([]byte("|"))
	h.Write([]byte(v.ChunkerVersion))
	return hex.EncodeToString(h.Sum(nil))[:16]
}

// Matches returns true if two version sets are compatible for cache reuse.
func (v Versions) Matches(other Versions) bool {
	return v.ModelID == other.ModelID &&
		v.PromptVersion == other.PromptVersion &&
		v.NormalizerVersion == other.NormalizerVersion &&
		v.ChunkerVersion == other.ChunkerVersion
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
