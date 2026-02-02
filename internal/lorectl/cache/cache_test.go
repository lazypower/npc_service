package cache

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestKeyHash(t *testing.T) {
	key1 := Key{
		ModelID:             "gpt-4",
		PromptVersion:       "v2.2.0",
		DocID:               "doc1",
		ChunkID:             "chunk1",
		NormalizedChunkHash: "abc123",
	}

	key2 := Key{
		ModelID:             "gpt-4",
		PromptVersion:       "v2.2.0",
		DocID:               "doc1",
		ChunkID:             "chunk1",
		NormalizedChunkHash: "abc123",
	}

	// Same keys should produce same hash
	if key1.Hash() != key2.Hash() {
		t.Error("identical keys should produce same hash")
	}

	// Different keys should produce different hash
	key3 := key1
	key3.ChunkID = "chunk2"
	if key1.Hash() == key3.Hash() {
		t.Error("different keys should produce different hash")
	}
}

func TestKeyString(t *testing.T) {
	key := Key{
		ModelID:             "gpt-4",
		PromptVersion:       "v2.2.0",
		DocID:               "doc1",
		ChunkID:             "chunk1",
		NormalizedChunkHash: "abc123def456",
	}

	s := key.String()
	if s == "" {
		t.Error("String() should not return empty")
	}
}

func TestEntryExpiration(t *testing.T) {
	now := time.Now().Unix()

	// No TTL = never expires
	e1 := Entry{CachedAt: now - 1000, TTLSeconds: 0}
	if e1.IsExpired(now) {
		t.Error("entry with no TTL should not expire")
	}

	// Within TTL
	e2 := Entry{CachedAt: now - 100, TTLSeconds: 200}
	if e2.IsExpired(now) {
		t.Error("entry within TTL should not be expired")
	}

	// Expired
	e3 := Entry{CachedAt: now - 300, TTLSeconds: 200}
	if !e3.IsExpired(now) {
		t.Error("entry past TTL should be expired")
	}
}

func TestVersionsFingerprint(t *testing.T) {
	v1 := Versions{
		ModelID:           "gpt-4",
		PromptVersion:     "v2.2.0",
		NormalizerVersion: "v2.2.0",
		ChunkerVersion:    "v1.0.0",
	}

	v2 := Versions{
		ModelID:           "gpt-4",
		PromptVersion:     "v2.2.0",
		NormalizerVersion: "v2.2.0",
		ChunkerVersion:    "v1.0.0",
	}

	if v1.Fingerprint() != v2.Fingerprint() {
		t.Error("identical versions should have same fingerprint")
	}

	v3 := v1
	v3.PromptVersion = "v2.3.0"
	if v1.Fingerprint() == v3.Fingerprint() {
		t.Error("different versions should have different fingerprint")
	}
}

func TestVersionsMatches(t *testing.T) {
	v1 := Versions{
		ModelID:           "gpt-4",
		PromptVersion:     "v2.2.0",
		NormalizerVersion: "v2.2.0",
		ChunkerVersion:    "v1.0.0",
	}

	v2 := v1
	if !v1.Matches(v2) {
		t.Error("identical versions should match")
	}

	v3 := v1
	v3.ModelID = "gpt-3.5"
	if v1.Matches(v3) {
		t.Error("different model should not match")
	}
}

func TestLLMCache_BasicOperations(t *testing.T) {
	dir := t.TempDir()
	versions := Versions{
		ModelID:           "test-model",
		PromptVersion:     "v1.0.0",
		NormalizerVersion: "v1.0.0",
		ChunkerVersion:    "v1.0.0",
	}

	cache, err := NewLLMCache(dir, versions)
	if err != nil {
		t.Fatalf("NewLLMCache failed: %v", err)
	}

	key := Key{
		ModelID:             "test-model",
		PromptVersion:       "v1.0.0",
		DocID:               "doc1",
		ChunkID:             "chunk1",
		NormalizedChunkHash: "hash123",
	}

	// Initially empty
	_, found := cache.Get(key)
	if found {
		t.Error("cache should be empty initially")
	}

	// Set a value
	if err := cache.Set(key, "test response"); err != nil {
		t.Fatalf("Set failed: %v", err)
	}

	// Get the value
	response, found := cache.Get(key)
	if !found {
		t.Error("value should be found after Set")
	}
	if response != "test response" {
		t.Errorf("got %q, want %q", response, "test response")
	}

	// Count
	if count := cache.Count(); count != 1 {
		t.Errorf("Count = %d, want 1", count)
	}
}

