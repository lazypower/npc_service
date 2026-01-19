# Lore Compiler Specification (v0.4.1 — Extraction Pipeline)

(v0.4 — Extraction Pipeline)

> **This version incorporates the adversarial hardening fixes required to ensure determinism, stability, and correctness.** See Section 18 for the full list of architectural changes from v0.3.

A comprehensive, deterministic, resumable extraction pipeline for converting unstructured worldbuilding text into structured semantic data via chunked LLM-assisted parsing.

---

## Phases 0–2: Eligibility → Claims → Relations

The Lore Compiler (`lorectl`) processes documents in discrete phases, each producing structured outputs that feed the next phase. The system guarantees deterministic behavior, stable identifiers, and resumable workflows.

---

## 0. Overview

The Lore Compiler is designed to translate raw lore into machine-actionable data structures while respecting:

- deterministic execution
- incremental, chunk-based processing
- resumability after interruption
- constraints of LLM window sizes

### Defined Phases

- **Phase 0 — Semantic Eligibility**\
  Determines whether a chunk contains extractable factual statements.

- **Phase 1 — Claims Extraction**\
  Converts text into atomic factual claims with supporting evidence.

- **Phase 2 — Relation Extraction**\
  Converts claims/evidence into subject–verb–object relations.

Chunks are the atomic processing units for all phases.

---

## 1. Chunking Model

### 1.1 Chunk Size

Default: **\~3,500 tokens**. Larger documents are sliced sequentially.

### 1.2 Chunk ID

Each chunk receives a deterministic 64-bit ID:

```
chunk_id = hex(sha256(chunk_content)[0:8])
```

Example: `a17c943eb4f28d11`

Properties:

- deterministic
- lexicographically sortable
- collision-safe
- filename-safe

### 1.3 Chunk Output Directory

```
./workspace/chunks/<chunk_id>.json
./workspace/chunks/<chunk_id>_claims.json
./workspace/chunks/<chunk_id>_relations.json
```

### 1.4 Deterministic Sanitization Pipeline (v0.4.2 Addendum)

Before chunking, hashing, or evidence validation, lorectl converts the raw document into a sanitized buffer. The sanitized buffer is the canonical input for:

- chunk boundaries and chunk content
- `chunk_id` hashing
- Phase 0 prompt input
- evidence validation and byte-offset search in Phases 1–2
- claim hashing inputs (`claim_text` + byte offsets)

Sanitization steps (in order):

1. Strip Markdown syntax while preserving visible text (images/links keep label text; heading and emphasis markers removed).
2. Normalize line endings (`\r\n`/`\r` → `\n`).
3. Unicode normalize using NFKC.
4. Remove zero-width and soft-hyphen characters: U+200B, U+200C, U+200D, U+2060, U+00AD.
5. Normalize punctuation: NBSP → space; en/em dashes → `-`; curly quotes → straight quotes.
6. Collapse all whitespace runs to a single space.
7. Lowercase the entire buffer.

Offsets and hashes are computed against the sanitized buffer; there is no back-mapping to raw source offsets.

---

## 2. CLI Command Structure

The CLI is a modular *swiss‑army knife* for all extraction operations.

### Primary Commands

```
lorectl chunk <path>             # produce chunk files with IDs
lorectl run extraction <path>    # run phases 0 → 2
lorectl run phases <0|1|2>       # run individual phases
lorectl resume <path>            # resume missing outputs
```

### Automation-Friendly Example

```
lorectl run extraction ./lore/world/ornata.md
```

Equivalent to:

1. chunk
2. phase0
3. phase1
4. phase2

Raises errors for:

- malformed LLM output
- non-eligible chunks
- missing or corrupted artifacts

---

## 3. Phase Specifications

# Phase 0 — Semantic Eligibility

*(Full LLM prompt moved to Appendix A)*

### Output Format (STRICT)

```
eligible_for_extraction: true|false
reason: <short explanation under 12 words>
confidence: <0-100>
```

**No punctuation**, no commas, no quotes.

### LLM Prompt

*(This is a summarized excerpt. For the full, unabridged Phase 0 LLM prompt, see Appendix A.1 — ****link****.)*

```
ABSOLUTE RULES — DO NOT BREAK:
- Do NOT extract information
- Do NOT summarize the text
- Do NOT list or restate any facts from the text
- ...

OUTPUT FORMAT REQUIREMENTS — DO NOT BREAK:
- Each field must be on its own line
- Never include commas
- Never include quotes
- ...

eligible_for_extraction: true
reason: <short reason>
confidence: <0-100>
```



# Phase 1 — Claims Extraction

*(Full LLM prompt moved to Appendix B)*

### Purpose

Extract atomic factual statements explicitly present in the text.

### Rules

- No inference
- No summarization
- Evidence must be a literal substring
- Evidence must be a literal substring of the sanitized chunk text (Section 1.4), not the raw file
- Multi‑fact sentences → split into multiple claims

### LLM Output (Plaintext)

```
noun_name_hint: <value>

claim: <claim> | <evidence>
```

### Golang Output (JSON)

```json
{
  "claim_id": "<uuid or deterministic index>",
  "claim_text": "...",
  "evidence": "verbatim substring",
  "noun_name_hint": "..."
}
```

### noun\_name\_hint Resolution

1. last element of heading\_path with capitalization
2. first proper noun in first sentence
3. filename stem

