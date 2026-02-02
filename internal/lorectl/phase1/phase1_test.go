package phase1

import (
	"bytes"
	"log"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	contextwindow "npc_service/internal/lorectl/context"
	"npc_service/internal/lorectl/models"
)

func TestParseClaimsOutputValid(t *testing.T) {
	chunk := models.Chunk{
		ChunkID: "abcdef0123456789",
		Content: SanitizeText("The city of Ornata stands tall. It was founded in 1204."),
	}
	raw := strings.Join([]string{
		"CLAIMS:",
		"- ornata stands tall | ornata stands tall | the city of ornata stands tall.",
		"- ornata was founded in 1204 | founded in 1204 | it was founded in 1204.",
	}, "\n")

	claims, err := ParseClaimsOutput(raw, chunk, nil, contextwindow.Config{Enabled: false})
	if err != nil {
		t.Fatalf("parse claims: %v", err)
	}
	if len(claims) != 2 {
		t.Fatalf("expected 2 claims, got %d", len(claims))
	}
	if claims[0].ClaimID == "" || claims[1].ClaimID == "" {
		t.Fatalf("expected claim IDs to be generated")
	}
}

func TestParseClaimsOutputZeroClaims(t *testing.T) {
	chunk := models.Chunk{ChunkID: "abcdef0123456789", Content: SanitizeText("irrelevant")}
	raw := "CLAIMS:\n"

	claims, err := ParseClaimsOutput(raw, chunk, nil, contextwindow.Config{Enabled: false})
	if err != nil {
		t.Fatalf("parse claims: %v", err)
	}
	if len(claims) != 0 {
		t.Fatalf("expected zero claims, got %d", len(claims))
	}
}

func TestParseClaimsOutputMalformed(t *testing.T) {
	chunk := models.Chunk{ChunkID: "abcdef0123456789", Content: SanitizeText("irrelevant")}
	cases := []struct {
		name string
		raw  string
	}{
		{name: "missing section", raw: "- claim | evidence | sentence"},
		{name: "missing bullet", raw: "CLAIMS:\nclaim | evidence | sentence"},
		{name: "missing parts", raw: "CLAIMS:\n- claim | evidence"},
		{name: "empty evidence", raw: "CLAIMS:\n- claim |  | sentence"},
		{name: "empty sentence", raw: "CLAIMS:\n- claim | evidence | "},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := ParseClaimsOutput(tc.raw, chunk, nil, contextwindow.Config{Enabled: false}); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}
}

func TestFindEvidenceOffsetsMultipleOccurrences(t *testing.T) {
	content := "the city of ornata. the city of ornata stands tall."
	evidence := "city of ornata"
	fullSentence := "the city of ornata stands tall."

	var buffer bytes.Buffer
	previousWriter := log.Writer()
	previousFlags := log.Flags()
	log.SetOutput(&buffer)
	log.SetFlags(0)
	defer func() {
		log.SetOutput(previousWriter)
		log.SetFlags(previousFlags)
	}()

	start, end, err := findEvidenceOffsets(content, evidence, fullSentence)
	if err != nil {
		t.Fatalf("find evidence offsets: %v", err)
	}
	if start == 0 || end <= start {
		t.Fatalf("expected valid offsets, got %d %d", start, end)
	}
	if !strings.Contains(buffer.String(), "using first occurrence") {
		t.Fatalf("expected warning for multiple occurrences")
	}
}

func TestFindEvidenceOffsetsFallback(t *testing.T) {
	content := "the city of ornata stands tall."
	evidence := "ornata stands tall"
	fullSentence := "the city of ornata stands tall."

	start, end, err := findEvidenceOffsets(content, evidence, fullSentence)
	if err != nil {
		t.Fatalf("find evidence offsets: %v", err)
	}
	if start != strings.Index(content, evidence) {
		t.Fatalf("expected offset %d, got %d", strings.Index(content, evidence), start)
	}
	if end-start != len(evidence) {
		t.Fatalf("expected length %d, got %d", len(evidence), end-start)
	}
}

func TestFindEvidenceOffsetsNotFound(t *testing.T) {
	content := "the city of ornata stands tall."
	evidence := "nonexistent"
	fullSentence := ""

	if _, _, err := findEvidenceOffsets(content, evidence, fullSentence); err == nil {
		t.Fatalf("expected error for missing evidence")
	}
}

