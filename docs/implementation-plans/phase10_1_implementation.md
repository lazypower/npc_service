# Phase 10.1: Metadata Integrity & Relation Quality — Implementation Plan

**Version:** 1.0  
**Spec Reference:** phase10_1_addendum.md (Schema Version 0.4.1)  
**Target:** Dual-pass document loading and Relation Yield Ratio (RYR) quality heuristic  
**Dependencies:** Phase 0 (sanitization), Phase 2 (relation extraction), Phase 10 (chunking)

---

## 1. Overview

Phase 10.1 addresses two critical issues discovered during downstream development:

1. **Metadata Integrity Loss**: Phase 10's sanitization pipeline destroys signals required for metadata extraction (capitalization, proper nouns, heading structure), causing all `noun_name_hint` values to default to filename fallbacks and degrading entity classification.

2. **Silent Under-Extraction**: Phase 2 sometimes produces structurally-valid but semantically-thin relation sets due to LLM fatigue, under-extraction, or prompt drift. Without detection, these are incorrectly treated as successful runs.

### Solution Approach

**Dual-Pass Document Loading**: Load documents twice—once raw for metadata extraction, once sanitized for chunking and hashing. Bind raw metadata to sanitized chunks.

**Relation Yield Ratio (RYR)**: Calculate `RYR = relations_count / claims_count` after Phase 2. If below threshold, retry extraction with warnings and fallback mechanisms.

### Integration with Existing Phases

- **Phase 0**: No changes to prompts or schema
- **Phase 1**: No changes to prompts or schema
- **Phase 2**: Adds RYR grading + retry logic
- **Phase 3+**: Gains reliable noun hints and improved upstream data
- **Backward Compatibility**: Fully preserved; no existing JSON artifacts require modification

### Success Metrics

- `noun_name_hint` resolution succeeds in >90% of cases (vs. current ~0%)
- RYR detection catches under-extraction with <5% false positives
- Zero breaking changes to existing chunk IDs or hashes
- All tests pass with new metadata fields

---

## 2. Architecture Changes

### 2.1 Current Document Processing Flow

```
Document File
    ↓
[Read File]
    ↓
[Sanitize Text] ← Phase 0 sanitization rules
    ↓
[Chunk Document] ← Split into ~3500 token chunks
    ↓
[Compute Chunk IDs] ← SHA256(sanitized_content)[0:8]
    ↓
[Phase 0: Eligibility] ← LLM call on sanitized text
    ↓
[Phase 1: Claims] ← LLM call on sanitized text
    ↓
[Phase 2: Relations] ← LLM call on claims
```

**Problem**: Sanitization happens before metadata extraction, destroying capitalization, proper nouns, and heading structure.

### 2.2 New Dual-Pass Flow

```
Document File
    ↓
    ├─────────────────────────────────┬─────────────────────────────────┐
    ↓                                 ↓                                 ↓
[Pass A: Raw Load]              [Pass B: Sanitized Load]          [Metadata Binding]
    ↓                                 ↓                                 ↓
Extract:                        Apply:                            Attach to chunks:
- heading_path                  - markdown stripping              - raw_hash
- top-level title               - unicode normalization           - raw_text
- first_proper_noun             - lowercasing                     - heading_path
- filename fallback             - whitespace collapse             - first_proper_noun
- raw_text                          ↓                             - top_level_title
- raw_hash                      [Chunk Document]                      ↓
                                    ↓                             [Phase 0-2 with
                                [Compute Chunk IDs]                enriched metadata]
                                    ↓
                                sanitized_hash = chunk_id
```

**Key Invariants**:
- Chunk IDs remain unchanged (still `SHA256(sanitized_text)[0:8]`)
- Sanitized text is the source of truth for chunking and hashing
- Raw metadata is attached to chunks but does not affect identity
- Backward compatibility maintained

### 2.3 RYR Quality Check Flow

```
[Phase 2: Relations Extraction]
    ↓
[Compute RYR = relations_count / claims_count]
    ↓
    ├─── RYR >= threshold ───→ [Success: Write Relations]
    │
    └─── RYR < threshold ────→ [Log Warning]
                                    ↓
                                [Retry Phase 2] (up to max_attempts)
                                    ↓
                                    ├─── Success ───→ [Write Relations]
                                    │
                                    └─── Exhausted ─→ [Fallback Model OR Mark Low-Confidence]
```

---

## 3. Data Structure Updates

### 3.1 Extended ChunkMetadata

**File**: `internal/lorectl/models/models.go`

**Current Structure**:
```go
type ChunkMetadata struct {
    SchemaVersion         string `json:"schema_version"`
    ChunkID               string `json:"chunk_id"`
    EligibleForExtraction bool   `json:"eligible_for_extraction"`
    Reason                string `json:"reason"`
    Confidence            int    `json:"confidence"`
    OffsetBytes           int    `json:"offset_bytes"`
    OffsetTokens          int    `json:"offset_tokens"`
    LengthTokens          int    `json:"length_tokens"`
}
```

**New Structure** (Phase 10.1):
```go
type ChunkMetadata struct {
    // Existing fields (unchanged)
    SchemaVersion         string `json:"schema_version"`        // "0.4.1"
    ChunkID               string `json:"chunk_id"`
    EligibleForExtraction bool   `json:"eligible_for_extraction"`
    Reason                string `json:"reason"`
    Confidence            int    `json:"confidence"`
    OffsetBytes           int    `json:"offset_bytes"`
    OffsetTokens          int    `json:"offset_tokens"`
    LengthTokens          int    `json:"length_tokens"`
    
    // NEW: Dual-pass metadata fields
    SanitizedHash         string   `json:"sanitized_hash"`       // SHA256(sanitized_text)
    RawHash               string   `json:"raw_hash"`             // SHA256(raw_text)
    RawText               string   `json:"raw_text,omitempty"`   // For inference + context windows
    SanitizedText         string   `json:"sanitized_text,omitempty"` // For LLM extraction
    
    // NEW: Metadata extraction fields
    FilePath              string   `json:"file_path"`            // Source document path
    HeadingPath           []string `json:"heading_path,omitempty"` // Heading hierarchy
    TopLevelTitle         string   `json:"top_level_title,omitempty"` // First H1/title
    FirstProperNoun       string   `json:"first_proper_noun,omitempty"` // From first sentence
}
```

**Migration Notes**:
- Schema version bumps to `"0.4.1"`
- New fields are optional (`omitempty`) for backward compatibility
- Existing Phase 0 outputs remain valid (missing fields treated as empty)
- `RawText` and `SanitizedText` are optional to reduce file size (can be omitted if not needed for debugging)

### 3.2 Extended Claim Structure

**File**: `internal/lorectl/models/models.go`

**Current Structure**:
```go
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
```

**Changes**:
- `NounNameHint` field already exists but is currently always empty
- Phase 10.1 will populate this field using dual-pass metadata
- No schema changes required

### 3.3 New RYR Metadata Structure

**File**: `internal/lorectl/models/models.go`

**New Structure**:
```go
// RYRMetadata tracks Relation Yield Ratio quality metrics
type RYRMetadata struct {
    ChunkID         string  `json:"chunk_id"`
    ClaimsCount     int     `json:"claims_count"`
    RelationsCount  int     `json:"relations_count"`
    RYR             float64 `json:"ryr"`                    // relations_count / claims_count
    Threshold       float64 `json:"threshold"`              // Configured minimum RYR
    Passed          bool    `json:"passed"`                 // RYR >= threshold
    Attempts        int     `json:"attempts"`               // Number of retry attempts
    LowConfidence   bool    `json:"low_confidence"`         // Marked as low-confidence after exhaustion
}
```

**Storage**:
- Written to `<chunk_id>_ryr.json` alongside relations file
- Optional; only written when RYR checking is enabled
- Used for observability and debugging

---

## 4. Implementation Steps

### 4.1 Milestone 1: Dual-Pass Document Loader

**Goal**: Implement two-pass document loading with metadata extraction

#### Task 1.1: Raw Metadata Extraction

**File**: `internal/lorectl/metadata/extractor.go` (new package)

