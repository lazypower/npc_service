package voices

import (
	"os"
	"path/filepath"
	"testing"
)

// minimalWAV returns a minimal valid WAV file (44-byte header + 4 bytes of silence).
func minimalWAV() []byte {
	// RIFF header for a 4-byte PCM WAV (16-bit mono 24kHz)
	wav := make([]byte, 48)
	copy(wav[0:4], "RIFF")
	// File size - 8
	putLE32(wav[4:8], 40)
	copy(wav[8:12], "WAVE")

	// fmt chunk
	copy(wav[12:16], "fmt ")
	putLE32(wav[16:20], 16) // chunk size
	putLE16(wav[20:22], 1)  // PCM format
	putLE16(wav[22:24], 1)  // mono
	putLE32(wav[24:28], 24000)
	putLE32(wav[28:32], 48000) // byte rate
	putLE16(wav[32:34], 2)     // block align
	putLE16(wav[34:36], 16)    // bits per sample

	// data chunk
	copy(wav[36:40], "data")
	putLE32(wav[40:44], 4) // data size
	// 4 bytes of silence (zeros already)

	return wav
}

func putLE16(b []byte, v uint16) {
	b[0] = byte(v)
	b[1] = byte(v >> 8)
}

func putLE32(b []byte, v uint32) {
	b[0] = byte(v)
	b[1] = byte(v >> 8)
	b[2] = byte(v >> 16)
	b[3] = byte(v >> 24)
}

func TestNewLibrary_LoadsVoices(t *testing.T) {
	dir := t.TempDir()

	// Create a WAV file with transcript
	wav := minimalWAV()
	if err := os.WriteFile(filepath.Join(dir, "tavern_keeper.wav"), wav, 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "tavern_keeper.txt"), []byte("Welcome to my inn!"), 0644); err != nil {
		t.Fatal(err)
	}

	// Create a WAV file without transcript
	if err := os.WriteFile(filepath.Join(dir, "warrior.wav"), wav, 0644); err != nil {
		t.Fatal(err)
	}

	lib, err := NewLibrary(dir)
	if err != nil {
		t.Fatalf("NewLibrary: %v", err)
	}

	names := lib.List()
	if len(names) != 2 {
		t.Fatalf("expected 2 voices, got %d: %v", len(names), names)
	}
	if names[0] != "tavern_keeper" || names[1] != "warrior" {
		t.Errorf("unexpected voice names: %v", names)
	}

	// Verify voice with transcript
	v, err := lib.Get("tavern_keeper")
	if err != nil {
		t.Fatalf("Get tavern_keeper: %v", err)
	}
	if v.Transcript != "Welcome to my inn!" {
		t.Errorf("transcript = %q, want %q", v.Transcript, "Welcome to my inn!")
	}
	if len(v.AudioData) != len(wav) {
		t.Errorf("audio data length = %d, want %d", len(v.AudioData), len(wav))
	}

	// Verify voice without transcript
	v2, err := lib.Get("warrior")
	if err != nil {
		t.Fatalf("Get warrior: %v", err)
	}
	if v2.Transcript != "" {
		t.Errorf("expected empty transcript, got %q", v2.Transcript)
	}
}

func TestNewLibrary_EmptyDir(t *testing.T) {
	dir := t.TempDir()

	lib, err := NewLibrary(dir)
	if err != nil {
		t.Fatalf("NewLibrary: %v", err)
	}

	names := lib.List()
	if len(names) != 0 {
		t.Errorf("expected 0 voices, got %d", len(names))
	}
}

func TestNewLibrary_InvalidDir(t *testing.T) {
	_, err := NewLibrary("/nonexistent/path")
	if err == nil {
		t.Fatal("expected error for nonexistent directory")
	}
}

func TestLibrary_GetNotFound(t *testing.T) {
	dir := t.TempDir()
	lib, err := NewLibrary(dir)
	if err != nil {
		t.Fatalf("NewLibrary: %v", err)
	}

	_, err = lib.Get("nonexistent")
	if err == nil {
		t.Fatal("expected error for nonexistent voice")
	}
}

