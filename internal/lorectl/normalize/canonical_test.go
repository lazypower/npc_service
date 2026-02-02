package normalize

import (
	"testing"
)

func TestCanonicalClaimText(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "lowercase",
			input:    "Hello World",
			expected: "hello world",
		},
		{
			name:     "collapse whitespace",
			input:    "hello    world",
			expected: "hello world",
		},
		{
			name:     "strip punctuation",
			input:    "Hello, World!",
			expected: "hello world",
		},
		{
			name:     "preserve intra-word apostrophe",
			input:    "don't stop",
			expected: "don't stop",
		},
		{
			name:     "preserve intra-word hyphen",
			input:    "well-known fact",
			expected: "well-known fact",
		},
		{
			name:     "strip leading apostrophe",
			input:    "'quoted text'",
			expected: "quoted text",
		},
		{
			name:     "strip trailing hyphen",
			input:    "word-",
			expected: "word",
		},
		{
			name:     "complex case",
			input:    "The dragon's fire-breath scorched the earth!",
			expected: "the dragon's fire-breath scorched the earth",
		},
		{
			name:     "trim whitespace",
			input:    "  hello world  ",
			expected: "hello world",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := CanonicalClaimText(tt.input)
			if result != tt.expected {
				t.Errorf("got %q, want %q", result, tt.expected)
			}
		})
	}
}

func TestCanonicalEvidenceQuote(t *testing.T) {
	// Should behave the same as CanonicalClaimText
	input := "The evidence, clearly stated!"
	expected := "the evidence clearly stated"

	result := CanonicalEvidenceQuote(input)
	if result != expected {
		t.Errorf("got %q, want %q", result, expected)
	}
}

func TestComputeClaimID(t *testing.T) {
	// Test determinism
	docID := "doc123"
	claimText := "Magic is forbidden"
	evidence := "No spellwork permitted"

	id1 := ComputeClaimID(docID, claimText, evidence)
	id2 := ComputeClaimID(docID, claimText, evidence)

	if id1 != id2 {
		t.Errorf("claim ID not deterministic: %s != %s", id1, id2)
	}

	// Test format (16 hex chars)
	if len(id1) != 16 {
		t.Errorf("claim ID length: got %d, want 16", len(id1))
	}

	// Test that different inputs produce different IDs
	id3 := ComputeClaimID(docID, "Different claim", evidence)
	if id1 == id3 {
		t.Error("different claims should produce different IDs")
	}

	// Test that canonical normalization is applied
	// These should produce the same ID due to canonicalization
	id4 := ComputeClaimID(docID, "MAGIC IS FORBIDDEN!", evidence)
	id5 := ComputeClaimID(docID, "magic is forbidden", evidence)
	if id4 != id5 {
		t.Errorf("canonicalization should produce same ID: %s != %s", id4, id5)
	}
}

func TestComputeRelationID(t *testing.T) {
	sourceID := "abc123"
	targetID := "def456"
	relType := "influences"
	direction := "->"

	id1 := ComputeRelationID(sourceID, targetID, relType, direction)
	id2 := ComputeRelationID(sourceID, targetID, relType, direction)

	if id1 != id2 {
		t.Errorf("relation ID not deterministic: %s != %s", id1, id2)
	}

	if len(id1) != 16 {
		t.Errorf("relation ID length: got %d, want 16", len(id1))
	}

	// Different direction should produce different ID
	id3 := ComputeRelationID(sourceID, targetID, relType, "<-")
	if id1 == id3 {
		t.Error("different direction should produce different ID")
	}
}

func TestComputeDocID(t *testing.T) {
	path := "/path/to/document.md"

	id1 := ComputeDocID(path)
	id2 := ComputeDocID(path)

	if id1 != id2 {
		t.Errorf("doc ID not deterministic: %s != %s", id1, id2)
	}

	if len(id1) != 16 {
		t.Errorf("doc ID length: got %d, want 16", len(id1))
	}
}

func TestTokenJaccard(t *testing.T) {
	tests := []struct {
		name     string
		a        string
		b        string
		expected float64
		delta    float64
	}{
		{
			name:     "identical",
			a:        "hello world",
			b:        "hello world",
			expected: 1.0,
			delta:    0.001,
		},
		{
			name:     "completely different",
			a:        "hello world",
			b:        "foo bar",
			expected: 0.0,
			delta:    0.001,
		},
		{
			name:     "partial overlap",
			a:        "hello world",
			b:        "hello there",
			expected: 0.333, // 1 / 3
			delta:    0.01,
		},
		{
			name:     "empty strings",
			a:        "",
			b:        "",
			expected: 1.0,
			delta:    0.001,
		},
		{
			name:     "one empty",
			a:        "hello",
			b:        "",
			expected: 0.0,
			delta:    0.001,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := TokenJaccard(tt.a, tt.b)
			diff := result - tt.expected
			if diff < -tt.delta || diff > tt.delta {
				t.Errorf("got %f, want %f (±%f)", result, tt.expected, tt.delta)
			}
		})
	}
}

