package embedding

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestCosineSimilarity(t *testing.T) {
	tests := []struct {
		name     string
		a        []float32
		b        []float32
		expected float32
		delta    float32
	}{
		{
			name:     "identical vectors",
			a:        []float32{1, 0, 0},
			b:        []float32{1, 0, 0},
			expected: 1.0,
			delta:    0.001,
		},
		{
			name:     "opposite vectors",
			a:        []float32{1, 0, 0},
			b:        []float32{-1, 0, 0},
			expected: -1.0,
			delta:    0.001,
		},
		{
			name:     "orthogonal vectors",
			a:        []float32{1, 0, 0},
			b:        []float32{0, 1, 0},
			expected: 0.0,
			delta:    0.001,
		},
		{
			name:     "similar vectors",
			a:        []float32{1, 1, 0},
			b:        []float32{1, 0, 0},
			expected: 0.707, // 1/sqrt(2)
			delta:    0.01,
		},
		{
			name:     "different lengths",
			a:        []float32{1, 0},
			b:        []float32{1, 0, 0},
			expected: 0.0,
			delta:    0.001,
		},
		{
			name:     "zero vectors",
			a:        []float32{0, 0, 0},
			b:        []float32{0, 0, 0},
			expected: 0.0,
			delta:    0.001,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := CosineSimilarity(tt.a, tt.b)
			diff := result - tt.expected
			if diff < -tt.delta || diff > tt.delta {
				t.Errorf("got %f, want %f (±%f)", result, tt.expected, tt.delta)
			}
		})
	}
}

func TestDefaultConfig(t *testing.T) {
	cfg := DefaultConfig()

	if cfg.Provider != "ollama" {
		t.Errorf("expected provider ollama, got %s", cfg.Provider)
	}
	if cfg.ModelID != "nomic-embed-text" {
		t.Errorf("expected model nomic-embed-text, got %s", cfg.ModelID)
	}
	if cfg.Dimensions != 768 {
		t.Errorf("expected dimensions 768, got %d", cfg.Dimensions)
	}
	if !cfg.CacheEnabled {
		t.Error("expected cache enabled by default")
	}
}

func TestConfigFingerprint(t *testing.T) {
	cfg1 := Config{Provider: "ollama", ModelID: "nomic-embed-text", Dimensions: 768}
	cfg2 := Config{Provider: "ollama", ModelID: "nomic-embed-text", Dimensions: 768}
	cfg3 := Config{Provider: "openai", ModelID: "text-embedding-3-small", Dimensions: 1536}

	// Same config should produce same fingerprint
	if cfg1.Fingerprint() != cfg2.Fingerprint() {
		t.Error("identical configs should have same fingerprint")
	}

	// Different config should produce different fingerprint
	if cfg1.Fingerprint() == cfg3.Fingerprint() {
		t.Error("different configs should have different fingerprints")
	}

	// Fingerprint should be 16 hex chars
	if len(cfg1.Fingerprint()) != 16 {
		t.Errorf("fingerprint should be 16 chars, got %d", len(cfg1.Fingerprint()))
	}
}

func TestOllamaProvider(t *testing.T) {
	// Create mock Ollama server
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/embeddings" {
			t.Errorf("unexpected path: %s", r.URL.Path)
			http.Error(w, "not found", http.StatusNotFound)
			return
		}

		if r.Method != "POST" {
			t.Errorf("unexpected method: %s", r.Method)
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		// Return mock embedding
		resp := map[string]interface{}{
			"embedding": []float64{0.1, 0.2, 0.3, 0.4, 0.5},
		}
		json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	cfg := Config{
		Provider:   "ollama",
		ModelID:    "test-model",
		BaseURL:    server.URL,
		Dimensions: 5,
	}

	provider, err := NewOllamaProvider(cfg)
	if err != nil {
		t.Fatalf("create provider: %v", err)
	}

	// Test single embedding
	embedding, err := provider.Embed(context.Background(), "test text")
	if err != nil {
		t.Fatalf("embed: %v", err)
	}

	if len(embedding) != 5 {
		t.Errorf("expected 5 dimensions, got %d", len(embedding))
	}

	// Verify values
	expected := []float32{0.1, 0.2, 0.3, 0.4, 0.5}
	for i, v := range embedding {
		if v != expected[i] {
			t.Errorf("embedding[%d] = %f, want %f", i, v, expected[i])
		}
	}
}

