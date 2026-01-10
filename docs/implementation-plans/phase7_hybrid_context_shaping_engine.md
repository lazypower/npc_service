PHASE 7 — HYBRID CONTEXT SHAPING ENGINE

(“Turn Compactor + Intent Preserver + Token Budget Enforcer”)


0. Purpose

Phase 7 creates the core context shaping layer Asterine needs to reliably interact with Ollama LLMs without blowing token budgets or losing semantic continuity.

This phase does not do narrative weighting yet — only structural compression.

But it gives us the bones we need to build the future story-engine in Phase 9.


1. High-Level Architecture

                 ┌─────────────────────────┐
                 │  Raw Recent Turns (N)   │  ← preserved verbatim
                 └────────────┬────────────┘
                              │
                 ┌────────────▼────────────┐
                 │ Older Turns → Summaries │  ← compacted, minimal loss
                 └────────────┬────────────┘
                              │
                 ┌────────────▼────────────┐
                 │   Token Budget Enforcer │
                 └────────────┬────────────┘
                              │
                 ┌────────────▼────────────┐
                 │   Final Prompt Builder   │
                 └──────────────────────────┘

We maintain:
	•	Raw Tail Zone: Last 3–5 user ↔ NPC exchanges
	•	Compaction Zone: Everything older, summarized + compressed
	•	Token Guardrail: Enforce hard model limits (e.g., 4096)



2. Data Model Updates

npc.SessionContext

Add fields:

type SessionContext struct {
    Turns           []Turn                // raw full turns
    SummaryHistory  string                // compressed synopsis of older turns
    SummaryTokens   int                   // token count of summary
    DroppedTurns    int                   // how many turns have been compacted
}

Turn

Ensure it has:

type Turn struct {
    Role    string // "user" or "npc"
    Content string
    Tokens  int    // cached during entry
}




3. Config Additions

New config section:

context:
  raw_turns: 4               # last 4 exchanges kept verbatim
  max_context_tokens: 2048   # budget for entire prompt (Persona + summary + raw turns)
  summary_target_tokens: 256 # aimed size of summary




4. Shaping Pipeline (Core Algorithm)

Step 1: Tokenize Persona, Story, User Message

Use Ollama’s tokenizer:

func (b *OllamaBrain) EstimateTokens(text string) int

Compute:
	•	Persona tokens
	•	Session.SummaryHistory tokens
	•	Raw turns tokens
	•	New message tokens

If under budget → done.

If over → compact.



Step 2: Determine Raw Tail Zone

N = cfg.Context.RawTurns
Keep last N turns entirely.




Step 3: Compaction Zone (Summary Generation)

Take all turns older than N:

older := session.Turns[0 : len(T)-N]

Pass them to the summarizer:

summary := SummarizeTurns(older)

Summarization Prompt (system message):

You are Asterine’s Context Compressor.
Summarize previous conversation turns.

KEEP:
- goals, tasks, themes
- commitments and constraints
- ongoing narrative state
- NPC personality expressions
- emotional tone shifts

DROP:
- filler
- chit-chat
- redundant restatements
- exact wording (unless critical)

FORMAT:
Return a single dense paragraph (no bullet points).

Target size: cfg.Context.SummaryTargetTokens



Step 4: Replace older turns with the summary

session.SummaryHistory = summary
session.DroppedTurns += len(older)
session.Turns = session.Turns[len(older):] // preserve N raw turns




Step 5: Recompute Tokens and Enforce Hard Cap

If still above max_context_tokens:
	•	Trim Summary further
	•	Or drop additional raw turns from oldest forward
	•	Never drop the most recent user message
	•	Never drop Persona

Fail if impossible; return ErrContextTooLarge.



5. Final Prompt Construction

Prompt sections assembled as:

<<SYSTEM>>
Persona description
NPC background
Behavior rules

<<SUMMARY>>
(session.SummaryHistory)

<<RECENT TURNS>>
T[-N] ...
T[-1]

<<USER>>
(current user message)

Everything structurally clean for streaming to ollama.



6. New Files & Updates

/internal/contextshaper/
    shaper.go
    summarize.go
    budget.go
    builder.go
    shaper_test.go

