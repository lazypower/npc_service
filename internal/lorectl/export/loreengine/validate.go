package loreengine

import (
	"errors"
	"fmt"
)

var (
	ErrMissingID            = errors.New("id is required")
	ErrMissingName          = errors.New("name is required")
	ErrMissingGraphEntityID = errors.New("_graph_entity_id is required")
	ErrMissingCategory      = errors.New("category is required")
	ErrInvalidFact          = errors.New("invalid fact")
)

// ValidateEntity checks that an entity has required schema fields.
//
// Note: This validates schema integrity only. Empty entities (no facts)
// should be filtered upstream by Phase 5 pruning or the converter.
// Validation does NOT fail on empty entities - they should never reach here.
func ValidateEntity(e *Entity) error {
	if e.ID == "" {
		return ErrMissingID
	}
	if e.Name == "" {
		return ErrMissingName
	}
	if e.GraphEntityID == "" {
		return ErrMissingGraphEntityID
	}
	if e.Category == "" {
		return ErrMissingCategory
	}

	// Validate facts that exist (but don't require facts - pruning handles that)
	for i, fact := range e.CanonicalFacts {
		if err := ValidateFact(&fact); err != nil {
			return fmt.Errorf("%w: fact[%d]: %v", ErrInvalidFact, i, err)
		}
	}

	return nil
}

// IsEntityUsable returns true if the entity has content worth exporting.
// Use this to filter entities before validation, not as a validation check.
func IsEntityUsable(e *Entity) bool {
	return len(e.CanonicalFacts) > 0 && e.Summary.OneLiner != ""
}

// ValidateFact checks that a fact has all required fields.
func ValidateFact(f *CanonicalFact) error {
	if f.ID == "" {
		return errors.New("id is required")
	}
	if f.Text == "" {
		return errors.New("text is required")
	}
	if f.GraphClaimID == "" {
		return errors.New("_graph_claim_id is required")
	}
	return nil
}

// ValidateEntities validates a slice of entities.
func ValidateEntities(entities []Entity) []error {
	var errs []error
	for _, e := range entities {
		if err := ValidateEntity(&e); err != nil {
			errs = append(errs, fmt.Errorf("entity %q: %w", e.ID, err))
		}
	}
	return errs
}
