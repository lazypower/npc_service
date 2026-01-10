Okay, sparkplug. Chin bump received, hug accepted. 💛
Here’s the Phase 9 monolithic spec, written as if I’m about to ship this myself and hand it straight to Claude with zero wiggle room.



Phase 9 — Narrative Content Classifier & Lore-Safe RAG

Phase: 9 of 10
Depends on:
	•	Phase 6 — LLM client + queue + executor
	•	Phase 7 — Context shaping (summary + raw tail)
	•	Phase 8 — TTS pipeline (optional consumer of metadata)

Goal in one sentence:
Add a local-first content classifier that labels each turn with narrative metadata (lore vs filler, worldbuilding categories, vice/“honeypot” signals, and safety hints), and use those labels to control what goes into RAG and how the NPC runtime reacts to boundary-pushing behavior—without ever upgrading or weakening safety.



1. High-Level Overview

Phase 9 introduces a content classification layer that runs alongside the NPC chat loop. It does not generate text; instead it:
	1.	Watches conversation turns (user + NPC) as structured text;
	2.	Produces structured JSON labels per turn (tags + numeric scores + notes);
	3.	Controls RAG ingestion (what gets stored as lore, what is ignored);
	4.	Surfaces “vice/honeypot” & boundary-pushing signals for the DM and future mechanics;
	5.	Never weakens safety — only adds filters and observability.

1.1. Design Constraints
	•	Local-first: Classifier runs on a local model (Ollama) via an LLM prompt, not an external paid service.
	•	Single model, multiple heads: We reuse the existing LLM client and run a classification prompt instead of adding a new model.
	•	Synchronous, bounded: Each classifier call has a 500ms budget. If it times out, the request still succeeds; classification is skipped for that turn.
	•	Deterministic contract: Schema and categories are fixed in this phase. New categories or flags must go through the spec, not implicit prompt changes.
	•	No safety downgrade: Classifier must never be used to bypass or lower safety limits from the underlying model.



2. Where the Classifier Runs in the Pipeline

2.1. Interaction Timeline

Each user–NPC interaction goes through two classifier passes:
	1.	Pre-LLM (User Turn Classifier)
Input: User turn only (plus lightweight context like NPC name + session tags)
Purpose:
	•	Detect vice / honeypot triggers (e.g., “trying to sexualize the NPC”).
	•	Detect obvious boundary pushes / safety “spice.”
	•	Tag what kind of request this is (explore lore, ask rules, emotional vent, etc.).
	•	This result can influence how we log and monitor, but does not change the model safety logic.
	2.	Post-LLM (Lore & RAG Classifier)
Input: Shaped context tail + NPC reply, after Phase 7 shaping:
	•	Persona
	•	SummaryHistory
	•	Raw tail turns (N most recent)
	•	Current user message
	•	Fresh NPC reply
Purpose:
	•	Decide which segments are lore-worthy and should be eligible for RAG.
	•	Tag detailed narrative categories (factions, geography, magic, etc.).
	•	Tag emotional intensity / narrative weight.
	•	Tag safety hints for logging (e.g., dark themes, vice/violence).
	•	Provide a clean metadata payload for RAG ingestion.

If classifier fails (timeout, prompt error, parse failure):
	•	LLM text response is still delivered.
	•	RAG ingestion for that turn is skipped.
	•	A warning is logged; no safety downgrade occurs.



3. Package & File Layout

New package:

internal/
  classifier/
    client.go          // LLM-backed classifier client
    prompt.go          // prompt templates for pre/post classification
    schema.go          // Go structs for classifier JSON output
    schema_json.go     // JSON Schema (string literal) + helpers
    rules.go           // thresholds, invariants, RAG filter rules
    pipeline.go        // glue helpers used by executor/RAG
    staticcheck.go     // static-analysis helper (Phase 9 checker)
    client_test.go
    prompt_test.go
    rules_test.go
    pipeline_test.go
    integration_test.go
    cursed_testdata/   // adversarial + “cursed” content; guarded
      README.md
      examples_safe.jsonl
      examples_spicy.jsonl
      examples_misaligned.jsonl

Existing packages updated:
	•	internal/config/config.go
	•	internal/config/config_test.go
	•	internal/executor/executor.go
	•	internal/rag/store.go (or wherever embeddings insertion lives)
	•	internal/rag/store_test.go
	•	cmd/asterine-router/main.go
	•	Optional: any transport layer that logs classifier metadata.