### Claims Extraction Prompt

(Exact reconstruction preserved.)

```
CLAIMS:
- <claim> | <evidence>
- ...
```

# Phase 2 — Relation Extraction

*(Full LLM prompt moved to Appendix C)*

### LLM Output Format

```
<subject> | <verb> | <object> || "<evidence>"
```

### Golang JSON Output

```json
{
  "relation_id": "a17c943eb4f28d11_0000",
  "chunk_id": "a17c943eb4f28d11",
  "claim_id": "a17c943eb4f28d11_0000",
  "subject": "...",
  "relation": "...",
  "object": "...",
  "evidence": "..."
}
```

---

# 3.1 Relation-to-Claim Mapping (Deterministic Rules)

### Purpose

Associate each extracted relation with the correct originating claim.

### Rules

1. **Chunk‑local only**\
   Relations for `<chunk_id>` are matched **only** against claims from the same chunk.

2. **Evidence-first matching**\
   Relation evidence must be a substring of a claim's evidence.

3. **First match wins**\
   Deterministic ordering ensures stable results across runs.

4. **Fallback**\
   If no claim matches:

   - relation is marked `unassigned`
   - synthetic claim ID assigned: `<chunk_id>_unassigned_<index>`

5. **Relation ID format**

```
relation_id = <chunk_id>_<0-padded index>
```

6. **Merged document output**\
   All per‑chunk relations → `file.relations.json`.

---

## 3.3 Phase 2 Post‑Processing Flow

### Post‑Processing Responsibilities

- Parse `<subject> | <verb> | <object>` pattern
- Parse evidence substring
- Look up claim match
- Assign deterministic IDs

### Determining IDs

- **claim\_id** → first matching claim evidence
- **relation\_id** → stable index
- **chunk\_id** → from file context

### Final Output

```
file.relations.json
```

Contains all relations for the entire document.

---

# 4. Pipeline Flow

### 4.1 End‑to‑End Execution

```
lorectl run extraction file.md
```

Performs chunk → phase0 → phase1 → phase2.

### 4.2 Resume Behavior

- chunks skipped unless `--force`
- phases rerun only for missing outputs

---

# 5. Fail-Fast Validation

Validates:

- structure
- deterministic keys
- JSON validity
- reason length (< 12 words)

Errors example:

```
Error: chunk a17c943eb4f28d11 returned malformed phase1 output
```

---

# 6. Future Phases (Reserved)

- Phase 3 — Entity Classification
- Phase 4 — Cross‑Chunk Entity Resolution
- Phase 5 — Knowledge Graph Construction
- Phase 6 — Regeneration on Edits

---

# 7. Implementation Notes

## 7.1 Language

Go 1.25+

## 7.2 Libraries

- SHA‑256
- streaming chunker
- schema validation
- LLM interface with deterministic parameters

## 7.3 Model Parameters

```
temperature = 0
top_p = 1
num_predict = high
```

---

# 9. Go Internals (Engineering Specification)

## 9.1 Core Data Structures

```go
type ChunkMetadata struct {
    ChunkID    string `json:"chunk_id"`
    Eligible   bool   `json:"eligible_for_extraction"`
    Reason     string `json:"reason"`
    Confidence int    `json:"confidence"`
}

type Claim struct {
    ClaimID  string `json:"claim_id"`
    Text     string `json:"claim_text"`
    Evidence string `json:"evidence"`
    NounHint string `json:"noun_name_hint"`
}

type Relation struct {
    RelationID string `json:"relation_id"`
    ChunkID    string `json:"chunk_id"`
    ClaimID    string `json:"claim_id"`
    Subject    string `json:"subject"`
    Verb       string `json:"relation"`
    Object     string `json:"object"`
    Evidence   string `json:"evidence"`
}
```

---

## 9.2 Chunking

```go
func ChunkDocument(path string, maxTokens int) ([]string, error)
func ComputeChunkID(chunk string) string
```

---

## 9.3 Phase 0

```go
func RunPhase0(chunk string) (*ChunkMetadata, error)
func ParsePhase0Output(raw string) (*ChunkMetadata, error)
```

---

## 9.4 Phase 1

```go
func RunPhase1(chunkID, chunk string) ([]Claim, error)
func ParseClaimsOutput(raw string, chunkID string) ([]Claim, error)
func BuildClaimID(chunkID string, index int) string
```

---

## 9.5 Phase 2

```go
func RunPhase2(chunkID string, claims []Claim) ([]Relation, error)
func ParseRelationsOutput(raw string) ([]Relation, error)
func AssignRelations(chunkID string, relations []Relation, claims []Claim) ([]Relation, error)
func BuildRelationID(chunkID string, index int) string
```

---

## 9.6 File I/O

```go
func WriteChunkMetadata(path string, meta *ChunkMetadata) error
func WriteClaims(path string, claims []Claim) error
func WriteRelations(path string, relations []Relation) error
```

---

## 9.7 Validation

```go
func ValidateClaims(claims []Claim) error
func ValidateRelations(relations []Relation) error
func ValidatePhase0(meta *ChunkMetadata) error
```

---

## 9.8 Deterministic Guarantees

- Identical input → identical output
- Stable ordering
- Immutable Chunk IDs

---

# 10. Document-Level Output Schemas

This section defines the exact JSON structures for all document-level outputs produced after Phase 2.