func TestFindEvidenceOffsetsCaseInsensitive(t *testing.T) {
	cases := []struct {
		name         string
		content      string
		evidence     string
		fullSentence string
		wantStart    int
		wantEnd      int
	}{
		{
			name:         "lowercase evidence in uppercase content",
			content:      "The Gold Lattice is sacred.",
			evidence:     "gold lattice",
			fullSentence: "",
			wantStart:    4,
			wantEnd:      16,
		},
		{
			name:         "uppercase evidence in lowercase content",
			content:      "the gold lattice is sacred.",
			evidence:     "Gold Lattice",
			fullSentence: "",
			wantStart:    4,
			wantEnd:      16,
		},
		{
			name:         "mixed case evidence",
			content:      "The ORNATA are a humanoid people.",
			evidence:     "Ornata are a Humanoid",
			fullSentence: "",
			wantStart:    4,
			wantEnd:      25,
		},
		{
			name:         "case insensitive with full sentence",
			content:      "The city of Ornata stands tall. It was founded in 1204.",
			evidence:     "ornata stands",
			fullSentence: "THE CITY OF ORNATA STANDS TALL.",
			wantStart:    12,
			wantEnd:      25,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			start, end, err := findEvidenceOffsets(tc.content, tc.evidence, tc.fullSentence)
			if err != nil {
				t.Fatalf("findEvidenceOffsets: %v", err)
			}
			if start != tc.wantStart {
				t.Errorf("start = %d, want %d", start, tc.wantStart)
			}
			if end != tc.wantEnd {
				t.Errorf("end = %d, want %d", end, tc.wantEnd)
			}
		})
	}
}

func TestStripLLMQuotes(t *testing.T) {
	cases := []struct {
		input    string
		expected string
	}{
		// Double quotes
		{`"The Beshat are small"`, `The Beshat are small`},
		// Single quotes
		{`'The Beshat are small'`, `The Beshat are small`},
		// Fancy double quotes (left/right)
		{"\u201CThe Beshat are small\u201D", `The Beshat are small`},
		// Fancy single quotes (left/right)
		{"\u2018The Beshat are small\u2019", `The Beshat are small`},
		// No quotes - unchanged
		{`The Beshat are small`, `The Beshat are small`},
		// Mismatched quotes - unchanged
		{`"The Beshat are small'`, `"The Beshat are small'`},
		// Internal quotes preserved
		{`"He said "hello" to them"`, `He said "hello" to them`},
		// Empty string
		{`""`, ``},
		// Single char
		{`"a"`, `a`},
	}

	for _, tc := range cases {
		t.Run(tc.input, func(t *testing.T) {
			result := stripLLMQuotes(tc.input)
			if result != tc.expected {
				t.Errorf("stripLLMQuotes(%q) = %q, want %q", tc.input, result, tc.expected)
			}
		})
	}
}

func TestParseClaimLineWithQuotedEvidence(t *testing.T) {
	// Test that LLM-quoted evidence is properly stripped and matched
	chunk := models.Chunk{
		ChunkID: "abcdef0123456789",
		Content: "The Beshat are small in number and do not build cities.",
	}
	raw := strings.Join([]string{
		"CLAIMS:",
		`- The Beshat are small | "The Beshat are small" | "The Beshat are small in number and do not build cities."`,
	}, "\n")

	claims, err := ParseClaimsOutput(raw, chunk, nil, contextwindow.Config{Enabled: false})
	if err != nil {
		t.Fatalf("parse claims with quoted evidence: %v", err)
	}
	if len(claims) != 1 {
		t.Fatalf("expected 1 claim, got %d", len(claims))
	}
}

func TestQuoteTypeNormalization(t *testing.T) {
	// Test that single quotes in evidence match double quotes in content
	cases := []struct {
		name         string
		content      string
		evidence     string
		fullSentence string
		shouldMatch  bool
	}{
		{
			name:         "single quotes in evidence, double in content",
			content:      `deep gold "birthmarks" where the infusion is close`,
			evidence:     `deep gold 'birthmarks'`,
			fullSentence: "",
			shouldMatch:  true,
		},
		{
			name:         "double quotes in evidence, single in content",
			content:      `deep gold 'birthmarks' where the infusion is close`,
			evidence:     `deep gold "birthmarks"`,
			fullSentence: "",
			shouldMatch:  true,
		},
		{
			name:         "fancy quotes in content, straight in evidence",
			content:      "deep gold \u201Cbirthmarks\u201D where the infusion",
			evidence:     `deep gold "birthmarks"`,
			fullSentence: "",
			shouldMatch:  true,
		},
		{
			name:         "mixed quotes normalize correctly",
			content:      `He said "hello" and 'goodbye'`,
			evidence:     `said "hello" and "goodbye"`,
			fullSentence: "",
			shouldMatch:  true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			start, end, err := findEvidenceOffsets(tc.content, tc.evidence, tc.fullSentence)
			if tc.shouldMatch {
				if err != nil {
					t.Errorf("expected match but got error: %v", err)
				}
				if start < 0 || end <= start {
					t.Errorf("expected valid offsets, got [%d, %d)", start, end)
				}
			} else {
				if err == nil {
					t.Errorf("expected no match but got offsets [%d, %d)", start, end)
				}
			}
		})
	}
}

