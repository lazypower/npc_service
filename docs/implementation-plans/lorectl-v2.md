lorectl v2.2 — Stable Semantic Extractor and Lore Graph Builder

Version: 2.2.0
Status: Final (implementation-ready)
Authors: Chuck + Fiona (co-design)



0. Design Intent

lorectl v2.2 is a meaning-first, determinism-anchored extraction system.
	•	The LLM generates semantics only (claims and relations).
	•	Go owns all determinism:
	•	normalization & chunking
	•	evidence matching
	•	IDs and dedupe
	•	embeddings & candidate selection
	•	graph structure
	•	provenance & caching

The system never treats the LLM like a compiler and never collapses just because output format drifts.



1. Pipeline Overview

Pipeline stages:
	1.	Normalization & Chunking (Go, deterministic)
	2.	Claim Extraction (LLM → ND-Claims / JSON)
	3.	Parse & Salvage (Go; JSON → ND → regex)
	4.	Evidence Fuzzy Matching (Go)
	5.	Embedding Generation (Go)
	6.	Relation Candidate Generation (Go)
	7.	Relation Confirmation (LLM → ND-Relations / JSON)
	8.	Graph Assembly (Go)

Retries: allowed only for transport/backend errors (timeouts, 5xx).
No retries for schema/format/“LLM didn’t obey JSON.”



2. Normalization Specification

Normalization produces the canonical text representation used by all downstream steps: chunking, matching, embeddings, ID generation.

2.1 Transformations (exact order)
	1.	Unicode normalize: NFKC
	2.	Line endings: convert CRLF (\r\n) and CR (\r) to LF (\n)
	3.	Tabs: \t → single space
	4.	Whitespace folding:
	•	collapse runs of spaces → one space
	•	collapse 3+ newlines → exactly 2
	5.	Markdown flattening:
	•	headings: keep text, drop leading #
	•	emphasis: strip *, _, ~ (interior text preserved)
	•	links: [Text](url) → Text
	•	lists: normalize bullet markers to • at line start
	•	code blocks: keep content, wrap with sentinels ⟦CODE⟧ / ⟦/CODE⟧

Invariant: evidence matching, chunking, embeddings and ID generation all operate on this same normalized view.

2.2 Chunking (deterministic)
	•	Chunk boundaries computed over normalized text.
	•	Chunk size in bytes or runes, not model tokens.
	•	Prefer to end on paragraph boundaries where possible.
	•	Never split inside a ⟦CODE⟧ ... ⟦/CODE⟧ block.

Recommended default: max_bytes ≈ 12–16k UTF-8 bytes per chunk (configurable).



3. Claim Extraction (LLM)

The LLM receives:
	•	chunk_text (normalized)
	•	optional chunk_context (e.g., heading path)
	•	a stable prompt template (versioned)

It returns a list of semantic claims using the dual-format contract:
	•	Primary format: ND-Claims line-oriented key/value blocks.
	•	Secondary format: JSON array of claim objects.

The Salvage Parser decides which to use (see §4).

3.1 Required Fields (semantic contract)

Each extracted claim MUST include:
	•	claim_text
Core idea, paraphrase allowed; concise and self-contained.
	•	evidence_quote
1–3 lines, ≤ 250 chars. Should include at least one anchor phrase (~8–12 consecutive words) copied from the chunk when possible.
	•	extract_confidence ∈ {low, medium, high}
	•	claim_status ∈ {asserted, negated, uncertain}

3.2 Optional Fields
	•	entities_hint[] (strings; no canonical IDs yet)
	•	tags[]
	•	temporal_hint

3.3 Format Contract (ND-Claims + JSON)

The exact ND/JSON formats and prompts are defined normatively in Appendix A.1.

Key rules:
	•	Output MUST contain only structured records (no commentary).
	•	ND-Claims blocks are the preferred format.
	•	JSON is accepted if it is a clean array of objects.



4. Salvage Parser (Go)

