🜁 Phase 10.1 — Metadata Integrity & Relation Quality Enhancements

(Addendum to Phase 10: Chunking, Hashing, and Manifest Construction)
Schema Version: 0.4.1

⸻

1. Purpose

Phase 10 established the core chunking pipeline, hashing rules, manifests, and metadata structures.
However, two significant issues were discovered during downstream development:
	1.	Sanitization destroyed metadata-critical signals
(capitalization, proper nouns, heading structure)
	2.	Phase 2 extraction sometimes produces structurally-valid but semantically-thin relation sets
(LLM fatigue, under-extraction, prompt drift)

Phase 10.1 addresses these issues through two standardized enhancements:
	•	Dual-Pass Document Loading for Metadata Integrity
	•	Relation Yield Ratio (RYR) Quality Heuristic

These changes improve correctness, observability, and long-term stability without altering chunk identity or schema contracts.

⸻

2. Dual-Pass Document Loading

2.1 Problem Summary

Phase 10 introduced sanitization before metadata extraction.
This unintentionally destroyed signal required for:
	•	noun_name_hint resolution
	•	heading-based inference
	•	capitalization detection
	•	proper noun analysis

As a result:
	•	all hints default to filename fallback
	•	entity classification degrades
	•	cross-chunk merging (Phase 12) becomes unreliable

2.2 Required Behavior: Two-Pass Loader

When loading a document:

Pass A — Raw Load (metadata extraction)

Input: untouched file bytes

Extract:
	•	heading hierarchy (heading_path)
	•	top-level title (if present)
	•	first proper noun in first sentence
	•	filename-derived title fallback
	•	raw text preserved for later inference
	•	raw_hash = sha256(raw_text)

No sanitization occurs in this pass.

⸻

Pass B — Sanitized Load (chunking & hashing)

Input: raw bytes → sanitized via Phase 0 rules

Apply:
	•	markdown stripping
	•	unicode normalization
	•	lowercasing
	•	whitespace normalization
	•	removal of markup artifacts

Compute:
	•	sanitized_hash = sha256(sanitized_text)
	•	chunk_id = sanitized_hash (canonical identity)

Chunks are generated only from sanitized text.

⸻

Metadata Binding Rule

All chunks emitted by Pass B must attach metadata derived from Pass A.

This guarantees:
	•	raw context is preserved
	•	noun inference is possible
	•	heading-derived hints remain meaningful
	•	offsets remain anchored to the real text

⸻

2.3 Updated ChunkMetadata Structure

type ChunkMetadata struct {
    ChunkID        string   // SHA256(sanitized)
    SanitizedHash  string
    RawHash        string

    FilePath       string
    HeadingPath    []string

    PartIndex      int
    PartCount      int

    RawText        string   // for inference + context windows
    SanitizedText  string   // for LLM extraction

    SchemaVersion  string
}


⸻

2.4 Noun Name Hint Resolution

Given the metadata from Pass A:
	1.	Last element of heading_path containing a capitalized token
	2.	first_proper_noun found in raw text
	3.	filename-derived title

If none match, return empty string.

(This occurs in Phase 11, not during LLM extraction.)

⸻

3. Relation Yield Ratio (RYR) Quality Heuristic

3.1 Problem Summary

Phase 2 may silently under-extract relations despite valid JSON output.

Common causes:
	•	LLM fatigue
	•	low semantic sampling
	•	muted extraction on dense lore
	•	valid-but-empty relation sets

Without intervention, Lorectl incorrectly treats these as “successful” runs.

⸻

3.2 Definition

RYR = number_of_relations / number_of_claims

Threshold Interpretation
	•	RYR < 0.05 → catastrophic under-extraction
	•	0.05–0.15 → suspiciously low
	•	0.15–0.30 → typical descriptive text
	•	0.30–0.60 → high-quality relation extraction
	•	> 0.60 → potential hallucination or over-linking

Domain-specific overrides are allowed (e.g., factions vs. battle logs vs. histories).

⸻

3.3 Required Behavior

If Phase 2 completes successfully but:

RYR < cfg.min_relation_yield_ratio

Then lorectl MUST:
	1.	Emit a warning with measured RYR.
	2.	Retry extraction up to cfg.low_yield_retry_attempts.
	3.	If exhaustion is reached:
	•	fallback to an alternate model if configured, OR
	•	mark chunk as "low-confidence Phase 2".

⸻

3.4 Config Additions

relation_quality:
  enabled: true
  min_relation_yield_ratio: 0.10
  low_yield_retry_attempts: 3

CLI:

--relation-quality
--min-ryr <float>
--relation-retry <int>


⸻

3.5 Logging Requirements

When failing threshold:

WARNING: Low relation yield detected (RYR=0.064).
Phase 2 likely incomplete. Retrying (attempt 2/3).

After exhaustion:

WARNING: Phase 2 completed but relation yield remained low (RYR=0.064).
Marking chunk as low-confidence Phase 2.


⸻

4. Integration Points With Existing Phases

Affected Phases
	•	Phase 1: No changes to LLM prompts or schema.
	•	Phase 2: Adds RYR grading + retry logic.
	•	Phase 3 (Entity Classification): Gains reliable noun hints.
	•	Phase 4–6: No structural changes, but improved upstream data.

Non-Affected
	•	chunk hashing
	•	file manifests
	•	offset algorithms
	•	claim/relation schemas

Backward compatibility is fully preserved.

⸻

5. Backward Compatibility & Migration
	•	No existing JSON artifacts require modification.
	•	A vault-wide Phase 11+ regeneration is recommended once 10.1 is deployed.
	•	Phase 1/2 outputs remain valid.

⸻

6. Future Work Hooks

(Non-binding)
	•	Domain-based RYR thresholds
	•	Multi-model cross-verification
	•	Raw→sanitized token mapping for visualizers
	•	Model exhaustion signature detection