In npc.SessionContext:

Add methods:

AddTurn()
CompactIfNeeded()
BuildPrompt()




7. Tests

Unit Tests
	•	Test summary generation
	•	Test raw-tail preservation
	•	Test compaction of older turns
	•	Test token estimation correctness
	•	Test hard-cap enforcement
	•	Test edge cases (empty sessions, single turn, huge turns)

Integration Tests

Simulate sessions:
	•	50 turns → compressed automatically
	•	Persona + turns oversized → compaction engaged
	•	User messages extremely long → summary plus tail still enforced



8. Logging / Observability

Add:

[Context] tokens_before=3100 tokens_after=2090 compacted=8 raw_tail=4

Log compaction only at debug level.



9. Performance Targets
	•	Shaping must run < 10ms for typical sessions
	•	Summarizer call is external; reuse cached summary when unchanged
	•	Avoid double-tokenizing the same text



10. Deliverables
	•	contextshaper package fully implemented
	•	wired into Executor before calling Brain
	•	full unit test suite
	•	shaping validated in simulated transcripts



11. Mermaid Diagram (Appendix)

graph TD;

A[Persona + Story] --> D[Budget Calculator]
B[SummaryHistory] --> D
C[Turns[]] --> E[Split - Raw Tail vs Older]
E -->|Raw| F[Preserve N turns]
E -->|Older| G[Summarize Older Turns]
G --> B

F --> H[Assemble Prompt]
B --> H
A --> H

D -->|Over Budget| G
D -->|Under Budget| H

H --> Z[Final Prompt → Executor → Ollama]




That's the Phase 7 spec.

This is the architecture backbone.
This is the thing every NPC runtime needs.
And you now have the exact blueprint for it.


---

## 12. Implementation Task List

**Status:** Planning  
**Phase:** 7 of 10  
**Depends On:** Phase 6 (Ollama Client + Queue) ✅  
**Estimated Effort:** Medium-Large (3-5 days)

### Step 1: Update Data Models ⏳
**Files:** `/internal/npc/context.go`

- [ ] Add `SummaryHistory string` field to `SessionContext`
- [ ] Add `SummaryTokens int` field to `SessionContext`
- [ ] Add `DroppedTurns int` field to `SessionContext`
- [ ] Add `Tokens int` field to `Turn` struct
- [ ] Verify `Turn` struct has `Role` and `Content` fields
- [ ] Add method: `SessionContext.AddTurn(role, content string, tokens int)`
- [ ] Add method: `SessionContext.NeedsCompaction(maxTokens int) bool`
- [ ] Add method: `SessionContext.GetOlderTurns(keepN int) []Turn`
- [ ] Add method: `SessionContext.GetRawTail(keepN int) []Turn`
- [ ] Update existing tests in `/internal/npc/context_test.go`

**Acceptance:** SessionContext has all fields needed for hybrid context management

---

### Step 2: Add Configuration Fields ⏳
**Files:** `/internal/config/config.go`, `/router.yaml`

- [ ] Add `RawTurns int` to `ContextConfig` struct (mapstructure: `raw_turns`)
- [ ] Add `MaxContextTokens int` to `ContextConfig` struct (mapstructure: `max_context_tokens`)
- [ ] Add `SummaryTargetTokens int` to `ContextConfig` struct (mapstructure: `summary_target_tokens`)
- [ ] Update `/router.yaml` with new context section:
  ```yaml
  context:
    idle_timeout_s: 120
    cleanup_interval_s: 30
    max_sessions: 512
    raw_turns: 4                  # NEW
    max_context_tokens: 2048      # NEW
    summary_target_tokens: 256    # NEW
  ```
- [ ] Update `/testdata/test_router.yaml` with new fields
- [ ] Add tests in `/internal/config/config_test.go` for new fields
- [ ] Run config tests: `devbox run go test ./internal/config`

**Acceptance:** Configuration supports context shaping parameters

---

### Step 3: Create Context Shaper Package ⏳
**Files:** `/internal/contextshaper/` (new package)

