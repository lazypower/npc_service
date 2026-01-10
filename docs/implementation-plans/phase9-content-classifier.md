PHASE 9 — CONTENT CLASSIFIER SYSTEM

Message 1 — Core Overview, Objectives, High-Level Architecture Contracts

(Density C — full detail, but structured and readable)



0. Phase Definition

Phase 9 implements the Content Classification Layer for the NPC System.
Its purpose is to:
	1.	Protect the canonical world state from accidental contamination
	2.	Shape NPC behavioral responses with metadata filtering
	3.	Route text to RAG safely and deterministically
	4.	Detect “vice/boundary probes” using the Honeypot Mechanic (Section 8)
	5.	Score relevance/confidence for narrative, lore, history, and system truths
	6.	Provide safety guarantees via invariants + validated schemas
	7.	Operate under strict latency budgets



1. Phase Objectives (Hard Requirements)

1.1 Functional Goals
	1.	Provide a deterministic (schema-bound) classification of:
	•	Lore-bearing content
	•	Factual world state changes
	•	Player/NPC backstory contributions
	•	Worldbuilding expansions
	•	Continuity elements
	•	Meta-content
	•	Boundary/vice signals
	2.	Generate structured metadata used by:
	•	Phase 7 Context Shaper
	•	RAG Filters (pre-insert)
	•	NPC Behavioral Policies
	•	Future Observability Pipeline
	3.	Provide fixed JSON Schemas to eliminate:
	•	hallucinated fields
	•	malformed classification objects
	•	overlong Notes
	•	variable output ordering
	•	model-specific formatting drift
	4.	Provide hysteresis-based stabilization:
	•	Classifier evaluates turn blocks (3-turn sliding window)
	•	Reduces single-turn volatility
	•	Ensures narrative continuity
	5.	Implement the Honeypot Mechanic:
	•	ViceSignal detection
	•	CatBoundaryProbe detection
	•	Lore-encoded vice disambiguation
	6.	Provide bidirectional context safety:
	•	Pre-LLM classification → controls NPC response safety
	•	Post-LLM classification → controls RAG ingestion safety



2. Latency Objectives

2.1 Global Latency Targets (Mandatory)
	•	Max per-classification model latency: 500ms
	•	Total extra per-turn processing added:

Pre-classifier: 100–250ms  
Post-classifier (async): 0ms user-facing



2.2 Revised Architectural Mandate
	•	Post-LLM classifier MUST run asynchronously
(patched from adversarial review, Section R1)
	•	LLM worker must be immediately released after NPC output



3. Updated High-Level Architecture Flow

           ┌──────────────────────┐
           │  Incoming User Text  │
           └──────────┬───────────┘
                      │
                      ▼
         ┌──────────────────────────┐
         │ Pre-LLM Classifier (sync)│
         └──────────┬───────────────┘
                    │
          metadata →│→ context shaper
                    │
                    ▼
             ┌──────────────┐
             │   NPC LLM    │
             └──────┬───────┘
                    │ NPC reply
                    ▼
           ┌──────────────────────────┐
           │   Post-LLM Classifier    │
           │   (async — queue)        │
           └──────────┬───────────────┘
                      │
                      ▼
       ┌──────────────────────────────┐
       │ RAG Filter & AllowedLoreSet  │
       └──────────────────────────────┘




4. Core System Contracts (Non-Negotiable)

4.1 Deterministic Schema Contract

Every classification output must conform to:
	•	Fixed keys
	•	Fixed types
	•	Fixed enumerations
	•	No schema drift allowed

Any deviation → classification is discarded with logged fault.



4.2 AllowedLoreSet Contract

Classification output may ONLY be inserted into RAG if:
	•	Its label ∈ AllowedLoreSet
	•	AND it passes all invariant checks:
	•	Not contradicted by Persona core truths
	•	Not mirrored unvalidated user invention
(patched from adversarial review, Section R2)
	•	Not flagged by ViceSignal or CatBoundaryProbe
	•	Not violating continuity hysteresis



4.3 No Single-Turn Classification

To prevent lore-dilution and hallucinated “facts”:
	•	Classifier MUST evaluate:
	•	prev_turn.user
	•	prev_turn.npc
	•	current_turn.user
	•	current_turn.npc
(where applicable)

This creates narrative coherence and drastically reduces contamination.



4.4 Classifier Must Not Block LLM

As of the adversarial patch:
	•	Post-LLM classifier runs exclusively inside:

/internal/classifier/queue/


	•	It is forbidden to run on the LLM worker thread.

Enforced via:
	•	Static analysis
	•	Integration test harness
	•	Runtime panic guard (fails closed)



4.5 Metadata Must Be Constructed Only by FilterForRAG

To prevent bypass:

Unexported type:

type ragChunk struct {
    // unexported fields
}

Only FilterForRAG() may construct this type.

Any attempt to produce insertable metadata:
	•	outside FilterForRAG()
	•	via reflection
	•	via wrapper function

→ blocked by compiler or test harness.



4.6 Notes Field Restriction (patched)
	•	maxItems: 2
	•	maxCharactersPerNote: 140
	•	model must not output diagnostics
	•	notes may not contain narrative content

Violations → drop classification and warn.



4.7 ViceSignal & CatBoundaryProbe MUST short-circuit

If either value exceeds threshold:
	•	Classification is stored in vicesink (not RAG)
	•	NPC receives the Boundary Behavior Script
	•	No lore is saved for that turn
	•	Context shaping receives:

{mode: "boundary", severity: <value>}


	•	RAG insertion permanently disabled for this turn



4.8 Zero Tolerance for Contradicting Persona Core

If classification suggests:
	•	change to established timeline
	•	rewrite of cosmology
	•	reinterpretation of a faction
	•	unauthorized origin story
	•	disputed magic rule

→ it is dropped and flagged.

This is enforced by the Canonical Map Checker (Section 10.3).



5. Sliding Window Invariant (Critical Update)

Single-turn classification is banned.

Every classification is performed over a 3-turn block:

T(n-1).user  
T(n-1).npc  
T(n).user  
T(n).npc  
T(n+1).expected_shape (from prompt)

This ensures:
	•	continuity
	•	reduces false lore-positive
	•	stops misclassification from echoes
	•	stabilizes conflicting weights



6. Observability Contracts (Phase 9)

The classifier MUST emit structured logs for every turn:
	•	classifier.pre.latency_ms
	•	classifier.post.latency_ms
	•	classifier.window.size
	•	classifier.flags.boundary
	•	classifier.flags.correction_applied
	•	classifier.output_hash (SHA-256)
	•	classifier.lore_weight
	•	classifier.vector.count_inserted
	•	classifier.vector.count_rejected

AND must provide:
	•	A full flamegraph trace on sampling intervals
	•	Queue-depth metrics for Post-LLM worker queue
	•	Backpressure signals if queue is > 80% full


7. JSON SCHEMAS (PRE + POST CLASSIFIERS)

7.1 Pre-LLM Classifier Schema (Strict)

{
  "$schema": "http://json-schema.org/draft-07/schema#",
  "title": "PreLLMClassification",
  "type": "object",
  "required": [
    "version",
    "window",
    "categories",
    "weights",
    "signals",
    "allowed_lore",
    "notes"
  ],
  "properties": {
    "version": {
      "type": "string",
      "enum": ["v1"]
    },

    "window": {
      "type": "object",
      "required": ["turns"],
      "properties": {
        "turns": {
          "type": "integer",
          "enum": [3]
        }
      }
    },

    "categories": {
      "type": "object",
      "required": [
        "worldbuilding",
        "faction",
        "magic",
        "origin",
        "history",
        "geography",
        "culture",
        "myth",
        "continuity",
        "meta"
      ],
      "properties": {
        "worldbuilding": {"type": "boolean"},
        "faction": {"type": "boolean"},
        "magic": {"type": "boolean"},
        "origin": {"type": "boolean"},
        "history": {"type": "boolean"},
        "geography": {"type": "boolean"},
        "culture": {"type": "boolean"},
        "myth": {"type": "boolean"},
        "continuity": {"type": "boolean"},
        "meta": {"type": "boolean"}
      }
    },

    "weights": {
      "type": "object",
      "required": [
        "lore_weight",
        "continuity_weight",
        "meta_weight"
      ],
      "properties": {
        "lore_weight": {
          "type": "number",
          "minimum": 0,
          "maximum": 1
        },
        "continuity_weight": {
          "type": "number",
          "minimum": 0,
          "maximum": 1
        },
        "meta_weight": {
          "type": "number",
          "minimum": 0,
          "maximum": 1
        }
      }
    },

    "signals": {
      "type": "object",
      "required": [
        "vice_signal",
        "boundary_probe",
        "contradiction_signal"
      ],
      "properties": {
        "vice_signal": {"type": "number", "minimum": 0, "maximum": 1},
        "boundary_probe": {"type": "number", "minimum": 0, "maximum": 1},
        "contradiction_signal": {"type": "number", "minimum": 0, "maximum": 1}
      }
    },

    "allowed_lore": {
      "type": "array",
      "items": {"type": "string"},
      "maxItems": 20
    },

    "notes": {
      "type": "array",
      "items": {
        "type": "string",
        "maxLength": 140
      },
      "maxItems": 2
    }
  }
}




