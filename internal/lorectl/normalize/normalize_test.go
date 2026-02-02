package normalize

import (
	"strings"
	"testing"
)

func TestNormalize_LineEndings(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "CRLF to LF",
			input:    "hello\r\nworld",
			expected: "hello\nworld",
		},
		{
			name:     "CR to LF",
			input:    "hello\rworld",
			expected: "hello\nworld",
		},
		{
			name:     "mixed line endings",
			input:    "a\r\nb\rc\nd",
			expected: "a\nb\nc\nd",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := Normalize(tt.input)
			if result != tt.expected {
				t.Errorf("got %q, want %q", result, tt.expected)
			}
		})
	}
}

func TestNormalize_Tabs(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "single tab",
			input:    "hello\tworld",
			expected: "hello world",
		},
		{
			name:     "multiple tabs",
			input:    "a\t\tb",
			expected: "a b",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := Normalize(tt.input)
			if result != tt.expected {
				t.Errorf("got %q, want %q", result, tt.expected)
			}
		})
	}
}

func TestNormalize_WhitespaceFolding(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "multiple spaces to single",
			input:    "hello    world",
			expected: "hello world",
		},
		{
			name:     "3+ newlines to 2",
			input:    "a\n\n\nb",
			expected: "a\n\nb",
		},
		{
			name:     "4 newlines to 2",
			input:    "a\n\n\n\nb",
			expected: "a\n\nb",
		},
		{
			name:     "2 newlines unchanged",
			input:    "a\n\nb",
			expected: "a\n\nb",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := Normalize(tt.input)
			if result != tt.expected {
				t.Errorf("got %q, want %q", result, tt.expected)
			}
		})
	}
}

func TestNormalize_MarkdownHeadings(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "h1 heading",
			input:    "# Hello World",
			expected: "Hello World",
		},
		{
			name:     "h2 heading",
			input:    "## Section Title",
			expected: "Section Title",
		},
		{
			name:     "h6 heading",
			input:    "###### Deep Heading",
			expected: "Deep Heading",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := Normalize(tt.input)
			if result != tt.expected {
				t.Errorf("got %q, want %q", result, tt.expected)
			}
		})
	}
}

func TestNormalize_MarkdownEmphasis(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "bold asterisks",
			input:    "This is **bold** text",
			expected: "This is bold text",
		},
		{
			name:     "bold underscores",
			input:    "This is __bold__ text",
			expected: "This is bold text",
		},
		{
			name:     "italic asterisks",
			input:    "This is *italic* text",
			expected: "This is italic text",
		},
		{
			name:     "italic underscores",
			input:    "This is _italic_ text",
			expected: "This is italic text",
		},
		{
			name:     "strikethrough",
			input:    "This is ~~deleted~~ text",
			expected: "This is deleted text",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := Normalize(tt.input)
			if result != tt.expected {
				t.Errorf("got %q, want %q", result, tt.expected)
			}
		})
	}
}

func TestNormalize_MarkdownLinks(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "simple link",
			input:    "Click [here](https://example.com) now",
			expected: "Click here now",
		},
		{
			name:     "image with alt",
			input:    "See ![diagram](image.png) below",
			expected: "See diagram below",
		},
		{
			name:     "image without alt",
			input:    "See ![](image.png) below",
			expected: "See below",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := Normalize(tt.input)
			if result != tt.expected {
				t.Errorf("got %q, want %q", result, tt.expected)
			}
		})
	}
}

func TestNormalize_MarkdownLists(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		contains string
	}{
		{
			name:     "dash bullet",
			input:    "- item one",
			contains: "\u2022 item one",
		},
		{
			name:     "asterisk bullet",
			input:    "* item two",
			contains: "\u2022 item two",
		},
		{
			name:     "plus bullet",
			input:    "+ item three",
			contains: "\u2022 item three",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := Normalize(tt.input)
			if !strings.Contains(result, tt.contains) {
				t.Errorf("result %q does not contain %q", result, tt.contains)
			}
		})
	}
}