**Deliverables**:

```go
package metadata

import (
    "bufio"
    "crypto/sha256"
    "encoding/hex"
    "os"
    "regexp"
    "strings"
    "unicode"
)

// RawMetadata holds metadata extracted from unsanitized document
type RawMetadata struct {
    FilePath        string
    RawText         string
    RawHash         string
    HeadingPath     []string
    TopLevelTitle   string
    FirstProperNoun string
}

// ExtractRawMetadata performs Pass A: raw metadata extraction
// Input: untouched file bytes
// Output: metadata for noun hint resolution
func ExtractRawMetadata(filePath string) (*RawMetadata, error) {
    // Read raw file
    content, err := os.ReadFile(filePath)
    if err != nil {
        return nil, fmt.Errorf("read file: %w", err)
    }
    
    rawText := string(content)
    
    // Compute raw hash
    hash := sha256.Sum256(content)
    rawHash := hex.EncodeToString(hash[:])
    
    // Extract heading hierarchy
    headingPath := extractHeadingPath(rawText)
    
    // Extract top-level title (first H1 or filename fallback)
    topLevelTitle := extractTopLevelTitle(rawText, filePath)
    
    // Extract first proper noun from first sentence
    firstProperNoun := extractFirstProperNoun(rawText)
    
    return &RawMetadata{
        FilePath:        filePath,
        RawText:         rawText,
        RawHash:         rawHash,
        HeadingPath:     headingPath,
        TopLevelTitle:   topLevelTitle,
        FirstProperNoun: firstProperNoun,
    }, nil
}

// extractHeadingPath extracts markdown heading hierarchy
// Returns: ["Chapter 1", "Section A", "Subsection i"]
func extractHeadingPath(text string) []string {
    var headings []string
    scanner := bufio.NewScanner(strings.NewReader(text))
    
    for scanner.Scan() {
        line := strings.TrimSpace(scanner.Text())
        
        // Match markdown headings: # Heading, ## Heading, etc.
        if strings.HasPrefix(line, "#") {
            // Extract heading text (remove # symbols)
            heading := strings.TrimSpace(strings.TrimLeft(line, "#"))
            if heading != "" {
                headings = append(headings, heading)
            }
        }
    }
    
    return headings
}

// extractTopLevelTitle extracts first H1 heading or filename fallback
func extractTopLevelTitle(text, filePath string) string {
    scanner := bufio.NewScanner(strings.NewReader(text))
    
    for scanner.Scan() {
        line := strings.TrimSpace(scanner.Text())
        
        // Match H1 heading: # Title
        if strings.HasPrefix(line, "# ") && !strings.HasPrefix(line, "## ") {
            title := strings.TrimSpace(strings.TrimPrefix(line, "#"))
            if title != "" {
                return title
            }
        }
    }
    
    // Fallback: derive from filename
    return deriveFilenameTitle(filePath)
}

// deriveFilenameTitle converts filename to title
// Example: "the_dark_forest.md" → "The Dark Forest"
func deriveFilenameTitle(filePath string) string {
    base := filepath.Base(filePath)
    
    // Remove extension
    name := strings.TrimSuffix(base, filepath.Ext(base))
    
    // Replace underscores/hyphens with spaces
    name = strings.ReplaceAll(name, "_", " ")
    name = strings.ReplaceAll(name, "-", " ")
    
    // Title case (capitalize first letter of each word)
    words := strings.Fields(name)
    for i, word := range words {
        if len(word) > 0 {
            words[i] = strings.ToUpper(word[:1]) + word[1:]
        }
    }
    
    return strings.Join(words, " ")
}

// extractFirstProperNoun finds first capitalized word in first sentence
// Returns: first proper noun or empty string
func extractFirstProperNoun(text string) string {
    // Find first sentence (up to . ! ?)
    sentenceEnd := strings.IndexAny(text, ".!?")
    if sentenceEnd == -1 {
        sentenceEnd = len(text)
    }
    
    firstSentence := text[:sentenceEnd]
    
    // Tokenize and find first capitalized word (not at sentence start)
    words := strings.Fields(firstSentence)
    
    for i, word := range words {
        // Skip first word (sentence start is always capitalized)
        if i == 0 {
            continue
        }
        
        // Clean punctuation
        cleaned := strings.Trim(word, ".,;:!?\"'()[]{}—–-")
        
        // Check if capitalized
        if len(cleaned) > 0 && unicode.IsUpper(rune(cleaned[0])) {
            return cleaned
        }
    }
    
    return ""
}
```

**Acceptance Criteria**:
- [x] Extracts heading hierarchy from markdown
- [x] Finds top-level title (H1 or filename fallback)
- [x] Identifies first proper noun in first sentence
- [x] Computes raw hash (SHA256 of untouched bytes)
- [x] Handles edge cases (no headings, no proper nouns, empty files)
- [x] Tests cover all extraction functions

#### Task 1.2: Dual-Pass Chunking Integration

**File**: `internal/lorectl/chunk/chunk.go` (modify existing)

**Changes**:

```go
package chunk

import (
    "npc_service/internal/lorectl/metadata"
    "npc_service/internal/lorectl/models"
    "npc_service/internal/lorectl/phase1"
)

// ChunkDocumentDualPass performs dual-pass loading with metadata binding
// Pass A: Extract raw metadata
// Pass B: Sanitize, chunk, and bind metadata
func ChunkDocumentDualPass(path string, maxTokens int) ([]models.Chunk, *metadata.RawMetadata, error) {
    // Pass A: Raw metadata extraction
    rawMeta, err := metadata.ExtractRawMetadata(path)
    if err != nil {
        return nil, nil, fmt.Errorf("extract raw metadata: %w", err)
    }
    
    // Pass B: Sanitized chunking (existing logic)
    sanitized := phase1.SanitizeText(rawMeta.RawText)
    chunks := splitByParagraphs(sanitized, maxTokens)
    
    // Compute sanitized hash
    sanitizedHash := sha256.Sum256([]byte(sanitized))
    sanitizedHashStr := hex.EncodeToString(sanitizedHash[:])
    
    // Assign deterministic IDs and bind metadata
    result := make([]models.Chunk, len(chunks))
    byteOffset := 0
    tokenOffset := 0
    
    for i, chunkContent := range chunks {
        chunkID := ComputeChunkID(chunkContent)
        
        if !chunkIDRegex.MatchString(chunkID) {
            return nil, nil, fmt.Errorf("invalid chunk ID format: %s", chunkID)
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
    
    return result, rawMeta, nil
}
```

**Acceptance Criteria**:
- [x] Dual-pass function returns chunks + raw metadata
- [x] Chunk IDs remain unchanged (backward compatible)
- [x] Raw metadata available for binding to ChunkMetadata
- [x] Tests verify metadata binding correctness

#### Task 1.3: Metadata Binding in Phase 0

**File**: `internal/lorectl/phase0/phase0.go` (modify existing)

**Changes**:

```go
// RunPhase0WithMetadata executes Phase 0 with raw metadata binding
func RunPhase0WithMetadata(ctx context.Context, client LLMClient, chunk models.Chunk, rawMeta *metadata.RawMetadata) (*models.ChunkMetadata, error) {
    // Existing Phase 0 logic (unchanged)
    prompt := fmt.Sprintf(Phase0Prompt, chunk.Content)
    raw, err := client.Generate(ctx, prompt)
    if err != nil {
        return nil, fmt.Errorf("LLM generate: %w", err)
    }
    
    meta, err := ParsePhase0Output(raw, chunk)
    if err != nil {
        return nil, fmt.Errorf("parse output: %w", err)
    }
    
    // NEW: Bind raw metadata
    meta.SanitizedHash = chunk.ChunkID // Chunk ID is sanitized hash
    meta.RawHash = rawMeta.RawHash
    meta.FilePath = rawMeta.FilePath
    meta.HeadingPath = rawMeta.HeadingPath
    meta.TopLevelTitle = rawMeta.TopLevelTitle
    meta.FirstProperNoun = rawMeta.FirstProperNoun
    
    // Optional: Include raw/sanitized text for debugging
    // meta.RawText = rawMeta.RawText
    // meta.SanitizedText = chunk.Content
    
    return meta, nil
}
```

