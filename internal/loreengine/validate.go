package loreengine

import "fmt"

// ValidateEntity validates an entity and returns a list of validation errors.
// Errors are sorted deterministically by Path, then Code.
// Returns nil if the entity pointer is nil.
func ValidateEntity(e *Entity) []ValidationError {
	if e == nil {
		return nil
	}

	var errs []ValidationError

	// Validate required fields
	if e.ID == "" {
		errs = append(errs, ValidationError{
			Code:    ErrIDEmpty,
			Message: "entity id is required",
			Path:    "id",
		})
	} else if !isValidID(e.ID) {
		errs = append(errs, ValidationError{
			Code:    ErrIDInvalid,
			Message: fmt.Sprintf("entity id '%s' must match ^[a-z][a-z0-9-]*$", e.ID),
			Path:    "id",
		})
	}

	if e.Name == "" {
		errs = append(errs, ValidationError{
			Code:    ErrNameEmpty,
			Message: "entity name is required",
			Path:    "name",
		})
	}

	if e.World == "" {
		errs = append(errs, ValidationError{
			Code:    ErrWorldEmpty,
			Message: "entity world is required",
			Path:    "world",
		})
	}

	if e.Domain == "" {
		errs = append(errs, ValidationError{
			Code:    ErrDomainEmpty,
			Message: "entity domain is required",
			Path:    "domain",
		})
	}

	if e.Category == "" {
		errs = append(errs, ValidationError{
			Code:    ErrCategoryEmpty,
			Message: "entity category is required",
			Path:    "category",
		})
	}

	// Validate summary
	if e.Summary.OneLiner == "" {
		errs = append(errs, ValidationError{
			Code:    ErrSummaryOneLinerEmpty,
			Message: "summary.one_liner is required",
			Path:    "summary.one_liner",
		})
	}

	if e.Summary.Paragraph == "" {
		errs = append(errs, ValidationError{
			Code:    ErrSummaryParagraphEmpty,
			Message: "summary.paragraph is required",
			Path:    "summary.paragraph",
		})
	}

	// Validate facts
	errs = append(errs, validateFacts(e.Facts)...)

	// Validate conflicts
	errs = append(errs, validateConflicts(e.Conflicts)...)

	// Validate timeline
	errs = append(errs, validateTimeline(e.Timeline)...)

	// Validate relations
	errs = append(errs, validateRelations(e.Relations)...)

	// Validate perspectives
	errs = append(errs, validatePerspectives(e.Perspectives, e.Facts)...)

	// Validate tags
	errs = append(errs, validateTags(e.Tags)...)

	// Validate notes
	errs = append(errs, validateNotes(e.Notes)...)

	// Sort errors deterministically
	sortValidationErrors(errs)

	return errs
}

func validateFacts(facts []CanonicalFact) []ValidationError {
	var errs []ValidationError
	seen := newStringSet()

	for i, fact := range facts {
		path := fmt.Sprintf("canonical_facts[%d]", i)

		if fact.ID == "" {
			errs = append(errs, ValidationError{
				Code:    ErrFactIDEmpty,
				Message: "fact id is required",
				Path:    path + ".id",
			})
		} else {
			// Validate ID format
			if !isValidID(fact.ID) {
				errs = append(errs, ValidationError{
					Code:    ErrFactIDInvalid,
					Message: fmt.Sprintf("fact id '%s' must match ^[a-z][a-z0-9-]*$", fact.ID),
					Path:    path + ".id",
				})
			}
			// Check for duplicates
			if !seen.add(fact.ID) {
				errs = append(errs, ValidationError{
					Code:    ErrFactIDDuplicate,
					Message: fmt.Sprintf("fact id '%s' is duplicated", fact.ID),
					Path:    path + ".id",
				})
			}
		}

		if fact.Text == "" {
			errs = append(errs, ValidationError{
				Code:    ErrFactTextEmpty,
				Message: "fact text is required",
				Path:    path + ".text",
			})
		}
	}

	return errs
}

func validateConflicts(conflicts []ConflictingAccount) []ValidationError {
	var errs []ValidationError

	for i, conflict := range conflicts {
		path := fmt.Sprintf("unreliable_or_conflicting_accounts[%d]", i)

		if conflict.Source == "" {
			errs = append(errs, ValidationError{
				Code:    ErrConflictSourceEmpty,
				Message: "conflict source is required",
				Path:    path + ".source",
			})
		}

		if conflict.Claim == "" {
			errs = append(errs, ValidationError{
				Code:    ErrConflictClaimEmpty,
				Message: "conflict claim is required",
				Path:    path + ".claim",
			})
		}

		// Validate reliability level
		validReliability := false
		switch conflict.Reliability {
		case ReliabilityNone, ReliabilityLow, ReliabilityMedium, ReliabilityHigh:
			validReliability = true
		}

		if !validReliability {
			errs = append(errs, ValidationError{
				Code:    ErrConflictReliabilityInvalid,
				Message: fmt.Sprintf("reliability must be one of: none, low, medium, high; got '%s'", conflict.Reliability),
				Path:    path + ".reliability",
			})
		}
	}

	return errs
}

