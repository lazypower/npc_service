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

### 🔒 Critical Safety Requirements

**Risk Patch #1 — SessionContext Race Conditions:**  
SessionContext mutations must be safe in concurrent environments. The shaping process, executor writes, and cleanup goroutines may all access the same session. To address this, all mutations to SessionContext (adding turns, updating summary, updating metadata fields) are protected by an embedded `sync.Mutex`. This prevents race conditions during shaping and turn addition.

**Implementation:**
- Embed `sync.Mutex` inside SessionContext
- Wrap all mutations behind the lock (AddTurn, UpdateSummary, etc.)
- Use `sync.RWMutex.RLock()` for read-only operations (GetRawTail, GetOlderTurns)
- Document that SessionContext is not thread-safe without acquiring its mutex

**Risk Patch #2 — SummaryHistory Unbounded Growth:**  
Implement safeguards to prevent `SummaryHistory` from growing indefinitely across many compaction cycles. After each new summary is generated, truncate `SummaryHistory` to stay under `config.SummaryTargetTokens * 2` (a soft limit). Implement token estimation on the summary itself to avoid runaway growth.

**Implementation:**
- After each summary generation, estimate summary tokens
- If summary exceeds `SummaryTargetTokens * 2`, truncate to most recent portion
- Alternatively, regenerate a shorter summary using the summarizer stub
- Log when truncation occurs for observability

**Integration Note:**  
When implementing summary truncation and session locking, ensure that the truncation operation is performed inside the session mutex (via `UpdateSummary()`) to prevent inconsistent state between `SummaryHistory` and `DroppedTurns`. This ensures atomicity of summary updates and metadata consistency.

### Step 1: Update Data Models ⏳
**Files:** `/internal/npc/context.go`

- [ ] Add `SummaryHistory string` field to `SessionContext`
- [ ] Add `SummaryTokens int` field to `SessionContext`
- [ ] Add `DroppedTurns int` field to `SessionContext`
- [ ] Add `LastCompactionTime time.Time` field to `SessionContext`
- [ ] Add `TotalCompactions int` field to `SessionContext`
- [ ] Add `Tokens int` field to `Turn` struct
- [ ] Verify `Turn` struct has `Role` and `Content` fields
- [ ] **Add `mu sync.Mutex` field to `SessionContext` for concurrency safety**
- [ ] Add method: `SessionContext.AddTurn(role, content string, tokens int)`
  - [ ] **Acquire `mu` lock before mutating Turns slice**
  - [ ] **Release lock with `defer mu.Unlock()`**
- [ ] Add method: `SessionContext.NeedsCompaction(maxTokens int) bool`
  - [ ] **Acquire `mu.RLock()` for read-only access**
  - [ ] **Release with `defer mu.RUnlock()`**
- [ ] Add method: `SessionContext.GetOlderTurns(keepN int) []Turn`
  - [ ] **Acquire `mu.RLock()` for read-only access**
  - [ ] **Return copy of slice to prevent external mutations**
- [ ] Add method: `SessionContext.GetRawTail(keepN int) []Turn`
  - [ ] **Acquire `mu.RLock()` for read-only access**
  - [ ] **Return copy of slice to prevent external mutations**
- [ ] Add method: `SessionContext.UpdateSummary(summary string, tokens, dropped int)`
  - [ ] **Acquire `mu` lock before mutating SummaryHistory, SummaryTokens, DroppedTurns**
  - [ ] **Update LastCompactionTime to time.Now()**
  - [ ] **Increment TotalCompactions**
- [ ] Update existing tests in `/internal/npc/context_test.go`
- [ ] Add concurrency test: verify no race conditions with `go test -race`
- [ ] **Add package documentation warning:** "SessionContext is not thread-safe without acquiring its embedded mutex. All mutations must hold the lock."

**Concurrency Requirement:**  
SessionContext mutations must be safe in concurrent environments. The shaping process, executor writes, and cleanup goroutines may all access the same session. All mutations (adding turns, updating summary, updating metadata) are protected by an embedded `sync.Mutex`. This prevents race conditions during shaping and turn addition.

