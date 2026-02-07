package knowledge

import (
	"sort"
	"strings"
	"sync"
)

// Store holds loaded entities with indexes for fast lookup.
type Store struct {
	mu sync.RWMutex

	// Primary storage: graphEntityID -> Entity
	byGraphID map[string]*Entity

	// Secondary index: slug ID -> Entity
	bySlugID map[string]*Entity

	// Name index: lowercase name/alias -> Entity (for mention matching)
	byName map[string]*Entity

	// All facts indexed by graph claim ID
	factsByClaimID map[string]*Fact

	// Config
	config StoreConfig
}

// NewStore creates an empty knowledge store.
func NewStore(cfg StoreConfig) *Store {
	return &Store{
		byGraphID:      make(map[string]*Entity),
		bySlugID:       make(map[string]*Entity),
		byName:         make(map[string]*Entity),
		factsByClaimID: make(map[string]*Fact),
		config:         cfg,
	}
}

// Add adds an entity to the store and indexes it.
func (s *Store) Add(e *Entity) {
	s.mu.Lock()
	defer s.mu.Unlock()

	// Primary index
	s.byGraphID[e.GraphEntityID] = e

	// Slug index (skip empty IDs)
	if e.ID != "" {
		s.bySlugID[e.ID] = e
	}

	// Name indexes (lowercase for case-insensitive matching)
	// Skip empty names/IDs to prevent matching everything via strings.Contains("", query)
	if name := strings.ToLower(e.Name); name != "" {
		s.byName[name] = e
	}
	if id := strings.ToLower(e.ID); id != "" {
		s.byName[id] = e
	}

	// Index facts and set backrefs
	for i := range e.CanonicalFacts {
		fact := &e.CanonicalFacts[i]
		fact.EntityID = e.ID
		s.factsByClaimID[fact.GraphClaimID] = fact
	}
}

// GetByGraphID retrieves an entity by its stable graph ID.
func (s *Store) GetByGraphID(graphID string) (*Entity, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	e, ok := s.byGraphID[graphID]
	return e, ok
}

// GetBySlug retrieves an entity by its human-readable slug ID.
func (s *Store) GetBySlug(slug string) (*Entity, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	e, ok := s.bySlugID[slug]
	return e, ok
}

// GetByName retrieves an entity by name (case-insensitive).
func (s *Store) GetByName(name string) (*Entity, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	e, ok := s.byName[strings.ToLower(name)]
	return e, ok
}

// GetFact retrieves a fact by its graph claim ID.
func (s *Store) GetFact(graphClaimID string) (*Fact, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	f, ok := s.factsByClaimID[graphClaimID]
	return f, ok
}

// All returns all entities in the store, sorted by GraphEntityID for determinism.
func (s *Store) All() []*Entity {
	s.mu.RLock()
	defer s.mu.RUnlock()

	entities := make([]*Entity, 0, len(s.byGraphID))
	for _, e := range s.byGraphID {
		entities = append(entities, e)
	}

	// Sort by GraphEntityID for deterministic iteration
	sort.Slice(entities, func(i, j int) bool {
		return entities[i].GraphEntityID < entities[j].GraphEntityID
	})

	return entities
}

// Count returns the number of entities in the store.
func (s *Store) Count() int {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return len(s.byGraphID)
}

// FactCount returns the total number of facts across all entities.
func (s *Store) FactCount() int {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return len(s.factsByClaimID)
}

// Config returns the store configuration.
func (s *Store) Config() StoreConfig {
	return s.config
}

// Search finds entities matching a query string (v0.1: substring match on name).
// Results are sorted by GraphEntityID for determinism.
func (s *Store) Search(query string) []*Entity {
	s.mu.RLock()
	defer s.mu.RUnlock()

	query = strings.ToLower(query)
	var results []*Entity

	seen := make(map[string]bool)
	for name, entity := range s.byName {
		if seen[entity.GraphEntityID] {
			continue
		}
		if strings.Contains(name, query) {
			results = append(results, entity)
			seen[entity.GraphEntityID] = true
		}
	}

	// Sort by GraphEntityID for deterministic results
	sort.Slice(results, func(i, j int) bool {
		return results[i].GraphEntityID < results[j].GraphEntityID
	})

	return results
}
