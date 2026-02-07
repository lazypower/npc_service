// internal/registry/watcher.go
package registry

import (
	"bytes"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
	"gopkg.in/yaml.v3"
)

// WatchableRegistry extends MutableRegistry with file watching capabilities
type WatchableRegistry interface {
	MutableRegistry
	StartWatching() error
	StopWatching()
}

// ReloadCallback is called after a successful reload with the count of loaded NPCs
type ReloadCallback func(count int)

// ErrorCallback is called when a reload fails
type ErrorCallback func(err error)

// WatcherConfig configures the file watcher behavior
type WatcherConfig struct {
	// DebounceMs is the debounce delay to coalesce rapid file changes (default: 100ms)
	DebounceMs int

	// OnReload is called after successful reloads (optional)
	OnReload ReloadCallback

	// OnError is called when reload fails (optional)
	OnError ErrorCallback
}

// DefaultWatcherConfig returns sensible defaults
func DefaultWatcherConfig() WatcherConfig {
	return WatcherConfig{
		DebounceMs: 100,
	}
}

type watchedRegistry struct {
	mu       sync.RWMutex
	personas map[string]Persona
	dir      string

	// Watcher state
	watcherMu     sync.Mutex
	watcher       *fsnotify.Watcher
	stopCh        chan struct{}
	stoppedCh     chan struct{} // signals watchLoop has exited
	config        WatcherConfig
	debounceTimer *time.Timer
	debounceMu    sync.Mutex
}

// NewWatchedRegistry creates a registry that watches for file changes
func NewWatchedRegistry(dir string, config WatcherConfig) (WatchableRegistry, error) {
	if config.DebounceMs <= 0 {
		config.DebounceMs = 100
	}

	r := &watchedRegistry{
		personas: make(map[string]Persona),
		dir:      dir,
		config:   config,
	}

	// Initial load
	if err := r.reindex(); err != nil {
		return nil, fmt.Errorf("initial load failed: %w", err)
	}

	return r, nil
}

// StartWatching begins monitoring the directory for changes
func (r *watchedRegistry) StartWatching() error {
	r.watcherMu.Lock()
	defer r.watcherMu.Unlock()

	if r.watcher != nil {
		return fmt.Errorf("already watching")
	}

	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		return fmt.Errorf("failed to create watcher: %w", err)
	}

	if err := watcher.Add(r.dir); err != nil {
		watcher.Close()
		return fmt.Errorf("failed to watch directory %s: %w", r.dir, err)
	}

	r.watcher = watcher
	r.stopCh = make(chan struct{})
	r.stoppedCh = make(chan struct{})

	go r.watchLoop()

	log.Printf("[registry] Watching directory: %s", r.dir)
	return nil
}

// StopWatching stops the file watcher
func (r *watchedRegistry) StopWatching() {
	r.watcherMu.Lock()
	if r.watcher == nil {
		r.watcherMu.Unlock()
		return
	}

	// Signal the watchLoop to stop
	close(r.stopCh)

	// Cancel any pending debounce timer
	r.debounceMu.Lock()
	if r.debounceTimer != nil {
		r.debounceTimer.Stop()
		r.debounceTimer = nil
	}
	r.debounceMu.Unlock()

	// Close watcher (this will cause channel reads to fail)
	r.watcher.Close()
	r.watcher = nil
	r.watcherMu.Unlock()

	// Wait for watchLoop to exit
	<-r.stoppedCh

	log.Printf("[registry] Stopped watching directory: %s", r.dir)
}

// watchLoop handles fsnotify events
func (r *watchedRegistry) watchLoop() {
	defer close(r.stoppedCh)

	// Capture watcher reference at start - it won't change during our lifetime
	r.watcherMu.Lock()
	watcher := r.watcher
	r.watcherMu.Unlock()

	if watcher == nil {
		return
	}

	for {
		select {
		case <-r.stopCh:
			return

		case event, ok := <-watcher.Events:
			if !ok {
				return
			}

			// Only care about .md files (ignore .tmp, etc.)
			if !strings.HasSuffix(event.Name, ".md") {
				continue
			}

			// Ignore if it's a temp file from atomic writes
			if strings.HasSuffix(event.Name, ".md.tmp") {
				continue
			}

			// Handle relevant events
			if event.Op&(fsnotify.Write|fsnotify.Create|fsnotify.Remove|fsnotify.Rename) != 0 {
				r.scheduleReindex()
			}

		case err, ok := <-watcher.Errors:
			if !ok {
				return
			}
			log.Printf("[registry] Watcher error: %v", err)
			if r.config.OnError != nil {
				r.config.OnError(err)
			}
		}
	}
}


