package metadata

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"gopkg.in/yaml.v3"
)

// DocumentFrontmatter holds lore document metadata from YAML frontmatter
type DocumentFrontmatter struct {
	ID       string   `yaml:"id"`
	Type     string   `yaml:"type"`
	Title    string   `yaml:"title"`
	Tier     string   `yaml:"tier"`
	World    string   `yaml:"world"`
	Timeline string   `yaml:"timeline"`
	Aliases  []string `yaml:"aliases"`
	Tags     []string `yaml:"tags"`
	Source   string   `yaml:"source"`
}

// RawMetadata holds metadata extracted from unsanitized document
type RawMetadata struct {
	FilePath        string
	RawText         string
	RawHash         string
	HeadingPath     []string
	TopLevelTitle   string
	FirstProperNoun string
	Frontmatter     *DocumentFrontmatter // nil if not present
}

// ExtractRawMetadata performs Pass A: raw metadata extraction
// Input: untouched file bytes
// Output: metadata for noun hint resolution
func ExtractRawMetadata(filePath string) (*RawMetadata, error) {
	// Read raw file
	content, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("read file: %w", err)
	}

	rawText := string(content)

	// Compute raw hash
	hash := sha256.Sum256(content)
	rawHash := hex.EncodeToString(hash[:])

	// Extract frontmatter (may be nil if not present)
	frontmatter := ExtractFrontmatter(rawText)

	// Extract heading hierarchy
	headingPath := extractHeadingPath(rawText)

	// Extract top-level title (first H1 or filename fallback)
	topLevelTitle := extractTopLevelTitle(rawText, filePath)

	// Extract first proper noun from first sentence
	firstProperNoun := extractFirstProperNoun(rawText)

	return &RawMetadata{
		FilePath:        filePath,
		RawText:         rawText,
		RawHash:         rawHash,
		HeadingPath:     headingPath,
		TopLevelTitle:   topLevelTitle,
		FirstProperNoun: firstProperNoun,
		Frontmatter:     frontmatter,
	}, nil
}

// ExtractFrontmatter parses YAML frontmatter from lore document.
// Returns nil if no frontmatter found or if parsing fails (backwards-compatible).
func ExtractFrontmatter(content string) *DocumentFrontmatter {
	// Check for frontmatter delimiter
	if !strings.HasPrefix(content, "---") {
		return nil
	}

	// Find the closing delimiter
	rest := content[3:] // Skip opening "---"
	endIdx := strings.Index(rest, "\n---")
	if endIdx == -1 {
		return nil
	}

	// Extract YAML content (skip the leading newline after ---)
	yamlContent := rest[:endIdx]
	yamlContent = strings.TrimPrefix(yamlContent, "\n")

	// Parse YAML
	var fm DocumentFrontmatter
	if err := yaml.Unmarshal([]byte(yamlContent), &fm); err != nil {
		log.Printf("WARNING: Failed to parse frontmatter YAML: %v", err)
		return nil
	}

	// Normalize tier
	fm.Tier = NormalizeTier(fm.Tier)

	return &fm
}

// NormalizeTier normalizes tier values to canonical lowercase form.
// Invalid or empty tiers default to "public".
func NormalizeTier(tier string) string {
	normalized := strings.ToLower(strings.TrimSpace(tier))
	switch normalized {
	case "public", "private", "insider", "secret", "forbidden":
		return normalized
	case "rumors":
		return "private" // Legacy alias
	default:
		if tier != "" {
			log.Printf("WARNING: Invalid tier %q, defaulting to public", tier)
		}
		return "public"
	}
}

// extractHeadingPath extracts markdown heading hierarchy
// Returns: ["Chapter 1", "Section A", "Subsection i"]
func extractHeadingPath(text string) []string {
	var headings []string
	scanner := bufio.NewScanner(strings.NewReader(text))

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())

		// Match markdown headings: # Heading, ## Heading, etc.
		if strings.HasPrefix(line, "#") {
			// Extract heading text (remove # symbols)
			heading := strings.TrimSpace(strings.TrimLeft(line, "#"))
			if heading != "" {
				headings = append(headings, heading)
			}
		}
	}

	return headings
}

// extractTopLevelTitle extracts first H1 heading or filename fallback
func extractTopLevelTitle(text, filePath string) string {
	scanner := bufio.NewScanner(strings.NewReader(text))

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())

		// Match H1 heading: # Title
		if strings.HasPrefix(line, "# ") && !strings.HasPrefix(line, "## ") {
			title := strings.TrimSpace(strings.TrimPrefix(line, "#"))
			if title != "" {
				return title
			}
		}
	}

	// Fallback: derive from filename
	return deriveFilenameTitle(filePath)
}

// deriveFilenameTitle converts filename to title
// Example: "the_dark_forest.md" → "The Dark Forest"
func deriveFilenameTitle(filePath string) string {
	base := filepath.Base(filePath)

	// Remove extension
	name := strings.TrimSuffix(base, filepath.Ext(base))

	// Replace underscores/hyphens with spaces
	name = strings.ReplaceAll(name, "_", " ")
	name = strings.ReplaceAll(name, "-", " ")

	// Title case (capitalize first letter of each word)
	words := strings.Fields(name)
	for i, word := range words {
		if len(word) > 0 {
			words[i] = strings.ToUpper(word[:1]) + word[1:]
		}
	}

	return strings.Join(words, " ")
}

// extractFirstProperNoun finds first capitalized word in first sentence
// Returns: first proper noun or empty string
func extractFirstProperNoun(text string) string {
	// Find first sentence (up to . ! ?)
	sentenceEnd := strings.IndexAny(text, ".!?")
	if sentenceEnd == -1 {
		sentenceEnd = len(text)
	}

	firstSentence := text[:sentenceEnd]

	// Tokenize and find first capitalized word (not at sentence start)
	words := strings.Fields(firstSentence)

	for i, word := range words {
		// Skip first word (sentence start is always capitalized)
		if i == 0 {
			continue
		}

		// Clean punctuation
		cleaned := strings.Trim(word, ".,;:!?\"'()[]{}—–-")

		// Check if capitalized and not a common article/preposition
		if len(cleaned) > 0 && unicode.IsUpper(rune(cleaned[0])) {
			lower := strings.ToLower(cleaned)
			if lower != "the" && lower != "a" && lower != "an" && lower != "of" && lower != "in" && lower != "at" && lower != "on" && lower != "to" {
				return cleaned
			}
		}
	}

	return ""
}
