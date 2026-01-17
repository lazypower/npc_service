package models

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
type ChunkMetadata struct {
	SchemaVersion         string `json:"schema_version"`         // MUST be "0.3"
	ChunkID               string `json:"chunk_id"`
	EligibleForExtraction bool   `json:"eligible_for_extraction"`
	Reason                string `json:"reason"`
	Confidence            int    `json:"confidence"`
	OffsetBytes           int    `json:"offset_bytes"`
	OffsetTokens          int    `json:"offset_tokens"`
	LengthTokens          int    `json:"length_tokens"`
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
}

// DocumentChunks represents file.chunks.json (MANIFEST ONLY)
// Spec reference: Section 13.1
// NOTE: This is an INDEX, not a content store. It contains only metadata.
type DocumentChunks struct {
	SchemaVersion string                `json:"schema_version"` // MUST be "0.3"
	Document      string                `json:"document"`
	Chunks        []ChunkManifestEntry  `json:"chunks"`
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

// Constants
const (
	SchemaVersion    = "0.3"
	DefaultChunkSize = 3500 // tokens
)