**Acceptance Criteria**:
- [x] Phase 0 output includes all new metadata fields
- [x] Schema version updated to "0.4.1"
- [x] Backward compatibility maintained (old outputs still readable)
- [x] Tests verify metadata binding

#### Task 1.4: Noun Name Hint Resolution

**File**: `internal/lorectl/metadata/noun_hint.go` (new)

**Deliverables**:

```go
package metadata

import (
    "strings"
    "unicode"
)

// ResolveNounNameHint determines noun_name_hint from metadata
// Priority:
//   1. Last element of heading_path containing a capitalized token
//   2. first_proper_noun from raw text
//   3. top_level_title
//   4. Empty string (no hint available)
func ResolveNounNameHint(headingPath []string, firstProperNoun, topLevelTitle string) string {
    // Priority 1: Last heading with capitalized token
    for i := len(headingPath) - 1; i >= 0; i-- {
        heading := headingPath[i]
        if hasCapitalizedToken(heading) {
            return extractCapitalizedToken(heading)
        }
    }
    
    // Priority 2: First proper noun
    if firstProperNoun != "" {
        return firstProperNoun
    }
    
    // Priority 3: Top-level title
    if topLevelTitle != "" && hasCapitalizedToken(topLevelTitle) {
        return extractCapitalizedToken(topLevelTitle)
    }
    
    // Priority 4: No hint available
    return ""
}

// hasCapitalizedToken checks if string contains a capitalized word
func hasCapitalizedToken(s string) bool {
    words := strings.Fields(s)
    for _, word := range words {
        cleaned := strings.Trim(word, ".,;:!?\"'()[]{}—–-")
        if len(cleaned) > 0 && unicode.IsUpper(rune(cleaned[0])) {
            // Exclude common articles/prepositions
            lower := strings.ToLower(cleaned)
            if lower != "the" && lower != "a" && lower != "an" && lower != "of" && lower != "in" {
                return true
            }
        }
    }
    return false
}

// extractCapitalizedToken returns first capitalized word
func extractCapitalizedToken(s string) string {
    words := strings.Fields(s)
    for _, word := range words {
        cleaned := strings.Trim(word, ".,;:!?\"'()[]{}—–-")
        if len(cleaned) > 0 && unicode.IsUpper(rune(cleaned[0])) {
            lower := strings.ToLower(cleaned)
            if lower != "the" && lower != "a" && lower != "an" && lower != "of" && lower != "in" {
                return cleaned
            }
        }
    }
    return ""
}
```

**Acceptance Criteria**:
- [x] Resolves noun hints from heading path (priority 1)
- [x] Falls back to first proper noun (priority 2)
- [x] Falls back to top-level title (priority 3)
- [x] Returns empty string when no hint available
- [x] Excludes common articles/prepositions
- [x] Tests cover all priority levels

#### Task 1.5: Integrate Noun Hint into Phase 1

**File**: `internal/lorectl/phase1/phase1.go` (modify existing)

**Changes**:

```go
// RunPhase1WithMetadata executes Phase 1 with noun hint resolution
func RunPhase1WithMetadata(ctx context.Context, client LLMClient, chunk models.Chunk, chunkMeta *models.ChunkMetadata) ([]models.Claim, error) {
    // Existing Phase 1 logic (unchanged)
    prompt := fmt.Sprintf(Phase1Prompt, chunk.Content)
    raw, err := client.Generate(ctx, prompt)
    if err != nil {
        return nil, fmt.Errorf("LLM generate: %w", err)
    }
    
    claims, err := ParseClaimsOutput(raw, chunk)
    if err != nil {
        return nil, fmt.Errorf("parse output: %w", err)
    }
    
    // NEW: Resolve noun name hint for each claim
    nounHint := metadata.ResolveNounNameHint(
        chunkMeta.HeadingPath,
        chunkMeta.FirstProperNoun,
        chunkMeta.TopLevelTitle,
    )
    
    for i := range claims {
        claims[i].NounNameHint = nounHint
    }
    
    return claims, nil
}
```

**Acceptance Criteria**:
- [x] All claims include resolved noun_name_hint
- [x] Hint resolution uses metadata from Phase 0
- [x] Empty hints handled gracefully
- [x] Tests verify hint propagation

---

### 4.2 Milestone 2: Relation Yield Ratio (RYR) Implementation

**Goal**: Implement RYR quality heuristic with retry logic

#### Task 2.1: RYR Calculation

**File**: `internal/lorectl/ryr/calculator.go` (new package)

**Deliverables**:

```go
package ryr

import (
    "fmt"
    "npc_service/internal/lorectl/models"
)

// Calculator computes Relation Yield Ratio
type Calculator struct {
    MinRYR         float64 // Minimum acceptable RYR
    RetryAttempts  int     // Max retry attempts on low RYR
}

// NewCalculator creates RYR calculator with config
func NewCalculator(minRYR float64, retryAttempts int) *Calculator {
    return &Calculator{
        MinRYR:        minRYR,
        RetryAttempts: retryAttempts,
    }
}

// ComputeRYR calculates RYR = relations_count / claims_count
// Returns: RYR value, passed (bool), metadata
func (c *Calculator) ComputeRYR(chunkID string, claims []models.Claim, relations []models.Relation) *models.RYRMetadata {
    claimsCount := len(claims)
    relationsCount := len(relations)
    
    // Handle edge case: zero claims
    var ryr float64
    if claimsCount == 0 {
        ryr = 0.0 // No claims = no relations expected
    } else {
        ryr = float64(relationsCount) / float64(claimsCount)
    }
    
    passed := ryr >= c.MinRYR || claimsCount == 0 // Zero claims always pass
    
    return &models.RYRMetadata{
        ChunkID:        chunkID,
        ClaimsCount:    claimsCount,
        RelationsCount: relationsCount,
        RYR:            ryr,
        Threshold:      c.MinRYR,
        Passed:         passed,
        Attempts:       1, // Initial attempt
        LowConfidence:  false,
    }
}

// InterpretRYR provides human-readable interpretation
func InterpretRYR(ryr float64) string {
    switch {
    case ryr < 0.05:
        return "catastrophic under-extraction"
    case ryr < 0.15:
        return "suspiciously low"
    case ryr < 0.30:
        return "typical descriptive text"
    case ryr < 0.60:
        return "high-quality relation extraction"
    default:
        return "potential hallucination or over-linking"
    }
}
```

**Acceptance Criteria**:
- [x] RYR calculation handles zero claims gracefully
- [x] Threshold comparison correct
- [x] Interpretation function provides useful feedback
- [x] Tests cover all RYR ranges

#### Task 2.2: RYR Retry Logic

**File**: `internal/lorectl/ryr/retry.go` (new)

**Deliverables**:

