package loreengine

import "sort"

// NormalizeEntity normalizes an entity by:
// - Converting nil slices to empty slices
// - Converting nil maps to empty maps
// - Trimming whitespace and removing empty strings from string slices
// - Deduplicating string slices (tags, taboos, truths, etc.)
// - Removing empty perspective overrides
// - Collapsing empty pointer sections (Timeline, Relations) to nil
// - Sorting all collections deterministically
//
// Normalization invariant: Optional pointer sections (timeline, relations) MUST be set to nil
// when they contain no semantically meaningful data, so YAML omitempty omits them.
// Does nothing if the entity pointer is nil.
func NormalizeEntity(e *Entity) {
	if e == nil {
		return
	}

	// Convert nil slices to empty slices
	if e.Facts == nil {
		e.Facts = []CanonicalFact{}
	}
	if e.Conflicts == nil {
		e.Conflicts = []ConflictingAccount{}
	}
	if e.Tags == nil {
		e.Tags = []string{}
	}

	// Convert nil map to empty map
	if e.Perspectives == nil {
		e.Perspectives = make(map[string]PerspectiveOverride)
	}

	// Normalize timeline
	if e.Timeline != nil {
		if e.Timeline.KeyEpochs == nil {
			e.Timeline.KeyEpochs = []TimelineItem{}
		}
	}

	// Normalize relations
	if e.Relations != nil {
		if e.Relations.Parents == nil {
			e.Relations.Parents = []string{}
		}
		if e.Relations.Children == nil {
			e.Relations.Children = []string{}
		}
		if e.Relations.Related == nil {
			e.Relations.Related = []RelationLink{}
		}

		// Trim and dedupe relation ID lists
		e.Relations.Parents = trimAndDedupeStringSlice(e.Relations.Parents)
		e.Relations.Children = trimAndDedupeStringSlice(e.Relations.Children)

		// Sort relation lists
		sort.Strings(e.Relations.Parents)
		sort.Strings(e.Relations.Children)
		sortRelationLinks(e.Relations.Related)
	}

	// Normalize perspective overrides
	for npcID, persp := range e.Perspectives {
		// Normalize nil slices
		if persp.Taboos == nil {
			persp.Taboos = []string{}
		}
		if persp.AllowedTruths == nil {
			persp.AllowedTruths = []string{}
		}
		if persp.ForbiddenTruths == nil {
			persp.ForbiddenTruths = []string{}
		}
		if persp.MemoryFragments == nil {
			persp.MemoryFragments = []string{}
		}

		// Trim and dedupe string slices
		persp.Taboos = trimAndDedupeStringSlice(persp.Taboos)
		persp.AllowedTruths = trimAndDedupeStringSlice(persp.AllowedTruths)
		persp.ForbiddenTruths = trimAndDedupeStringSlice(persp.ForbiddenTruths)
		persp.MemoryFragments = trimAndDedupeStringSlice(persp.MemoryFragments)

		// Sort slices
		sort.Strings(persp.Taboos)
		sort.Strings(persp.AllowedTruths)
		sort.Strings(persp.ForbiddenTruths)
		sort.Strings(persp.MemoryFragments)

		e.Perspectives[npcID] = persp
	}

	// Prune empty perspective overrides
	for npcID, persp := range e.Perspectives {
		if isPerspectiveEmpty(persp) {
			delete(e.Perspectives, npcID)
		}
	}

	// Trim and dedupe tags
	e.Tags = trimAndDedupeStringSlice(e.Tags)

	// Sort facts, conflicts, and tags
	sortFacts(e.Facts)
	sortConflicts(e.Conflicts)
	sort.Strings(e.Tags)

	// Collapse empty pointer sections to nil (AFTER sorting/pruning)
	// This ensures YAML omitempty works correctly
	if isTimelineEmpty(e.Timeline) {
		e.Timeline = nil
	}

	if isRelationsEmpty(e.Relations) {
		e.Relations = nil
	}

	// Collapse empty perspectives map to nil
	if len(e.Perspectives) == 0 {
		e.Perspectives = nil
	}
}