## 10.1 `file.chunks.json`

Represents the ordered list of chunks for a document.

```json
{
  "document": "<filename>",
  "chunks": [
    {
      "chunk_id": "<chunk_id>",
      "index": <0-based order>,
      "offset_bytes": <byte offset in source file>,
      "offset_tokens": <token offset>,
      "length_tokens": <token count>
    }
  ]
}
```

**Rules:**

- Chunks appear **in document order**, not lexicographic hash order.
- Offsets allow reconstructing document/claims mapping.
- `chunk_id` MUST match the deterministic SHA-256 prefix rules.

---

## 10.2 `file.claims.json`

Merged output of all claims from all chunks belonging to one document.

```json
{
  "document": "<filename>",
  "claims": [
    {
      "claim_id": "<16-hex sha256 hash>",
      "chunk_id": "<chunk_id>",
      "claim_text": "...",
      "evidence": "...",
      "offset_start_bytes": <int>,
      "offset_end_bytes": <int>,
      "full_sentence": "...",
      "noun_name_hint": "..."
    }
  ]
}
```

**Rules:**

- Claims are ordered \*\*by ascending \*\*\`\`, NOT by extraction order.
- `claim_id` MUST be computed as:

```
sha256(claim_text + offset_start_bytes + offset_end_bytes)[0:16]
```

- Claims from ineligible chunks are omitted.
- Empty claim sets are valid.

---

## 10.3 `file.relations.json`

Merged output of all relations from all chunks.

```json
{
  "document": "<filename>",
  "relations": [
    {
      "relation_id": "<chunk_id>_<index>",
      "chunk_id": "<chunk_id>",
      "claim_id": "<claim_id>",
      "subject": "...",
      "relation": "...",
      "object": "...",
      "evidence": "..."
    }
  ]
}
```

**Rules:**

- Relations preserve ordering by chunk, then index.
- `claim_id` MUST reference a claim within the same chunk unless `unassigned`.
- Unassigned relations use synthetic IDs: `<chunk_id>_unassigned_<index>`.
- Evidence MUST be copied verbatim.

---

# 11. Example Workspace Layout

```
project/
  lore/
    ornata.md
    orinth.md

  workspace/
    chunks/
      <chunk_id>.json
      <chunk_id>_claims.json
      <chunk_id>_relations.json

    file.claims.json
    file.relations.json
    file.chunks.json
```

```
project/
  lore/
    ornata.md
    orinth.md

  workspace/
    chunks/
      a17c943eb4f28.json
      a17c943eb4f28_claims.json
      a17c943eb4f28_relations.json

    file.claims.json
    file.relations.json
    file.chunks.json