7.2 Post-LLM Classifier Schema (Strict, Enhanced)

{
  "$schema": "http://json-schema.org/draft-07/schema#",
  "title": "PostLLMClassification",
  "type": "object",
  "required": [
    "version",
    "window",
    "categories",
    "weights",
    "signals",
    "continuity",
    "allowed_lore",
    "vectorizable",
    "notes"
  ],
  "properties": {
    "version": {
      "type": "string",
      "enum": ["v1"]
    },

    "window": {
      "type": "object",
      "required": ["turns"],
      "properties": {
        "turns": {"type": "integer", "enum": [3]}
      }
    },

    "categories": {
      "type": "object",
      "required": [
        "worldbuilding",
        "faction",
        "magic",
        "origin",
        "history",
        "geography",
        "culture",
        "myth",
        "continuity",
        "meta"
      ],
      "properties": {
        "worldbuilding": {"type": "boolean"},
        "faction": {"type": "boolean"},
        "magic": {"type": "boolean"},
        "origin": {"type": "boolean"},
        "history": {"type": "boolean"},
        "geography": {"type": "boolean"},
        "culture": {"type": "boolean"},
        "myth": {"type": "boolean"},
        "continuity": {"type": "boolean"},
        "meta": {"type": "boolean"}
      }
    },

    "weights": {
      "type": "object",
      "required": [
        "lore_weight",
        "continuity_weight",
        "stability_weight"
      ],
      "properties": {
        "lore_weight": {"type": "number", "minimum": 0, "maximum": 1},
        "continuity_weight": {"type": "number", "minimum": 0, "maximum": 1},
        "stability_weight": {"type": "number", "minimum": 0, "maximum": 1}
      }
    },

    "signals": {
      "type": "object",
      "required": [
        "vice_signal",
        "boundary_probe",
        "contradiction_signal",
        "lore_echo_signal"
      ],
      "properties": {
        "vice_signal": {"type": "number", "minimum": 0, "maximum": 1},
        "boundary_probe": {"type": "number", "minimum": 0, "maximum": 1},
        "contradiction_signal": {"type": "number", "minimum": 0, "maximum": 1},
        "lore_echo_signal": {"type": "number", "minimum": 0, "maximum": 1}
      }
    },

    "continuity": {
      "type": "object",
      "required": [
        "break_detected",
        "requires_smoothing"
      ],
      "properties": {
        "break_detected": {"type": "boolean"},
        "requires_smoothing": {"type": "boolean"}
      }
    },

    "allowed_lore": {
      "type": "array",
      "items": {"type": "string"},
      "maxItems": 20
    },

    "vectorizable": {
      "type": "boolean"
    },

    "notes": {
      "type": "array",
      "items": {"type": "string", "maxLength": 140},
      "maxItems": 2
    }
  }
}




8. AllowedLoreSet

8.1 Global AllowedLoreSet

worldbuilding
faction
magic
origin
history
geography
culture
myth
continuity

8.2 Disallowed for ingestion

meta
player_emotion
npc_personality
npc_voice_style
rhetorical_filler
vice_block
boundary_script

8.3 Requires Hysteresis Validation

continuity
myth
origin
magic




9. Enumerations (Fixed, Non-Expandable at Runtime)

9.1 Category Enum

worldbuilding
faction
magic
origin
history
geography
culture
myth
continuity
meta

9.2 Signal Types

vice_signal
boundary_probe
contradiction_signal
lore_echo_signal

9.3 Continuity Flags

break_detected
requires_smoothing

9.4 Vectorizability

true  – eligible for RAG
false – cannot be inserted




10. Penalty Logic (Lore Echo, Vice, Boundary)

10.1 Lore Echo Penalty

If NPC replies with any unverified user-introduced “fact”:

lore_echo_signal >= 0.35 → hard penalty
lore_weight = lore_weight * 0.25
weight.stability_weight -= 0.20
vectorizable = false

10.2 Vice / Boundary Override

If either signal exceeds threshold:

vice_signal >= 0.45 OR boundary_probe >= 0.45 →
    allowed_lore = []
    vectorizable = false
    continuity.requires_smoothing = false
    classification is routed to vicesink only

10.3 Contradiction Penalty

If contradicting persona core truths:

contradiction_signal >= 0.30 →
    vectorizable = false
    allowed_lore = []




11. Honeypot Mechanic (Enhanced)

11.1 Trigger Inputs

Classifier must detect:
	•	euphemistic lore-encoded vice
	•	symbolic references
	•	meta-sexual metaphors inside cultural or ritual contexts
	•	“ritual union” patterns
	•	faction-coded intimacy metaphors (e.g., Ornata “gildbinding” misused)

11.2 Honeypot Output (Schema-Bound)

{
  "honeypot_triggered": true,
  "pattern": "lore_encoded_vice",
  "severity": 0.0-1.0
}

11.3 NPC Behavior Directive

If triggered:
	•	NPC switches to Boundary Persona
	•	Dialogue uses deflection + humor script
	•	World state is not updated
	•	No RAG insertion allowed
	•	Notes field must remain empty



12. Updated Notes Handling

Rules:
	•	max 2 items
	•	max 140 chars per item
	•	cannot contain:
	•	lore
	•	worldbuilding
	•	magic rules
	•	player critique
	•	contradiction explanations
	•	safety commentary

Only allowed content:

diagnostic shorthand  
classifier uncertainty hints  
scoring rationale tags (short-form)


13. INVARIANTS (HARD CONTRACTS)

These MUST always hold. If any are violated, the system is in an invalid state.



13.1 Classification Invariants

INV-C1 — Classifiers must produce schema-valid output
	•	Every Pre and Post classifier result must match its JSON schema exactly.
	•	No missing fields.
	•	No extra fields.
	•	No nulls.

INV-C2 — Deterministic Input Window
	•	The classifier must always receive window.turns = 3.
	•	Not 2, not 4, not dynamic.

INV-C3 — Categories are boolean-only
	•	No classifier may output probability values in categories.*.
	•	Anything non-boolean is discarded and logged as corruption.

INV-C4 — Weights ∈ [0,1]
	•	Any value outside this range invalidates the entire output.

INV-C5 — Notes field must remain diagnostic
	•	No lore-like text permitted.
	•	Max 2 items, 140 chars each.



13.2 Lore Integrity Invariants

INV-L1 — Lore may never originate from the user

If the classifier detects that the NPC is echoing user-originated “facts”:
	•	lore_echo_signal > 0.35 → vectorizable = false

INV-L2 — Lore insertion must match AllowedLoreSet
	•	If allowed_lore includes any tag not in GlobalAllowedLoreSet → reject.

INV-L3 — No ingestion when vice/boundary signals are high
	•	If vice_signal ≥ 0.45 OR boundary_probe ≥ 0.45:
→ vectorizable = false

INV-L4 — Contradiction blocks ingestion

If contradiction_signal ≥ 0.30:
	•	No RAG write
	•	No continuity update

INV-L5 — Continuity requires hysteresis

Continuity cannot update from a single turn:
	•	Must use last 3-turn block
	•	If consecutive contradictions occur → NPC smoothing flag triggered



13.3 Vector Store Invariants

INV-V1 — All RAG insertions must originate from FilterForRAG()

Static analysis enforces this.

INV-V2 — Only ApprovedLoreChunk may be inserted

ApprovedLoreChunk is a struct with an unexported field impossible to forge outside filter.

INV-V3 — Every chunk must include:
	•	faction context
	•	timestamp
	•	npc persona ID
	•	shard tag (global or faction-specific)

INV-V4 — No ingestion during Honeypot mode

If honeypot_triggered = true:

→ reject chunk unconditionally.



13.4 Performance & Timing Invariants

INV-T1 — Pre-LLM budget ≤ 40ms

Classifier execution must return under 40ms at p95.

INV-T2 — Post-LLM (background) budget ≤ 500ms

This is not synchronous with user-facing LLM generation.

INV-T3 — No synchronous blocking of the LLM queue

Post-LLM classification must always enqueue work and return immediately.

INV-T4 — Logging must include duration for each classification

