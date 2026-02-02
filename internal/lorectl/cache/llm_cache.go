package cache

import (
	"encoding/gob"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// LLMCache provides file-based caching for LLM responses.
//
// Cache entries are stored as individual files using the key hash as filename.
// This allows for easy inspection and manual invalidation.
type LLMCache struct {
	dir      string
	versions Versions
	mu       sync.RWMutex

	// Stats
	hits   int64
	misses int64
}

// NewLLMCache creates a new LLM response cache.
//
// The versions parameter determines cache compatibility. If versions change,
// the cache is automatically invalidated.
func NewLLMCache(dir string, versions Versions) (*LLMCache, error) {
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, fmt.Errorf("create cache dir: %w", err)
	}

	cache := &LLMCache{
		dir:      dir,
		versions: versions,
	}

	// Check for version mismatch and invalidate if needed
	if err := cache.checkVersions(); err != nil {
		return nil, err
	}

	return cache, nil
}

// checkVersions verifies cache compatibility and invalidates if versions changed.
func (c *LLMCache) checkVersions() error {
	versionFile := filepath.Join(c.dir, "versions.gob")

	// Try to read existing versions
	f, err := os.Open(versionFile)
	if os.IsNotExist(err) {
		// No existing cache, write current versions
		return c.writeVersions()
	}
	if err != nil {
		return fmt.Errorf("open versions file: %w", err)
	}
	defer f.Close()

	var stored Versions
	if err := gob.NewDecoder(f).Decode(&stored); err != nil {
		// Corrupted versions file, invalidate and rewrite
		if err := c.InvalidateAll(); err != nil {
			return err
		}
		return c.writeVersions()
	}

	// Check if versions match
	if !stored.Matches(c.versions) {
		// Versions changed, invalidate cache
		if err := c.InvalidateAll(); err != nil {
			return err
		}
		return c.writeVersions()
	}

	return nil
}

// writeVersions writes the current versions to the cache directory.
func (c *LLMCache) writeVersions() error {
	versionFile := filepath.Join(c.dir, "versions.gob")
	f, err := os.Create(versionFile)
	if err != nil {
		return fmt.Errorf("create versions file: %w", err)
	}
	defer f.Close()

	if err := gob.NewEncoder(f).Encode(c.versions); err != nil {
		return fmt.Errorf("encode versions: %w", err)
	}

	return nil
}

// Get retrieves a cached LLM response.
// Returns the response and true if found and not expired, empty string and false otherwise.
func (c *LLMCache) Get(key Key) (string, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	path := c.keyPath(key)
	f, err := os.Open(path)
	if err != nil {
		c.misses++
		return "", false
	}
	defer f.Close()

	var entry Entry
	if err := gob.NewDecoder(f).Decode(&entry); err != nil {
		c.misses++
		return "", false
	}

	// Check expiry
	if entry.IsExpired(time.Now().Unix()) {
		c.misses++
		return "", false
	}

	c.hits++
	return entry.Response, true
}

// Set stores an LLM response in the cache.
func (c *LLMCache) Set(key Key, response string) error {
	return c.SetWithTTL(key, response, 0)
}

// SetWithTTL stores an LLM response with a specific TTL.
func (c *LLMCache) SetWithTTL(key Key, response string, ttlSeconds int64) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	entry := Entry{
		Key:        key,
		Response:   response,
		CachedAt:   time.Now().Unix(),
		TTLSeconds: ttlSeconds,
	}

	path := c.keyPath(key)
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("create cache file: %w", err)
	}
	defer f.Close()

	if err := gob.NewEncoder(f).Encode(entry); err != nil {
		return fmt.Errorf("encode entry: %w", err)
	}

	return nil
}

// Invalidate removes a specific cache entry.
func (c *LLMCache) Invalidate(key Key) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	path := c.keyPath(key)
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("remove cache file: %w", err)
	}
	return nil
}

// InvalidateAll removes all cache entries.
func (c *LLMCache) InvalidateAll() error {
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
		// Only remove .gob files (cache entries)
		if filepath.Ext(entry.Name()) == ".gob" && entry.Name() != "versions.gob" {
			path := filepath.Join(c.dir, entry.Name())
			if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
				return fmt.Errorf("remove cache file %s: %w", entry.Name(), err)
			}
		}
	}

	return nil
}

// InvalidateByDoc removes all cache entries for a specific document.
func (c *LLMCache) InvalidateByDoc(docID string) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	entries, err := os.ReadDir(c.dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("read cache dir: %w", err)
	}

	for _, dirEntry := range entries {
		if dirEntry.IsDir() || filepath.Ext(dirEntry.Name()) != ".gob" {
			continue
		}
		if dirEntry.Name() == "versions.gob" {
			continue
		}

		path := filepath.Join(c.dir, dirEntry.Name())
		f, err := os.Open(path)
		if err != nil {
			continue
		}

		var entry Entry
		err = gob.NewDecoder(f).Decode(&entry)
		f.Close()
		if err != nil {
			continue
		}

		if entry.Key.DocID == docID {
			if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
				return fmt.Errorf("remove cache file %s: %w", dirEntry.Name(), err)
			}
		}
	}

	return nil
}

// Stats returns cache statistics.
func (c *LLMCache) Stats() (hits, misses int64) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.hits, c.misses
}

// HitRate returns the cache hit rate as a percentage (0-100).
func (c *LLMCache) HitRate() float64 {
	c.mu.RLock()
	defer c.mu.RUnlock()
	total := c.hits + c.misses
	if total == 0 {
		return 0
	}
	return float64(c.hits) / float64(total) * 100
}

// Count returns the number of entries in the cache.
func (c *LLMCache) Count() int {
	c.mu.RLock()
	defer c.mu.RUnlock()

	entries, err := os.ReadDir(c.dir)
	if err != nil {
		return 0
	}

	count := 0
	for _, entry := range entries {
		if !entry.IsDir() && filepath.Ext(entry.Name()) == ".gob" && entry.Name() != "versions.gob" {
			count++
		}
	}
	return count
}

// keyPath returns the file path for a cache key.
func (c *LLMCache) keyPath(key Key) string {
	return filepath.Join(c.dir, key.Hash()+".gob")
}

// CleanExpired removes all expired entries from the cache.
func (c *LLMCache) CleanExpired() (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	entries, err := os.ReadDir(c.dir)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, fmt.Errorf("read cache dir: %w", err)
	}

	now := time.Now().Unix()
	removed := 0

	for _, dirEntry := range entries {
		if dirEntry.IsDir() || filepath.Ext(dirEntry.Name()) != ".gob" {
			continue
		}
		if dirEntry.Name() == "versions.gob" {
			continue
		}

		path := filepath.Join(c.dir, dirEntry.Name())
		f, err := os.Open(path)
		if err != nil {
			continue
		}

		var entry Entry
		err = gob.NewDecoder(f).Decode(&entry)
		f.Close()
		if err != nil {
			continue
		}

		if entry.IsExpired(now) {
			if err := os.Remove(path); err == nil {
				removed++
			}
		}
	}

	return removed, nil
}