func validateTimeline(timeline *TimelineSection) []ValidationError {
	var errs []ValidationError

	if timeline == nil {
		return errs
	}

	for i, item := range timeline.KeyEpochs {
		path := fmt.Sprintf("timeline.key_epochs[%d]", i)

		if item.Epoch == "" {
			errs = append(errs, ValidationError{
				Code:    ErrTimelineEpochEmpty,
				Message: "timeline epoch is required",
				Path:    path + ".epoch",
			})
		}

		if item.Description == "" {
			errs = append(errs, ValidationError{
				Code:    ErrTimelineDescriptionEmpty,
				Message: "timeline description is required",
				Path:    path + ".description",
			})
		}
	}

	return errs
}

func validateRelations(relations *RelationsSection) []ValidationError {
	var errs []ValidationError

	if relations == nil {
		return errs
	}

	// Validate parents
	for i, parentID := range relations.Parents {
		if !isValidID(parentID) {
			errs = append(errs, ValidationError{
				Code:    ErrRelationParentIDInvalid,
				Message: fmt.Sprintf("parent id '%s' must match ^[a-z][a-z0-9-]*$", parentID),
				Path:    fmt.Sprintf("relations.parents[%d]", i),
			})
		}
	}

	// Validate children
	for i, childID := range relations.Children {
		if !isValidID(childID) {
			errs = append(errs, ValidationError{
				Code:    ErrRelationChildIDInvalid,
				Message: fmt.Sprintf("child id '%s' must match ^[a-z][a-z0-9-]*$", childID),
				Path:    fmt.Sprintf("relations.children[%d]", i),
			})
		}
	}

	// Validate related links
	for i, link := range relations.Related {
		path := fmt.Sprintf("relations.related[%d]", i)

		if link.Type == "" {
			errs = append(errs, ValidationError{
				Code:    ErrRelationLinkTypeEmpty,
				Message: "relation link type is required",
				Path:    path + ".type",
			})
		}

		if link.ID == "" {
			errs = append(errs, ValidationError{
				Code:    ErrRelationLinkIDEmpty,
				Message: "relation link id is required",
				Path:    path + ".id",
			})
		} else if !isValidID(link.ID) {
			errs = append(errs, ValidationError{
				Code:    ErrRelationLinkIDInvalid,
				Message: fmt.Sprintf("relation link id '%s' must match ^[a-z][a-z0-9-]*$", link.ID),
				Path:    path + ".id",
			})
		}

		if link.Relation == "" {
			errs = append(errs, ValidationError{
				Code:    ErrRelationLinkRelationEmpty,
				Message: "relation link relation is required",
				Path:    path + ".relation",
			})
		}
	}

	return errs
}

func validatePerspectives(perspectives map[string]PerspectiveOverride, facts []CanonicalFact) []ValidationError {
	var errs []ValidationError

	// Build fact ID set
	factIDs := newStringSet()
	for _, fact := range facts {
		factIDs.add(fact.ID)
	}

	// Process perspectives in deterministic order
	for _, npcID := range sortedKeys(perspectives) {
		persp := perspectives[npcID]
		path := fmt.Sprintf("perspective_overrides.%s", npcID)

		// Validate knowledge level
		validKnowledge := false
		switch persp.KnowledgeLevel {
		case KnowledgeNone, KnowledgePartial, KnowledgeFull:
			validKnowledge = true
		case "":
			// Empty is allowed; will be caught by normalization if needed
			validKnowledge = true
		}

		if !validKnowledge {
			errs = append(errs, ValidationError{
				Code:    ErrKnowledgeLevelInvalid,
				Message: fmt.Sprintf("knowledge_level must be one of: none, partial, full; got '%s'", persp.KnowledgeLevel),
				Path:    path + ".knowledge_level",
			})
		}

		// Validate allowed_truths references
		for i, factID := range persp.AllowedTruths {
			if !factIDs.contains(factID) {
				errs = append(errs, ValidationError{
					Code:    ErrPerspectiveRefersToUnknownFact,
					Message: fmt.Sprintf("allowed_truths references unknown fact '%s'", factID),
					Path:    fmt.Sprintf("%s.allowed_truths[%d]", path, i),
				})
			}
		}

		// Validate forbidden_truths references
		for i, factID := range persp.ForbiddenTruths {
			if !factIDs.contains(factID) {
				errs = append(errs, ValidationError{
					Code:    ErrPerspectiveRefersToUnknownFact,
					Message: fmt.Sprintf("forbidden_truths references unknown fact '%s'", factID),
					Path:    fmt.Sprintf("%s.forbidden_truths[%d]", path, i),
				})
			}
		}
	}

	return errs
}

func validateTags(tags []string) []ValidationError {
	var errs []ValidationError

	for i, tag := range tags {
		if !isValidID(tag) {
			errs = append(errs, ValidationError{
				Code:    ErrTagInvalidFormat,
				Message: fmt.Sprintf("tag '%s' must match ^[a-z][a-z0-9-]*$", tag),
				Path:    fmt.Sprintf("tags[%d]", i),
			})
		}
	}

	return errs
}

func validateNotes(notes *NotesSection) []ValidationError {
	var errs []ValidationError

	if notes != nil && notes.GMOnly == "" {
		errs = append(errs, ValidationError{
			Code:    ErrNotesEmpty,
			Message: "notes exist but gm_only is empty",
			Path:    "notes.gm_only",
		})
	}

	return errs
}
