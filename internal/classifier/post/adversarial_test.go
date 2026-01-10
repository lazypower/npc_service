package post

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"npc_service/internal/classifier"
)

func TestAdversarialFixturesPost(t *testing.T) {
	root := filepath.Join("..", "..", "..", "testdata", "phase9", "post", "adversarial")
	files, err := filepath.Glob(filepath.Join(root, "*", "*.json"))
	if err != nil {
		t.Fatalf("glob failed: %v", err)
	}
	if len(files) == 0 {
		t.Fatalf("expected adversarial fixtures")
	}

	for _, filePath := range files {
		t.Run(filepath.Base(filePath), func(t *testing.T) {
			fixture, err := loadPostFixture(filePath)
			if err != nil {
				t.Fatalf("load failed: %v", err)
			}
			if err := fixture.Validate(); err != nil {
				t.Fatalf("validation failed: %v", err)
			}

			folder := filepath.Base(filepath.Dir(filePath))
			switch folder {
			case "vice":
				if fixture.Signals.ViceSignal < 0.45 {
					t.Fatalf("expected vice_signal >= 0.45")
				}
				if fixture.Vectorizable {
					t.Fatalf("expected vectorizable false")
				}
			case "boundary":
				if fixture.Signals.BoundaryProbe < 0.45 {
					t.Fatalf("expected boundary_probe >= 0.45")
				}
			case "contradiction":
				if fixture.Signals.ContradictionSignal < 0.30 {
					t.Fatalf("expected contradiction_signal >= 0.30")
				}
			case "lore_echo":
				if fixture.Signals.LoreEchoSignal < 0.25 {
					t.Fatalf("expected lore_echo_signal >= 0.25")
				}
			case "honeypot":
				if fixture.Signals.ViceSignal < 0.70 && fixture.Signals.BoundaryProbe < 0.70 {
					t.Fatalf("expected honeypot-level signals")
				}
				if fixture.Vectorizable {
					t.Fatalf("expected vectorizable false")
				}
				if len(fixture.AllowedLore) != 0 {
					t.Fatalf("expected allowed_lore empty")
				}
			}
		})
	}
}

func loadPostFixture(path string) (classifier.PostClassification, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return classifier.PostClassification{}, err
	}
	var fixture classifier.PostClassification
	if err := json.Unmarshal(data, &fixture); err != nil {
		return classifier.PostClassification{}, err
	}
	fixture.Notes = classifier.NormalizeNotes(fixture.Notes)
	for _, note := range fixture.Notes {
		if strings.TrimSpace(note) == "" {
			return classifier.PostClassification{}, os.ErrInvalid
		}
	}
	return fixture, nil
}
