package metadata

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"
)

// RawMetadata holds metadata extracted from unsanitized document
type RawMetadata struct {
	FilePath        string
	RawText         string
	RawHash         string
	HeadingPath     []string
	TopLevelTitle   string
	FirstProperNoun string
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
	}, nil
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
