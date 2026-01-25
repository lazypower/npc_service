package paths

import (
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"testing"
)

func TestResolveTargets(t *testing.T) {
	t.Run("file", func(t *testing.T) {
		tmpDir := t.TempDir()
		filePath := filepath.Join(tmpDir, "doc.md")
		if err := os.WriteFile(filePath, []byte("hello"), 0644); err != nil {
			t.Fatalf("write file: %v", err)
		}

		targets, err := ResolveTargets(filePath)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		expected := []string{filePath}
		if !reflect.DeepEqual(targets, expected) {
			t.Fatalf("expected %v, got %v", expected, targets)
		}
	})

	t.Run("directory", func(t *testing.T) {
		tmpDir := t.TempDir()
		files := []string{
			filepath.Join(tmpDir, "b.txt"),
			filepath.Join(tmpDir, "a.md"),
			filepath.Join(tmpDir, "c.md"),
		}
		for _, filePath := range files {
			if err := os.WriteFile(filePath, []byte("hello"), 0644); err != nil {
				t.Fatalf("write file: %v", err)
			}
		}
		if err := os.WriteFile(filepath.Join(tmpDir, "ignore.pdf"), []byte("skip"), 0644); err != nil {
			t.Fatalf("write file: %v", err)
		}

		targets, err := ResolveTargets(tmpDir)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		expected := append([]string(nil), files...)
		sort.Strings(expected)
		if !reflect.DeepEqual(targets, expected) {
			t.Fatalf("expected %v, got %v", expected, targets)
		}
	})

	t.Run("nested", func(t *testing.T) {
		tmpDir := t.TempDir()
		nestedDir := filepath.Join(tmpDir, "nested")
		if err := os.Mkdir(nestedDir, 0755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}

		rootFile := filepath.Join(tmpDir, "root.md")
		nestedFile := filepath.Join(nestedDir, "inner.txt")
		if err := os.WriteFile(rootFile, []byte("root"), 0644); err != nil {
			t.Fatalf("write file: %v", err)
		}
		if err := os.WriteFile(nestedFile, []byte("nested"), 0644); err != nil {
			t.Fatalf("write file: %v", err)
		}

		targets, err := ResolveTargets(tmpDir)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		expected := []string{nestedFile, rootFile}
		sort.Strings(expected)
		if !reflect.DeepEqual(targets, expected) {
			t.Fatalf("expected %v, got %v", expected, targets)
		}
	})

	t.Run("hidden", func(t *testing.T) {
		tmpDir := t.TempDir()
		hiddenDir := filepath.Join(tmpDir, ".hidden")
		if err := os.Mkdir(hiddenDir, 0755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}

		visibleFile := filepath.Join(tmpDir, "visible.md")
		hiddenFile := filepath.Join(tmpDir, ".secret.md")
		hiddenDirFile := filepath.Join(hiddenDir, "nested.md")
		if err := os.WriteFile(visibleFile, []byte("visible"), 0644); err != nil {
			t.Fatalf("write file: %v", err)
		}
		if err := os.WriteFile(hiddenFile, []byte("hidden"), 0644); err != nil {
			t.Fatalf("write file: %v", err)
		}
		if err := os.WriteFile(hiddenDirFile, []byte("hidden"), 0644); err != nil {
			t.Fatalf("write file: %v", err)
		}

		targets, err := ResolveTargets(tmpDir)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		expected := []string{visibleFile}
		if !reflect.DeepEqual(targets, expected) {
			t.Fatalf("expected %v, got %v", expected, targets)
		}
	})

	t.Run("no matches", func(t *testing.T) {
		tmpDir := t.TempDir()
		if err := os.WriteFile(filepath.Join(tmpDir, "empty.log"), []byte("nope"), 0644); err != nil {
			t.Fatalf("write file: %v", err)
		}

		if _, err := ResolveTargets(tmpDir); err == nil {
			t.Fatalf("expected error for empty directory")
		}
	})
}
