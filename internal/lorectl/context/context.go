package context

import (
	"fmt"
	"unicode/utf8"
)

// Config defines context window extraction settings
type Config struct {
	Enabled   bool
	PreBytes  int
	PostBytes int
}

// DefaultConfig returns sensible defaults
func DefaultConfig() Config {
	return Config{
		Enabled:   true,
		PreBytes:  80,
		PostBytes: 80,
	}
}

// ExtractWindow extracts context window from raw text using byte offsets
// Returns: pre + hit + post substring
//
// Algorithm:
//
//	pre  = raw_text[max(0, start - pre_bytes) : start]
//	hit  = raw_text[start : end]
//	post = raw_text[end : min(len(raw_text), end + post_bytes)]
//
// Handles boundary conditions:
//   - start-of-file: pre may be shorter than pre_bytes
//   - end-of-file: post may be shorter than post_bytes
//   - invalid offsets: returns error
//
// Unicode safety:
//   - Adjusts boundaries to avoid splitting multi-byte characters
//   - Uses utf8.RuneStart to find valid cut points
func ExtractWindow(rawText string, startOffset, endOffset int, cfg Config) (string, error) {
	if !cfg.Enabled {
		return "", nil
	}

	// Validate offsets
	if startOffset < 0 || endOffset < 0 {
		return "", fmt.Errorf("negative offsets not allowed: start=%d, end=%d", startOffset, endOffset)
	}
	if startOffset > endOffset {
		return "", fmt.Errorf("start_offset > end_offset: %d > %d", startOffset, endOffset)
	}
	if endOffset > len(rawText) {
		return "", fmt.Errorf("end_offset exceeds raw_text length: %d > %d", endOffset, len(rawText))
	}

	// Compute window boundaries
	preStart := max(0, startOffset-cfg.PreBytes)
	postEnd := min(len(rawText), endOffset+cfg.PostBytes)

	// Ensure UTF-8 boundaries (CRITICAL for multi-byte characters)
	preStart = findUTF8Boundary(rawText, preStart, false) // Round down to valid start
	postEnd = findUTF8Boundary(rawText, postEnd, true)    // Round up to valid end

	// Extract window
	window := rawText[preStart:postEnd]

	return window, nil
}

// findUTF8Boundary finds nearest UTF-8 character boundary
// If roundUp=false, rounds down to previous valid boundary
// If roundUp=true, rounds up to next valid boundary
func findUTF8Boundary(s string, offset int, roundUp bool) int {
	if offset <= 0 {
		return 0
	}
	if offset >= len(s) {
		return len(s)
	}

	// Check if already at valid boundary
	if utf8.RuneStart(s[offset]) {
		return offset
	}

	if roundUp {
		// Scan forward to next rune start
		for offset < len(s) && !utf8.RuneStart(s[offset]) {
			offset++
		}
	} else {
		// Scan backward to previous rune start
		for offset > 0 && !utf8.RuneStart(s[offset]) {
			offset--
		}
	}

	return offset
}

// ExtractWindowSafe is a convenience wrapper that returns empty string on error.
// Use for non-critical context extraction where failures should not block processing.
func ExtractWindowSafe(rawText string, startOffset, endOffset int, cfg Config) string {
	window, err := ExtractWindow(rawText, startOffset, endOffset, cfg)
	if err != nil {
		return ""
	}
	return window
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