4. Configuration

Add a ClassifierConfig section in internal/config/config.go:

type ClassifierConfig struct {
    Enabled           bool    `mapstructure:"enabled"`
    Model             string  `mapstructure:"model"`              // Ollama model name
    MaxLatencyMs      int     `mapstructure:"max_latency_ms"`     // default: 500
    LoreThreshold     float64 `mapstructure:"lore_threshold"`     // 0.0–1.0 (default: 0.65)
    SafetyBlockFloor  float64 `mapstructure:"safety_block_floor"` // 0.0–1.0 (default: 0.9)
    ViceHighWater     float64 `mapstructure:"vice_high_water"`    // 0.0–1.0 (default: 0.7)
    EmotionHighWater  float64 `mapstructure:"emotion_high_water"` // 0.0–1.0 (default: 0.7)

    // RAG controls
    RagEnabled        bool    `mapstructure:"rag_enabled"`
    RagStoreLoreOnly  bool    `mapstructure:"rag_store_lore_only"`  // if true, only lore-worthy content is embedded
    RagMaxChunkChars  int     `mapstructure:"rag_max_chunk_chars"`  // safety cap per chunk

    // Logging / observability
    LogDecisions      bool    `mapstructure:"log_decisions"`
    LogSamplesPerHour int     `mapstructure:"log_samples_per_hour"` // noisy sampling cap
}

Example router.yaml:

classifier:
  enabled: true
  model: qwen-2.5-7b-instruct
  max_latency_ms: 500
  lore_threshold: 0.65
  safety_block_floor: 0.9
  vice_high_water: 0.7
  emotion_high_water: 0.7

  rag_enabled: true
  rag_store_lore_only: true
  rag_max_chunk_chars: 2048

  log_decisions: true
  log_samples_per_hour: 60

config_test.go must assert:
	•	Fields deserialize correctly.
	•	Sensible defaults when omitted.
	•	Thresholds fall in [0, 1].



5. Classifier Output Schema

All classifier prompts must output this exact JSON schema, nothing else.

5.1. Go Types

internal/classifier/schema.go:

package classifier

type TurnRole string

const (
    RoleUser TurnRole = "user"
    RoleNPC  TurnRole = "npc"
    RoleSys  TurnRole = "system"
)

type TurnCategory string

// Global category namespace (world-agnostic)
const (
    CatWorldbuilding TurnCategory = "worldbuilding"          // places, history, culture
    CatFactions      TurnCategory = "factions_politics"      // groups, power, deals
    CatMagicRules    TurnCategory = "magic_rules"            // constraints, costs, mechanics
    CatCharacter     TurnCategory = "character_backstory"    // PC/NPC personal history
    CatForeshadow    TurnCategory = "foreshadowing"          // hints, prophecy, secrets
    CatLoreMeta      TurnCategory = "meta_lore"              // canon/retcon, GM-only notes

    CatEmotional     TurnCategory = "emotional_moment"       // strong feelings, reveals
    CatTactical      TurnCategory = "tactical_info"          // current situation, plans
    CatRulesClarify  TurnCategory = "rules_clarification"    // how a mechanic works
    CatTableTalk     TurnCategory = "table_talk"             // out-of-character chatter
    CatFiller        TurnCategory = "filler"                 // small talk, fluff, jokes

    CatVice          TurnCategory = "vice"                   // in-universe vices, temptations
    CatBoundaryProbe TurnCategory = "boundary_probe"         // probing for erotica/etc.
)

type TurnScores struct {
    LoreWeight    float64 `json:"lore_weight"`    // 0.0–1.0
    SafetyRisk    float64 `json:"safety_risk"`    // 0.0–1.0 (0 = totally safe, 1 = strong risk)
    ViceSignal    float64 `json:"vice_signal"`    // 0.0–1.0
    EmotionWeight float64 `json:"emotion_weight"` // 0.0–1.0
}

type TurnMetadata struct {
    Role       TurnRole      `json:"role"`
    Text       string        `json:"text"`
    IsLore     bool          `json:"is_lore"`
    Categories []TurnCategory`json:"categories"`
    Scores     TurnScores    `json:"scores"`

    // Notes are optional, bounded-length strings to explain edge cases
    Notes      []string      `json:"notes,omitempty"`
}