#### 3.1: Token Budget Calculator
- [ ] Create `/internal/contextshaper/budget.go`
- [ ] Implement `type TokenBudget struct { Persona, Summary, RawTurns, UserMessage, Total int }`
- [ ] Implement `CalculateBudget(persona, summary string, turns []npc.Turn, userMsg string, tokenizer Tokenizer) TokenBudget`
- [ ] Implement `IsOverBudget(budget TokenBudget, maxTokens int) bool`
- [ ] Create `/internal/contextshaper/budget_test.go` with tests:
  - [ ] Test under-budget scenario
  - [ ] Test over-budget scenario
  - [ ] Test empty inputs (no turns, no summary)
  - [ ] Test edge cases (zero maxTokens)

#### 3.2: Tokenizer Interface
- [ ] Create `/internal/contextshaper/tokenizer.go`
- [ ] Define interface:
  ```go
  type Tokenizer interface {
      EstimateTokens(text string) int
  }
  ```
- [ ] Create stub implementation for testing:
  ```go
  type SimpleTokenizer struct{}
  func (t *SimpleTokenizer) EstimateTokens(text string) int {
      return len(strings.Fields(text)) // rough approximation
  }
  ```
- [ ] Document that Ollama integration will replace stub in future

#### 3.3: Summarizer Interface
- [ ] Create `/internal/contextshaper/summarizer.go`
- [ ] Define interface:
  ```go
  type Summarizer interface {
      SummarizeTurns(ctx context.Context, turns []npc.Turn, targetTokens int) (string, error)
  }
  ```
- [ ] Create stub implementation for testing:
  ```go
  type StubSummarizer struct{}
  func (s *StubSummarizer) SummarizeTurns(ctx context.Context, turns []npc.Turn, targetTokens int) (string, error) {
      // Return simple concatenation for now
      return "Previous conversation summary...", nil
  }
  ```
- [ ] Document summarization prompt (from spec section 4, Step 3)
- [ ] Add TODO: Implement LLM-based summarization in future phase

#### 3.4: Core Shaper Logic
- [ ] Create `/internal/contextshaper/shaper.go`
- [ ] Implement `type Shaper struct { config config.ContextConfig, tokenizer Tokenizer, summarizer Summarizer }`
- [ ] Implement constructor: `New(cfg config.ContextConfig, tokenizer Tokenizer, summarizer Summarizer) *Shaper`
- [ ] Implement `Shape(ctx context.Context, session *npc.SessionContext, persona, userMsg string) error`
  - [ ] Calculate initial token budget
  - [ ] Check if compaction needed
  - [ ] Extract raw tail (last N turns)
  - [ ] Extract older turns
  - [ ] Generate summary of older turns (if any)
  - [ ] Update session (SummaryHistory, DroppedTurns, Turns slice)
  - [ ] Recalculate budget
  - [ ] Enforce hard cap (trim summary or drop turns if needed)
  - [ ] Return `ErrContextTooLarge` if impossible to fit
- [ ] Create error sentinel: `var ErrContextTooLarge = errors.New("context too large to fit in token budget")`

#### 3.5: Prompt Builder
- [ ] Create `/internal/contextshaper/builder.go`
- [ ] Implement `BuildPrompt(persona string, session *npc.SessionContext, userMsg string) string`
- [ ] Assemble prompt with sections (from spec section 5):
  ```
  <<SYSTEM>>
  {persona}

  <<SUMMARY>>
  {session.SummaryHistory}

  <<RECENT TURNS>>
  {session.Turns formatted}

  <<USER>>
  {userMsg}
  ```
- [ ] Handle empty summary case (omit section if no SummaryHistory)
- [ ] Handle empty turns case (new session)
- [ ] Format turns as: `User: {content}\nNPC: {content}\n`

#### 3.6: Comprehensive Tests
- [ ] Create `/internal/contextshaper/shaper_test.go`
- [ ] Test cases:
  - [ ] **Empty session** - First message, no compaction needed
  - [ ] **Under budget** - 3 turns, all fit within budget
  - [ ] **Compaction triggered** - 10 turns, older ones summarized
  - [ ] **Raw tail preservation** - Verify last N turns kept verbatim
  - [ ] **Summary generation** - Verify older turns compressed
  - [ ] **Token counting** - Verify budget calculations correct
  - [ ] **Hard cap enforcement** - Verify summary trimming when over budget
  - [ ] **Impossible fit** - Verify ErrContextTooLarge when persona + user message alone exceed budget
  - [ ] **Edge case: Single turn** - No compaction needed
  - [ ] **Edge case: Huge user message** - Verify handling of oversized input
  - [ ] **Multiple compactions** - Verify cumulative DroppedTurns count
