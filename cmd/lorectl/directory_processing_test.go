package main

import (
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"testing"

	"npc_service/internal/lorectl/config"
)

func TestRunChunk_DirectoryTargets(t *testing.T) {
	tmpDir := t.TempDir()
	files := []string{
		filepath.Join(tmpDir, "b.txt"),
		filepath.Join(tmpDir, "a.md"),
	}
	for _, filePath := range files {
		if err := os.WriteFile(filePath, []byte("data"), 0644); err != nil {
			t.Fatalf("write file: %v", err)
		}
	}
	if err := os.WriteFile(filepath.Join(tmpDir, ".hidden.md"), []byte("skip"), 0644); err != nil {
		t.Fatalf("write file: %v", err)
	}
	hiddenDir := filepath.Join(tmpDir, ".hidden")
	if err := os.Mkdir(hiddenDir, 0755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(hiddenDir, "secret.md"), []byte("skip"), 0644); err != nil {
		t.Fatalf("write file: %v", err)
	}
	if err := os.WriteFile(filepath.Join(tmpDir, "ignore.log"), []byte("skip"), 0644); err != nil {
		t.Fatalf("write file: %v", err)
	}

	var processed []string
	stubCommandConfig(t)
	previousRunChunk := runChunkForFile
	runChunkForFile = func(path string, cfg *config.Config) error {
		processed = append(processed, path)
		return nil
	}
	t.Cleanup(func() {
		runChunkForFile = previousRunChunk
	})

	if err := runChunk(nil, []string{tmpDir}); err != nil {
		t.Fatalf("runChunk: %v", err)
	}

	expected := append([]string(nil), files...)
	sort.Strings(expected)
	if !reflect.DeepEqual(processed, expected) {
		t.Fatalf("expected %v, got %v", expected, processed)
	}
}

func TestRunExtraction_DirectoryTargets(t *testing.T) {
	tmpDir := t.TempDir()
	files := []string{
		filepath.Join(tmpDir, "alpha.md"),
		filepath.Join(tmpDir, "beta.txt"),
	}
	for _, filePath := range files {
		if err := os.WriteFile(filePath, []byte("data"), 0644); err != nil {
			t.Fatalf("write file: %v", err)
		}
	}

	var processed []string
	stubCommandConfig(t)
	previousRunExtraction := runExtractionForFile
	runExtractionForFile = func(path string, cfg *config.Config) error {
		processed = append(processed, path)
		return nil
	}
	t.Cleanup(func() {
		runExtractionForFile = previousRunExtraction
	})

	if err := runExtraction(nil, []string{tmpDir}); err != nil {
		t.Fatalf("runExtraction: %v", err)
	}

	expected := append([]string(nil), files...)
	sort.Strings(expected)
	if !reflect.DeepEqual(processed, expected) {
		t.Fatalf("expected %v, got %v", expected, processed)
	}
}

func TestRunPhase_DirectoryTargets(t *testing.T) {
	tmpDir := t.TempDir()
	nestedDir := filepath.Join(tmpDir, "nested")
	if err := os.Mkdir(nestedDir, 0755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	files := []string{
		filepath.Join(tmpDir, "alpha.md"),
		filepath.Join(nestedDir, "beta.md"),
	}
	for _, filePath := range files {
		if err := os.WriteFile(filePath, []byte("data"), 0644); err != nil {
			t.Fatalf("write file: %v", err)
		}
	}

	var processed []string
	stubCommandConfig(t)
	previousRunPhase1 := runPhase1ForFile
	runPhase1ForFile = func(path string, cfg *config.Config) error {
		processed = append(processed, path)
		return nil
	}
	t.Cleanup(func() {
		runPhase1ForFile = previousRunPhase1
	})

	if err := runPhase(nil, []string{"1", tmpDir}); err != nil {
		t.Fatalf("runPhase: %v", err)
	}

	expected := append([]string(nil), files...)
	sort.Strings(expected)
	if !reflect.DeepEqual(processed, expected) {
		t.Fatalf("expected %v, got %v", expected, processed)
	}
}

func stubCommandConfig(t *testing.T) {
	t.Helper()
	previousLoad := loadConfigFunc
	previousInit := initWorkspaceFunc
	loadConfigFunc = func() (*config.Config, error) {
		return &config.Config{}, nil
	}
	initWorkspaceFunc = func(cfg *config.Config) error {
		return nil
	}
	t.Cleanup(func() {
		loadConfigFunc = previousLoad
		initWorkspaceFunc = previousInit
	})
}
