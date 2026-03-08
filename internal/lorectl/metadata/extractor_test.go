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

func TestExtractFrontmatter(t *testing.T) {
	tests := []struct {
		name     string
		content  string
		expected *DocumentFrontmatter
	}{
		{
			name: "valid YAML with all fields",
			content: `---
type: faction
id: fac_beshat
title: Beshat
tier: insider
world: thren
timeline: ancient
aliases:
  - beshat
  - the_beshat
tags:
  - culture
  - koraf
source: "[[Beshat - Iron Mongers]]"
---

# Beshat

Content here.
`,
			expected: &DocumentFrontmatter{
				ID:       "fac_beshat",
				Type:     "faction",
				Title:    "Beshat",
				Tier:     "insider",
				World:    "thren",
				Timeline: "ancient",
				Aliases:  []string{"beshat", "the_beshat"},
				Tags:     []string{"culture", "koraf"},
				Source:   "[[Beshat - Iron Mongers]]",
			},
		},
		{
			name: "valid YAML with minimal fields",
			content: `---
id: per_marcus
tier: public
---

# Marcus

Content here.
`,
			expected: &DocumentFrontmatter{
				ID:   "per_marcus",
				Tier: "public",
			},
		},
		{
			name:     "no frontmatter",
			content:  "# Just a Title\n\nContent without frontmatter.",
			expected: nil,
		},
		{
			name:     "malformed YAML",
			content:  "---\nid: test\ntier: [invalid yaml\n---\n\nContent.",
			expected: nil,
		},
		{
			name:     "missing closing delimiter",
			content:  "---\nid: test\ntier: public\n\nContent without closing delimiter.",
			expected: nil,
		},
		{
			name: "tier normalization in frontmatter",
			content: `---
id: test
tier: INSIDER
---

Content.
`,
			expected: &DocumentFrontmatter{
				ID:   "test",
				Tier: "insider",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := ExtractFrontmatter(tt.content)

			if tt.expected == nil {
				if result != nil {
					t.Errorf("expected nil, got %+v", result)
				}
				return
			}

			if result == nil {
				t.Fatalf("expected non-nil result, got nil")
			}

			if result.ID != tt.expected.ID {
				t.Errorf("ID: expected %q, got %q", tt.expected.ID, result.ID)
			}
			if result.Type != tt.expected.Type {
				t.Errorf("Type: expected %q, got %q", tt.expected.Type, result.Type)
			}
			if result.Title != tt.expected.Title {
				t.Errorf("Title: expected %q, got %q", tt.expected.Title, result.Title)
			}
			if result.Tier != tt.expected.Tier {
				t.Errorf("Tier: expected %q, got %q", tt.expected.Tier, result.Tier)
			}
			if result.World != tt.expected.World {
				t.Errorf("World: expected %q, got %q", tt.expected.World, result.World)
			}
			if result.Timeline != tt.expected.Timeline {
				t.Errorf("Timeline: expected %q, got %q", tt.expected.Timeline, result.Timeline)
			}
			if result.Source != tt.expected.Source {
				t.Errorf("Source: expected %q, got %q", tt.expected.Source, result.Source)
			}
			if !equalStringSlices(result.Aliases, tt.expected.Aliases) {
				t.Errorf("Aliases: expected %v, got %v", tt.expected.Aliases, result.Aliases)
			}
			if !equalStringSlices(result.Tags, tt.expected.Tags) {
				t.Errorf("Tags: expected %v, got %v", tt.expected.Tags, result.Tags)
			}
		})
	}
}

func TestNormalizeTier(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{name: "public lowercase", input: "public", expected: "public"},
		{name: "private lowercase", input: "private", expected: "private"},
		{name: "insider lowercase", input: "insider", expected: "insider"},
		{name: "secret lowercase", input: "secret", expected: "secret"},
		{name: "forbidden lowercase", input: "forbidden", expected: "forbidden"},
		{name: "public uppercase", input: "PUBLIC", expected: "public"},
		{name: "insider mixed case", input: "InSiDeR", expected: "insider"},
		{name: "rumors legacy alias", input: "rumors", expected: "private"},
		{name: "RUMORS legacy alias uppercase", input: "RUMORS", expected: "private"},
		{name: "invalid tier", input: "unknown", expected: "public"},
		{name: "empty string", input: "", expected: "public"},
		{name: "whitespace", input: "  public  ", expected: "public"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := NormalizeTier(tt.input)
			if result != tt.expected {
				t.Errorf("expected %q, got %q", tt.expected, result)
			}
		})
	}
}

func TestExtractRawMetadataWithFrontmatter(t *testing.T) {
	// Create temp file with frontmatter
	tmpDir := t.TempDir()
	filePath := filepath.Join(tmpDir, "lore_doc.md")

	content := `---
type: person
id: per_arkan
title: Arkan the Innkeeper
tier: public
world: thren
---

# Arkan the Innkeeper

Arkan runs the Golden Goose tavern in the merchant district.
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

	// Verify frontmatter was extracted
	if meta.Frontmatter == nil {
		t.Fatal("expected Frontmatter to be non-nil")
	}

	if meta.Frontmatter.ID != "per_arkan" {
		t.Errorf("expected Frontmatter.ID %q, got %q", "per_arkan", meta.Frontmatter.ID)
	}

	if meta.Frontmatter.Tier != "public" {
		t.Errorf("expected Frontmatter.Tier %q, got %q", "public", meta.Frontmatter.Tier)
	}

	if meta.Frontmatter.World != "thren" {
		t.Errorf("expected Frontmatter.World %q, got %q", "thren", meta.Frontmatter.World)
	}
}

func TestExtractRawMetadataWithoutFrontmatter(t *testing.T) {
	// Create temp file without frontmatter
	tmpDir := t.TempDir()
	filePath := filepath.Join(tmpDir, "plain_doc.md")

	content := `# Plain Document

This document has no frontmatter.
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

	// Verify frontmatter is nil (backwards compatible)
	if meta.Frontmatter != nil {
		t.Errorf("expected Frontmatter to be nil, got %+v", meta.Frontmatter)
	}

	// Other metadata should still work
	if meta.TopLevelTitle != "Plain Document" {
		t.Errorf("expected TopLevelTitle %q, got %q", "Plain Document", meta.TopLevelTitle)
	}
}