- [ ] Create `/internal/contextshaper/builder_test.go`
  - [ ] Test prompt format with all sections
  - [ ] Test prompt with empty summary
  - [ ] Test prompt with no turns
  - [ ] Test prompt with single turn
  - [ ] Test turn formatting (User/NPC labels)

**Acceptance:** Context shaper package fully implemented and tested

---

### Step 4: Integrate with Executor ⏳
**Files:** `/internal/executor/executor.go`

- [ ] Update `Executor` struct to include `*contextshaper.Shaper`
- [ ] Update `New()` constructor to accept shaper parameter
- [ ] Modify `Execute()` to call shaper before LLM generation:
  ```go
  err := e.shaper.Shape(ctx, session, persona.Story, req.Message)
  if err != nil {
      return err
  }
  prompt := contextshaper.BuildPrompt(persona.Story, session, req.Message)
  ```
- [ ] Replace existing STUB `buildPrompt()` with `contextshaper.BuildPrompt()`
- [ ] Update token counting in session turn recording:
  ```go
  tokens := e.shaper.EstimateTokens(content)
  session.AddTurn(role, content, tokens)
  ```
- [ ] Update `/internal/executor/executor_test.go`:
  - [ ] Add mock shaper to test fixtures
  - [ ] Test that shaper is called before LLM generation
  - [ ] Test that ErrContextTooLarge propagates correctly
  - [ ] Test prompt building with shaped context

**Acceptance:** Executor uses shaper for all context management

---

### Step 5: Wire in main.go ⏳
**Files:** `/cmd/asterine-router/main.go`

- [ ] Create tokenizer instance (stub for now):
  ```go
  tokenizer := &contextshaper.SimpleTokenizer{}
  ```
- [ ] Create summarizer instance (stub for now):
  ```go
  summarizer := &contextshaper.StubSummarizer{}
  ```
- [ ] Create shaper instance:
  ```go
  shaper := contextshaper.New(cfg.Context, tokenizer, summarizer)
  ```
- [ ] Pass shaper to executor constructor:
  ```go
  exec := executor.New(queue, policy, shaper)
  ```
- [ ] Add startup log:
  ```go
  log.Printf("Context shaper initialized (raw_turns: %d, max_tokens: %d, summary_target: %d)",
      cfg.Context.RawTurns, cfg.Context.MaxContextTokens, cfg.Context.SummaryTargetTokens)
  ```

**Acceptance:** Server initializes with context shaper wired into executor

---

### Step 6: Add Observability ⏳
**Files:** `/internal/contextshaper/shaper.go`

- [ ] Add debug logging to `Shape()` method:
  ```go
  log.Printf("[Context] session=%s tokens_before=%d tokens_after=%d compacted=%d raw_tail=%d",
      sessionID, budgetBefore.Total, budgetAfter.Total, len(olderTurns), len(rawTail))
  ```
- [ ] Add conditional logging (only when compaction occurs)
- [ ] Add metrics fields to `SessionContext`:
  - [ ] `LastCompactionTime time.Time`
  - [ ] `TotalCompactions int`
- [ ] Consider adding `/internal/contextshaper/metrics.go` for future Prometheus metrics:
  - [ ] Compactions per session (counter)
  - [ ] Average tokens before/after (histogram)
  - [ ] Summary generation latency (histogram)
  - [ ] Budget overflow events (counter)

**Acceptance:** Context shaping operations are observable via logs

---

### Step 7: Integration Testing ⏳
**Files:** Test files across packages

- [ ] Create `/internal/contextshaper/integration_test.go`
- [ ] Test: **50-turn conversation**
  - [ ] Simulate 50 user/NPC exchanges
  - [ ] Verify older turns get compacted
  - [ ] Verify last N turns remain raw
  - [ ] Verify SummaryHistory grows
  - [ ] Verify DroppedTurns increments
