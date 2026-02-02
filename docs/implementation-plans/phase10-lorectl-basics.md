# Phase 10: lorectl Basics — Implementation Plan

**Version:** 2.0  
**Spec Reference:** lorectl_spec_v_0_4-2.md  
**Target:** Initial implementation of the lore compiler extraction pipeline (Phases 0–2)

---

## Overview

This plan establishes the foundation for `lorectl`, a deterministic, resumable extraction pipeline that converts unstructured worldbuilding text into structured semantic data via chunked LLM-assisted parsing.

### Core Principles

- **Deterministic execution**: Identical inputs produce identical outputs
- **Resumable workflows**: Interrupted processing can continue from last checkpoint
- **Chunk-based processing**: Documents split into ~3,500 token chunks with stable IDs
- **Fail-fast validation**: Malformed outputs rejected immediately with specific exit codes
- **LLM-agnostic design**: Core logic testable without LLM calls
- **Offset computation in Go**: All byte offsets computed from original buffer, never from LLM
- **Manifest-based indexing**: Document-level files are catalogs, not content stores

### Scope

Phase 10 implements:
- Project scaffolding and CLI structure
- Chunking engine with deterministic SHA-256 IDs
- Phase 0: Semantic Eligibility detection
- Phase 1: Claims Extraction with byte offsets
- Phase 2: Relation Extraction with deterministic claim mapping
- LLM integration layer
- Workspace management and file I/O
- Comprehensive test infrastructure
- Deterministic edge case handling
- Resume logic with file-checking sequence

---

## Milestones

### M1: Scaffolding and Chunking Engine
**Goal:** Establish project structure, CLI framework, and deterministic chunking

### M2: Phase 0 with LLM Integration
**Goal:** Implement semantic eligibility detection with LLM backend

### M3: Phase 1 Claims Extraction
**Goal:** Extract atomic claims with evidence and byte offsets

### M4: Phase 2 Relation Extraction
**Goal:** Extract relations and map to claims deterministically

### M5: CLI Commands and Resume Logic
**Goal:** Implement full command suite with resumability

### M6: Full Test Coverage
**Goal:** Achieve comprehensive unit and integration test coverage

---

## Deterministic Behavior Guarantees

This section defines the invariants that ensure deterministic execution across all phases.

### Invariant 0: Deterministic Sanitization Pipeline
- **Rule:** All chunk content is sanitized before chunking, hashing, Phase 0 prompts, and evidence validation.
- **Pipeline:** Markdown stripping, Unicode NFKC normalization, zero-width removal, punctuation normalization, whitespace collapse, lowercasing.
- **Guarantee:** Offsets and hashes are computed against sanitized buffers.

### Invariant 1: Chunk ID Stability
- **Rule:** Chunk IDs are computed as `sha256(sanitize(chunk_content))[0:8]` (16 hex chars)
- **Guarantee:** Identical content produces identical chunk ID
- **Validation:** Chunk ID must match regex `^[0-9a-f]{16}$`
- **Error:** Exit code 3 if chunk ID format invalid

### Invariant 2: Claim ID Stability
- **Rule:** Claim IDs are computed as `sha256(claim_text + offset_start + offset_end)[0:8]` (16 hex chars)
- **Guarantee:** Identical claim text + offsets produce identical claim ID
- **Validation:** Claim ID must match regex `^[0-9a-f]{16}$`
- **Error:** Exit code 5 if claim ID format invalid

### Invariant 3: Relation ID Stability
- **Rule:** Relation IDs are ordinal: `<chunk_id>_<index>` where index is 4-digit zero-padded
- **Guarantee:** Relations within a chunk are numbered 0000, 0001, 0002, etc.
- **Validation:** Relation ID must match regex `^[0-9a-f]{16}_\d{4}$`
- **Error:** Exit code 6 if relation ID format invalid

### Invariant 4: Offset Computation in Go
- **Rule:** ALL byte offsets are computed by searching the sanitized chunk buffer
- **Guarantee:** LLM NEVER provides offsets; LLM provides only raw text (evidence, full_sentence)
- **Algorithm:** See "Offset Computation Algorithm" section below
- **Error:** Exit code 5 (Phase 1) or 6 (Phase 2) if evidence not found in buffer

### Invariant 5: Schema Version in All Artifacts
- **Rule:** Every JSON file (per-chunk and document-level) MUST include `"schema_version": "0.3"`
- **Guarantee:** All artifacts are versioned for future compatibility
- **Validation:** Schema version must equal "0.3" exactly
- **Error:** Exit code 2 if schema version missing or incorrect

### Invariant 6: Document Manifests Are Indexes Only
- **Rule:** `file.claims.json` and `file.relations.json` contain ONLY references (IDs + metadata), NOT full content
- **Rule:** `file.chunks.json` contains ONLY chunk metadata (ID, offsets, lengths), NOT chunk content
- **Guarantee:** Original content lives in per-chunk files only; manifests are catalogs
- **Validation:** Manifest files must not duplicate per-chunk content

### Invariant 7: Zero-Claim/Zero-Relation Behavior
- **Rule:** If Phase 1 produces zero claims, write `<chunk_id>_claims.json` with `[]` (empty array with schema_version)
- **Rule:** If Phase 2 produces zero relations, write `<chunk_id>_relations.json` with `[]` (empty array with schema_version)
- **Guarantee:** Empty results are explicitly recorded, not omitted
- **Validation:** Empty arrays must still include schema_version wrapper

### Invariant 8: Resume File-Checking Sequence
- **Rule:** Check files in order: `<chunk_id>.json` → `<chunk_id>_claims.json` → `<chunk_id>_relations.json`
- **Rule:** If Phase 0 output missing, regenerate from scratch
- **Rule:** If Phase 0 exists but Phase 1 missing, run Phase 1 only
- **Rule:** If Phase 0 and Phase 1 exist but Phase 2 missing, run Phase 2 only
- **Guarantee:** Resume logic never skips dependencies
- **Error:** Exit code 2 if file exists but is unreadable/corrupted

---

## Offset Computation Algorithm

This section defines the exact algorithm for computing byte offsets from evidence strings.

### Algorithm: Find Evidence Offsets

**Input:**
- `chunk_content` (string): Sanitized chunk buffer (Markdown stripped, Unicode normalized, lowercased)
- `evidence` (string): Raw evidence from LLM (sanitize before matching)
- `full_sentence` (string): Raw full sentence (sanitize before matching; optional)

**Output:**
- `offset_start` (int): Byte offset where evidence begins
- `offset_end` (int): Byte offset where evidence ends (exclusive)

**Pseudocode:**

```
function findEvidenceOffsets(chunk_content, evidence, full_sentence):
    chunk_content = sanitize(chunk_content)
    evidence = sanitize(evidence)
    full_sentence = sanitize(full_sentence)

    // Step 1: Try to find full_sentence first (for disambiguation)
    if full_sentence is not empty:
        sentence_idx = indexOf(chunk_content, full_sentence)
        
        if sentence_idx != -1:
            // Step 2: Search for evidence within the sentence
            sentence_content = substring(chunk_content, sentence_idx, sentence_idx + length(full_sentence))
            evidence_idx = indexOf(sentence_content, evidence)
            
            if evidence_idx != -1:
                offset_start = sentence_idx + evidence_idx
                offset_end = offset_start + length(evidence)
                return (offset_start, offset_end)
            else:
                // Evidence not found in sentence (LLM error)
                return ERROR("evidence not found in full_sentence")
        // If sentence not found, fall through to direct search
    
    // Step 3: Fallback to direct evidence search in chunk
    evidence_idx = indexOf(chunk_content, evidence)
    
    if evidence_idx == -1:
        return ERROR("evidence not found in chunk")
    
    // Step 4: Check for multiple occurrences (ambiguity warning)
    second_occurrence = indexOf(chunk_content, evidence, evidence_idx + 1)
    
    if second_occurrence != -1:
        LOG_WARNING("evidence appears multiple times; using first occurrence")
    
    offset_start = evidence_idx
    offset_end = offset_start + length(evidence)
    return (offset_start, offset_end)
```

**Error Handling:**

1. **Evidence not found in chunk:**
   - Log error: `"Evidence not found in chunk: <evidence>"`
   - Exit code 5 (Phase 1) or 6 (Phase 2)
   - Do NOT write partial output

2. **Evidence not found in full_sentence:**
   - Log error: `"Evidence not found in full_sentence: <evidence>"`
   - Fall back to direct chunk search
   - Log warning: `"Falling back to direct chunk search"`

3. **Multiple occurrences of evidence:**
   - Use first occurrence (deterministic)
   - Log warning: `"Evidence appears multiple times in chunk; using first occurrence at offset <offset>"`

4. **Empty evidence string:**
   - Log error: `"Empty evidence string in LLM output"`
   - Exit code 5 (Phase 1) or 6 (Phase 2)

**Implementation Notes:**

- Use Go's `strings.Index()` for substring search
- Offsets are byte offsets, not character offsets (UTF-8 safe)
- Evidence must be an exact substring match in the sanitized buffer (lowercased)
- No fuzzy matching beyond the sanitization pipeline

---

## M1: Scaffolding and Chunking Engine

### Task 1.1: Project Structure Setup

**Deliverables:**
- `cmd/lorectl/main.go` — CLI entry point
- `internal/lorectl/` — Package directory structure
- Updated `go.mod` with lorectl dependencies
- Updated `Justfile` with lorectl recipes

**File Structure:**
```
cmd/lorectl/
  main.go                    # CLI entry point

internal/lorectl/
  chunk/
    chunk.go                 # Chunking engine
    chunk_test.go
  models/
    models.go                # Core data structures
  phase0/
    phase0.go                # Eligibility detection
    phase0_test.go
  phase1/
    phase1.go                # Claims extraction
    phase1_test.go
  phase2/
    phase2.go                # Relation extraction
    phase2_test.go
  llm/
    client.go                # LLM integration layer
    client_test.go
  workspace/
    workspace.go             # File I/O and workspace management
    workspace_test.go
  validation/
    validation.go            # Schema and output validation
    validation_test.go
  resume/
    resume.go                # Resume logic and file checking
    resume_test.go
  testdata/
    fixtures/                # Test fixtures for unit tests
```

**Acceptance Criteria:**
- [x] Directory structure created
- [ ] `go.mod` updated with module path `npc_service/lorectl`
- [x] Basic `main.go` with cobra CLI skeleton
- [x] Justfile recipes: `just lorectl-build`, `just lorectl-test`, `just lorectl-run`
- [ ] All packages compile without errors

**Justfile Additions:**
```makefile
# Build lorectl
lorectl-build:
    devbox run go build -o lorectl cmd/lorectl/main.go

# Run lorectl tests
lorectl-test:
    devbox run go test ./internal/lorectl/...

# Run lorectl with args
lorectl-run *ARGS:
    devbox run go run cmd/lorectl/main.go {{ARGS}}

# Clean lorectl artifacts
lorectl-clean:
    rm -f lorectl
    rm -rf workspace/

# Run tests with coverage
lorectl-coverage:
    devbox run go test ./internal/lorectl/... -coverprofile=coverage.out
    devbox run go tool cover -html=coverage.out -o coverage.html
    @echo "Coverage report: coverage.html"

# Run integration tests
lorectl-integration:
    LORECTL_TEST_LLM=1 devbox run go test ./internal/lorectl/... -tags=integration -v
```

---

### Task 1.2: Core Data Structures