func TestCleanMarkdownEvidenceMatch(t *testing.T) {
	content := "# **small in number** and _quiet_\n\n![badge](badge.png) [link](https://example.com)"
	chunk := models.Chunk{
		ChunkID: "abcdef0123456789",
		Content: SanitizeText(content),
	}
	if chunk.Content != "small in number and quiet badge link" {
		t.Fatalf("unexpected sanitized content: %q", chunk.Content)
	}
	raw := strings.Join([]string{
		"CLAIMS:",
		"- small in number | small in number | small in number and quiet",
	}, "\n")

	claims, err := ParseClaimsOutput(raw, chunk, nil, contextwindow.Config{Enabled: false})
	if err != nil {
		t.Fatalf("parse claims: %v", err)
	}
	if len(claims) != 1 {
		t.Fatalf("expected 1 claim, got %d", len(claims))
	}
}

func TestNormalizeUnicodeEvidenceMatch(t *testing.T) {
	content := "the \u201cancient\u201d\u00a0word\u2013bearer\u00ads\u200b are known."
	chunk := models.Chunk{
		ChunkID: "abcdef0123456789",
		Content: SanitizeText(content),
	}
	raw := strings.Join([]string{
		"CLAIMS:",
		"- \"ancient\" word-bearers | \"ancient\" word-bearers | the \"ancient\" word-bearers are known.",
	}, "\n")

	claims, err := ParseClaimsOutput(raw, chunk, nil, contextwindow.Config{Enabled: false})
	if err != nil {
		t.Fatalf("parse claims: %v", err)
	}
	if len(claims) != 1 {
		t.Fatalf("expected 1 claim, got %d", len(claims))
	}
}

func FuzzEvidenceMatching(f *testing.F) {
	seedPlain := "the beshat are small in number and do not build cities."
	seedUnicode := "the **beshat** are \u201csmall\u201d\u00a0in number\u2014and do not build\u200b cities."
	seedCorrupt := "the be\u0301sha\u00adt are s\u0301mall in num\u0301ber and do not build cities."

	f.Add(seedPlain, seedPlain)
	f.Add(seedPlain, seedUnicode)
	f.Add(seedPlain, seedCorrupt)
	f.Add(seedUnicode, seedUnicode)
	f.Add(seedCorrupt, seedCorrupt)

	f.Fuzz(func(t *testing.T, rawChunk, evidence string) {
		if !utf8.ValidString(rawChunk) || !utf8.ValidString(evidence) {
			return
		}
		cleanChunk := normalizeUnicode(rawChunk)
		cleanBaseEvidence := normalizeUnicode(evidence)
		if cleanBaseEvidence == "" || !strings.Contains(cleanChunk, cleanBaseEvidence) {
			return
		}

		mutated, ok := mutateEvidence(evidence)
		if !ok {
			t.Fatalf("unable to generate normalized mutation: raw=%q evidence=%q", rawChunk, evidence)
		}
		cleanEvidence := normalizeUnicode(mutated)
		if !strings.Contains(cleanChunk, cleanEvidence) {
			t.Fatalf("normalized mutation not in chunk: raw=%q mutated=%q norm_chunk=%q norm_evidence=%q", rawChunk, mutated, cleanChunk, cleanEvidence)
		}

		start, end, ok := matchEvidence(cleanChunk, cleanEvidence)
		if !ok {
			t.Fatalf("match failed: raw=%q mutated=%q norm_chunk=%q norm_evidence=%q", rawChunk, mutated, cleanChunk, cleanEvidence)
		}

		if start < 0 || end > len(cleanChunk) || start >= end {
			t.Fatalf("invalid match bounds: %d-%d len=%d mutated=%q chunk=%q evidence=%q", start, end, len(cleanChunk), mutated, cleanChunk, cleanEvidence)
		}

		if cleanChunk[start:end] != cleanEvidence {
			t.Fatalf("match mismatch: mutated=%q norm_chunk=%q norm_evidence=%q match=%q start=%d end=%d", mutated, cleanChunk, cleanEvidence, cleanChunk[start:end], start, end)
		}
	})
}

func mutateEvidence(input string) (string, bool) {
	if input == "" {
		return input, false
	}

	baseline := normalizeUnicode(input)
	for attempt := 0; attempt < 200; attempt++ {
		mutated := input
		mutated = randomCaseShift(mutated)
		mutated = randomReplaceSpaces(mutated)
		mutated = randomReplaceHyphens(mutated)
		mutated = randomInsertInvisibles(mutated)
		mutated = randomNormalizeForm(mutated)
		mutated = randomMarkdownWrap(mutated)
		mutated = randomReplaceQuotes(mutated)
		mutated = randomShuffleWhitespace(mutated)
		if normalizeUnicode(mutated) == baseline {
			return mutated, true
		}
	}

	return input, false
}

