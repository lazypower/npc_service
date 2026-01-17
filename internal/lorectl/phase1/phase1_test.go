package phase1

import (
	"bytes"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"npc_service/internal/lorectl/models"
)

func TestParseClaimsOutputValid(t *testing.T) {
	chunk := models.Chunk{
		ChunkID: "abcdef0123456789",
		Content: "The city of Ornata stands tall. It was founded in 1204.",
	}
	raw := strings.Join([]string{
		"CLAIMS:",
		"- Ornata stands tall | Ornata stands tall | The city of Ornata stands tall.",
		"- Ornata was founded in 1204 | founded in 1204 | It was founded in 1204.",
	}, "\n")

	claims, err := ParseClaimsOutput(raw, chunk)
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
	chunk := models.Chunk{ChunkID: "abcdef0123456789"}
	raw := "CLAIMS:\n"

	claims, err := ParseClaimsOutput(raw, chunk)
	if err != nil {
		t.Fatalf("parse claims: %v", err)
	}
	if len(claims) != 0 {
		t.Fatalf("expected zero claims, got %d", len(claims))
	}
}

func TestParseClaimsOutputMalformed(t *testing.T) {
	chunk := models.Chunk{ChunkID: "abcdef0123456789"}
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
			if _, err := ParseClaimsOutput(tc.raw, chunk); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}
}

func TestFindEvidenceOffsetsMultipleOccurrences(t *testing.T) {
	content := "The city of Ornata. The city of Ornata stands tall."
	evidence := "city of Ornata"
	fullSentence := "The city of Ornata stands tall."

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
	content := "The city of Ornata stands tall."
	evidence := "Ornata stands tall"
	fullSentence := "The city of Ornata stands tall."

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
	content := "The city of Ornata stands tall."
	evidence := "nonexistent"
	fullSentence := ""

	if _, _, err := findEvidenceOffsets(content, evidence, fullSentence); err == nil {
		t.Fatalf("expected error for missing evidence")
	}
}

func TestPhase1FixtureParsing(t *testing.T) {
	fixtureDir := filepath.Join("..", "testdata", "fixtures")
	chunk := models.Chunk{
		ChunkID: "abcdef0123456789",
		Content: "The city of Ornata stands tall. It was founded in 1204.",
	}

	payload, err := os.ReadFile(filepath.Join(fixtureDir, "phase1_claims.txt"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	claims, err := ParseClaimsOutput(string(payload), chunk)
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
	claims, err = ParseClaimsOutput(string(payload), chunk)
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
	if _, err := ParseClaimsOutput(string(payload), chunk); err == nil {
		t.Fatalf("expected malformed fixture to fail")
	}
}