**Acceptance:** SessionContext has all fields needed for hybrid context management with concurrency safety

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
  - [ ] Check if compaction needed (using session.NeedsCompaction())
  - [ ] Extract raw tail (last N turns) using session.GetRawTail()
  - [ ] Extract older turns using session.GetOlderTurns()
  - [ ] Generate summary of older turns (if any) via summarizer
  - [ ] **Calculate summary tokens via tokenizer**
  - [ ] **Check if summary exceeds `config.SummaryTargetTokens * 2` (soft limit)**
  - [ ] **If summary too long, truncate to most recent portion or regenerate shorter summary**
  - [ ] **Acquire session lock via session.UpdateSummary() to atomically update:**
    - [ ] **SummaryHistory (with truncation applied)**
    - [ ] **SummaryTokens**
    - [ ] **DroppedTurns**
    - [ ] **LastCompactionTime**
    - [ ] **TotalCompactions**
  - [ ] **Trim Turns slice (remove older turns) inside session lock**
  - [ ] Recalculate budget after compaction
  - [ ] Enforce hard cap (trim summary or drop turns if needed)
  - [ ] Return `ErrContextTooLarge` if impossible to fit
- [ ] Create error sentinel: `var ErrContextTooLarge = errors.New("context too large to fit in token budget")`
- [ ] Create error sentinel: `var ErrSummaryTruncated = errors.New("summary truncated due to unbounded growth")`

**Summary Accumulation Requirement:**  
Implement safeguards to prevent `SummaryHistory` from growing indefinitely across many compaction cycles. After each new summary is generated, truncate `SummaryHistory` to stay under `config.SummaryTargetTokens * 2` (a soft limit). Implement token estimation on the summary itself to avoid runaway growth. If the summary is too long, keep only the most recent portion or regenerate a shorter summary using the summarizer stub.

