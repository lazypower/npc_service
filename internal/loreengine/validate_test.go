package loreengine

import "testing"

func TestValidateCanonicalFacts(t *testing.T) {
	tests := []struct {
		name      string
		facts     []CanonicalFact
		wantError bool
		wantCode  ErrorCode
	}{
		{
			name:      "empty list allowed",
			facts:     []CanonicalFact{},
			wantError: false,
		},
		{
			name: "valid facts",
			facts: []CanonicalFact{
				{ID: "fact-one", Text: "First fact"},
				{ID: "fact-two", Text: "Second fact"},
			},
			wantError: false,
		},
		{
			name: "duplicate IDs",
			facts: []CanonicalFact{
				{ID: "fact-one", Text: "First fact"},
				{ID: "fact-one", Text: "Duplicate ID"},
			},
			wantError: true,
			wantCode:  ErrFactIDDuplicate,
		},
		{
			name: "missing text",
			facts: []CanonicalFact{
				{ID: "fact-one", Text: ""},
			},
			wantError: true,
			wantCode:  ErrFactTextEmpty,
		},
		{
			name: "missing id",
			facts: []CanonicalFact{
				{ID: "", Text: "Fact without ID"},
			},
			wantError: true,
			wantCode:  ErrFactIDEmpty,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			entity := validEntity()
			entity.Facts = tt.facts

			errs := ValidateEntity(&entity)

			if tt.wantError {
				if len(errs) == 0 {
					t.Errorf("expected validation error, got none")
					return
				}

				found := false
				for _, err := range errs {
					if err.Code == tt.wantCode {
						found = true
						break
					}
				}

				if !found {
					t.Errorf("expected error code %s, got errors: %+v", tt.wantCode, errs)
				}
			} else {
				if len(errs) > 0 {
					t.Errorf("expected no validation errors, got: %+v", errs)
				}
			}
		})
	}
}

func TestValidateConflicts(t *testing.T) {
	tests := []struct {
		name      string
		conflicts []ConflictingAccount
		wantError bool
		wantCode  ErrorCode
	}{
		{
			name:      "empty list allowed",
			conflicts: []ConflictingAccount{},
			wantError: false,
		},
		{
			name: "valid conflicts",
			conflicts: []ConflictingAccount{
				{Source: "Source A", Claim: "Claim A", Reliability: ReliabilityLow},
				{Source: "Source B", Claim: "Claim B", Reliability: ReliabilityHigh},
			},
			wantError: false,
		},
		{
			name: "missing source",
			conflicts: []ConflictingAccount{
				{Source: "", Claim: "Claim", Reliability: ReliabilityMedium},
			},
			wantError: true,
			wantCode:  ErrConflictSourceEmpty,
		},
		{
			name: "missing claim",
			conflicts: []ConflictingAccount{
				{Source: "Source", Claim: "", Reliability: ReliabilityMedium},
			},
			wantError: true,
			wantCode:  ErrConflictClaimEmpty,
		},
		{
			name: "invalid reliability",
			conflicts: []ConflictingAccount{
				{Source: "Source", Claim: "Claim", Reliability: "invalid"},
			},
			wantError: true,
			wantCode:  ErrConflictReliabilityInvalid,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			entity := validEntity()
			entity.Conflicts = tt.conflicts

			errs := ValidateEntity(&entity)

			if tt.wantError {
				if len(errs) == 0 {
					t.Errorf("expected validation error, got none")
					return
				}

				found := false
				for _, err := range errs {
					if err.Code == tt.wantCode {
						found = true
						break
					}
				}

				if !found {
					t.Errorf("expected error code %s, got errors: %+v", tt.wantCode, errs)
				}
			} else {
				if len(errs) > 0 {
					t.Errorf("expected no validation errors, got: %+v", errs)
				}
			}
		})
	}
}

func TestRelationsMinimal(t *testing.T) {
	entity := validEntity()
	entity.Relations = &RelationsSection{}

	errs := ValidateEntity(&entity)
	if len(errs) > 0 {
		t.Errorf("expected no errors for empty relations section, got: %+v", errs)
	}
}