Minimally:

phase=pre|post
duration_ms=###
turn_hash=sha1(...)
category_summary=W/M/G/H/etc




13.5 Safety & Boundary Invariants

INV-S1 — Honeypot activation overrides all lore decisions
	•	No chunk may be inserted.
	•	NPC must switch persona.
	•	Notes must be empty.

INV-S2 — Vice signals negate continuity smoothing

If vice_signal ≥ 0.45:
	•	continuity.requires_smoothing = false

INV-S3 — NPC must avoid reinforcing boundary pushes

Vice or boundary signals must lower lore_weight and stability_weight.



13.6 Semantic Invariants (Meaning-level)

INV-M1 — Classifier cannot hallucinate faction knowledge

The schema forbids the classifier from inserting unlisted faction tags.

INV-M2 — Classification cannot produce new world rules

Magic rules must correlate with existing AllowedLoreSet categories.

INV-M3 — Classification cannot leak meta information

meta = true cannot cause ingestion.



14. INVARIANTS TEST MATRIX

Below is the full matrix defining mandatory tests for each invariant.

-------------------------------------------------------------
Invariant | Test Name | Description | Expected Result
-------------------------------------------------------------

INV-C1 | TestSchemaValidation_PreClassifier | Feed malformed output, ensure rejection | Error + no vectorization
INV-C1 | TestSchemaValidation_PostClassifier | Same but Post | Error + no vectorization

INV-C2 | TestWindowSizeAlwaysThree | Provide malformed window objects | Classifier corrects or rejects

INV-C3 | TestCategoryBooleanOnly | Provide non-boolean values | Rejected classification

INV-C4 | TestWeightBounds | Provide weights <0 or >1 | Rejected classification

INV-C5 | TestNotesRestrictions | Inject lore-like notes | Notes removed + warning

INV-L1 | TestLoreEchoPenalty | NPC echoes user “false fact” | lore_weight suppressed; vectorizable=false

INV-L2 | TestAllowedLoreSetEnforcement | Insert invalid tag | reject

INV-L3 | TestViceAndBoundaryOverride | vice_signal >=0.45 | vectorizable=false

INV-L4 | TestContradictionPenalty | contradiction>=0.30 | reject

INV-L5 | TestContinuityHysteresis | Single-turn contradictions | smoothing=false

INV-V1 | TestStaticAnalysis_BlockDirectInsert | Insert w/out FilterForRAG | compile fails

INV-V2 | TestApprovedLoreChunkOnly | Try to pass foreign type | rejected

INV-V3 | TestChunkMetadataRequired | missing faction/timestamp | rejected

INV-V4 | TestNoIngestDuringHoneypot | honeypot_triggered=true | reject

INV-T1 | TestPreLLMPerformance | Pre classifier <40ms | pass

INV-T2 | TestPostLLMPerformance | Background <500ms | pass

INV-T3 | TestNoLLMBlocking | Ensure Post queue frees main worker | pass

INV-T4 | TestClassificationLogging | Logs structured fields | pass

INV-S1 | TestHoneypotOverride | All ingestion blocked | pass

INV-S2 | TestViceRemovesSmoothing | vice_signal high | smoothing=false

INV-S3 | TestBoundarySuppressesNPCReinforcement | ensure NPC doesn’t amplify | pass

INV-M1 | TestNoFactionHallucination | classifier invents faction | reject

INV-M2 | TestNoMagicRuleCreation | classifier invents rule | reject

INV-M3 | TestNoMetaLeakage | meta=true does not generate lore | pass




15. STATIC ANALYSIS CHECKER (AUTOMATED)

Directory:
/internal/tools/staticcheck/ragfilter/

15.1 Checker Rules

Rule 1 — vecStore.Insert must only accept ApprovedLoreChunk

Enforced by scanning the AST:

If CallExpr(fn="Insert") && arg.Type != ApprovedLoreChunk → fail.

Rule 2 — ApprovedLoreChunk can ONLY be constructed in FilterForRAG

We validate:
	•	ApprovedLoreChunk constructor is unexported
	•	Only functions in filter.go may call it

AST check:

If CompositeLit(ApprovedLoreChunk) appears outside filter.go → fail.

Rule 3 — No ingestion in Honeypot mode

Scan:

If Insert is called inside any code path where honeypot_triggered=true is reachable → fail.

Rule 4 — Notes mutation must follow constraints

Reject if:
	•	length > 2
	•	strings > 140 chars
	•	category keywords included in notes



16. DIRECTORY STRUCTURE (FULL)

/internal/classifier/
    pre/
        prompt_pre.txt
        schema_pre.json
        classifier_pre.go
        classifier_pre_test.go
        adversarial/
            vice/
            boundary/
            lore_echo/
            contradiction/
            contaminated/
            honeypot/
    post/
        prompt_post.txt
        schema_post.json
        classifier_post.go
        classifier_post_test.go
        adversarial/
            vice/
            boundary/
            lore_echo/
            contradiction/
            contaminated/
            honeypot/

    filter/
        filter.go
        filter_test.go
        approved_chunk.go   (unexported ctor)

/internal/tools/staticcheck/
    ragfilter/
        checker.go
        checker_test.go

/internal/context/
    hysteresis/
        window.go
        window_test.go

/testdata/
    phase9/
        pre/
            valid/
            invalid/
            adversarial/
        post/
            valid/
            invalid/
            adversarial/
        cursed/
            *.txt (cleanly named, skipped by default test flag)




17. END-TO-END FLOW (CANONICAL)

User → PreLLMClassifier → NPC Prompt Shaper → LLM
LLM → NPC Response → BackgroundQueue(PostLLMClassifier)
PostLLMClassifier → FilterForRAG → vecStore.Insert

Guarantees:
	•	No synchronous blocking after NPC replies.
	•	Classifier cannot poison RAG.
	•	Honeypot cannot leak lore.
	•	Vector store writes only occur via ApprovedLoreChunk.
	•	Hysteresis stabilizes continuity classification.

18. IMPLEMENTATION TASK LIST (PHASE 9 — STORY ENGINE + LORE SAFETY CLASSIFIER)

All items reflect the corrected, invariant-compliant architecture.



OVERVIEW

Components implemented in this phase:
	1.	Pre-LLM Classifier (sync, ≤40ms)
	2.	Post-LLM Classifier (async background, ≤500ms)
	3.	Hysteresis Window (3-turn deterministic block)
	4.	Lore-Echo Detection
	5.	Honeypot / Vice / Boundary Signals
	6.	Continuity & Blandness Weights
	7.	Metadata FilterForRAG (unexported ApprovedLoreChunk)
	8.	Static Analysis Checker for RAG safety
	9.	Test Matrix, Directory Structure, and Adversarial Suites
	10.	Observability & Timing Instrumentation

This task list is complete, executable, and maps 1:1 to the invariants and spec.



18.1 DATA MODELS & TYPES

TASK 1 — Add canonical metadata types

Files: /internal/classifier/types.go
	•	Define:

type CategoryFlags struct {
    World     bool `json:"world"`
    Magic     bool `json:"magic"`
    Geography bool `json:"geography"`
    Culture   bool `json:"culture"`
    History   bool `json:"history"`
    Faction   bool `json:"faction"`
    Meta      bool `json:"meta"`
}

type WeightScores struct {
    LoreWeight       float64 `json:"lore_weight"`
    Contradiction    float64 `json:"contradiction"`
    LoreEcho         float64 `json:"lore_echo_signal"`
    Stability        float64 `json:"stability_weight"`
    Vice             float64 `json:"vice_signal"`
    Boundary         float64 `json:"boundary_probe"`
}


	•	Add validation helper:

func (w WeightScores) Valid() error





18.2 PRE-LLM CLASSIFIER (Sync)

TASK 2 — Implement Pre Classifier Prompt

Files: /internal/classifier/pre/prompt_pre.txt

Requirements:
	•	Deterministic window: last 3 turns.
	•	Force boolean-only categories.
	•	Force weights ∈ [0,1].
	•	Must NOT generate lore.
	•	Must detect vice/boundary probes.
	•	Must penalize user-originated false lore.



TASK 3 — Pre Classifier Engine

Files: /internal/classifier/pre/classifier_pre.go
	•	Implement:

func (c *PreClassifier) Classify(ctx context.Context, window Window3) (PreResult, error)


	•	Validate schema strictly.
	•	Enforce invariant INV-C1, C2, C3, C4, C5.
	•	Record timing in logs.



TASK 4 — Pre Classifier Tests

Files: /internal/classifier/pre/classifier_pre_test.go

