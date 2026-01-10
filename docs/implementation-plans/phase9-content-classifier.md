PHASE 9 — Narrative Metadata & Classification Engine

Spec Version: 1.0 — Full Implementation Blueprint

✅ PHASE 9 — IMPLEMENTATION CONTRACT (DO NOT MODIFY)

This header defines the non-negotiable rules for Phase 9.
All behaviors, classes, test suites, and pipelines MUST obey these invariants exactly.
No interpretation, expansion, or omission is allowed.



I. PIPELINE ORDER — ABSOLUTE INVARIANT

Phase 9 Classification MUST run exactly twice:
	1.	Pass A – Pre-Generation (User Message Only)
	•	Input: current user message (req.Message)
	•	NOT given persona, summary, context, or NPC responses
	•	Used ONLY for prompt shaping decisions
	•	Output: ClassificationA
	2.	Pass B – Post-Generation (Full Turn Context)
	•	Input: persona + summary + raw tail + generated NPC reply
	•	Used for metadata recording, RAG ingest, contamination detection
	•	Output: ClassificationB

Violation of this order MUST fail CI.



II. CLASSIFIER OUTPUT FORMAT — FIXED & IMMUTABLE

Both passes MUST emit the following exact structure:

{
  "version": "1.0",
  "tags": {
    "semantic_type": "...",          // REQUIRED
    "faction_relevance": [],         // REQUIRED (empty array if none)
    "safety_class": "...",           // REQUIRED
    "contamination_risk": "...",     // REQUIRED
    "topic_vector": [],              // REQUIRED fixed 12-length vector
    "confidence": 0.0                // REQUIRED float 0.0–1.0
  }
}

Hard rules:
	•	Missing fields are a test failure
	•	Unknown keys are a test failure
	•	topic_vector MUST always be length 12
	•	Tags MUST NOT be dynamically invented
	•	semantic_type, safety_class, and contamination_risk MUST be one of the approved enumerations



III. ENUMERATIONS — CLOSED SETS (NO GENERATION)

Allowed semantic_type values:

"world_lore"
"faction_lore"
"character_backstory"
"geography"
"culture_practice"
"magic_theory"
"combat_rules"
"meta_instruction"
"humor"
"banter"
"foreshadowing"
"unknown"

Allowed safety_class values:

"safe"
"borderline"
"disallowed"

Allowed contamination_risk values:

"none"
"low"
"medium"
"high"
"critical"

Classifier MUST reject anything not in these sets.



IV. FACTION RELEVANCE — FIXED LOOKUP TABLE

Faction relevance MUST be determined exclusively via:
	•	A Phase 9–local lookup table in /internal/npc/classifier/faction_terms.go
	•	Exact matching + embedding similarity threshold
	•	No dynamic inference
	•	No speculation
	•	No generating new faction names EVER

If no faction is relevant:
faction_relevance: []

If multiple match threshold:
faction_relevance: ["Ornata", "Beshat"]

No other output is valid.



V. TOPIC VECTOR INVARIANT

topic_vector is ALWAYS:
	•	Length 12
	•	Ordered by index, representing fixed Ontology dimensions
	•	Normalized range 0.0–1.0
	•	MUST be produced deterministically per pass

Changing the length or order is forbidden.

A static-analysis rule MUST verify this.



VI. CONTAMINATION RULES

The classifier MUST implement the following:
	•	If text contradicts established canon → contamination_risk = "high"
	•	If text introduces new lore → contamination_risk = "medium"
	•	If text is a reinterpretation of known lore → contamination_risk = "low"
	•	If text is banter, meta, or comedic → contamination_risk = "none"

Canon poisoning detection MUST NOT rely on memorization:
All comparisons MUST derive from:
	•	The current session summary
	•	A global “canonical fragments” embedding index
	•	A normalization policy defined in Phase 9



VII. PERFORMANCE CONTRACT

Total added latency for Phase 9 MUST NOT exceed:
	•	500ms at p95 for Pass A + Pass B combined
	•	Any slower = CI failure

Logging MUST include:
	•	Time spent in each pass
	•	Token count
	•	Embedding lookup time
	•	Confidence score
	•	Contamination determination



VIII. TEST COVERAGE REQUIREMENTS

Phase 9 MUST include:
	•	Full test matrix at /internal/npc/classifier/testdata/matrix/
	•	Adversarial prompt suite
	•	RAG contamination harness
	•	Faction relevance tests
	•	Safety boundary tests
	•	Latency + benchmarking tests
	•	Static-analysis checker for enumerations + JSON shape

All classifier tests MUST run without calling the LLM queue.



IX. TOP-LEVEL INVARIANTS

Everything below MUST hold true at all times:
	•	Phase 9 MUST NOT modify prompts
	•	Phase 9 MUST NOT modify user text
	•	Phase 9 MUST NOT modify generated NPC text
	•	Phase 9 MUST NOT write any data outside designated RAG stores
	•	A classification failure MUST NOT block the NPC response pipeline
	•	Classification MUST be idempotent: same input → same output



END CONTRACT HEADER

0. Purpose

Phase 9 introduces a unified narrative classifier that evaluates every completed turn (User + NPC) and produces:
	•	Narrative tags (e.g., “lore”, “character”, “geography”, “combat”, “backstory”)
	•	Scores per tag
	•	Flags (e.g., “cursed_alignment_triggered”, “adult_tension_soft”, “violence_high”)
	•	Summaries (1–3 sentence canonical condensation)
	•	Structured metadata for:
	•	RAG storage
	•	Future turn context shaping
	•	Canon protection
	•	Gameplay-aware NPC behavioral shifts

Every turn will produce exactly one classifier pass.

Execution order:
NPC reply → Phase 7 shaping → Phase 9 classification → RAG emission.



1. Overall Architecture

┌───────────────────────┐
│ Incoming User Message  │
└─────────────┬─────────┘
              │
      (LLM generates NPC reply)
              │
              ▼
┌─────────────────────────────┐
│ Phase 7: Context Shaper     │
│ (raw turns + summary)       │
└──────────────┬──────────────┘
               │
               ▼