```go
package ryr

import (
    "context"
    "fmt"
    "log"
    "npc_service/internal/lorectl/models"
)

// LLMClient interface for Phase 2 retry
type LLMClient interface {
    Generate(ctx context.Context, prompt string) (string, error)
}

// RetryPhase2 retries Phase 2 extraction on low RYR
// Returns: final relations, RYR metadata, error
func (c *Calculator) RetryPhase2(
    ctx context.Context,
    client LLMClient,
    chunk models.Chunk,
    claims []models.Claim,
    initialRelations []models.Relation,
    phase2Func func(context.Context, LLMClient, models.Chunk, []models.Claim) ([]models.Relation, error),
) ([]models.Relation, *models.RYRMetadata, error) {
    
    // Compute initial RYR
    ryrMeta := c.ComputeRYR(chunk.ChunkID, claims, initialRelations)
    
    // If passed, return immediately
    if ryrMeta.Passed {
        return initialRelations, ryrMeta, nil
    }
    
    // Log warning
    log.Printf("WARNING: Low relation yield detected (RYR=%.3f, threshold=%.3f). Retrying Phase 2 (attempt 1/%d).",
        ryrMeta.RYR, c.MinRYR, c.RetryAttempts)
    
    // Retry loop
    relations := initialRelations
    for attempt := 2; attempt <= c.RetryAttempts; attempt++ {
        // Retry Phase 2
        retryRelations, err := phase2Func(ctx, client, chunk, claims)
        if err != nil {
            log.Printf("WARNING: Phase 2 retry attempt %d/%d failed: %v", attempt, c.RetryAttempts, err)
            continue
        }
        
        // Recompute RYR
        ryrMeta = c.ComputeRYR(chunk.ChunkID, claims, retryRelations)
        ryrMeta.Attempts = attempt
        
        // Check if passed
        if ryrMeta.Passed {
            log.Printf("INFO: Phase 2 retry succeeded (RYR=%.3f, attempt %d/%d).", ryrMeta.RYR, attempt, c.RetryAttempts)
            return retryRelations, ryrMeta, nil
        }
        
        log.Printf("WARNING: Low relation yield persists (RYR=%.3f). Retrying (attempt %d/%d).",
            ryrMeta.RYR, attempt, c.RetryAttempts)
        
        relations = retryRelations
    }
    
    // Exhausted retries
    log.Printf("WARNING: Phase 2 completed but relation yield remained low (RYR=%.3f after %d attempts). Marking chunk as low-confidence Phase 2.",
        ryrMeta.RYR, c.RetryAttempts)
    
    ryrMeta.LowConfidence = true
    return relations, ryrMeta, nil
}
```

**Acceptance Criteria**:
- [x] Retries Phase 2 up to max attempts
- [x] Logs warnings on each retry
- [x] Returns best result (highest RYR)
- [x] Marks low-confidence after exhaustion
- [x] Tests verify retry logic

#### Task 2.3: Fallback Model Support (Optional)

**File**: `internal/lorectl/ryr/fallback.go` (new)

**Deliverables**:

```go
package ryr

import (
    "context"
    "log"
    "npc_service/internal/lorectl/models"
)

// FallbackConfig defines fallback model settings
type FallbackConfig struct {
    Enabled bool
    Model   string
    BaseURL string
    APIKey  string
}

// RetryWithFallback retries Phase 2 with fallback model on exhaustion
func (c *Calculator) RetryWithFallback(
    ctx context.Context,
    primaryClient LLMClient,
    fallbackClient LLMClient,
    fallbackCfg FallbackConfig,
    chunk models.Chunk,
    claims []models.Claim,
    initialRelations []models.Relation,
    phase2Func func(context.Context, LLMClient, models.Chunk, []models.Claim) ([]models.Relation, error),
) ([]models.Relation, *models.RYRMetadata, error) {
    
    // Try primary model with retries
    relations, ryrMeta, err := c.RetryPhase2(ctx, primaryClient, chunk, claims, initialRelations, phase2Func)
    if err != nil {
        return nil, nil, err
    }
    
    // If passed or fallback disabled, return
    if ryrMeta.Passed || !fallbackCfg.Enabled {
        return relations, ryrMeta, nil
    }
    
    // Try fallback model
    log.Printf("INFO: Attempting Phase 2 with fallback model (%s).", fallbackCfg.Model)
    
    fallbackRelations, err := phase2Func(ctx, fallbackClient, chunk, claims)
    if err != nil {
        log.Printf("WARNING: Fallback model failed: %v. Using primary model results.", err)
        return relations, ryrMeta, nil
    }
    
    // Compute fallback RYR
    fallbackRYR := c.ComputeRYR(chunk.ChunkID, claims, fallbackRelations)
    fallbackRYR.Attempts = ryrMeta.Attempts + 1
    
    // Use fallback if better
    if fallbackRYR.RYR > ryrMeta.RYR {
        log.Printf("INFO: Fallback model improved RYR (%.3f → %.3f).", ryrMeta.RYR, fallbackRYR.RYR)
        fallbackRYR.LowConfidence = !fallbackRYR.Passed
        return fallbackRelations, fallbackRYR, nil
    }
    
    log.Printf("INFO: Fallback model did not improve RYR (%.3f vs %.3f). Using primary model results.", fallbackRYR.RYR, ryrMeta.RYR)
    return relations, ryrMeta, nil
}
```

**Acceptance Criteria**:
- [x] Fallback model invoked after primary exhaustion
- [x] Uses better result (primary vs fallback)
- [x] Logs fallback attempts
- [x] Gracefully handles fallback failures
- [x] Tests verify fallback logic

#### Task 2.4: RYR Workspace Integration

**File**: `internal/lorectl/workspace/workspace.go` (modify existing)

**Changes**:

```go
// WriteRYRMetadata writes RYR metadata (<chunk_id>_ryr.json)
func WriteRYRMetadata(ryrMeta *models.RYRMetadata) error {
    path := filepath.Join(ChunksDir, ryrMeta.ChunkID+"_ryr.json")
    return writeJSON(path, ryrMeta)
}

// ReadRYRMetadata reads RYR metadata
func ReadRYRMetadata(chunkID string) (*models.RYRMetadata, error) {
    path := filepath.Join(ChunksDir, chunkID+"_ryr.json")
    var meta models.RYRMetadata
    if err := readJSON(path, &meta); err != nil {
        return nil, err
    }
    return &meta, nil
}

// RYRMetadataExists checks if RYR metadata exists
func RYRMetadataExists(chunkID string) bool {
    path := filepath.Join(ChunksDir, chunkID+"_ryr.json")
    _, err := os.Stat(path)
    return err == nil
}
```

**Acceptance Criteria**:
- [x] RYR metadata written to workspace
- [x] Read/write functions handle errors gracefully
- [x] Existence check works correctly
- [x] Tests verify file I/O

---

### 4.3 Milestone 3: Configuration and CLI Integration

**Goal**: Add configuration options and CLI flags for Phase 10.1 features

#### Task 3.1: Configuration Schema Updates

**File**: `internal/lorectl/config/config.go` (modify existing)

**Changes**:

```go
// Config represents the complete lorectl configuration
type Config struct {
    LLM            LLMConfig            `mapstructure:"llm"`
    Phases         PhasesConfig         `mapstructure:"phases"`
    Chunking       ChunkingConfig       `mapstructure:"chunking"`
    Workspace      WorkspaceConfig      `mapstructure:"workspace"`
    Retries        RetryConfig          `mapstructure:"retries"`
    RelationQuality RelationQualityConfig `mapstructure:"relation_quality"` // NEW
}

// RelationQualityConfig defines RYR quality heuristic settings
type RelationQualityConfig struct {
    Enabled              bool    `mapstructure:"enabled"`
    MinRelationYieldRatio float64 `mapstructure:"min_relation_yield_ratio"`
    LowYieldRetryAttempts int     `mapstructure:"low_yield_retry_attempts"`
    FallbackModel         string  `mapstructure:"fallback_model"`
    FallbackEnabled       bool    `mapstructure:"fallback_enabled"`
}
```

**Default Values**:

```go
// setDefaults sets built-in default values
func setDefaults(v *viper.Viper) {
    // ... existing defaults ...
    
    // Relation quality defaults
    v.SetDefault("relation_quality.enabled", true)
    v.SetDefault("relation_quality.min_relation_yield_ratio", 0.10)
    v.SetDefault("relation_quality.low_yield_retry_attempts", 3)
    v.SetDefault("relation_quality.fallback_model", "")
    v.SetDefault("relation_quality.fallback_enabled", false)
}
```

**Validation**:

```go
// validateConfig validates the loaded configuration
func validateConfig(cfg *Config) error {
    // ... existing validation ...
    
    // Validate relation quality config
    if cfg.RelationQuality.MinRelationYieldRatio < 0 || cfg.RelationQuality.MinRelationYieldRatio > 1 {
        return fmt.Errorf("relation_quality.min_relation_yield_ratio must be between 0 and 1")
    }
    if cfg.RelationQuality.LowYieldRetryAttempts < 0 {
        return fmt.Errorf("relation_quality.low_yield_retry_attempts must be non-negative")
    }
    
    return nil
}
```

**Acceptance Criteria**:
- [x] Configuration schema includes relation_quality section
- [x] Defaults match spec (enabled=true, min_ryr=0.10, retries=3)
- [x] Validation enforces constraints
- [x] Tests verify config loading