// scheduleReindex debounces rapid file changes
func (r *watchedRegistry) scheduleReindex() {
	r.debounceMu.Lock()
	defer r.debounceMu.Unlock()

	// Cancel existing timer
	if r.debounceTimer != nil {
		r.debounceTimer.Stop()
	}

	// Schedule new reindex
	r.debounceTimer = time.AfterFunc(time.Duration(r.config.DebounceMs)*time.Millisecond, func() {
		r.debounceMu.Lock()
		r.debounceTimer = nil
		r.debounceMu.Unlock()

		if err := r.reindex(); err != nil {
			log.Printf("[registry] Reindex failed (keeping old registry): %v", err)
			if r.config.OnError != nil {
				r.config.OnError(err)
			}
		}
	})
}

// reindex performs atomic reindexing: build new, validate all, swap if successful
func (r *watchedRegistry) reindex() error {
	// Build new registry in temporary map
	newPersonas, err := r.loadAllPersonas()
	if err != nil {
		return err // Keep old registry
	}

	// Atomic swap
	r.mu.Lock()
	oldCount := len(r.personas)
	r.personas = newPersonas
	newCount := len(r.personas)
	r.mu.Unlock()

	log.Printf("[registry] Reindexed: %d NPCs loaded (was %d)", newCount, oldCount)

	if r.config.OnReload != nil {
		r.config.OnReload(newCount)
	}

	return nil
}

// loadAllPersonas loads all persona files into a new map
// Returns error if ANY file fails to load (all-or-nothing)
func (r *watchedRegistry) loadAllPersonas() (map[string]Persona, error) {
	entries, err := os.ReadDir(r.dir)
	if err != nil {
		return nil, fmt.Errorf("failed to read directory %s: %w", r.dir, err)
	}

	newPersonas := make(map[string]Persona)
	var loadErrors []string

	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") {
			continue
		}

		// Skip temp files
		if strings.HasSuffix(entry.Name(), ".md.tmp") {
			continue
		}

		path := filepath.Join(r.dir, entry.Name())
		persona, err := loadPersonaFromFile(path)
		if err != nil {
			loadErrors = append(loadErrors, fmt.Sprintf("%s: %v", entry.Name(), err))
			continue
		}

		// Check for duplicate IDs
		if existing, exists := newPersonas[persona.ID]; exists {
			loadErrors = append(loadErrors, fmt.Sprintf(
				"%s: duplicate ID %q (already defined in another file as %q)",
				entry.Name(), persona.ID, existing.Name))
			continue
		}

		newPersonas[persona.ID] = persona
	}

	// If any errors, reject the entire reload
	if len(loadErrors) > 0 {
		return nil, fmt.Errorf("validation failed for %d file(s):\n  - %s",
			len(loadErrors), strings.Join(loadErrors, "\n  - "))
	}

	// Must have at least one NPC
	if len(newPersonas) == 0 {
		return nil, fmt.Errorf("no valid NPC files found in %s", r.dir)
	}

	return newPersonas, nil
}