func TestLLMCache_Invalidate(t *testing.T) {
	dir := t.TempDir()
	versions := Versions{
		ModelID:           "test-model",
		PromptVersion:     "v1.0.0",
		NormalizerVersion: "v1.0.0",
		ChunkerVersion:    "v1.0.0",
	}

	cache, err := NewLLMCache(dir, versions)
	if err != nil {
		t.Fatalf("NewLLMCache failed: %v", err)
	}

	key := Key{
		ModelID:             "test-model",
		PromptVersion:       "v1.0.0",
		DocID:               "doc1",
		ChunkID:             "chunk1",
		NormalizedChunkHash: "hash123",
	}

	// Set and then invalidate
	cache.Set(key, "test response")
	if err := cache.Invalidate(key); err != nil {
		t.Fatalf("Invalidate failed: %v", err)
	}

	// Should not be found
	_, found := cache.Get(key)
	if found {
		t.Error("value should not be found after Invalidate")
	}
}

func TestLLMCache_InvalidateAll(t *testing.T) {
	dir := t.TempDir()
	versions := Versions{
		ModelID:           "test-model",
		PromptVersion:     "v1.0.0",
		NormalizerVersion: "v1.0.0",
		ChunkerVersion:    "v1.0.0",
	}

	cache, err := NewLLMCache(dir, versions)
	if err != nil {
		t.Fatalf("NewLLMCache failed: %v", err)
	}

	// Add multiple entries
	for i := 0; i < 5; i++ {
		key := Key{
			ModelID:             "test-model",
			PromptVersion:       "v1.0.0",
			DocID:               "doc1",
			ChunkID:             string(rune('0' + i)),
			NormalizedChunkHash: "hash",
		}
		cache.Set(key, "response")
	}

	if count := cache.Count(); count != 5 {
		t.Errorf("Count = %d, want 5", count)
	}

	// Invalidate all
	if err := cache.InvalidateAll(); err != nil {
		t.Fatalf("InvalidateAll failed: %v", err)
	}

	if count := cache.Count(); count != 0 {
		t.Errorf("Count after InvalidateAll = %d, want 0", count)
	}
}

func TestLLMCache_InvalidateByDoc(t *testing.T) {
	dir := t.TempDir()
	versions := Versions{
		ModelID:           "test-model",
		PromptVersion:     "v1.0.0",
		NormalizerVersion: "v1.0.0",
		ChunkerVersion:    "v1.0.0",
	}

	cache, err := NewLLMCache(dir, versions)
	if err != nil {
		t.Fatalf("NewLLMCache failed: %v", err)
	}

	// Add entries for different docs (with unique chunk IDs)
	entries := []struct {
		docID   string
		chunkID string
	}{
		{"doc1", "chunk1"},
		{"doc1", "chunk2"}, // Same doc, different chunk
		{"doc2", "chunk1"},
		{"doc3", "chunk1"},
	}

	for _, e := range entries {
		key := Key{
			ModelID:             "test-model",
			PromptVersion:       "v1.0.0",
			DocID:               e.docID,
			ChunkID:             e.chunkID,
			NormalizedChunkHash: e.docID + "-" + e.chunkID + "-hash",
		}
		cache.Set(key, "response for "+e.docID)
	}

	if count := cache.Count(); count != 4 {
		t.Errorf("Count = %d, want 4", count)
	}

	// Invalidate doc1
	if err := cache.InvalidateByDoc("doc1"); err != nil {
		t.Fatalf("InvalidateByDoc failed: %v", err)
	}

	// doc1 entries should be gone, others remain
	if count := cache.Count(); count != 2 {
		t.Errorf("Count after InvalidateByDoc = %d, want 2", count)
	}
}

