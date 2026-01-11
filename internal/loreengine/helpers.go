package loreengine

import (
	"sort"
	"strings"
)

// sortedMapKeys returns a sorted slice of keys from any map[string]V.
func sortedMapKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// sortedKeys returns a sorted slice of keys from a perspective override map.
// Wrapper for backward compatibility.
func sortedKeys(m map[string]PerspectiveOverride) []string {
	return sortedMapKeys(m)
}

// sortFacts sorts facts by id, then text for determinism.
func sortFacts(facts []CanonicalFact) {
	sort.Slice(facts, func(i, j int) bool {
		if facts[i].ID != facts[j].ID {
			return facts[i].ID < facts[j].ID
		}
		return facts[i].Text < facts[j].Text
	})
}

// sortConflicts sorts conflicts by source, then claim, then reliability.
func sortConflicts(conflicts []ConflictingAccount) {
	sort.Slice(conflicts, func(i, j int) bool {
		if conflicts[i].Source != conflicts[j].Source {
			return conflicts[i].Source < conflicts[j].Source
		}
		if conflicts[i].Claim != conflicts[j].Claim {
			return conflicts[i].Claim < conflicts[j].Claim
		}
		return conflicts[i].Reliability < conflicts[j].Reliability
	})
}

// sortRelationLinks sorts relation links by type, then id, then relation.
func sortRelationLinks(links []RelationLink) {
	sort.Slice(links, func(i, j int) bool {
		if links[i].Type != links[j].Type {
			return links[i].Type < links[j].Type
		}
		if links[i].ID != links[j].ID {
			return links[i].ID < links[j].ID
		}
		return links[i].Relation < links[j].Relation
	})
}

// sortValidationErrors sorts errors by Path ascending, then Code ascending.
func sortValidationErrors(errs []ValidationError) {
	sort.Slice(errs, func(i, j int) bool {
		if errs[i].Path != errs[j].Path {
			return errs[i].Path < errs[j].Path
		}
		return errs[i].Code < errs[j].Code
	})
}

// isPerspectiveEmpty returns true if the perspective override has no meaningful content.
func isPerspectiveEmpty(p PerspectiveOverride) bool {
	return p.KnowledgeLevel == "" &&
		p.EmotionalColoring == "" &&
		len(p.Taboos) == 0 &&
		len(p.AllowedTruths) == 0 &&
		len(p.ForbiddenTruths) == 0 &&
		len(p.MemoryFragments) == 0
}

// isTimelineEmpty returns true if the timeline section has no meaningful content.
func isTimelineEmpty(t *TimelineSection) bool {
	if t == nil {
		return true
	}
	return t.Created == "" &&
		t.FirstRecorded == "" &&
		len(t.KeyEpochs) == 0
}

// isRelationsEmpty returns true if the relations section has no meaningful content.
func isRelationsEmpty(r *RelationsSection) bool {
	if r == nil {
		return true
	}
	return len(r.Parents) == 0 &&
		len(r.Children) == 0 &&
		len(r.Related) == 0
}

// trimStringSlice removes empty strings and trims whitespace from all entries.
func trimStringSlice(s []string) []string {
	result := make([]string, 0, len(s))
	for _, v := range s {
		trimmed := strings.TrimSpace(v)
		if trimmed != "" {
			result = append(result, trimmed)
		}
	}
	return result
}

// dedupeStringSlice removes duplicate strings while preserving order.
func dedupeStringSlice(s []string) []string {
	seen := newStringSet()
	result := make([]string, 0, len(s))
	for _, v := range s {
		if seen.add(v) {
			result = append(result, v)
		}
	}
	return result
}

// trimAndDedupeStringSlice trims whitespace, removes empties, and deduplicates.
func trimAndDedupeStringSlice(s []string) []string {
	return dedupeStringSlice(trimStringSlice(s))
}