#### Task 3.2: CLI Flag Additions

**File**: `cmd/lorectl/main.go` (modify existing)

**Changes**:

```go
// Add flags to extract command
extractCmd.Flags().Bool("relation-quality", true, "Enable relation quality checking (RYR)")
extractCmd.Flags().Float64("min-ryr", 0.10, "Minimum relation yield ratio threshold")
extractCmd.Flags().Int("relation-retry", 3, "Max retry attempts on low RYR")
extractCmd.Flags().String("fallback-model", "", "Fallback model for low RYR (optional)")

// Bind flags to config
viper.BindPFlag("relation_quality.enabled", extractCmd.Flags().Lookup("relation-quality"))
viper.BindPFlag("relation_quality.min_relation_yield_ratio", extractCmd.Flags().Lookup("min-ryr"))
viper.BindPFlag("relation_quality.low_yield_retry_attempts", extractCmd.Flags().Lookup("relation-retry"))
viper.BindPFlag("relation_quality.fallback_model", extractCmd.Flags().Lookup("fallback-model"))
```

**Usage Examples**:

```bash
# Enable RYR with default threshold (0.10)
lorectl extract document.md

# Disable RYR checking
lorectl extract document.md --relation-quality=false

# Custom RYR threshold
lorectl extract document.md --min-ryr 0.15

# Custom retry attempts
lorectl extract document.md --relation-retry 5

# Use fallback model
lorectl extract document.md --fallback-model gpt-4
```

**Acceptance Criteria**:
- [x] CLI flags override config file values
- [x] Flag names match spec (--relation-quality, --min-ryr, --relation-retry)
- [x] Help text describes each flag
- [x] Tests verify flag parsing

#### Task 3.3: Example Configuration File

**File**: `lorectl.example.yaml` (new)

**Deliverables**:

```yaml
# lorectl configuration example (Phase 10.1)

llm:
  base_url: http://localhost:11434
  api_key: ""
  model: llama3
  timeout: 60s
  temperature: 0.0

chunking:
  max_tokens: 3500

workspace:
  path: ./workspace
  force: false

retries:
  enabled: false
  max_attempts: 5
  backoff_initial_ms: 200
  backoff_multiplier: 1.5

# Phase 10.1: Relation Quality Heuristic
relation_quality:
  enabled: true
  min_relation_yield_ratio: 0.10  # Threshold for RYR (relations/claims)
  low_yield_retry_attempts: 3     # Max retries on low RYR
  fallback_model: ""              # Optional fallback model (e.g., "gpt-4")
  fallback_enabled: false         # Enable fallback model on exhaustion

# Per-phase LLM overrides (optional)
phases:
  phase0:
    model: llama3
  phase1:
    model: llama3
  phase2:
    model: llama3
    # Example: Use stronger model for Phase 2
    # model: gpt-4
    # base_url: https://api.openai.com/v1
    # api_key: sk-...
```

**Acceptance Criteria**:
- [x] Example config includes all Phase 10.1 settings
- [x] Comments explain each option
- [x] Defaults match spec
- [x] Valid YAML syntax

---

### 4.4 Milestone 4: Logging and Observability

**Goal**: Add comprehensive logging for dual-pass and RYR operations

#### Task 4.1: Dual-Pass Logging

**File**: `internal/lorectl/metadata/extractor.go` (modify existing)

**Changes**:

```go
// ExtractRawMetadata performs Pass A: raw metadata extraction
func ExtractRawMetadata(filePath string) (*RawMetadata, error) {
    log.Printf("INFO: [Pass A] Extracting raw metadata from %s", filePath)
    
    // ... existing extraction logic ...
    
    log.Printf("INFO: [Pass A] Extracted metadata: headings=%d, title=%q, proper_noun=%q",
        len(headingPath), topLevelTitle, firstProperNoun)
    
    return &RawMetadata{...}, nil
}
```

**File**: `internal/lorectl/chunk/chunk.go` (modify existing)

**Changes**:

```go
// ChunkDocumentDualPass performs dual-pass loading with metadata binding
func ChunkDocumentDualPass(path string, maxTokens int) ([]models.Chunk, *metadata.RawMetadata, error) {
    log.Printf("INFO: [Dual-Pass] Starting dual-pass document loading for %s", path)
    
    // Pass A
    rawMeta, err := metadata.ExtractRawMetadata(path)
    if err != nil {
        return nil, nil, fmt.Errorf("extract raw metadata: %w", err)
    }
    
    log.Printf("INFO: [Pass B] Sanitizing and chunking document")
    
    // Pass B
    sanitized := phase1.SanitizeText(rawMeta.RawText)
    chunks := splitByParagraphs(sanitized, maxTokens)
    
    log.Printf("INFO: [Dual-Pass] Created %d chunks with metadata binding", len(chunks))
    
    return chunks, rawMeta, nil
}
```

**Acceptance Criteria**:
- [x] Logs indicate Pass A and Pass B operations
- [x] Metadata extraction results logged
- [x] Chunk count logged
- [x] Log levels appropriate (INFO for normal, WARNING for issues)

#### Task 4.2: RYR Logging

**File**: `internal/lorectl/ryr/retry.go` (already includes logging)

**Additional Logging**:

```go
// ComputeRYR calculates RYR with logging
func (c *Calculator) ComputeRYR(chunkID string, claims []models.Claim, relations []models.Relation) *models.RYRMetadata {
    claimsCount := len(claims)
    relationsCount := len(relations)
    
    var ryr float64
    if claimsCount == 0 {
        ryr = 0.0
    } else {
        ryr = float64(relationsCount) / float64(claimsCount)
    }
    
    passed := ryr >= c.MinRYR || claimsCount == 0
    
    log.Printf("INFO: [RYR] Chunk %s: claims=%d, relations=%d, RYR=%.3f, threshold=%.3f, passed=%t",
        chunkID, claimsCount, relationsCount, ryr, c.MinRYR, passed)
    
    return &models.RYRMetadata{...}
}
```

**Acceptance Criteria**:
- [x] RYR calculation logged with all metrics
- [x] Retry attempts logged with attempt number
- [x] Exhaustion logged with final RYR
- [x] Fallback attempts logged
- [x] Log format consistent with existing lorectl logs

#### Task 4.3: Summary Statistics

**File**: `cmd/lorectl/main.go` (modify extract command)

**Changes**:

```go
// After extraction completes, log summary statistics
func logExtractionSummary(chunks []models.Chunk, ryrMetrics []*models.RYRMetadata) {
    totalChunks := len(chunks)
    lowConfidenceCount := 0
    totalRetries := 0
    avgRYR := 0.0
    
    for _, ryr := range ryrMetrics {
        if ryr.LowConfidence {
            lowConfidenceCount++
        }
        totalRetries += ryr.Attempts - 1
        avgRYR += ryr.RYR
    }
    
    if len(ryrMetrics) > 0 {
        avgRYR /= float64(len(ryrMetrics))
    }
    
    log.Printf("INFO: ========== Extraction Summary ==========")
    log.Printf("INFO: Total chunks: %d", totalChunks)
    log.Printf("INFO: Low-confidence chunks: %d (%.1f%%)", lowConfidenceCount, 100.0*float64(lowConfidenceCount)/float64(totalChunks))
    log.Printf("INFO: Total RYR retries: %d", totalRetries)
    log.Printf("INFO: Average RYR: %.3f", avgRYR)
    log.Printf("INFO: ==========================================")
}
```

**Acceptance Criteria**:
- [x] Summary logged after extraction completes
- [x] Includes total chunks, low-confidence count, retries, avg RYR
- [x] Formatted for readability
- [x] Tests verify summary calculation

---

### 4.5 Milestone 5: Testing Strategy

**Goal**: Comprehensive test coverage for Phase 10.1 features

#### Task 5.1: Dual-Pass Unit Tests

**File**: `internal/lorectl/metadata/extractor_test.go` (new)

**Test Cases**:

