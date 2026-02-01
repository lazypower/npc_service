package phase0

import (
	"bytes"
	"context"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"npc_service/internal/lorectl/metadata"
	"npc_service/internal/lorectl/models"
)

func TestParsePhase0OutputValid(t *testing.T) {
	chunk := models.Chunk{
		ChunkID:      "abcdef0123456789",
		Content:      "hello world.",
		OffsetBytes:  10,
		OffsetTokens: 2,
		LengthTokens: 3,
	}

	raw := strings.Join([]string{
		"eligible_for_extraction: true",
		"reason: contains factual statements",
		"confidence: 42",
	}, "\n")

	meta, err := ParsePhase0Output(raw, chunk)
	if err != nil {
		t.Fatalf("parse output: %v", err)
	}

	if meta.ChunkID != chunk.ChunkID {
		t.Fatalf("expected chunk id %s, got %s", chunk.ChunkID, meta.ChunkID)
	}
	if !meta.EligibleForExtraction {
		t.Fatalf("expected eligible_for_extraction true")
	}
	if meta.Reason != "contains factual statements" {
		t.Fatalf("unexpected reason: %s", meta.Reason)
	}
	if meta.Confidence != 42 {
		t.Fatalf("unexpected confidence: %d", meta.Confidence)
	}

	if err := ValidatePhase0Output(meta); err != nil {
		t.Fatalf("validate output: %v", err)
	}
}

func TestParsePhase0OutputTruncatesReason(t *testing.T) {
	chunk := models.Chunk{ChunkID: "abcdef0123456789", Content: "irrelevant"}
	longReason := "one two three four five six seven eight nine ten eleven twelve thirteen"
	raw := strings.Join([]string{
		"eligible_for_extraction: false",
		"reason: " + longReason,
		"confidence: 7",
	}, "\n")

	var buffer bytes.Buffer
	previousWriter := log.Writer()
	previousFlags := log.Flags()
	log.SetOutput(&buffer)
	log.SetFlags(0)
	defer func() {
		log.SetOutput(previousWriter)
		log.SetFlags(previousFlags)
	}()

	meta, err := ParsePhase0Output(raw, chunk)
	if err != nil {
		t.Fatalf("parse output: %v", err)
	}

	if strings.Count(meta.Reason, " ") != 11 {
		t.Fatalf("expected truncated reason to have 12 words, got %q", meta.Reason)
	}

	if !strings.Contains(buffer.String(), "Reason truncated") {
		t.Fatalf("expected truncation warning, got %q", buffer.String())
	}
}

func TestParsePhase0OutputMalformed(t *testing.T) {
	chunk := models.Chunk{ChunkID: "abcdef0123456789", Content: "irrelevant"}
	cases := []struct {
		name string
		raw  string
	}{
		{
			name: "missing lines",
			raw:  "eligible_for_extraction: true\nreason: ok",
		},
		{
			name: "missing key",
			raw:  "eligible_for_extraction: true\nwhy: nope\nconfidence: 4",
		},
		{
			name: "invalid confidence",
			raw:  "eligible_for_extraction: true\nreason: ok\nconfidence: 400",
		},
		{
			name: "non integer confidence",
			raw:  "eligible_for_extraction: true\nreason: ok\nconfidence: nope",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := ParsePhase0Output(tc.raw, chunk); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}
}

func TestPhase0FixtureParsing(t *testing.T) {
	fixtureDir := filepath.Join("..", "testdata", "fixtures")
	chunk := models.Chunk{
		ChunkID:      "abcdef0123456789",
		Content:      "fixture content.",
		OffsetBytes:  2,
		OffsetTokens: 1,
		LengthTokens: 3,
	}

	t.Run("eligible", func(t *testing.T) {
		payload, err := os.ReadFile(filepath.Join(fixtureDir, "phase0_eligible.txt"))
		if err != nil {
			t.Fatalf("read fixture: %v", err)
		}
		meta, err := ParsePhase0Output(string(payload), chunk)
		if err != nil {
			t.Fatalf("parse fixture: %v", err)
		}
		if !meta.EligibleForExtraction {
			t.Fatalf("expected eligible_for_extraction true")
		}
		if meta.Confidence != 85 {
			t.Fatalf("expected confidence 85, got %d", meta.Confidence)
		}
	})

	t.Run("ineligible", func(t *testing.T) {
		payload, err := os.ReadFile(filepath.Join(fixtureDir, "phase0_ineligible.txt"))
		if err != nil {
			t.Fatalf("read fixture: %v", err)
		}
		meta, err := ParsePhase0Output(string(payload), chunk)
		if err != nil {
			t.Fatalf("parse fixture: %v", err)
		}
		if meta.EligibleForExtraction {
			t.Fatalf("expected eligible_for_extraction false")
		}
		if meta.Confidence != 12 {
			t.Fatalf("expected confidence 12, got %d", meta.Confidence)
		}
	})

	t.Run("malformed", func(t *testing.T) {
		payload, err := os.ReadFile(filepath.Join(fixtureDir, "phase0_malformed.txt"))
		if err != nil {
			t.Fatalf("read fixture: %v", err)
		}
		if _, err := ParsePhase0Output(string(payload), chunk); err == nil {
			t.Fatalf("expected error for malformed fixture")
		}
	})
}

func TestRunPhase0WithMetadata_BindsRawText(t *testing.T) {
	client := &mockLLMClient{
		response: strings.Join([]string{
			"eligible_for_extraction: true",
			"reason: ok",
			"confidence: 50",
		}, "\n"),
	}

	chunk := models.Chunk{
		ChunkID: "abcdef0123456789",
		Content: "the quick brown fox",
	}

	rawMeta := &metadata.RawMetadata{
		FilePath:        "doc.md",
		RawText:         "## Heading\n\nThe quick brown fox",
		RawHash:         "rawhash",
		HeadingPath:     []string{"Heading"},
		TopLevelTitle:   "Heading",
		FirstProperNoun: "Quick",
	}

	meta, err := RunPhase0WithMetadata(context.Background(), client, chunk, rawMeta)
	if err != nil {
		t.Fatalf("run phase0 with metadata: %v", err)
	}

	if meta.RawText != rawMeta.RawText {
		t.Fatalf("expected raw_text %q, got %q", rawMeta.RawText, meta.RawText)
	}
	if meta.SanitizedText != chunk.Content {
		t.Fatalf("expected sanitized_text %q, got %q", chunk.Content, meta.SanitizedText)
	}
}

type mockLLMClient struct {
	response string
}

func (m *mockLLMClient) Generate(ctx context.Context, prompt string) (string, error) {
	return m.response, nil
}