func TestRelationsRequiredFields(t *testing.T) {
	tests := []struct {
		name     string
		link     RelationLink
		wantCode ErrorCode
	}{
		{
			name:     "missing type",
			link:     RelationLink{ID: "entity-id", Relation: "relation"},
			wantCode: ErrRelationLinkTypeEmpty,
		},
		{
			name:     "missing id",
			link:     RelationLink{Type: "location", Relation: "relation"},
			wantCode: ErrRelationLinkIDEmpty,
		},
		{
			name:     "missing relation",
			link:     RelationLink{Type: "location", ID: "entity-id"},
			wantCode: ErrRelationLinkRelationEmpty,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			entity := validEntity()
			entity.Relations = &RelationsSection{
				Related: []RelationLink{tt.link},
			}

			errs := ValidateEntity(&entity)
			if len(errs) == 0 {
				t.Fatalf("expected validation error, got none")
			}

			found := false
			for _, err := range errs {
				if err.Code == tt.wantCode {
					found = true
					break
				}
			}

			if !found {
				t.Errorf("expected error code %s, got errors: %+v", tt.wantCode, errs)
			}
		})
	}
}

func TestRelationsPaths(t *testing.T) {
	entity := validEntity()
	entity.Relations = &RelationsSection{
		Related: []RelationLink{
			{Type: "", ID: "test", Relation: "test"},
		},
	}

	errs := ValidateEntity(&entity)
	if len(errs) == 0 {
		t.Fatalf("expected validation error, got none")
	}

	for _, err := range errs {
		if err.Code == ErrRelationLinkTypeEmpty && err.Path != "relations.related[0].type" {
			t.Errorf("expected path 'relations.related[0].type', got '%s'", err.Path)
		}
	}
}

func TestRelationsNilHandling(t *testing.T) {
	entity := validEntity()
	entity.Relations = nil

	errs := ValidateEntity(&entity)
	if len(errs) > 0 {
		t.Errorf("expected no errors for nil relations, got: %+v", errs)
	}
}

func TestRelationsInvalidParentID(t *testing.T) {
	entity := validEntity()
	entity.Relations = &RelationsSection{
		Parents: []string{"Invalid-ID"},
	}

	errs := ValidateEntity(&entity)
	if len(errs) == 0 {
		t.Fatalf("expected validation error for invalid parent ID")
	}

	found := false
	for _, err := range errs {
		if err.Code == ErrRelationParentIDInvalid {
			found = true
			break
		}
	}

	if !found {
		t.Errorf("expected error code %s, got errors: %+v", ErrRelationParentIDInvalid, errs)
	}
}

func TestRelationsInvalidChildID(t *testing.T) {
	entity := validEntity()
	entity.Relations = &RelationsSection{
		Children: []string{"Invalid-ID"},
	}

	errs := ValidateEntity(&entity)
	if len(errs) == 0 {
		t.Fatalf("expected validation error for invalid child ID")
	}

	found := false
	for _, err := range errs {
		if err.Code == ErrRelationChildIDInvalid {
			found = true
			break
		}
	}

	if !found {
		t.Errorf("expected error code %s, got errors: %+v", ErrRelationChildIDInvalid, errs)
	}
}

func TestRelationsInvalidLinkID(t *testing.T) {
	entity := validEntity()
	entity.Relations = &RelationsSection{
		Related: []RelationLink{
			{Type: "location", ID: "Invalid-ID", Relation: "contains"},
		},
	}

	errs := ValidateEntity(&entity)
	if len(errs) == 0 {
		t.Fatalf("expected validation error for invalid relation link ID")
	}

	found := false
	for _, err := range errs {
		if err.Code == ErrRelationLinkIDInvalid {
			found = true
			break
		}
	}

	if !found {
		t.Errorf("expected error code %s, got errors: %+v", ErrRelationLinkIDInvalid, errs)
	}
}