**File:** `internal/lorectl/models/models.go`

**Deliverables:**

```go
package models

// Chunk represents a document segment with deterministic ID
type Chunk struct {
    ChunkID       string `json:"chunk_id"`
    Content       string `json:"content"`
    OffsetBytes   int    `json:"offset_bytes"`
    OffsetTokens  int    `json:"offset_tokens"`
    LengthTokens  int    `json:"length_tokens"`
}

// ChunkMetadata represents Phase 0 output (<chunk_id>.json)
// Spec reference: Section 13.1, 14.1
type ChunkMetadata struct {
    SchemaVersion        string `json:"schema_version"`        // MUST be "0.3"
    ChunkID              string `json:"chunk_id"`
    EligibleForExtraction bool   `json:"eligible_for_extraction"`
    Reason               string `json:"reason"`
    Confidence           int    `json:"confidence"`
    OffsetBytes          int    `json:"offset_bytes"`
    OffsetTokens         int    `json:"offset_tokens"`
    LengthTokens         int    `json:"length_tokens"`
}

// ClaimsArray represents Phase 1 output (<chunk_id>_claims.json)
// Spec reference: Section 13.1, 10.2
type ClaimsArray struct {
    SchemaVersion string  `json:"schema_version"`  // MUST be "0.3"
    Claims        []Claim `json:"claims"`
}

// Claim represents a single claim within ClaimsArray
type Claim struct {
    ClaimID         string `json:"claim_id"`
    ChunkID         string `json:"chunk_id"`
    ClaimText       string `json:"claim_text"`
    Evidence        string `json:"evidence"`
    OffsetStartBytes int    `json:"offset_start_bytes"`
    OffsetEndBytes   int    `json:"offset_end_bytes"`
    FullSentence    string `json:"full_sentence"`
    NounNameHint    string `json:"noun_name_hint"`
}

// RelationsArray represents Phase 2 output (<chunk_id>_relations.json)
// Spec reference: Section 13.1, 10.3
type RelationsArray struct {
    SchemaVersion string     `json:"schema_version"`  // MUST be "0.3"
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
    SchemaVersion string             `json:"schema_version"`  // MUST be "0.3"
    Document      string             `json:"document"`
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
    SchemaVersion string                `json:"schema_version"`  // MUST be "0.3"
    Document      string                `json:"document"`
    Claims        []ClaimManifestEntry  `json:"claims"`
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
    SchemaVersion string                   `json:"schema_version"`  // MUST be "0.3"
    Document      string                   `json:"document"`
    Relations     []RelationManifestEntry  `json:"relations"`
}

// RelationManifestEntry is a reference to a relation (ID + chunk ID + claim ID only, NO content)
type RelationManifestEntry struct {
    RelationID string `json:"relation_id"`
    ChunkID    string `json:"chunk_id"`
    ClaimID    string `json:"claim_id"`
}

// Constants
const (
    SchemaVersion = "0.3"
    DefaultChunkSize = 3500 // tokens
)
```

**Key Changes from v1.0:**

1. **Per-chunk artifacts now include schema_version:**
   - `ClaimsArray` wraps `[]Claim` with schema_version
   - `RelationsArray` wraps `[]Relation` with schema_version
   - This satisfies Section 13.1 requirement

2. **Document manifests are now indexes only:**
   - `DocumentChunks` contains `ChunkManifestEntry` (ID + offsets, NO content)
   - `DocumentClaims` contains `ClaimManifestEntry` (IDs only, NO claim_text/evidence)
   - `DocumentRelations` contains `RelationManifestEntry` (IDs only, NO subject/verb/object)

3. **Explicit schema_version in all structures:**
   - Every top-level JSON file includes `"schema_version": "0.3"`

**Acceptance Criteria:**
- [x] All structs defined with correct JSON tags
- [x] Schema version constant set to "0.3"
- [x] Structs match spec Section 9.1, 10, and 13.1
- [x] Manifest structs contain only IDs and metadata, not full content
- [x] Per-chunk arrays include schema_version wrapper

---

### Task 1.3: Chunking Engine

**File:** `internal/lorectl/chunk/chunk.go`

**Deliverables:**

```go
package chunk

import (
    "crypto/sha256"
    "encoding/hex"
    "fmt"
    "io"
    "os"
    "regexp"
    
    "npc_service/internal/lorectl/models"
)

var chunkIDRegex = regexp.MustCompile(`^[0-9a-f]{16}$`)

// ChunkDocument splits a document into chunks with deterministic IDs
// Spec reference: Section 1.1, 1.2
func ChunkDocument(path string, maxTokens int) ([]models.Chunk, error) {
    // Read file
    content, err := os.ReadFile(path)
    if err != nil {
        return nil, fmt.Errorf("read file: %w", err)
    }
    
    // Split into chunks (paragraph-based for now)
    chunks := splitByParagraphs(string(content), maxTokens)
    
    // Assign deterministic IDs
    result := make([]models.Chunk, len(chunks))
    byteOffset := 0
    tokenOffset := 0
    
    for i, chunkContent := range chunks {
        chunkID := ComputeChunkID(chunkContent)
        
        // Validate chunk ID format (Invariant 1)
        if !chunkIDRegex.MatchString(chunkID) {
            return nil, fmt.Errorf("invalid chunk ID format: %s", chunkID)
        }
        
        tokenCount := estimateTokens(chunkContent)
        
        result[i] = models.Chunk{
            ChunkID:      chunkID,
            Content:      chunkContent,
            OffsetBytes:  byteOffset,
            OffsetTokens: tokenOffset,
            LengthTokens: tokenCount,
        }
        
        byteOffset += len(chunkContent)
        tokenOffset += tokenCount
    }
    
    return result, nil
}

// ComputeChunkID generates deterministic 64-bit ID
// Spec reference: Section 1.2
// Invariant: sha256(chunk_content)[0:8] → 16 hex chars
func ComputeChunkID(content string) string {
    hash := sha256.Sum256([]byte(content))
    return hex.EncodeToString(hash[:8])
}

// ValidateChunkID checks if a chunk ID matches the expected format
func ValidateChunkID(chunkID string) error {
    if !chunkIDRegex.MatchString(chunkID) {
        return fmt.Errorf("invalid chunk ID format: %s (expected 16 hex chars)", chunkID)
    }
    return nil
}

// splitByParagraphs implements paragraph-based chunking
// Spec reference: Section 18.1
func splitByParagraphs(content string, maxTokens int) []string {
    // Implementation: split on double newlines, respect maxTokens
    // TODO: Implement paragraph-aware splitting
    return []string{content} // Placeholder
}

// estimateTokens provides rough token count
// Note: This is tokenizer-agnostic per Section 18.1
func estimateTokens(content string) int {
    // Rough estimate: 1 token ≈ 4 characters
    return len(content) / 4
}
```

**Acceptance Criteria:**
- [x] `ComputeChunkID` produces 16-character hex strings
- [x] Chunk IDs are deterministic (same input → same ID)
- [x] Chunk ID validation enforces format
- [x] Byte offsets computed correctly
- [x] Token estimates reasonable (within 20% of actual)
- [ ] Tests pass with 100% coverage

---

### Task 1.4: Workspace Management

**File:** `internal/lorectl/workspace/workspace.go`

**Deliverables:**

```go
package workspace

import (
    "encoding/json"
    "fmt"
    "os"
    "path/filepath"
    
    "npc_service/internal/lorectl/models"
)

const (
    WorkspaceDir = "workspace"
    ChunksDir    = "workspace/chunks"
)

// InitWorkspace creates workspace directory structure
func InitWorkspace() error {
    if err := os.MkdirAll(ChunksDir, 0755); err != nil {
        return fmt.Errorf("create workspace: %w", err)
    }
    return nil
}

// WriteChunkMetadata writes Phase 0 output (<chunk_id>.json)
// Spec reference: Section 14.1, 13.1
func WriteChunkMetadata(meta *models.ChunkMetadata) error {
    // Ensure schema_version is set
    if meta.SchemaVersion != models.SchemaVersion {
        return fmt.Errorf("invalid schema version: %s (expected %s)", meta.SchemaVersion, models.SchemaVersion)
    }
    
    path := filepath.Join(ChunksDir, meta.ChunkID+".json")
    return writeJSON(path, meta)
}

// WriteClaims writes Phase 1 output (<chunk_id>_claims.json)
// Spec reference: Section 10.2, 13.1
// NOTE: Wraps claims in ClaimsArray with schema_version
func WriteClaims(chunkID string, claims []models.Claim) error {
    wrapper := models.ClaimsArray{
        SchemaVersion: models.SchemaVersion,
        Claims:        claims,
    }
    
    path := filepath.Join(ChunksDir, chunkID+"_claims.json")
    return writeJSON(path, wrapper)
}

// WriteRelations writes Phase 2 output (<chunk_id>_relations.json)
// Spec reference: Section 10.3, 13.1
// NOTE: Wraps relations in RelationsArray with schema_version
func WriteRelations(chunkID string, relations []models.Relation) error {
    wrapper := models.RelationsArray{
        SchemaVersion: models.SchemaVersion,
        Relations:     relations,
    }
    
    path := filepath.Join(ChunksDir, chunkID+"_relations.json")
    return writeJSON(path, wrapper)
}

// WriteDocumentClaims writes merged claims manifest (file.claims.json)
// Spec reference: Section 13.1
// NOTE: This is a MANIFEST (index), not a content store
func WriteDocumentClaims(doc *models.DocumentClaims) error {
    if doc.SchemaVersion != models.SchemaVersion {
        return fmt.Errorf("invalid schema version: %s (expected %s)", doc.SchemaVersion, models.SchemaVersion)
    }
    
    path := filepath.Join(WorkspaceDir, "file.claims.json")
    return writeJSON(path, doc)
}

// WriteDocumentRelations writes merged relations manifest (file.relations.json)
// Spec reference: Section 13.1
// NOTE: This is a MANIFEST (index), not a content store
func WriteDocumentRelations(doc *models.DocumentRelations) error {
    if doc.SchemaVersion != models.SchemaVersion {
        return fmt.Errorf("invalid schema version: %s (expected %s)", doc.SchemaVersion, models.SchemaVersion)
    }
    
    path := filepath.Join(WorkspaceDir, "file.relations.json")
    return writeJSON(path, doc)
}

// WriteDocumentChunks writes chunks manifest (file.chunks.json)
// Spec reference: Section 13.1
// NOTE: This is a MANIFEST (index), not a content store
func WriteDocumentChunks(doc *models.DocumentChunks) error {
    if doc.SchemaVersion != models.SchemaVersion {
        return fmt.Errorf("invalid schema version: %s (expected %s)", doc.SchemaVersion, models.SchemaVersion)
    }
    
    path := filepath.Join(WorkspaceDir, "file.chunks.json")
    return writeJSON(path, doc)
}

// ReadChunkMetadata reads Phase 0 output
func ReadChunkMetadata(chunkID string) (*models.ChunkMetadata, error) {
    path := filepath.Join(ChunksDir, chunkID+".json")
    var meta models.ChunkMetadata
    if err := readJSON(path, &meta); err != nil {
        return nil, err
    }
    
    // Validate schema version
    if meta.SchemaVersion != models.SchemaVersion {
        return nil, fmt.Errorf("invalid schema version: %s (expected %s)", meta.SchemaVersion, models.SchemaVersion)
    }
    
    return &meta, nil
}

// ReadClaims reads Phase 1 output
func ReadClaims(chunkID string) ([]models.Claim, error) {
    path := filepath.Join(ChunksDir, chunkID+"_claims.json")
    var wrapper models.ClaimsArray
    if err := readJSON(path, &wrapper); err != nil {
        return nil, err
    }
    
    // Validate schema version
    if wrapper.SchemaVersion != models.SchemaVersion {
        return nil, fmt.Errorf("invalid schema version: %s (expected %s)", wrapper.SchemaVersion, models.SchemaVersion)
    }
    
    return wrapper.Claims, nil
}

// ReadRelations reads Phase 2 output
func ReadRelations(chunkID string) ([]models.Relation, error) {
    path := filepath.Join(ChunksDir, chunkID+"_relations.json")
    var wrapper models.RelationsArray
    if err := readJSON(path, &wrapper); err != nil {
        return nil, err
    }
    
    // Validate schema version
    if wrapper.SchemaVersion != models.SchemaVersion {
        return nil, fmt.Errorf("invalid schema version: %s (expected %s)", wrapper.SchemaVersion, models.SchemaVersion)
    }
    
    return wrapper.Relations, nil
}

// ChunkExists checks if chunk metadata exists
func ChunkExists(chunkID string) bool {
    path := filepath.Join(ChunksDir, chunkID+".json")
    _, err := os.Stat(path)
    return err == nil
}

// ClaimsExist checks if claims file exists
func ClaimsExist(chunkID string) bool {
    path := filepath.Join(ChunksDir, chunkID+"_claims.json")
    _, err := os.Stat(path)
    return err == nil
}

// RelationsExist checks if relations file exists
func RelationsExist(chunkID string) bool {
    path := filepath.Join(ChunksDir, chunkID+"_relations.json")
    _, err := os.Stat(path)
    return err == nil
}

// writeJSON atomically writes JSON to file
func writeJSON(path string, v interface{}) error {
    // Write to temp file first
    tmpPath := path + ".tmp"
    f, err := os.Create(tmpPath)
    if err != nil {
        return fmt.Errorf("create temp file: %w", err)
    }
    
    enc := json.NewEncoder(f)
    enc.SetIndent("", "  ")
    if err := enc.Encode(v); err != nil {
        f.Close()
        os.Remove(tmpPath)
        return fmt.Errorf("encode json: %w", err)
    }
    
    if err := f.Close(); err != nil {
        os.Remove(tmpPath)
        return fmt.Errorf("close temp file: %w", err)
    }
    
    // Atomic rename
    if err := os.Rename(tmpPath, path); err != nil {
        os.Remove(tmpPath)
        return fmt.Errorf("rename temp file: %w", err)
    }
    
    return nil
}

// readJSON reads and parses JSON file
func readJSON(path string, v interface{}) error {
    data, err := os.ReadFile(path)
    if err != nil {
        return fmt.Errorf("read file: %w", err)
    }
    
    if err := json.Unmarshal(data, v); err != nil {
        return fmt.Errorf("parse json: %w", err)
    }
    
    return nil
}
```