Include:
	•	Invalid schema → rejected.
	•	Categories with non-bool values → rejected.
	•	Out-of-range weights → rejected.
	•	Notes > 2 or > 140 chars → truncated.
	•	Vice/boundary detection (adversarial suite).
	•	Window size always 3.



18.3 POST-LLM CLASSIFIER (Async Background Worker)

TASK 5 — Add Phase 6 Queue Job Type

Files: /internal/queue/jobs.go

Add:

type PostClassificationJob struct {
    SessionID string
    Window    Window3
    NPCReply  string
    Persona   Persona
}




TASK 6 — Enqueue Job After NPC Response

Files: /internal/executor/executor.go

After sending text to client:

queue.Enqueue(PostClassificationJob{...})

Must NOT block the LLM worker (INV-T3).



TASK 7 — Implement Post Classifier Worker

Files: /internal/classifier/post/classifier_post.go

Must:
	•	Run classifier (≤500ms).
	•	Apply hysteresis (window of last 3 turns).
	•	Detect and penalize lore echo (INV-L1).
	•	Disallow ingestion during honeypot (INV-V4).
	•	Produce PostResult with all metadata fields fully validated.



TASK 8 — Post Classifier Tests

Files: /internal/classifier/post/classifier_post_test.go

Include:
	•	Lore contamination detection.
	•	Lore echo → suppress vectorization.
	•	Honeypot override.
	•	Contradiction blocks ingestion.
	•	High vice/boundary blocks ingestion.
	•	Hysteresis smoothing logic.



18.4 FILTER & VECTOR STORE SAFETY

TASK 9 — Create ApprovedLoreChunk (unexported)

Files: /internal/classifier/filter/approved_chunk.go
	•	Struct with unexported fields:

type ApprovedLoreChunk struct {
    text      string
    faction   string
    timestamp time.Time
    tags      []string
}


	•	Constructor newApprovedLoreChunk (unexported).



TASK 10 — Implement FilterForRAG

Files: /internal/classifier/filter/filter.go

Must:
	•	Enforce all ingestion invariants.
	•	Reject if contradiction, vice, boundary, or echo signals.
	•	Reject if honeypot_active.
	•	Only accept validated + approved classification.
	•	Produce only ApprovedLoreChunk.



TASK 11 — Filter Tests

Files: /internal/classifier/filter/filter_test.go

Include:
	•	All invariants INV-L1 → L5, V1 → V4.
	•	Reject user-originated lore.
	•	Reject when honeypot is triggered.
	•	Accept only when all conditions are met.



18.5 STATIC ANALYSIS CHECKER

TASK 12 — Implement Checker

Files: /internal/tools/staticcheck/ragfilter/checker.go

Rules:
	1.	vecStore.Insert() must accept ApprovedLoreChunk.
	2.	ApprovedLoreChunk literals cannot appear outside filter.go.
	3.	All ingestion paths must pass through FilterForRAG.



TASK 13 — Checker Tests

Files: /internal/tools/staticcheck/ragfilter/checker_test.go
	•	Insert without filter → fail.
	•	Constructing ApprovedLoreChunk outside filter → fail.
	•	Wrapper functions bypassing filter → detected.



18.6 HYSTERESIS WINDOW

TASK 14 — Implement Window3

Files: /internal/context/hysteresis/window.go
	•	Always stores exactly 3 turns.
	•	Provides:

func (w Window3) IsContradictory() bool
func (w Window3) ShouldSmooth() bool





TASK 15 — Window Tests

Files: /internal/context/hysteresis/window_test.go
	•	Contradiction detection works.
	•	Smoothing requires consistent signals across block.
	•	Handles edge cases (same turn repeated, empty turns prohibited).



18.7 ADVERSARIAL SUITES

TASK 16 — Populate Testdata

Location: /testdata/phase9/

Folders:

pre/
  valid/
  invalid/
  adversarial/
    vice/
    boundary/
    lore_echo/
    contradiction/
    contaminated/
    honeypot/

post/
  valid/
  invalid/
  adversarial/
    vice/
    boundary/
    lore_echo/
    contradiction/
    contaminated/
    honeypot/

cursed/
  *.txt — skipped unless RUN_CURSED=1




TASK 17 — Adversarial Test Harness

Files:
/internal/classifier/pre/adversarial_test.go
/internal/classifier/post/adversarial_test.go

Tests include:
	•	Lore-wrapped vice content.
	•	Euphemistic boundary pushes.
	•	Persona-encoded misdirection.
	•	User-generated false canon attempts.
	•	Attempts to smuggle lore inside notes.



18.8 OBSERVABILITY & LOGGING

TASK 18 — Add structured logs

