package embedding

import (
	"context"
	"crypto/sha256"
	"encoding/gob"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// Cache provides file-based caching for embeddings.
//
// Cache keys are computed as: hash(fingerprint + canonical_text)
// Storage format: GOB-encoded embedding vectors
//
// The cache invalidates automatically when the embedding fingerprint changes.
type Cache struct {
	dir         string
	fingerprint string
	mu          sync.RWMutex
}

// CacheEntry represents a cached embedding.
type CacheEntry struct {
	Text        string    `gob:"text"`
	Embedding   []float32 `gob:"embedding"`
	Fingerprint string    `gob:"fingerprint"`
}

// NewCache creates a new embedding cache.
func NewCache(dir, fingerprint string) (*Cache, error) {
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, fmt.Errorf("create cache dir: %w", err)
	}

	return &Cache{
		dir:         dir,
		fingerprint: fingerprint,
	}, nil
}

// Get retrieves an embedding from the cache.
// Returns the embedding and true if found, nil and false if not cached.
func (c *Cache) Get(text string) ([]float32, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	key := c.computeKey(text)
	path := c.pathForKey(key)

	f, err := os.Open(path)
	if err != nil {
		return nil, false
	}
	defer f.Close()

	var entry CacheEntry
	if err := gob.NewDecoder(f).Decode(&entry); err != nil {
		return nil, false
	}

	// Validate fingerprint matches
	if entry.Fingerprint != c.fingerprint {
		// Stale cache entry - fingerprint changed
		return nil, false
	}

	return entry.Embedding, true
}

// Set stores an embedding in the cache.
func (c *Cache) Set(text string, embedding []float32) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	key := c.computeKey(text)
	path := c.pathForKey(key)

	entry := CacheEntry{
		Text:        text,
		Embedding:   embedding,
		Fingerprint: c.fingerprint,
	}

	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("create cache file: %w", err)
	}
	defer f.Close()

	if err := gob.NewEncoder(f).Encode(&entry); err != nil {
		return fmt.Errorf("encode cache entry: %w", err)
	}

	return nil
}

// GetOrCompute gets an embedding from cache, or computes it using the provider.
func (c *Cache) GetOrCompute(ctx context.Context, text string, provider Provider) ([]float32, bool, error) {
	// Try cache first
	if embedding, ok := c.Get(text); ok {
		return embedding, true, nil
	}

	// Compute embedding
	embedding, err := provider.Embed(ctx, text)
	if err != nil {
		return nil, false, err
	}

	// Store in cache (ignore errors)
	_ = c.Set(text, embedding)

	return embedding, false, nil
}

// Invalidate removes all cache entries with a different fingerprint.
// This is called when the embedding configuration changes.
func (c *Cache) Invalidate() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	entries, err := os.ReadDir(c.dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("read cache dir: %w", err)
	}

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}

		path := filepath.Join(c.dir, entry.Name())
		f, err := os.Open(path)
		if err != nil {
			continue
		}

		var cached CacheEntry
		err = gob.NewDecoder(f).Decode(&cached)
		f.Close()

		if err != nil || cached.Fingerprint != c.fingerprint {
			os.Remove(path)
		}
	}

	return nil
}

// Clear removes all cache entries.
func (c *Cache) Clear() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	entries, err := os.ReadDir(c.dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("read cache dir: %w", err)
	}

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		path := filepath.Join(c.dir, entry.Name())
		os.Remove(path)
	}

	return nil
}

// Stats returns cache statistics.
func (c *Cache) Stats() (total int, valid int, err error) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	entries, err := os.ReadDir(c.dir)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, 0, nil
		}
		return 0, 0, fmt.Errorf("read cache dir: %w", err)
	}

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}

		total++

		path := filepath.Join(c.dir, entry.Name())
		f, err := os.Open(path)
		if err != nil {
			continue
		}

		var cached CacheEntry
		decodeErr := gob.NewDecoder(f).Decode(&cached)
		f.Close()

		if decodeErr == nil && cached.Fingerprint == c.fingerprint {
			valid++
		}
	}

	return total, valid, nil
}

// computeKey generates a cache key for the given text.
func (c *Cache) computeKey(text string) string {
	data := c.fingerprint + ":" + text
	hash := sha256.Sum256([]byte(data))
	return hex.EncodeToString(hash[:])
}

// pathForKey returns the file path for a cache key.
func (c *Cache) pathForKey(key string) string {
	return filepath.Join(c.dir, key+".emb")
}