func TestLLMCache_VersionChange(t *testing.T) {
	dir := t.TempDir()

	v1 := Versions{
		ModelID:           "test-model",
		PromptVersion:     "v1.0.0",
		NormalizerVersion: "v1.0.0",
		ChunkerVersion:    "v1.0.0",
	}

	cache1, err := NewLLMCache(dir, v1)
	if err != nil {
		t.Fatalf("NewLLMCache failed: %v", err)
	}

	// Add some entries
	key := Key{
		ModelID:             "test-model",
		PromptVersion:       "v1.0.0",
		DocID:               "doc1",
		ChunkID:             "chunk1",
		NormalizedChunkHash: "hash123",
	}
	cache1.Set(key, "response v1")

	if count := cache1.Count(); count != 1 {
		t.Errorf("Count = %d, want 1", count)
	}

	// Create cache with different version - should invalidate
	v2 := Versions{
		ModelID:           "test-model",
		PromptVersion:     "v2.0.0", // Changed!
		NormalizerVersion: "v1.0.0",
		ChunkerVersion:    "v1.0.0",
	}

	cache2, err := NewLLMCache(dir, v2)
	if err != nil {
		t.Fatalf("NewLLMCache with new version failed: %v", err)
	}

	// Old entries should be gone
	if count := cache2.Count(); count != 0 {
		t.Errorf("Count after version change = %d, want 0", count)
	}
}

func TestLLMCache_Stats(t *testing.T) {
	dir := t.TempDir()
	versions := Versions{
		ModelID:           "test-model",
		PromptVersion:     "v1.0.0",
		NormalizerVersion: "v1.0.0",
		ChunkerVersion:    "v1.0.0",
	}

	cache, err := NewLLMCache(dir, versions)
	if err != nil {
		t.Fatalf("NewLLMCache failed: %v", err)
	}

	key := Key{
		ModelID:             "test-model",
		PromptVersion:       "v1.0.0",
		DocID:               "doc1",
		ChunkID:             "chunk1",
		NormalizedChunkHash: "hash123",
	}

	// Miss
	cache.Get(key)

	// Set
	cache.Set(key, "response")

	// Hit
	cache.Get(key)
	cache.Get(key)

	hits, misses := cache.Stats()
	if hits != 2 {
		t.Errorf("hits = %d, want 2", hits)
	}
	if misses != 1 {
		t.Errorf("misses = %d, want 1", misses)
	}

	rate := cache.HitRate()
	// 2 hits / 3 total = 66.67%
	if rate < 66 || rate > 67 {
		t.Errorf("HitRate = %f, want ~66.67", rate)
	}
}

func TestLLMCache_TTL(t *testing.T) {
	dir := t.TempDir()
	versions := Versions{
		ModelID:           "test-model",
		PromptVersion:     "v1.0.0",
		NormalizerVersion: "v1.0.0",
		ChunkerVersion:    "v1.0.0",
	}

	cache, err := NewLLMCache(dir, versions)
	if err != nil {
		t.Fatalf("NewLLMCache failed: %v", err)
	}

	key := Key{
		ModelID:             "test-model",
		PromptVersion:       "v1.0.0",
		DocID:               "doc1",
		ChunkID:             "chunk1",
		NormalizedChunkHash: "hash123",
	}

	// Set with very short TTL
	if err := cache.SetWithTTL(key, "response", 1); err != nil {
		t.Fatalf("SetWithTTL failed: %v", err)
	}

	// Should be found immediately
	_, found := cache.Get(key)
	if !found {
		t.Error("entry should be found before TTL expires")
	}

	// Wait for TTL to expire
	time.Sleep(2 * time.Second)

	// Should not be found after TTL
	_, found = cache.Get(key)
	if found {
		t.Error("entry should not be found after TTL expires")
	}
}

