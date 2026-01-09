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
	Frontmatter map[string]any
	Body        string // markdown body
}

// Registry manages the collection of NPC personas
type Registry interface {
	Get(npcID string) (Persona, bool)
	List() []Persona
}

type fileRegistry struct {
	mu       sync.RWMutex
	personas map[string]Persona
}

var ErrNPCNotFound = fmt.Errorf("npc not found")

// NewFileRegistry creates a registry by loading markdown files from the specified directory
func NewFileRegistry(dir string) (Registry, error) {
	r := &fileRegistry{
		personas: make(map[string]Persona),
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

	return Persona{
		ID:          id,
		Name:        name,
		Voice:       voice,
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