func TestOllamaProviderBatch(t *testing.T) {
	callCount := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callCount++
		resp := map[string]interface{}{
			"embedding": []float64{float64(callCount), 0.0, 0.0},
		}
		json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	cfg := Config{
		Provider:   "ollama",
		ModelID:    "test-model",
		BaseURL:    server.URL,
		Dimensions: 3,
	}

	provider, err := NewOllamaProvider(cfg)
	if err != nil {
		t.Fatalf("create provider: %v", err)
	}

	texts := []string{"text1", "text2", "text3"}
	embeddings, err := provider.EmbedBatch(context.Background(), texts)
	if err != nil {
		t.Fatalf("embed batch: %v", err)
	}

	if len(embeddings) != 3 {
		t.Errorf("expected 3 embeddings, got %d", len(embeddings))
	}

	// Ollama doesn't support batch, so we should have made 3 calls
	if callCount != 3 {
		t.Errorf("expected 3 API calls, got %d", callCount)
	}
}

func TestOpenAIProvider(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/embeddings" {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}

		// Check authorization header
		auth := r.Header.Get("Authorization")
		if auth != "Bearer test-key" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}

		resp := map[string]interface{}{
			"data": []map[string]interface{}{
				{"embedding": []float64{0.1, 0.2, 0.3}, "index": 0},
			},
		}
		json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	cfg := Config{
		Provider:   "openai",
		ModelID:    "test-model",
		BaseURL:    server.URL,
		APIKey:     "test-key",
		Dimensions: 3,
	}

	provider, err := NewOpenAIProvider(cfg)
	if err != nil {
		t.Fatalf("create provider: %v", err)
	}

	embedding, err := provider.Embed(context.Background(), "test text")
	if err != nil {
		t.Fatalf("embed: %v", err)
	}

	if len(embedding) != 3 {
		t.Errorf("expected 3 dimensions, got %d", len(embedding))
	}
}

func TestOpenAIProviderNoAPIKey(t *testing.T) {
	cfg := Config{
		Provider: "openai",
		ModelID:  "test-model",
	}

	_, err := NewOpenAIProvider(cfg)
	if err == nil {
		t.Error("expected error for missing API key")
	}
}