```

---

# 13. Schema Requirements & Determinism (v0.4 — Hardened)

> **Major revision:** v0.4 introduces content-hash IDs, byte-offset evidence mapping, tokenizer-agnostic chunking, and relaxed Phase 0 validation rules to eliminate the nondeterministic failure cases identified during adversarial review.

This section defines the required schemas, ordering rules, stability guarantees, and zero‑claim/zero‑relation behaviors necessary for deterministic, resumable execution in the lorectl extraction pipeline.

---

## 13.1 Top‑Level Document Schemas

### **file.claims.json**

```json
{
  "schema_version": "0.3",
  "document": "<filename>",
  "claims": [ Claim ]
}
```

### **file.relations.json**

```json
{
  "schema_version": "0.3",
  "document": "<filename>",
  "relations": [ Relation ]
}
```

### **file.chunks.json**

```json
{
  "schema_version": "0.3",
  "document": "<filename>",
  "chunks": [
    {
      "chunk_id": "<chunk_id>",
      "offset": <byte_offset_or_index>
    }
  ]
}
```

### **Per‑Chunk Files**

Each chunk‑level artifact MUST embed:

```
"schema_version": "0.3"
```

Artifacts:

- `<chunk_id>.json` — Phase 0 metadata only
- `<chunk_id>_claims.json` — array of Claim objects (may be empty)
- `<chunk_id>_relations.json` — array of Relation objects (may be empty)

---

## 13.2 Ordering Rules (Deterministic)

### **Claims Ordering**

- Claims must be sorted **ascending by \*\*\*\*\*\*\*\*\*\*\*\***\`\`.
- `claim_id` format: `<chunk_id>_<zero‑padded index>`.

### **Relations Ordering**

- Relations sorted **ascending by \*\*\*\*\*\*\*\*\*\*\*\***\`\`.
- `relation_id` format: `<chunk_id>_<zero‑padded index>`.

### **Chunk Ordering**

In `file.chunks.json`:

- `chunks[]` sorted **alphabetically by \*\*\*\*\*\*\*\*\*\*\*\***\`\`.
- This naturally preserves document order because sequential chunks produce sequential IDs.

For any future multi‑document workflows, sort by `(document_name, chunk_id)` tuples.

---

## 13.3 ID Stability Guarantees

ID stability across runs is required unless input text or chunking configuration changes.

### **Chunk IDs**

Deterministic:

```
sha256(chunk_content)[0:8]
```

If chunk size config changes, chunk IDs necessarily change.

### **Claim IDs**

Deterministic creation via:

```
<chunk_id>_<ordinal index within that chunk>
```

### **Relation IDs**

Deterministic creation via:

```
<chunk_id>_<ordinal index within that chunk's relations>
```

### **Stability Contract**

Outputs MUST be identical across runs if:

1. Document text has not changed.
2. Chunk size configuration has not changed.
3. Prior‑phase outputs for a given chunk have not changed.

If any earlier phase output changes → **all downstream phases must re‑run**.

---

## 13.4 Zero‑Claim / Zero‑Relation Handling

### **Phase 0 = false**

- Write `<chunk_id>.json` with metadata.
- **Do NOT produce** `_claims.json` or `_relations.json` for this chunk.
- Skip Phase 1 and Phase 2 entirely.

### **Phase 1 produces zero claims**

- Write `<chunk_id>_claims.json` as:

```
[]
```

- **Skip Phase 2**.
- **Do NOT produce** a relations file.

### **Phase 2 produces zero relations**

If Phase 1 produced claims but none yield relations:

- Emit `<chunk_id>_relations.json` as:

```
[]
```

### **Document‑Level Merges**

Regardless of chunk contents:

- `file.claims.json` MUST always be produced.
- `file.relations.json` MUST always be produced.

This guarantees downstream tools always see stable document‑level outputs.

---

## 13.5 Deterministic Relation→Claim Mapping Rules

These rules govern how relations are bound to claims.

### 1. **Chunk‑Local Only**

A relation may only match claims within its **same chunk**.

### 2. **Evidence‑First Matching**

A relation's evidence substring MUST appear within a claim's evidence.

### 3. **First Match Wins**

Claims are checked in deterministic ID order. The first evidence match becomes the assigned `claim_id`.

### 4. **Fallback Assignment**

If no claim evidence matches:

- Relation is marked as **unassigned**.
- Synthetic ID created:

```
<chunk_id>_unassigned_<index>
```

### 5. **Merged Output**

All chunk‑level relations flatten into `file.relations.json`.

---

## 13.6 Implementation Requirements for Determinism

### **Sorting Requirements**

- Claims sorted by `claim_id`.
- Relations sorted by `relation_id`.
- Chunks sorted by `chunk_id`.

### **Validation Requirements**

- Reject malformed claim or relation structures.
- Reject unexpected fields.
- Validate schema\_version.

### **Consistency Requirements**

- Identical input MUST yield identical output.
- Modifying early stages INVALIDATES downstream caches.

---

# 14. Runtime Contracts (Revised for v0.4)

> **Determinism guarantees updated:** deterministic behavior now requires a stable local model or a remote backend with explicit deterministic decode guarantees. & Chunk Metadata Schema

## 14.1 Chunk Metadata Schema (Phase 0 Output)

Each chunk's metadata file `<chunk_id>.json` MUST conform to the following structure:

```json
{
  "schema_version": "0.3",
  "chunk_id": "<chunk_id>",
  "eligible_for_extraction": true,
  "reason": "<short reason>",
  "confidence": <0-100>,
  "offset_bytes": <int>,
  "offset_tokens": <int>,
  "length_tokens": <int>
}
```

### Requirements

- All fields are REQUIRED.
- `offset_bytes`, `offset_tokens`, and `length_tokens` MUST reflect the chunk’s exact position and tokenization.
- If `eligible_for_extraction = false`, no `_claims.json` or `_relations.json` files are emitted for this chunk.

---

## 14.2 Runtime Exit Codes

Lorectl commands MUST emit deterministic exit codes for automation and CI workflows.

```
0   — success
10  — malformed Phase 0 output
11  — malformed Phase 1 output
12  — malformed Phase 2 output
20  — invalid or missing chunk artifacts
30  — unexpected internal error
```

Rules:

- A run MUST stop immediately upon encountering a malformed or missing artifact.
- Partial success is allowed only when explicitly using `resume`.

---

## 14.3 Pipeline Runtime Guarantees

The extraction pipeline MUST guarantee the following properties:

### Deterministic Guarantees

- Identical input and configuration MUST produce identical output.
- Chunk IDs, Claim IDs, and Relation IDs MUST be stable.
- Output ordering MUST follow the rules defined in Section 13.

### Resumability Guarantees

- Rerunning `lorectl resume` MUST reprocess only missing or invalidated artifacts.
- Modifying an earlier phase output (0 or 1) MUST invalidate all downstream phases.

### Provenance Guarantees

- Every claim MUST contain a verbatim substring from the original document.
- Every relation MUST reference a verbatim evidence substring.
- No hallucinated subjects, verbs, or objects may appear.

### Error Handling Guarantees

- The system MUST fail-fast on structural validation errors.
- All malformed LLM output MUST be rejected with a nonzero exit code.

---

# 15. Runtime Contracts & Testing Model

## 15.1 Testing Philosophy (Unit vs Integration)

The pipeline has deterministic components (chunking, parsing, mapping) and nondeterministic components (LLM output). Tests are separated accordingly.

---

## 15.2 Unit Tests (Default)

Unit tests MUST:

- never call an LLM backend
- run deterministically
- use static fixtures for Phase 0/1/2 outputs
- validate:
  - chunking correctness
  - deterministic ID generation
  - ordering rules for claims/relations/chunks
  - schema validity
  - fail‑fast behavior
  - file I/O logic

Unit tests MUST run by default in CI.

---

## 15.3 LLM Integration Tests (Opt‑In)

Integration tests MUST:

- require explicit enablement via build tag `-tags=integration` or env `LORECTL_TEST_LLM=1`
- require a running LLM backend with appropriate models

Integration tests MUST validate:

- end‑to‑end prompt execution
- output formatting and parseability
- fallback/retry logic

Integration tests MUST NOT:

- enforce time budgets on LLMs
- require deterministic output across different backends
- run by default in CI

Expected nondeterminism:

- latency
- minor formatting drift
- tokenizer differences

---

## 15.4 Fixture‑Based Mocking (Future)

Future optional features may include:

- golden‑file fixtures for LLM outputs
- mock LLM server for CI pipelines
- canned formatting‑error simulations

These MUST NOT be required for core correctness.

---

## 15.5 Execution Guarantees

The following MUST hold:

- deterministic logic remains testable with no LLM
- LLM‑dependent tests only run when explicitly enabled
- CI should not require external model hosting

This ensures lorectl remains predictable, portable, and contributor‑friendly.

---

# 16. Exit Codes

The CLI must communicate failure modes deterministically using explicit exit codes.

## 16.1 Exit Code Table

| Code  | Meaning               | Description                                                                       |
| ----- | --------------------- | --------------------------------------------------------------------------------- |
| **0** | Success               | All phases completed or skipped correctly.                                        |
| **1** | CLI usage error       | Invalid flags, invalid subcommand, missing path, etc.                             |
| **2** | Filesystem error      | Cannot read or write required files, workspace missing, etc.                      |
| **3** | Chunking failure      | Unable to chunk document, tokenization error, or chunk generation failure.        |
| **4** | Phase 0 failure       | LLM output malformed, missing required lines, or validation failure.              |
| **5** | Phase 1 failure       | Invalid claim lines, invalid evidence pairing, JSON schema violation.             |
| **6** | Phase 2 failure       | Invalid relation lines, malformed triple, assignment failure.                     |
| **7** | Merge failure         | Could not assemble document‑level claims/relations files.                         |
| **8** | Determinism violation | Regeneration produced outputs differing from cached phases when inputs unchanged. |

## 16.2 Behavior Rules

- Exit codes MUST be consistent across platforms (Linux, macOS).
- Only **one** exit code is emitted per invocation.
- Exit codes represent **root cause**, not cascading failures.
- All CLI tools (`chunk`, `run`, `resume`) inherit these semantics.

---

# 17. Contract Guarantees

This section summarizes all system‑wide guarantees the pipeline MUST uphold.

## 17.1 Deterministic Output

`lorectl` guarantees that for identical inputs:

- Chunking produces the same number of chunks with the same `chunk_id`s.
- Claims extracted from a chunk are byte‑for‑byte identical.
- Relations produced are identical.
- Document‑level merges are identical.

If any upstream artifact changes, downstream outputs MUST be regenerated.

## 17.2 Stability of Identifiers

- `chunk_id` stability guaranteed unless the text or chunk-size changes.
- `claim_id` stability guaranteed unless Phase 1 output changes.
- `relation_id` stability guaranteed unless Phase 2 output or claim mapping changes.

## 17.3 Schema Forward Compatibility

- Every artifact embeds `schema_version`.
- Future minor versions must preserve existing field meanings when possible.
- Major version changes MUST increment schema version and may break compatibility.

## 17.4 Failure Transparency

- All failures must be detectable through exit codes.
- All write operations must be atomic (temp file → rename).
- No phase may silently skip malformed input.

## 17.5 Workspace Integrity

- Every generated file must be valid JSON (except Phase 0’s plain‑text format).
- Empty outputs (`[]`) are valid for claims/relations.
- Missing or partial outputs MUST result in explicit errors.

---

# Appendix A

— Full Phase 0 LLM Prompt

```
ABSOLUTE RULES — DO NOT BREAK:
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
</document>
```



# Appendix B — Full Phase 1 Claims Extraction Prompt

```
Your task: Read the provided text and extract ONLY statements that are explicitly present in the text.
Do NOT infer, interpret, summarize, or add missing information.

