// internal/registry/registry.go
package registry

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"gopkg.in/yaml.v3"
)

// Persona represents an NPC character with metadata and personality
type Persona struct {
	ID          string
	Name        string
	Voice       string
	VoiceSpeed  float64        // speech rate multiplier (0.5-2.0, default 1.0)
	VoicePitch  int            // semitone pitch shift (-6 to +6, default 0)
	Frontmatter map[string]any
	Body        string // markdown body
}

// Registry manages the collection of NPC personas
type Registry interface {
	Get(npcID string) (Persona, bool)
	List() []Persona
}

// MutableRegistry extends Registry with write operations
type MutableRegistry interface {
	Registry
	Add(persona Persona) error
	Update(npcID string, persona Persona) error
	Remove(npcID string) error
	Dir() string // Returns the data directory path
}

type fileRegistry struct {
	mu       sync.RWMutex
	personas map[string]Persona
	dir      string // directory path for NPC files
}

var (
	ErrNPCNotFound      = fmt.Errorf("npc not found")
	ErrNPCAlreadyExists = fmt.Errorf("npc already exists")
	ErrInvalidID        = fmt.Errorf("invalid npc id")
)

// NewFileRegistry creates a registry by loading markdown files from the specified directory
func NewFileRegistry(dir string) (MutableRegistry, error) {
	r := &fileRegistry{
		personas: make(map[string]Persona),
		dir:      dir,
	}

	if err := r.loadFromDir(dir); err != nil {
		return nil, err
	}

	return r, nil
}

// loadFromDir walks the directory and loads all .md files
func (r *fileRegistry) loadFromDir(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("failed to read directory %s: %w", dir, err)
	}

	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") {
			continue
		}

		path := filepath.Join(dir, entry.Name())
		persona, err := r.loadPersonaFile(path)
		if err != nil {
			return fmt.Errorf("failed to load persona from %s: %w", path, err)
		}

		r.personas[persona.ID] = persona
	}

	if len(r.personas) == 0 {
		return fmt.Errorf("no personas loaded from %s", dir)
	}

	return nil
}

// loadPersonaFile parses a markdown file with YAML frontmatter
func (r *fileRegistry) loadPersonaFile(path string) (Persona, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Persona{}, err
	}

	// Parse frontmatter and body
	parts := bytes.SplitN(data, []byte("---"), 3)
	if len(parts) < 3 {
		return Persona{}, fmt.Errorf("invalid markdown format: missing frontmatter delimiters")
	}

	// parts[0] is empty (before first ---), parts[1] is frontmatter, parts[2] is body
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

	name, _ := frontmatter["name"].(string)
	voice, _ := frontmatter["voice"].(string)

	voiceSpeed := 1.0
	if vs, ok := frontmatter["voice_speed"]; ok {
		switch v := vs.(type) {
		case float64:
			voiceSpeed = v
		case int:
			voiceSpeed = float64(v)
		}
	}

	voicePitch := 0
	if vp, ok := frontmatter["voice_pitch"]; ok {
		switch v := vp.(type) {
		case int:
			voicePitch = v
		case float64:
			voicePitch = int(v)
		}
	}

	return Persona{
		ID:          id,
		Name:        name,
		Voice:       voice,
		VoiceSpeed:  voiceSpeed,
		VoicePitch:  voicePitch,
		Frontmatter: frontmatter,
		Body:        body,
	}, nil
}

// Get retrieves a persona by ID
func (r *fileRegistry) Get(npcID string) (Persona, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	p, ok := r.personas[npcID]
	return p, ok
}

// List returns all loaded personas
func (r *fileRegistry) List() []Persona {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]Persona, 0, len(r.personas))
	for _, p := range r.personas {
		out = append(out, p)
	}
	return out
}

// Dir returns the directory path for NPC files
func (r *fileRegistry) Dir() string {
	return r.dir
}