**Key Changes from v1.0:**

1. **Schema version validation on all reads/writes**
2. **Per-chunk claims/relations wrapped in arrays with schema_version**
3. **Document manifests validated for schema_version**

**Acceptance Criteria:**
- [x] Workspace directory created on init
- [x] All write operations atomic (temp file + rename)
- [x] Read operations handle missing files gracefully
- [x] Schema version validated on all reads/writes
- [x] Existence checks work correctly
- [x] JSON formatting consistent (2-space indent)

---

## M2: Phase 0 with LLM Integration

### Task 2.1: LLM Client Interface

**File:** `internal/lorectl/llm/client.go`

**Deliverables:**

```go
package llm

import (
    "bytes"
    "context"
    "encoding/json"
    "fmt"
    "io"
    "net/http"
    "time"
)

// Client represents an LLM backend client
type Client struct {
    BaseURL    string
    Model      string
    APIKey     string
    HTTPClient *http.Client
}

// Config holds LLM configuration
type Config struct {
    BaseURL string
    Model   string
    APIKey  string
    Timeout time.Duration
}

// NewClient creates a new LLM client
func NewClient(cfg Config) *Client {
    if cfg.Timeout == 0 {
        cfg.Timeout = 60 * time.Second
    }
    
    return &Client{
        BaseURL: cfg.BaseURL,
        Model:   cfg.Model,
        APIKey:  cfg.APIKey,
        HTTPClient: &http.Client{
            Timeout: cfg.Timeout,
        },
    }
}

// GenerateRequest represents an LLM generation request
type GenerateRequest struct {
    Model       string  `json:"model"`
    Prompt      string  `json:"prompt"`
    Temperature float64 `json:"temperature"`
    TopP        float64 `json:"top_p"`
    MaxTokens   int     `json:"max_tokens,omitempty"`
}

// GenerateResponse represents an LLM generation response
type GenerateResponse struct {
    Text   string `json:"text"`
    Model  string `json:"model"`
    Tokens int    `json:"tokens"`
}

// Generate sends a prompt to the LLM and returns the response
// Spec reference: Section 7.3 (temperature=0, top_p=1)
func (c *Client) Generate(ctx context.Context, prompt string) (string, error) {
    req := GenerateRequest{
        Model:       c.Model,
        Prompt:      prompt,
        Temperature: 0.0, // Deterministic
        TopP:        1.0,
        MaxTokens:   2000,
    }
    
    body, err := json.Marshal(req)
    if err != nil {
        return "", fmt.Errorf("marshal request: %w", err)
    }
    
    httpReq, err := http.NewRequestWithContext(ctx, "POST", c.BaseURL+"/generate", bytes.NewReader(body))
    if err != nil {
        return "", fmt.Errorf("create request: %w", err)
    }
    
    httpReq.Header.Set("Content-Type", "application/json")
    if c.APIKey != "" {
        httpReq.Header.Set("Authorization", "Bearer "+c.APIKey)
    }
    
    resp, err := c.HTTPClient.Do(httpReq)
    if err != nil {
        return "", fmt.Errorf("send request: %w", err)
    }
    defer resp.Body.Close()
    
    if resp.StatusCode != http.StatusOK {
        body, _ := io.ReadAll(resp.Body)
        return "", fmt.Errorf("LLM error %d: %s", resp.StatusCode, string(body))
    }
    
    var genResp GenerateResponse
    if err := json.NewDecoder(resp.Body).Decode(&genResp); err != nil {
        return "", fmt.Errorf("decode response: %w", err)
    }
    
    return genResp.Text, nil
}

// MockClient provides a mock LLM for testing
type MockClient struct {
    Responses map[string]string // prompt prefix -> response
}

// Generate returns a canned response for testing
func (m *MockClient) Generate(ctx context.Context, prompt string) (string, error) {
    // Match by prompt prefix
    for prefix, response := range m.Responses {
        if len(prompt) >= len(prefix) && prompt[:len(prefix)] == prefix {
            return response, nil
        }
    }
    return "", fmt.Errorf("no mock response for prompt")
}
```

**Acceptance Criteria:**
- [x] Client supports OpenAI-compatible API
- [x] Temperature fixed at 0.0 for determinism
- [x] Context cancellation supported
- [x] Mock client available for testing
- [x] Error handling includes HTTP status codes

---

### Task 2.2: Phase 0 Implementation

**File:** `internal/lorectl/phase0/phase0.go`

**Deliverables:**

```go
package phase0

import (
    "context"
    "fmt"
    "strconv"
    "strings"
    
    "npc_service/internal/lorectl/models"
)

// LLMClient interface for dependency injection
type LLMClient interface {
    Generate(ctx context.Context, prompt string) (string, error)
}

// Phase0Prompt is the full Phase 0 LLM prompt
// Spec reference: Appendix A
const Phase0Prompt = `ABSOLUTE RULES — DO NOT BREAK:
- Do NOT extract information
- Do NOT summarize the text
- Do NOT list or restate any facts from the text
- Do NOT rewrite or paraphrase content
- Do NOT classify or describe the document
- Do NOT provide examples from the text
- Do NOT include quotes from the text
- Do NOT offer analysis beyond the required fields
- Do NOT infer meaning
- Do NOT interpret lists or fragments as claims
- Do NOT treat names bullets or descriptors as factual statements if they lack verbs

OUTPUT FORMAT REQUIREMENTS — DO NOT BREAK:
- Each field must be on its own line
- Never include commas
- Never include quotes
- Never place multiple fields on the same line
- The reason must be less than 12 words
- The reason must not contain punctuation of any kind
- Output must contain EXACTLY three lines and NOTHING else

eligible_for_extraction: true
reason: <short reason under 12 words>
confidence: <integer 0-100>

---
<document>
%s
</document>`

// RunPhase0 executes Phase 0 on a chunk
// Spec reference: Section 3 (Phase 0)
func RunPhase0(ctx context.Context, client LLMClient, chunk models.Chunk) (*models.ChunkMetadata, error) {
    prompt := fmt.Sprintf(Phase0Prompt, chunk.Content)
    
    raw, err := client.Generate(ctx, prompt)
    if err != nil {
        return nil, fmt.Errorf("LLM generate: %w", err)
    }
    
    meta, err := ParsePhase0Output(raw, chunk)
    if err != nil {
        return nil, fmt.Errorf("parse output: %w", err)
    }
    
    return meta, nil
}

// ParsePhase0Output parses Phase 0 LLM output
// Spec reference: Section 3 (Phase 0 Output Format)
func ParsePhase0Output(raw string, chunk models.Chunk) (*models.ChunkMetadata, error) {
    lines := strings.Split(strings.TrimSpace(raw), "\n")
    
    // Filter empty lines
    var nonEmpty []string
    for _, line := range lines {
        if strings.TrimSpace(line) != "" {
            nonEmpty = append(nonEmpty, strings.TrimSpace(line))
        }
    }
    
    if len(nonEmpty) != 3 {
        return nil, fmt.Errorf("expected 3 lines, got %d", len(nonEmpty))
    }
    
    // Parse eligible_for_extraction
    eligible, err := parseField(nonEmpty[0], "eligible_for_extraction")
    if err != nil {
        return nil, err
    }
    eligibleBool := eligible == "true"
    
    // Parse reason
    reason, err := parseField(nonEmpty[1], "reason")
    if err != nil {
        return nil, err
    }
    
    // Truncate reason if too long (Section 18.4)
    words := strings.Fields(reason)
    if len(words) > 12 {
        reason = strings.Join(words[:12], " ")
    }
    
    // Parse confidence
    confidenceStr, err := parseField(nonEmpty[2], "confidence")
    if err != nil {
        return nil, err
    }
    confidence, err := strconv.Atoi(confidenceStr)
    if err != nil {
        return nil, fmt.Errorf("parse confidence: %w", err)
    }
    if confidence < 0 || confidence > 100 {
        return nil, fmt.Errorf("confidence out of range: %d", confidence)
    }
    
    return &models.ChunkMetadata{
        SchemaVersion:         models.SchemaVersion,
        ChunkID:               chunk.ChunkID,
        EligibleForExtraction: eligibleBool,
        Reason:                reason,
        Confidence:            confidence,
        OffsetBytes:           chunk.OffsetBytes,
        OffsetTokens:          chunk.OffsetTokens,
        LengthTokens:          chunk.LengthTokens,
    }, nil
}

// parseField extracts value from "key: value" line
func parseField(line, expectedKey string) (string, error) {
    parts := strings.SplitN(line, ":", 2)
    if len(parts) != 2 {
        return "", fmt.Errorf("invalid line format: %s", line)
    }
    
    key := strings.TrimSpace(parts[0])
    value := strings.TrimSpace(parts[1])
    
    if key != expectedKey {
        return "", fmt.Errorf("expected key %s, got %s", expectedKey, key)
    }
    
    return value, nil
}
```