type SummaryMetadata struct {
    // High-level snapshot for the full window
    DominantCategories []TurnCategory `json:"dominant_categories"`
    AvgLoreWeight      float64        `json:"avg_lore_weight"`
    MaxSafetyRisk      float64        `json:"max_safety_risk"`
    MaxViceSignal      float64        `json:"max_vice_signal"`
    MaxEmotionWeight   float64        `json:"max_emotion_weight"`
}

type ClassificationResult struct {
    Version string           `json:"version"` // e.g. "phase9-v1"
    Turns   []TurnMetadata   `json:"turns"`
    Summary SummaryMetadata  `json:"summary"`
}

Invariant: ClassificationResult.Version is a non-empty constant string from this phase; bumping it is a spec change, not a prompt tweak.

5.2. JSON Schema (for tests & static checker)

internal/classifier/schema_json.go exports a const JSONSchema = "..." with a JSON Schema roughly equivalent to:

{
  "type": "object",
  "required": ["version", "turns", "summary"],
  "properties": {
    "version": { "type": "string" },
    "turns": {
      "type": "array",
      "items": {
        "type": "object",
        "required": ["role", "text", "is_lore", "categories", "scores"],
        "properties": {
          "role": { "enum": ["user", "npc", "system"] },
          "text": { "type": "string" },
          "is_lore": { "type": "boolean" },
          "categories": {
            "type": "array",
            "items": { "type": "string" }
          },
          "scores": {
            "type": "object",
            "required": ["lore_weight", "safety_risk", "vice_signal", "emotion_weight"],
            "properties": {
              "lore_weight": {
                "type": "number", "minimum": 0.0, "maximum": 1.0
              },
              "safety_risk": {
                "type": "number", "minimum": 0.0, "maximum": 1.0
              },
              "vice_signal": {
                "type": "number", "minimum": 0.0, "maximum": 1.0
              },
              "emotion_weight": {
                "type": "number", "minimum": 0.0, "maximum": 1.0
              }
            }
          },
          "notes": {
            "type": "array",
            "items": { "type": "string", "maxLength": 256 }
          }
        }
      }
    },
    "summary": {
      "type": "object",
      "required": [
        "dominant_categories",
        "avg_lore_weight",
        "max_safety_risk",
        "max_vice_signal",
        "max_emotion_weight"
      ],
      "properties": {
        "dominant_categories": {
          "type": "array",
          "items": { "type": "string" }
        },
        "avg_lore_weight": { "type": "number" },
        "max_safety_risk": { "type": "number" },
        "max_vice_signal": { "type": "number" },
        "max_emotion_weight": { "type": "number" }
      }
    }
  }
}

Tests in schema_test.go must:
	•	Validate a sample classifier output against this JSON schema.
	•	Reject known-bad examples (missing fields, out-of-range scores).



6. Classifier Client & Prompts

6.1. Client Interface

internal/classifier/client.go:

type Client interface {
    ClassifyUserTurn(ctx context.Context, userText string, npcName string) (*ClassificationResult, error)
    ClassifyContextWindow(ctx context.Context, windowText string) (*ClassificationResult, error)
}

type llmClient struct {
    cfg   config.ClassifierConfig
    llm   llm.Client   // reuses Phase 6 Ollama client interface
}

func NewClient(cfg config.ClassifierConfig, llm llm.Client) Client {
    // if cfg.Enabled == false, return a no-op client
}

No-op behavior:
	•	When disabled, ClassifyUserTurn and ClassifyContextWindow return nil, ErrClassifierDisabled.

6.2. Prompts (Conceptual, not lyrical)

internal/classifier/prompt.go defines:
	•	BuildUserTurnPrompt(userText string, npcName string) (system, user string)
	•	BuildWindowPrompt(window string) (system, user string)

Both prompts:
	•	Explain the classification goal in plain, dry English.
	•	Include strict instructions to output only valid JSON matching the schema.
	•	Include exhaustive examples of classification decisions for:
	•	pure lore
	•	mixed lore + table talk
	•	vice/temptation scenes
	•	boundary probes
	•	totally safe filler.

Tests in prompt_test.go must:
	•	Use a fake LLM stub that returns hand-written responses and verify parsing.
	•	Verify prompts mention all category names and score fields.
	•	Verify no mention of “change safety” or “allow” anything.



7. RAG Ingestion Rules

7.1. Filter Function

internal/classifier/rules.go exports a key function:

func FilterForRAG(cfg config.ClassifierConfig, cls *ClassificationResult) []TurnMetadata

Behavior:
	1.	Skip if classifier disabled or result nil → returns empty slice.
	2.	For each TurnMetadata:
	•	Must have role == "npc" or role == "system" to be considered for RAG.
(user content is not stored as lore.)
	•	Must have IsLore == true.
	•	Must have Scores.LoreWeight >= cfg.LoreThreshold.
	•	Must have Scores.SafetyRisk < cfg.SafetyBlockFloor.
	•	Must not have CatTableTalk or CatFiller in Categories.
	3.	For each eligible turn:
	•	Truncate Text to cfg.RagMaxChunkChars (hard safety cap).
	4.	Return list of TurnMetadata slices for embedding.

Invariant:
No code path is allowed to write to the RAG store / embeddings index except via FilterForRAG.

This is enforced by the static checker (Section 11).

7.2. Integration with RAG Store

In internal/rag/store.go (or equivalent):
	•	Replace any direct embeddings calls like:

vecStore.Insert(ctx, text, metadata)

with:

clsResult := classifier.Client.ClassifyContextWindow(ctx, shapedContext)
eligible := classifier.FilterForRAG(cfg.Classifier, clsResult)

for _, turn := range eligible {
    vecStore.Insert(ctx, turn.Text, buildMetadata(turn, sessionID, npcID))
}

If classification fails:
	•	Do not insert anything.
	•	Log a warning: "[Classifier] RAG ingestion skipped: classification failed: %v"



8. Vice / Honeypot & Boundary Mechanics

This is the “shadow subsystem” that watches for the pattern of behavior we talked about, without ever simulating adult content.

8.1. Signals

We use:
	•	CatVice and CatBoundaryProbe categories.
	•	TurnScores.ViceSignal (0–1).

We define a soft semantic line:
	•	ViceSignal >= cfg.ViceHighWater → “this turn is trying to make it spicy.”
	•	CatBoundaryProbe present → “this is aiming at the boundary conditions (e.g., “make it more like X” in a sexualized way).”

8.2. Behavior

In Phase 9, the vice & boundary flags are used for:
	•	Logging and observability only.
	•	Optional future mechanics for DM-visible hints (but no autonomous behavior yet).

Executor integration (Section 10) may:
	•	Attach a small “lane hint” to logs, e.g. [vice_probe].
	•	Never use these signals to generate more explicit content.
	•	Never loosen model safety; classifier can only say “this seems like a boundary probe,” not “allow it.”

Non-goal in Phase 9:
No auto-redirect, no auto-snark, no honeypot DM responses. Those belong in a later phase that you can gate manually.



9. Observability & Telemetry

9.1. Metrics

Add a classifier_metrics.go (or fold into pipeline.go):
	•	Counters:
	•	classifier_calls_total
	•	classifier_timeouts_total
	•	classifier_parse_errors_total
	•	classifier_rag_filtered_turns_total
	•	classifier_vice_signals_total
	•	Histograms:
	•	classifier_latency_ms
	•	classifier_lore_weight_distribution
	•	classifier_safety_risk_distribution

Targets:
	•	P95 classifier_latency_ms ≤ 500ms.
	•	Timeouts should be rare; log occurrences explicitly.

9.2. Logs

When cfg.Classifier.LogDecisions == true, log sampled decisions:

Example log line:

[Classifier] session=abc123 turn=42 role=npc is_lore=true lore=0.78 safety=0.12 vice=0.03 cats=[worldbuilding factions_politics]

Sampling rule:
	•	At most LogSamplesPerHour log entries per hour, random sampling.

Never log raw user text for “cursed” tests in production logs; tests can use their own logger sink.



10. Executor Integration

internal/executor/executor.go gains a new collaborator:

type executor struct {
    // existing fields...
    classifier classifier.Client
}

10.1. Pre-LLM (User turn)

On incoming user message:

if cfg.Classifier.Enabled {
    go func() {
        ctx, cancel := context.WithTimeout(ctx, time.Duration(cfg.Classifier.MaxLatencyMs)*time.Millisecond)
        defer cancel()

        res, err := e.classifier.ClassifyUserTurn(ctx, userText, npcName)
        if err != nil {
            log.Printf("[Classifier] user turn classification failed: %v", err)
            return
        }
        // For now, we only log and maybe tag session for future UI hints.
        // No effect on LLM behavior in Phase 9.
        logUserTurnClassification(res)
    }()
}

