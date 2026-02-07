package knowledge

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"npc_service/internal/lorectl/export/loreengine/embindex"
)

// mockProvider implements embedding.Provider for testing
type mockProvider struct {
	embeddings  map[string][]float32 // query -> embedding
	fingerprint string
	modelID     string
	dimensions  int
}

func (m *mockProvider) Embed(_ context.Context, text string) ([]float32, error) {
	if emb, ok := m.embeddings[text]; ok {
		return emb, nil
	}
	// Return a default embedding based on text hash
	emb := make([]float32, m.dimensions)
	for i := 0; i < m.dimensions && i < len(text); i++ {
		emb[i] = float32(text[i]) / 255.0
	}
	return emb, nil
}

func (m *mockProvider) EmbedBatch(_ context.Context, texts []string) ([][]float32, error) {
	result := make([][]float32, len(texts))
	for i, t := range texts {
		result[i], _ = m.Embed(context.Background(), t)
	}
	return result, nil
}

func (m *mockProvider) ModelID() string     { return m.modelID }
func (m *mockProvider) Dimensions() int     { return m.dimensions }
func (m *mockProvider) Fingerprint() string { return m.fingerprint }

func createTestIndex(t *testing.T, tmpDir string, entries map[string][]float32, dims int, fingerprint string) string {
	indexPath := filepath.Join(tmpDir, "embeddings.idx")

	cfg := embindex.IndexConfig{
		ModelName:    "test-model",
		ModelVersion: "v1",
		Dimensions:   dims,
		Fingerprint:  fingerprint,
	}

	writer, err := embindex.NewWriter(indexPath, cfg)
	if err != nil {
		t.Fatalf("new writer: %v", err)
	}

	for id, emb := range entries {
		if err := writer.WriteEntry(id, emb); err != nil {
			t.Fatalf("write entry: %v", err)
		}
	}
	writer.Close()

	return indexPath
}

func TestSemanticSearcherDisabledNilIndex(t *testing.T) {
	provider := &mockProvider{fingerprint: "fp", modelID: "m", dimensions: 4}
	searcher := NewSemanticSearcher(nil, provider)

	if searcher.Enabled() {
		t.Error("expected disabled with nil index")
	}

	results, err := searcher.SearchFacts(context.Background(), "query", 10)
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
	if results != nil {
		t.Errorf("expected nil results, got %v", results)
	}
}

func TestSemanticSearcherDisabledNilProvider(t *testing.T) {
	tmpDir, _ := os.MkdirTemp("", "semantic-test-*")
	defer os.RemoveAll(tmpDir)

	indexPath := createTestIndex(t, tmpDir, map[string][]float32{
		"claim-1": {0.1, 0.2, 0.3, 0.4},
	}, 4, "fp")

	idx, _ := LoadEmbeddingIndex(indexPath)
	searcher := NewSemanticSearcher(idx, nil)

	if searcher.Enabled() {
		t.Error("expected disabled with nil provider")
	}
}

func TestSemanticSearcherFingerprintMismatch(t *testing.T) {
	tmpDir, _ := os.MkdirTemp("", "semantic-test-*")
	defer os.RemoveAll(tmpDir)

	indexPath := createTestIndex(t, tmpDir, map[string][]float32{
		"claim-1": {0.1, 0.2, 0.3, 0.4},
	}, 4, "indexfp")

	idx, _ := LoadEmbeddingIndex(indexPath)

	// Provider with different fingerprint
	provider := &mockProvider{fingerprint: "differentfp", modelID: "m", dimensions: 4}
	searcher := NewSemanticSearcher(idx, provider)

	if searcher.Enabled() {
		t.Error("expected disabled with fingerprint mismatch")
	}
}

func TestSemanticSearcherDimensionMismatch(t *testing.T) {
	tmpDir, _ := os.MkdirTemp("", "semantic-test-*")
	defer os.RemoveAll(tmpDir)

	indexPath := createTestIndex(t, tmpDir, map[string][]float32{
		"claim-1": {0.1, 0.2, 0.3, 0.4},
	}, 4, "fp")

	idx, _ := LoadEmbeddingIndex(indexPath)

	// Provider with different dimensions
	provider := &mockProvider{fingerprint: "fp", modelID: "m", dimensions: 8}
	searcher := NewSemanticSearcher(idx, provider)

	if searcher.Enabled() {
		t.Error("expected disabled with dimension mismatch")
	}
}

