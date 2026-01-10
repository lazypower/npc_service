//go:build phase9_cursed

package classifier

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCursedFixturesPresent(t *testing.T) {
	root := filepath.Join("..", "..", "testdata", "phase9", "cursed")
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatalf("read cursed dir: %v", err)
	}
	if len(entries) == 0 {
		t.Fatalf("expected cursed fixtures")
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		if !strings.HasSuffix(entry.Name(), ".txt") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(root, entry.Name()))
		if err != nil {
			t.Fatalf("read cursed fixture: %v", err)
		}
		if len(strings.TrimSpace(string(data))) == 0 {
			t.Fatalf("fixture %s is empty", entry.Name())
		}
	}
}