func TestLLMCache_CleanExpired(t *testing.T) {
	dir := t.TempDir()
	versions := Versions{
		ModelID:           "test-model",
		PromptVersion:     "v1.0.0",
		NormalizerVersion: "v1.0.0",
		ChunkerVersion:    "v1.0.0",
	}

	cache, err := NewLLMCache(dir, versions)
	if err != nil {
		t.Fatalf("NewLLMCache failed: %v", err)
	}

	// Add entry with short TTL
	key1 := Key{
		ModelID:             "test-model",
		PromptVersion:       "v1.0.0",
		DocID:               "doc1",
		ChunkID:             "chunk1",
		NormalizedChunkHash: "hash1",
	}
	cache.SetWithTTL(key1, "response1", 1)

	// Add entry with no TTL
	key2 := Key{
		ModelID:             "test-model",
		PromptVersion:       "v1.0.0",
		DocID:               "doc2",
		ChunkID:             "chunk2",
		NormalizedChunkHash: "hash2",
	}
	cache.Set(key2, "response2")

	// Wait for TTL
	time.Sleep(2 * time.Second)

	removed, err := cache.CleanExpired()
	if err != nil {
		t.Fatalf("CleanExpired failed: %v", err)
	}

	if removed != 1 {
		t.Errorf("removed = %d, want 1", removed)
	}

	// Check remaining
	if count := cache.Count(); count != 1 {
		t.Errorf("Count after clean = %d, want 1", count)
	}
}

func TestLLMCache_PersistAcrossInstances(t *testing.T) {
	dir := t.TempDir()
	versions := Versions{
		ModelID:           "test-model",
		PromptVersion:     "v1.0.0",
		NormalizerVersion: "v1.0.0",
		ChunkerVersion:    "v1.0.0",
	}

	// First instance
	cache1, err := NewLLMCache(dir, versions)
	if err != nil {
		t.Fatalf("NewLLMCache failed: %v", err)
	}

	key := Key{
		ModelID:             "test-model",
		PromptVersion:       "v1.0.0",
		DocID:               "doc1",
		ChunkID:             "chunk1",
		NormalizedChunkHash: "hash123",
	}
	cache1.Set(key, "persistent response")

	// Second instance with same versions
	cache2, err := NewLLMCache(dir, versions)
	if err != nil {
		t.Fatalf("NewLLMCache (second) failed: %v", err)
	}

	// Should find the entry
	response, found := cache2.Get(key)
	if !found {
		t.Error("entry should persist across instances")
	}
	if response != "persistent response" {
		t.Errorf("got %q, want %q", response, "persistent response")
	}
}

func TestLLMCache_DirectoryCreation(t *testing.T) {
	baseDir := t.TempDir()
	nestedDir := filepath.Join(baseDir, "deeply", "nested", "cache")

	versions := Versions{
		ModelID:           "test-model",
		PromptVersion:     "v1.0.0",
		NormalizerVersion: "v1.0.0",
		ChunkerVersion:    "v1.0.0",
	}

	cache, err := NewLLMCache(nestedDir, versions)
	if err != nil {
		t.Fatalf("NewLLMCache with nested dir failed: %v", err)
	}

	// Verify directory was created
	if _, err := os.Stat(nestedDir); os.IsNotExist(err) {
		t.Error("nested directory should be created")
	}

	// Should be usable
	key := Key{
		ModelID:             "test-model",
		PromptVersion:       "v1.0.0",
		DocID:               "doc1",
		ChunkID:             "chunk1",
		NormalizedChunkHash: "hash123",
	}
	if err := cache.Set(key, "test"); err != nil {
		t.Errorf("Set failed: %v", err)
	}
}
