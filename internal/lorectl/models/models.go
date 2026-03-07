package models

import (
	"npc_service/internal/lorectl/provenance"
)

// Chunk represents a document segment with deterministic ID
type Chunk struct {
	ChunkID      string `json:"chunk_id"`
	Content      string `json:"content"`
	OffsetBytes  int    `json:"offset_bytes"`
	OffsetTokens int    `json:"offset_tokens"`
	LengthTokens int    `json:"length_tokens"`
}

// ChunkMetadata represents Phase 0 output (<chunk_id>.json)
// Spec reference: Section 13.1, 14.1
// Phase 10.1: Extended with dual-pass metadata fields
// Phase 10.3: Extended with document-level frontmatter fields
type ChunkMetadata struct {
	SchemaVersion         string `json:"schema_version"` // MUST be "0.5.0"
	ChunkID               string `json:"chunk_id"`
	EligibleForExtraction bool   `json:"eligible_for_extraction"`
	Reason                string `json:"reason"`
	Confidence            int    `json:"confidence"`
	OffsetBytes           int    `json:"offset_bytes"`
	OffsetTokens          int    `json:"offset_tokens"`
	LengthTokens          int    `json:"length_tokens"`

	// Phase 10.1: Dual-pass metadata fields
	SanitizedHash string `json:"sanitized_hash"`           // SHA256(sanitized_text)
	RawHash       string `json:"raw_hash"`                 // SHA256(raw_text)
	RawText       string `json:"raw_text,omitempty"`       // For inference + context windows
	SanitizedText string `json:"sanitized_text,omitempty"` // For LLM extraction

	// Phase 10.1: Metadata extraction fields
	FilePath        string   `json:"file_path"`                   // Source document path
	HeadingPath     []string `json:"heading_path,omitempty"`      // Heading hierarchy
	TopLevelTitle   string   `json:"top_level_title,omitempty"`   // First H1/title
	FirstProperNoun string   `json:"first_proper_noun,omitempty"` // From first sentence

	// Phase 10.3: Document-level metadata (from frontmatter, all optional)
	DocumentID       string   `json:"document_id,omitempty"`
	DocumentType     string   `json:"document_type,omitempty"`
	DocumentTitle    string   `json:"document_title,omitempty"`
	DocumentTier     string   `json:"document_tier,omitempty"`
	DocumentWorld    string   `json:"document_world,omitempty"`
	DocumentTimeline string   `json:"document_timeline,omitempty"`
	DocumentAliases  []string `json:"document_aliases,omitempty"`
	DocumentTags     []string `json:"document_tags,omitempty"`
	DocumentSource   string   `json:"document_source,omitempty"`
}

// ClaimsArray represents Phase 1 output (<chunk_id>_claims.json)
// Spec reference: Section 13.1, 10.2
type ClaimsArray struct {
	SchemaVersion string  `json:"schema_version"` // MUST be "0.3"
	Claims        []Claim `json:"claims"`
}

// Claim represents a single claim within ClaimsArray
type Claim struct {
	ClaimID          string `json:"claim_id"`
	ChunkID          string `json:"chunk_id"`
	ClaimText        string `json:"claim_text"`
	Evidence         string `json:"evidence"`
	OffsetStartBytes int    `json:"offset_start_bytes"`
	OffsetEndBytes   int    `json:"offset_end_bytes"`
	FullSentence     string `json:"full_sentence"`
	NounNameHint     string `json:"noun_name_hint"`

	// Phase 10.2: Context window for human interpretability
	ContextWindow string `json:"context_window,omitempty"` // Deterministic context from raw_text

	// Phase 10.3: Inherited from document frontmatter
	Tier     string `json:"tier,omitempty"`
	World    string `json:"world,omitempty"`
	Timeline string `json:"timeline,omitempty"`

	// v2.2: Canonical text for identity-stable ID generation
	CanonicalClaimText   string `json:"canonical_claim_text,omitempty"`
	CanonicalEvidence    string `json:"canonical_evidence,omitempty"`
	NormalizerVersion    string `json:"normalizer_version,omitempty"`
	CanonicalizerVersion string `json:"canonicalizer_version,omitempty"`

	// v2.2: Parse quality tracking
	ParseQuality string `json:"parse_quality,omitempty"` // clean, partial, dirty

	// v2.2: Evidence match status (not used for ID generation)
	MatchStatus string  `json:"match_status,omitempty"` // matched, ambiguous, not_found
	MatchScore  float64 `json:"match_score,omitempty"`

	// v2.2: Embedding for semantic operations (M3)
	Embedding            []float32 `json:"embedding,omitempty"`
	EmbeddingFingerprint string    `json:"embedding_fingerprint,omitempty"`

	// v2.2: Provenance tracking (M5)
	Provenance *provenance.Record `json:"provenance,omitempty"`
}

// RelationsArray represents Phase 2 output (<chunk_id>_relations.json)
// Spec reference: Section 13.1, 10.3
type RelationsArray struct {
	SchemaVersion string     `json:"schema_version"` // MUST be "0.3"
	Relations     []Relation `json:"relations"`
}

// Relation represents a single relation within RelationsArray
type Relation struct {
	RelationID       string `json:"relation_id"`
	ChunkID          string `json:"chunk_id"`
	ClaimID          string `json:"claim_id"`
	Subject          string `json:"subject"`
	Verb             string `json:"relation"`
	Object           string `json:"object"`
	Evidence         string `json:"evidence"`
	OffsetStartBytes int    `json:"offset_start_bytes"`
	OffsetEndBytes   int    `json:"offset_end_bytes"`

	// Phase 10.2: Context window for human interpretability
	ContextWindow string `json:"context_window,omitempty"` // Deterministic context from raw_text

	// v2.2: Provenance tracking (M5)
	Provenance *provenance.Record `json:"provenance,omitempty"`
}