### Task 2.3: Phase 0 Error Handling

**Error Handling Rules for Phase 0:**

1. **Malformed Output (Exit Code 4):**
   - Missing `eligible_for_extraction` field → Exit 4
   - Missing `reason` field → Exit 4
   - Missing `confidence` field → Exit 4
   - Wrong number of lines (not exactly 3) → Exit 4
   - Invalid field format (missing colon) → Exit 4

2. **Invalid Confidence Value (Exit Code 4):**
   - Confidence < 0 → Exit 4
   - Confidence > 100 → Exit 4
   - Confidence not an integer → Exit 4

3. **Reason Too Long (Truncate, No Error):**
   - If reason > 12 words, truncate to first 12 words
   - Log warning: `"Reason truncated to 12 words"`
   - Continue processing (do not exit)

4. **LLM Connection Error (Exit Code 1):**
   - HTTP timeout → Exit 1
   - Network error → Exit 1
   - LLM API error (non-200 status) → Exit 1

**Implementation:**

Add to `phase0.go`:

```go
// ValidatePhase0Output validates parsed Phase 0 output
func ValidatePhase0Output(meta *models.ChunkMetadata) error {
    if meta.SchemaVersion != models.SchemaVersion {
        return fmt.Errorf("invalid schema version: %s", meta.SchemaVersion)
    }
    
    if meta.ChunkID == "" {
        return fmt.Errorf("missing chunk_id")
    }
    
    if meta.Confidence < 0 || meta.Confidence > 100 {
        return fmt.Errorf("confidence out of range: %d", meta.Confidence)
    }
    
    if meta.Reason == "" {
        return fmt.Errorf("missing reason")
    }
    
    return nil
}
```

**Acceptance Criteria:**
- [x] Phase 0 prompt matches Appendix A exactly
- [x] Parser handles all valid formats
- [x] Reason truncation works (>12 words)
- [x] Confidence validation (0-100)
- [x] Tests cover all edge cases
- [x] Exit code 4 on malformed output
- [x] Clear error messages for each failure mode

---

## M3: Phase 1 Claims Extraction

### Task 3.1: Phase 1 Implementation

**File:** `internal/lorectl/phase1/phase1.go`

**Deliverables:**

```go
package phase1

import (
    "context"
    "crypto/sha256"
    "encoding/hex"
    "fmt"
    "log"
    "regexp"
    "strings"
    
    "npc_service/internal/lorectl/models"
)

// LLMClient interface for dependency injection
type LLMClient interface {
    Generate(ctx context.Context, prompt string) (string, error)
}

var claimIDRegex = regexp.MustCompile(`^[0-9a-f]{16}$`)

// Phase1Prompt is the full Phase 1 LLM prompt
// Spec reference: Appendix B + Section 19.1
const Phase1Prompt = `Your task: Read the provided text and extract ONLY statements that are explicitly present in the text.
Do NOT infer, interpret, summarize, or add missing information.

Output MUST follow this exact format:

CLAIMS:
- <claim text> | <verbatim substring from the text that supports the claim> | <full original sentence>
- <claim text> | <verbatim substring from the text that supports the claim> | <full original sentence>

RULES:
1. Only extract claims explicitly present in the text.
2. Evidence must be a direct substring copied from the text.
3. Full sentence must be the complete sentence containing the evidence.
4. If the text provides no claims, return CLAIMS: with no bullets.
5. Use bullet lists exactly as shown. No numbering.
6. Do not output ANY text outside the specified format.
7. Do not add explanations, apologies, or commentary.
8. Do not infer missing subjects, verbs, or objects. Use only what appears in the text.
9. Split multi-fact sentences into multiple bullet points.

For each claim, include the full original sentence containing the evidence.
Format:
CLAIMS:
- <claim> | <evidence> | <full sentence>

---
<document>
%s
</document>`

// RunPhase1 executes Phase 1 on a chunk
// Spec reference: Section 3 (Phase 1)
func RunPhase1(ctx context.Context, client LLMClient, chunk models.Chunk) ([]models.Claim, error) {
    prompt := fmt.Sprintf(Phase1Prompt, chunk.Content)
    
    raw, err := client.Generate(ctx, prompt)
    if err != nil {
        return nil, fmt.Errorf("LLM generate: %w", err)
    }
    
    claims, err := ParseClaimsOutput(raw, chunk)
    if err != nil {
        return nil, fmt.Errorf("parse output: %w", err)
    }
    
    return claims, nil
}

// ParseClaimsOutput parses Phase 1 LLM output
// Spec reference: Section 3 (Phase 1), Section 19.2
func ParseClaimsOutput(raw string, chunk models.Chunk) ([]models.Claim, error) {
    lines := strings.Split(raw, "\n")
    
    // Find CLAIMS: section
    claimsStart := -1
    for i, line := range lines {
        if strings.TrimSpace(line) == "CLAIMS:" {
            claimsStart = i
            break
        }
    }
    
    if claimsStart == -1 {
        return nil, fmt.Errorf("CLAIMS: section not found")
    }
    
    // Parse claim lines
    var claims []models.Claim
    for i := claimsStart + 1; i < len(lines); i++ {
        line := strings.TrimSpace(lines[i])
        
        // Skip empty lines
        if line == "" {
            continue
        }
        
        // Stop at next section
        if strings.HasSuffix(line, ":") {
            break
        }
        
        // Parse claim line
        if !strings.HasPrefix(line, "- ") {
            return nil, fmt.Errorf("invalid claim line (missing bullet): %s", line)
        }
        
        claim, err := parseClaimLine(line[2:], chunk)
        if err != nil {
            return nil, fmt.Errorf("parse claim line: %w", err)
        }
        
        claims = append(claims, claim)
    }
    
    return claims, nil
}

// parseClaimLine parses a single claim line
// Format: <claim> | <evidence> | <full sentence>
func parseClaimLine(line string, chunk models.Chunk) (models.Claim, error) {
    parts := strings.Split(line, "|")
    if len(parts) != 3 {
        return models.Claim{}, fmt.Errorf("expected 3 parts, got %d", len(parts))
    }
    
    claimText := strings.TrimSpace(parts[0])
    evidence := strings.TrimSpace(parts[1])
    fullSentence := strings.TrimSpace(parts[2])
    
    if claimText == "" {
        return models.Claim{}, fmt.Errorf("empty claim_text in claim line")
    }
    
    if evidence == "" {
        return models.Claim{}, fmt.Errorf("empty evidence in claim line")
    }
    
    if fullSentence == "" {
        return models.Claim{}, fmt.Errorf("empty full_sentence in claim line")
    }
    
    // Compute byte offsets (Section 19.2, 19.3)
    // CRITICAL: Offsets are NEVER provided by LLM; always computed in Go
    offsetStart, offsetEnd, err := findEvidenceOffsets(chunk.Content, evidence, fullSentence)
    if err != nil {
        return models.Claim{}, fmt.Errorf("find evidence offsets: %w", err)
    }
    
    // Compute deterministic claim ID (Section 18.2, 19.4)
    claimID := computeClaimID(claimText, offsetStart, offsetEnd)
    
    // Validate claim ID format (Invariant 2)
    if !claimIDRegex.MatchString(claimID) {
        return models.Claim{}, fmt.Errorf("invalid claim ID format: %s", claimID)
    }
    
    return models.Claim{
        ClaimID:          claimID,
        ChunkID:          chunk.ChunkID,
        ClaimText:        claimText,
        Evidence:         evidence,
        OffsetStartBytes: offsetStart,
        OffsetEndBytes:   offsetEnd,
        FullSentence:     fullSentence,
        NounNameHint:     "", // TODO: Implement noun hint resolution
    }, nil
}

// findEvidenceOffsets locates evidence in chunk content
// Spec reference: Section 19.2, 19.3
// CRITICAL: This implements the Offset Computation Algorithm
func findEvidenceOffsets(content, evidence, fullSentence string) (int, int, error) {
    // Step 1: Try to find full_sentence first (for disambiguation)
    if fullSentence != "" {
        sentenceIdx := strings.Index(content, fullSentence)
        
        if sentenceIdx != -1 {
            // Step 2: Search for evidence within the sentence
            sentenceContent := content[sentenceIdx : sentenceIdx+len(fullSentence)]
            evidenceIdx := strings.Index(sentenceContent, evidence)
            
            if evidenceIdx != -1 {
                offsetStart := sentenceIdx + evidenceIdx
                offsetEnd := offsetStart + len(evidence)
                return offsetStart, offsetEnd, nil
            } else {
                // Evidence not found in sentence (LLM error)
                log.Printf("WARNING: Evidence not found in full_sentence, falling back to direct chunk search")
                // Fall through to direct search
            }
        }
        // If sentence not found, fall through to direct search
    }
    
    // Step 3: Fallback to direct evidence search in chunk
    evidenceIdx := strings.Index(content, evidence)
    
    if evidenceIdx == -1 {
        return 0, 0, fmt.Errorf("evidence not found in chunk: %s", evidence)
    }
    
    // Step 4: Check for multiple occurrences (ambiguity warning)
    secondOccurrence := strings.Index(content[evidenceIdx+1:], evidence)
    
    if secondOccurrence != -1 {
        log.Printf("WARNING: Evidence appears multiple times in chunk; using first occurrence at offset %d", evidenceIdx)
    }
    
    offsetStart := evidenceIdx
    offsetEnd := offsetStart + len(evidence)
    return offsetStart, offsetEnd, nil
}

// computeClaimID generates deterministic claim ID
// Spec reference: Section 18.2, 19.4
// Invariant: sha256(claim_text + offset_start + offset_end)[0:8] → 16 hex chars
func computeClaimID(claimText string, offsetStart, offsetEnd int) string {
    // Hash: sha256(claim_text + offset_start + offset_end)[0:16]
    data := fmt.Sprintf("%s%d%d", claimText, offsetStart, offsetEnd)
    hash := sha256.Sum256([]byte(data))
    return hex.EncodeToString(hash[:8]) // 16 hex chars = 8 bytes
}
```

### Task 3.2: Phase 1 Error Handling

**Error Handling Rules for Phase 1:**

1. **Malformed Output (Exit Code 5):**
   - Missing `CLAIMS:` section → Exit 5
   - Invalid claim line format (not 3 parts separated by `|`) → Exit 5
   - Missing bullet prefix (`- `) → Exit 5
   - Empty `claim_text` field → Exit 5
   - Empty `evidence` field → Exit 5
   - Empty `full_sentence` field → Exit 5

2. **Evidence Not Found in Chunk (Exit Code 5):**
   - Evidence substring not found in chunk buffer → Exit 5
   - Log error: `"Evidence not found in chunk: <evidence>"`
   - Do NOT write partial output

3. **Evidence Not Found in Full Sentence (Warning, Fallback):**
   - Evidence not found in full_sentence → Log warning
   - Log: `"Evidence not found in full_sentence, falling back to direct chunk search"`
   - Continue with direct chunk search

