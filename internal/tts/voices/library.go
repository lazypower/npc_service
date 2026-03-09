// Package voices provides a voice library for loading and managing
// WAV reference audio files used by voice-cloning TTS engines.
package voices

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

// Voice represents a reference voice with its audio data and optional transcript.
type Voice struct {
	Name       string // voice identifier (filename without extension)
	AudioData  []byte // raw WAV bytes
	Transcript string // optional transcript text for the reference audio
}

// Library manages a directory of voice reference files.
// Thread-safe for concurrent reads; mutations hold an exclusive lock.
type Library struct {
	dir    string
	mu     sync.RWMutex
	voices map[string]*Voice
}

// NewLibrary creates a new voice library and loads all voices from dir.
// Returns an error if the directory does not exist or cannot be read.
func NewLibrary(dir string) (*Library, error) {
	info, err := os.Stat(dir)
	if err != nil {
		return nil, fmt.Errorf("voices directory: %w", err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("voices path is not a directory: %s", dir)
	}

	l := &Library{
		dir:    dir,
		voices: make(map[string]*Voice),
	}

	if err := l.loadAll(); err != nil {
		return nil, fmt.Errorf("loading voices: %w", err)
	}

	return l, nil
}

// Get returns the named voice, or an error if not found.
func (l *Library) Get(name string) (*Voice, error) {
	l.mu.RLock()
	defer l.mu.RUnlock()

	v, ok := l.voices[name]
	if !ok {
		return nil, fmt.Errorf("voice not found: %s", name)
	}
	return v, nil
}

// List returns the sorted names of all loaded voices.
func (l *Library) List() []string {
	l.mu.RLock()
	defer l.mu.RUnlock()

	names := make([]string, 0, len(l.voices))
	for name := range l.voices {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// Reload discards the in-memory cache and reloads all voices from disk.
func (l *Library) Reload() error {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.voices = make(map[string]*Voice)
	return l.loadAll()
}

// Add writes a voice to disk and adds it to the in-memory cache.
// The WAV file is written atomically (write .tmp, then rename).
// If transcript is non-empty, a .txt sidecar is also written atomically.
func (l *Library) Add(name string, wav []byte, transcript string) error {
	if name == "" {
		return fmt.Errorf("voice name cannot be empty")
	}

	// Write WAV file atomically
	wavPath := filepath.Join(l.dir, name+".wav")
	if err := atomicWrite(wavPath, wav); err != nil {
		return fmt.Errorf("writing voice WAV: %w", err)
	}

	// Write transcript sidecar if provided
	if transcript != "" {
		txtPath := filepath.Join(l.dir, name+".txt")
		if err := atomicWrite(txtPath, []byte(transcript)); err != nil {
			// Clean up the WAV we just wrote
			os.Remove(wavPath)
			return fmt.Errorf("writing voice transcript: %w", err)
		}
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	l.voices[name] = &Voice{
		Name:       name,
		AudioData:  wav,
		Transcript: transcript,
	}

	return nil
}

// Remove deletes a voice from disk and the in-memory cache.
// Removes both the .wav and optional .txt files.
func (l *Library) Remove(name string) error {
	l.mu.Lock()
	defer l.mu.Unlock()

	if _, ok := l.voices[name]; !ok {
		return fmt.Errorf("voice not found: %s", name)
	}

	wavPath := filepath.Join(l.dir, name+".wav")
	if err := os.Remove(wavPath); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("removing voice WAV: %w", err)
	}

	txtPath := filepath.Join(l.dir, name+".txt")
	// Ignore error for txt removal -- it may not exist
	os.Remove(txtPath)

	delete(l.voices, name)
	return nil
}

// loadAll reads all .wav files from the library directory.
// Must be called with l.mu held (or during construction).
func (l *Library) loadAll() error {
	entries, err := os.ReadDir(l.dir)
	if err != nil {
		return fmt.Errorf("reading voices directory: %w", err)
	}

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		if !strings.HasSuffix(strings.ToLower(entry.Name()), ".wav") {
			continue
		}

		name := strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name()))
		wavPath := filepath.Join(l.dir, entry.Name())

		audioData, err := os.ReadFile(wavPath)
		if err != nil {
			return fmt.Errorf("reading voice %s: %w", name, err)
		}

		// Look for optional transcript sidecar
		var transcript string
		txtPath := filepath.Join(l.dir, name+".txt")
		if txtData, err := os.ReadFile(txtPath); err == nil {
			transcript = string(txtData)
		}

		l.voices[name] = &Voice{
			Name:       name,
			AudioData:  audioData,
			Transcript: transcript,
		}
	}

	return nil
}

// atomicWrite writes data to a temporary file and renames it to the target path.
func atomicWrite(path string, data []byte) error {
	tmpPath := path + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0644); err != nil {
		return err
	}
	return os.Rename(tmpPath, path)
}