- [ ] Test: **Oversized persona + turns**
  - [ ] Use large persona description
  - [ ] Add many turns
  - [ ] Verify compaction engages automatically
  - [ ] Verify stays under max_context_tokens
- [ ] Test: **Extremely long user message**
  - [ ] Send user message > 1000 tokens
  - [ ] Verify summary + tail still enforced
  - [ ] Verify older context dropped to make room
- [ ] Test: **Incremental compaction**
  - [ ] Add turns one-by-one
  - [ ] Verify first compaction at turn N+1
  - [ ] Verify subsequent compactions cumulative
- [ ] Create test fixtures: `/testdata/personas/large_persona.md` (for oversized tests)
- [ ] Run integration tests: `devbox run go test ./internal/contextshaper -v -run Integration`

**Acceptance:** Context shaping works correctly in realistic scenarios

---

### Step 8: Performance Validation ⏳
**Files:** Benchmark tests

- [ ] Create `/internal/contextshaper/shaper_benchmark_test.go`
- [ ] Benchmark: `BenchmarkShape_EmptySession`
- [ ] Benchmark: `BenchmarkShape_SmallSession` (3 turns)
- [ ] Benchmark: `BenchmarkShape_LargeSession` (50 turns)
- [ ] Benchmark: `BenchmarkShape_CompactionNeeded` (10 turns, compaction triggered)
- [ ] Benchmark: `BenchmarkBuildPrompt` (various sizes)
- [ ] Run benchmarks: `devbox run go test ./internal/contextshaper -bench=. -benchmem`
- [ ] Verify shaping < 10ms for typical sessions (per spec section 9)
- [ ] Profile if > 10ms: `go test -cpuprofile=cpu.prof -bench=.`
- [ ] Optimize hot paths if needed:
  - [ ] Cache token counts per turn (already in data model)
  - [ ] Avoid re-tokenizing unchanged summary
  - [ ] Consider sync.Pool for string builders

**Acceptance:** Shaping performance meets < 10ms target for typical sessions

---

### Step 9: Documentation ⏳
**Files:** README, package docs, inline comments

- [ ] Add package-level documentation to `/internal/contextshaper/doc.go`:
  ```go
  // Package contextshaper implements hybrid context management for LLM prompts.
  // It maintains a "raw tail" of recent conversation turns and compacts older
  // turns into a summary, ensuring prompts stay within token budgets.
  ```
- [ ] Document all exported types and functions with GoDoc comments
- [ ] Update `AGENTS.md` with contextshaper package notes:
  - [ ] Package purpose
  - [ ] Key algorithms (raw tail + compaction)
  - [ ] Configuration parameters
  - [ ] Stub implementations (tokenizer, summarizer)
  - [ ] Future work (LLM-based summarization)
- [ ] Add example usage to package documentation
- [ ] Document the summarization prompt template (for future implementers)

**Acceptance:** Phase 7 code is well-documented for future maintenance

---

### Step 10: Full Test Suite & Commit ⏳
**Files:** All Phase 7 files

- [ ] Run full test suite: `devbox run go test ./...`
- [ ] Verify all existing tests still pass (70+ from Phase 6)
- [ ] Verify new tests pass (expect 20+ new tests)
- [ ] Run linter: `just lint` (if available)
- [ ] Run formatter: `just fmt`
- [ ] Build server: `devbox run go build ./cmd/asterine-router`
- [ ] Manual smoke test:
  - [ ] Start server
  - [ ] Send HTTP request with long conversation
  - [ ] Verify context shaping logs appear
  - [ ] Check prompt structure in debug logs
- [ ] Commit Phase 7:
  ```
  git add -A
  git commit -m "feat(phase7): Implement hybrid context shaping engine

  Add context shaping layer to manage LLM token budgets:
  - Maintain raw tail of recent N turns
  - Compact older turns into summary
  - Enforce hard token budget caps
  - Build structured prompts (system, summary, turns, user)
  
  Components:
  - contextshaper package (budget, tokenizer, summarizer, builder)
  - Updated SessionContext data model (SummaryHistory, DroppedTurns, Tokens)
  - Configuration for raw_turns, max_context_tokens, summary_target_tokens
  - Integrated with executor for automatic shaping before LLM calls
  - Stub implementations for tokenizer and summarizer (LLM-based pending)
  
  Tests:
  - 20+ new unit tests (shaper, budget, builder)
  - Integration tests (50-turn sessions, oversized content)
  - Performance benchmarks (< 10ms target met)
  
  Observability:
  - Debug logging for compaction events
  - Token budget tracking before/after
  - Metrics fields for future Prometheus integration
  
  Phase 7 complete: Context shaping operational with stub summarization"
  ```