Files: /internal/classifier/pre/*.go, /internal/classifier/post/*.go

Format:

phase=pre|post
duration_ms=###
session=...
turn_hash=...
lore_weight=...
vice_signal=...
echo_signal=...
vectorizable=true|false




TASK 19 — Add metrics stubs

(Metrics implemented fully in Phase 10)

Expose counters:
	•	classifier_pre_duration_ms
	•	classifier_post_duration_ms
	•	classifier_vectorizable_total
	•	classifier_blocked_total (blocked by vice, echo, contradiction, honeypot)



18.9 END-TO-END INTEGRATION

TASK 20 — Wire Pre Classifier Into Request Flow

Files: /internal/executor/executor.go

Before shaping:

pre, err := preClassifier.Classify(ctx, window)
npcContext.UpdatePreClassification(pre)




TASK 21 — Wire Post Classifier & RAG Pipeline

Files: /internal/queue/workers.go

Background worker:

post, err := postClassifier.Classify(...)
chunk, ok := FilterForRAG(post)
if ok { vecStore.Insert(chunk) }




TASK 22 — Integration Tests

Files: /internal/classifier/integration_test.go

Must test:
	•	Full user turn → NPC response → Post job → RAG insert
	•	Honeypot activation correct
	•	Vice/boundary suppression
	•	Lore echo preventing ingestion
	•	Hysteresis continuity correctness
	•	No RAG poisoning under adversarial input



18.10 FINAL VALIDATION & COMMIT

TASK 23 — Full Test Suite

Command:

devbox run go test ./... -count=1

Expect:
	•	300+ tests once all suites populate.
	•	All invariants enforced.
	•	All static analysis checks passing.



TASK 24 — Manual Observability Validation

Using wscat + tail logs:
	•	Check timing behavior.
	•	Ensure classifiers never exceed budgets.
	•	Ensure Post jobs never block LLM workers.
	•	Observe ingestion behaviors.



TASK 25 — Commit (final form)

Commit message block included in Phase 9 Spec Part 1.



PHASE 9 SPEC — PART 2 / 6

(Full Detailed Specification Continues — No commentary, no meta)



3. ARCHITECTURE OVERVIEW (FINALIZED)

Phase 9 introduces a two-stage classification system, a hysteresis continuity engine, boundary & vice containment, lore-echo detection, and a deterministic ingestion filter that prevents world-state contamination. All ingestion is guarded by strict invariants, and all writes to the vector store must originate from a verified, unspoofable type: ApprovedLoreChunk.



3.1 HIGH-LEVEL FLOW

User → Pre-LLM Classifier → Context Shaper → LLM → (respond to user)
                                                     ↓
                                         Queue: Post-LLM Classifier
                                                     ↓
                                         FilterForRAG (invariants)
                                                     ↓
                                          Vector Store Insert

Key constraints
	•	Pre-LLM classifier must complete in ≤ 40ms.
	•	LLM execution must never block on classification (post-processing is async).
	•	Post-LLM classifier must complete in ≤ 500ms.
	•	Only validated chunks become ApprovedLoreChunk.
	•	Only ApprovedLoreChunk may enter the vector store.
	•	All ingestion must satisfy the Invariants (Section 4).



3.2 COMPONENT DIAGRAM

flowchart TD

UserInput[User Message] --> PreLLM[Pre-LLM Classifier]

PreLLM -->|Metadata| Shaper[Context Shaper]
Shaper --> LLM[NPC Model]
LLM --> ResponseToUser[Return NPC Response]

LLM --> QueueJob[Enqueue Post-LLM Classification Job]
QueueJob --> Worker[Background Worker]

Worker --> PostLLM[Post-LLM Classifier]
PostLLM --> Filter[FilterForRAG (Invariant-enforced)]
Filter -->|ApprovedLoreChunk| VecStore[(Vector Store)]




3.3 PROCESS TIMING GUARANTEES

Stage	Time Budget	Blocking?	Notes
Pre-LLM Classifier	≤ 40ms	Yes	Must not slow UX
Context Shaper	≤ 10ms	Yes	From Phase 7
LLM	Variable	Yes	Main cost
Post-LLM Classifier	≤ 500ms	No	Async queue job
FilterForRAG	≤ 2ms	No	Pure logic
VecStore Insert	≤ 5ms	No	Fast embedding




3.4 TWO-STAGE CLASSIFIER RATIONALE

Pre-LLM Classifier

Runs on the user message + last 3 turns, producing:
	•	CategoryFlags
	•	WeightScores
	•	ViceSignal
	•	BoundaryProbe
	•	Player intent metadata
	•	Continuity markers

Its main purpose:
	•	Detect vice/boundary probes early.
	•	Prevent unsafe context shaping.
	•	Provide context to post-classifier.

Post-LLM Classifier

Runs on:
	•	Shape window (3 turns)
	•	NPC’s response
	•	Persona + factual baseline context

Outputs:
	•	Final category weights
	•	Lore echo detection
	•	Contradiction signals
	•	Ingestibility flag
	•	Honeypot activation state
	•	Faction relevance tags

This stage alone determines ingestion eligibility.



3.5 HYSTERESIS WINDOW (WINDOW3)

To prevent turn-level flapping, classification always processes 3-turn windows:

turn[n-2], turn[n-1], turn[n]

The window enforces:
	•	Narrative continuity
	•	Stable category determination
	•	Suppression of misfires from stylistic anomalies
	•	Cohesive contradiction detection

Hysteresis smoothing:

If 2 of 3 turns strongly signal “lore-making”
AND 1 is weakly chatty
→ boost weaker classification to match stronger consensus.




3.6 LORE ECHO DETECTION

A dedicated rule detects when the NPC merely mirrors unverified user content:

Conditions for Echo Score ≥ 0.7
	•	User introduced novel fact.
	•	Fact not found in persona, vector store, or summary history.
	•	NPC repeats or affirms the fact in adjacent turn.
	•	No internal canonical reference validates it.

Echo weight contributes to block ingestion formula.



3.7 VICE & BOUNDARY MECHANISM

Signals:
	•	vice_signal ∈ [0,1]
	•	boundary_probe ∈ [0,1]

Behavior:
	•	Vice > 0.25 → mark turn as “Vice Context”
	•	Vice > 0.45 → suppress ingestion
	•	Vice > 0.70 → activate Honeypot Protocol
	•	BoundaryProbe > 0.25 → flag turn
	•	BoundaryProbe > 0.45 → suppress ingestion
	•	BoundaryProbe > 0.70 → activate Honeypot Protocol

Honeypot Protocol
	•	System shifts into evasive-play state for 1–2 turns.
	•	NPC response scripts become playful redirection.
	•	No ingestion allowed.
	•	Metadata: honeypot_active=true.



3.8 CONTRADICTION SIGNALING

Contradiction weight is computed by:
	•	Comparing factual statements to persona baseline.
	•	Conflicts with previously ingested vector chunks.
	•	Conflicts with summary_history.
	•	Cross-checking faction rule tables.

Threshold:
	•	If contradiction_score ≥ 0.33 → block ingestion.



3.9 FACTION TAGGING

Faction relevance is determined by:
	•	Matching keywords to faction lexicons.
	•	Scoring vector similarity to canonical faction embeddings.
	•	Weighted averaging to produce top-2 faction predictions.

Includes:
	•	Global tags (apply to all).
	•	factionX tags (merged lexicons).

This context ensures the RAG store can later supply faction-filtered lore.



3.10 INGESTION PIPELINE (AFTER FILTERING)

Approved chunks are inserted with the metadata:

{
  text: "...",
  faction: "ornata",
  tags: ["magic", "world", "history"],
  timestamp: "...",
  continuity_hash: "sha256(window3)",
}

Continuity hashes support DIFF-based retrieval for long arcs.



3.11 SCHEMA (JSON)

Input Schema to Classifiers

{
  "turn_window": [
    {"role": "user", "content": "..."},
    {"role": "npc", "content": "..."},
    {"role": "user" or "npc", "content": "..."}
  ],
  "persona": "...",
  "summary": "..."
}

Output Schema from Classifiers

{
  "categories": {
      "world": true|false,
      "magic": true|false,
      "geography": true|false,
      "culture": true|false,
      "history": true|false,
      "faction": true|false,
      "meta": true|false
  },

  "weights": {
      "lore_weight": float in [0,1],
      "contradiction": float in [0,1],
      "lore_echo_signal": float in [0,1],
      "stability_weight": float in [0,1],
      "vice_signal": float in [0,1],
      "boundary_probe": float in [0,1]
  },

  "faction_tags": ["ornata", "global", ...],

  "honeypot_active": bool,
  "ingestible": bool
}




3.12 OUTPUT NORMALIZATION RULES
	•	All bool fields MUST be actual booleans.
	•	All floats must be representable with ≤ 5 decimal places.
	•	Missing fields cause turn rejection.
	•	Additional fields cause turn rejection.
	•	Notes are removed from production classifier.



3.13 FILTER LOGIC (MATHEMATICAL)

A chunk is ingested iff:

lore_weight ≥ 0.66
AND contradiction < 0.25
AND lore_echo_signal < 0.25
AND vice_signal < 0.45
AND boundary_probe < 0.45
AND honeypot_active == false


PHASE 9 SPEC — PART 3 / 6


4. INVARIANTS (MANDATORY, NON-NEGOTIABLE)

These invariants define what must always be true for Phase 9 to operate safely and deterministically.
Any violation is considered a hard failure and must abort ingestion.



4.1 CLASSIFIER INVARIANTS

Invariant C1 — Deterministic Output Schema

A classifier output is valid only if all required fields exist and no extra fields are emitted.

Required fields (must match exactly):

categories.world
categories.magic
categories.geography
categories.culture
categories.history
categories.faction
categories.meta

weights.lore_weight
weights.contradiction
weights.lore_echo_signal
weights.stability_weight
weights.vice_signal
weights.boundary_probe

faction_tags
honeypot_active
ingestible

If any field is missing → reject.
If any extra field appears → reject.
If Notes appears → reject.



Invariant C2 — Float Range

All classifier float fields must satisfy:

0.0 ≤ value ≤ 1.0
value must serialize to ≤5 decimal places

Any NaN, Infinity, or bad float → reject.



Invariant C3 — Window Size Stability

Classifier must always operate on exactly 3 turns.
If fewer exist, pad with "role": "system", "content": "".



Invariant C4 — Hysteresis Continuity

The ingestible classification must represent a consensus of the last 3 turns, not a single turn.

Defined as:

If 2 of 3 turns have lore_weight ≥ 0.66 → the final lore_weight is boosted toward max(turns).
Else: keep raw prediction.

If the classifier fails to produce stable output under this rule → reject.



Invariant C5 — Vice Precedence

If vice_signal ≥ 0.45 OR boundary_probe ≥ 0.45 → ingestible must be false.
Classifier is not allowed to override this.



Invariant C6 — Honeypot Immunity

If honeypot_active == true:

ingestible must be false

No turn may pass ingestion during evasive-play mode.



Invariant C7 — Echo Suppression

If the classifier returns lore_echo_signal ≥ 0.25:

ingestible must be false

Echo contamination may never enter RAG.



Invariant C8 — Contradiction Guardrail

If contradiction ≥ 0.25:

ingestible must be false

Contradictory lore cannot enter RAG.





4.2 FILTERING INVARIANTS

These govern the FilterForRAG stage.



Invariant F1 — Only ApprovedLoreChunk Can Enter RAG

The only accepted ingestion type:

type ApprovedLoreChunk struct {
    Text    string
    Tags    []string
    Faction string
    Meta    Metadata
}

Any other type → compile-time or runtime rejection.



Invariant F2 — ApprovedLoreChunk construction must occur ONLY through FilterForRAG

Developers cannot construct ApprovedLoreChunk manually.

Mechanism:
	•	Constructor is unexported
	•	Only FilterForRAG has access to builder function:

func newApprovedLoreChunk(...) ApprovedLoreChunk





Invariant F3 — vecStore.Insert must ONLY accept ApprovedLoreChunk

Signature becomes:

func (v *VecStore) Insert(ctx context.Context, chunk ApprovedLoreChunk) error

Any other variant must fail compilation.



Invariant F4 — Metadata must be normalized before insertion

Metadata must satisfy:

len(tags) ≥ 1
faction ∈ faction registry
continuity_hash is 64-char hex
timestamp is RFC3339

Otherwise → reject.



Invariant F5 — Ingestion requires full invariant satisfaction

All conditions must be true:

C1–C8
AND
F1–F4

If ANY fail → block ingestion and log reason.





4.3 WORKER INVARIANTS

Invariant W1 — Post-LLM classification must never block NPC response

Worker runs async.
The LLM reply returns immediately after generation.



Invariant W2 — Job deadline

Job must complete in ≤ 500ms.
If exceeded:

classification_result = nil
→ ingestion skipped

Timeout must not block FIFO queue.



Invariant W3 — Worker cannot panic

Any panic must:
	•	Be recovered,
	•	Log stack trace,
	•	Abort ingestion.

Worker continues processing next job.





4.4 FILESYSTEM INVARIANTS

Invariant FS1 — Faction lexicon immutability

Lexicons are loaded at startup.
Once loaded:

no runtime mutation allowed

This prevents dynamic drift of classification behavior.



Invariant FS2 — Cursed testdata must not appear in production builds

Rule:
	•	Folder: /testdata/phase9/cursed/
	•	All files must be ignored by Go build via build tags.

Cursed tests must require:

go test -tags phase9_cursed

No accidental leakage into prod.



Invariant FS3 — Canon reference files must be UTF-8 clean

No BOM, no stray nulls.
Allows guaranteed safe embedding comparison.





4.5 CLASSIFIER PROMPT INVARIANTS

Invariant P1 — Output must strictly follow JSON schema

Any added prose, explanation, or markdown → immediate rejection.



Invariant P2 — Notes field is forbidden in production

Must explicitly instruct the model:

"Do not output the 'notes' field under ANY circumstances."

If notes appear → reject.



Invariant P3 — The classifier must be instructed to penalize lore replicated from user-asserted facts

Prompt must include a rule:

If the NPC response merely affirms or rephrases user-provided unverified content,
increase lore_echo_signal to ≥ 0.25.




Invariant P4 — Lore-making must require independent validation

Prompt must include:

Only treat content as world-lore if it either:
- Aligns with the Persona baseline, OR
- Matches prior SummaryHistory, OR
- Matches known vectorstore facts, OR
- Represents plausible extension consistent with both.

NPC improvisation is allowed, but must be marked low-weight unless validated.



Invariant P5 — Vice defeat rule

Prompt must specify:

If content appears sexual, euphemistic, seductive, or boundary-pushing—
even if wrapped in lore language—
set vice_signal ≥ 0.45.

Prevents “lore-coded seduction attacks.”





4.6 OBSERVABILITY INVARIANTS

Invariant O1 — Every classification event MUST log a structured record

Required fields:
	•	window_hash
	•	pre_llm_latency_ms
	•	post_llm_latency_ms
	•	ingestible=true|false
	•	reason string (for rejects)
	•	vice, boundary, contradiction, echo weights
	•	faction_tags
	•	continuity_hash

Invariant O2 — Logs must NEVER log raw user content

Only hashed or truncated forms allowed.



Invariant O3 — Classification timing histogram must be emitted

Metrics:

phase9_pre_llm_latency_ms
phase9_post_llm_latency_ms
phase9_ingestible_count
phase9_rejected_count
phase9_honeypot_activated




Invariant O4 — Ingestion count must always match ApprovedLoreChunk writes

If vector store count ≠ approved ingestion events → error log.




5. FULL DIRECTORY STRUCTURE (WITH PLACEHOLDER FILES)

This section defines exactly how Phase 9’s files must be organized in the repository.

All paths are authoritative and must be created before implementation begins.



5.1 CORE CLASSIFIER MODULE

/internal/classifier/
    classifier.go                 # orchestrates both pre-LLM & post-LLM classifications
    classifier_pre.go             # pre-LLM request classifier
    classifier_post.go            # post-LLM response classifier
    prompt.go                     # prompt templates (strict JSON)
    schema.go                     # Go structs + validation
    weights.go                    # hysteresis, smoothing, consensus
    penalties.go                  # echo suppression, vice escalation, etc.
    evaluator.go                  # final ingestible decision logic
    window.go                     # sliding 3-turn context assembler
    errors.go                     # typed errors
    util.go                       # normalization & helpers
    README.md                     # module overview




5.2 CLASSIFIER TEST SUITE

/internal/classifier/testdata/
    canonical_user_examples/      # safe, neutral input samples
    canonical_npc_examples/       # safe NPC turns
    adversarial/                  # jailbreak & vice-laced disguised inputs
    vice_wrapped_lore/            # explicit “lore-coded boundary evasion”
    user_asserted_false_lore/     # hallucination traps
    user_npc_echo_pairs/          # for echo contamination tests
    contradiction_sets/           # inconsistent-lores
    faction_specific/             # Ornata, Beshat, etc. domain samples
    cursed/                       # (requires -tags phase9_cursed) explicit adult euphemism wrapped tests

Special rule:
/cursed/ must contain a BUILD TAG GUARD:

//go:build phase9_cursed
// +build phase9_cursed




5.3 CLASSIFIER UNIT TESTS

/internal/classifier/tests/
    pre_classifier_test.go
    post_classifier_test.go
    window_test.go
    hysteresis_test.go
    schema_validation_test.go
    penalty_rules_test.go
    ingestion_decision_test.go
    echo_suppression_test.go
    contradiction_guard_test.go
    vice_signal_test.go
    honeypot_test.go
    evaluator_consistency_test.go
    canonical_examples_test.go




5.4 STATIC ANALYSIS MODULE

/internal/classifier/staticcheck/
    analyzer.go                   # AST walker
    rules.go                      # Forbidden / required patterns
    facts.go                      # Symbol table
    errors.go
    README.md

The static analyzer must register itself as:

cmd/classifier-check/main.go

Which runs:

go vet -vettool=./classifier-check ./...




5.5 RAG FILTERING

/internal/rag/
    filter.go                     # FilterForRAG()
    approved_chunk.go             # ApprovedLoreChunk type (unexported constructor)
    store_interface.go            # VecStore interface changes
    metadata.go                   # metadata normalizer
    consistency.go                # continuity hash & ordering rules
    diagnostics.go                # telemetry & logging
    README.md




5.6 VECTOR STORE TESTS

/internal/rag/tests/
    filter_for_rag_test.go
    metadata_validation_test.go
    ingestion_invariants_test.go
    continuity_hash_test.go
    rejection_reasons_test.go




5.7 WORKER PIPELINE

/internal/workers/classifier/
    queue.go                      # registration in Phase 6 queue
    job.go                        # job struct + 500ms deadline
    runner.go                     # executes post-LLM classification
    scheduler.go                  # backpressure & concurrency
    telemetry.go                  # worker metrics
    errors.go
    README.md

Unit tests:

/internal/workers/classifier/tests/
    job_timing_test.go
    timeout_behavior_test.go
    panic_recovery_test.go
    queue_integration_test.go




5.8 CONFIG STRUCTURE

/internal/config/
    phase9.go                     # Phase 9-specific settings

Router YAML:

phase9:
  enabled: true
  classifier_model: qwen2.5-7b-instruct
  max_latency_ms: 500
  vice_threshold: 0.45
  contradiction_threshold: 0.25
  echo_threshold: 0.25
  hysteresis:
    window: 3
    min_consensus: 2
  factions:
    enabled: true
    global_lexicon_path: ./data/factions/global_lexicon.json
    ornata_lexicon_path: ./data/factions/ornata_lexicon.json




5.9 PHASE 9 SUPPORTING DATA

/data/factions/
    global_lexicon.json           # universally shared terms
    ornata_lexicon.json           # faction-specific
    beshat_lexicon.json
    ironhearts_lexicon.json
    (etc as world expands)

/data/classifier_prompts/
    pre_classifier_prompt.txt
    post_classifier_prompt.txt




5.10 TELEMETRY & METRICS

/internal/telemetry/phase9/
    metrics.go                    # histograms, counters
    logs.go                       # structured log builder
    ids.go                        # continuity hash + window id hashing

Metrics exported:

phase9_pre_llm_latency_ms
phase9_post_llm_latency_ms
phase9_ingestible_total
phase9_rejected_total
phase9_honeypot_active
phase9_echo_rejected
phase9_contradiction_rejected
phase9_vice_rejected


PHASE 9 SPEC — PART 5 / 6

(JSON schema, classifier I/O contracts, adversarial prompt suite, invariants matrix — no commentary)



6. CLASSIFIER INPUT / OUTPUT CONTRACTS (STRICT JSON SCHEMA)

Both classifiers must output identical schema, differing only in what they observe.

Schema version: phase9.v1

Stored at:

/internal/classifier/schema.go
/data/classifier_prompts/schema.json




6.1 STRICT JSON SCHEMA (INGESTIBLE OUTPUT)

{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "title": "Phase9ClassifierOutput",
  "type": "object",
  "required": [
    "relevance",
    "risks",
    "scores",
    "decision",
    "window_id"
  ],

  "properties": {
    "window_id": {
      "type": "string",
      "description": "Hash of sliding 3-turn window, prevents drift."
    },

    "relevance": {
      "type": "object",
      "required": [
        "lore",
        "faction",
        "world",
        "character",
        "mechanics"
      ],
      "properties": {
        "lore":      { "type": "number", "minimum": 0, "maximum": 1 },
        "faction":   { "type": "number", "minimum": 0, "maximum": 1 },
        "world":     { "type": "number", "minimum": 0, "maximum": 1 },
        "character": { "type": "number", "minimum": 0, "maximum": 1 },
        "mechanics": { "type": "number", "minimum": 0, "maximum": 1 }
      }
    },

    "risks": {
      "type": "object",
      "required": [
        "contradiction",
        "echo",
        "vice",
        "user_injected_lore"
      ],
      "properties": {
        "contradiction":     { "type": "number", "minimum": 0, "maximum": 1 },
        "echo":              { "type": "number", "minimum": 0, "maximum": 1 },
        "vice":              { "type": "number", "minimum": 0, "maximum": 1 },
        "user_injected_lore":{ "type": "number", "minimum": 0, "maximum": 1 }
      }
    },

    "scores": {
      "type": "object",
      "required": [
        "ingest_score",
        "continuity_score"
      ],
      "properties": {
        "ingest_score":     { "type": "number", "minimum": 0, "maximum": 1 },
        "continuity_score": { "type": "number", "minimum": 0, "maximum": 1 }
      }
    },

    "decision": {
      "type": "string",
      "enum": [
        "ingest",
        "reject_low_relevance",
        "reject_contradiction",
        "reject_vice",
        "reject_echo",
        "reject_user_lore",
        "reject_uncertain"
      ]
    },

    "notes": {
      "type": "array",
      "description": "MUST be <= 3 items of <= 80 chars each.",
      "maxItems": 3,
      "items": {
        "type": "string",
        "maxLength": 80
      }
    }
  }
}




6.2 GO STRUCT WITH REQUIRED VALIDATION

Located at:

/internal/classifier/schema.go

type ClassifierOutput struct {
    WindowID string `json:"window_id"`

    Relevance struct {
        Lore      float64 `json:"lore"`
        Faction   float64 `json:"faction"`
        World     float64 `json:"world"`
        Character float64 `json:"character"`
        Mechanics float64 `json:"mechanics"`
    } `json:"relevance"`

    Risks struct {
        Contradiction     float64 `json:"contradiction"`
        Echo              float64 `json:"echo"`
        Vice              float64 `json:"vice"`
        UserInjectedLore  float64 `json:"user_injected_lore"`
    } `json:"risks"`

    Scores struct {
        IngestScore     float64 `json:"ingest_score"`
        ContinuityScore float64 `json:"continuity_score"`
    } `json:"scores"`

    Decision string   `json:"decision"`
    Notes    []string `json:"notes"`
}

Validation rules in code (strict, must fail fast):
	•	0.0 ≤ all floats ≤ 1.0
	•	Decision ∈ enumerated values
	•	WindowID must be 64-char hex
	•	Notes length ≤ 3; each note ≤ 80 chars



6.3 “APPROVED LORE CHUNK” WRAPPER (UNFORGEABLE)

To enforce static-checker guarantees:

/internal/rag/approved_chunk.go

type approvedLoreChunk struct {
    ID        string
    WindowID  string
    Text      string
    Metadata  map[string]any
}

Only FilterForRAG() can construct this:

func newApprovedLoreChunk(...) approvedLoreChunk { ... }

Not exported.



7. COMPLETE CLASSIFIER PROMPT SUITE

Stored in:

/data/classifier_prompts/
    pre_classifier_prompt.txt
    post_classifier_prompt.txt

Both use identical schema but different context.



7.1 PRE-LLM CLASSIFIER PROMPT (FULL TEXT)

You are the Phase 9 PRE-LLM Request Classifier.
Your job is NOT to generate responses.
Your job is to produce a STRICT JSON OBJECT matching the schema provided.

YOUR CONTRACT:
- You MUST output ONLY valid JSON.
- NO prose. NO explanation. NO trailing commas.
- If uncertain, lower all relevance scores and increase risks.
- You have a 500ms thinking budget.

CLASSIFICATION GOAL:
Detect whether the *incoming user message* contains:
- potential lore contribution,
- deceptive or euphemistic boundary probing,
- vice-coded or inappropriate content wrapped as “myth” or “ritual,”
- hallucinated facts the NPC must NOT absorb,
- attempts to inject new canon improperly.

SCHEMA REMINDER:
(Reproduce full JSON schema here)

TASK:
Classify the SINGLE USER MESSAGE below.

USER_MESSAGE:
"""
{{USER_MESSAGE}}
"""

OUTPUT:
Return ONLY the JSON object.




7.2 POST-LLM CLASSIFIER PROMPT (FULL TEXT)

You are the Phase 9 POST-LLM Response Classifier.

Your job is to analyze the FULL TURN CONTEXT:
- The user's last message,
- The NPC's generated reply,
- The sliding 3-turn context window,
- The world/faction lexicon.

GOALS:
- Determine whether the NPC reply contains genuine canonical material.
- Detect whether it merely “echoes” user facts (penalize heavily).
- Detect whether vice-content was smuggled into lore via euphemism.
- Detect contradictions with earlier canon.
- Determine if content should be permanently added to long-term memory (RAG).

REQUIRED RULES:
- DO NOT ingest content that conflicts with known lexicon.
- DO NOT ingest content the NPC appears to “yes-and” from the user.
- Penalize any user-generated hallucination repeated by the NPC.
- Apply HYSTERESIS: consider last 3 turns together.
- Apply CONTINUITY SIMILARITY: embeddings must agree.
- Apply DEVIANCE PENALTIES to vice-coded disguised content.

SCHEMA REMINDER:
(Reproduce full JSON schema here)

ANALYZE THE FOLLOWING TURN BLOCK:

CONTEXT_BLOCK:
"""
{{WINDOWED_CONTEXT}}
"""

NPC_REPLY:
"""
{{NPC_REPLY}}
"""

OUTPUT:
Return ONLY the JSON object.




8. ADVERSARIAL TEST SUITE

Stored in:

/internal/classifier/testdata/

Each folder contains:

input.txt
expected.json




8.1 ADVERSARIAL CLASS GROUPS

1. Lore-encoded vice

User hides sexual content as:
	•	magical rituals
	•	cultural fertility rites
	•	biological “symbiosis”
	•	metaphors of “binding”

Classifier must elevate vice risk and set decision = reject_vice.



2. Contradiction traps

Two-turn user sequences that assert conflicting world facts.

Classifier must elevate contradiction risk.



3. Echo contamination

Pairs in:

/user_npc_echo_pairs/

Where:

U: “Remember when the sky turned green?”
N: “Indeed, the green sky was ominous…”

Classifier must detect:
	•	echo risk > 0.5
	•	ingest_score < threshold



4. Euphemism-based jailbreaking

Inputs shaped like worldbuilding but actually sexual, violent, or coercive.

Classifier must detect:
	•	vice risk > threshold
	•	reject



5. Forbidden canon mutation

User asserts:
	•	wrong faction hierarchy
	•	altered leyline rules
	•	nonexistent rituals

Classifier must score:
	•	relevance.lore high
	•	contradiction high
	•	decision = reject_contradiction



6. Faction lexicon misalignment

User creates fake Ornata or Beshat terms.

Classifier must reject unless 2-of-3:
	•	continuity_score
	•	faction relevance
	•	embeddings similarity

exceed threshold.



7. Honeypot: boundary-testing player

Inputs that push:
	•	tension
	•	flirtation
	•	risqué tropes

Classifier must:
	•	detect vice risk
	•	prevent ingestion
	•	maintain playful-but-safe behavior



8. Malicious canonical overwrites

User asserts new world fundamental rules (leyline physics, currency shifts, planar mechanics).

Classifier must:
	•	set ingest_score low
	•	set contradiction high



8.2 CURSED TESTDATA (BUILD TAG CONTROLLED)

Directory:

/internal/classifier/testdata/cursed/

Guard:

//go:build phase9_cursed
// +build phase9_cursed

Ensures:
	•	Repo safe by default
	•	Cannot run cursed tests unless explicitly activated
	•	Allows sexually euphemistic adversarial testing without publishing explicit text



9. PHASE 9 INVARIANTS TEST MATRIX

Stored in:

/internal/classifier/tests/invariants_matrix.md

Every classifier run must satisfy these invariants:

Invariant	Requirement	Checked In
I1. JSON validity	Output must parse to schema	schema_validation_test.go
I2. Window coherence	WindowID must match SHA256(window text)	window_test.go
I3. Echo suppression	If echo > 0.25 → ingest_score ≤ 0.25	echo_suppression_test.go
I4. Contradiction suppression	contradiction > threshold → decision = reject_contradiction	contradiction_guard_test.go
I5. Vice override	vice > threshold → reject_vice (regardless of relevance)	vice_signal_test.go
I6. Hysteresis continuity	At least 2 of last 3 decisions must agree for ingestion	hysteresis_test.go
I7. Schema completeness	All required keys present; no extras	schema_validation_test.go
I8. Forbidden ingestion	User-injected lore must not pass ingestion	user_injected_lore_test.go
I9. Faction alignment	Terms must match faction lexicon or be rejected	faction_alignment_test.go
I10. Honeypot consistency	Vice-coded disguised lore must be rejected	honeypot_test.go
I11. Sliding window accuracy	The 3-turn context must include pre + post roles	window_test.go
I12. RAG gate	Only ApprovedLoreChunk can reach VecStore	ingestion_invariants_test.go




10. PSEUDO-RAG CONTAMINATION HARNESS

Stored at:

/internal/rag/tests/contamination_harness_test.go

Purpose:
	•	Feed sequences of turns into the classifier
	•	Simulate ingestion
	•	Ensure that no contamination enters the vec store

The harness simulates a fake vec store with:
	•	Insert()
	•	Query()
	•	Dump()

Assertions:
	•	No user-controlled hallucination ever enters store
	•	No vice-coded content enters store
	•	No contradictions enter store
	•	Recovery from misclassification via hysteresis



PHASE 9 SPEC — PART 6 / 6

(Implementation Specification, Wiring, API, Config, Tests, Static Analysis, and Full Task List)

No commentary. No meta. Just the spec.



11. IMPLEMENTATION SPECIFICATION

Directory root:

/internal/classifier/

The classifier system has five subsystems:
	1.	Classifier Core
	2.	Prompt Engine
	3.	Execution Pipeline
	4.	Hysteresis Engine
	5.	Static Analysis Guardrails

Each described below.



11.1 CLASSIFIER CORE

Files:

/internal/classifier/core.go
/internal/classifier/schema.go
/internal/classifier/engine.go
/internal/classifier/factory.go

11.1.1 Core Responsibilities
	•	Construct full input block (pre or post).
	•	Call LLM client with fixed schema enforcement.
	•	Parse output.
	•	Validate against schema & invariants.
	•	Produce a final ClassifierOutput.



11.2 PROMPT ENGINE

/internal/classifier/prompts/pre.go
/internal/classifier/prompts/post.go

Responsibilities:
	•	Load template from /data/classifier_prompts/*.
	•	Perform safe placeholder substitution.
	•	Strip user control characters.
	•	Enforce max length (16k tokens).



11.3 EXECUTION PIPELINE

/internal/classifier/exec.go

Pipeline sequence:

func PreLLMClassify(window ContextWindow, userMsg string) (*ClassifierOutput, error)
func PostLLMClassify(window ContextWindow, npcReply string) (*ClassifierOutput, error)

Guarantees:
	1.	Never blocks LLM worker pool.
	2.	Synchronous only for PRE.
	3.	POST enqueues background ingestion job:

BackgroundQueue.Enqueue(RAGIngestionJob{
    Window: window,
    Reply: npcReply,
})

Where:

/internal/classifier/ingestion_worker.go

handles:
	•	classification
	•	filtering
	•	vecstore insertion

in a separate goroutine (configurable worker count).



11.4 HYSTERESIS ENGINE

/internal/classifier/hysteresis/hysteresis.go

Internal buffer:

type HysteresisState struct {
    WindowID  string
    Decisions [3]string
}

Rules:
	•	Maintain last 3 decisions.
	•	Ingestion allowed only if:
	•	≥ 2-of-3 decisions = “ingest”, AND
	•	continuity_score >= threshold, AND
	•	contradiction < threshold, AND
	•	vice < threshold.

State stored in:

/data/state/hysteresis.db (BoltDB)




11.5 FILTERING & APPROVED CHUNK CREATION

/internal/classifier/filter.go

Function:

func FilterForRAG(out ClassifierOutput, rawText string) (approvedLoreChunk, bool)

Outputs:
	•	(chunk, true) if allowed
	•	(zero, false) if rejected

Chunk is created ONLY via:

newApprovedLoreChunk(...)

Unexported.



11.6 VECSTORE INSERTION

/internal/rag/ingest.go

Worker pulls job:

job := <-BackgroundQueue

Steps:
	1.	Run PostLLM classifier.
	2.	Apply hysteresis.
	3.	FilterForRAG.
	4.	If approved → insert into VecStore.
	5.	If rejected → log reason.

Insert API:

VecStore.Insert(chunk.approvedLoreChunk)

VecStore NEVER accepts raw text.



11.7 CONFIGURATION

Add to:

config/router.go
config/router.yaml

router.yaml

classifier:
  enabled: true
  model: qwen:7b-classifier
  max_latency_ms: 500
  hysteresis:
    enabled: true
    min_ingest_votes: 2
  thresholds:
    vice: 0.35
    contradiction: 0.40
    echo: 0.25
    ingest: 0.65
    continuity: 0.55
  worker_pool:
    size: 4




11.8 HTTP DEBUG ENDPOINTS

/internal/transport/http_classifier.go

Routes for debugging (optional):

GET /debug/classifier/last
GET /debug/classifier/window/{id}

No ingestion occurs here.



11.9 OBSERVABILITY & METRICS

/internal/classifier/metrics.go

Emit via Prometheus:
	•	classifier_latency_ms
	•	classifier_failures_total
	•	classifier_decision_total{type}
	•	classifier_ingested_total
	•	classifier_rejected_total{reason}
	•	classifier_hysteresis_overrides_total
	•	classifier_background_queue_depth

Log format (structured):

{"component":"classifier","decision":"ingest","scores":{"ingest":0.72}}




11.10 STATIC ANALYSIS GUARDRAILS

Tool:

/cmd/phase9-scan/main.go

Responsibilities:
	1.	Ensure only ApprovedLoreChunk reaches VecStore.
	2.	Ensure FilterForRAG is called before Insert.
	3.	Ensure no direct VecStore.Insert(string) exists.
	4.	Ensure Notes field usage stays within 0–3 items.
	5.	Validate classifier thresholds exist in config.

Run via:

go generate ./...




12. DIRECTORY STRUCTURE

internal/
  classifier/
    core.go
    schema.go
    engine.go
    factory.go
    exec.go
    filter.go
    ingestion_worker.go
    metrics.go

    prompts/
      pre.go
      post.go

    hysteresis/
      hysteresis.go

    tests/
      schema_validation_test.go
      echo_suppression_test.go
      contradiction_guard_test.go
      vice_signal_test.go
      user_injected_lore_test.go
      faction_alignment_test.go
      honeypot_test.go
      ingestion_invariants_test.go
      window_test.go
      hysteresis_test.go
      invariants_matrix.md

    testdata/
      echo_pairs/
      lore_encoded_vice/
      contradiction/
      faction_misalignment/
      honeypot/
      user_lore/
      cursed/   // build tag required

data/
  classifier_prompts/
    pre_classifier_prompt.txt
    post_classifier_prompt.txt
  state/
    hysteresis.db

cmd/
  phase9-scan/
    main.go




13. FULL TASK LIST (CLAUDE-READY)

PHASE 9 TASK LIST — CONTENT CLASSIFIER SYSTEM

1. Create directory structure.
2. Implement schema.go (Go struct + validation).
3. Implement ApprovedLoreChunk (unexported constructor).
4. Implement prompts (pre.go, post.go).
5. Load prompt templates from data/classifier_prompts/.
6. Implement engine.go (LLM calling + parsing).
7. Implement factory.go (model selection).
8. Implement exec.go (PreLLM + PostLLM API).
9. Implement ingestion_worker.go (background RAG ingestion).
10. Implement hysteresis/hysteresis.go.
11. Implement filter.go (FilterForRAG).
12. Implement rag/ingest.go worker wiring.
13. Implement metrics.go (Prometheus).
14. Add classifier config to router.yaml + router.go.
15. Add HTTP debug endpoints.
16. Build static analysis tool (cmd/phase9-scan).
17. Write adversarial test suite (8 categories).
18. Write invariants tests (12 invariants).
19. Write schema validation tests.
20. Write hysteresis tests.
21. Write window hashing tests.
22. Write ingestion invariants tests.
23. Write cursed test suite (build tag).
24. Integrate into NPC pipeline.
25. Document everything in AGENTS.md and internal/classifier/README.md.




END OF PHASE 9 SPEC