func TestCache(t *testing.T) {
	// Create temp directory for cache
	tmpDir, err := os.MkdirTemp("", "embedding-cache-test")
	if err != nil {
		t.Fatalf("create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	fingerprint := "test-fingerprint"
	cache, err := NewCache(tmpDir, fingerprint)
	if err != nil {
		t.Fatalf("create cache: %v", err)
	}

	// Test miss
	_, ok := cache.Get("test text")
	if ok {
		t.Error("expected cache miss")
	}

	// Test set and get
	embedding := []float32{0.1, 0.2, 0.3}
	if err := cache.Set("test text", embedding); err != nil {
		t.Fatalf("cache set: %v", err)
	}

	retrieved, ok := cache.Get("test text")
	if !ok {
		t.Error("expected cache hit")
	}

	if len(retrieved) != len(embedding) {
		t.Errorf("expected %d dimensions, got %d", len(embedding), len(retrieved))
	}

	for i, v := range retrieved {
		if v != embedding[i] {
			t.Errorf("embedding[%d] = %f, want %f", i, v, embedding[i])
		}
	}
}

func TestCacheFingerprintValidation(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "embedding-cache-test")
	if err != nil {
		t.Fatalf("create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	// Create cache with fingerprint A
	cacheA, _ := NewCache(tmpDir, "fingerprint-A")
	embedding := []float32{0.1, 0.2, 0.3}
	cacheA.Set("test text", embedding)

	// Create cache with fingerprint B (same directory)
	cacheB, _ := NewCache(tmpDir, "fingerprint-B")

	// Should not find the entry (different fingerprint)
	_, ok := cacheB.Get("test text")
	if ok {
		t.Error("expected cache miss due to fingerprint mismatch")
	}
}

func TestCacheStats(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "embedding-cache-test")
	if err != nil {
		t.Fatalf("create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	cache, _ := NewCache(tmpDir, "fingerprint")

	// Empty cache
	total, valid, err := cache.Stats()
	if err != nil {
		t.Fatalf("stats: %v", err)
	}
	if total != 0 || valid != 0 {
		t.Errorf("expected 0/0, got %d/%d", valid, total)
	}

	// Add entries
	cache.Set("text1", []float32{0.1})
	cache.Set("text2", []float32{0.2})

	total, valid, err = cache.Stats()
	if err != nil {
		t.Fatalf("stats: %v", err)
	}
	if total != 2 || valid != 2 {
		t.Errorf("expected 2/2, got %d/%d", valid, total)
	}
}

func TestCacheClear(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "embedding-cache-test")
	if err != nil {
		t.Fatalf("create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	cache, _ := NewCache(tmpDir, "fingerprint")

	cache.Set("text1", []float32{0.1})
	cache.Set("text2", []float32{0.2})

	if err := cache.Clear(); err != nil {
		t.Fatalf("clear: %v", err)
	}

	entries, _ := os.ReadDir(tmpDir)
	if len(entries) != 0 {
		t.Errorf("expected empty directory, got %d entries", len(entries))
	}
}

func TestNewProvider(t *testing.T) {
	tests := []struct {
		name      string
		provider  string
		wantError bool
	}{
		{"ollama", "ollama", false},
		{"openai without key", "openai", true}, // requires API key
		{"unknown", "unknown", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := Config{Provider: tt.provider}
			_, err := NewProvider(cfg)

			if tt.wantError && err == nil {
				t.Error("expected error")
			}
			if !tt.wantError && err != nil {
				t.Errorf("unexpected error: %v", err)
			}
		})
	}
}

func TestService(t *testing.T) {
	// Create mock server
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resp := map[string]interface{}{
			"embedding": []float64{0.1, 0.2, 0.3},
		}
		json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	tmpDir, _ := os.MkdirTemp("", "embedding-service-test")
	defer os.RemoveAll(tmpDir)

	cfg := Config{
		Provider:     "ollama",
		ModelID:      "test-model",
		BaseURL:      server.URL,
		Dimensions:   3,
		CacheEnabled: true,
		CacheDir:     filepath.Join(tmpDir, "cache"),
	}

	service, err := NewService(cfg)
	if err != nil {
		t.Fatalf("create service: %v", err)
	}

	// First call - should hit API
	embedding1, err := service.Embed(context.Background(), "test text")
	if err != nil {
		t.Fatalf("embed: %v", err)
	}

	if len(embedding1) != 3 {
		t.Errorf("expected 3 dimensions, got %d", len(embedding1))
	}

	// Second call - should hit cache
	embedding2, err := service.Embed(context.Background(), "test text")
	if err != nil {
		t.Fatalf("embed: %v", err)
	}

	// Compare embeddings
	for i := range embedding1 {
		if embedding1[i] != embedding2[i] {
			t.Errorf("cache mismatch at %d: %f != %f", i, embedding1[i], embedding2[i])
		}
	}
}

// Benchmark embedding operations
func BenchmarkCosineSimilarity(b *testing.B) {
	a := make([]float32, 768)
	bVec := make([]float32, 768)
	for i := range a {
		a[i] = float32(i) / 768
		bVec[i] = float32(768-i) / 768
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		CosineSimilarity(a, bVec)
	}
}
