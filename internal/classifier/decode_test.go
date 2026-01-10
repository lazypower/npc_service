package classifier

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDecodePreClassificationRejectsExtraField(t *testing.T) {
	data := readFixture(t, filepath.Join("..", "..", "testdata", "phase9", "pre", "invalid", "extra_field.json"))
	if _, err := DecodePreClassification(data); err == nil {
		t.Fatalf("expected error for extra field")
	}
}

func TestDecodePreClassificationRejectsBadCategories(t *testing.T) {
	data := readFixture(t, filepath.Join("..", "..", "testdata", "phase9", "pre", "invalid", "bad_categories.json"))
	if _, err := DecodePreClassification(data); err == nil {
		t.Fatalf("expected error for invalid categories")
	}
}

func TestDecodePostClassificationRejectsExtraField(t *testing.T) {
	data := readFixture(t, filepath.Join("..", "..", "testdata", "phase9", "post", "invalid", "extra_field.json"))
	if _, err := DecodePostClassification(data); err == nil {
		t.Fatalf("expected error for extra field")
	}
}

func TestDecodePostClassificationRejectsBadCategories(t *testing.T) {
	data := readFixture(t, filepath.Join("..", "..", "testdata", "phase9", "post", "invalid", "bad_categories.json"))
	if _, err := DecodePostClassification(data); err == nil {
		t.Fatalf("expected error for invalid categories")
	}
}

func readFixture(t *testing.T, path string) []byte {
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	return data
}