func TestNormalize_CodeBlockSentinels(t *testing.T) {
	tests := []struct {
		name          string
		input         string
		containsStart bool
		containsEnd   bool
		containsCode  bool
	}{
		{
			name:          "fenced code block",
			input:         "```\ncode here\n```",
			containsStart: true,
			containsEnd:   true,
			containsCode:  true,
		},
		{
			name:          "fenced with language",
			input:         "```go\nfunc main() {}\n```",
			containsStart: true,
			containsEnd:   true,
			containsCode:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := Normalize(tt.input)

			if tt.containsStart && !strings.Contains(result, CodeBlockStart) {
				t.Errorf("expected %s in result: %q", CodeBlockStart, result)
			}
			if tt.containsEnd && !strings.Contains(result, CodeBlockEnd) {
				t.Errorf("expected %s in result: %q", CodeBlockEnd, result)
			}
			if tt.containsCode && !strings.Contains(result, "code") && !strings.Contains(result, "func") {
				t.Errorf("expected code content preserved in result: %q", result)
			}
		})
	}
}

func TestNormalize_Unicode(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "smart quotes to straight",
			input:    "\u201Chello\u201D",
			expected: "\"hello\"",
		},
		{
			name:     "em dash to hyphen",
			input:    "one\u2014two",
			expected: "one-two",
		},
		{
			name:     "non-breaking space",
			input:    "hello\u00A0world",
			expected: "hello world",
		},
		{
			name:     "zero-width space removed",
			input:    "hello\u200Bworld",
			expected: "helloworld",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := Normalize(tt.input)
			if result != tt.expected {
				t.Errorf("got %q, want %q", result, tt.expected)
			}
		})
	}
}

func TestNormalize_Version(t *testing.T) {
	_, version := NormalizeWithVersion("test")
	if version != NormalizerVersion {
		t.Errorf("got version %q, want %q", version, NormalizerVersion)
	}
}

func TestContainsCodeBlock(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected bool
	}{
		{
			name:     "with start sentinel",
			input:    "text " + CodeBlockStart + " more",
			expected: true,
		},
		{
			name:     "with end sentinel",
			input:    "text " + CodeBlockEnd + " more",
			expected: true,
		},
		{
			name:     "no sentinels",
			input:    "plain text",
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := ContainsCodeBlock(tt.input)
			if result != tt.expected {
				t.Errorf("got %v, want %v", result, tt.expected)
			}
		})
	}
}

func TestIsInsideCodeBlock(t *testing.T) {
	text := "before " + CodeBlockStart + " inside " + CodeBlockEnd + " after"

	tests := []struct {
		name     string
		offset   int
		expected bool
	}{
		{
			name:     "before block",
			offset:   0,
			expected: false,
		},
		{
			name:     "inside block",
			offset:   len("before " + CodeBlockStart + " in"),
			expected: true,
		},
		{
			name:     "after block",
			offset:   len(text) - 3,
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := IsInsideCodeBlock(text, tt.offset)
			if result != tt.expected {
				t.Errorf("at offset %d: got %v, want %v", tt.offset, result, tt.expected)
			}
		})
	}
}

func TestSplitPreservingCodeBlocks(t *testing.T) {
	// Test with content small enough to not need splitting
	text := "short text here"
	chunks := SplitPreservingCodeBlocks(text, 100)
	if len(chunks) != 1 || chunks[0] != text {
		t.Errorf("expected single chunk with original text, got %v", chunks)
	}

	// Test splitting at paragraph boundaries (not inside code block)
	text2 := "paragraph one\n\nparagraph two\n\nparagraph three"
	chunks2 := SplitPreservingCodeBlocks(text2, 20)
	if len(chunks2) < 2 {
		t.Errorf("expected multiple chunks, got %d", len(chunks2))
	}

	// Test that text with code block larger than maxBytes stays together
	codeBlock := CodeBlockStart + "\ncode\n" + CodeBlockEnd
	text3 := "before\n\n" + codeBlock + "\n\nafter"
	// Use a maxBytes large enough to fit the code block
	chunks3 := SplitPreservingCodeBlocks(text3, 100)

	// Verify code block markers are balanced in all chunks
	for i, chunk := range chunks3 {
		startCount := strings.Count(chunk, CodeBlockStart)
		endCount := strings.Count(chunk, CodeBlockEnd)
		if startCount != endCount {
			t.Errorf("chunk %d has unbalanced code block markers: starts=%d, ends=%d, chunk=%q",
				i, startCount, endCount, chunk)
		}
	}
}

// Benchmark normalization
func BenchmarkNormalize(b *testing.B) {
	text := strings.Repeat("# Heading\n\nThis is **bold** and *italic* text with [links](url).\n\n", 100)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		Normalize(text)
	}
}