func TestSemanticSearcherSearchFacts(t *testing.T) {
	tmpDir, _ := os.MkdirTemp("", "semantic-test-*")
	defer os.RemoveAll(tmpDir)

	// Create index with known embeddings
	entries := map[string][]float32{
		"claim-similar":    {0.9, 0.1, 0.0, 0.0}, // Similar to query
		"claim-dissimilar": {0.0, 0.0, 0.9, 0.1}, // Dissimilar to query
		"claim-medium":     {0.5, 0.5, 0.0, 0.0}, // Medium similarity
	}
	indexPath := createTestIndex(t, tmpDir, entries, 4, "fp")

	idx, _ := LoadEmbeddingIndex(indexPath)

	// Provider that returns a specific embedding for the query
	provider := &mockProvider{
		fingerprint: "fp",
		modelID:     "test",
		dimensions:  4,
		embeddings: map[string][]float32{
			"test query": {1.0, 0.0, 0.0, 0.0}, // Most similar to claim-similar
		},
	}

	searcher := NewSemanticSearcher(idx, provider)

	if !searcher.Enabled() {
		t.Fatal("expected searcher to be enabled")
	}

	results, err := searcher.SearchFacts(context.Background(), "test query", 3)
	if err != nil {
		t.Fatalf("search facts: %v", err)
	}

	if len(results) != 3 {
		t.Fatalf("expected 3 results, got %d", len(results))
	}

	// Verify ordering: claim-similar should be first
	if results[0].GraphClaimID != "claim-similar" {
		t.Errorf("expected claim-similar first, got %s", results[0].GraphClaimID)
	}

	// Verify scores are descending
	for i := 1; i < len(results); i++ {
		if results[i].Score > results[i-1].Score {
			t.Errorf("scores not descending: %v > %v", results[i].Score, results[i-1].Score)
		}
	}
}

func TestSemanticSearcherSearchFactsTopK(t *testing.T) {
	tmpDir, _ := os.MkdirTemp("", "semantic-test-*")
	defer os.RemoveAll(tmpDir)

	entries := map[string][]float32{
		"claim-1": {0.1, 0.2, 0.3, 0.4},
		"claim-2": {0.2, 0.3, 0.4, 0.5},
		"claim-3": {0.3, 0.4, 0.5, 0.6},
		"claim-4": {0.4, 0.5, 0.6, 0.7},
		"claim-5": {0.5, 0.6, 0.7, 0.8},
	}
	indexPath := createTestIndex(t, tmpDir, entries, 4, "fp")

	idx, _ := LoadEmbeddingIndex(indexPath)
	provider := &mockProvider{fingerprint: "fp", modelID: "m", dimensions: 4}
	searcher := NewSemanticSearcher(idx, provider)

	// Request top 2
	results, _ := searcher.SearchFacts(context.Background(), "query", 2)
	if len(results) != 2 {
		t.Errorf("expected 2 results, got %d", len(results))
	}

	// Request more than available
	results, _ = searcher.SearchFacts(context.Background(), "query", 100)
	if len(results) != 5 {
		t.Errorf("expected 5 results (all available), got %d", len(results))
	}

	// Request 0
	results, _ = searcher.SearchFacts(context.Background(), "query", 0)
	if results != nil {
		t.Errorf("expected nil for k=0, got %v", results)
	}
}

func TestSemanticSearcherRankFacts(t *testing.T) {
	tmpDir, _ := os.MkdirTemp("", "semantic-test-*")
	defer os.RemoveAll(tmpDir)

	entries := map[string][]float32{
		"claim-a": {0.9, 0.1, 0.0, 0.0},
		"claim-b": {0.0, 0.0, 0.9, 0.1},
		"claim-c": {0.5, 0.5, 0.0, 0.0},
	}
	indexPath := createTestIndex(t, tmpDir, entries, 4, "fp")

	idx, _ := LoadEmbeddingIndex(indexPath)
	provider := &mockProvider{
		fingerprint: "fp",
		modelID:     "test",
		dimensions:  4,
		embeddings: map[string][]float32{
			"query": {1.0, 0.0, 0.0, 0.0},
		},
	}

	searcher := NewSemanticSearcher(idx, provider)

	// Rank only specific candidates
	candidates := []string{"claim-b", "claim-a"} // Reverse order
	ranked, err := searcher.RankFacts(context.Background(), "query", candidates)
	if err != nil {
		t.Fatalf("rank facts: %v", err)
	}

	if len(ranked) != 2 {
		t.Fatalf("expected 2 ranked, got %d", len(ranked))
	}

	// claim-a should be ranked higher (more similar to query)
	if ranked[0].GraphClaimID != "claim-a" {
		t.Errorf("expected claim-a first, got %s", ranked[0].GraphClaimID)
	}
}

