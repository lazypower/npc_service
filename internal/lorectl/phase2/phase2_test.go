package phase2

import (
	"bytes"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"

	contextwindow "npc_service/internal/lorectl/context"
	"npc_service/internal/lorectl/models"
	"npc_service/internal/lorectl/phase1"
)

func TestParseRelationsOutputValid(t *testing.T) {
	chunk := models.Chunk{
		ChunkID: "abcdef0123456789",
		Content: phase1.SanitizeText("The sky is blue. Ornata stands tall."),
	}
	raw := strings.Join([]string{
		"RELATIONS:",
		"sky | is | blue || \"sky is blue\"",
		"ornata | stands | tall || \"ornata stands tall\"",
	}, "\n")

	relations, err := ParseRelationsOutput(raw, chunk, nil, contextwindow.Config{Enabled: false})
	if err != nil {
		t.Fatalf("parse relations: %v", err)
	}
	if len(relations) != 2 {
		t.Fatalf("expected 2 relations, got %d", len(relations))
	}
}

func TestParseRelationsOutputHeaderless(t *testing.T) {
	chunk := models.Chunk{
		ChunkID: "abcdef0123456789",
		Content: phase1.SanitizeText("greybrim station is a caravan waystation in the ashen steppes. greybrim station lies south of the goldwound mountains."),
	}
	raw := strings.Join([]string{
		`greybrim station | is | a caravan waystation in the ashen steppes || "greybrim station is a caravan waystation in the ashen steppes"`,
		`greybrim station | lies | south of the goldwound mountains || "greybrim station lies south of the goldwound mountains"`,
	}, "\n")

	relations, err := ParseRelationsOutput(raw, chunk, nil, contextwindow.Config{Enabled: false})
	if err != nil {
		t.Fatalf("parse headerless relations: %v", err)
	}
	if len(relations) != 2 {
		t.Fatalf("expected 2 relations, got %d", len(relations))
	}
	if relations[0].Subject != "greybrim station" {
		t.Errorf("expected subject 'greybrim station', got %q", relations[0].Subject)
	}
	if relations[1].Verb != "lies" {
		t.Errorf("expected verb 'lies', got %q", relations[1].Verb)
	}
}

func TestParseRelationsOutputZero(t *testing.T) {
	chunk := models.Chunk{ChunkID: "abcdef0123456789", Content: phase1.SanitizeText("irrelevant")}
	raw := "RELATIONS:\n"

	relations, err := ParseRelationsOutput(raw, chunk, nil, contextwindow.Config{Enabled: false})
	if err != nil {
		t.Fatalf("parse relations: %v", err)
	}
	if len(relations) != 0 {
		t.Fatalf("expected zero relations, got %d", len(relations))
	}
}

func TestParseRelationsOutputMalformed(t *testing.T) {
	chunk := models.Chunk{ChunkID: "abcdef0123456789", Content: phase1.SanitizeText("irrelevant")}
	cases := []struct {
		name string
		raw  string
	}{
		{name: "no relations or header", raw: "some random text with no pipes"},
		{name: "missing delimiter", raw: "RELATIONS:\n sky | is | blue"},
		{name: "missing triple", raw: "RELATIONS:\n sky || \"sky\""},
		{name: "empty evidence", raw: "RELATIONS:\n sky | is | blue || \"\""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := ParseRelationsOutput(tc.raw, chunk, nil, contextwindow.Config{Enabled: false}); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}
}

func TestFindEvidenceOffsetsMultipleOccurrences(t *testing.T) {
	content := "sky is blue. sky is blue."
	evidence := "sky is blue"

	var buffer bytes.Buffer
	previousWriter := log.Writer()
	previousFlags := log.Flags()
	log.SetOutput(&buffer)
	log.SetFlags(0)
	defer func() {
		log.SetOutput(previousWriter)
		log.SetFlags(previousFlags)
	}()

	start, end, err := findEvidenceOffsets(content, evidence)
	if err != nil {
		t.Fatalf("find evidence offsets: %v", err)
	}
	if start != 0 || end != len(evidence) {
		t.Fatalf("expected offsets 0-%d, got %d-%d", len(evidence), start, end)
	}
	if !strings.Contains(buffer.String(), "using first occurrence") {
		t.Fatalf("expected warning for multiple occurrences")
	}
}

func TestAssignRelationsWithUnassigned(t *testing.T) {
	chunkID := "abcdef0123456789"
	relations := []models.Relation{{
		ChunkID:          chunkID,
		Subject:          "sky",
		Verb:             "is",
		Object:           "blue",
		Evidence:         "sky is blue",
		OffsetStartBytes: 0,
		OffsetEndBytes:   11,
	}}
	claims := []models.Claim{{
		ClaimID:          "aabbccddeeff0011",
		ChunkID:          chunkID,
		ClaimText:        "sky is blue",
		Evidence:         "sky is blue",
		OffsetStartBytes: 0,
		OffsetEndBytes:   11,
		FullSentence:     "sky is blue.",
	}}

	assigned, err := AssignRelations(chunkID, relations, claims)
	if err != nil {
		t.Fatalf("assign relations: %v", err)
	}
	if assigned[0].ClaimID != claims[0].ClaimID {
		t.Fatalf("expected claim ID to be assigned")
	}

	assigned, err = AssignRelations(chunkID, relations, []models.Claim{})
	if err != nil {
		t.Fatalf("assign relations unassigned: %v", err)
	}
	if !strings.Contains(assigned[0].ClaimID, "unassigned") {
		t.Fatalf("expected unassigned claim ID, got %s", assigned[0].ClaimID)
	}
}

func TestPhase2FixtureParsing(t *testing.T) {
	fixtureDir := filepath.Join("..", "testdata", "fixtures")
	chunk := models.Chunk{
		ChunkID: "abcdef0123456789",
		Content: phase1.SanitizeText("The sky is blue. Ornata stands tall."),
	}

	payload, err := os.ReadFile(filepath.Join(fixtureDir, "phase2_relations.txt"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	relations, err := ParseRelationsOutput(string(payload), chunk, nil, contextwindow.Config{Enabled: false})
	if err != nil {
		t.Fatalf("parse fixture: %v", err)
	}
	if len(relations) != 2 {
		t.Fatalf("expected 2 relations, got %d", len(relations))
	}

	payload, err = os.ReadFile(filepath.Join(fixtureDir, "phase2_zero.txt"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	relations, err = ParseRelationsOutput(string(payload), chunk, nil, contextwindow.Config{Enabled: false})
	if err != nil {
		t.Fatalf("parse fixture zero: %v", err)
	}
	if len(relations) != 0 {
		t.Fatalf("expected zero relations, got %d", len(relations))
	}

	payload, err = os.ReadFile(filepath.Join(fixtureDir, "phase2_malformed.txt"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	if _, err := ParseRelationsOutput(string(payload), chunk, nil, contextwindow.Config{Enabled: false}); err == nil {
		t.Fatalf("expected malformed fixture to fail")
	}
}
