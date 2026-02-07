package loreengine

import (
	"testing"
)

func TestNormalizeEntityID(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "simple lowercase",
			input: "beshat",
			want:  "beshat",
		},
		{
			name:  "with angle brackets",
			input: "<beshat>",
			want:  "beshat",
		},
		{
			name:  "mixed case",
			input: "The Beshat",
			want:  "the-beshat",
		},
		{
			name:  "with punctuation",
			input: "Koraf (maker's mark)",
			want:  "koraf-makers-mark",
		},
		{
			name:  "multiple spaces",
			input: "  Iron   Mongers  ",
			want:  "iron-mongers",
		},
		{
			name:  "angle brackets and spaces",
			input: "<gold lattice structures>",
			want:  "gold-lattice-structures",
		},
		{
			name:  "unicode json escaped",
			input: "\u003cornata\u003e", // <ornata>
			want:  "ornata",
		},
		{
			name:  "complex example",
			input: "<The Silent Oracle's Domain>",
			want:  "the-silent-oracles-domain",
		},
		{
			name:  "hyphens preserved",
			input: "iron-work",
			want:  "iron-work",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := NormalizeEntityID(tt.input)
			if got != tt.want {
				t.Errorf("NormalizeEntityID(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestIsGarbageEntity(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  bool
	}{
		// Garbage - stop words
		{"pronoun my", "my", true},
		{"pronoun with brackets", "<my>", true},
		{"article the", "the", true},
		{"short word", "a", true},
		{"two chars", "it", true},
		{"common word are", "are", true},
		{"common word is", "is", true},
		{"preposition with", "with", true},

		// Garbage - abstract nouns without anchors
		{"abstract character", "character", true},
		{"abstract sound", "sound", true},
		{"abstract word", "word", true},
		{"abstract patterns", "patterns", true},
		{"abstract philosophy", "philosophy", true},
		{"vague expensive", "expensive", true},
		{"vague consequential", "consequential", true},

		// Garbage - possessive fragments (their-* and "their " with space)
		{"possessive their-bones", "their-bones", true},
		{"possessive their bones space", "their bones", true}, // canonical name with space
		{"possessive Their Bones caps", "Their Bones", true},  // mixed case
		{"possessive their-structure", "their-structure", true},
		{"possessive their-identity", "their-identity-through-koraf", true},

		// Garbage - vague adjectives (*-ish, neutral-*)
		{"vague rare-ish", "rare-ish", true},
		{"vague neutral-by-design", "neutral-by-design", true},
		{"vague small-ish", "small-ish", true},

		// Garbage - clause remnants (of-*, through-*, known-as-*)
		{"remnant of-ore", "of-ore", true},
		{"remnant known-as", "known-as-the-ironmongers", true},
		{"remnant colloquially-known-as", "colloquially-known-as-the-iron-mongers", true},
		{"remnant firmly-catalogued", "firmly-catalogued-as-the-beshat", true},

		// Valid - should NOT be filtered
		{"proper noun", "The Beshat", false},
		{"place name", "Ornata", false},
		{"faction name", "Iron Mongers", false},
		{"person name", "King Aldric", false},
		{"compound name", "gold lattice structures", false},
		{"three letter word that's valid", "oak", false}, // not in stop list
		{"cultural concept koraf", "koraf", false},       // specific term, not abstract
		{"named entity silent-oracle", "silent-oracle", false},
		{"item leyline-draught", "leyline-draught", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := IsGarbageEntity(tt.input)
			if got != tt.want {
				t.Errorf("IsGarbageEntity(%q) = %v, want %v", tt.input, got, tt.want)
			}
		})
	}
}

func TestCleanDisplayName(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "clean name unchanged",
			input: "The Beshat",
			want:  "The Beshat",
		},
		{
			name:  "angle brackets removed",
			input: "<ornata physiology>",
			want:  "ornata physiology",
		},
		{
			name:  "double quotes removed",
			input: `"The Silent Oracle"`,
			want:  "The Silent Oracle",
		},
		{
			name:  "single quotes removed",
			input: "'Iron Mongers'",
			want:  "Iron Mongers",
		},
		{
			name:  "whitespace trimmed",
			input: "  The Beshat  ",
			want:  "The Beshat",
		},
		{
			name:  "multiple spaces collapsed",
			input: "The   Beshat   Clan",
			want:  "The Beshat Clan",
		},
		{
			name:  "combined LLM pollution",
			input: "  <\"ornata physiology\">  ",
			want:  "ornata physiology",
		},
		{
			name:  "unicode angle brackets",
			input: "\u003cornata\u003e",
			want:  "ornata",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := CleanDisplayName(tt.input)
			if got != tt.want {
				t.Errorf("CleanDisplayName(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestDomainFromCategory(t *testing.T) {
	tests := []struct {
		category string
		want     string
	}{
		{"person", "characters"},
		{"Person", "characters"},
		{"PERSON", "characters"},
		{"group", "factions"},
		{"location", "geography"},
		{"item", "artifacts"},
		{"concept", "metaphysics"},
		{"event", "history"},
		{"creature", "bestiary"},
		{"time_period", "history"},
		{"term", "culture"},
		{"unknown", "misc"},
		{"", "misc"},
	}

	for _, tt := range tests {
		t.Run(tt.category, func(t *testing.T) {
			got := DomainFromCategory(tt.category)
			if got != tt.want {
				t.Errorf("DomainFromCategory(%q) = %q, want %q", tt.category, got, tt.want)
			}
		})
	}
}

func TestDedupeStrings(t *testing.T) {
	tests := []struct {
		name  string
		input []string
		want  []string
	}{
		{
			name:  "no duplicates",
			input: []string{"a", "b", "c"},
			want:  []string{"a", "b", "c"},
		},
		{
			name:  "with duplicates",
			input: []string{"a", "b", "a", "c", "b"},
			want:  []string{"a", "b", "c"},
		},
		{
			name:  "all same",
			input: []string{"a", "a", "a"},
			want:  []string{"a"},
		},
		{
			name:  "empty",
			input: []string{},
			want:  []string{},
		},
		{
			name:  "nil",
			input: nil,
			want:  []string{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := DedupeStrings(tt.input)
			if len(got) != len(tt.want) {
				t.Errorf("DedupeStrings() len = %d, want %d", len(got), len(tt.want))
				return
			}
			for i, v := range got {
				if v != tt.want[i] {
					t.Errorf("DedupeStrings()[%d] = %q, want %q", i, v, tt.want[i])
				}
			}
		})
	}
}

func TestGenerateOneLiner(t *testing.T) {
	tests := []struct {
		name       string
		facts      []CanonicalFact
		entityName string
		want       string
	}{
		{
			name:       "no facts",
			facts:      nil,
			entityName: "The Beshat",
			want:       "The Beshat",
		},
		{
			name: "short fact",
			facts: []CanonicalFact{
				{Text: "The Beshat are ironworkers"},
			},
			entityName: "The Beshat",
			want:       "The Beshat are ironworkers",
		},
		{
			name: "long fact truncated",
			facts: []CanonicalFact{
				{Text: "This is a very long fact that exceeds one hundred characters and should be truncated to fit within the limit."},
			},
			entityName: "Test",
			want:       "This is a very long fact that exceeds one hundred characters and should be truncated to fit withi...",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := GenerateOneLiner(tt.facts, tt.entityName)
			if got != tt.want {
				t.Errorf("GenerateOneLiner() = %q, want %q", got, tt.want)
			}
		})
	}
}