func TestSemanticSearcherRankFactsWithMissing(t *testing.T) {
	tmpDir, _ := os.MkdirTemp("", "semantic-test-*")
	defer os.RemoveAll(tmpDir)

	entries := map[string][]float32{
		"claim-a": {0.9, 0.1, 0.0, 0.0},
	}
	indexPath := createTestIndex(t, tmpDir, entries, 4, "fp")

	idx, _ := LoadEmbeddingIndex(indexPath)
	provider := &mockProvider{fingerprint: "fp", modelID: "m", dimensions: 4}
	searcher := NewSemanticSearcher(idx, provider)

	// Include a candidate not in the index
	candidates := []string{"claim-a", "nonexistent"}
	ranked, err := searcher.RankFacts(context.Background(), "query", candidates)
	if err != nil {
		t.Fatalf("rank facts: %v", err)
	}

	if len(ranked) != 2 {
		t.Fatalf("expected 2 ranked, got %d", len(ranked))
	}

	// Nonexistent should have score 0
	for _, r := range ranked {
		if r.GraphClaimID == "nonexistent" && r.Score != 0 {
			t.Errorf("expected score 0 for nonexistent, got %v", r.Score)
		}
	}
}

func TestSemanticSearcherSearchFactsWithThreshold(t *testing.T) {
	tmpDir, _ := os.MkdirTemp("", "semantic-test-*")
	defer os.RemoveAll(tmpDir)

	entries := map[string][]float32{
		"claim-high":   {0.99, 0.01, 0.0, 0.0}, // Very similar
		"claim-medium": {0.7, 0.3, 0.0, 0.0},   // Medium similarity
		"claim-low":    {0.1, 0.9, 0.0, 0.0},   // Low similarity
	}
	indexPath := createTestIndex(t, tmpDir, entries, 4, "fp")

	idx, _ := LoadEmbeddingIndex(indexPath)
	provider := &mockProvider{
		fingerprint: "fp",
		modelID:     "test",
		dimensions:  4,
		embeddings: map[string][]float32{
			"query": {1.0, 0.0, 0.0, 0.0},
		},
	}

	searcher := NewSemanticSearcher(idx, provider)

	// High threshold - only very similar
	results, _ := searcher.SearchFactsWithThreshold(context.Background(), "query", 10, 0.95)
	if len(results) != 1 {
		t.Errorf("expected 1 result with threshold 0.95, got %d", len(results))
	}
	if len(results) > 0 && results[0].GraphClaimID != "claim-high" {
		t.Errorf("expected claim-high, got %s", results[0].GraphClaimID)
	}

	// Lower threshold
	results, _ = searcher.SearchFactsWithThreshold(context.Background(), "query", 10, 0.5)
	if len(results) < 2 {
		t.Errorf("expected at least 2 results with threshold 0.5, got %d", len(results))
	}
}

func TestSemanticSearcherDisabledRankFacts(t *testing.T) {
	// Test that disabled searcher preserves original order with zero scores
	searcher := NewSemanticSearcher(nil, nil)

	candidates := []string{"c", "b", "a"}
	ranked, err := searcher.RankFacts(context.Background(), "query", candidates)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(ranked) != 3 {
		t.Fatalf("expected 3, got %d", len(ranked))
	}

	// Should preserve original order
	if ranked[0].GraphClaimID != "c" || ranked[1].GraphClaimID != "b" || ranked[2].GraphClaimID != "a" {
		t.Errorf("order not preserved: %v", ranked)
	}

	// All scores should be 0
	for _, r := range ranked {
		if r.Score != 0 {
			t.Errorf("expected score 0, got %v", r.Score)
		}
	}
}