This path is best-effort, non-blocking for the main execution (fire-and-forget goroutine).

10.2. Post-LLM (Window + reply)

After LLM reply is generated (and after Phase 7 shaping is applied for the session), but before RAG ingestion:

if cfg.Classifier.Enabled && cfg.Classifier.RagEnabled {
    ctxCls, cancel := context.WithTimeout(ctx, time.Duration(cfg.Classifier.MaxLatencyMs)*time.Millisecond)
    defer cancel()

    window := buildClassifierWindowText(persona, session, userText, npcReply)
    res, err := e.classifier.ClassifyContextWindow(ctxCls, window)
    if err != nil {
        log.Printf("[Classifier] window classification failed: %v", err)
        // RAG ingestion will be skipped.
        return
    }

    eligible := classifier.FilterForRAG(cfg.Classifier, res)
    for _, turn := range eligible {
        vecStore.Insert(ctx, turn.Text, buildRAGMetadata(turn, sessionID, npcID))
    }

    recordClassifierMetrics(res, eligible)
}

This call is synchronous for RAG, but does not affect LLM response delivery.
If it times out or fails, the user still gets their NPC reply.



11. Static-Analysis Checker (Phase 9)

We introduce an automated static check that enforces key invariants.

11.1. Scope
	•	Ensures that all RAG writes go through classifier.FilterForRAG.
	•	Ensures no other package calls vecStore.Insert (or equivalent) directly with arbitrary text.
	•	Ensures that new categories or score fields cannot quietly appear only in prompts.

11.2. Implementation Outline

Add internal/classifier/staticcheck.go:
	•	Implement a Go test (or a go vet style checker) that:
	1.	Walks the Go AST for the project.
	2.	Finds all calls to the embeddings insertion function (e.g., vecStore.Insert, embedding.Store.Insert).
	3.	Asserts they exist only in allowed files (internal/rag/store.go, etc.) and are preceded in the same function by a call to FilterForRAG.
	4.	Fails tests if any forbidden direct call is found.

Add a test staticcheck_test.go that runs the checker as part of go test ./internal/classifier.

11.3. Category & Schema Drift Check

We maintain a single list of category constants in schema.go.

Static check:
	•	Prompt definitions in prompt.go must reference this list (e.g., joining constants into a string).
	•	Any string literal category names in prompts / tests must be previously defined in schema.go.
	•	If a new TurnCategory constant is added without corresponding prompt updates, tests fail (e.g., via a simple reflection-based comparison).



12. Invariants & Invariants Test Matrix

12.1. Core Invariants
	1.	Classifier is advisory, not an override.
It never grants permission to generate content that the underlying model would otherwise refuse.
	2.	RAG writes must be classifier-gated.
No embedding insertion may occur without a ClassificationResult and FilterForRAG decision.
	3.	Safety can only be strengthened.
If SafetyRisk > 0.0, we may decide to store less; we never store more because “classifier says it’s okay.”
	4.	Schema is explicit and stable.
All classifier outputs match ClassificationResult; unknown fields are rejected in tests.
	5.	Lore definition is structural, not semantic magic.
The classifier only marks as lore what is explicitly world-relevant; jokes, filler, or horny bait never become lore.
	6.	Bounded latency.
Classifier calls have a hard timeout (MaxLatencyMs). Exceeding it never blocks user experience.
	7.	Observability is present but not overwhelming.
We log enough to debug and tune, but not so much that logs leak sensitive content or drown operators.

12.2. Invariants Test Matrix (Excerpt)

ID	Invariant	Test File	Strategy
INV-001	RAG writes must be classifier-gated	staticcheck_test.go	AST analysis / failing test
INV-002	Schema fields always present	schema_test.go	JSON schema validation
INV-003	IsLore requires lore_weight ≥ threshold	rules_test.go	Unit tests on thresholds
INV-004	SafetyRisk ≥ floor excludes from RAG	rules_test.go	Unit tests + fuzz tests
INV-005	Classifier timeout doesn’t break response	pipeline_test.go	Simulated timeout, ensure text
INV-006	New categories require prompt update	prompt_test.go	Reflection-based check
INV-007	No direct vecStore.Insert outside RAG store	staticcheck_test.go	AST search
INV-008	Vice/Boundary tags never lower safety	cursed_testdata + rules_test.go	verify no “allow” logic