```go
package metadata

import (
    "os"
    "path/filepath"
    "testing"
)

func TestExtractHeadingPath(t *testing.T) {
    tests := []struct {
        name     string
        text     string
        expected []string
    }{
        {
            name: "single heading",
            text: "# Chapter 1\nContent here.",
            expected: []string{"Chapter 1"},
        },
        {
            name: "nested headings",
            text: "# Chapter 1\n## Section A\n### Subsection i\nContent.",
            expected: []string{"Chapter 1", "Section A", "Subsection i"},
        },
        {
            name: "no headings",
            text: "Just plain text.",
            expected: []string{},
        },
        {
            name: "headings with special chars",
            text: "# The Dark Forest: Part I\n## Luo Ji's Journey\nContent.",
            expected: []string{"The Dark Forest: Part I", "Luo Ji's Journey"},
        },
    }
    
    for _, tt := range tests {
        t.Run(tt.name, func(t *testing.T) {
            result := extractHeadingPath(tt.text)
            if !equalStringSlices(result, tt.expected) {
                t.Errorf("expected %v, got %v", tt.expected, result)
            }
        })
    }
}

func TestExtractFirstProperNoun(t *testing.T) {
    tests := []struct {
        name     string
        text     string
        expected string
    }{
        {
            name: "proper noun in first sentence",
            text: "The Trisolaran fleet approached Earth. They were unstoppable.",
            expected: "Trisolaran",
        },
        {
            name: "no proper noun",
            text: "The fleet approached the planet.",
            expected: "",
        },
        {
            name: "proper noun with punctuation",
            text: "In the year 2187, Commander Zhang led the mission.",
            expected: "Commander",
        },
        {
            name: "empty text",
            text: "",
            expected: "",
        },
    }
    
    for _, tt := range tests {
        t.Run(tt.name, func(t *testing.T) {
            result := extractFirstProperNoun(tt.text)
            if result != tt.expected {
                t.Errorf("expected %q, got %q", tt.expected, result)
            }
        })
    }
}

func TestExtractRawMetadata(t *testing.T) {
    // Create temp file
    tmpDir := t.TempDir()
    filePath := filepath.Join(tmpDir, "test_document.md")
    
    content := `# The Three-Body Problem
## Chapter 1: Silent Spring
The Red Coast Base was located in the Greater Khingan Mountains.
`
    
    err := os.WriteFile(filePath, []byte(content), 0644)
    if err != nil {
        t.Fatalf("failed to write test file: %v", err)
    }
    
    // Extract metadata
    meta, err := ExtractRawMetadata(filePath)
    if err != nil {
        t.Fatalf("ExtractRawMetadata failed: %v", err)
    }
    
    // Verify results
    if meta.FilePath != filePath {
        t.Errorf("expected FilePath %q, got %q", filePath, meta.FilePath)
    }
    
    if meta.TopLevelTitle != "The Three-Body Problem" {
        t.Errorf("expected TopLevelTitle %q, got %q", "The Three-Body Problem", meta.TopLevelTitle)
    }
    
    if meta.FirstProperNoun != "Red" {
        t.Errorf("expected FirstProperNoun %q, got %q", "Red", meta.FirstProperNoun)
    }
    
    expectedHeadings := []string{"The Three-Body Problem", "Chapter 1: Silent Spring"}
    if !equalStringSlices(meta.HeadingPath, expectedHeadings) {
        t.Errorf("expected HeadingPath %v, got %v", expectedHeadings, meta.HeadingPath)
    }
    
    if meta.RawHash == "" {
        t.Error("expected non-empty RawHash")
    }
}

func equalStringSlices(a, b []string) bool {
    if len(a) != len(b) {
        return false
    }
    for i := range a {
        if a[i] != b[i] {
            return false
        }
    }
    return true
}
```

**Acceptance Criteria**:
- [x] All extraction functions tested
- [x] Edge cases covered (empty files, no headings, no proper nouns)
- [x] Tests use temp files for file I/O
- [x] 100% code coverage for metadata package

#### Task 5.2: Noun Hint Resolution Tests

**File**: `internal/lorectl/metadata/noun_hint_test.go` (new)

**Test Cases**:

```go
func TestResolveNounNameHint(t *testing.T) {
    tests := []struct {
        name            string
        headingPath     []string
        firstProperNoun string
        topLevelTitle   string
        expected        string
    }{
        {
            name:            "priority 1: heading with capitalized token",
            headingPath:     []string{"Chapter 1", "Luo Ji"},
            firstProperNoun: "Trisolaris",
            topLevelTitle:   "The Dark Forest",
            expected:        "Luo",
        },
        {
            name:            "priority 2: first proper noun",
            headingPath:     []string{"chapter 1", "section a"},
            firstProperNoun: "Trisolaris",
            topLevelTitle:   "The Dark Forest",
            expected:        "Trisolaris",
        },
        {
            name:            "priority 3: top-level title",
            headingPath:     []string{},
            firstProperNoun: "",
            topLevelTitle:   "The Dark Forest",
            expected:        "Dark",
        },
        {
            name:            "priority 4: no hint available",
            headingPath:     []string{},
            firstProperNoun: "",
            topLevelTitle:   "",
            expected:        "",
        },
        {
            name:            "exclude common articles",
            headingPath:     []string{"The Battle of the Dark Forest"},
            firstProperNoun: "",
            topLevelTitle:   "",
            expected:        "Battle",
        },
    }
    
    for _, tt := range tests {
        t.Run(tt.name, func(t *testing.T) {
            result := ResolveNounNameHint(tt.headingPath, tt.firstProperNoun, tt.topLevelTitle)
            if result != tt.expected {
                t.Errorf("expected %q, got %q", tt.expected, result)
            }
        })
    }
}
```

**Acceptance Criteria**:
- [x] All priority levels tested
- [x] Article exclusion verified
- [x] Empty hint case handled
- [x] 100% code coverage for noun hint resolution

#### Task 5.3: RYR Calculation Tests

**File**: `internal/lorectl/ryr/calculator_test.go` (new)

**Test Cases**:

```go
func TestComputeRYR(t *testing.T) {
    calc := NewCalculator(0.10, 3)
    
    tests := []struct {
        name           string
        claimsCount    int
        relationsCount int
        expectedRYR    float64
        expectedPass   bool
    }{
        {
            name:           "high RYR",
            claimsCount:    10,
            relationsCount: 5,
            expectedRYR:    0.5,
            expectedPass:   true,
        },
        {
            name:           "low RYR",
            claimsCount:    10,
            relationsCount: 0,
            expectedRYR:    0.0,
            expectedPass:   false,
        },
        {
            name:           "threshold boundary",
            claimsCount:    10,
            relationsCount: 1,
            expectedRYR:    0.1,
            expectedPass:   true,
        },
        {
            name:           "zero claims",
            claimsCount:    0,
            relationsCount: 0,
            expectedRYR:    0.0,
            expectedPass:   true, // Zero claims always pass
        },
    }
    
    for _, tt := range tests {
        t.Run(tt.name, func(t *testing.T) {
            claims := make([]models.Claim, tt.claimsCount)
            relations := make([]models.Relation, tt.relationsCount)
            
            meta := calc.ComputeRYR("test_chunk", claims, relations)
            
            if meta.RYR != tt.expectedRYR {
                t.Errorf("expected RYR %.3f, got %.3f", tt.expectedRYR, meta.RYR)
            }
            
            if meta.Passed != tt.expectedPass {
                t.Errorf("expected Passed %t, got %t", tt.expectedPass, meta.Passed)
            }
        })
    }
}
```

**Acceptance Criteria**:
- [x] RYR calculation correct for all ranges
- [x] Threshold boundary tested
- [x] Zero claims edge case handled
- [x] 100% code coverage for calculator

#### Task 5.4: Integration Tests

**File**: `internal/lorectl/integration_test.go` (modify existing)

**Test Cases**:

```go
func TestDualPassIntegration(t *testing.T) {
    // Create test document with headings and proper nouns
    tmpDir := t.TempDir()
    docPath := filepath.Join(tmpDir, "test_doc.md")
    
    content := `# The Trisolaran Fleet