func TestPerspectiveOverrides(t *testing.T) {
	tests := []struct {
		name        string
		perspective PerspectiveOverride
		facts       []CanonicalFact
		wantError   bool
		wantCode    ErrorCode
	}{
		{
			name: "invalid knowledge level",
			perspective: PerspectiveOverride{
				KnowledgeLevel: "invalid",
			},
			wantError: true,
			wantCode:  ErrKnowledgeLevelInvalid,
		},
		{
			name: "allowed_truths referencing nonexistent fact",
			perspective: PerspectiveOverride{
				KnowledgeLevel: KnowledgeFull,
				AllowedTruths:  []string{"nonexistent-fact"},
			},
			wantError: true,
			wantCode:  ErrPerspectiveRefersToUnknownFact,
		},
		{
			name: "forbidden_truths referencing nonexistent fact",
			perspective: PerspectiveOverride{
				KnowledgeLevel:  KnowledgePartial,
				ForbiddenTruths: []string{"nonexistent-fact"},
			},
			wantError: true,
			wantCode:  ErrPerspectiveRefersToUnknownFact,
		},
		{
			name: "valid perspective",
			perspective: PerspectiveOverride{
				KnowledgeLevel: KnowledgeFull,
				AllowedTruths:  []string{"fact-one"},
			},
			facts: []CanonicalFact{
				{ID: "fact-one", Text: "First fact"},
			},
			wantError: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			entity := validEntity()
			if tt.facts != nil {
				entity.Facts = tt.facts
			}
			entity.Perspectives = map[string]PerspectiveOverride{
				"test-npc": tt.perspective,
			}

			errs := ValidateEntity(&entity)

			if tt.wantError {
				if len(errs) == 0 {
					t.Errorf("expected validation error, got none")
					return
				}

				found := false
				for _, err := range errs {
					if err.Code == tt.wantCode {
						found = true
						break
					}
				}

				if !found {
					t.Errorf("expected error code %s, got errors: %+v", tt.wantCode, errs)
				}
			} else {
				if len(errs) > 0 {
					t.Errorf("expected no validation errors, got: %+v", errs)
				}
			}
		})
	}
}

func TestTimelineOptionality(t *testing.T) {
	entity := validEntity()
	entity.Timeline = nil

	errs := ValidateEntity(&entity)
	if len(errs) > 0 {
		t.Errorf("expected no errors for nil timeline, got: %+v", errs)
	}
}

func TestTimelineFieldsOptional(t *testing.T) {
	entity := validEntity()
	entity.Timeline = &TimelineSection{
		Created:       "",
		FirstRecorded: "",
	}

	errs := ValidateEntity(&entity)
	if len(errs) > 0 {
		t.Errorf("expected no errors for timeline with only empty fields, got: %+v", errs)
	}
}

func TestValidateTags(t *testing.T) {
	tests := []struct {
		name      string
		tags      []string
		wantError bool
	}{
		{
			name:      "valid tags",
			tags:      []string{"tag-one", "tag-two", "another-tag"},
			wantError: false,
		},
		{
			name:      "invalid tag format",
			tags:      []string{"Invalid-Tag"},
			wantError: true,
		},
		{
			name:      "tag with uppercase",
			tags:      []string{"TAG"},
			wantError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			entity := validEntity()
			entity.Tags = tt.tags

			errs := ValidateEntity(&entity)

			if tt.wantError {
				if len(errs) == 0 {
					t.Errorf("expected validation error, got none")
					return
				}

				found := false
				for _, err := range errs {
					if err.Code == ErrTagInvalidFormat {
						found = true
						break
					}
				}

				if !found {
					t.Errorf("expected error code %s, got errors: %+v", ErrTagInvalidFormat, errs)
				}
			} else {
				if len(errs) > 0 {
					t.Errorf("expected no validation errors, got: %+v", errs)
				}
			}
		})
	}
}

func TestValidateNotes(t *testing.T) {
	entity := validEntity()
	entity.Notes = &NotesSection{GMOnly: ""}

	errs := ValidateEntity(&entity)
	if len(errs) == 0 {
		t.Fatalf("expected validation error for empty notes")
	}

	found := false
	for _, err := range errs {
		if err.Code == ErrNotesEmpty {
			found = true
			break
		}
	}

	if !found {
		t.Errorf("expected error code %s, got errors: %+v", ErrNotesEmpty, errs)
	}
}

// validEntity returns a minimal valid entity for testing.
func validEntity() Entity {
	return Entity{
		ID:       "test-entity",
		Name:     "Test Entity",
		World:    "test-world",
		Domain:   "test-domain",
		Category: "test-category",
		Summary: SummarySection{
			OneLiner:  "Test one-liner",
			Paragraph: "Test paragraph",
		},
	}
}