**Integration Note:**  
Summary truncation operations are performed inside the session mutex (via `UpdateSummary()`) to prevent inconsistent state between `SummaryHistory` and `DroppedTurns`.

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
  - [ ] **Summary truncation** - Verify summary capped at `SummaryTargetTokens * 2`
  - [ ] **Unbounded growth prevention** - Simulate 20 compaction cycles, verify summary doesn't grow indefinitely
  - [ ] **Concurrent access** - Run `go test -race` to verify no race conditions
  - [ ] **Session locking** - Verify AddTurn() and UpdateSummary() are mutually exclusive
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
  log.Printf("[Context] session=%s tokens_before=%d tokens_after=%d compacted=%d raw_tail=%d summary_truncated=%v",
      sessionID, budgetBefore.Total, budgetAfter.Total, len(olderTurns), len(rawTail), wasTruncated)
  ```
- [ ] Add conditional logging (only when compaction occurs)
- [ ] Log when summary truncation happens:
  ```go
  log.Printf("[Context] session=%s summary truncated: %d -> %d tokens", sessionID, oldTokens, newTokens)
  ```
- [ ] Metrics fields added to `SessionContext` in Step 1:
  - [x] `LastCompactionTime time.Time`
  - [x] `TotalCompactions int`
- [ ] Consider adding `/internal/contextshaper/metrics.go` for future Prometheus metrics:
  - [ ] Compactions per session (counter)
  - [ ] Average tokens before/after (histogram)
  - [ ] Summary generation latency (histogram)
  - [ ] Budget overflow events (counter)
  - [ ] Summary truncation events (counter)

**Acceptance:** Context shaping operations are observable via logs, including truncation events

---

### Step 7: Integration Testing ⏳
**Files:** Test files across packages

- [ ] Create `/internal/contextshaper/integration_test.go`
- [ ] Test: **50-turn conversation**
  - [ ] Simulate 50 user/NPC exchanges
  - [ ] Verify older turns get compacted
  - [ ] Verify last N turns remain raw
  - [ ] Verify SummaryHistory grows initially
  - [ ] **Verify SummaryHistory stops growing after hitting 2x target (truncation kicks in)**
  - [ ] Verify DroppedTurns increments
  - [ ] Verify TotalCompactions increments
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
- [ ] **Test: Concurrent session access**
  - [ ] Spawn goroutines that call AddTurn() and Shape() simultaneously
  - [ ] Run with `go test -race` to verify no race conditions
  - [ ] Verify session state remains consistent (no torn writes)
- [ ] **Test: Summary unbounded growth prevention**
  - [ ] Simulate 100 compaction cycles
  - [ ] Verify SummaryHistory never exceeds `SummaryTargetTokens * 2`
  - [ ] Verify older summary content gets truncated
- [ ] Create test fixtures: `/testdata/personas/large_persona.md` (for oversized tests)
- [ ] Run integration tests: `devbox run go test ./internal/contextshaper -v -run Integration`
- [ ] **Run race detector:** `devbox run go test ./internal/contextshaper -race`

**Acceptance:** Context shaping works correctly in realistic scenarios with concurrency safety and bounded summary growth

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
   - **Mitigation:** Use 10% buffer on token budgets for conservative estimates

2. **Summarizer:** Using stub implementation (simple concatenation)
   - **Future:** Implement LLM-based summarization with compression prompt
   - **Impact:** Summaries not semantically compressed (acceptable for Phase 7)
   - **Blocker:** Requires recursive LLM call handling (avoid infinite loops)
   - **Note:** Phase 7 summary truncation is structural, not semantic. Full semantic summarization will occur in Phase 8 or 9.

3. **Narrative Weighting:** No semantic importance scoring
   - **Future:** Phase 9 will add story-engine weighting
   - **Impact:** Compaction is purely structural (time-based)

4. **Multi-Model Routing:** Not using routing.models config yet
   - **Future:** Router integration for model selection
   - **Impact:** All requests use default model

5. **Metrics/Observability:** Debug logs only, no Prometheus metrics
   - **Future:** Add metrics for compaction frequency, token usage, summary truncation events
   - **Impact:** Limited production observability

6. **Summary Growth Bounds:** Simple truncation strategy (keep most recent portion)
   - **Current:** Truncate to `SummaryTargetTokens * 2` when exceeded
   - **Future:** Implement semantic re-summarization using LLM
   - **Impact:** Very long sessions (100+ compactions) may lose older context details
   - **Note:** Structural truncation prevents unbounded growth; semantic compression deferred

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

**Risk #1: SessionContext Race Conditions**
- **Threat:** Concurrent access from shaping, executor writes, and cleanup goroutines causes data races
- **Mitigation:** Embed `sync.Mutex` in SessionContext, protect all mutations
- **Validation:** Run `go test -race` on all contextshaper and executor tests
- **Scope:** All methods that mutate Turns, SummaryHistory, DroppedTurns, or metadata fields

**Risk #2: SummaryHistory Unbounded Growth**
- **Threat:** Multiple compaction cycles cause summary to grow indefinitely, defeating token budgets
- **Mitigation:** Truncate summary to `SummaryTargetTokens * 2` after each compaction
- **Validation:** Integration test with 100 compaction cycles verifies bounded growth
- **Scope:** Summary truncation logic in `Shape()` method, logged when triggered

**Risk #3: Token Estimation Inaccurate**
- **Threat:** Simple tokenizer (word-count) produces estimates 10-30% off from real Ollama tokens
- **Mitigation:** Use conservative buffer (10% headroom on budgets)
- **Validation:** Test with real Ollama and compare estimates
- **Scope:** Document in tokenizer stub that accuracy will improve with Ollama integration

**Risk #4: Summary Generation Stub Doesn't Compress**
- **Threat:** Stub summarizer doesn't actually compress, summary grows linearly with turns
- **Mitigation:** Document clearly in logs/tests that compression pending, use truncation as fallback
- **Validation:** Phase 7 focuses on structure, compression in future phase
- **Scope:** Stub implementation is intentional; truncation prevents runaway growth

**Risk #5: Performance > 10ms for Large Sessions**
- **Threat:** Shaping overhead for 50+ turn sessions exceeds performance target
- **Mitigation:** Implement token caching (already in Turn struct), profile hot paths
- **Validation:** Benchmark tests enforce performance targets
- **Scope:** Optimize tokenization, avoid redundant string operations

**Risk #6: Hard Cap Impossible to Satisfy**
- **Threat:** Persona + user message alone exceed max_context_tokens
- **Mitigation:** Return clear error (ErrContextTooLarge) with helpful message
- **Validation:** Test with oversized persona fixtures
- **Scope:** Edge case handled gracefully, user receives actionable error

**Risk #7: Inconsistent State Between SummaryHistory and DroppedTurns**
- **Threat:** Race condition during truncation leaves metadata out of sync
- **Mitigation:** Perform truncation inside session mutex via `UpdateSummary()` method
- **Validation:** Concurrent test verifies atomicity of summary updates
- **Scope:** Integration note ensures truncation and metadata updates are atomic

---

**Phase 7 task list ready for implementation.**

