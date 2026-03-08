package candidates

import (
	"testing"
)

func TestDefaultConfig(t *testing.T) {
	cfg := DefaultConfig()

	if cfg.LocalityChunkWindow != 3 {
		t.Errorf("expected window 3, got %d", cfg.LocalityChunkWindow)
	}
	if cfg.SimilarityThreshold != 0.75 {
		t.Errorf("expected threshold 0.75, got %f", cfg.SimilarityThreshold)
	}
	if cfg.TopK != 15 {
		t.Errorf("expected top_k 15, got %d", cfg.TopK)
	}
	if cfg.MaxPairsPerDoc != 500 {
		t.Errorf("expected max_pairs 500, got %d", cfg.MaxPairsPerDoc)
	}
}

func TestLocalityCandidates_SameChunk(t *testing.T) {
	claims := []ClaimInfo{
		{Index: 0, ClaimID: "c1", ChunkID: "chunk1", ChunkIndex: 0},
		{Index: 1, ClaimID: "c2", ChunkID: "chunk1", ChunkIndex: 0},
		{Index: 2, ClaimID: "c3", ChunkID: "chunk1", ChunkIndex: 0},
	}

	pairs := LocalityCandidates(claims, 3)

	// 3 claims in same chunk = 3 pairs (0-1, 0-2, 1-2)
	if len(pairs) != 3 {
		t.Errorf("expected 3 pairs, got %d", len(pairs))
	}

	for _, p := range pairs {
		if p.ChunkDistance != 0 {
			t.Errorf("expected chunk distance 0, got %d", p.ChunkDistance)
		}
		if p.Source != SourceLocality {
			t.Errorf("expected source locality, got %s", p.Source)
		}
	}
}

func TestLocalityCandidates_AdjacentChunks(t *testing.T) {
	claims := []ClaimInfo{
		{Index: 0, ClaimID: "c1", ChunkID: "chunk1", ChunkIndex: 0},
		{Index: 1, ClaimID: "c2", ChunkID: "chunk2", ChunkIndex: 1},
	}

	pairs := LocalityCandidates(claims, 3)

	if len(pairs) != 1 {
		t.Errorf("expected 1 pair, got %d", len(pairs))
	}

	if len(pairs) > 0 && pairs[0].ChunkDistance != 1 {
		t.Errorf("expected chunk distance 1, got %d", pairs[0].ChunkDistance)
	}
}

func TestLocalityCandidates_OutsideWindow(t *testing.T) {
	claims := []ClaimInfo{
		{Index: 0, ClaimID: "c1", ChunkID: "chunk1", ChunkIndex: 0},
		{Index: 1, ClaimID: "c2", ChunkID: "chunk5", ChunkIndex: 5}, // 5 chunks away
	}

	pairs := LocalityCandidates(claims, 3) // window of 3

	// Chunks are 5 apart, window is 3, so no pairs
	if len(pairs) != 0 {
		t.Errorf("expected 0 pairs (outside window), got %d", len(pairs))
	}
}

func TestLocalityCandidates_Empty(t *testing.T) {
	pairs := LocalityCandidates(nil, 3)
	if len(pairs) != 0 {
		t.Errorf("expected 0 pairs for empty claims, got %d", len(pairs))
	}

	pairs = LocalityCandidates([]ClaimInfo{{Index: 0}}, 3)
	if len(pairs) != 0 {
		t.Errorf("expected 0 pairs for single claim, got %d", len(pairs))
	}
}

func TestSemanticKNN_Basic(t *testing.T) {
	// Create claims with known embeddings
	claims := []ClaimInfo{
		{Index: 0, Embedding: []float32{1, 0, 0}},
		{Index: 1, Embedding: []float32{0.9, 0.1, 0}},   // similar to 0
		{Index: 2, Embedding: []float32{0, 1, 0}},       // orthogonal
		{Index: 3, Embedding: []float32{0.95, 0.05, 0}}, // very similar to 0
	}

	pairs := SemanticKNN(claims, 2, 0.8)

	// Should find pairs between claims 0, 1, 3 (all similar)
	if len(pairs) == 0 {
		t.Error("expected some semantic pairs")
	}

	// Check that pairs are sorted by similarity
	for i := 1; i < len(pairs); i++ {
		if pairs[i].Similarity > pairs[i-1].Similarity {
			t.Error("pairs should be sorted by similarity descending")
		}
	}
}