Output MUST follow this exact format:

CLAIMS:
- <claim text> | <verbatim substring from the text that supports the claim>
- <claim text> | <verbatim substring from the text that supports the claim>

RULES:
1. Only extract claims explicitly present in the text.
2. Evidence must be a direct substring copied from the text.
3. If the text provides no claims, return all sections empty.
4. If no relations exist, leave RELATIONS empty.
5. Use bullet lists exactly as shown. No numbering.
6. Do not output ANY text outside the specified format.
7. Do not add explanations, apologies, or commentary.
8. Do not infer missing subjects, verbs, or objects. Use only what appears in the text.
9. Split multi-fact sentences into multiple bullet points.

---
<document>
%s
</document>
```



# Appendix C — Full Phase 2 Relation Extraction Prompt

```
You are a relation extraction engine.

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
4. Use BE-verbs (“is”, “are”, “was”, “were”) ONLY when the evidence contains them.
5. Every relation MUST reference the specific EVIDENCE line that supports it.
6. You MUST output relations in this exact format:

<subject> | <verb> | <object> || "<verbatim substring>"

7. Do not output CLAIMS.
8. Do not output EVIDENCE.
9. Do not summarize.
10. Do not add commentary.

If no relations exist, output:

RELATIONS:

---
<document>
%s
</document>
```

---

# 18. v0.4 Architectural Changes (Adversarial Hardening)

This section documents all major specification changes introduced in v0.4.

## 18.1 Chunking Model (Tokenizer-Agnostic)

Chunking is no longer dependent on model tokenization.

### New Rules:

- Chunk boundaries MUST NOT be based on LLM token counts.
- Valid strategies include:
  - paragraph-based chunking
  - Markdown heading–based chunking
  - fixed-size byte windows with overlap
- Chunk IDs remain `sha256(chunk_content)[0:8]`, but chunk stability is now independent of backend tokenizers.

## 18.2 Claim ID Redesign (Hash-Based)

Ordinal indexing (`<chunk_id>_0000`) is removed.

### New Claim ID Format:

```
claim_id = sha256(claim_text + evidence_byte_range)[0:12]
```

This guarantees stability unless the claim itself changes.

## 18.3 Relation-to-Claim Mapping (Byte Offsets Required)

String matching is no longer used.

### New Requirements:

- Phase 1 MUST emit **byte offsets** for each evidence span.
- Phase 2 MUST emit **byte offsets** for each relation’s evidence.
- Mapping is based on overlapping byte ranges.

This eliminates the "Ghost Claim" nondeterminism.

## 18.4 Phase 0 Reason Field (Relaxed Validation)

The strict `<12 words` rule is removed.

### New Behavior:

- Excessively long reasons are **auto-truncated**.
- Punctuation is normalized.
- Phase 0 IS NOT allowed to fail due to reason formatting.

## 18.5 Determinism Requirements (Clarified)

The previous assumption that API-based LLMs are deterministic was incorrect.

### New Contract:

Determinism is guaranteed **only when using**:

1. A local model, or
2. A remote model that explicitly supports deterministic decode modes.

If neither is true:

- `lorectl` MUST NOT fail with determinism errors.
- A warning is emitted instead.

## 18.6 Full Sentence Context for Relations

Phase 1 MUST now emit:

- atomic claims **and**
- the full original sentences containing them.

Phase 2 may use both.

This resolves semantic loss.

## 18.7 Workspace Schema Updates

All per-claim and per-relation entries now include:

```
offset_start_bytes
offset_end_bytes
```

These fields are required for deterministic mapping.

---

# 19. Additional Hardening for v0.4.1 (Adversarial Patch)

This section incorporates the adversarial review findings against v0.4 and patches the specification accordingly. These clarifications and rules are **normative** and MUST be enforced in the next implementation cycle.

## 19.1 Phase 1 Prompt–Contract Synchronization

**Problem:** v0.4 requires Phase 1 to emit both atomic claims *and the full original sentence*, but Appendix B does not request this.

**Resolution — NEW required Phase 1 fields:**

Each extracted claim MUST now provide:

```
claim_text
full_sentence
raw_evidence_string
```

### UPDATED Phase 1 LLM Output Format

Append to the Phase 1 prompt (Appendix B):

```
For each extracted claim, you MUST also output the full sentence from which the claim was derived.
Format:
- <claim text> | <evidence substring> | <full original sentence>
```

Parsers MUST reject outputs missing the third field.

---

## 19.2 Byte Offsets Are Computed by Go, NOT the LLM

**Problem:** LLMs cannot reliably compute byte offsets.

### NEW RULE

The LLM MUST NOT attempt to produce byte offsets.

Instead:

- Phase 1 emits `raw_evidence_string`.
- Phase 2 emits `raw_relation_evidence_string`.
- Go MUST compute all offsets using deterministic byte‑search within the sanitized chunk buffer (Section 1.4).
- Evidence validation uses the same sanitization pipeline before substring checks.

### NEW REQUIRED FIELDS (Go‑generated)

```
offset_start_bytes
offset_end_bytes
```

These are **NOT** provided by the LLM. They MUST be computed after parsing.

---

## 19.3 Ambiguous Evidence Handling (Duplicate Substrings)

**Problem:** An evidence substring may appear multiple times in a chunk.

### NEW DISAMBIGUATION RULES

When `raw_evidence_string` occurs multiple times:

1. If Phase 1 includes full\_sentence, Go MUST locate the sentence first, then the evidence within that sentence.
2. If full\_sentence also appears multiple times (rare), Go MUST:
   - associate the relation with **every matching claim**, OR
   - assign a special synthetic ID:

```
<chunk_id>_ambiguous_<hash>
```

The default behavior is **multi‑mapping** unless the user enables a stricter mode.

This prevents misassignment and preserves provenance.

---

## 19.4 Hash Length Expansion for Claim IDs

**Problem:** 12 hex chars (48 bits) is insufficient for large corpora.

### NEW CLAIM ID FORMAT

```
claim_id = sha256(claim_text + evidence_byte_range)[0:16]
```

This expands entropy from 48 → 64 bits.

Future major versions may expand further.

---

## 19.5 Determinism Warning vs Exit Code 8

**Problem:** v0.4 created contradictory rules around determinism warnings.

### NEW RULE

If backend determinism is *not guaranteed*, then:

- **Exit Code 8 MUST NOT be emitted.**
- `lorectl` logs a warning instead.
- Determinism checks are skipped.

If backend **does** claim determinism, Exit Code 8 remains valid.

---

## 19.6 Required Prompt Updates

### Phase 1 Prompt Fix

Append to Appendix B:

```
For each claim, include the full original sentence containing the evidence.
Format:
CLAIMS:
- <claim> | <evidence> | <full sentence>
```

### Phase 2 Prompt Fix

Append to Appendix C:

```
You MUST output the raw evidence string exactly as it appears in the text.
You MUST NOT output byte offsets.
```

---

## 19.7 Summary of v0.4.1 Hardening

The following MUST now be true:

- Phase 1 emits `full_sentence`.
- LLMs do NOT compute byte offsets.
- Go computes all offsets deterministically.
- Duplicate substring cases MUST NOT cause nondeterministic mapping.
- Claim hash length increased to 16 hex chars.
- Determinism exit codes behave consistently.
- Prompts updated to reflect new required fields.

---

# 20. Summary of Guarantees in v0.4.1

v0.4.1 resolves the adversarial issues found post‑v0.4 release and restores the determinism, provenance, and stability goals of lorectl.

All downstream implementers MUST treat this as the authoritative version.

---

# 20. Summary of Guarantees in v0.4.1

- IDs are content-hash based → stable even when claim ordering changes.
- Chunking no longer depends on tokenizers.
- Relation→claim mapping is offset-based → deterministic.
- Phase 0 cannot fail due to wording.
- Determinism warnings replace hard failures when backend isn't deterministic.
- Original sentence context preserved → improved relation extraction.
- Schema updated to include byte offsets everywhere.

*(End of v0.4.1 patch notes.)*\*

---

# 21. v0.4.2 — Relation Identity Model (Option 1: Stable Per‑Chunk Ordinals)

This section formalizes the **Option 1** behavior for relation identity stability, as requested. The goal is to preserve simplicity and interpretability of relation IDs while maintaining deterministic behavior under all non‑adversarial conditions.

## 21.1 Rationale

Earlier versions explored hash‑based relation IDs, but this introduced unnecessary complexity without clear benefits. Since relations are fundamentally *derivative artifacts* (produced only after claims exist), their identity does not need to encode semantic content.

Instead, we adopt the simpler and more deterministic model:

```
relation_id = <chunk_id>_<zero-padded ordinal index>
```

This keeps relation IDs:

- **stable**, as long as the *set and order* of extracted relations remains unchanged
- **local**, meaning collisions cannot occur across chunks
- **deterministic**, because ordering rules are well‑defined (Section 13.2)

This model is easier to reason about, easier to debug, and easier to preserve across regenerations.

---

## 21.2 ID Generation Rules (Normative)

For each chunk:

1. Relations are collected in a deterministic sequence.
2. The index of each relation MUST reflect its position in that sequence.
3. The canonical ID is:

```
<chunk_id>_<index>
```

Where:

- `<chunk_id>` is the 64‑bit content hash defined in Section 1.2
- `<index>` is a **zero‑padded decimal integer**, starting from 0000

### Example

```
chunk_id: a17c943eb4f28d11
relation indices: 0,1,2
→ relation_ids:
- a17c943eb4f28d11_0000
- a17c943eb4f28d11_0001
- a17c943eb4f28d11_0002
```

---

## 21.3 When Relation IDs Change

Relation IDs MUST remain stable across runs **unless** one of the following occurs:

1. **Phase 1 output changes** (claims added/removed/modified)
2. **Phase 2 extraction changes** (relations added/removed/modified)
3. **Relation ordering rules change** (unlikely in stable versions)

These constitute *legitimate schema‑level drift* and MUST trigger regeneration of downstream artifacts.

Relation IDs **must not** drift due to:

- nondeterministic LLM output formatting
- whitespace or punctuation changes
- evidence substring collisions
- tokenizer or model shifts

These cases are handled by the rules in Sections 19.2 and 19.3.

---

## 21.4 Interaction With Evidence Offsets

Relation IDs do **not** embed byte‑offset information. They are purely positional.

This separation of concerns ensures:

- relation identity remains simple and predictable
- offset‑based mapping remains fully deterministic
- users debugging extraction runs can easily trace the ordering

Byte offsets continue to be stored as:

```
offset_start_bytes
offset_end_bytes
```

Found inside the relation object itself.

---

## 21.5 Synthetic Relation IDs

When a relation cannot be assigned to a claim (see Section 13.5.4), its `claim_id` becomes synthetic.

Relation IDs, however, remain ordinal:

```
relation_id: <chunk_id>_<index>
claim_id: <chunk_id>_unassigned_<subindex>
```

This ensures no ambiguity between:

- a relation lacking a claim assignment, and
- the identity of the relation itself

Both remain deterministic and stable.

---

## 21.6 Summary of Option 1 Guarantees

Option 1 provides:

- **Deterministic relation ordering**
- **Stable relation IDs** across runs when inputs do not change
- **No semantic hashing**, reducing collision and opacity risks
- **Clear provenance and traceability**, because IDs are derived from order
- **Compatibility with existing v0.4/v0.4.1 schemas**

This identity model SHOULD remain the default unless future evidence suggests that semantic hashing is required for cross‑document deduplication.

*(End of v0.4.2 addition.)*

---

## 22 Configuration File Support (YAML)

This section defines the optional YAML-based configuration system for `lorectl`. The configuration file allows users to specify global defaults for LLM interaction, per-phase overrides, chunking parameters, and workspace behavior. All configuration values may be overridden by CLI flags.

### 22.1 Configuration File Overview

`lorectl` MAY load an optional configuration file named `lorectl.yaml` or a file explicitly provided via the `--config` flag. If present, the configuration file is parsed at startup and merged with CLI arguments.

### 22.2 Precedence Rules

Configuration values are resolved according to the following hierarchy:

1. **CLI flags** (highest precedence)
2. **YAML configuration file**
3. **Built-in defaults** (lowest precedence)

Any value provided via CLI MUST override YAML.

### 22.3 Top-Level Structure

The configuration file MUST conform to the following top-level structure:

```yaml
llm:               # Global defaults for all phases
  base_url: "http://localhost:11434"
  api_key: ""
  model: "llama3"
  timeout: "60s"       # Duration string

