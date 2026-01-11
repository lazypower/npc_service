package loreengine

import (
	"testing"
)

func TestErrorCodeConstants(t *testing.T) {
	// Verify all error codes are defined and unique
	codes := map[ErrorCode]bool{
		// General
		ErrIDEmpty:               true,
		ErrIDInvalid:             true,
		ErrNameEmpty:             true,
		ErrWorldEmpty:            true,
		ErrDomainEmpty:           true,
		ErrCategoryEmpty:         true,
		ErrSummaryOneLinerEmpty:  true,
		ErrSummaryParagraphEmpty: true,

		// Facts
		ErrFactIDEmpty:     true,
		ErrFactIDInvalid:   true,
		ErrFactTextEmpty:   true,
		ErrFactIDDuplicate: true,

		// Conflicts
		ErrConflictSourceEmpty:        true,
		ErrConflictClaimEmpty:         true,
		ErrConflictReliabilityInvalid: true,

		// Timeline
		ErrTimelineEpochEmpty:       true,
		ErrTimelineDescriptionEmpty: true,

		// Relations
		ErrRelationLinkTypeEmpty:     true,
		ErrRelationLinkIDEmpty:       true,
		ErrRelationLinkIDInvalid:     true,
		ErrRelationLinkRelationEmpty: true,
		ErrRelationParentIDInvalid:   true,
		ErrRelationChildIDInvalid:    true,

		// Perspectives
		ErrKnowledgeLevelInvalid:          true,
		ErrPerspectiveRefersToUnknownFact: true,

		// Tags
		ErrTagInvalidFormat: true,

		// Notes
		ErrNotesEmpty: true,
	}

	if len(codes) != 27 {
		t.Errorf("expected 27 unique error codes, got %d", len(codes))
	}
}

func TestValidationErrorStructure(t *testing.T) {
	err := ValidationError{
		Code:    ErrIDEmpty,
		Message: "test message",
		Path:    "test.path",
	}

	if err.Code != ErrIDEmpty {
		t.Errorf("expected code %s, got %s", ErrIDEmpty, err.Code)
	}

	if err.Message != "test message" {
		t.Errorf("expected message 'test message', got %s", err.Message)
	}

	if err.Path != "test.path" {
		t.Errorf("expected path 'test.path', got %s", err.Path)
	}
}

func TestValidationErrorOrdering(t *testing.T) {
	errs := []ValidationError{
		{Code: ErrNameEmpty, Path: "name", Message: "name empty"},
		{Code: ErrIDEmpty, Path: "id", Message: "id empty"},
		{Code: ErrWorldEmpty, Path: "world", Message: "world empty"},
		{Code: ErrDomainEmpty, Path: "domain", Message: "domain empty"},
	}

	sortValidationErrors(errs)

	// Should be sorted by path
	expectedOrder := []string{"domain", "id", "name", "world"}
	for i, err := range errs {
		if err.Path != expectedOrder[i] {
			t.Errorf("expected path[%d] to be %s, got %s", i, expectedOrder[i], err.Path)
		}
	}
}

func TestValidationErrorOrderingWithSamePath(t *testing.T) {
	errs := []ValidationError{
		{Code: ErrFactTextEmpty, Path: "canonical_facts[0].text", Message: "text empty"},
		{Code: ErrFactIDEmpty, Path: "canonical_facts[0].id", Message: "id empty"},
	}

	sortValidationErrors(errs)

	// With same base path, should sort by code
	if errs[0].Path != "canonical_facts[0].id" {
		t.Errorf("expected first error path to be 'canonical_facts[0].id', got %s", errs[0].Path)
	}

	if errs[1].Path != "canonical_facts[0].text" {
		t.Errorf("expected second error path to be 'canonical_facts[0].text', got %s", errs[1].Path)
	}
}