// loadPersonaFromFile is a standalone loader (doesn't require registry instance)
func loadPersonaFromFile(path string) (Persona, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Persona{}, err
	}

	// Parse frontmatter and body
	parts := bytes.SplitN(data, []byte("---"), 3)
	if len(parts) < 3 {
		return Persona{}, fmt.Errorf("invalid markdown format: missing frontmatter delimiters")
	}

	frontmatterBytes := parts[1]
	body := strings.TrimSpace(string(parts[2]))

	var frontmatter map[string]any
	if err := yaml.Unmarshal(frontmatterBytes, &frontmatter); err != nil {
		return Persona{}, fmt.Errorf("failed to parse frontmatter: %w", err)
	}

	// Extract required fields
	id, ok := frontmatter["id"].(string)
	if !ok || id == "" {
		return Persona{}, fmt.Errorf("missing or invalid 'id' in frontmatter")
	}

	// Validate ID for filesystem safety
	if err := validatePersonaID(id); err != nil {
		return Persona{}, fmt.Errorf("invalid ID: %w", err)
	}

	name, _ := frontmatter["name"].(string)
	voice, _ := frontmatter["voice"].(string)

	return Persona{
		ID:          id,
		Name:        name,
		Voice:       voice,
		Frontmatter: frontmatter,
		Body:        body,
	}, nil
}

// Registry interface implementation

func (r *watchedRegistry) Get(npcID string) (Persona, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	p, ok := r.personas[npcID]
	return p, ok
}

func (r *watchedRegistry) List() []Persona {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]Persona, 0, len(r.personas))
	for _, p := range r.personas {
		out = append(out, p)
	}
	return out
}

func (r *watchedRegistry) Dir() string {
	return r.dir
}

// MutableRegistry implementation - these also trigger file writes

func (r *watchedRegistry) Add(persona Persona) error {
	if err := validatePersonaID(persona.ID); err != nil {
		return err
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	if _, exists := r.personas[persona.ID]; exists {
		return ErrNPCAlreadyExists
	}

	if err := writePersonaToFile(r.dir, persona); err != nil {
		return fmt.Errorf("failed to write persona file: %w", err)
	}

	r.personas[persona.ID] = persona
	return nil
}

func (r *watchedRegistry) Update(npcID string, persona Persona) error {
	if err := validatePersonaID(npcID); err != nil {
		return err
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	if _, exists := r.personas[npcID]; !exists {
		return ErrNPCNotFound
	}

	if persona.ID != "" && persona.ID != npcID {
		return fmt.Errorf("persona ID mismatch: expected %q, got %q", npcID, persona.ID)
	}
	persona.ID = npcID

	if err := writePersonaToFile(r.dir, persona); err != nil {
		return fmt.Errorf("failed to write persona file: %w", err)
	}

	r.personas[npcID] = persona
	return nil
}

func (r *watchedRegistry) Remove(npcID string) error {
	if err := validatePersonaID(npcID); err != nil {
		return err
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	if _, exists := r.personas[npcID]; !exists {
		return ErrNPCNotFound
	}

	filePath := filepath.Join(r.dir, npcID+".md")
	if err := os.Remove(filePath); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("failed to remove persona file: %w", err)
	}

	delete(r.personas, npcID)
	return nil
}

// writePersonaToFile writes a persona atomically (shared helper)
func writePersonaToFile(dir string, persona Persona) error {
	frontmatter := make(map[string]any)
	frontmatter["id"] = persona.ID
	if persona.Name != "" {
		frontmatter["name"] = persona.Name
	}
	if persona.Voice != "" {
		frontmatter["voice"] = persona.Voice
	}
	for k, v := range persona.Frontmatter {
		if k != "id" && k != "name" && k != "voice" {
			frontmatter[k] = v
		}
	}

	frontmatterBytes, err := yaml.Marshal(frontmatter)
	if err != nil {
		return fmt.Errorf("failed to marshal frontmatter: %w", err)
	}

	var buf bytes.Buffer
	buf.WriteString("---\n")
	buf.Write(frontmatterBytes)
	buf.WriteString("---\n\n")
	buf.WriteString(persona.Body)
	if !strings.HasSuffix(persona.Body, "\n") {
		buf.WriteString("\n")
	}

	targetPath := filepath.Join(dir, persona.ID+".md")
	tempPath := targetPath + ".tmp"

	if err := os.WriteFile(tempPath, buf.Bytes(), 0644); err != nil {
		return fmt.Errorf("failed to write temp file: %w", err)
	}

	if err := os.Rename(tempPath, targetPath); err != nil {
		os.Remove(tempPath)
		return fmt.Errorf("failed to rename temp file: %w", err)
	}

	return nil
}
