package knowledge

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// LoadFromDir loads all entity YAML files from a directory.
func LoadFromDir(dir string, cfg StoreConfig) (*Store, error) {
	cfg.EntitiesDir = dir
	store := NewStore(cfg)

	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			log.Printf("Knowledge dir %s does not exist, starting with empty store", dir)
			return store, nil
		}
		return nil, fmt.Errorf("read dir: %w", err)
	}

	var loaded, skipped int
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}

		name := entry.Name()
		// Skip non-YAML files and index file
		if !strings.HasSuffix(name, ".yaml") && !strings.HasSuffix(name, ".yml") {
			continue
		}
		if name == "_index.yaml" || name == "_index.yml" {
			continue
		}

		path := filepath.Join(dir, name)
		entity, err := LoadEntity(path)
		if err != nil {
			log.Printf("Warning: skipping %s: %v", path, err)
			skipped++
			continue
		}

		store.Add(entity)
		loaded++
	}

	log.Printf("Knowledge store loaded: %d entities, %d facts (skipped %d files)",
		loaded, store.FactCount(), skipped)

	return store, nil
}

// LoadEntity loads a single entity from a YAML file.
func LoadEntity(path string) (*Entity, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read file: %w", err)
	}

	var entity Entity
	if err := yaml.Unmarshal(data, &entity); err != nil {
		return nil, fmt.Errorf("unmarshal: %w", err)
	}

	if err := ValidateEntity(&entity); err != nil {
		return nil, fmt.Errorf("validate: %w", err)
	}

	return &entity, nil
}

// ValidateEntity checks that a loaded entity has required schema fields.
// Empty entities (no facts) are skipped - they should be pruned upstream.
func ValidateEntity(e *Entity) error {
	if e.ID == "" {
		return fmt.Errorf("missing id")
	}
	if e.GraphEntityID == "" {
		return fmt.Errorf("missing _graph_entity_id")
	}
	if e.Name == "" {
		// Fallback to ID if name is missing
		e.Name = e.ID
	}
	if e.Category == "" {
		return fmt.Errorf("missing category")
	}
	// Entity with no facts is skipped (not an error - should be filtered upstream)
	if len(e.CanonicalFacts) == 0 {
		return fmt.Errorf("skipping: no facts")
	}
	return nil
}

// LoadFromDirWithDefaults loads entities using default configuration.
func LoadFromDirWithDefaults(dir string) (*Store, error) {
	cfg := DefaultStoreConfig()
	return LoadFromDir(dir, cfg)
}
