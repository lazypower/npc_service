package context

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestExtractWindow_Basic(t *testing.T) {
	cfg := Config{Enabled: true, PreBytes: 10, PostBytes: 10}
	rawText := "The quick brown fox jumps over the lazy dog."

	// Extract "brown fox" with 10 bytes pre/post
	// "brown fox" is at positions 10-19
	// Pre: positions 0-10 = "The quick "
	// Hit: positions 10-19 = "brown fox"
	// Post: positions 19-29 = " jumps ove"
	window, err := ExtractWindow(rawText, 10, 19, cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	expected := "The quick brown fox jumps ove"
	if window != expected {
		t.Errorf("expected %q, got %q", expected, window)
	}
}

func TestExtractWindow_StartOfFile(t *testing.T) {
	cfg := Config{Enabled: true, PreBytes: 100, PostBytes: 10}
	rawText := "The quick brown fox"

	// Extract "The" at start of file (positions 0-3)
	// Pre: empty (start of file)
	// Hit: "The"
	// Post: " quick bro" (10 bytes)
	window, err := ExtractWindow(rawText, 0, 3, cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	expected := "The quick bro"
	if window != expected {
		t.Errorf("expected %q, got %q", expected, window)
	}
}

func TestExtractWindow_EndOfFile(t *testing.T) {
	cfg := Config{Enabled: true, PreBytes: 10, PostBytes: 100}
	rawText := "The quick brown fox"

	// Extract "fox" at end of file (positions 16-19)
	// Pre: "ick brown " (10 bytes before position 16, starting at position 6)
	// Hit: "fox"
	// Post: empty (end of file)
	window, err := ExtractWindow(rawText, 16, 19, cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	expected := "ick brown fox"
	if window != expected {
		t.Errorf("expected %q, got %q", expected, window)
	}
}

func TestExtractWindow_Unicode(t *testing.T) {
	cfg := Config{Enabled: true, PreBytes: 5, PostBytes: 5}
	rawText := "Hello 世界 world"

	// Extract "世界" (multi-byte characters)
	// "世" is 3 bytes (E4 B8 96), "界" is 3 bytes (E7 95 8C)
	window, err := ExtractWindow(rawText, 6, 12, cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Should not split multi-byte characters
	if !utf8.ValidString(window) {
		t.Errorf("window contains invalid UTF-8: %q", window)
	}

	// Should contain the Unicode characters
	if !strings.Contains(window, "世界") {
		t.Errorf("window should contain Unicode characters: %q", window)
	}
}

func TestExtractWindow_ZeroLength(t *testing.T) {
	cfg := Config{Enabled: true, PreBytes: 10, PostBytes: 10}
	rawText := "The quick brown fox"

	// Zero-length evidence (start == end at position 10)
	// Pre: "The quick " (10 bytes before position 10)
	// Hit: "" (empty)
	// Post: "brown fox" (10 bytes after position 10, but only 9 available)
	window, err := ExtractWindow(rawText, 10, 10, cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	expected := "The quick brown fox"
	if window != expected {
		t.Errorf("expected %q, got %q", expected, window)
	}
}

func TestExtractWindow_Disabled(t *testing.T) {
	cfg := Config{Enabled: false, PreBytes: 10, PostBytes: 10}
	rawText := "The quick brown fox"

	window, err := ExtractWindow(rawText, 10, 19, cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Should return empty string when disabled
	if window != "" {
		t.Errorf("expected empty string, got %q", window)
	}
}

func TestExtractWindow_InvalidOffsets(t *testing.T) {
	cfg := Config{Enabled: true, PreBytes: 10, PostBytes: 10}
	rawText := "The quick brown fox"

	tests := []struct {
		name  string
		start int
		end   int
	}{
		{"negative start", -1, 10},
		{"negative end", 0, -1},
		{"start > end", 10, 5},
		{"end > length", 0, 100},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ExtractWindow(rawText, tt.start, tt.end, cfg)
			if err == nil {
				t.Errorf("expected error for %s", tt.name)
			}
		})
	}
}

func TestExtractWindowSafe_ErrorHandling(t *testing.T) {
	cfg := Config{Enabled: true, PreBytes: 10, PostBytes: 10}
	rawText := "The quick brown fox"

	// Should return empty string on error (not panic)
	window := ExtractWindowSafe(rawText, -1, 10, cfg)
	if window != "" {
		t.Errorf("expected empty string on error, got %q", window)
	}
}

func TestFindUTF8Boundary(t *testing.T) {
	// "世" is 3 bytes: E4 B8 96
	// "界" is 3 bytes: E7 95 8C
	text := "Hello世界"

	// Offset 5 is at "世界" (start of "世")
	// Offset 6 is in the middle of "世" (invalid)
	// Offset 7 is in the middle of "世" (invalid)
	// Offset 8 is at "界" (start of "界")

	tests := []struct {
		offset   int
		roundUp  bool
		expected int
	}{
		{5, false, 5}, // Already at rune start
		{6, false, 5}, // Middle of "世", adjust to start
		{7, false, 5}, // Middle of "世", adjust to start
		{8, false, 8}, // Already at rune start
		{9, false, 8}, // Middle of "界", adjust to start
		{5, true, 5},  // Already at rune start
		{6, true, 8},  // Middle of "世", adjust to next start
		{7, true, 8},  // Middle of "世", adjust to next start
		{8, true, 8},  // Already at rune start
		{9, true, 11}, // Middle of "界", adjust to next start (end)
	}

	for _, tt := range tests {
		result := findUTF8Boundary(text, tt.offset, tt.roundUp)
		if result != tt.expected {
			t.Errorf("findUTF8Boundary(%d, %t) = %d, expected %d", tt.offset, tt.roundUp, result, tt.expected)
		}
	}
}

func TestExtractWindow_EmptyEvidence(t *testing.T) {
	cfg := Config{Enabled: true, PreBytes: 10, PostBytes: 10}
	rawText := "The quick brown fox"

	// Zero-length evidence (start == end)
	window, err := ExtractWindow(rawText, 5, 5, cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Should return pre + post context
	if window == "" {
		t.Errorf("expected non-empty window for zero-length evidence")
	}
}

func TestExtractWindow_VeryLongContext(t *testing.T) {
	cfg := Config{Enabled: true, PreBytes: 10000, PostBytes: 10000}
	rawText := "The quick brown fox"

	// Request more context than available
	window, err := ExtractWindow(rawText, 10, 15, cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Should return entire text
	if window != rawText {
		t.Errorf("expected entire text, got %q", window)
	}
}

func TestExtractWindow_MultiByteAtBoundary(t *testing.T) {
	// Test UTF-8 safety when boundary falls in middle of multi-byte character
	cfg := Config{Enabled: true, PreBytes: 7, PostBytes: 7}

	// "世" is 3 bytes starting at offset 6
	rawText := "Hello 世界 world"

	// Request window that would split "世" if not adjusted
	window, err := ExtractWindow(rawText, 8, 10, cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Verify valid UTF-8
	if !utf8.ValidString(window) {
		t.Errorf("window contains invalid UTF-8: %q", window)
	}
}

func TestExtractWindow_EmojiHandling(t *testing.T) {
	cfg := Config{Enabled: true, PreBytes: 5, PostBytes: 5}
	// Emoji can be 4 bytes
	rawText := "Hi 👋 there"

	// Extract around the emoji
	window, err := ExtractWindow(rawText, 3, 7, cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Should be valid UTF-8
	if !utf8.ValidString(window) {
		t.Errorf("window contains invalid UTF-8: %q", window)
	}

	// Should contain the emoji
	if !strings.Contains(window, "👋") {
		t.Errorf("window should contain emoji: %q", window)
	}
}

func TestDefaultConfig(t *testing.T) {
	cfg := DefaultConfig()

	if !cfg.Enabled {
		t.Errorf("expected default config to be enabled")
	}
	if cfg.PreBytes != 80 {
		t.Errorf("expected default PreBytes to be 80, got %d", cfg.PreBytes)
	}
	if cfg.PostBytes != 80 {
		t.Errorf("expected default PostBytes to be 80, got %d", cfg.PostBytes)
	}
}

func TestExtractWindow_MarkdownPreservation(t *testing.T) {
	cfg := Config{Enabled: true, PreBytes: 20, PostBytes: 20}
	rawText := "## Heading\n\nThe **quick** brown fox jumps over the lazy dog."

	// Extract "quick" with surrounding markdown
	window, err := ExtractWindow(rawText, 17, 22, cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Should preserve markdown formatting
	if !strings.Contains(window, "**") {
		t.Errorf("window should preserve markdown formatting: %q", window)
	}
	if !strings.Contains(window, "Heading") {
		t.Errorf("window should include heading: %q", window)
	}
}