func randomCaseShift(input string) string {
	var builder strings.Builder
	builder.Grow(len(input))
	for _, r := range input {
		if unicode.IsLetter(r) && rand.Intn(4) == 0 {
			if rand.Intn(2) == 0 {
				r = unicode.ToUpper(r)
			} else {
				r = unicode.ToLower(r)
			}
		}
		builder.WriteRune(r)
	}
	return builder.String()
}

func randomReplaceSpaces(input string) string {
	var builder strings.Builder
	builder.Grow(len(input))
	for _, r := range input {
		if r == ' ' && rand.Intn(3) == 0 {
			builder.WriteRune('\u00A0')
			continue
		}
		builder.WriteRune(r)
	}
	return builder.String()
}

func randomReplaceHyphens(input string) string {
	var builder strings.Builder
	builder.Grow(len(input))
	for _, r := range input {
		if r == '-' {
			switch rand.Intn(4) {
			case 0:
				builder.WriteRune('\u2013')
			case 1:
				builder.WriteRune('\u2014')
			case 2:
				builder.WriteRune('\u2015')
			default:
				builder.WriteRune(r)
			}
			continue
		}
		builder.WriteRune(r)
	}
	return builder.String()
}

func randomInsertInvisibles(input string) string {
	invisibles := []rune{'\u200B', '\u200C', '\u200D', '\u2060', '\u00AD'}
	var builder strings.Builder
	builder.Grow(len(input))
	for _, r := range input {
		builder.WriteRune(r)
		if rand.Intn(10) == 0 {
			builder.WriteRune(invisibles[rand.Intn(len(invisibles))])
		}
	}
	return builder.String()
}

func randomNormalizeForm(input string) string {
	if rand.Intn(2) == 0 {
		return norm.NFD.String(input)
	}
	return norm.NFC.String(input)
}

func randomMarkdownWrap(input string) string {
	wrappers := []string{"**", "*", "__", "_"}
	if rand.Intn(3) != 0 {
		return input
	}
	wrapper := wrappers[rand.Intn(len(wrappers))]
	return wrapper + input + wrapper
}

func randomReplaceQuotes(input string) string {
	replacements := map[rune]rune{
		'"':  '\u201C',
		'\'': '\u2018',
	}
	var builder strings.Builder
	builder.Grow(len(input))
	for _, r := range input {
		if rep, ok := replacements[r]; ok && rand.Intn(2) == 0 {
			builder.WriteRune(rep)
			continue
		}
		builder.WriteRune(r)
	}
	return builder.String()
}

func randomShuffleWhitespace(input string) string {
	spaces := []rune{' ', '\t', '\n'}
	var builder strings.Builder
	builder.Grow(len(input))
	for _, r := range input {
		if unicode.IsSpace(r) && rand.Intn(3) == 0 {
			builder.WriteRune(spaces[rand.Intn(len(spaces))])
			continue
		}
		builder.WriteRune(r)
	}
	return builder.String()
}

func TestPhase1FixtureParsing(t *testing.T) {
	fixtureDir := filepath.Join("..", "testdata", "fixtures")
	chunk := models.Chunk{
		ChunkID: "abcdef0123456789",
		Content: SanitizeText("The city of Ornata stands tall. It was founded in 1204."),
	}

	payload, err := os.ReadFile(filepath.Join(fixtureDir, "phase1_claims.txt"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	claims, err := ParseClaimsOutput(string(payload), chunk, nil, contextwindow.Config{Enabled: false})
	if err != nil {
		t.Fatalf("parse fixture: %v", err)
	}
	if len(claims) != 2 {
		t.Fatalf("expected 2 claims, got %d", len(claims))
	}

	payload, err = os.ReadFile(filepath.Join(fixtureDir, "phase1_zero.txt"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	claims, err = ParseClaimsOutput(string(payload), chunk, nil, contextwindow.Config{Enabled: false})
	if err != nil {
		t.Fatalf("parse fixture zero: %v", err)
	}
	if len(claims) != 0 {
		t.Fatalf("expected zero claims, got %d", len(claims))
	}

	payload, err = os.ReadFile(filepath.Join(fixtureDir, "phase1_malformed.txt"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	if _, err := ParseClaimsOutput(string(payload), chunk, nil, contextwindow.Config{Enabled: false}); err == nil {
		t.Fatalf("expected malformed fixture to fail")
	}
}