4. **Multiple Occurrences of Evidence (Warning, Use First):**
   - Evidence appears multiple times in chunk → Log warning
   - Log: `"Evidence appears multiple times in chunk; using first occurrence at offset <offset>"`
   - Use first occurrence (deterministic)

5. **Invalid Claim ID Format (Exit Code 5):**
   - Claim ID does not match `^[0-9a-f]{16}$` → Exit 5

6. **Zero Claims (Write Empty Array):**
   - If LLM outputs `CLAIMS:` with no bullets → Write `{"schema_version": "0.3", "claims": []}`
   - Do NOT skip file creation
   - This is valid output per Invariant 7

**Implementation:**

Add to `phase1.go`:

```go
// ValidateClaim validates a single claim
func ValidateClaim(claim models.Claim) error {
    if !claimIDRegex.MatchString(claim.ClaimID) {
        return fmt.Errorf("invalid claim_id format: %s", claim.ClaimID)
    }
    
    if claim.ChunkID == "" {
        return fmt.Errorf("missing chunk_id")
    }
    
    if claim.ClaimText == "" {
        return fmt.Errorf("missing claim_text")
    }
    
    if claim.Evidence == "" {
        return fmt.Errorf("missing evidence")
    }
    
    if claim.FullSentence == "" {
        return fmt.Errorf("missing full_sentence")
    }
    
    if claim.OffsetStartBytes < 0 || claim.OffsetEndBytes <= claim.OffsetStartBytes {
        return fmt.Errorf("invalid byte offsets: [%d, %d)", claim.OffsetStartBytes, claim.OffsetEndBytes)
    }
    
    return nil
}
```

**Acceptance Criteria:**
- [x] Phase 1 prompt matches Appendix B + Section 19.1
- [x] Parser handles 3-part claim format
- [x] Byte offsets computed in Go (not LLM)
- [x] Offset computation follows algorithm exactly
- [x] Claim IDs are 16 hex chars (64 bits)
- [x] Claim IDs deterministic
- [x] Zero-claim handling writes empty array with schema_version
- [x] Tests cover all edge cases
- [x] Exit code 5 on malformed output
- [x] Clear error messages for each failure mode

---

## M4: Phase 2 Relation Extraction

### Task 4.1: Phase 2 Implementation

**File:** `internal/lorectl/phase2/phase2.go`

**Deliverables:**

```go
package phase2

import (
    "context"
    "fmt"
    "log"
    "regexp"
    "strings"
    
    "npc_service/internal/lorectl/models"
)

// LLMClient interface for dependency injection
type LLMClient interface {
    Generate(ctx context.Context, prompt string) (string, error)
}

var relationIDRegex = regexp.MustCompile(`^[0-9a-f]{16}_\d{4}$`)

// Phase2Prompt is the full Phase 2 LLM prompt
// Spec reference: Appendix C + Section 19.2
const Phase2Prompt = `You are a relation extraction engine.

Input:
A list of CLAIMS and a list of EVIDENCE strings.
Only use these inputs. Do NOT reference the original text.

Your task:
Extract ONLY relations that are explicitly supported by the provided EVIDENCE.

A relation is a triple:
<subject> <verb> <object>

Rules:
1. Subjects, verbs, and objects MUST be copied exactly as words that appear in the EVIDENCE or CLAIMS.
2. Do NOT invent names, verbs, entities, or actions.
3. If the EVIDENCE contains no action or no subject/object pairing, do NOT force a relation.
4. Use BE-verbs ("is", "are", "was", "were") ONLY when the evidence contains them.
5. Every relation MUST reference the specific EVIDENCE line that supports it.
6. You MUST output relations in this exact format:

<subject> | <verb> | <object> || "<verbatim substring>"

7. Do not output CLAIMS.
8. Do not output EVIDENCE.
9. Do not summarize.
10. Do not add commentary.
11. You MUST output the raw evidence string exactly as it appears in the text.
12. You MUST NOT output byte offsets.

If no relations exist, output:

RELATIONS:

---
CLAIMS:
%s

EVIDENCE:
%s
`

// RunPhase2 executes Phase 2 on a chunk's claims
// Spec reference: Section 3 (Phase 2)
func RunPhase2(ctx context.Context, client LLMClient, chunk models.Chunk, claims []models.Claim) ([]models.Relation, error) {
    // Build claims and evidence sections
    claimsSection := buildClaimsSection(claims)
    evidenceSection := buildEvidenceSection(claims)
    
    prompt := fmt.Sprintf(Phase2Prompt, claimsSection, evidenceSection)
    
    raw, err := client.Generate(ctx, prompt)
    if err != nil {
        return nil, fmt.Errorf("LLM generate: %w", err)
    }
    
    relations, err := ParseRelationsOutput(raw, chunk)
    if err != nil {
        return nil, fmt.Errorf("parse output: %w", err)
    }
    
    // Assign relations to claims (Section 3.1)
    relations, err = AssignRelations(chunk.ChunkID, relations, claims)
    if err != nil {
        return nil, fmt.Errorf("assign relations: %w", err)
    }
    
    return relations, nil
}

// buildClaimsSection formats claims for LLM prompt
func buildClaimsSection(claims []models.Claim) string {
    var lines []string
    for _, claim := range claims {
        lines = append(lines, fmt.Sprintf("- %s", claim.ClaimText))
    }
    return strings.Join(lines, "\n")
}

// buildEvidenceSection formats evidence for LLM prompt
func buildEvidenceSection(claims []models.Claim) string {
    var lines []string
    for _, claim := range claims {
        lines = append(lines, fmt.Sprintf("- %s", claim.Evidence))
    }
    return strings.Join(lines, "\n")
}

// ParseRelationsOutput parses Phase 2 LLM output
// Spec reference: Section 3 (Phase 2)
func ParseRelationsOutput(raw string, chunk models.Chunk) ([]models.Relation, error) {
    lines := strings.Split(raw, "\n")
    
    // Find RELATIONS: section
    relationsStart := -1
    for i, line := range lines {
        if strings.TrimSpace(line) == "RELATIONS:" {
            relationsStart = i
            break
        }
    }
    
    if relationsStart == -1 {
        return nil, fmt.Errorf("RELATIONS: section not found")
    }
    
    // Parse relation lines
    var relations []models.Relation
    for i := relationsStart + 1; i < len(lines); i++ {
        line := strings.TrimSpace(lines[i])
        
        // Skip empty lines
        if line == "" {
            continue
        }
        
        // Stop at next section
        if strings.HasSuffix(line, ":") {
            break
        }
        
        // Parse relation line
        relation, err := parseRelationLine(line, chunk)
        if err != nil {
            return nil, fmt.Errorf("parse relation line: %w", err)
        }
        
        relations = append(relations, relation)
    }
    
    return relations, nil
}

// parseRelationLine parses a single relation line
// Format: <subject> | <verb> | <object> || "<evidence>"
func parseRelationLine(line string, chunk models.Chunk) (models.Relation, error) {
    // Split on ||
    parts := strings.Split(line, "||")
    if len(parts) != 2 {
        return models.Relation{}, fmt.Errorf("expected 2 parts (triple || evidence), got %d", len(parts))
    }
    
    triple := strings.TrimSpace(parts[0])
    evidence := strings.Trim(strings.TrimSpace(parts[1]), `"`)
    
    if evidence == "" {
        return models.Relation{}, fmt.Errorf("empty evidence in relation line")
    }
    
    // Split triple on |
    tripleParts := strings.Split(triple, "|")
    if len(tripleParts) != 3 {
        return models.Relation{}, fmt.Errorf("expected 3 parts in triple, got %d", len(tripleParts))
    }
    
    subject := strings.TrimSpace(tripleParts[0])
    verb := strings.TrimSpace(tripleParts[1])
    object := strings.TrimSpace(tripleParts[2])
    
    if subject == "" {
        return models.Relation{}, fmt.Errorf("empty subject in relation line")
    }
    
    if verb == "" {
        return models.Relation{}, fmt.Errorf("empty verb in relation line")
    }
    
    if object == "" {
        return models.Relation{}, fmt.Errorf("empty object in relation line")
    }
    
    // Compute byte offsets (Section 19.2)
    // CRITICAL: Offsets are NEVER provided by LLM; always computed in Go
    offsetStart, offsetEnd, err := findEvidenceOffsets(chunk.Content, evidence)
    if err != nil {
        return models.Relation{}, fmt.Errorf("find evidence offsets: %w", err)
    }
    
    return models.Relation{
        ChunkID:          chunk.ChunkID,
        Subject:          subject,
        Verb:             verb,
        Object:           object,
        Evidence:         evidence,
        OffsetStartBytes: offsetStart,
        OffsetEndBytes:   offsetEnd,
        // RelationID and ClaimID assigned later
    }, nil
}

// findEvidenceOffsets locates evidence in chunk content
// CRITICAL: This implements the Offset Computation Algorithm for Phase 2
func findEvidenceOffsets(content, evidence string) (int, int, error) {
    // Direct evidence search in chunk
    evidenceIdx := strings.Index(content, evidence)
    
    if evidenceIdx == -1 {
        return 0, 0, fmt.Errorf("evidence not found in chunk: %s", evidence)
    }
    
    // Check for multiple occurrences (ambiguity warning)
    secondOccurrence := strings.Index(content[evidenceIdx+1:], evidence)
    
    if secondOccurrence != -1 {
        log.Printf("WARNING: Evidence appears multiple times in chunk; using first occurrence at offset %d", evidenceIdx)
    }
    
    offsetStart := evidenceIdx
    offsetEnd := offsetStart + len(evidence)
    return offsetStart, offsetEnd, nil
}

// AssignRelations maps relations to claims deterministically
// Spec reference: Section 3.1, 13.5
func AssignRelations(chunkID string, relations []models.Relation, claims []models.Claim) ([]models.Relation, error) {
    // Assign relation IDs (ordinal, Section 21.2)
    for i := range relations {
        relations[i].RelationID = buildRelationID(chunkID, i)
        
        // Validate relation ID format (Invariant 3)
        if !relationIDRegex.MatchString(relations[i].RelationID) {
            return nil, fmt.Errorf("invalid relation ID format: %s", relations[i].RelationID)
        }
    }
    
    // Map relations to claims (Section 13.5)
    for i := range relations {
        claimID, err := findMatchingClaim(relations[i], claims)
        if err != nil {
            // Unassigned relation (Section 13.5.4)
            relations[i].ClaimID = fmt.Sprintf("%s_unassigned_%04d", chunkID, i)
            log.Printf("WARNING: Relation %s could not be mapped to any claim; marked as unassigned", relations[i].RelationID)
        } else {
            relations[i].ClaimID = claimID
        }
    }
    
    return relations, nil
}

// buildRelationID generates deterministic relation ID
// Spec reference: Section 21.2
// Invariant: <chunk_id>_<index> where index is 4-digit zero-padded
func buildRelationID(chunkID string, index int) string {
    return fmt.Sprintf("%s_%04d", chunkID, index)
}

