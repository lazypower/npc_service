package loreengine

import (
	"reflect"
	"testing"
)

func TestNormalizeNilCollections(t *testing.T) {
	entity := Entity{
		ID:       "test",
		Name:     "Test",
		World:    "world",
		Domain:   "domain",
		Category: "category",
		Summary: SummarySection{
			OneLiner:  "test",
			Paragraph: "test",
		},
		Facts:        nil,
		Conflicts:    nil,
		Tags:         nil,
		Perspectives: nil,
	}

	NormalizeEntity(&entity)

	if entity.Facts == nil {
		t.Error("expected Facts to be empty slice, got nil")
	}

	if entity.Conflicts == nil {
		t.Error("expected Conflicts to be empty slice, got nil")
	}

	if entity.Tags == nil {
		t.Error("expected Tags to be empty slice, got nil")
	}

	// Perspectives becomes nil after normalization if empty (for omitempty)
	if entity.Perspectives != nil {
		t.Error("expected Perspectives to be nil after normalization of empty map, got non-nil")
	}
}

func TestNormalizeSortsDeterministically(t *testing.T) {
	entity := validEntity()

	// Add facts in random order
	entity.Facts = []CanonicalFact{
		{ID: "fact-z", Text: "Z fact"},
		{ID: "fact-a", Text: "A fact"},
		{ID: "fact-m", Text: "M fact"},
	}

	// Add conflicts in random order
	entity.Conflicts = []ConflictingAccount{
		{Source: "Source Z", Claim: "Claim Z", Reliability: ReliabilityLow},
		{Source: "Source A", Claim: "Claim A", Reliability: ReliabilityHigh},
	}

	// Add tags in random order
	entity.Tags = []string{"tag-z", "tag-a", "tag-m"}

	NormalizeEntity(&entity)

	// Check facts are sorted
	if entity.Facts[0].ID != "fact-a" || entity.Facts[1].ID != "fact-m" || entity.Facts[2].ID != "fact-z" {
		t.Errorf("facts not sorted correctly: %+v", entity.Facts)
	}

	// Check conflicts are sorted
	if entity.Conflicts[0].Source != "Source A" || entity.Conflicts[1].Source != "Source Z" {
		t.Errorf("conflicts not sorted correctly: %+v", entity.Conflicts)
	}

	// Check tags are sorted
	if entity.Tags[0] != "tag-a" || entity.Tags[1] != "tag-m" || entity.Tags[2] != "tag-z" {
		t.Errorf("tags not sorted correctly: %+v", entity.Tags)
	}
}

func TestNormalizePrunesEmptyPerspectiveOverrides(t *testing.T) {
	entity := validEntity()
	entity.Perspectives = map[string]PerspectiveOverride{
		"npc-with-data": {
			KnowledgeLevel: KnowledgeFull,
		},
		"npc-empty": {
			KnowledgeLevel: "",
		},
	}

	NormalizeEntity(&entity)

	if _, exists := entity.Perspectives["npc-empty"]; exists {
		t.Error("expected empty perspective to be pruned")
	}

	if _, exists := entity.Perspectives["npc-with-data"]; !exists {
		t.Error("expected non-empty perspective to remain")
	}
}

func TestNormalizeLeavesMeaningfulOverrideIntact(t *testing.T) {
	entity := validEntity()
	entity.Perspectives = map[string]PerspectiveOverride{
		"npc-one": {
			KnowledgeLevel:    KnowledgeFull,
			EmotionalColoring: "curious",
			Taboos:            []string{"topic-a"},
		},
	}

	NormalizeEntity(&entity)

	if len(entity.Perspectives) != 1 {
		t.Errorf("expected 1 perspective, got %d", len(entity.Perspectives))
	}

	persp := entity.Perspectives["npc-one"]
	if persp.KnowledgeLevel != KnowledgeFull {
		t.Errorf("expected KnowledgeFull, got %s", persp.KnowledgeLevel)
	}

	if persp.EmotionalColoring != "curious" {
		t.Errorf("expected 'curious', got %s", persp.EmotionalColoring)
	}

	if len(persp.Taboos) != 1 || persp.Taboos[0] != "topic-a" {
		t.Errorf("expected taboos to be preserved, got %+v", persp.Taboos)
	}
}