The Salvage Parser is the primary intake path for LLM outputs.

4.1 Parse Order

Given raw LLM output, the parser MUST:
	1.	Attempt JSON parse: array of objects with the required fields.
	2.	If JSON fails, parse ND-Claims blocks:
	•	blocks starting with CLAIM: and key: value lines
	3.	If ND parse fails or is partial, fall back to regex salvage.

At each stage, it produces internal Claim structures and sets parse_quality.

4.2 Valid Claim Threshold (MVP)

A claim is accepted if at least:
	•	claim_text exists AND len(claim_text) ≥ 20 characters
	•	evidence_quote exists AND len(evidence_quote) ≥ 20 characters

Everything else is optional or defaulted.

4.3 Parse Quality Levels
	•	clean — required fields present, parsed from expected format (JSON or ND) with no major issues.
	•	partial — required fields present, optional fields missing or partially parsed.
	•	dirty — required fields salvaged via regex/loose parsing.

Never retry because of format or schema drift.



5. Evidence Matching (Go)

Offsets are best-effort, derived annotations for audit and context windows. They are not identity anchors.

5.1 Inputs

For each claim:
	•	normalized chunk text T
	•	normalized evidence_quote Q
	•	chunk boundaries
	•	doc_id, chunk_id

5.2 Matching Algorithm (MVP)

Stages (stop early on high-confidence match):
	1.	Exact substring search of Q in T.
	•	If found exactly once → status=matched, score=1.0.
	•	If multiple matches → ambiguous; go to tie-break scoring.
	2.	Token-window fuzzy matching:
	•	Tokenize T and Q into simple word tokens.
	•	Slide a window over T with length ≈ len(Q_tokens) ± 20%.
	•	For each window, compute a score combining:
	•	Jaccard token overlap
	•	sequence similarity (LCS or similar)
	•	penalties for distance from chunk center
	•	penalties for inflated window length
	•	Choose best window if score ≥ fuzzy_threshold and (best − second_best) ≥ margin.
	3.	Edit-distance refinement (optional):
	•	Only over top-K windows (e.g., K=3) to refine the best candidate.

5.3 Output

"match": {
  "status": "matched" | "ambiguous" | "not_found",
  "score": 0.0,
  "span": { "start": 0, "end": 0 } | null
}

	•	Index space: UTF-8 byte offsets over the normalized text.
	•	match.status and match.span MUST not affect claim identity.
	•	Missing or ambiguous matches are not errors; they are quality signals.



6. Embedding & Candidate Generation (Go)

6.1 Embeddings

Each claim receives an embedding using a deterministic, versioned embedding model.
	•	Provider is pluggable (local strongly recommended).
	•	Embedding input uses canonical normalized claim text.

6.2 Candidate Filters

To avoid combinatorial blow-up, candidates are generated with:
	1.	Locality bias
	•	Same chunk → always candidate.
	•	Same doc within ±N chunks → candidate.
	2.	Semantic kNN
	•	For each claim, top-K neighbors by cosine similarity (e.g., K=10–20).
	3.	Similarity threshold
	•	Only pairs with similarity ≥ configured threshold.
	4.	Hard caps
	•	Max pairs per doc and/or per run to bound cost.

These produce a bounded set of candidate claim pairs for relation confirmation.



7. Relation Confirmation (LLM)

LLM is called only on candidate pairs.

7.1 Inputs

For each candidate pair, the program passes:
	•	Claim A
	•	claim_text
	•	evidence_quote
	•	context_window (deterministic slice around matched span; may be empty)
	•	Claim B — same fields
	•	allowed_relation_vocabulary (small, fixed set)
	•	relation_prompt_version

7.2 Output Formats

Dual-format contract:
	•	Primary: ND-Relations blocks
	•	Secondary: JSON object (or array of one)

Exact format and prompts are defined in Appendix A.2.

7.3 Required Fields

