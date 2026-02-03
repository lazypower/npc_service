package knowledge

import (
	"sort"
	"strings"
)

// Mention represents a detected entity mention in text.
type Mention struct {
	EntityID   string
	EntityName string
	Text       string // The actual text that matched
	Position   int    // Character position in source text
}

// ExtractMentions finds entity mentions in text (v0.1: naive substring matching).
//
// This is a simple implementation that checks if any entity name appears in the text.
// Future versions can use more sophisticated NER or embedding-based matching.
// Names are checked in sorted order for deterministic results.
func (s *Store) ExtractMentions(texts []string) []Mention {
	s.mu.RLock()
	defer s.mu.RUnlock()

	// Combine all texts for searching
	combined := strings.ToLower(strings.Join(texts, " "))

	var mentions []Mention
	seen := make(map[string]bool)

	// Get sorted names for deterministic iteration
	names := make([]string, 0, len(s.byName))
	for name := range s.byName {
		names = append(names, name)
	}
	sort.Strings(names)

	// Check each indexed name in sorted order
	for _, name := range names {
		entity := s.byName[name]
		if seen[entity.GraphEntityID] {
			continue
		}

		// Simple substring match (case-insensitive)
		if strings.Contains(combined, name) {
			mentions = append(mentions, Mention{
				EntityID:   entity.ID,
				EntityName: entity.Name,
				Text:       name,
				Position:   strings.Index(combined, name),
			})
			seen[entity.GraphEntityID] = true
		}
	}

	return mentions
}

// ExtractMentionsFromString extracts mentions from a single string.
func (s *Store) ExtractMentionsFromString(text string) []Mention {
	return s.ExtractMentions([]string{text})
}

// GetEntitiesForMentions resolves mentions to full entities.
func (s *Store) GetEntitiesForMentions(mentions []Mention) []*Entity {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var entities []*Entity
	seen := make(map[string]bool)

	for _, m := range mentions {
		if seen[m.EntityID] {
			continue
		}
		if e, ok := s.bySlugID[m.EntityID]; ok {
			entities = append(entities, e)
			seen[m.EntityID] = true
		}
	}

	return entities
}
