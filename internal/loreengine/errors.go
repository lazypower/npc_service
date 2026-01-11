package loreengine

// ErrorCode represents a validation error code.
type ErrorCode string

// General error codes
const (
	ErrIDEmpty               ErrorCode = "ERR_ID_EMPTY"
	ErrIDInvalid             ErrorCode = "ERR_ID_INVALID"
	ErrNameEmpty             ErrorCode = "ERR_NAME_EMPTY"
	ErrWorldEmpty            ErrorCode = "ERR_WORLD_EMPTY"
	ErrDomainEmpty           ErrorCode = "ERR_DOMAIN_EMPTY"
	ErrCategoryEmpty         ErrorCode = "ERR_CATEGORY_EMPTY"
	ErrSummaryOneLinerEmpty  ErrorCode = "ERR_SUMMARY_ONELINER_EMPTY"
	ErrSummaryParagraphEmpty ErrorCode = "ERR_SUMMARY_PARAGRAPH_EMPTY"
)

// Fact error codes
const (
	ErrFactIDEmpty     ErrorCode = "ERR_FACT_ID_EMPTY"
	ErrFactIDInvalid   ErrorCode = "ERR_FACT_ID_INVALID"
	ErrFactTextEmpty   ErrorCode = "ERR_FACT_TEXT_EMPTY"
	ErrFactIDDuplicate ErrorCode = "ERR_FACT_ID_DUPLICATE"
)

// Conflict error codes
const (
	ErrConflictSourceEmpty        ErrorCode = "ERR_CONFLICT_SOURCE_EMPTY"
	ErrConflictClaimEmpty         ErrorCode = "ERR_CONFLICT_CLAIM_EMPTY"
	ErrConflictReliabilityInvalid ErrorCode = "ERR_CONFLICT_RELIABILITY_INVALID"
)

// Timeline error codes
const (
	ErrTimelineEpochEmpty       ErrorCode = "ERR_TIMELINE_EPOCH_EMPTY"
	ErrTimelineDescriptionEmpty ErrorCode = "ERR_TIMELINE_DESCRIPTION_EMPTY"
)

// Relation error codes
const (
	ErrRelationLinkTypeEmpty     ErrorCode = "ERR_RELATION_LINK_TYPE_EMPTY"
	ErrRelationLinkIDEmpty       ErrorCode = "ERR_RELATION_LINK_ID_EMPTY"
	ErrRelationLinkIDInvalid     ErrorCode = "ERR_RELATION_LINK_ID_INVALID"
	ErrRelationLinkRelationEmpty ErrorCode = "ERR_RELATION_LINK_RELATION_EMPTY"
	ErrRelationParentIDInvalid   ErrorCode = "ERR_RELATION_PARENT_ID_INVALID"
	ErrRelationChildIDInvalid    ErrorCode = "ERR_RELATION_CHILD_ID_INVALID"
)

// Perspective error codes
const (
	ErrKnowledgeLevelInvalid          ErrorCode = "ERR_KNOWLEDGE_LEVEL_INVALID"
	ErrPerspectiveRefersToUnknownFact ErrorCode = "ERR_PERSPECTIVE_REFERS_TO_UNKNOWN_FACT"
)

// Tag error codes
const (
	ErrTagInvalidFormat ErrorCode = "ERR_TAG_INVALID_FORMAT"
)

// Notes error codes
const (
	ErrNotesEmpty ErrorCode = "ERR_NOTES_EMPTY"
)

// ValidationError represents a single validation error with code, message, and path.
type ValidationError struct {
	Code    ErrorCode
	Message string
	Path    string
}
