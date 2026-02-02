// Package salvage provides tolerant parsing for LLM outputs.
//
// The salvage parser is the primary intake path for LLM outputs in lorectl v2.2.
// It implements a dual-format contract (ND-Claims/JSON) with graceful fallback
// to regex salvage when structured parsing fails.
//
// Spec reference: lorectl-v2.md §4 (Salvage Parser)
package salvage

// ParseQuality indicates how cleanly the output was parsed.
type ParseQuality string

const (
	// ParseQualityClean - required fields present, parsed from expected format
	ParseQualityClean ParseQuality = "clean"

	// ParseQualityPartial - required fields present, optional fields missing or partial
	ParseQualityPartial ParseQuality = "partial"

	// ParseQualityDirty - required fields salvaged via regex/loose parsing
	ParseQualityDirty ParseQuality = "dirty"
)

// ExtractConfidence represents the LLM's confidence in the extraction.
type ExtractConfidence string

const (
	ConfidenceLow    ExtractConfidence = "low"
	ConfidenceMedium ExtractConfidence = "medium"
	ConfidenceHigh   ExtractConfidence = "high"
)

// ClaimStatus represents the assertion status of a claim.
type ClaimStatus string

const (
	StatusAsserted  ClaimStatus = "asserted"
	StatusNegated   ClaimStatus = "negated"
	StatusUncertain ClaimStatus = "uncertain"
)

// LLMVote represents the LLM's vote on a relation.
type LLMVote string

const (
	VoteYes       LLMVote = "yes"
	VoteNo        LLMVote = "no"
	VoteUncertain LLMVote = "uncertain"
)

// Direction represents the direction of a relation.
type Direction string

const (
	DirectionForward    Direction = "->"
	DirectionBackward   Direction = "<-"
	DirectionUndirected Direction = "undirected"
)

// Claim represents a parsed claim from LLM output.
// This is the internal salvage representation before conversion to models.Claim.
type Claim struct {
	// Required fields (per spec §4.2)
	ClaimText     string `json:"claim_text"`
	EvidenceQuote string `json:"evidence_quote"`

	// Required but with defaults
	ExtractConfidence ExtractConfidence `json:"extract_confidence"`
	ClaimStatus       ClaimStatus       `json:"claim_status"`

	// Optional fields
	EntitiesHint []string `json:"entities_hint,omitempty"`
	Tags         []string `json:"tags,omitempty"`
	TemporalHint string   `json:"temporal_hint,omitempty"`

	// Parsing metadata
	ParseQuality ParseQuality `json:"-"`
}

// RelationDecision represents a parsed relation decision from LLM output.
type RelationDecision struct {
	// Required fields
	RelationType   string    `json:"relation_type"`
	Direction      Direction `json:"direction"`
	LLMVote        LLMVote   `json:"llm_vote"`
	RationaleShort string    `json:"rationale_short"`

	// Parsing metadata
	ParseQuality ParseQuality `json:"-"`
}

// ClaimParseResult holds the result of parsing claims from LLM output.
type ClaimParseResult struct {
	Claims       []Claim
	ParseQuality ParseQuality
	Errors       []string
	RawOutput    string
}

// RelationParseResult holds the result of parsing relations from LLM output.
type RelationParseResult struct {
	Relations    []RelationDecision
	ParseQuality ParseQuality
	Errors       []string
	RawOutput    string
}

// MinClaimTextLength is the minimum length for claim_text (per spec §4.2).
const MinClaimTextLength = 20

// MinEvidenceQuoteLength is the minimum length for evidence_quote (per spec §4.2).
const MinEvidenceQuoteLength = 20

// IsValid checks if a claim meets the minimum validity threshold.
// Per spec §4.2: claim_text >= 20 chars AND evidence_quote >= 20 chars.
func (c *Claim) IsValid() bool {
	return len(c.ClaimText) >= MinClaimTextLength &&
		len(c.EvidenceQuote) >= MinEvidenceQuoteLength
}

// IsAccepted checks if a relation decision should be accepted.
// Per spec §7.4: relation_type in vocabulary (not none) AND llm_vote == yes.
func (r *RelationDecision) IsAccepted() bool {
	return r.RelationType != "none" && r.LLMVote == VoteYes
}