func TestSemanticKNN_NoEmbeddings(t *testing.T) {
	claims := []ClaimInfo{
		{Index: 0, Embedding: nil},
		{Index: 1, Embedding: nil},
	}

	pairs := SemanticKNN(claims, 5, 0.5)

	if len(pairs) != 0 {
		t.Errorf("expected 0 pairs without embeddings, got %d", len(pairs))
	}
}

func TestSemanticKNN_BelowThreshold(t *testing.T) {
	claims := []ClaimInfo{
		{Index: 0, Embedding: []float32{1, 0, 0}},
		{Index: 1, Embedding: []float32{0, 1, 0}}, // orthogonal = similarity 0
	}

	pairs := SemanticKNN(claims, 5, 0.5)

	if len(pairs) != 0 {
		t.Errorf("expected 0 pairs below threshold, got %d", len(pairs))
	}
}

func TestCosineSimilarity(t *testing.T) {
	tests := []struct {
		name     string
		a        []float32
		b        []float32
		expected float32
		delta    float32
	}{
		{
			name:     "identical",
			a:        []float32{1, 0, 0},
			b:        []float32{1, 0, 0},
			expected: 1.0,
			delta:    0.001,
		},
		{
			name:     "orthogonal",
			a:        []float32{1, 0, 0},
			b:        []float32{0, 1, 0},
			expected: 0.0,
			delta:    0.001,
		},
		{
			name:     "opposite",
			a:        []float32{1, 0, 0},
			b:        []float32{-1, 0, 0},
			expected: -1.0,
			delta:    0.001,
		},
		{
			name:     "different lengths",
			a:        []float32{1, 0},
			b:        []float32{1, 0, 0},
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

func TestGenerate_LocalityOnly(t *testing.T) {
	claims := []ClaimInfo{
		{Index: 0, ChunkID: "c1", ChunkIndex: 0},
		{Index: 1, ChunkID: "c1", ChunkIndex: 0},
		{Index: 2, ChunkID: "c2", ChunkIndex: 1},
	}

	cfg := Config{
		LocalityChunkWindow: 3,
		IncludeLocality:     true,
		IncludeSemantic:     false,
		MaxPairsPerDoc:      100,
	}

	result := Generate(claims, cfg)

	if result.TotalClaims != 3 {
		t.Errorf("expected 3 total claims, got %d", result.TotalClaims)
	}

	// Should have pairs: (0,1) same chunk, (0,2) adjacent, (1,2) adjacent
	if len(result.Pairs) != 3 {
		t.Errorf("expected 3 pairs, got %d", len(result.Pairs))
	}

	if result.SemanticPairs != 0 {
		t.Errorf("expected 0 semantic pairs, got %d", result.SemanticPairs)
	}
}

func TestGenerate_SemanticOnly(t *testing.T) {
	claims := []ClaimInfo{
		{Index: 0, ChunkID: "c1", ChunkIndex: 0, Embedding: []float32{1, 0, 0}},
		{Index: 1, ChunkID: "c2", ChunkIndex: 10, Embedding: []float32{0.95, 0.05, 0}}, // similar
		{Index: 2, ChunkID: "c3", ChunkIndex: 20, Embedding: []float32{0, 1, 0}},       // different
	}

	cfg := Config{
		SimilarityThreshold: 0.8,
		TopK:                5,
		IncludeLocality:     false,
		IncludeSemantic:     true,
		MaxPairsPerDoc:      100,
	}

	result := Generate(claims, cfg)

	// Should find pair (0,1) due to similarity
	if len(result.Pairs) != 1 {
		t.Errorf("expected 1 pair, got %d", len(result.Pairs))
	}

	if result.LocalityPairs != 0 {
		t.Errorf("expected 0 locality pairs, got %d", result.LocalityPairs)
	}
}

func TestGenerate_Combined(t *testing.T) {
	claims := []ClaimInfo{
		{Index: 0, ChunkID: "c1", ChunkIndex: 0, Embedding: []float32{1, 0, 0}},
		{Index: 1, ChunkID: "c1", ChunkIndex: 0, Embedding: []float32{0.95, 0.05, 0}}, // same chunk AND similar
		{Index: 2, ChunkID: "c2", ChunkIndex: 1, Embedding: []float32{0, 1, 0}},       // adjacent but different
	}

	cfg := Config{
		LocalityChunkWindow: 3,
		SimilarityThreshold: 0.8,
		TopK:                5,
		IncludeLocality:     true,
		IncludeSemantic:     true,
		MaxPairsPerDoc:      100,
	}

	result := Generate(claims, cfg)

	// (0,1) should be marked as "both" since it's same chunk AND similar
	foundBoth := false
	for _, p := range result.Pairs {
		if p.ClaimAIndex == 0 && p.ClaimBIndex == 1 && p.Source == SourceBoth {
			foundBoth = true
		}
	}

	if !foundBoth {
		t.Error("expected pair (0,1) to have source 'both'")
	}

	if result.BothPairs < 1 {
		t.Errorf("expected at least 1 'both' pair, got %d", result.BothPairs)
	}
}

func TestGenerate_MaxPairsCap(t *testing.T) {
	// Create many claims to generate lots of pairs
	claims := make([]ClaimInfo, 10)
	for i := range claims {
		claims[i] = ClaimInfo{
			Index:      i,
			ChunkID:    "c1", // all same chunk
			ChunkIndex: 0,
		}
	}

	cfg := Config{
		LocalityChunkWindow: 3,
		IncludeLocality:     true,
		IncludeSemantic:     false,
		MaxPairsPerDoc:      5, // cap at 5
	}

	result := Generate(claims, cfg)

	// 10 claims in same chunk = 45 pairs, but capped at 5
	if len(result.Pairs) != 5 {
		t.Errorf("expected 5 pairs (capped), got %d", len(result.Pairs))
	}

	if !result.TruncatedByMaxPairs {
		t.Error("expected TruncatedByMaxPairs to be true")
	}
}

func TestEstimateBruteForce(t *testing.T) {
	tests := []struct {
		n        int
		expected int
	}{
		{0, 0},
		{1, 0},
		{2, 1},
		{3, 3},
		{4, 6},
		{10, 45},
		{100, 4950},
	}

	for _, tt := range tests {
		result := EstimateBruteForce(tt.n)
		if result != tt.expected {
			t.Errorf("EstimateBruteForce(%d) = %d, want %d", tt.n, result, tt.expected)
		}
	}
}

func TestComputeReductionRatio(t *testing.T) {
	result := Result{
		TotalClaims: 10, // brute force = 45
		Pairs:       make([]Pair, 10),
	}

	ratio := ComputeReductionRatio(result)

	// 10 pairs out of 45 brute force = ~78% reduction
	expected := 1.0 - 10.0/45.0
	if ratio < expected-0.01 || ratio > expected+0.01 {
		t.Errorf("got ratio %f, expected ~%f", ratio, expected)
	}
}

func TestFindTopKSimilar(t *testing.T) {
	claims := []ClaimInfo{
		{Index: 0, Embedding: []float32{1, 0, 0}},
		{Index: 1, Embedding: []float32{0.9, 0.1, 0}},
		{Index: 2, Embedding: []float32{0, 1, 0}},
		{Index: 3, Embedding: []float32{0.95, 0.05, 0}},
	}

	query := []float32{1, 0, 0}
	results := FindTopKSimilar(query, claims, 2, 0.5)

	if len(results) != 2 {
		t.Errorf("expected 2 results, got %d", len(results))
	}

	// First result should be most similar (index 0 or 3)
	if len(results) > 0 && results[0].Similarity < 0.9 {
		t.Errorf("expected high similarity for top result, got %f", results[0].Similarity)
	}
}

func TestChunkDistance(t *testing.T) {
	claims := []ClaimInfo{
		{Index: 0, ChunkID: "c1", ChunkIndex: 0},
		{Index: 1, ChunkID: "c1", ChunkIndex: 0},
		{Index: 2, ChunkID: "c2", ChunkIndex: 5},
	}

	// Same chunk
	if d := ChunkDistance(claims, 0, 1); d != 0 {
		t.Errorf("expected distance 0, got %d", d)
	}

	// Different chunks
	if d := ChunkDistance(claims, 0, 2); d != 5 {
		t.Errorf("expected distance 5, got %d", d)
	}

	// Invalid indices
	if d := ChunkDistance(claims, -1, 0); d != -1 {
		t.Errorf("expected -1 for invalid index, got %d", d)
	}
}

// Benchmark candidate generation
func BenchmarkGenerate(b *testing.B) {
	// Create 100 claims with embeddings
	claims := make([]ClaimInfo, 100)
	for i := range claims {
		claims[i] = ClaimInfo{
			Index:      i,
			ChunkID:    string(rune('a' + i%10)),
			ChunkIndex: i / 10,
			Embedding:  make([]float32, 384),
		}
		// Simple embedding pattern
		for j := range claims[i].Embedding {
			claims[i].Embedding[j] = float32(i+j) / 1000
		}
	}

	cfg := DefaultConfig()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		Generate(claims, cfg)
	}
}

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