Each relation decision MUST include:
	•	relation_type ∈ vocabulary ∪ {none}
	•	direction ∈ { "->", "<-", "undirected" }
	•	llm_vote ∈ {yes, no, uncertain}
	•	rationale_short (brief textual justification)

If no supported relation exists, the model MUST output exactly one block with:
	•	relation_type: none
	•	direction: undirected
	•	llm_vote: no

7.4 Post-processing Guardrails (Go)

The implementation MUST apply deterministic guardrails:

A relation is accepted only if:
	1.	relation_type ∈ vocabulary (not none).
	2.	llm_vote == "yes".
	3.	Evidence/Context consistency:
	•	rationale_short does not introduce new named entities beyond those present in:
	•	Claim A evidence + context
	•	Claim B evidence + context
	•	AND rationale_short contains at least one short snippet (e.g., 6–10 tokens) that appears in evidence+context for either claim.

If any condition fails, the relation is treated as no relation (no retries).



8. Graph Assembly (Go)

8.1 Canonical Claim Text

canonical_claim_text is derived by:
	•	lowercasing
	•	collapsing whitespace
	•	stripping punctuation except intra-word ' and -
	•	trimming

This canonicalization is versioned and recorded.

8.2 Canonical Evidence Quote

canonical_evidence_quote is derived from evidence_quote with a similar normalization pipeline (case, whitespace, basic punctuation stripping), independently of matching success.

8.3 Claim Identity (v2.2 fingerprint)

Claim IDs MUST NOT depend on evidence matcher success.

claim_id = hash(
  "v2.2" +
  doc_id +
  canonical_claim_text +
  canonical_evidence_quote
)

	•	doc_id is a stable identifier per source file (e.g., hash of normalized path).
	•	Offsets / match.span never participate in ID generation.

8.4 Claim Deduplication (within a doc)

Two claims within a doc MAY dedupe if:
	•	similarity(canonical_claim_text) ≥ 0.92 (e.g., token Jaccard over lowercase alnum tokens), AND
	•	evidence signature similarity ≥ 0.85 (e.g., 3-gram Jaccard over canonical_evidence_quote)

MVP: no cross-document auto-dedupe (only clustering via embeddings later).

8.5 Relations & IDs

relation_id = hash(
  "v2.2" +
  source_claim_id +
  target_claim_id +
  relation_type +
  direction
)

8.6 Contradiction Groups

To surface conflicts without resolving them, the system MAY assign conflict_group_id when:
	•	claims have high embedding similarity (≥ configured threshold), AND
	•	claim_status values are opposite (asserted vs negated), AND
	•	they share anchors via:
	•	overlapping entities_hint, OR
	•	≥ N shared non-stopword tokens.

Conflicts are recorded; resolution is out of scope for v2.2.



9. Provenance (Minimal but Sufficient)

Each record (claim, relation) MUST store:
	•	run_id
	•	model identifiers (claim_model, relation_model)
	•	prompt template versions (claim_prompt_version, relation_prompt_version)
	•	normalizer_version
	•	chunker_version
	•	canonicalizer_version
	•	embedding_model_fingerprint
	•	parse_quality
	•	match.status and match.score

This enables drift analysis and reproducibility without a heavy journaling system.



10. Caching

Caching is mandatory to control cost and reduce variance.

10.1 LLM Response Cache

Keyed by:
	•	model_id
	•	prompt_version
	•	doc_id
	•	chunk_id
	•	normalized_chunk_hash

10.2 Embedding Cache

Keyed by:
	•	embedding_fingerprint
	•	hash of canonical embedding input (e.g., canonical_claim_text)

Caches MUST be invalidated when any referenced version/fingerprint changes.



11. Configuration Schema (lorectl.yaml Excerpts)

Example v2.2 configuration extensions:

normalization:
  mode: "v2.2"
  collapse_spaces: true
  preserve_code: true

chunking:
  max_bytes: 16000
  prefer_paragraph_end: true

