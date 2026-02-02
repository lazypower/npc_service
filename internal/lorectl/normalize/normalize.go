// Package normalize implements v2.2 text normalization for lorectl.
//
// The normalizer produces the canonical text representation used by all
// downstream steps: chunking, matching, embeddings, ID generation.
//
// Spec reference: lorectl-v2.md §2 (Normalization Specification)
package normalize

import (
	"regexp"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// Version constants for provenance tracking
const (
	NormalizerVersion    = "v2.2.0"
	CanonicalizerVersion = "v2.2.0"
)

// Code block sentinel markers
const (
	CodeBlockStart = "⟦CODE⟧"
	CodeBlockEnd   = "⟦/CODE⟧"
)

// Regex patterns for markdown processing
var (
	// Fenced code blocks: ```lang\n...\n```
	fencedCodeBlockRegex = regexp.MustCompile("(?s)```[^`]*?```")

	// Indented code blocks: 4+ spaces or tab at line start
	indentedCodeLineRegex = regexp.MustCompile(`(?m)^(?:    |\t).+$`)

	// Markdown headings: # at line start
	headingRegex = regexp.MustCompile(`(?m)^\s{0,3}(#{1,6})\s*`)

	// Markdown emphasis: *, **, _, __, ~~
	boldAsteriskRegex      = regexp.MustCompile(`\*\*([^*]+)\*\*`)
	boldUnderscoreRegex    = regexp.MustCompile(`__([^_]+)__`)
	italicAsteriskRegex    = regexp.MustCompile(`\*([^*]+)\*`)
	italicUnderscoreRegex  = regexp.MustCompile(`_([^_]+)_`)
	strikethroughRegex     = regexp.MustCompile(`~~([^~]+)~~`)

	// Markdown links: [text](url)
	linkRegex = regexp.MustCompile(`\[([^\]]+)\]\([^)]+\)`)

	// Markdown images: ![alt](url)
	imageRegex = regexp.MustCompile(`!\[([^\]]*)\]\([^)]+\)`)

	// Markdown list bullets: -, *, + at line start
	listBulletRegex = regexp.MustCompile(`(?m)^(\s*)[-*+]\s+`)

	// Multiple newlines: 3+ → 2
	multipleNewlinesRegex = regexp.MustCompile(`\n{3,}`)

	// Multiple spaces: 2+ → 1
	multipleSpacesRegex = regexp.MustCompile(`  +`)
)

// Unicode characters to strip (zero-width and soft hyphen)
var unicodeStripChars = map[rune]struct{}{
	'\u200B': {}, // Zero-width space
	'\u200C': {}, // Zero-width non-joiner
	'\u200D': {}, // Zero-width joiner
	'\u2060': {}, // Word joiner
	'\u00AD': {}, // Soft hyphen
	'\uFEFF': {}, // BOM / zero-width no-break space
}

// Unicode character replacements
var unicodeReplacements = map[rune]rune{
	'\u00A0': ' ',  // Non-breaking space → space
	'\u2013': '-',  // En dash → hyphen
	'\u2014': '-',  // Em dash → hyphen
	'\u2015': '-',  // Horizontal bar → hyphen
	'\u201C': '"',  // Left double quote → straight quote
	'\u201D': '"',  // Right double quote → straight quote
	'\u2018': '\'', // Left single quote → straight quote
	'\u2019': '\'', // Right single quote → straight quote
	'\u2026': '.', // Ellipsis → single period (we'll handle the rest)
}

// Result holds the normalization result with version info
type Result struct {
	Text              string
	NormalizerVersion string
}

// Normalize applies the full v2.2 normalization pipeline.
//
// Transformations (in exact order per spec §2.1):
//  1. Unicode normalize: NFKC
//  2. Line endings: CRLF/CR → LF
//  3. Tabs: \t → single space
//  4. Whitespace folding: collapse runs of spaces → one; 3+ newlines → 2
//  5. Markdown flattening with code block preservation
//
// The result is suitable for chunking, evidence matching, and embedding input.
func Normalize(text string) string {
	result, _ := NormalizeWithVersion(text)
	return result
}

// NormalizeWithVersion returns normalized text along with the normalizer version.
func NormalizeWithVersion(text string) (string, string) {
	// Step 1: Unicode NFKC normalization
	text = norm.NFKC.String(text)

	// Step 2: Line endings: CRLF/CR → LF
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")

	// Step 3: Tabs → single space
	text = strings.ReplaceAll(text, "\t", " ")

	// Step 4a: Strip/replace special unicode characters
	text = normalizeUnicodeChars(text)

	// Step 5: Markdown flattening with code block preservation
	text = flattenMarkdown(text)

	// Step 4b: Whitespace folding (after markdown processing)
	text = foldWhitespace(text)

	// Final trim
	text = strings.TrimSpace(text)

	return text, NormalizerVersion
}

// NormalizeForChunking applies normalization but preserves more structure.
// This is used when we need to maintain paragraph boundaries for chunking.
func NormalizeForChunking(text string) string {
	// Step 1: Unicode NFKC normalization
	text = norm.NFKC.String(text)

	// Step 2: Line endings
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")

	// Step 3: Tabs → single space
	text = strings.ReplaceAll(text, "\t", " ")

	// Step 4a: Strip/replace special unicode
	text = normalizeUnicodeChars(text)

	// Step 5: Markdown flattening (preserves code blocks)
	text = flattenMarkdown(text)

	// Whitespace folding but preserve paragraph breaks
	text = multipleSpacesRegex.ReplaceAllString(text, " ")
	text = multipleNewlinesRegex.ReplaceAllString(text, "\n\n")

	return strings.TrimSpace(text)
}

// normalizeUnicodeChars handles special unicode character stripping and replacement.
func normalizeUnicodeChars(text string) string {
	var builder strings.Builder
	builder.Grow(len(text))

	for _, r := range text {
		// Check if we should strip this character
		if _, strip := unicodeStripChars[r]; strip {
			continue
		}

		// Check if we should replace this character
		if replacement, ok := unicodeReplacements[r]; ok {
			builder.WriteRune(replacement)
			continue
		}

		builder.WriteRune(r)
	}

	return builder.String()
}

// flattenMarkdown converts markdown syntax while preserving code blocks.
func flattenMarkdown(text string) string {
	// First, protect code blocks by replacing them with sentinels
	codeBlocks := extractCodeBlocks(text)
	for i, block := range codeBlocks {
		placeholder := placeholderForIndex(i)
		text = strings.Replace(text, block.original, placeholder, 1)
	}

	// Now flatten markdown syntax
	text = flattenMarkdownSyntax(text)

	// Restore code blocks with sentinels
	for i, block := range codeBlocks {
		placeholder := placeholderForIndex(i)
		wrapped := CodeBlockStart + "\n" + block.content + "\n" + CodeBlockEnd
		text = strings.Replace(text, placeholder, wrapped, 1)
	}

	return text
}

type codeBlock struct {
	original string
	content  string
}

// extractCodeBlocks finds and extracts all code blocks from text.
func extractCodeBlocks(text string) []codeBlock {
	var blocks []codeBlock

	// Find fenced code blocks (```...```)
	matches := fencedCodeBlockRegex.FindAllString(text, -1)
	for _, match := range matches {
		content := strings.TrimPrefix(match, "```")
		content = strings.TrimSuffix(content, "```")
		// Remove language identifier on first line if present
		if idx := strings.Index(content, "\n"); idx != -1 {
			firstLine := content[:idx]
			// Check if first line looks like a language identifier (no spaces, short)
			if !strings.Contains(firstLine, " ") && len(firstLine) < 20 {
				content = content[idx+1:]
			}
		}
		content = strings.TrimSpace(content)
		blocks = append(blocks, codeBlock{original: match, content: content})
	}

	return blocks
}

// placeholderForIndex generates a unique placeholder string for code block replacement.
func placeholderForIndex(i int) string {
	return "\x00CODEBLOCK" + string(rune('0'+i)) + "\x00"
}

// flattenMarkdownSyntax removes markdown formatting, preserving text content.
func flattenMarkdownSyntax(text string) string {
	// Images: ![alt](url) → alt
	text = imageRegex.ReplaceAllString(text, "$1")

	// Links: [text](url) → text
	text = linkRegex.ReplaceAllString(text, "$1")

	// Headings: keep text, drop # markers
	text = headingRegex.ReplaceAllString(text, "")

	// List bullets: normalize to • (MUST happen before asterisk stripping)
	text = listBulletRegex.ReplaceAllString(text, "$1\u2022 ")

	// Bold: **text** or __text__ → text
	text = boldAsteriskRegex.ReplaceAllString(text, "$1")
	text = boldUnderscoreRegex.ReplaceAllString(text, "$1")

	// Italic: *text* or _text_ → text
	text = italicAsteriskRegex.ReplaceAllString(text, "$1")
	text = italicUnderscoreRegex.ReplaceAllString(text, "$1")

	// Strikethrough: ~~text~~ → text
	text = strikethroughRegex.ReplaceAllString(text, "$1")

	// Strip remaining *, _, ~ that weren't matched by pairs
	text = strings.ReplaceAll(text, "*", "")
	text = strings.ReplaceAll(text, "~", "")
	// Note: we keep _ for now as it's common in identifiers

	return text
}

// foldWhitespace collapses runs of whitespace per spec.
func foldWhitespace(text string) string {
	// Collapse runs of spaces → single space
	text = multipleSpacesRegex.ReplaceAllString(text, " ")

	// Collapse 3+ newlines → exactly 2
	text = multipleNewlinesRegex.ReplaceAllString(text, "\n\n")

	// Trim spaces at start/end of lines
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		lines[i] = strings.TrimSpace(line)
	}
	text = strings.Join(lines, "\n")

	return text
}

