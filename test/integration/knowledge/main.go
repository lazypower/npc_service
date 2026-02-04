// Knowledge Graph Behavior Harness
//
// A qualitative evaluation tool for testing knowledge lookup behavior.
// Run scenarios, observe results, make judgment calls.
//
// Usage:
//
//	go run ./test/integration/knowledge
//	go run ./test/integration/knowledge --scenario beshat_identity
//	go run ./test/integration/knowledge --queries custom.yaml
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"npc_service/internal/knowledge"

	"gopkg.in/yaml.v3"
)

// Scenario represents a single evaluation scenario.
type Scenario struct {
	Name          string   `yaml:"name"`
	Context       string   `yaml:"context"`
	Query         string   `yaml:"query"`
	ExpectedNotes []string `yaml:"expected_notes"`
}

// ScenariosFile represents the queries.yaml structure.
type ScenariosFile struct {
	Scenarios []Scenario `yaml:"scenarios"`
}

func main() {
	// Flags
	queriesPath := flag.String("queries", "", "Path to scenarios YAML (default: queries.yaml in same dir)")
	dataPath := flag.String("data", "", "Path to entities directory (default: data/entities in same dir)")
	scenarioName := flag.String("scenario", "", "Run only this scenario (by name)")
	maxFacts := flag.Int("max-facts", 8, "Maximum facts to display per scenario")
	flag.Parse()

	// Resolve paths relative to this file's directory
	baseDir := findBaseDir()

	if *queriesPath == "" {
		*queriesPath = filepath.Join(baseDir, "queries.yaml")
	}
	if *dataPath == "" {
		*dataPath = filepath.Join(baseDir, "data", "entities")
	}

	// Load scenarios
	scenarios, err := loadScenarios(*queriesPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error loading scenarios: %v\n", err)
		os.Exit(1)
	}

	// Load knowledge store
	store, err := loadStore(*dataPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error loading knowledge store: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Loaded %d entities with %d facts\n", store.Count(), store.FactCount())
	fmt.Println(strings.Repeat("═", 60))
	fmt.Println()

	// Run scenarios
	ran := 0
	for _, s := range scenarios {
		if *scenarioName != "" && s.Name != *scenarioName {
			continue
		}
		runScenario(store, s, *maxFacts)
		ran++
	}

	if ran == 0 && *scenarioName != "" {
		fmt.Fprintf(os.Stderr, "No scenario found with name: %s\n", *scenarioName)
		os.Exit(1)
	}

	fmt.Printf("\nRan %d scenario(s)\n", ran)
}

func findBaseDir() string {
	// Try to find the test/integration/knowledge directory
	candidates := []string{
		"test/integration/knowledge",
		".",
	}

	for _, c := range candidates {
		if _, err := os.Stat(filepath.Join(c, "queries.yaml")); err == nil {
			return c
		}
	}

	return "."
}

func loadScenarios(path string) ([]Scenario, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read scenarios file %s: %w", path, err)
	}

	var sf ScenariosFile
	if err := yaml.Unmarshal(data, &sf); err != nil {
		return nil, fmt.Errorf("parse scenarios %s: %w", path, err)
	}

	return sf.Scenarios, nil
}

func loadStore(entitiesDir string) (*knowledge.Store, error) {
	// Check directory exists
	info, err := os.Stat(entitiesDir)
	if err != nil {
		return nil, fmt.Errorf("entities directory not found: %s\n\nRun: lorectl export loreengine --output %s", entitiesDir, entitiesDir)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("not a directory: %s", entitiesDir)
	}

	// Create store
	cfg := knowledge.DefaultStoreConfig()
	cfg.EntitiesDir = entitiesDir
	store := knowledge.NewStore(cfg)

	// Load entities
	entries, err := os.ReadDir(entitiesDir)
	if err != nil {
		return nil, fmt.Errorf("read entities directory: %w", err)
	}

	loaded := 0
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".yaml") {
			continue
		}
		// Skip index file
		if entry.Name() == "_index.yaml" || entry.Name() == "_index.yml" {
			continue
		}

		path := filepath.Join(entitiesDir, entry.Name())
		entity, err := loadEntity(path)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Warning: failed to load %s: %v\n", entry.Name(), err)
			continue
		}

		store.Add(entity)
		loaded++
	}

	if loaded == 0 {
		return nil, fmt.Errorf("no entities loaded from %s", entitiesDir)
	}

	return store, nil
}

func loadEntity(path string) (*knowledge.Entity, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}

	var entity knowledge.Entity
	if err := yaml.Unmarshal(data, &entity); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}

	return &entity, nil
}

func runScenario(store *knowledge.Store, s Scenario, maxFacts int) {
	fmt.Printf("=== %s ===\n", s.Name)
	fmt.Printf("Context: %s\n", s.Context)
	fmt.Printf("Query: %q\n", s.Query)
	fmt.Println()

	// Run search
	entities := store.Search(s.Query)

	// Also try mention extraction (simulates conversation context)
	mentions := store.ExtractMentionsFromString(s.Query)
	mentionedEntities := store.GetEntitiesForMentions(mentions)

	// Merge results (search first, then mentions not already included)
	seen := make(map[string]bool)
	var allEntities []*knowledge.Entity
	for _, e := range entities {
		allEntities = append(allEntities, e)
		seen[e.GraphEntityID] = true
	}
	for _, e := range mentionedEntities {
		if !seen[e.GraphEntityID] {
			allEntities = append(allEntities, e)
			seen[e.GraphEntityID] = true
		}
	}

	// Display entities
	if len(allEntities) == 0 {
		fmt.Println("Entities: (none found)")
	} else {
		fmt.Printf("Entities (%d):\n", len(allEntities))
		for i, e := range allEntities {
			summary := e.Summary.OneLiner
			if len(summary) > 60 {
				summary = summary[:57] + "..."
			}
			fmt.Printf("  %d. %s (%s) - %q\n", i+1, e.Name, e.Category, summary)
		}
	}
	fmt.Println()

	// Collect and display facts
	var allFacts []factWithSource
	for _, e := range allEntities {
		for _, f := range e.CanonicalFacts {
			allFacts = append(allFacts, factWithSource{
				Fact:       f,
				EntityName: e.Name,
			})
		}
	}

	if len(allFacts) == 0 {
		fmt.Println("Facts: (none)")
	} else {
		displayed := min(len(allFacts), maxFacts)
		fmt.Printf("Facts (showing %d of %d):\n", displayed, len(allFacts))
		for i := 0; i < displayed; i++ {
			f := allFacts[i]
			text := f.Text
			if len(text) > 70 {
				text = text[:67] + "..."
			}
			fmt.Printf("  • [%s] %s\n", f.EntityName, text)
		}
	}
	fmt.Println()

	// Display expected notes as evaluation checklist
	if len(s.ExpectedNotes) > 0 {
		fmt.Println("Evaluate:")
		for _, note := range s.ExpectedNotes {
			fmt.Printf("  ○ %s\n", note)
		}
	}

	fmt.Println(strings.Repeat("─", 60))
	fmt.Println()
}

type factWithSource struct {
	knowledge.Fact
	EntityName string
}