// DocumentChunks represents file.chunks.json (MANIFEST ONLY)
// Spec reference: Section 13.1
// NOTE: This is an INDEX, not a content store. It contains only metadata.
type DocumentChunks struct {
	SchemaVersion string               `json:"schema_version"` // MUST be "0.3"
	Document      string               `json:"document"`
	Chunks        []ChunkManifestEntry `json:"chunks"`
}

// ChunkManifestEntry is a reference to a chunk (ID + metadata only, NO content)
type ChunkManifestEntry struct {
	ChunkID      string `json:"chunk_id"`
	OffsetBytes  int    `json:"offset_bytes"`
	OffsetTokens int    `json:"offset_tokens"`
	LengthTokens int    `json:"length_tokens"`
}

// DocumentClaims represents file.claims.json (MANIFEST ONLY)
// Spec reference: Section 13.1
// NOTE: This is an INDEX, not a content store. It contains only references.
type DocumentClaims struct {
	SchemaVersion string               `json:"schema_version"` // MUST be "0.3"
	Document      string               `json:"document"`
	Claims        []ClaimManifestEntry `json:"claims"`
}

// ClaimManifestEntry is a reference to a claim (ID + chunk ID only, NO content)
type ClaimManifestEntry struct {
	ClaimID string `json:"claim_id"`
	ChunkID string `json:"chunk_id"`
}

// DocumentRelations represents file.relations.json (MANIFEST ONLY)
// Spec reference: Section 13.1
// NOTE: This is an INDEX, not a content store. It contains only references.
type DocumentRelations struct {
	SchemaVersion string                  `json:"schema_version"` // MUST be "0.3"
	Document      string                  `json:"document"`
	Relations     []RelationManifestEntry `json:"relations"`
}

// RelationManifestEntry is a reference to a relation (ID + chunk ID + claim ID only, NO content)
type RelationManifestEntry struct {
	RelationID string `json:"relation_id"`
	ChunkID    string `json:"chunk_id"`
	ClaimID    string `json:"claim_id"`
}

// WorkspaceMetadata represents workspace.metadata.json
// Stores configuration hash and other workspace-level metadata
type WorkspaceMetadata struct {
	SchemaVersion string `json:"schema_version"` // MUST be "0.3"
	ConfigHash    string `json:"config_hash"`    // SHA256 hash of effective configuration
	CreatedAt     string `json:"created_at"`     // ISO 8601 timestamp
	UpdatedAt     string `json:"updated_at"`     // ISO 8601 timestamp
}

// RYRMetadata tracks Relation Yield Ratio quality metrics
// Phase 10.1: New structure for RYR quality heuristic
type RYRMetadata struct {
	ChunkID        string  `json:"chunk_id"`
	ClaimsCount    int     `json:"claims_count"`
	RelationsCount int     `json:"relations_count"`
	RYR            float64 `json:"ryr"`            // relations_count / claims_count
	Threshold      float64 `json:"threshold"`      // Configured minimum RYR
	Passed         bool    `json:"passed"`         // RYR >= threshold
	Attempts       int     `json:"attempts"`       // Number of retry attempts
	LowConfidence  bool    `json:"low_confidence"` // Marked as low-confidence after exhaustion
}

// FailedClaim represents a claim that couldn't be parsed/matched
// These are queued for later reprocessing or manual review
type FailedClaim struct {
	ChunkID   string `json:"chunk_id"`
	RawLine   string `json:"raw_line"`            // Original line from LLM output
	Error     string `json:"error"`               // Why it failed
	Phase     string `json:"phase"`               // Which phase failed (e.g., "parse", "evidence_match")
	Attempts  int    `json:"attempts"`            // Number of retry attempts
	Timestamp string `json:"timestamp"`           // ISO 8601 timestamp
	Abandoned bool   `json:"abandoned,omitempty"` // Marked as unrecoverable
}

// FailedClaimsQueue represents the queue of failed claims for a workspace
type FailedClaimsQueue struct {
	SchemaVersion string        `json:"schema_version"`
	UpdatedAt     string        `json:"updated_at"`
	Failed        []FailedClaim `json:"failed"`
}

// FailedRelation represents a relation that couldn't be parsed/matched
// These are queued for later reprocessing or manual review
type FailedRelation struct {
	ChunkID   string `json:"chunk_id"`
	RawLine   string `json:"raw_line"`            // Original line from LLM output
	Error     string `json:"error"`               // Why it failed
	Phase     string `json:"phase"`               // Which phase failed (e.g., "parse", "evidence_match")
	Attempts  int    `json:"attempts"`            // Number of retry attempts
	Timestamp string `json:"timestamp"`           // ISO 8601 timestamp
	Abandoned bool   `json:"abandoned,omitempty"` // Marked as unrecoverable
}

// FailedRelationsQueue represents the queue of failed relations for a workspace
type FailedRelationsQueue struct {
	SchemaVersion string           `json:"schema_version"`
	UpdatedAt     string           `json:"updated_at"`
	Failed        []FailedRelation `json:"failed"`
}

// Constants
const (
	SchemaVersion    = "0.5.0" // Phase 10.3: Document frontmatter & tier propagation
	DefaultChunkSize = 3500    // tokens
)