func TestTrigramJaccard(t *testing.T) {
	tests := []struct {
		name     string
		a        string
		b        string
		expected float64
		delta    float64
	}{
		{
			name:     "identical",
			a:        "hello world",
			b:        "hello world",
			expected: 1.0,
			delta:    0.001,
		},
		{
			name:     "similar strings",
			a:        "hello world",
			b:        "hello worlds",
			expected: 0.8, // high overlap
			delta:    0.15,
		},
		{
			name:     "completely different",
			a:        "abc",
			b:        "xyz",
			expected: 0.0,
			delta:    0.001,
		},
		{
			name:     "empty strings",
			a:        "",
			b:        "",
			expected: 1.0,
			delta:    0.001,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := TrigramJaccard(tt.a, tt.b)
			diff := result - tt.expected
			if diff < -tt.delta || diff > tt.delta {
				t.Errorf("got %f, want %f (±%f)", result, tt.expected, tt.delta)
			}
		})
	}
}

func TestIsDuplicateClaim(t *testing.T) {
	tests := []struct {
		name        string
		claimA      string
		evidenceA   string
		claimB      string
		evidenceB   string
		isDuplicate bool
	}{
		{
			name:        "identical claims",
			claimA:      "Magic is forbidden in Ornata",
			evidenceA:   "No spellwork is permitted",
			claimB:      "Magic is forbidden in Ornata",
			evidenceB:   "No spellwork is permitted",
			isDuplicate: true,
		},
		{
			name:        "same claim different case",
			claimA:      "MAGIC IS FORBIDDEN",
			evidenceA:   "no spellwork is permitted",
			claimB:      "magic is forbidden",
			evidenceB:   "No Spellwork Is Permitted",
			isDuplicate: true,
		},
		{
			name:        "different claims",
			claimA:      "Magic is forbidden",
			evidenceA:   "No spellwork is permitted",
			claimB:      "Dragons are real",
			evidenceB:   "The dragon breathed fire",
			isDuplicate: false,
		},
		{
			name:        "similar claim different evidence",
			claimA:      "Magic is forbidden",
			evidenceA:   "No spellwork is permitted",
			claimB:      "Magic is forbidden",
			evidenceB:   "Completely different evidence text here",
			isDuplicate: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := IsDuplicateClaim(tt.claimA, tt.evidenceA, tt.claimB, tt.evidenceB)
			if result != tt.isDuplicate {
				t.Errorf("got %v, want %v", result, tt.isDuplicate)
			}
		})
	}
}

func TestTokenize(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected []string
	}{
		{
			name:     "simple words",
			input:    "hello world",
			expected: []string{"hello", "world"},
		},
		{
			name:     "with punctuation",
			input:    "hello, world!",
			expected: []string{"hello", "world"},
		},
		{
			name:     "mixed case",
			input:    "Hello WORLD",
			expected: []string{"hello", "world"},
		},
		{
			name:     "numbers",
			input:    "test123 456",
			expected: []string{"test123", "456"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := tokenize(tt.input)
			if len(result) != len(tt.expected) {
				t.Errorf("got %v, want %v", result, tt.expected)
				return
			}
			for i := range result {
				if result[i] != tt.expected[i] {
					t.Errorf("token %d: got %q, want %q", i, result[i], tt.expected[i])
				}
			}
		})
	}
}

func TestTrigrams(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected []string
	}{
		{
			name:     "hello",
			input:    "hello",
			expected: []string{"hel", "ell", "llo"},
		},
		{
			name:     "short string",
			input:    "ab",
			expected: []string{"ab"},
		},
		{
			name:     "empty string",
			input:    "",
			expected: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := trigrams(tt.input)
			if len(result) != len(tt.expected) {
				t.Errorf("got %v, want %v", result, tt.expected)
				return
			}
			for i := range result {
				if result[i] != tt.expected[i] {
					t.Errorf("trigram %d: got %q, want %q", i, result[i], tt.expected[i])
				}
			}
		})
	}
}

// Benchmark canonicalization
func BenchmarkCanonicalClaimText(b *testing.B) {
	text := "The Dragon's Fire-Breath Scorched the Earth, Leaving Nothing but Ash!"

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		CanonicalClaimText(text)
	}
}

func BenchmarkComputeClaimID(b *testing.B) {
	docID := "doc123"
	claimText := "Magic is forbidden within the city walls"
	evidence := "No spellwork is permitted inside"

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ComputeClaimID(docID, claimText, evidence)
	}
}

func BenchmarkIsDuplicateClaim(b *testing.B) {
	claimA := "Magic is forbidden within the city walls"
	evidenceA := "No spellwork is permitted inside the settlement"
	claimB := "Magic is prohibited in the city"
	evidenceB := "Spellwork is not allowed in the settlement"

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		IsDuplicateClaim(claimA, evidenceA, claimB, evidenceB)
	}
}