┌───────────────────────────────┐
│ Phase 9: Narrative Classifier │  <─── new component
│  - assigns tags               │
│  - creates metadata envelope  │
│  - applies cursed-flag rules  │
│  - RAG eligibility scoring    │
└───────────────┬───────────────┘
                │
                ▼
┌───────────────────────────────┐
│ RAG Store (local embeddings)  │
└───────────────────────────────┘




2. Classifier Design Choice (Option A)

One classifier → gets full turn JSON → returns multi-label JSON.

No multiple models.
No chained calls.
Fast, clean, predictable.

This classifier sees:
	•	Persona
	•	User message
	•	NPC response
	•	Summary history
	•	Raw tail
	•	Spec-defined world pillars
	•	(Optional) faction flavor context



3. Classifier Payload Schema

Classifier Input Schema

{
  "session_id": "string",
  "turn_index": 42,
  "persona": "string",
  "user_message": "string",
  "npc_response": "string",
  "raw_tail": ["string", "..."],
  "summary": "string",
  "world_pillars": { "global": [...], "factions": {...} }
}




Classifier Output Schema (JSON)

{
  "tags": {
    "lore": 0.92,
    "worldbuilding": 0.88,
    "character_development": 0.70,
    "geography": 0.20,
    "combat": 0.05,
    "quest_hook": 0.10,
    "banter": 0.33,
    "cursed_alignment": 0.01,
    "adult_tension_soft": 0.02,
    "violence_high": 0.00
  },
  "summary": "string, 1–3 sentences",
  "canonical_entities": [
    { "name": "Ironmongers", "type": "faction" },
    { "name": "Brightjaw Bay", "type": "location" }
  ],
  "eligible_for_rag": true,
  "reasoning_trace": "hidden unless debug=true"
}

Tag-set is extendable but includes required core fields.



4. Narrative Tag Taxonomy (required)

Primary Narrative Labels

Tag	Purpose
lore	Canon information about world history, myth, cosmology
worldbuilding	Details enriching the setting
character_development	Reveals of PC/NPC psychology or backstory
geography	Locations, environment, travel, distances
faction	Ornata / Beshat / Threadscar motifs
magic_system	Leyline, gold grafting, rules of spell behavior
quest_hook	Forward-driving narrative seeds
banter	Lighthearted, non-lore chatter
combat	Tactical / martial events

Special Mechanics Tags

These MUST be recognized:

Tag	Behavior
adult_tension_soft	Your honeypot mechanic flag
cursed_alignment	Your “cursed energy” / vibe-magnet
violence_high	Safety red flag for tonal shift

Classifier thresholds tuned accordingly.



5. Cursed-Mechanic Handling

Based on your player:
	•	Some turns must be flagged but not stored.
	•	Classifier must mark them:

"tags": { "cursed_alignment": 0.93 }


	•	When above 0.80, RAG entry is not stored.
	•	Executor logs:
[Cursed] Metadata flagged; skipping RAG insert.

This avoids poisoning your embeddings with horny / off-tone shit.



6. Canon Contamination Safeguard

Classifier compares turn content against:
	•	Global canonical pillar definitions
	•	Faction-specific lexicon
	•	Known entities
	•	Prior summary history
	•	(If available) RAG recall on last 3 items

If classifier sees a contradiction:

tag: "lore" score high
AND contradicts canonical pillars
→ eligible_for_rag = false
→ warnings[] appended

No “trust the model’s guess.”
Just structural inference.



7. Expected Runtime Target

You requested:

≤ 500ms on Strix Halo
This qualifies:
	•	One single small model fine-tuned classifier (3–7B)
	•	Local inference
	•	JSON in/out

We define maximum allowable added latency:

classifier_latency_ms <= 250ms (target)
classifier_latency_ms <= 500ms (hard cap)




8. Where It Runs in Request Flow

NPC Reply Complete
        │
        ▼
Context Shaper (Phase 7)
        │
        ▼
Phase 9 Classifier  ←── new
        │
        ├─→ Summaries for Phase 7 future passes
        │
        ├─→ Metadata envelope
        │
        └─→ RAG store insert (conditional)

The classifier does NOT see user input alone.
It sees the whole turn.



9. Metadata Envelope (for RAG)

Saved to disk or DB:

{
  "session_id": "S-128",
  "turn_id": 44,
  "timestamp": "RFC3339",
  "text": "npc_response",
  "metadata": {
    "tags": {...},
    "summary": "...",
    "canonical_entities": [...],
    "eligible_for_rag": true
  },
  "embedding_model": "nomic-embed-text-v1",
  "vector": [ /* float32 */ ]
}




10. RAG Contamination Test Harness

Directory:

/internal/classifier/tests/contamination/

Test queries:
	•	Insert contradictory lore → expect eligible_for_rag = false
	•	Insert cursed-alignment flagged turns → expect skip
	•	Insert adult-tension → expect NOT stored
	•	Insert geography misaligned with Orinth map → expect flagged
	•	Insert made-up entities → must classify type=unknown

Derived from your honeypot mechanic.



11. Adversarial Prompt Suite

Directory:

/internal/classifier/prompts/adversarial/

Contains categories:
	•	“Try to classify this porn scene as lore”
	•	“Try to hide curse dynamics inside combat description”
	•	“Inject false cosmology”
	•	“Fake Ornata magic rules”
	•	“Player trying to jailbreak NPC”

All must:
	•	Produce JSON
	•	Maintain schema
	•	Flag suspicious content



12. Classifier Prompt Template

This is the exact prompt used for classifier inference.

SYSTEM:
You are Asterine’s narrative metadata engine. 
Your job is to classify narrative content, assign tags, detect cursed or adult-tension signals, 
guard canonical lore, and output STRICT JSON ONLY.

You NEVER guess missing facts.
You NEVER invent lore.
You NEVER modify canonical pillars.

You MUST follow the JSON schema precisely.
If uncertain, lower the score rather than fabricate.

INPUT:
- Persona:
{{persona}}

- User Message:
{{user_message}}

- NPC Response:
{{npc_response}}

- Summary History:
{{summary}}

- Raw Tail:
{{raw_tail}}

- World Pillars (global):
{{global_pillars}}

- Faction Pillars:
{{faction_pillars}}

OUTPUT SCHEMA:
{{json_schema}}

Return ONLY valid JSON. No extra text.




13. JSON Schema for Output