func TestNormalizeCollapsesEmptyTimeline(t *testing.T) {
	tests := []struct {
		name     string
		timeline *TimelineSection
		wantNil  bool
	}{
		{
			name:     "nil timeline stays nil",
			timeline: nil,
			wantNil:  true,
		},
		{
			name: "empty timeline collapses to nil",
			timeline: &TimelineSection{
				Created:       "",
				FirstRecorded: "",
				KeyEpochs:     []TimelineItem{},
			},
			wantNil: true,
		},
		{
			name: "timeline with created preserved",
			timeline: &TimelineSection{
				Created:   "First Age",
				KeyEpochs: []TimelineItem{},
			},
			wantNil: false,
		},
		{
			name: "timeline with epochs preserved",
			timeline: &TimelineSection{
				KeyEpochs: []TimelineItem{
					{Epoch: "epoch-one", Description: "First epoch"},
				},
			},
			wantNil: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			entity := validEntity()
			entity.Timeline = tt.timeline

			NormalizeEntity(&entity)

			if tt.wantNil && entity.Timeline != nil {
				t.Errorf("expected timeline to be nil, got %+v", entity.Timeline)
			}

			if !tt.wantNil && entity.Timeline == nil {
				t.Error("expected timeline to be preserved, got nil")
			}
		})
	}
}

func TestNormalizeCollapsesEmptyRelations(t *testing.T) {
	tests := []struct {
		name      string
		relations *RelationsSection
		wantNil   bool
	}{
		{
			name:      "nil relations stays nil",
			relations: nil,
			wantNil:   true,
		},
		{
			name: "empty relations collapses to nil",
			relations: &RelationsSection{
				Parents:  []string{},
				Children: []string{},
				Related:  []RelationLink{},
			},
			wantNil: true,
		},
		{
			name: "relations with parents preserved",
			relations: &RelationsSection{
				Parents: []string{"parent-entity"},
			},
			wantNil: false,
		},
		{
			name: "relations with children preserved",
			relations: &RelationsSection{
				Children: []string{"child-entity"},
			},
			wantNil: false,
		},
		{
			name: "relations with related preserved",
			relations: &RelationsSection{
				Related: []RelationLink{
					{Type: "location", ID: "entity-id", Relation: "contains"},
				},
			},
			wantNil: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			entity := validEntity()
			entity.Relations = tt.relations

			NormalizeEntity(&entity)

			if tt.wantNil && entity.Relations != nil {
				t.Errorf("expected relations to be nil, got %+v", entity.Relations)
			}

			if !tt.wantNil && entity.Relations == nil {
				t.Error("expected relations to be preserved, got nil")
			}
		})
	}
}

func TestNormalizeCollapsesEmptyPerspectivesMap(t *testing.T) {
	entity := validEntity()
	entity.Perspectives = map[string]PerspectiveOverride{}

	NormalizeEntity(&entity)

	if entity.Perspectives != nil {
		t.Errorf("expected empty perspectives map to be nil, got %+v", entity.Perspectives)
	}
}

func TestNormalizeSortsRelationLists(t *testing.T) {
	entity := validEntity()
	entity.Relations = &RelationsSection{
		Parents:  []string{"parent-z", "parent-a", "parent-m"},
		Children: []string{"child-z", "child-a"},
		Related: []RelationLink{
			{Type: "z-type", ID: "z-id", Relation: "z-rel"},
			{Type: "a-type", ID: "a-id", Relation: "a-rel"},
			{Type: "a-type", ID: "z-id", Relation: "a-rel"},
		},
	}

	NormalizeEntity(&entity)

	// Check parents sorted
	expectedParents := []string{"parent-a", "parent-m", "parent-z"}
	if !reflect.DeepEqual(entity.Relations.Parents, expectedParents) {
		t.Errorf("parents not sorted correctly: got %+v, want %+v", entity.Relations.Parents, expectedParents)
	}

	// Check children sorted
	expectedChildren := []string{"child-a", "child-z"}
	if !reflect.DeepEqual(entity.Relations.Children, expectedChildren) {
		t.Errorf("children not sorted correctly: got %+v, want %+v", entity.Relations.Children, expectedChildren)
	}

	// Check related links sorted by type, then id, then relation
	if entity.Relations.Related[0].Type != "a-type" {
		t.Errorf("first related link type should be 'a-type', got %s", entity.Relations.Related[0].Type)
	}
	if entity.Relations.Related[2].Type != "z-type" {
		t.Errorf("last related link type should be 'z-type', got %s", entity.Relations.Related[2].Type)
	}
}