matching:
  fuzzy_threshold: 0.82
  margin: 0.05
  max_edit_ratio: 0.25
  top_k_windows: 3

embedding:
  provider: "local"      # local | openai | other
  model_id: "bge-small-en-v1.5"  # example
  neighbors: 15

relations:
  vocabulary: ["influences", "opposes", "requires", "part_of", "associated_with"]
  max_pairs_per_doc: 500

llm:
  claim_model: "qwen3:8b"
  relation_model: "qwen3:8b"




12. Minimal Component Architecture
	1.	Normalizer + Chunker (Go)
	2.	Claim Extractor (LLM)
	3.	Salvage Parser + Schema Normalizer (Go)
	4.	Evidence Matcher (Go)
	5.	Embedding Index + Candidate Generator (Go)
	6.	Relation Confirm (LLM)
	7.	Graph Assembler (Go)



13. Migration Strategy (v1 → v2.2)
	1.	Stop using offsets as identity inputs in new code. Treat them as audit only.
	2.	Implement v2.2 extractor and dual-write v1 + v2.2 artifacts for a transition period.
	3.	Build a one-time v1→v2.2 mapper:
	•	derive canonical_evidence_quote from v1 offsets when valid
	•	otherwise, use v1 evidence string as source for canonicalization
	4.	Regenerate relations using the v2.2 candidate+confirm pipeline once v2.2 claims stabilize.



14. Guiding Principles
	•	LLMs produce meaning; Go produces stability.
	•	Offsets are annotations, not identity.
	•	Embeddings stabilize what generators can’t.
	•	Parsing is tolerant; schema brittleness is treated as data quality, not fatal error.
	•	No pipeline collapse due to small format drift.
	•	Determinism comes from normalization + canonicalization + versioned config.
	•	Caching and fingerprints are non-optional for cost control and reproducibility.



Appendix A — Prompt Contracts (Normative)

This appendix specifies the LLM I/O contracts for Claim Extraction and Relation Confirmation.

Global rules for all LLM calls:
	•	Output MUST contain only structured records (no preamble/prose).
	•	Primary format: ND-Claims / ND-Relations blocks (key/value lines).
	•	JSON is allowed but not required.
	•	If both appear, the parser uses the first cleanly parseable format.
	•	If uncertain, the model MUST omit a claim/relation rather than speculate.



A.1 Claim Extraction Prompt Contract

A.1.1 Inputs (from program)
	•	chunk_text (normalized)
	•	optional chunk_context (e.g., heading path)
	•	claim_prompt_version

A.1.2 Output Formats Accepted
The model MAY return either:
	1.	ND-Claims (preferred) — key/value blocks
	2.	JSON — a list (array) of claim objects

If both are present, the parser prefers the first format that parses cleanly.

A.1.3 ND-Claims Format (Preferred)
	•	Each claim is a block starting with the line CLAIM:.
	•	Fields are key: value on separate lines.
	•	Blocks are separated by one blank line.
	•	Allowed keys:
	•	required: claim_text, evidence_quote, extract_confidence, claim_status
	•	optional: entities_hint, tags, temporal_hint
	•	Arrays are comma-separated strings (no brackets required).

Example (valid ND-Claims):

CLAIM:
claim_text: Magic is forbidden within Ornata settlements.
evidence_quote: No spellwork is permitted within the brass walls.
extract_confidence: medium
claim_status: asserted
entities_hint: Ornata, brass walls
tags: law, magic

CLAIM:
claim_text: Inhaled spores ("Wind Lies") cause rapid-onset hallucinations.
evidence_quote: Wind Lies causes rapid-onset hallucinations.
extract_confidence: high
claim_status: asserted
tags: spores, inhalation

Field semantics:
	•	claim_text: concise, paraphrase allowed.
	•	evidence_quote: 1–3 lines, ≤ 250 chars. Prefer at least one 8–12 word anchor phrase copied from the chunk.
	•	extract_confidence: one of low, medium, high.
	•	claim_status: one of asserted, negated, uncertain.