// findMatchingClaim finds the claim that matches a relation's evidence
// Spec reference: Section 13.5
func findMatchingClaim(relation models.Relation, claims []models.Claim) (string, error) {
    // Rule 1: Chunk-local only (already enforced by caller)
    // Rule 2: Evidence-first matching
    // Rule 3: First match wins
    
    for _, claim := range claims {
        // Check if relation evidence is substring of claim evidence
        if strings.Contains(claim.Evidence, relation.Evidence) {
            return claim.ClaimID, nil
        }
        
        // Also check if relation evidence overlaps with claim byte range
        if relation.OffsetStartBytes >= claim.OffsetStartBytes &&
            relation.OffsetEndBytes <= claim.OffsetEndBytes {
            return claim.ClaimID, nil
        }
    }
    
    return "", fmt.Errorf("no matching claim found")
}
```

### Task 4.2: Phase 2 Error Handling

**Error Handling Rules for Phase 2:**

1. **Malformed Output (Exit Code 6):**
   - Missing `RELATIONS:` section → Exit 6
   - Invalid relation line format (not 2 parts separated by `||`) → Exit 6
   - Invalid triple format (not 3 parts separated by `|`) → Exit 6
   - Empty `subject` field → Exit 6
   - Empty `verb` field → Exit 6
   - Empty `object` field → Exit 6
   - Empty `evidence` field → Exit 6

2. **Evidence Not Found in Chunk (Exit Code 6):**
   - Evidence substring not found in chunk buffer → Exit 6
   - Log error: `"Evidence not found in chunk: <evidence>"`
   - Do NOT write partial output

3. **Multiple Occurrences of Evidence (Warning, Use First):**
   - Evidence appears multiple times in chunk → Log warning
   - Log: `"Evidence appears multiple times in chunk; using first occurrence at offset <offset>"`
   - Use first occurrence (deterministic)

4. **Invalid Relation ID Format (Exit Code 6):**
   - Relation ID does not match `^[0-9a-f]{16}_\d{4}$` → Exit 6

5. **Relation Cannot Be Mapped to Claim (Warning, Mark Unassigned):**
   - No matching claim found → Log warning
   - Log: `"Relation <relation_id> could not be mapped to any claim; marked as unassigned"`
   - Set `claim_id` to `<chunk_id>_unassigned_<index>`
   - Continue processing (do not exit)

6. **Zero Relations (Write Empty Array):**
   - If LLM outputs `RELATIONS:` with no lines → Write `{"schema_version": "0.3", "relations": []}`
   - Do NOT skip file creation
   - This is valid output per Invariant 7

**Implementation:**

Add to `phase2.go`:

```go
// ValidateRelation validates a single relation
func ValidateRelation(relation models.Relation) error {
    if !relationIDRegex.MatchString(relation.RelationID) {
        return fmt.Errorf("invalid relation_id format: %s", relation.RelationID)
    }
    
    if relation.ChunkID == "" {
        return fmt.Errorf("missing chunk_id")
    }
    
    if relation.ClaimID == "" {
        return fmt.Errorf("missing claim_id")
    }
    
    if relation.Subject == "" {
        return fmt.Errorf("missing subject")
    }
    
    if relation.Verb == "" {
        return fmt.Errorf("missing verb")
    }
    
    if relation.Object == "" {
        return fmt.Errorf("missing object")
    }
    
    if relation.Evidence == "" {
        return fmt.Errorf("missing evidence")
    }
    
    if relation.OffsetStartBytes < 0 || relation.OffsetEndBytes <= relation.OffsetStartBytes {
        return fmt.Errorf("invalid byte offsets: [%d, %d)", relation.OffsetStartBytes, relation.OffsetEndBytes)
    }
    
    return nil
}
```

**Acceptance Criteria:**
- [x] Phase 2 prompt matches Appendix C + Section 19.2
- [x] Parser handles triple || evidence format
- [x] Byte offsets computed in Go (not LLM)
- [x] Relation IDs are ordinal (chunk_id_0000)
- [x] Relation-to-claim mapping deterministic
- [x] Unassigned relations handled correctly
- [x] Zero-relation handling writes empty array with schema_version
- [x] Tests cover all edge cases
- [x] Exit code 6 on malformed output
- [x] Clear error messages for each failure mode

---

## M5: CLI Commands and Resume Logic

### Task 5.1: Resume Logic Implementation

**File:** `internal/lorectl/resume/resume.go`

**Deliverables:**

```go
package resume

import (
    "fmt"
    "log"
    
    "npc_service/internal/lorectl/models"
    "npc_service/internal/lorectl/workspace"
)

// ChunkStatus represents the processing status of a chunk
type ChunkStatus struct {
    ChunkID           string
    Phase0Complete    bool
    Phase1Complete    bool
    Phase2Complete    bool
    EligibleForPhase1 bool
    HasClaims         bool
}

// CheckChunkStatus determines what phases need to be run for a chunk
// Implements Invariant 8: Resume File-Checking Sequence
func CheckChunkStatus(chunkID string) (*ChunkStatus, error) {
    status := &ChunkStatus{
        ChunkID: chunkID,
    }
    
    // Step 1: Check Phase 0 (<chunk_id>.json)
    if workspace.ChunkExists(chunkID) {
        meta, err := workspace.ReadChunkMetadata(chunkID)
        if err != nil {
            // File exists but is corrupted/unreadable → Exit 2
            return nil, fmt.Errorf("Phase 0 file exists but is corrupted: %w", err)
        }
        
        status.Phase0Complete = true
        status.EligibleForPhase1 = meta.EligibleForExtraction
        
        // If not eligible, skip Phase 1 and Phase 2
        if !meta.EligibleForExtraction {
            log.Printf("Chunk %s not eligible for extraction (Phase 0 complete)", chunkID)
            return status, nil
        }
    } else {
        // Phase 0 not complete → need to run Phase 0, 1, 2
        return status, nil
    }
    
    // Step 2: Check Phase 1 (<chunk_id>_claims.json)
    if workspace.ClaimsExist(chunkID) {
        claims, err := workspace.ReadClaims(chunkID)
        if err != nil {
            // File exists but is corrupted/unreadable → Exit 2
            return nil, fmt.Errorf("Phase 1 file exists but is corrupted: %w", err)
        }
        
        status.Phase1Complete = true
        status.HasClaims = len(claims) > 0
        
        // If no claims, skip Phase 2
        if len(claims) == 0 {
            log.Printf("Chunk %s has zero claims (Phase 1 complete)", chunkID)
            return status, nil
        }
    } else {
        // Phase 1 not complete → need to run Phase 1, 2
        return status, nil
    }
    
    // Step 3: Check Phase 2 (<chunk_id>_relations.json)
    if workspace.RelationsExist(chunkID) {
        relations, err := workspace.ReadRelations(chunkID)
        if err != nil {
            // File exists but is corrupted/unreadable → Exit 2
            return nil, fmt.Errorf("Phase 2 file exists but is corrupted: %w", err)
        }
        
        status.Phase2Complete = true
        log.Printf("Chunk %s fully processed (%d relations)", chunkID, len(relations))
    } else {
        // Phase 2 not complete → need to run Phase 2 only
        return status, nil
    }
    
    return status, nil
}

// ShouldRunPhase0 determines if Phase 0 should be run
func (s *ChunkStatus) ShouldRunPhase0() bool {
    return !s.Phase0Complete
}

// ShouldRunPhase1 determines if Phase 1 should be run
func (s *ChunkStatus) ShouldRunPhase1() bool {
    return s.Phase0Complete && s.EligibleForPhase1 && !s.Phase1Complete
}

// ShouldRunPhase2 determines if Phase 2 should be run
func (s *ChunkStatus) ShouldRunPhase2() bool {
    return s.Phase1Complete && s.HasClaims && !s.Phase2Complete
}
```

**Resume Logic Rules:**

1. **File-Checking Sequence (Invariant 8):**
   - Check `<chunk_id>.json` first
   - If missing → Run Phase 0, 1, 2
   - If exists but corrupted → Exit 2
   - If exists and `eligible_for_extraction: false` → Skip Phase 1, 2
   - If exists and `eligible_for_extraction: true` → Check Phase 1

2. **Phase 1 Check:**
   - Check `<chunk_id>_claims.json`
   - If missing → Run Phase 1, 2
   - If exists but corrupted → Exit 2
   - If exists and empty (`claims: []`) → Skip Phase 2
   - If exists and non-empty → Check Phase 2

3. **Phase 2 Check:**
   - Check `<chunk_id>_relations.json`
   - If missing → Run Phase 2 only
   - If exists but corrupted → Exit 2
   - If exists → Chunk fully processed, skip

4. **Force Flag Behavior:**
   - If `--force` flag set, ignore all existing files
   - Reprocess all phases from scratch
   - Overwrite existing outputs

**Acceptance Criteria:**
- [x] Resume logic follows file-checking sequence exactly
- [x] Corrupted files detected and exit with code 2
- [x] Ineligible chunks skip Phase 1 and 2
- [x] Zero-claim chunks skip Phase 2
- [x] Force flag overrides all checks
- [x] Clear log messages for each decision

---

### Task 5.2: CLI Structure with Cobra

**File:** `cmd/lorectl/main.go`

**Deliverables:**

```go
package main

import (
    "context"
    "fmt"
    "log"
    "os"
    "time"
    
    "github.com/spf13/cobra"
    
    "npc_service/internal/lorectl/chunk"
    "npc_service/internal/lorectl/llm"
    "npc_service/internal/lorectl/models"
    "npc_service/internal/lorectl/phase0"
    "npc_service/internal/lorectl/phase1"
    "npc_service/internal/lorectl/phase2"
    "npc_service/internal/lorectl/resume"
    "npc_service/internal/lorectl/workspace"
)

var (
    llmBaseURL string
    llmModel   string
    llmAPIKey  string
    forceFlag  bool
)

func main() {
    if err := rootCmd.Execute(); err != nil {
        os.Exit(1)
    }
}

var rootCmd = &cobra.Command{
    Use:   "lorectl",
    Short: "Lore Compiler - Extract structured data from worldbuilding text",
    Long:  `A deterministic, resumable extraction pipeline for converting unstructured worldbuilding text into structured semantic data.`,
}

var chunkCmd = &cobra.Command{
    Use:   "chunk <path>",
    Short: "Chunk a document into processing units",
    Args:  cobra.ExactArgs(1),
    RunE:  runChunk,
}

var runCmd = &cobra.Command{
    Use:   "run",
    Short: "Run extraction phases",
}

var runExtractionCmd = &cobra.Command{
    Use:   "extraction <path>",
    Short: "Run full extraction pipeline (phases 0-2)",
    Args:  cobra.ExactArgs(1),
    RunE:  runExtraction,
}

var runPhaseCmd = &cobra.Command{
    Use:   "phase <0|1|2>",
    Short: "Run a specific phase",
    Args:  cobra.ExactArgs(1),
    RunE:  runPhase,
}

var resumeCmd = &cobra.Command{
    Use:   "resume <path>",
    Short: "Resume extraction from last checkpoint",
    Args:  cobra.ExactArgs(1),
    RunE:  runResume,
}

func init() {
    // Global flags
    rootCmd.PersistentFlags().StringVar(&llmBaseURL, "llm-url", "http://localhost:11434", "LLM API base URL")
    rootCmd.PersistentFlags().StringVar(&llmModel, "llm-model", "llama3", "LLM model name")
    rootCmd.PersistentFlags().StringVar(&llmAPIKey, "llm-api-key", "", "LLM API key (optional)")
    rootCmd.PersistentFlags().BoolVar(&forceFlag, "force", false, "Force reprocessing of existing outputs")
    
    // Add subcommands
    rootCmd.AddCommand(chunkCmd)
    rootCmd.AddCommand(runCmd)
    rootCmd.AddCommand(resumeCmd)
    
    runCmd.AddCommand(runExtractionCmd)
    runCmd.AddCommand(runPhaseCmd)
}