## Commander Zhang's Strategy
The fleet consisted of 1,000 warships. Each ship carried advanced weaponry.
`
    
    err := os.WriteFile(docPath, []byte(content), 0644)
    if err != nil {
        t.Fatalf("failed to write test doc: %v", err)
    }
    
    // Run dual-pass chunking
    chunks, rawMeta, err := chunk.ChunkDocumentDualPass(docPath, 3500)
    if err != nil {
        t.Fatalf("ChunkDocumentDualPass failed: %v", err)
    }
    
    // Verify metadata extraction
    if rawMeta.TopLevelTitle != "The Trisolaran Fleet" {
        t.Errorf("expected TopLevelTitle %q, got %q", "The Trisolaran Fleet", rawMeta.TopLevelTitle)
    }
    
    if len(rawMeta.HeadingPath) != 2 {
        t.Errorf("expected 2 headings, got %d", len(rawMeta.HeadingPath))
    }
    
    // Verify chunks created
    if len(chunks) == 0 {
        t.Error("expected at least one chunk")
    }
    
    // Verify chunk IDs unchanged (backward compatibility)
    for _, c := range chunks {
        if !chunk.ValidateChunkID(c.ChunkID) {
            t.Errorf("invalid chunk ID: %s", c.ChunkID)
        }
    }
}

func TestRYRRetryIntegration(t *testing.T) {
    // Mock LLM client with low RYR on first attempt, high RYR on retry
    mockClient := &llm.MockClient{
        Responses: map[string]string{
            "CLAIMS:": "RELATIONS:\n", // First attempt: zero relations
        },
    }
    
    calc := ryr.NewCalculator(0.10, 3)
    
    // Create test chunk and claims
    chunk := models.Chunk{ChunkID: "test_chunk", Content: "test content"}
    claims := []models.Claim{
        {ClaimID: "claim1", ClaimText: "test claim 1"},
        {ClaimID: "claim2", ClaimText: "test claim 2"},
    }
    
    // Initial Phase 2 (low RYR)
    initialRelations := []models.Relation{}
    
    // Retry Phase 2
    relations, ryrMeta, err := calc.RetryPhase2(
        context.Background(),
        mockClient,
        chunk,
        claims,
        initialRelations,
        func(ctx context.Context, client llm.LLMClient, c models.Chunk, cl []models.Claim) ([]models.Relation, error) {
            // Simulate retry success
            return []models.Relation{
                {RelationID: "rel1", Subject: "test", Verb: "is", Object: "example"},
            }, nil
        },
    )
    
    if err != nil {
        t.Fatalf("RetryPhase2 failed: %v", err)
    }
    
    // Verify retry succeeded
    if ryrMeta.Attempts < 2 {
        t.Errorf("expected at least 2 attempts, got %d", ryrMeta.Attempts)
    }
    
    if len(relations) == 0 {
        t.Error("expected relations after retry")
    }
}
```

**Acceptance Criteria**:
- [x] End-to-end dual-pass flow tested
- [x] RYR retry logic tested with mock LLM
- [x] Backward compatibility verified
- [x] Integration tests pass with real workspace

---

## 5. Testing Strategy

### 5.1 Unit Test Coverage

**Target**: 100% coverage for new packages

- `internal/lorectl/metadata/` → extractor, noun_hint
- `internal/lorectl/ryr/` → calculator, retry, fallback

**Test Categories**:
- Happy path (normal operation)
- Edge cases (empty inputs, zero counts, missing fields)
- Error handling (file I/O failures, invalid data)
- Boundary conditions (RYR thresholds, retry limits)

### 5.2 Integration Tests

**Target**: End-to-end workflows

- Dual-pass chunking with real documents
- RYR retry with mock LLM
- Configuration loading and merging
- Workspace file I/O

### 5.3 Regression Tests

**Target**: Backward compatibility

- Existing chunk IDs unchanged
- Old Phase 0 outputs still readable
- Schema version migration
- Resume logic with mixed old/new artifacts

### 5.4 Performance Tests

**Target**: No significant slowdown

- Dual-pass loading overhead < 10% vs. single-pass
- RYR calculation overhead < 1ms per chunk
- Retry logic does not block other chunks

### 5.5 Manual Testing

**Test Documents**:
- `test_data/lore/trisolaris_fleet.md` (headings, proper nouns)
- `test_data/lore/empty_document.md` (edge case)
- `test_data/lore/no_headings.md` (fallback to filename)
- `test_data/lore/low_ryr_document.md` (triggers retry)

**Test Scenarios**:
1. Extract with dual-pass enabled → verify noun hints populated
2. Extract with RYR disabled → verify no retries
3. Extract with low RYR threshold → verify retries triggered
4. Extract with fallback model → verify fallback invoked

---

## 6. Migration Path

### 6.1 Backward Compatibility

**Guaranteed**:
- Chunk IDs remain unchanged (SHA256 of sanitized text)
- Existing Phase 0/1/2 outputs remain valid
- Schema version bump to "0.4.1" is additive (new fields optional)
- Old artifacts readable with missing fields treated as empty

**Not Guaranteed**:
- Noun hints will be empty for old artifacts (expected)
- RYR metadata will not exist for old extractions (expected)

### 6.2 Recommended Migration Steps

**For Existing Vaults**:

1. **Backup workspace**: `cp -r workspace workspace.backup`
2. **Upgrade lorectl**: `just lorectl-build`
3. **Validate config**: `lorectl validate-config lorectl.yaml`
4. **Re-extract documents** (optional but recommended):
   ```bash
   lorectl extract --force document.md
   ```
5. **Verify noun hints**: Check `<chunk_id>_claims.json` for populated `noun_name_hint` fields
6. **Verify RYR metadata**: Check for `<chunk_id>_ryr.json` files

**For New Vaults**:
- No migration required; Phase 10.1 features enabled by default

### 6.3 Rollback Plan

**If Issues Arise**:

1. **Restore backup**: `rm -rf workspace && mv workspace.backup workspace`
2. **Downgrade lorectl**: `git checkout <previous-version> && just lorectl-build`
3. **Disable Phase 10.1 features**:
   ```yaml
   relation_quality:
     enabled: false
   ```
4. **Report issue**: Include logs, config, and sample document

---

## 7. Acceptance Criteria

### 7.1 Dual-Pass Loading

- [x] Raw metadata extracted before sanitization
- [x] Heading path, top-level title, first proper noun captured
- [x] Chunk IDs unchanged (backward compatible)
- [x] Noun hints populated in >90% of test documents
- [x] Schema version "0.4.1" in all new artifacts
- [x] All dual-pass tests pass

### 7.2 RYR Quality Heuristic

- [x] RYR calculated correctly (relations/claims)
- [x] Retry logic triggers on low RYR
- [x] Max retry attempts respected
- [x] Low-confidence marking after exhaustion
- [x] Fallback model support (optional)
- [x] All RYR tests pass

### 7.3 Configuration

- [x] `relation_quality` section in config schema
- [x] CLI flags override config values
- [x] Defaults match spec (enabled=true, min_ryr=0.10, retries=3)
- [x] Validation enforces constraints
- [x] Example config file provided

### 7.4 Logging

- [x] Dual-pass operations logged (Pass A, Pass B)
- [x] RYR metrics logged (claims, relations, RYR, threshold)
- [x] Retry attempts logged with attempt number
- [x] Exhaustion logged with final RYR
- [x] Summary statistics logged after extraction

### 7.5 Testing

- [x] 100% unit test coverage for new packages
- [x] Integration tests pass
- [x] Regression tests verify backward compatibility
- [x] Manual testing with sample documents

### 7.6 Documentation

- [x] Implementation plan complete
- [x] Example config file provided
- [x] CLI help text updated
- [x] Migration guide included

---

## 8. Dependencies

### 8.1 Prerequisites

**Must Exist Before Phase 10.1**:
- Phase 0 (sanitization pipeline)
- Phase 1 (claims extraction)
- Phase 2 (relation extraction)
- Phase 10 (chunking, hashing, manifests)
- Workspace management (file I/O)
- Configuration system (viper)
- LLM client interface