// Add creates a new NPC persona with atomic file write
func (r *fileRegistry) Add(persona Persona) error {
	if err := validatePersonaID(persona.ID); err != nil {
		return err
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	// Check if already exists
	if _, exists := r.personas[persona.ID]; exists {
		return ErrNPCAlreadyExists
	}

	// Write file atomically
	if err := r.writePersonaFile(persona); err != nil {
		return fmt.Errorf("failed to write persona file: %w", err)
	}

	// Update in-memory map
	r.personas[persona.ID] = persona
	return nil
}

// Update modifies an existing NPC persona with atomic file write
func (r *fileRegistry) Update(npcID string, persona Persona) error {
	if err := validatePersonaID(npcID); err != nil {
		return err
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	// Check if exists
	if _, exists := r.personas[npcID]; !exists {
		return ErrNPCNotFound
	}

	// Ensure ID consistency (ID in persona must match npcID or be empty)
	if persona.ID != "" && persona.ID != npcID {
		return fmt.Errorf("persona ID mismatch: expected %q, got %q", npcID, persona.ID)
	}
	persona.ID = npcID

	// Write file atomically
	if err := r.writePersonaFile(persona); err != nil {
		return fmt.Errorf("failed to write persona file: %w", err)
	}

	// Update in-memory map
	r.personas[npcID] = persona
	return nil
}

// Remove deletes an NPC persona and its file
func (r *fileRegistry) Remove(npcID string) error {
	if err := validatePersonaID(npcID); err != nil {
		return err
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	// Check if exists
	if _, exists := r.personas[npcID]; !exists {
		return ErrNPCNotFound
	}

	// Remove file
	filePath := filepath.Join(r.dir, npcID+".md")
	if err := os.Remove(filePath); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("failed to remove persona file: %w", err)
	}

	// Update in-memory map
	delete(r.personas, npcID)
	return nil
}

// writePersonaFile writes a persona to disk using atomic rename
func (r *fileRegistry) writePersonaFile(persona Persona) error {
	// Build frontmatter map
	frontmatter := make(map[string]any)
	frontmatter["id"] = persona.ID
	if persona.Name != "" {
		frontmatter["name"] = persona.Name
	}
	if persona.Voice != "" {
		frontmatter["voice"] = persona.Voice
	}
	if persona.VoiceSpeed != 0 && persona.VoiceSpeed != 1.0 {
		frontmatter["voice_speed"] = persona.VoiceSpeed
	}
	if persona.VoicePitch != 0 {
		frontmatter["voice_pitch"] = persona.VoicePitch
	}
	// Merge any additional frontmatter fields
	for k, v := range persona.Frontmatter {
		if k != "id" && k != "name" && k != "voice" && k != "voice_speed" && k != "voice_pitch" {
			frontmatter[k] = v
		}
	}

	// Marshal frontmatter to YAML
	frontmatterBytes, err := yaml.Marshal(frontmatter)
	if err != nil {
		return fmt.Errorf("failed to marshal frontmatter: %w", err)
	}

	// Build file content
	var buf bytes.Buffer
	buf.WriteString("---\n")
	buf.Write(frontmatterBytes)
	buf.WriteString("---\n\n")
	buf.WriteString(persona.Body)
	if !strings.HasSuffix(persona.Body, "\n") {
		buf.WriteString("\n")
	}

	// Write to temp file first (atomic write pattern)
	targetPath := filepath.Join(r.dir, persona.ID+".md")
	tempPath := targetPath + ".tmp"

	if err := os.WriteFile(tempPath, buf.Bytes(), 0644); err != nil {
		return fmt.Errorf("failed to write temp file: %w", err)
	}

	// Atomic rename
	if err := os.Rename(tempPath, targetPath); err != nil {
		os.Remove(tempPath) // cleanup on failure
		return fmt.Errorf("failed to rename temp file: %w", err)
	}

	return nil
}

// validatePersonaID checks that an NPC ID is valid for use as a filename
func validatePersonaID(id string) error {
	if id == "" {
		return ErrInvalidID
	}
	// Prevent path traversal and invalid filenames
	if strings.ContainsAny(id, "/\\:*?\"<>|") {
		return fmt.Errorf("%w: contains invalid characters", ErrInvalidID)
	}
	if id == "." || id == ".." {
		return fmt.Errorf("%w: reserved name", ErrInvalidID)
	}
	return nil
}