// ContainsCodeBlock checks if text contains code block sentinels.
func ContainsCodeBlock(text string) bool {
	return strings.Contains(text, CodeBlockStart) || strings.Contains(text, CodeBlockEnd)
}

// IsInsideCodeBlock checks if a byte offset is inside a code block.
func IsInsideCodeBlock(text string, offset int) bool {
	if offset < 0 || offset >= len(text) {
		return false
	}

	// Find all code block ranges
	startIdx := 0
	for {
		start := strings.Index(text[startIdx:], CodeBlockStart)
		if start == -1 {
			break
		}
		start += startIdx

		end := strings.Index(text[start:], CodeBlockEnd)
		if end == -1 {
			// Unclosed block - treat rest as code
			return offset >= start
		}
		end += start + len(CodeBlockEnd)

		if offset >= start && offset < end {
			return true
		}

		startIdx = end
	}

	return false
}

// SplitPreservingCodeBlocks splits text at boundaries but never inside code blocks.
// This is used by the chunker to ensure code blocks stay intact.
func SplitPreservingCodeBlocks(text string, maxBytes int) []string {
	if len(text) <= maxBytes {
		return []string{text}
	}

	var chunks []string
	remaining := text

	for len(remaining) > 0 {
		if len(remaining) <= maxBytes {
			chunks = append(chunks, remaining)
			break
		}

		// Find a safe split point
		splitPoint := findSafeSplitPoint(remaining, maxBytes)
		if splitPoint <= 0 {
			// Can't split safely, take the whole thing
			chunks = append(chunks, remaining)
			break
		}

		chunks = append(chunks, remaining[:splitPoint])
		remaining = strings.TrimSpace(remaining[splitPoint:])
	}

	return chunks
}