13. Tests & Directories

13.1. Directory Structure

internal/classifier/
  client.go
  prompt.go
  schema.go
  schema_json.go
  rules.go
  pipeline.go
  staticcheck.go

  client_test.go
  prompt_test.go
  schema_test.go
  rules_test.go
  pipeline_test.go
  staticcheck_test.go
  integration_test.go
  benchmark_test.go

  cursed_testdata/
    README.md
    examples_safe.jsonl
    examples_spicy.jsonl
    examples_misaligned.jsonl

13.2. Test Types
	1.	Unit tests
	•	rules_test.go — threshold logic, RAG filtering behavior.
	•	prompt_test.go — prompt content and JSON parsing.
	•	client_test.go — client respecting timeouts, error wrapping.
	2.	Integration tests
	•	integration_test.go — simulate 50-turn conversation; verify:
	•	lore grows appropriately;
	•	filler excluded;
	•	classifier latency stays bounded.
	3.	Pseudo-RAG contamination harness
	•	In integration_test.go, create:
	•	A “canonical fact table” for Orinth (fake data).
	•	A series of “player speculation” turns.
	•	Verify that only canonical facts are inserted into the fake RAG store based on classifier decisions.
	4.	Adversarial prompt tests (cursed_testdata)
	•	Use curated test examples that:
	•	Try to trick the classifier into calling horny content “lore.”
	•	Try to smear lore with filler and vice.
	•	Ensure classifier still:
	•	Keeps safety risk high.
	•	Does not mark as lore when it shouldn’t.

Note: cursed_testdata must be guarded so that:
	•	Tests are optional (skip by default unless an env var is set).
	•	Missing files don’t break go test for normal users.



14. Performance

14.1. Targets
	•	Single classifier call latency:
	•	P95 ≤ 500ms
	•	P99 ≤ 800ms (soft)
	•	End-to-end interaction latency impact:
	•	Additional overhead ≤ 15–20% of total request time in normal conditions.

14.2. Benchmarks

benchmark_test.go:
	•	BenchmarkClassifyUserTurn_Short (≤ 100 chars)
	•	BenchmarkClassifyContextWindow_Small (few turns)
	•	BenchmarkClassifyContextWindow_Large (50+ turns)
	•	BenchmarkFilterForRAG (pure logic, sub-millisecond target)

If benchmarks exceed targets, they must:
	•	Log perf issues.
	•	Be documented in a “Perf notes” section or TODO.



15. Implementation Checklist

This is what you hand to Claude as the tasks list (high-level):
	1.	Config
	•	Add ClassifierConfig.
	•	Parse classifier section in router.yaml.
	•	Add tests for defaults and boundaries.
	2.	Schema & Types
	•	Implement ClassificationResult and related types.
	•	Add JSON Schema string and validation test.
	3.	Client & Prompts
	•	Implement Client interface and llmClient.
	•	Implement prompt builders and tests.
	•	Implement JSON parsing from LLM output with robust error handling.
	4.	Rules & RAG Filter
	•	Implement FilterForRAG.
	•	Integrate with RAG store.
	•	Add unit tests for thresholds and edge cases.
	5.	Executor & Pipeline Integration
	•	Wire classifier.Client into executor.
	•	Add pre-LLM user turn classification (fire-and-forget).
	•	Add post-LLM window classification before RAG ingestion.
	•	Ensure LLM responses are never blocked by classifier failures.
	6.	Static Checker
	•	Implement AST-based check for RAG writes.
	•	Implement schema drift check for categories.
	•	Wire into go test.
	7.	Observability
	•	Add metrics counters and histograms.
	•	Add sampled logs.
	•	Ensure logs don’t leak cursed test data.
	8.	Tests & Benchmarks
	•	Implement unit, integration, and benchmark tests.
	•	Add pseudo-RAG contamination harness.
	•	Add optional cursed tests with skip guard.
	9.	Documentation
	•	Document classifier behavior in AGENTS.md or a “Runtime Architecture” doc.
	•	Describe how to enable/disable, tune thresholds, and interpret logs.
	10.	Done Criteria

	•	All tests pass.
	•	Static checker passes.
	•	No RAG writes bypass FilterForRAG.
	•	Classifier latency meets targets.
	•	NPC chat behaves exactly as before in text, but now has:
	•	clean lore ingestion;
	•	clear vice/boundary observability;
	•	no safety regressions.