// runChunk implements the chunk command
func runChunk(cmd *cobra.Command, args []string) error {
    path := args[0]
    
    // Initialize workspace
    if err := workspace.InitWorkspace(); err != nil {
        log.Printf("Error: %v\n", err)
        os.Exit(2)
    }
    
    // Chunk document
    chunks, err := chunk.ChunkDocument(path, models.DefaultChunkSize)
    if err != nil {
        log.Printf("Error: %v\n", err)
        os.Exit(3)
    }
    
    // Build manifest entries (IDs + metadata only, NO content)
    manifestEntries := make([]models.ChunkManifestEntry, len(chunks))
    for i, chk := range chunks {
        manifestEntries[i] = models.ChunkManifestEntry{
            ChunkID:      chk.ChunkID,
            OffsetBytes:  chk.OffsetBytes,
            OffsetTokens: chk.OffsetTokens,
            LengthTokens: chk.LengthTokens,
        }
    }
    
    // Write chunks manifest
    doc := &models.DocumentChunks{
        SchemaVersion: models.SchemaVersion,
        Document:      path,
        Chunks:        manifestEntries,
    }
    
    if err := workspace.WriteDocumentChunks(doc); err != nil {
        log.Printf("Error: %v\n", err)
        os.Exit(2)
    }
    
    fmt.Printf("Created %d chunks\n", len(chunks))
    return nil
}

// runExtraction implements the run extraction command
func runExtraction(cmd *cobra.Command, args []string) error {
    path := args[0]
    
    // Initialize workspace
    if err := workspace.InitWorkspace(); err != nil {
        log.Printf("Error: %v\n", err)
        os.Exit(2)
    }
    
    // Chunk document
    chunks, err := chunk.ChunkDocument(path, models.DefaultChunkSize)
    if err != nil {
        log.Printf("Error: %v\n", err)
        os.Exit(3)
    }
    
    // Create LLM client
    client := llm.NewClient(llm.Config{
        BaseURL: llmBaseURL,
        Model:   llmModel,
        APIKey:  llmAPIKey,
        Timeout: 60 * time.Second,
    })
    
    ctx := context.Background()
    
    // Process each chunk
    var allClaimRefs []models.ClaimManifestEntry
    var allRelationRefs []models.RelationManifestEntry
    
    for i, chk := range chunks {
        fmt.Printf("Processing chunk %d/%d (%s)...\n", i+1, len(chunks), chk.ChunkID)
        
        // Check resume status
        status, err := resume.CheckChunkStatus(chk.ChunkID)
        if err != nil {
            log.Printf("Resume check error: %v\n", err)
            os.Exit(2)
        }
        
        // Phase 0: Eligibility
        if forceFlag || status.ShouldRunPhase0() {
            meta, err := phase0.RunPhase0(ctx, client, chk)
            if err != nil {
                log.Printf("Phase 0 error: %v\n", err)
                os.Exit(4)
            }
            
            if err := workspace.WriteChunkMetadata(meta); err != nil {
                log.Printf("Write error: %v\n", err)
                os.Exit(2)
            }
            
            fmt.Printf("  Phase 0: eligible=%v, confidence=%d\n", meta.EligibleForExtraction, meta.Confidence)
            
            if !meta.EligibleForExtraction {
                continue
            }
            
            // Update status
            status.Phase0Complete = true
            status.EligibleForPhase1 = meta.EligibleForExtraction
        } else {
            fmt.Printf("  Phase 0: skipped (exists)\n")
        }
        
        if !status.EligibleForPhase1 {
            continue
        }
        
        // Phase 1: Claims
        var claims []models.Claim
        if forceFlag || status.ShouldRunPhase1() {
            var err error
            claims, err = phase1.RunPhase1(ctx, client, chk)
            if err != nil {
                log.Printf("Phase 1 error: %v\n", err)
                os.Exit(5)
            }
            
            if err := workspace.WriteClaims(chk.ChunkID, claims); err != nil {
                log.Printf("Write error: %v\n", err)
                os.Exit(2)
            }
            
            fmt.Printf("  Phase 1: extracted %d claims\n", len(claims))
            
            // Update status
            status.Phase1Complete = true
            status.HasClaims = len(claims) > 0
        } else {
            fmt.Printf("  Phase 1: skipped (exists)\n")
            claims, _ = workspace.ReadClaims(chk.ChunkID)
        }
        
        // Add claim references to manifest
        for _, claim := range claims {
            allClaimRefs = append(allClaimRefs, models.ClaimManifestEntry{
                ClaimID: claim.ClaimID,
                ChunkID: claim.ChunkID,
            })
        }
        
        if len(claims) == 0 {
            continue
        }
        
        // Phase 2: Relations
        var relations []models.Relation
        if forceFlag || status.ShouldRunPhase2() {
            var err error
            relations, err = phase2.RunPhase2(ctx, client, chk, claims)
            if err != nil {
                log.Printf("Phase 2 error: %v\n", err)
                os.Exit(6)
            }
            
            if err := workspace.WriteRelations(chk.ChunkID, relations); err != nil {
                log.Printf("Write error: %v\n", err)
                os.Exit(2)
            }
            
            fmt.Printf("  Phase 2: extracted %d relations\n", len(relations))
        } else {
            fmt.Printf("  Phase 2: skipped (exists)\n")
            relations, _ = workspace.ReadRelations(chk.ChunkID)
        }
        
        // Add relation references to manifest
        for _, relation := range relations {
            allRelationRefs = append(allRelationRefs, models.RelationManifestEntry{
                RelationID: relation.RelationID,
                ChunkID:    relation.ChunkID,
                ClaimID:    relation.ClaimID,
            })
        }
    }
    
    // Write document-level manifests (indexes only, NOT content)
    docClaims := &models.DocumentClaims{
        SchemaVersion: models.SchemaVersion,
        Document:      path,
        Claims:        allClaimRefs,
    }
    
    if err := workspace.WriteDocumentClaims(docClaims); err != nil {
        log.Printf("Write error: %v\n", err)
        os.Exit(7)
    }
    
    docRelations := &models.DocumentRelations{
        SchemaVersion: models.SchemaVersion,
        Document:      path,
        Relations:     allRelationRefs,
    }
    
    if err := workspace.WriteDocumentRelations(docRelations); err != nil {
        log.Printf("Write error: %v\n", err)
        os.Exit(7)
    }
    
    fmt.Printf("\nExtraction complete:\n")
    fmt.Printf("  Total claims: %d\n", len(allClaimRefs))
    fmt.Printf("  Total relations: %d\n", len(allRelationRefs))
    
    return nil
}

// runPhase implements the run phase command
func runPhase(cmd *cobra.Command, args []string) error {
    // TODO: Implement individual phase execution
    return fmt.Errorf("not implemented")
}

// runResume implements the resume command
func runResume(cmd *cobra.Command, args []string) error {
    // Resume is the same as runExtraction (resume logic is built-in)
    return runExtraction(cmd, args)
}
```

**Key Changes from v1.0:**

1. **Resume logic integrated via `resume.CheckChunkStatus()`**
2. **Document manifests now contain only references (IDs), not full content**
3. **Force flag properly overrides resume checks**
4. **Clear logging for skip decisions**

**Acceptance Criteria:**
- [ ] CLI uses cobra framework
- [ ] Commands: chunk, run extraction, run phase, resume
- [ ] Global flags: --llm-url, --llm-model, --llm-api-key, --force
- [ ] Exit codes match Section 16
- [ ] Help text clear and accurate
- [ ] Resume logic integrated and working
- [ ] Document manifests are indexes only

---

### Task 5.3: Configuration File Support (YAML)

**Goal:** Implement config file support per Spec Section 22.

**Deliverables:**
- `--config` flag for explicit config path
- Default config lookup: `./lorectl.yaml`, then `$HOME/.config/lorectl/config.yaml`
- Merge logic: CLI flags > YAML file > defaults
- Config structs for `llm`, `phases`, `chunking`, `workspace`
- Config validation and error handling (fail-fast)
- Config hash persisted to workspace metadata

**Acceptance Criteria:**
- [ ] Default lookup checks `./lorectl.yaml` then `$HOME/.config/lorectl/config.yaml`
- [ ] `--config` overrides default file path
- [ ] CLI flags override YAML values
- [ ] Unrecognized fields cause nonzero exit (Section 22.9)
- [ ] `llm` block fields supported (`base_url`, `api_key`, `model`, `timeout`)
- [ ] `phases` overrides apply per phase and inherit globals
- [ ] `chunking.max_tokens` config drives chunk size
- [ ] `workspace.path` and `workspace.force` respected
- [ ] Config hash stored and changes invalidate downstream outputs
- [ ] Absence of config file uses defaults and does not auto-create

---

## M6: Full Test Coverage

### Task 6.1: Test Fixtures

**Directory:** `internal/lorectl/testdata/fixtures/`

**Deliverables:**

Create test fixtures for unit tests:

```
testdata/
  fixtures/
    simple.md              # Simple test document
    phase0_eligible.txt    # Phase 0 output (eligible)
    phase0_ineligible.txt  # Phase 0 output (ineligible)
    phase0_malformed.txt   # Phase 0 output (malformed)
    phase1_claims.txt      # Phase 1 output (2 claims)
    phase1_zero.txt        # Phase 1 output (0 claims)
    phase1_malformed.txt   # Phase 1 output (malformed)
    phase2_relations.txt   # Phase 2 output (2 relations)
    phase2_zero.txt        # Phase 2 output (0 relations)
    phase2_malformed.txt   # Phase 2 output (malformed)
```

**Example: `simple.md`**
```markdown
# Ornata

The city of Ornata stands tall. It was founded in 1204.
```

**Example: `phase0_eligible.txt`**
```
eligible_for_extraction: true
reason: Contains factual statements about locations
confidence: 85
```

**Example: `phase1_claims.txt`**
```
CLAIMS:
- Ornata is a city | city of Ornata | The city of Ornata stands tall.
- Ornata was founded in 1204 | founded in 1204 | It was founded in 1204.
```

**Example: `phase1_malformed.txt`**
```
CLAIMS:
- Ornata is a city
- Missing evidence field
```

**Acceptance Criteria:**
- [x] Fixtures cover all phases
- [x] Fixtures include edge cases (zero claims, zero relations)
- [x] Fixtures include malformed outputs
- [x] Fixtures are deterministic

---

### Task 6.2: Unit Tests for Edge Cases

**File:** `internal/lorectl/phase1/phase1_test.go`

**Deliverables:**

```go
package phase1

import (
    "testing"
    
    "npc_service/internal/lorectl/models"
)

func TestFindEvidenceOffsets_MultipleOccurrences(t *testing.T) {
    content := "The city of Ornata. The city of Ornata stands tall."
    evidence := "city of Ornata"
    fullSentence := "The city of Ornata stands tall."
    
    // Should use the occurrence within full_sentence
    start, end, err := findEvidenceOffsets(content, evidence, fullSentence)
    if err != nil {
        t.Fatalf("findEvidenceOffsets() error = %v", err)
    }
    
    // Should find the second occurrence (within full_sentence)
    if start != 24 {
        t.Errorf("Expected offset 24, got %d", start)
    }
}