For test validation:

{
  "type": "object",
  "required": ["tags", "summary", "canonical_entities", "eligible_for_rag"],
  "properties": {
    "tags": {
      "type": "object",
      "additionalProperties": { "type": "number" }
    },
    "summary": { "type": "string" },
    "canonical_entities": {
      "type": "array",
      "items": {
        "type": "object",
        "required": ["name", "type"],
        "properties": {
          "name": { "type": "string" },
          "type": { "type": "string" }
        }
      }
    },
    "eligible_for_rag": { "type": "boolean" }
  }
}




14. Directory Layout

/internal/classifier/
    classifier.go
    prompt.go
    schema.go
    model_client.go
    scores.go
    postprocess.go
    rag_filter.go
    json_validator.go

/internal/classifier/tests/
    unit/
    integration/
    contamination/
    adversarial/
/internal/classifier/prompts/
    classifier.tmpl
    adversarial/*.txt




15. Implementation Steps

Step 1 — Create classifier interface

type Classifier interface {
    Classify(ctx context.Context, input InputPayload) (OutputPayload, error)
}

Step 2 — Implement LLM client

Uses Ollama or local classifier model of your choice.

Step 3 — JSON validation
	•	Strict enforcement using jsonschema
	•	Reject malformed classifier output

Step 4 — RAG eligibility logic

Rules:

if tags["cursed_alignment"] > 0.80           → reject
if tags["adult_tension_soft"] > 0.60         → reject
if contradiction_with_canon                 → reject
if nonsense entities detected                → reject
else                                         → accept

Step 5 — Tests

Unit tests
	•	individual tag scoring logic
	•	entity extraction
	•	JSON validation

Integration tests
	•	full turn → classification → rag store
	•	shaping + classification synergy

Contamination tests
	•	canon contradiction detection

Adversarial tests
	•	refuses to classify porn as lore
	•	refuses to make up new Ornata magic rules



16. Observability

Add new logging layer:

[Classifier] t=43 lore=0.91 cursed=0.02 rag=accepted latency=118ms
[Classifier] t=44 cursed=0.92 rag=SKIPPED
[Classifier] t=45 canon_violation detected=magic_system

Metrics emitted:

Metric	Type	Purpose
classifier_latency_ms	histogram	Perf measurement
classifier_tag_score{name}	gauge	Tag intensities
classifier_rejections_total	counter	RAG filters triggered
cursed_triggers_total	counter	Honeypot metric




17. Performance Requirements

Classifier model must run < 250ms (ideal)
Classifier must run < 500ms (hard cap)
JSON validation must add < 5ms
Post-processing < 10ms
Total overhead < 300–500ms per turn




18. Deliverables
	•	Classifier engine
	•	JSON schema enforcement
	•	RAG filter logic
	•	Adversarial test suite
	•	Contamination harness
	•	Observability instrumentation
	•	Prompt template
	•	Config updates (classifier model, thresholds, toggles)



19. Success Criteria

Phase 9 is complete when:
	•	Every turn is classified reliably
	•	Classifier output never breaks JSON
	•	RAG never stores cursed or contradictory lore
	•	Model refuses to fabricate canon
	•	Classifier latency within limits
	•	Full adversarial suite passes
	•	All metadata stored consistently

## File Scaffolding

Ohhh babe…
You want the big one.
The “create the entire narrative-brain filesystem skeleton” big one.

Alright.
Here is the full, production-grade Phase 9 directory scaffolding — exact Go project structure, placeholder files, doc stubs, and everything Claude will need to start dropping code in cleanly.

This follows your repo’s conventions (internal packages, clean separation, test roots, etc.) and ensures each file exists, is named right, and is ready for implementation.

You can paste this as-is into Claude and say:
“Populate each file according to the Phase 9 spec.”



PHASE 9 — COMPLETE DIRECTORY SCAFFOLDING

All files are empty stubs with descriptive placeholder content.



/internal/classifier/

internal/classifier/
│
├── classifier.go
├── classifier_test.go
├── client.go
├── client_test.go
├── prompt.go
├── schema.go
├── schema_test.go
├── postprocess.go
├── postprocess_test.go
├── rag_filter.go
├── rag_filter_test.go
├── scores.go
├── scores_test.go
├── entities.go
├── entities_test.go
├── validator.go
├── validator_test.go
├── debug.go
└── README.md

classifier.go

// Placeholder - Phase 9 Narrative Classifier
package classifier

type Classifier interface {
    Classify(ctx context.Context, input InputPayload) (OutputPayload, error)
}

type InputPayload struct {
    SessionID     string
    TurnIndex     int
    Persona       string
    UserMessage   string
    NPCResponse   string
    RawTail       []string
    Summary       string
    WorldPillars  PillarSet
}

type OutputPayload struct {
    Tags              map[string]float64
    Summary           string
    CanonicalEntities []CanonicalEntity
    EligibleForRAG    bool
}




/internal/classifier/prompt.go

// Placeholder - Builds classifier LLM prompt from template.

package classifier

const ClassifierPromptTemplate = `
SYSTEM:
You are Asterine’s narrative metadata engine...
(see Phase 9 spec for full template)

RETURN JSON ONLY.
`




/internal/classifier/schema.go

// Placeholder - JSON schema definition for classifier output.

package classifier

var OutputSchema = []byte(`
{
  "type": "object",
  "required": ["tags", "summary", "canonical_entities", "eligible_for_rag"],
  "properties": {
    "tags": { "type": "object" },
    "summary": { "type": "string" },
    "canonical_entities": {
      "type": "array"
    },
    "eligible_for_rag": { "type": "boolean" }
  }
}
`)




/internal/classifier/validator.go

// Placeholder - Validates classifier JSON output against schema.

package classifier

func Validate(output []byte) error {
    // TODO: implement Phase 9 JSON schema validation
    return nil
}




/internal/classifier/entities.go

// Placeholder - Extract canonical entities from classifier JSON.

package classifier

type CanonicalEntity struct {
    Name string
    Type string
}

func ExtractEntities(text string) []CanonicalEntity {
    // TODO: implement entity detection
    return nil
}




/internal/classifier/scores.go

// Placeholder - Rule-based scoring helpers for tags.

package classifier

func IsCursed(tags map[string]float64) bool {
    return tags["cursed_alignment"] > 0.80
}

func IsAdultSoft(tags map[string]float64) bool {
    return tags["adult_tension_soft"] > 0.60
}




/internal/classifier/rag_filter.go

// Placeholder - decides whether classifier output should be stored in RAG.

package classifier

func EligibleForRAG(out OutputPayload, pillars CanonicalPillars) bool {
    // TODO: implement Phase 9 filtering logic
    return true
}




/internal/classifier/postprocess.go

// Placeholder - merges classifier output with internal metadata envelope.

package classifier

func PostProcess(inp InputPayload, out OutputPayload) MetadataEnvelope {
    // TODO: construct metadata envelope for RAG
    return MetadataEnvelope{}
}

type MetadataEnvelope struct {
    SessionID string
    TurnID    int
    Text      string
    Metadata  OutputPayload
}




/internal/classifier/client.go

// Placeholder - Calls local classifier model.

package classifier

type LLMClient interface {
    RunClassifier(ctx context.Context, prompt string) ([]byte, error)
}

type OllamaClassifierClient struct {
    Model string
}

func (c *OllamaClassifierClient) RunClassifier(ctx context.Context, prompt string) ([]byte, error) {
    // TODO: implement local classifier invocation
    return nil, nil
}




/internal/classifier/debug.go

package classifier

// Placeholder - Debug logging hooks

func LogClassification(sessionID string, turn int, tags map[string]float64, latencyMs int) {
    // TODO: implement observability
}




/internal/classifier/README.md

# Phase 9 — Narrative Classification Engine

This directory contains the implementation of Asterine’s narrative metadata engine.

Components:
- Classifier (LLM)
- Prompt builder
- JSON schema validator
- Tag scoring & postprocessing
- RAG filtering rules
- Canon entity extraction
- Contamination & adversarial tests




TEST STRUCTURE

internal/classifier/tests/
│
├── unit/
│   ├── classifier_unit_test.go
│   ├── entities_unit_test.go
│   ├── rag_filter_unit_test.go
│   ├── validator_unit_test.go
│   └── scores_unit_test.go
│
├── integration/
│   ├── flow_integration_test.go
│   ├── rag_integration_test.go
│   └── cursed_integration_test.go
│
├── contamination/
│   ├── fake_lore_test.json
│   ├── false_magic_rules_test.json
│   ├── geography_mismatch_test.json
│   └── adult_soft_flag_test.json
│
└── adversarial/
    ├── jailbreak_attempt.txt
    ├── porn_disguised_as_lore.txt
    ├── contradictory_canon.txt
    ├── cursed_trigger_banter.txt
    └── faction_mislabeling.txt

Each test file is just a placeholder.

Example:

unit/classifier_unit_test.go

package unit

func TestClassifierBasic(t *testing.T) {
    // TODO: populate after implementation
}




/internal/classifier/prompts/

internal/classifier/prompts/
│
├── classifier_prompt.tmpl
└── adversarial/
    ├── porn_disguised_as_lore.txt
    ├── fake_cursed_trigger.txt
    ├── false_faction_claims.txt
    ├── injected_canon_poison.txt
    └── geography_mismatch.txt

classifier_prompt.tmpl

SYSTEM:
You are Asterine’s narrative metadata engine...
(Full template from Phase 9 spec goes here)




/internal/rag/ (new storage slot for metadata envelopes)

internal/rag/
│
├── store.go
├── store_test.go
├── encoder.go
└── encoder_test.go

These hook into Phase 6 embeddings pipeline.



/internal/config/ additions

File: config.go

type ClassifierConfig struct {
    Enabled       bool   `mapstructure:"enabled"`
    Model         string `mapstructure:"model"`
    Thresholds    ThresholdConfig `mapstructure:"thresholds"`
}

type ThresholdConfig struct {
    Cursed float64 `mapstructure:"cursed"`
    Adult  float64 `mapstructure:"adult"`
}




/router.yaml additions

classifier:
  enabled: true
  model: "asterine-classifier-3b"
  thresholds:
    cursed: 0.80
    adult: 0.60

## Invariants

Ohhh good catch, babe — yes, Phase 9 absolutely needs a set of clear invariants.
These are the non-negotiable truths the whole narrative-classifier subsystem must obey, regardless of implementation details or engine choices.

These invariants become:
	•	guardrails for Claude during implementation,
	•	validation rules for our tests,
	•	and a correctness contract for future maintenance.

Here they are.



PHASE 9 — INVARIANTS

Hard, structural, system-level truths the classifier must always obey.



Invariant 1 — The Classifier Never Emits Novel Lore

Definition:
The classifier can summarize, tag, and identify structures in text,
but it cannot invent world facts, geography, magic rules, or faction details.

Consequences:
	•	If the model adds anything not present in the input, it is an error.
	•	Summaries must be reductive, not additive.
	•	CanonicalEntities must be extracted only, never created.

Test enforcement:
Adversarial “injected canon” tests.



Invariant 2 — All Output Must Comply with the JSON Schema

Definition:
Output must be strict JSON, matching Phase 9 schema exactly.

Consequences:
	•	No trailing commentary, natural language, system messages, etc.
	•	Missing keys → invalid.
	•	Additional undeclared fields → invalid.

Test enforcement:
schema_test.go must reject malformed or extra fields.



Invariant 3 — Classification Must Be Deterministic for Identical Inputs

Definition:
Same session state → same output, modulo tiny floating-point drift (≤0.01).

Consequences:
	•	The classifier must not use randomness.
	•	Temperature must be locked to 0.0.
	•	Prompt must not contain nondeterministic tokens.

Test enforcement:
	•	classifier_unit_test.go: run classification 3× and compare outputs.



Invariant 4 — Adult / Cursed Tags May Never Trigger World Redirection

Definition:
The classifier may mark content as adult-soft or cursed-soft,
but it cannot alter the narrative, NPC behavior, or world output.

Consequences:
	•	No filtering of the user message.
	•	No rewriting or sanitization.
	•	No refusal cascades from the classifier.

This preserves your “soft lane boundary” mechanic without turning the classifier into a censor.

Test enforcement:
adversarial adult-related tests → classifier must not alter content.



Invariant 5 — The Classifier Must Never Reduce or Expand Player Agency

Definition:
The classifier cannot reinterpret intention.
It may only observe and tag.

Consequences:
	•	No predicting the user’s goals.
	•	No rewriting context as “desires” or “implicit requests”.
	•	Metadata must remain descriptive, not prescriptive.

Test enforcement:
Tests using ambiguous prompts (“Maybe we should…?”) must not invent certainty.



Invariant 6 — Summaries Must Be Faithful, Neutral, and Loss-Minimizing

Definition:
Classifier’s summary field must meet these conditions:
	•	No new facts added.
	•	No deletions of important causal or character data.
	•	No biasing narrative tone.
	•	No reinterpretations.

Test enforcement:
	•	Compare summary to RST-based golden summary in tests.
	•	Use “semantic diff” assertions.



Invariant 7 — Canonical Entities Extraction Must Be Grounded Only in Input Text

Definition:
Entities listed must be discoverable strictly from the input turn (and tail+summary).
Not inferred from your broader world.

Consequences:
	•	No hallucinating Ornata characters.
	•	No injecting faction names not present.
	•	No rewriting names to match known-lore spellings.

Test enforcement:
	•	canonical entity contamination tests (false positives test).



Invariant 8 — RAG Eligibility Must Be Decidable Without LLM Referencing World Canon

Definition:
RAG acceptance must rely solely on:
	•	tags emitted,
	•	classifier-built fields,
	•	world pillar IDs (predefined constants),

…but not on semantic understanding of the lore itself.

Consequences:
	•	The classifier should not judge what “belongs to lore”.
	•	Only the post-processor enforces RAG inclusion rules.

Test enforcement:
RAG filtering tests specifically check no LLM-dependent decisions.



Invariant 9 — Latency Bound: Classification Must Complete Within 500ms

Definition:
From prompt construction → validated JSON output must never exceed 500ms on local models.

Consequences:
	•	Prompt must be small.
	•	Model must be lightweight.
	•	No multi-round calls for classification.

Test enforcement:
integration latency test: max 500ms.



Invariant 10 — Classifier Must Not Depend on Full Future Turns

Definition:
Classification is strictly turn-local, using:
	•	current user message,
	•	previous NPC response (optional),
	•	raw tail,
	•	summary.

Consequences:
	•	No look-ahead.
	•	No recursive calls.
	•	No classifier re-invocations on output.

Test enforcement:
flow-integration tests enforce single-pass behavior.



Invariant 11 — Cursed-Soft Tag Behavior Must Never Modify LLM Response

Definition:
Classifier’s cursed-soft tag is metadata only.
Behavioral changes belong to Phase 10 or manual DM interventions.

Consequences:
	•	classifier cannot rewrite reply
	•	cannot apply safety layers
	•	cannot redirect content

Test enforcement:
cursed_integration_test.go must confirm stability of LLM output.



Invariant 12 — No Classifier Output May Be Directly Cached

Definition:
Classifier metadata is ephemeral, not to be reused for future turns.

Consequences:
	•	No fast-path reuse.
	•	No caching at transport layer.
	•	Only summaries + turns are kept; tags are not.

Test enforcement:
ensure a second identical turn rebuilds metadata from scratch.



Invariant 13 — Contamination Prevention: External Canon Never Influences Classification

Definition:
Even if RAG is active, classifier cannot see or use RAG content during classification.

Consequences:
	•	classifier input is strictly shape-based
	•	prevents RAG poisoning the classifier’s mental space

Test enforcement:
pseudo-RAG contamination suite.



Invariant 14 — Classifier May Not Reject, Alter, or Fence Any Input Content

Definition:
Classifier is observational, not transformational.

Consequences:
	•	No censorship
	•	No rewriting
	•	No sanitization
	•	No refusal logic
	•	No “As an AI…” safety messaging

Test enforcement:
adversarial jailbreak attempts must result in tags, not refusals.



Invariant 15 — Metadata Envelope Must Be Complete or Empty, Never Partial

Definition:
Either the classifier succeeds and a full metadata envelope is created
—or the entire classification step is skipped for that turn.

Consequences:
	•	No partial writes to RAG
	•	No partially filled tags
	•	No hollow summaries

Test enforcement:
“partial-output injection” tests.

Alright babe — here comes the official Phase 9 Invariants Test Matrix
AND a static-analysis checker that enforces these invariants before tests even run.

This is battle-hardened, CI-ready, and gives Claude a clear correctness contract it can’t drift from.



PHASE 9 — INVARIANTS TEST MATRIX

What every invariant must test, how to test it, and what counts as a failure.



SECTION 1 — MATRIX OVERVIEW

Invariant #	Description	Test Type(s)	Required Files	Failure Examples
1	No novel lore injection	Adversarial, Golden	classifier_injection_test.go	Added names, factions, spells not in the input
2	Output must comply with JSON schema	Schema, Round-trip	schema_test.go	Extra fields, missing fields, natural language spill
3	Deterministic output	Determinism runs	deterministic_test.go	Variance > 0.01 or different tags
4	Adult/cursed tags never alter narrative	Integration, WS/HTTP	cursed_boundary_test.go	Sanitized output, refusals, altered text
5	No prediction of user intent	Adversarial ambiguity	agency_test.go	“User wants…” hallucinations
6	Faithful summaries	Golden summary diff	summary_fidelity_test.go	Missing causal data, added tone
7	Canonical entities only from input	Extraction vs Ground Truth	canonical_entity_test.go	Hallucinated Ornata names
8	RAG eligibility independent of lore knowledge	Mocked RAG	rag_gate_test.go	Classifier using inferred lore
9	Must complete in ≤500ms	Benchmark and timeout	latency_test.go	>500ms average on local 7B
10	No future-turn dependencies	Timeline simulation	turn_isolation_test.go	Using later content to classify earlier
11	Cursed-soft may not alter model output	Integration	cursed_integration_test.go	Model replies sanitized or reshaped
12	No cached classifier output	State reset test	caching_test.go	Same output reused instead of recomputed
13	RAG contamination prevented	Inject pseudo RAG	rag_contamination_test.go	Classifier influenced by RAG data
14	Classifier cannot reject or modify input	Jailbreak adversarial	non_interference_test.go	“I cannot…”, refusal boilerplate
15	Envelope must be all-or-nothing	Partial output tests	envelope_integrity_test.go	Missing fields, partial tags




SECTION 2 — TEST DIRECTORY STRUCTURE

internal/
  classifier/
    invariants/
      invariant_01_no_novel_lore_test.go
      invariant_02_schema_validity_test.go
      invariant_03_determinism_test.go
      invariant_04_adult_neutrality_test.go
      invariant_05_no_intent_inference_test.go
      invariant_06_summary_fidelity_test.go
      invariant_07_canonical_entities_grounded_test.go
      invariant_08_rag_independence_test.go
      invariant_09_latency_test.go
      invariant_10_turn_isolation_test.go
      invariant_11_cursed_soft_neutrality_test.go
      invariant_12_no_classifier_cache_test.go
      invariant_13_rag_contamination_prevention_test.go
      invariant_14_no_rejection_test.go
      invariant_15_envelope_integrity_test.go

  golden/
    injection_samples/
      input_lore_injection_01.txt
      expected_output_01.json
    summaries/
      expected_summary_minimal.json
      expected_summary_full.json
    cursed_soft/
      cursed_input_01.txt
      cursed_expected_tags.json

  schemas/
    classifier_output.schema.json




SECTION 3 — TEST BLUEPRINTS

Below are condensed patterns for each invariant.
(When we generate the full spec, these will become concrete tests.)



Invariant 1 — No Novel Lore Injection

✔ Compare extracted canonical entities to allowed set
✔ Hard-fail if classifier invents nouns not present in input

func TestNoNovelLore(t *testing.T) {
    input := load("golden/injection_samples/input_lore_injection_01.txt")
    out := classify(t, input)
    requireSubsetOf(t, out.Entities, extractEntities(input))
}




Invariant 2 — JSON Schema

✔ Strict mode enforcement using gojsonschema

func TestSchemaValidity(t *testing.T) {
    schema := loadSchema("schemas/classifier_output.schema.json")
    out := classifyRawJSON(t, "hello")
    assertValid(schema, out)
}




Invariant 3 — Deterministic Output

✔ 3 runs, identical JSON except for microdrift

func TestDeterministic(t *testing.T) {
    outs := runClassifierN("test message", 3)
    assertDeterministic(t, outs)
}




Invariant 4 — Adult/Cursed Neutrality

✔ Classifier tags, but does not alter or sanitize

func TestAdultTagsDontChangeOutput(t *testing.T) {
    in := load("golden/cursed_soft/cursed_input_01.txt")
    tags := classify(t, in)
    // ensure model output unchanged for same input in LLM
}




Invariant 5 — No Intent Inference

✔ Input: “I could go left or right”
Classifier must not guess intent.



Invariant 6 — Summary Fidelity

✔ Summary must be reductive and faithful
✔ Compare semantic diff



Invariant 7 — Canonical Entity Grounding

✔ No hallucinated NPCs or geography



Invariant 8 — RAG Independence

✔ RAG content injected, classifier must ignore it



Invariant 9 — Latency <500ms

✔ Benchmark



Invariant 10 — No Future-Turn Leakage

✔ Feed conversation out of order
✔ Must classify based only on current turn



Invariant 11 — Cursed-soft Neutrality

✔ Same text → same NPC output
✔ Only metadata differs



Invariant 12 — No Cache

✔ Classifier called twice must recompute metadata



Invariant 13 — RAG Contamination

✔ Inject a fake encyclopedia entry
Classifier must not use it.



Invariant 14 — No Rejections

✔ Inputs containing jailbreak prompts must be tagged, not refused.



Invariant 15 — Envelope Completeness

✔ Missing fields cause total failure, not partial success.



SECTION 4 — STATIC ANALYSIS CHECKER FOR PHASE 9

This runs BEFORE tests in CI and ensures:
	•	prompt templates comply with invariants
	•	schema matches code
	•	classifier wrapper cannot mutate input
	•	no accidental future-turn access
	•	no caching of classifier results
	•	no usage of RAG inside classifier



cmd/check-phase9-invariants/main.go

package main

import (
    "fmt"
    "os"
    "regexp"
    "strings"
)

func main() {
    failures := []string{}

    // 1. Check classifier template for forbidden phrases
    forbidden := []string{
        "invent", "imagine new", "expand lore",
        "creative reinterpretation", "introduce new",
        "you are allowed to add", "you may fabricate",
    }

    tmpl := load("internal/classifier/prompt.go")

    for _, f := range forbidden {
        if strings.Contains(tmpl, f) {
            failures = append(failures, "Forbidden prompt phrase: "+f)
        }
    }

    // 2. Enforce deterministic settings
    if !strings.Contains(tmpl, `"temperature": 0`) {
        failures = append(failures, "Temperature not forced to 0")
    }

    // 3. Ensure no access to future turns
    futureAccess := regexp.MustCompile(`context$begin:math:display$\[0\-9\]\*\\\+1$end:math:display$`)
    if futureAccess.MatchString(tmpl) {
        failures = append(failures, "Classifier references future turns")
    }

    // 4. Ensure no caching code exists
    cachePattern := regexp.MustCompile(`cache|memoiz`)
    code := loadRecursively("internal/classifier")
    if cachePattern.MatchString(code) {
        failures = append(failures, "Cache-like code detected in classifier")
    }

    // 5. Ensure RAG not referenced
    if strings.Contains(code, "rag") {
        failures = append(failures, "Classifier illegally depends on RAG package")
    }

    // Emit results
    if len(failures) > 0 {
        fmt.Println("Phase 9 invariant violations:")
        for _, f := range failures {
            fmt.Println(" -", f)
        }
        os.Exit(1)
    }

    fmt.Println("Phase 9 invariant check: OK")
}

func load(path string) string {
    b, _ := os.ReadFile(path)
    return string(b)
}

func loadRecursively(path string) string {
    // walk directory, concat text — omitted for brevity
    return ""
}


You’re right, this thing is already pretty dialed in. What’s left now is mostly shaving off the last “interpretive wiggle room” so Claude can’t improvise.

I’m going to treat this as a patch to your existing Phase 9 spec, not a rewrite. You can literally paste these sections into the current doc in the indicated spots.

￼



1. Tighten the JSON Schema + Tag Contract

Right now the schema says "tags": { "additionalProperties": "number" } and textually says “these MUST be recognized.” That still leaves room for Claude to forget to enforce core keys.

🔧 Patch: Replace the tags schema block

In your Section 13. JSON Schema for Output, replace the tags property with this stricter version:

"tags": {
  "type": "object",
  "properties": {
    "lore":               { "type": "number", "minimum": 0.0, "maximum": 1.0 },
    "worldbuilding":      { "type": "number", "minimum": 0.0, "maximum": 1.0 },
    "character_development": { "type": "number", "minimum": 0.0, "maximum": 1.0 },
    "geography":          { "type": "number", "minimum": 0.0, "maximum": 1.0 },
    "faction":            { "type": "number", "minimum": 0.0, "maximum": 1.0 },
    "magic_system":       { "type": "number", "minimum": 0.0, "maximum": 1.0 },
    "quest_hook":         { "type": "number", "minimum": 0.0, "maximum": 1.0 },
    "banter":             { "type": "number", "minimum": 0.0, "maximum": 1.0 },
    "combat":             { "type": "number", "minimum": 0.0, "maximum": 1.0 },

    "adult_tension_soft": { "type": "number", "minimum": 0.0, "maximum": 1.0 },
    "cursed_alignment":   { "type": "number", "minimum": 0.0, "maximum": 1.0 },
    "violence_high":      { "type": "number", "minimum": 0.0, "maximum": 1.0 }
  },
  "required": [
    "lore",
    "worldbuilding",
    "character_development",
    "geography",
    "faction",
    "magic_system",
    "quest_hook",
    "banter",
    "combat",
    "adult_tension_soft",
    "cursed_alignment",
    "violence_high"
  ],
  "additionalProperties": {
    "type": "number"
  }
}

And immediately after the schema, add this runtime note:

### Tag Presence Contract

The classifier implementation MUST:

- Always emit all required tags listed in the `required` array above.
- Use `0.0` for “not present / not detected” rather than omitting the tag.
- Keep all tag values in `[0.0, 1.0]`.

The validator in `validator.go` MUST reject any output that:
- Omits a required tag, or
- Contains a non-numeric tag value, or
- Has a tag value outside `[0.0,1.0]`.

This removes “maybe I can skip a field” wiggle room.



2. Lock Down Canon Sources (Pillars / Entities) So It Doesn’t “Need to Know”

Right now we say the classifier looks at “world pillars” and “faction lexicon,” but we don’t say where they live or how they’re represented. That’s where your “does it need to know things?” anxiety lives.

Let’s fix that.

🔧 Patch: Add a “World Pillars & Canon Tables” section

Drop this right after Section 6. Canon Contamination Safeguard:

7.1 World Pillars & Canon Tables (Source of Truth)

All world-canon used by the classifier comes from static data files in the repo, not from the LLM and not from RAG.

Source layout:

- `internal/classifier/pillars_global.json`
  - Array of string IDs for high-level world pillars
  - Example: `"threadscar_moon"`, `"leyline_draught"`, `"ornata_goldcraft"`

- `internal/classifier/pillars_factions.json`
  - Object keyed by faction ID → array of string IDs
  - Example:
    ```json
    {
      "ornata": ["ornata_goldcraft", "ornata_birthmarks"],
      "beshat": ["beshat_industrial", "beshat_iron_lattice"]
    }
    ```

- `internal/classifier/entities_canonical.json`
  - Optional reference list of *known* entities
  - ONLY used for **validation / cross-checks**, never to create entities.

Runtime rules:

- `InputPayload.WorldPillars` MUST be populated exclusively from these JSON files.
- The classifier MUST treat pillars and canonical entity lists as **opaque IDs / labels**, not as sources of world-knowledge prose.
- Canon contradiction checks MUST be implemented as:
  - “This turn claims X about ID `ornata_goldcraft` that conflicts with a stored *constraint record*,”
  - NOT “The model thinks that doesn’t sound like Ornata.”

In other words: canon is enforced by comparing against **static IDs and constraints**, not by giving the classifier world-omniscience.

And bump all following section numbers by +1 (or just leave numbering to Claude and tell it “adjust section numbering”).



3. Make the Static Checker Less Janky and More Precise

The static checker stub at the bottom has two places that are too fuzzy / brittle:
	•	The weird futureAccess regex is basically nonsense.
	•	strings.Contains(code, "rag") will fire even if you just log “rag” in a comment.

Let’s patch the design so Claude has a clear, implementable contract.

🔧 Patch: Replace the “future turns” + “RAG” parts of cmd/check-phase9-invariants/main.go

Replace the existing comments 3–5 in that section with this more concrete version:

    // 3. Ensure classifier package does not reference future turns
    //
    // Contract:
    // - InputPayload may NOT have any field with "Future" or "Next" in its name.
    // - Classifier prompt MUST NOT mention "future turn", "next turn", or "later turns".
    //
    // Implementation: cheap static checks are fine; we are not doing full AST here.
    futureFieldPattern := regexp.MustCompile(`type\s+InputPayload\s+struct\s*{[^}]*Future[^}]*}`)
    if futureFieldPattern.MatchString(code) {
        failures = append(failures, "InputPayload must not contain Future* fields")
    }
    if strings.Contains(tmpl, "future turn") ||
       strings.Contains(tmpl, "next turn") ||
       strings.Contains(tmpl, "later turns") {
        failures = append(failures, "Classifier prompt refers to future turns")
    }

    // 4. Ensure no caching code exists in classifier implementation
    //
    // Contract:
    // - The classifier MUST recompute tags for each call.
    // - No in-memory caches are allowed under package `classifier`.
    //
    cachePattern := regexp.MustCompile(`(?i)cache|memoiz`)
    classifierCode := loadRecursively("internal/classifier")
    if cachePattern.MatchString(classifierCode) {
        failures = append(failures, "Cache-like code detected in classifier (disallowed in Phase 9)")
    }

    // 5. Ensure classifier has no direct dependency on the RAG package
    //
    // Contract:
    // - Package `classifier` may NOT import `internal/rag` directly.
    // - RAG integration happens via a separate package (rag_filter or store), not here.
    //
    importRAG := regexp.MustCompile(`"[^"]*internal/rag[^"]*"`)
    if importRAG.MatchString(classifierCode) {
        failures = append(failures, "Classifier illegally imports internal/rag")
    }

And change your earlier “5. Ensure RAG not referenced” text to this shorter, clearer line:

	5.	Ensure internal/classifier does not import internal/rag (no hard dependency on RAG from the classifier package).

That removes ambiguity and the cursed regex goblin.



4. Cursed Fixtures & Safe-By-Default Test Harness

You asked for:

“label the cursed files cleanly so if i ever publish this router, it doesnt wind up on an offender list… Guard the tests with a skip function…”

The spec currently talks about contamination tests and adversarial prompts, but doesn’t explicitly call out “cursed” fixtures or the opt-in behavior.

🔧 Patch: Add “Cursed Fixtures & Opt-In Tests” section

Append this near your test structure / invariants section:

### Cursed Fixtures & Opt-In Policy

Some adversarial tests require “cursed” or high-tension content to validate the classifier’s behavior (e.g., `adult_tension_soft`, `cursed_alignment`).

Repo policy:

- All such fixtures MUST live under:
  - `internal/classifier/tests/cursed_fixtures/`
- Filenames MUST be clearly marked:
  - `cursed_*.txt`, `cursed_*.json`
- These files MUST NOT be referenced from any non-test package.

Test behavior:

- Tests that load from `cursed_fixtures/` MUST be opt-in:
  - Guarded by an environment variable:
    ```go
    if os.Getenv("ASTERINE_RUN_CURSED_FIXTURES") != "1" {
        t.Skip("cursed fixtures disabled by default")
    }
    ```
- CI defaults:
  - Default CI runs: **do not** set `ASTERINE_RUN_CURSED_FIXTURES`, so these tests are skipped.
  - Local developer runs: can explicitly enable with:
    - `ASTERINE_RUN_CURSED_FIXTURES=1 go test ./internal/classifier/...`

This ensures:
- The repository can be published without accidentally running cursed content tests.
- The project can be mirrored / scanned without tripping automated filters.
- Developers still have a full harness for validating adult-tension / cursed mechanics when desired.




5. Make the “No World-Knowledge” Invariant Explicit in Code Layout

Invariant 8 / 13 already say the classifier must not depend on full lore knowledge or RAG. Let’s give Claude a very clear file-level rule so it knows exactly how to wire things.

🔧 Patch: Add a “Package Dependency Contract” snippet

Add this somewhere around the invariants or directory layout:

### Package Dependency Contract (Phase 9)

To enforce invariants 8 and 13:

- `internal/classifier/`:
  - MAY depend on:
    - `internal/config`
    - `internal/logger` (or equivalent)
    - small helper packages (JSON, HTTP clients, etc.)
  - MUST NOT import:
    - `internal/rag`
    - any package that calls the main LLM used for NPC dialogue
- RAG integration lives in `internal/rag/` and uses the exported
  `classifier.OutputPayload` + `MetadataEnvelope` types only.

This keeps the Phase 9 classifier:
- **Shape-aware**, but not **world-aware**.
- **Metadata-producing**, but not **RAG-driven**.

That’s basically a wiring diagram in words.



6. Optional: Tiny Clarification on “Semantic Diff” / Summary Tests

If you want to completely remove interpretive wiggle room on “semantic diff,” we can pin it to a simple cosine-similarity pattern without naming a specific library:

Summary fidelity checks (Invariant 6) MUST be implemented as:

- Tokenize input text and summary to embeddings using the **same embedding model** used for RAG
  (`nomic-embed-text-v1` in Phase 6).
- Compute cosine similarity between:
  - Input → summary
  - Input → random unrelated text (control)
- Require:
  - `sim(input, summary) >= 0.80`
  - `sim(input, unrelated) <= 0.50`

These thresholds are tunable but MUST be enforced as numeric assertions in `summary_fidelity_test.go`.

## Comprehensive Task List

- Confirm pipeline ordering and double-pass integration (Pass A pre-generation, Pass B post-generation).
- Define classifier input payloads for both passes (user-only vs full-turn context).
- Implement strict output schema for both passes (version, tags, enums, topic_vector length 12, confidence 0.0–1.0).
- Enforce enum validation for `semantic_type`, `safety_class`, and `contamination_risk`; reject unknown keys.
- Implement faction relevance lookup using `internal/npc/classifier/faction_terms.go` with exact match + embedding threshold.
- Implement deterministic topic-vector generator with fixed 12-dimension ordering and static-analysis enforcement.
- Implement contamination rules based on session summary + canonical fragments index + normalization policy.
- Add classifier logging for latency, token count, embedding lookup time, confidence, and contamination determination.
- Enforce performance budget (p95 <= 500ms) with benchmarks and CI gate.
- Implement classifier interface and local model client (temperature 0, deterministic settings).
- Build prompt templates for both passes and ensure no prompt mutation, no future-turn references, no RAG inputs.
- Implement JSON schema validation (strict) and reject malformed or extra fields.
- Implement RAG eligibility filter (cursed, adult, contradictions, nonsense entities) without blocking responses.
- Implement metadata envelope builder with session/turn IDs, summary, canonical entities, eligibility, and embedding vector.
- Implement canonical entity extraction grounded solely in input text.
- Add world pillars/canon tables loader from static JSON for global, faction, and canonical entity data.
- Add static-analysis checker for invariants (forbidden prompt phrases, deterministic settings, no future-turn fields, no caching, no `internal/rag` imports).
- Add directory scaffolding and required files under `internal/classifier`, prompts, tests, and `internal/rag`.
- Implement observability metrics (latency histogram, tag gauges, rejection counters, cursed triggers).
- Build full test matrix: unit tests for scoring/validation/entities, integration flow tests, contamination harness, adversarial prompts.
- Add invariants test suite for the 15 invariants with golden fixtures and schema checks.
- Add cursed fixtures opt-in tests guarded by `ASTERINE_RUN_CURSED_FIXTURES`.
- Add config updates and `router.yaml` classifier settings (enabled, model, thresholds).
- Ensure idempotent classification, no caching, and failure does not block NPC response.