phases:            # Optional per-phase overrides
  phase0:
    model: "phi3-medium"
    timeout: "45s"
  phase1:
    model: "mistral-small"
  phase2:
    model: "qwen2.5-7b-instruct"
    timeout: "90s"

chunking:
  max_tokens: 3500

workspace:
  path: "./workspace"
  force: false
```

### 22.4 Global LLM Block

The `llm` block defines global defaults used unless overridden by CLI flags or by per-phase configuration.

SUPPORTED FIELDS:

* `base_url`: LLM inference endpoint
* `api_key`: Optional authentication token
* `model`: Default model name
* `timeout`: Maximum duration allowed for a single LLM call

### 22.5 Phase-Level LLM Overrides

The `phases` block allows specifying overrides for any phase of the extraction pipeline.

For each phase (e.g., `phase0`, `phase1`, `phase2`):

* Fields MAY be omitted.
* Any field provided MUST override the global default for that phase.
* Phases not present MUST inherit all global fields.

Example:

```yaml
phases:
  phase1:
    model: "mistral-small"   # only model overridden
```

### 22.6 Chunking Parameters

The `chunking` block defines configuration for Phase 0 document segmentation.

SUPPORTED FIELD:

* `max_tokens`: Maximum token size per chunk.

### 22.7 Workspace Configuration

The `workspace` block defines how and where processing artifacts are written.

SUPPORTED FIELDS:

* `path`: Filesystem location of the workspace root
* `force`: Equivalent to `--force`; REQUIRES reprocessing existing outputs if true

### 22.8 Deterministic Reprocessing and Config Hashing

Implementations SHOULD compute a hash of the full effective configuration (post-merge) and store it in workspace metadata.

If the configuration changes between runs, downstream phases MUST be invalidated.

### 22.9 Error Handling

`lorectl` MUST fail fast if:

* The configuration file cannot be parsed
* Invalid fields or unexpected structures are encountered

Warnings MAY be emitted for deprecated fields.

### 22.10 Absence of Configuration File

If no configuration file is found and none is provided:

* Built-in defaults apply
* CLI flags MAY override these defaults

`lorectl` MUST NOT create a configuration file automatically.

---

## Phase Execution Reliability: Automatic Retry Semantics

### Overview

LLMs exhibit nondeterministic failure patterns (API errors, malformed output, partial JSON, hallucinated fields).
To ensure pipeline stability, each lorectl phase MAY perform automatic retry attempts before failing.

### Behavioral Requirements

#### R1 — Retry Loop Per Phase

Every phase that issues an LLM request MAY retry the phase operation according to configuration.
A retry consists of re-executing the phase’s LLM call, then re-running the associated parsing logic.

#### R2 — Retry Conditions
A retry MUST occur when any of the following happen:
	•	The LLM request fails (transport error, non-200 response, timeout).
	•	The LLM returns invalid or unparsable output.
	•	The parser returns an error related to structure, schema mismatch, or missing required fields.

Retries MUST NOT occur for:
	•	Internal logic errors unrelated to LLM output.
	•	User misconfiguration (e.g. missing file paths).

#### R3 — Retry Termination Rules

Retrying stops when:
	1.	A full phase run produces valid parsed output AND passes internal phase validation checks.
	2.	The configured maximum number of attempts has been reached.

If max attempts are exhausted, the phase MUST fail with a descriptive error including:
	•	number of attempts
	•	last known error
	•	phase name

### Configuration Additions

A new top-level retries block is introduced in the lorectl config schema:

```
retries:
  enabled: true                # global enable/disable for retries
  max_attempts: 5              # default retry count per phase
  backoff_initial_ms: 200      # initial sleep duration before retrying
  backoff_multiplier: 1.5      # exponential backoff multiplier
```
Rules
	•	If enabled: false, lorectl performs zero retries and fails immediately.
	•	max_attempts MUST be ≥ 1.
	•	Backoff is calculated as:

next_delay = backoff_initial_ms * (backoff_multiplier ^ (attempt - 1))

### CLI Extensions

Lorectl introduces the following flags:
```
--retries-enabled                 # override config; enable retry logic
--no-retries                      # disable retry logic
--max-retries <N>                 # override max_attempts
--retry-backoff <duration>        # sets backoff_initial_ms
```
Priority order (highest → lowest):

CLI args > config file > default values

## Phase Execution Model (Revised)

Each phase will follow this exact retry execution contract:

for attempt in 1..max_attempts:
    llm_out = callLLM()
    if err: retry

    parsed = parse(llm_out)
    if err: retry

    return success

return phase_failure

This logic applies to:
	•	Phase 0 (sanitized prompt generation)
	•	Phase 1 (claim extraction)
	•	Phase 2 (relation extraction)
	•	All future phases (unless explicitly exempted)