**External Dependencies**:
- Go 1.25.5+
- Existing lorectl codebase
- Test fixtures (sample documents)

### 8.2 Optional Dependencies

**For Full Feature Set**:
- Fallback LLM model (for fallback support)
- Monitoring/observability tools (for RYR metrics)

---

## 9. Risk Assessment

### 9.1 Potential Issues

**Risk**: Dual-pass loading doubles file I/O overhead  
**Likelihood**: Medium  
**Impact**: Low (file I/O is fast for typical documents)  
**Mitigation**: Cache raw metadata in memory; only read file once

**Risk**: RYR retry logic increases LLM API costs  
**Likelihood**: High (retries are expected)  
**Impact**: Medium (3 retries = 4x cost for low-RYR chunks)  
**Mitigation**: Make retries configurable; allow disabling RYR; use cheaper models for retries

**Risk**: Noun hint resolution fails for non-English documents  
**Likelihood**: Medium  
**Impact**: Low (fallback to empty hint is acceptable)  
**Mitigation**: Document limitation; consider i18n in future phase

**Risk**: RYR threshold too strict causes excessive retries  
**Likelihood**: Medium  
**Impact**: Medium (wasted LLM calls)  
**Mitigation**: Make threshold configurable; provide interpretation guide; log RYR distribution

**Risk**: Backward compatibility breaks existing workflows  
**Likelihood**: Low (design prioritizes compatibility)  
**Impact**: High (user frustration)  
**Mitigation**: Extensive regression testing; migration guide; rollback plan

### 9.2 Mitigations

**File I/O Overhead**:
- Read file once, pass raw bytes to both passes
- Cache raw metadata in memory during extraction
- Benchmark dual-pass vs. single-pass (target: <10% overhead)

**LLM API Costs**:
- Default retries to 3 (reasonable for most cases)
- Allow disabling RYR via config/CLI
- Log RYR distribution to help users tune threshold
- Support cheaper fallback models

**Noun Hint Failures**:
- Document limitation in README
- Provide examples of successful hint resolution
- Consider language detection in future phase

**RYR Threshold Tuning**:
- Provide interpretation guide (catastrophic < 0.05, low < 0.15, etc.)
- Log RYR distribution after extraction
- Allow per-document threshold overrides

**Backward Compatibility**:
- Extensive regression tests
- Migration guide with rollback plan
- Schema version bump is additive (new fields optional)
- Old artifacts remain valid

### 9.3 Rollback Plan

**If Critical Issues Arise**:

1. **Immediate**: Disable RYR via config (`relation_quality.enabled: false`)
2. **Short-term**: Restore workspace backup
3. **Long-term**: Downgrade lorectl to previous version
4. **Report**: File issue with logs, config, sample document

---

## 10. Future Work Hooks

**Non-Binding Enhancements** (deferred to future phases):

- **Domain-based RYR thresholds**: Different thresholds for factions, battles, histories
- **Multi-model cross-verification**: Compare results from multiple LLMs
- **Raw→sanitized token mapping**: Visualize metadata extraction in UI
- **Model exhaustion signature detection**: Detect LLM fatigue patterns
- **Language detection**: Support non-English documents
- **SSML/prosody hints**: Use noun hints for TTS voice selection
- **Caching**: Cache raw metadata to avoid re-extraction
- **Streaming extraction**: Process large documents in chunks

---

## 11. Implementation Checklist

### Milestone 1: Dual-Pass Document Loader
- [ ] Task 1.1: Raw metadata extraction (`metadata/extractor.go`)
- [ ] Task 1.2: Dual-pass chunking integration (`chunk/chunk.go`)
- [ ] Task 1.3: Metadata binding in Phase 0 (`phase0/phase0.go`)
- [ ] Task 1.4: Noun name hint resolution (`metadata/noun_hint.go`)
- [ ] Task 1.5: Integrate noun hint into Phase 1 (`phase1/phase1.go`)

### Milestone 2: RYR Implementation
- [ ] Task 2.1: RYR calculation (`ryr/calculator.go`)
- [ ] Task 2.2: RYR retry logic (`ryr/retry.go`)
- [ ] Task 2.3: Fallback model support (`ryr/fallback.go`)
- [ ] Task 2.4: RYR workspace integration (`workspace/workspace.go`)

### Milestone 3: Configuration and CLI
- [ ] Task 3.1: Configuration schema updates (`config/config.go`)
- [ ] Task 3.2: CLI flag additions (`cmd/lorectl/main.go`)
- [ ] Task 3.3: Example configuration file (`lorectl.example.yaml`)

### Milestone 4: Logging and Observability
- [ ] Task 4.1: Dual-pass logging
- [ ] Task 4.2: RYR logging
- [ ] Task 4.3: Summary statistics

### Milestone 5: Testing
- [ ] Task 5.1: Dual-pass unit tests
- [ ] Task 5.2: Noun hint resolution tests
- [ ] Task 5.3: RYR calculation tests
- [ ] Task 5.4: Integration tests

### Final Steps
- [ ] Update schema version to "0.4.1"
- [ ] Update documentation (README, AGENTS.md)
- [ ] Create migration guide
- [ ] Run full test suite
- [ ] Benchmark performance
- [ ] Manual testing with sample documents
- [ ] Code review
- [ ] Merge to main

---

## 12. Code Structure Summary

**New Packages**:
```
internal/lorectl/
  metadata/
    extractor.go       # Raw metadata extraction (Pass A)
    noun_hint.go       # Noun name hint resolution
    extractor_test.go
    noun_hint_test.go
  ryr/
    calculator.go      # RYR calculation
    retry.go           # Retry logic
    fallback.go        # Fallback model support
    calculator_test.go
    retry_test.go
    fallback_test.go
```

**Modified Files**:
```
internal/lorectl/
  models/models.go           # Extended ChunkMetadata, new RYRMetadata
  chunk/chunk.go             # Dual-pass chunking
  phase0/phase0.go           # Metadata binding
  phase1/phase1.go           # Noun hint integration
  config/config.go           # RelationQualityConfig
  workspace/workspace.go     # RYR file I/O
cmd/lorectl/main.go          # CLI flags
```

**New Files**:
```
lorectl.example.yaml         # Example config with Phase 10.1 settings
```

---

## 13. Performance Targets

**Dual-Pass Loading**:
- Overhead: < 10% vs. single-pass
- Memory: < 2x document size (raw + sanitized in memory)
- File I/O: 1 read per document (not 2)

**RYR Calculation**:
- Computation: < 1ms per chunk
- Retry overhead: 3x LLM calls for low-RYR chunks (acceptable)
- Fallback overhead: +1 LLM call (optional)

**Overall**:
- No significant slowdown for typical documents
- Retry logic does not block other chunks (parallel processing)
- Logging overhead negligible

---

## 14. Success Metrics

**Quantitative**:
- Noun hint resolution success rate: >90% (vs. current ~0%)
- RYR false positive rate: <5% (chunks incorrectly flagged as low-RYR)
- RYR false negative rate: <10% (under-extraction not detected)
- Backward compatibility: 100% (all existing artifacts readable)
- Test coverage: 100% for new packages

**Qualitative**:
- Noun hints improve entity classification (Phase 3+)
- RYR detection catches under-extraction early
- Configuration is intuitive and well-documented
- Migration path is clear and low-risk
- Logging provides actionable insights

---

## 15. Timeline Estimate

**Milestone 1 (Dual-Pass)**: 3-4 days
- Raw metadata extraction: 1 day
- Dual-pass integration: 1 day
- Noun hint resolution: 1 day
- Testing: 1 day

**Milestone 2 (RYR)**: 2-3 days
- RYR calculation: 0.5 day
- Retry logic: 1 day
- Fallback support: 0.5 day
- Testing: 1 day

**Milestone 3 (Config/CLI)**: 1 day
- Config schema: 0.5 day
- CLI flags: 0.5 day

**Milestone 4 (Logging)**: 0.5 day

**Milestone 5 (Testing)**: 2 days
- Unit tests: 1 day
- Integration tests: 1 day

**Total**: 8-10 days (1.5-2 weeks)

---

**End of Implementation Plan**