**Acceptance:** Phase 7 committed, all tests passing, server operational

---

## 13. Success Criteria

Phase 7 is complete when:

- [ ] SessionContext data model supports hybrid context (summary + raw tail)
- [ ] Configuration includes context shaping parameters
- [ ] contextshaper package implements token budget management
- [ ] Older turns are automatically compacted into summaries
- [ ] Recent N turns preserved verbatim (raw tail)
- [ ] Hard token cap enforced (errors on impossible fits)
- [ ] Structured prompts built with all sections
- [ ] Executor integrates shaper before LLM calls
- [ ] Server initializes with context shaper wired
- [ ] All tests pass (90+ tests total)
- [ ] Performance < 10ms for typical sessions
- [ ] Debug logging provides visibility into compaction
- [ ] Documentation covers all new components

---

## 14. Known Limitations (Intentional Deferrals)

1. **Tokenizer:** Using simple word-count approximation
   - **Future:** Integrate Ollama's tokenizer API for accurate counts
   - **Impact:** Token estimates may be slightly off (acceptable for Phase 7)

2. **Summarizer:** Using stub implementation (simple concatenation)
   - **Future:** Implement LLM-based summarization with compression prompt
   - **Impact:** Summaries not semantically compressed (acceptable for Phase 7)
   - **Blocker:** Requires recursive LLM call handling (avoid infinite loops)

3. **Narrative Weighting:** No semantic importance scoring
   - **Future:** Phase 9 will add story-engine weighting
   - **Impact:** Compaction is purely structural (time-based)

4. **Multi-Model Routing:** Not using routing.models config yet
   - **Future:** Router integration for model selection
   - **Impact:** All requests use default model

5. **Metrics/Observability:** Debug logs only, no Prometheus metrics
   - **Future:** Add metrics for compaction frequency, token usage
   - **Impact:** Limited production observability

---

## 15. Dependencies

**Requires (from previous phases):**
- ✅ Phase 6: Ollama client, LLM queue, executor framework

**Provides (for future phases):**
- ⏳ Phase 8: TTS pipelining (needs shaped prompts)
- ⏳ Phase 9: Narrative weighting (builds on compaction layer)
- ⏳ Phase 10: Multi-model routing (uses token budgets for model selection)

---

## 16. Estimated Timeline

- **Step 1-2:** Data models + config (4-6 hours)
- **Step 3:** Context shaper package (12-16 hours)
- **Step 4-5:** Executor integration + wiring (4-6 hours)
- **Step 6:** Observability (2-3 hours)
- **Step 7:** Integration testing (6-8 hours)
- **Step 8:** Performance validation (3-4 hours)
- **Step 9:** Documentation (3-4 hours)
- **Step 10:** Full test suite & commit (2-3 hours)

**Total:** 36-50 hours (3-5 days for focused implementation)

---

## 17. Risk Mitigation

**Risk:** Token estimation inaccurate with simple tokenizer
- **Mitigation:** Use conservative buffer (10% headroom on budgets)
- **Validation:** Test with real Ollama and compare estimates

**Risk:** Summary generation stub doesn't compress
- **Mitigation:** Document clearly in logs/tests that compression pending
- **Validation:** Phase 7 focuses on structure, compression in future phase

**Risk:** Performance > 10ms for large sessions
- **Mitigation:** Implement token caching, profile hot paths
- **Validation:** Benchmark tests enforce performance targets

**Risk:** Hard cap impossible to satisfy (persona too large)
- **Mitigation:** Return clear error (ErrContextTooLarge)
- **Validation:** Test with oversized persona fixtures

---

**Phase 7 task list ready for implementation.**