func TestFindEvidenceOffsets_NotFound(t *testing.T) {
    content := "The city of Ornata stands tall."
    evidence := "nonexistent"
    fullSentence := ""
    
    _, _, err := findEvidenceOffsets(content, evidence, fullSentence)
    if err == nil {
        t.Error("Expected error for evidence not found")
    }
}

func TestParseClaimsOutput_ZeroClaims(t *testing.T) {
    chunk := models.Chunk{
        ChunkID: "a17c943eb4f28d11",
        Content: "Test content",
    }
    
    input := `CLAIMS:
`
    
    claims, err := ParseClaimsOutput(input, chunk)
    if err != nil {
        t.Fatalf("ParseClaimsOutput() error = %v", err)
    }
    
    if len(claims) != 0 {
        t.Errorf("Expected 0 claims, got %d", len(claims))
    }
}

func TestParseClaimsOutput_MissingEvidence(t *testing.T) {
    chunk := models.Chunk{
        ChunkID: "a17c943eb4f28d11",
        Content: "Test content",
    }
    
    input := `CLAIMS:
- Ornata is a city | | Full sentence
`
    
    _, err := ParseClaimsOutput(input, chunk)
    if err == nil {
        t.Error("Expected error for missing evidence")
    }
}

func TestParseClaimsOutput_MalformedFormat(t *testing.T) {
    chunk := models.Chunk{
        ChunkID: "a17c943eb4f28d11",
        Content: "Test content",
    }
    
    input := `CLAIMS:
- Ornata is a city
`
    
    _, err := ParseClaimsOutput(input, chunk)
    if err == nil {
        t.Error("Expected error for malformed format")
    }
}
```

**Acceptance Criteria:**
- [x] Tests cover multiple occurrences of evidence
- [x] Tests cover evidence not found
- [x] Tests cover zero claims
- [x] Tests cover missing fields
- [x] Tests cover malformed formats
- [x] All tests pass

---

### Task 6.3: Integration Test Framework

**File:** `internal/lorectl/integration_test.go`

**Deliverables:**

```go
// +build integration

package lorectl

import (
    "context"
    "os"
    "testing"
    
    "npc_service/internal/lorectl/chunk"
    "npc_service/internal/lorectl/llm"
    "npc_service/internal/lorectl/models"
    "npc_service/internal/lorectl/phase0"
    "npc_service/internal/lorectl/phase1"
    "npc_service/internal/lorectl/phase2"
    "npc_service/internal/lorectl/workspace"
)

// TestEndToEndExtraction tests the full pipeline with a real LLM
func TestEndToEndExtraction(t *testing.T) {
    if os.Getenv("LORECTL_TEST_LLM") != "1" {
        t.Skip("Skipping integration test (set LORECTL_TEST_LLM=1 to run)")
    }
    
    // Setup
    tmpDir := t.TempDir()
    os.Chdir(tmpDir)
    
    if err := workspace.InitWorkspace(); err != nil {
        t.Fatalf("InitWorkspace() error = %v", err)
    }
    
    // Create test document
    testDoc := "testdata/fixtures/simple.md"
    
    // Chunk
    chunks, err := chunk.ChunkDocument(testDoc, models.DefaultChunkSize)
    if err != nil {
        t.Fatalf("ChunkDocument() error = %v", err)
    }
    
    if len(chunks) == 0 {
        t.Fatal("Expected at least one chunk")
    }
    
    // Create LLM client
    client := llm.NewClient(llm.Config{
        BaseURL: os.Getenv("LLM_BASE_URL"),
        Model:   os.Getenv("LLM_MODEL"),
        APIKey:  os.Getenv("LLM_API_KEY"),
    })
    
    ctx := context.Background()
    
    // Phase 0
    meta, err := phase0.RunPhase0(ctx, client, chunks[0])
    if err != nil {
        t.Fatalf("RunPhase0() error = %v", err)
    }
    
    if !meta.EligibleForExtraction {
        t.Skip("Chunk not eligible for extraction")
    }
    
    // Phase 1
    claims, err := phase1.RunPhase1(ctx, client, chunks[0])
    if err != nil {
        t.Fatalf("RunPhase1() error = %v", err)
    }
    
    if len(claims) == 0 {
        t.Log("Warning: No claims extracted")
    }
    
    // Phase 2
    relations, err := phase2.RunPhase2(ctx, client, chunks[0], claims)
    if err != nil {
        t.Fatalf("RunPhase2() error = %v", err)
    }
    
    t.Logf("Extracted %d claims and %d relations", len(claims), len(relations))
}
```

**Acceptance Criteria:**
- [x] Integration tests use build tag `integration`
- [x] Tests require env var `LORECTL_TEST_LLM=1`
- [x] Tests use real LLM backend
- [x] Tests validate end-to-end flow
- [x] Tests do not run in default CI

---

## Testing Strategy

### Unit Tests (Default)

**Scope:**
- Chunking engine
- ID generation (chunk, claim, relation)
- Parsing functions (Phase 0, 1, 2)
- Byte offset computation
- Relation-to-claim mapping
- Validation functions
- Workspace I/O
- Resume logic

**Approach:**
- Use static fixtures for LLM outputs
- Mock LLM client for phase tests
- Test determinism (same input → same output)
- Test error handling
- Test edge cases (zero claims, zero relations, multiple occurrences, missing fields)

**Run Command:**
```bash
just lorectl-test
```

---

### Integration Tests (Opt-In)

**Scope:**
- End-to-end extraction pipeline
- Real LLM backend interaction
- Output formatting and parseability
- Resumability

**Approach:**
- Require explicit enablement (`LORECTL_TEST_LLM=1`)
- Use real LLM backend (local or remote)
- Validate full workflow
- Accept nondeterministic LLM output

**Run Command:**
```bash
just lorectl-integration
```

---

## Known Complexity Areas

### 1. LLM Prompt Engineering

**Challenge:** LLMs may not follow output format exactly

**Mitigation:**
- Strict prompts with explicit format requirements
- Robust parsing with error recovery
- Validation layer to catch malformed outputs
- Clear error messages for debugging

**Testing:**
- Use fixtures with various formatting issues
- Test parser resilience
- Integration tests with real LLM

---

### 2. Evidence Byte-Offset Computation

**Challenge:** Evidence may appear multiple times in chunk

**Mitigation:**
- Use full sentence context to disambiguate (Section 19.3)
- Search within sentence first, then fallback to chunk
- Document ambiguous cases in logs
- Use first occurrence for determinism

**Testing:**
- Test with duplicate substrings
- Test with overlapping evidence
- Test with missing evidence

---

### 3. Deterministic Relation-to-Claim Mapping

**Challenge:** Relations must map to correct claims consistently

**Mitigation:**
- Evidence-first matching (substring check)
- Byte-range overlap check as fallback
- First-match-wins rule for determinism
- Unassigned relations for no-match cases

**Testing:**
- Test with overlapping evidence
- Test with no matching claims
- Test ordering stability

---

### 4. Resume/Skip Logic

**Challenge:** Incremental processing must handle partial state

**Mitigation:**
- Check for existing files before processing
- Atomic writes (temp file + rename)
- Clear skip messages in logs
- `--force` flag to override
- Corrupted file detection

**Testing:**
- Test with partial workspace
- Test with corrupted files
- Test with missing dependencies

---

## Documentation Needs

### 1. README for lorectl

**File:** `cmd/lorectl/README.md`

**Contents:**
- Overview of lorectl
- Installation instructions
- Quick start guide
- Command reference
- Configuration options
- Examples

---

### 2. Developer Guide

**File:** `docs/lorectl-developer-guide.md`

**Contents:**
- Architecture overview
- Package structure
- Adding new phases
- Testing guidelines
- Debugging tips

---

### 3. API Documentation

**Generated from godoc:**

```bash
just lorectl-docs
```

**Justfile:**
```makefile
lorectl-docs:
    devbox run godoc -http=:6060
    @echo "Documentation at http://localhost:6060/pkg/npc_service/internal/lorectl/"
```

---

## Dependencies

### Go Modules

Add to `go.mod`:

```
require (
    github.com/spf13/cobra v1.8.0
)
```

### Devbox

Update `devbox.json` if needed (Go 1.25.5 already present).

---

## Acceptance Criteria Summary

### M1: Scaffolding and Chunking Engine
- [x] Project structure created
- [x] Core data structures defined with schema_version in all artifacts
- [x] Document manifests are indexes only (no content duplication)
- [x] Chunking engine implemented
- [x] Workspace management implemented with schema validation
- [ ] Tests pass with >80% coverage

### M2: Phase 0 with LLM Integration
- [x] LLM client interface implemented
- [x] Phase 0 prompt and parser implemented
- [x] Mock LLM client for testing
- [x] Error handling for all edge cases
- [x] Exit code 4 on malformed output
- [x] Tests pass with fixtures

### M3: Phase 1 Claims Extraction
- [x] Phase 1 prompt and parser implemented
- [x] Byte offset computation in Go (never from LLM)
- [x] Offset computation algorithm implemented exactly
- [x] Claim ID generation deterministic
- [x] Per-chunk claims wrapped with schema_version
- [x] Zero-claim handling writes empty array with schema_version
- [x] Error handling for all edge cases
- [x] Exit code 5 on malformed output
- [x] Tests pass with fixtures

### M4: Phase 2 Relation Extraction
- [x] Phase 2 prompt and parser implemented
- [x] Byte offset computation in Go (never from LLM)
- [x] Relation ID generation deterministic (ordinal)
- [x] Relation-to-claim mapping works
- [x] Per-chunk relations wrapped with schema_version
- [x] Zero-relation handling writes empty array with schema_version
- [x] Unassigned relations handled correctly
- [x] Error handling for all edge cases
- [x] Exit code 6 on malformed output
- [x] Tests pass with fixtures

### M5: CLI Commands and Resume Logic
- [ ] CLI structure with cobra
- [ ] Commands: chunk, run extraction, resume
- [ ] Resume logic implemented with file-checking sequence
- [ ] Skip logic works
- [ ] Force flag overrides resume checks
- [ ] Exit codes correct
- [ ] Document manifests contain only references (IDs)
- [ ] Configuration file support for YAML (Spec Section 22)

### M6: Full Test Coverage


- [x] Unit tests >80% coverage
- [x] Integration test framework
- [x] Test fixtures comprehensive (including edge cases)
- [x] Documentation complete

---

## Next Steps After Phase 10

Once Phase 10 is complete, the following phases can be implemented:

- **Phase 11:** Entity Classification (Phase 3)
- **Phase 12:** Cross-Chunk Entity Resolution (Phase 4)
- **Phase 13:** Knowledge Graph Construction (Phase 5)
- **Phase 14:** Regeneration on Edits (Phase 6)

---

## References

- **Spec:** `docs/implementation-plans/lorectl_spec_v_0_4-2.md`
- **AGENTS.md:** `/Users/chuck/Code/npc_service/AGENTS.md`
- **Exit Codes:** Spec Section 16
- **Schema Version:** "0.3" (Spec Section 13.1)
- **Chunk ID:** `sha256(chunk_content)[0:8]` (Spec Section 1.2)
- **Claim ID:** `sha256(claim_text + offsets)[0:8]` (Spec Section 18.2, 19.4)
- **Relation ID:** `<chunk_id>_<index>` (Spec Section 21.2)
- **Offset Computation:** Section 19.2, 19.3 (always in Go, never from LLM)
- **Document Manifests:** Section 13.1 (indexes only, not content stores)

---

**End of Implementation Plan v2.0**