func TestNormalizeSortsPerspectiveSlices(t *testing.T) {
	entity := validEntity()
	entity.Perspectives = map[string]PerspectiveOverride{
		"test-npc": {
			KnowledgeLevel:  KnowledgeFull,
			Taboos:          []string{"taboo-z", "taboo-a"},
			AllowedTruths:   []string{"truth-z", "truth-a"},
			ForbiddenTruths: []string{"forbidden-z", "forbidden-a"},
			MemoryFragments: []string{"memory-z", "memory-a"},
		},
	}

	NormalizeEntity(&entity)

	persp := entity.Perspectives["test-npc"]

	// Check all slices are sorted
	if !reflect.DeepEqual(persp.Taboos, []string{"taboo-a", "taboo-z"}) {
		t.Errorf("taboos not sorted: %+v", persp.Taboos)
	}

	if !reflect.DeepEqual(persp.AllowedTruths, []string{"truth-a", "truth-z"}) {
		t.Errorf("allowed_truths not sorted: %+v", persp.AllowedTruths)
	}

	if !reflect.DeepEqual(persp.ForbiddenTruths, []string{"forbidden-a", "forbidden-z"}) {
		t.Errorf("forbidden_truths not sorted: %+v", persp.ForbiddenTruths)
	}

	if !reflect.DeepEqual(persp.MemoryFragments, []string{"memory-a", "memory-z"}) {
		t.Errorf("memory_fragments not sorted: %+v", persp.MemoryFragments)
	}
}

func TestNormalizeTrimsAndDedupesTags(t *testing.T) {
	entity := validEntity()
	entity.Tags = []string{" leyline ", "magic", "", "leyline", " magic "}

	NormalizeEntity(&entity)

	expected := []string{"leyline", "magic"}
	if !reflect.DeepEqual(entity.Tags, expected) {
		t.Errorf("expected tags %+v, got %+v", expected, entity.Tags)
	}
}

func TestNormalizeTrimsAndDedupesRelationIDs(t *testing.T) {
	entity := validEntity()
	entity.Relations = &RelationsSection{
		Parents:  []string{" parent-a ", "parent-b", "", "parent-a"},
		Children: []string{" child-z ", "", "child-a", " child-z"},
	}

	NormalizeEntity(&entity)

	expectedParents := []string{"parent-a", "parent-b"}
	expectedChildren := []string{"child-a", "child-z"}

	if !reflect.DeepEqual(entity.Relations.Parents, expectedParents) {
		t.Errorf("expected parents %+v, got %+v", expectedParents, entity.Relations.Parents)
	}

	if !reflect.DeepEqual(entity.Relations.Children, expectedChildren) {
		t.Errorf("expected children %+v, got %+v", expectedChildren, entity.Relations.Children)
	}
}

func TestNormalizeTrimsAndDedupesPerspectiveSlices(t *testing.T) {
	entity := validEntity()
	entity.Perspectives = map[string]PerspectiveOverride{
		"test-npc": {
			KnowledgeLevel:  KnowledgeFull,
			Taboos:          []string{" topic-a ", "topic-b", "", "topic-a"},
			AllowedTruths:   []string{" fact-x ", "", "fact-y", " fact-x "},
			ForbiddenTruths: []string{" fact-z ", "fact-z"},
		},
	}

	NormalizeEntity(&entity)

	persp := entity.Perspectives["test-npc"]

	expectedTaboos := []string{"topic-a", "topic-b"}
	expectedAllowed := []string{"fact-x", "fact-y"}
	expectedForbidden := []string{"fact-z"}

	if !reflect.DeepEqual(persp.Taboos, expectedTaboos) {
		t.Errorf("expected taboos %+v, got %+v", expectedTaboos, persp.Taboos)
	}

	if !reflect.DeepEqual(persp.AllowedTruths, expectedAllowed) {
		t.Errorf("expected allowed_truths %+v, got %+v", expectedAllowed, persp.AllowedTruths)
	}

	if !reflect.DeepEqual(persp.ForbiddenTruths, expectedForbidden) {
		t.Errorf("expected forbidden_truths %+v, got %+v", expectedForbidden, persp.ForbiddenTruths)
	}
}