A.1.4 JSON Format (Allowed)
If returning JSON:
	•	Output MUST be a JSON array of objects.
	•	No trailing prose.

[
  {
    "claim_text": "Magic is forbidden within Ornata settlements.",
    "evidence_quote": "No spellwork is permitted within the brass walls.",
    "extract_confidence": "medium",
    "claim_status": "asserted",
    "entities_hint": ["Ornata", "brass walls"],
    "tags": ["law", "magic"],
    "temporal_hint": "current"
  }
]

A.1.5 Claim Extractor System Message (Template)

You are a semantic extraction engine.

Given a text chunk, extract concrete claims supported by that chunk.

Rules:
- Output ONLY structured claim records.
- Preferred format: ND-Claims blocks (CLAIM: ... key: value lines).
- JSON (array of claim objects) is allowed but not required.
- Do not invent facts that are not clearly supported by the text.
- If you are not confident a claim is supported, omit it.

For each claim include:
- claim_text
- evidence_quote (copy from chunk when possible)
- extract_confidence (low|medium|high)
- claim_status (asserted|negated|uncertain)

Optional fields:
- entities_hint (comma-separated)
- tags (comma-separated)
- temporal_hint

A.1.6 Claim Extractor User Message (Template)

Chunk context:
{chunk_context}

Chunk text:
{chunk_text}

Return claims now.




A.2 Relation Confirmation Prompt Contract

A.2.1 Inputs (from program)
	•	Allowed relation types: allowed_relation_vocabulary.
	•	Claim A:
	•	claim_text
	•	evidence_quote
	•	context_window
	•	Claim B:
	•	claim_text
	•	evidence_quote
	•	context_window
	•	relation_prompt_version

A.2.2 Output Formats Accepted
The model MAY return either:
	1.	ND-Relations (preferred) — key/value blocks.
	2.	JSON — a single relation object or an array of one.

A.2.3 ND-Relations Format (Preferred)
	•	Each relation decision is a block beginning with RELATION:.
	•	Fields are key: value lines.
	•	Allowed keys:
	•	required: relation_type, direction, llm_vote, rationale_short.

If there is no supported relation, the model MUST emit exactly one block with:

RELATION:
relation_type: none
direction: undirected
llm_vote: no
rationale_short: <brief reason why no relation is supported>

Example (yes):

RELATION:
relation_type: requires
direction: ->
llm_vote: yes
rationale_short: Claim A implies Claim B based on the evidence: "No spellwork is permitted..."

Example (no):

RELATION:
relation_type: none
direction: undirected
llm_vote: no
rationale_short: The evidence does not support a clear relationship between these claims.

A.2.4 JSON Format (Allowed)

{
  "relation_type": "requires",
  "direction": "->",
  "llm_vote": "yes",
  "rationale_short": "Claim A implies Claim B based on the evidence: \"No spellwork is permitted...\""
}

A.2.5 Relation Confirm System Message (Template)

You are a relation classifier.

You will be given two claims and their supporting evidence/context.

Rules:
- Use ONLY the allowed relation types provided.
- If no supported relation exists, return llm_vote: no and relation_type: none.
- Do not invent facts beyond what is supported by the evidence and context.
- Output ONLY structured relation records.
- Preferred format: ND-Relations blocks (RELATION: ... key: value lines).
- JSON is allowed but not required.

A.2.6 Relation Confirm User Message (Template)

Allowed relation types:
{allowed_relation_vocabulary}

Claim A:
- claim_text: {claim_a_text}
- evidence_quote: {claim_a_evidence}
- context: {claim_a_context}

Claim B:
- claim_text: {claim_b_text}
- evidence_quote: {claim_b_evidence}
- context: {claim_b_context}

Decide whether a supported relation exists between Claim A and Claim B.
Return exactly one RELATION block.