func TestLibrary_Add(t *testing.T) {
	dir := t.TempDir()
	lib, err := NewLibrary(dir)
	if err != nil {
		t.Fatalf("NewLibrary: %v", err)
	}

	wav := minimalWAV()
	if err := lib.Add("new_voice", wav, "Hello there."); err != nil {
		t.Fatalf("Add: %v", err)
	}

	// Verify in-memory
	v, err := lib.Get("new_voice")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if v.Transcript != "Hello there." {
		t.Errorf("transcript = %q, want %q", v.Transcript, "Hello there.")
	}

	// Verify on disk
	wavData, err := os.ReadFile(filepath.Join(dir, "new_voice.wav"))
	if err != nil {
		t.Fatalf("reading WAV from disk: %v", err)
	}
	if len(wavData) != len(wav) {
		t.Errorf("WAV on disk length = %d, want %d", len(wavData), len(wav))
	}

	txtData, err := os.ReadFile(filepath.Join(dir, "new_voice.txt"))
	if err != nil {
		t.Fatalf("reading transcript from disk: %v", err)
	}
	if string(txtData) != "Hello there." {
		t.Errorf("transcript on disk = %q, want %q", string(txtData), "Hello there.")
	}
}

func TestLibrary_AddEmptyName(t *testing.T) {
	dir := t.TempDir()
	lib, err := NewLibrary(dir)
	if err != nil {
		t.Fatalf("NewLibrary: %v", err)
	}

	err = lib.Add("", minimalWAV(), "")
	if err == nil {
		t.Fatal("expected error for empty name")
	}
}

func TestLibrary_AddNoTranscript(t *testing.T) {
	dir := t.TempDir()
	lib, err := NewLibrary(dir)
	if err != nil {
		t.Fatalf("NewLibrary: %v", err)
	}

	if err := lib.Add("silent", minimalWAV(), ""); err != nil {
		t.Fatalf("Add: %v", err)
	}

	// No .txt file should exist
	_, err = os.Stat(filepath.Join(dir, "silent.txt"))
	if !os.IsNotExist(err) {
		t.Error("expected no .txt file for voice without transcript")
	}
}

func TestLibrary_Remove(t *testing.T) {
	dir := t.TempDir()
	wav := minimalWAV()
	os.WriteFile(filepath.Join(dir, "removeme.wav"), wav, 0644)
	os.WriteFile(filepath.Join(dir, "removeme.txt"), []byte("bye"), 0644)

	lib, err := NewLibrary(dir)
	if err != nil {
		t.Fatalf("NewLibrary: %v", err)
	}

	if err := lib.Remove("removeme"); err != nil {
		t.Fatalf("Remove: %v", err)
	}

	// Verify removed from cache
	_, err = lib.Get("removeme")
	if err == nil {
		t.Error("expected error after removal")
	}

	// Verify removed from disk
	if _, err := os.Stat(filepath.Join(dir, "removeme.wav")); !os.IsNotExist(err) {
		t.Error("WAV file should be removed from disk")
	}
	if _, err := os.Stat(filepath.Join(dir, "removeme.txt")); !os.IsNotExist(err) {
		t.Error("TXT file should be removed from disk")
	}
}

func TestLibrary_RemoveNotFound(t *testing.T) {
	dir := t.TempDir()
	lib, err := NewLibrary(dir)
	if err != nil {
		t.Fatalf("NewLibrary: %v", err)
	}

	err = lib.Remove("ghost")
	if err == nil {
		t.Fatal("expected error removing nonexistent voice")
	}
}

func TestLibrary_Reload(t *testing.T) {
	dir := t.TempDir()
	wav := minimalWAV()
	os.WriteFile(filepath.Join(dir, "original.wav"), wav, 0644)

	lib, err := NewLibrary(dir)
	if err != nil {
		t.Fatalf("NewLibrary: %v", err)
	}

	if len(lib.List()) != 1 {
		t.Fatal("expected 1 voice after initial load")
	}

	// Add a file directly to disk (simulating external change)
	os.WriteFile(filepath.Join(dir, "added_externally.wav"), wav, 0644)

	if err := lib.Reload(); err != nil {
		t.Fatalf("Reload: %v", err)
	}

	names := lib.List()
	if len(names) != 2 {
		t.Fatalf("expected 2 voices after reload, got %d: %v", len(names), names)
	}
}