// findSafeSplitPoint finds a split point that doesn't break code blocks.
func findSafeSplitPoint(text string, maxBytes int) int {
	if maxBytes >= len(text) {
		return len(text)
	}

	// Start from maxBytes and work backwards to find a safe boundary
	candidate := maxBytes

	// Prefer paragraph boundaries
	for i := candidate; i > 0; i-- {
		if i >= 2 && text[i-2:i] == "\n\n" {
			if !IsInsideCodeBlock(text, i) {
				return i
			}
		}
	}

	// Fall back to newline boundaries
	for i := candidate; i > 0; i-- {
		if text[i-1] == '\n' {
			if !IsInsideCodeBlock(text, i) {
				return i
			}
		}
	}

	// Last resort: space boundaries
	for i := candidate; i > 0; i-- {
		if text[i-1] == ' ' {
			if !IsInsideCodeBlock(text, i) {
				return i
			}
		}
	}

	// If we're inside a code block the whole way, we need to split at code block end
	endMarker := strings.Index(text[:candidate], CodeBlockEnd)
	if endMarker != -1 {
		return endMarker + len(CodeBlockEnd)
	}

	return candidate
}

// LegacySanitize provides backward compatibility with the old SanitizeText function.
// It applies normalization and lowercasing for matching purposes.
// DEPRECATED: Use Normalize() or CanonicalClaimText() for new code.
func LegacySanitize(input string) string {
	text := Normalize(input)
	// Old behavior also lowercased and stripped underscores
	text = strings.ToLower(text)
	text = strings.ReplaceAll(text, "_", "")
	return text
}

// IsAlphanumeric checks if a rune is alphanumeric.
func IsAlphanumeric(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r)
}
