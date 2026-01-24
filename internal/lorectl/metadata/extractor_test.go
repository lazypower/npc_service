package metadata

import (
	"os"
	"path/filepath"
	"testing"
)

func TestExtractHeadingPath(t *testing.T) {
	tests := []struct {
		name     string
		text     string
		expected []string
	}{
		{
			name:     "single heading",
			text:     "# Chapter 1\nContent here.",
			expected: []string{"Chapter 1"},
		},
		{
			name:     "nested headings",
			text:     "# Chapter 1\n## Section A\n### Subsection i\nContent.",
			expected: []string{"Chapter 1", "Section A", "Subsection i"},
		},
		{
			name:     "no headings",
			text:     "Just plain text.",
			expected: []string{},
		},
		{
			name:     "headings with special chars",
			text:     "# The Dark Forest: Part I\n## Luo Ji's Journey\nContent.",
			expected: []string{"The Dark Forest: Part I", "Luo Ji's Journey"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := extractHeadingPath(tt.text)
			if !equalStringSlices(result, tt.expected) {
				t.Errorf("expected %v, got %v", tt.expected, result)
			}
		})
	}
}

func TestExtractFirstProperNoun(t *testing.T) {
	tests := []struct {
		name     string
		text     string
		expected string
	}{
		{
			name:     "proper noun in first sentence",
			text:     "The Trisolaran fleet approached Earth. They were unstoppable.",
			expected: "Trisolaran",
		},
		{
			name:     "no proper noun",
			text:     "The fleet approached the planet.",
			expected: "",
		},
		{
			name:     "proper noun with punctuation",
			text:     "In the year 2187, Commander Zhang led the mission.",
			expected: "Commander",
		},
		{
			name:     "empty text",
			text:     "",
			expected: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := extractFirstProperNoun(tt.text)
			if result != tt.expected {
				t.Errorf("expected %q, got %q", tt.expected, result)
			}
		})
	}
}

func TestExtractRawMetadata(t *testing.T) {
	// Create temp file
	tmpDir := t.TempDir()
	filePath := filepath.Join(tmpDir, "test_document.md")

	content := `# The Three-Body Problem
## Chapter 1: Silent Spring
The Red Coast Base was located in the Greater Khingan Mountains.
`

	err := os.WriteFile(filePath, []byte(content), 0644)
	if err != nil {
		t.Fatalf("failed to write test file: %v", err)
	}

	// Extract metadata
	meta, err := ExtractRawMetadata(filePath)
	if err != nil {
		t.Fatalf("ExtractRawMetadata failed: %v", err)
	}

	// Verify results
	if meta.FilePath != filePath {
		t.Errorf("expected FilePath %q, got %q", filePath, meta.FilePath)
	}

	if meta.TopLevelTitle != "The Three-Body Problem" {
		t.Errorf("expected TopLevelTitle %q, got %q", "The Three-Body Problem", meta.TopLevelTitle)
	}

	if meta.FirstProperNoun != "Three-Body" {
		t.Errorf("expected FirstProperNoun %q, got %q", "Three-Body", meta.FirstProperNoun)
	}

	expectedHeadings := []string{"The Three-Body Problem", "Chapter 1: Silent Spring"}
	if !equalStringSlices(meta.HeadingPath, expectedHeadings) {
		t.Errorf("expected HeadingPath %v, got %v", expectedHeadings, meta.HeadingPath)
	}

	if meta.RawHash == "" {
		t.Error("expected non-empty RawHash")
	}
}

func equalStringSlices(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
