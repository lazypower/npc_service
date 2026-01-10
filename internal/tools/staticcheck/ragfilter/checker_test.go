package ragfilter

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckDirRejectsInsertWithoutFilter(t *testing.T) {
	root := t.TempDir()
	content := `package sample

import (
	"context"
	"npc_service/internal/classifier/filter"
)

type store struct{}

func (s store) Insert(ctx context.Context, chunk filter.ApprovedLoreChunk) error { return nil }

func bad() {
	var s store
	chunk := filter.ApprovedLoreChunk{}
	_ = s.Insert(context.Background(), chunk)
}
`

	filePath := filepath.Join(root, "bad.go")
	if err := os.WriteFile(filePath, []byte(content), 0o600); err != nil {
		t.Fatalf("write failed: %v", err)
	}

	issues, err := CheckDir(root)
	if err != nil {
		t.Fatalf("check failed: %v", err)
	}
	if len(issues) == 0 {
		t.Fatalf("expected issues, got none")
	}
}

func TestCheckDirAllowsFilterForRAG(t *testing.T) {
	root := t.TempDir()
	content := `package sample

import (
	"context"
	"npc_service/internal/classifier/filter"
)

type store struct{}

func (s store) Insert(ctx context.Context, chunk filter.ApprovedLoreChunk) error { return nil }

func good() {
	input := filter.FilterInput{}
	chunk, ok, err := filter.FilterForRAG(input)
	if err != nil || !ok {
		return
	}
	var s store
	_ = s.Insert(context.Background(), chunk)
}
`

	filePath := filepath.Join(root, "good.go")
	if err := os.WriteFile(filePath, []byte(content), 0o600); err != nil {
		t.Fatalf("write failed: %v", err)
	}

	issues, err := CheckDir(root)
	if err != nil {
		t.Fatalf("check failed: %v", err)
	}
	if len(issues) != 0 {
		t.Fatalf("expected no issues, got %v", issues)
	}
}

func TestCheckDirFlagsHoneypotInsert(t *testing.T) {
	root := t.TempDir()
	content := `package sample

import (
	"context"
	"npc_service/internal/classifier/filter"
)

type store struct{}

func (s store) Insert(ctx context.Context, chunk filter.ApprovedLoreChunk) error { return nil }

func bad() {
	input := filter.FilterInput{}
	chunk, ok, err := filter.FilterForRAG(input)
	if err != nil || !ok {
		return
	}
	honeypotActive := true
	if honeypotActive {
		var s store
		_ = s.Insert(context.Background(), chunk)
	}
}
`

	filePath := filepath.Join(root, "honeypot.go")
	if err := os.WriteFile(filePath, []byte(content), 0o600); err != nil {
		t.Fatalf("write failed: %v", err)
	}

	issues, err := CheckDir(root)
	if err != nil {
		t.Fatalf("check failed: %v", err)
	}
	if len(issues) == 0 {
		t.Fatalf("expected issues, got none")
	}
}

func TestCheckDirNotesValidation(t *testing.T) {
	root := t.TempDir()
	longNote := strings.Repeat("a", 141)
	content := `package sample

 type classification struct {
 	Notes []string
 }

 func bad() {
 	_ = classification{Notes: []string{"worldbuilding", "extra", "more"}}
 	_ = classification{Notes: []string{"` + longNote + `"}}
 }
 `

	filePath := filepath.Join(root, "notes.go")
	if err := os.WriteFile(filePath, []byte(content), 0o600); err != nil {
		t.Fatalf("write failed: %v", err)
	}

	issues, err := CheckDir(root)
	if err != nil {
		t.Fatalf("check failed: %v", err)
	}
	if len(issues) < 2 {
		t.Fatalf("expected notes issues, got %v", issues)
	}
}

func TestCheckDirRejectsInsertLiteral(t *testing.T) {
	root := t.TempDir()
	content := `package sample

import (
	"context"
	"npc_service/internal/classifier/filter"
)

type store struct{}

func (s store) Insert(ctx context.Context, chunk filter.ApprovedLoreChunk) error { return nil }

func bad() {
	var s store
	_ = s.Insert(context.Background(), filter.ApprovedLoreChunk{})
}
`

	filePath := filepath.Join(root, "literal.go")
	if err := os.WriteFile(filePath, []byte(content), 0o600); err != nil {
		t.Fatalf("write failed: %v", err)
	}

	issues, err := CheckDir(root)
	if err != nil {
		t.Fatalf("check failed: %v", err)
	}
	if len(issues) == 0 {
		t.Fatalf("expected issues, got none")
	}
}

func TestCheckDirRejectsWrapperInsert(t *testing.T) {
	root := t.TempDir()
	content := `package sample

import (
	"context"
	"npc_service/internal/classifier/filter"
)

type store struct{}

func (s store) Insert(ctx context.Context, chunk filter.ApprovedLoreChunk) error { return nil }

func wrap() filter.ApprovedLoreChunk {
	input := filter.FilterInput{}
	chunk, _, _ := filter.FilterForRAG(input)
	return chunk
}

func bad() {
	var s store
	_ = s.Insert(context.Background(), wrap())
}
`

	filePath := filepath.Join(root, "wrapper.go")
	if err := os.WriteFile(filePath, []byte(content), 0o600); err != nil {
		t.Fatalf("write failed: %v", err)
	}

	issues, err := CheckDir(root)
	if err != nil {
		t.Fatalf("check failed: %v", err)
	}
	if len(issues) == 0 {
		t.Fatalf("expected issues, got none")
	}
}

func TestCheckDirFlagsHoneypotElseInsert(t *testing.T) {
	root := t.TempDir()
	content := `package sample

import (
	"context"
	"npc_service/internal/classifier/filter"
)

type store struct{}

func (s store) Insert(ctx context.Context, chunk filter.ApprovedLoreChunk) error { return nil }

func bad() {
	input := filter.FilterInput{}
	chunk, ok, err := filter.FilterForRAG(input)
	if err != nil || !ok {
		return
	}
	honeypotActive := true
	if honeypotActive {
		// no-op
	} else {
		var s store
		_ = s.Insert(context.Background(), chunk)
	}
}
`

	filePath := filepath.Join(root, "honeypot_else.go")
	if err := os.WriteFile(filePath, []byte(content), 0o600); err != nil {
		t.Fatalf("write failed: %v", err)
	}

	issues, err := CheckDir(root)
	if err != nil {
		t.Fatalf("check failed: %v", err)
	}
	if len(issues) == 0 {
		t.Fatalf("expected issues, got none")
	}
}
