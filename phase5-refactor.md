# Phase 5: Hardening & Executor Integration

## Overview

**Goal:** Address identified smells/sharp edges in one focused hardening phase:
1. Brain input validation, typed errors, SSE buffer hardening
2. Executor component for fallback/retry orchestration
3. Wire Executor into transport layer
4. (Deferred) Config support for fallback policy
5. Minimal integration tests

**Execution Strategy:** Micro-commits with test runs after each sub-phase.

**Estimated Effort:** 8-12 hours focused work

---

## Architecture Changes

### Before (Phase 4)
```
HTTP/WS Handler → Brain (single LLM) → Stream Response
                   ↓
                (hardcoded fallback message on network error)
```

### After (Phase 5)
```
HTTP/WS Handler → Router.Plan() → Executor → Brain Factory → Brain (per model)
                                    ↓                           ↓
                                (fallback policy)        (typed errors, validated)
```

**Key Responsibilities:**
- **Router:** Planning only (returns `RoutePlan` with ordered models)
- **Executor:** Execution policy (retries, fallback, streaming cutoff rules)
- **Brain:** Single-target "call one model and stream deltas" with typed errors
- **Transport:** Boring orchestration (decode → validate → call executor → stream)

---

## Phase 5 Breakdown

### 5.1: Brain Hardening (Foundation)
**Goal:** Make Brain defensive, typed errors, SSE-safe

**Commit message:** `refactor(brain): add input validation, typed errors, SSE hardening`

#### Files to Modify
- `/internal/brain/brain.go`

#### Changes

##### 1. Add Error Sentinels
```go
var (
    // Input validation errors
    ErrNilCallback  = errors.New("callback cannot be nil")
    ErrEmptyMessage = errors.New("user message cannot be empty")
    
    // Error categories for fallback policy
    ErrNetwork      = errors.New("network error")
    ErrTimeout      = errors.New("request timeout")
    ErrRateLimited  = errors.New("rate limited")
    ErrServer       = errors.New("server error")
    ErrClient       = errors.New("client error")
)
```

##### 2. Input Validation in Generate()
```go
func (b *llmBrain) Generate(
    parent context.Context,
    persona registry.Persona,
    session npc.SessionContext,
    userMessage string,
    cb DeltaCallback,
) error {
    // Validate inputs
    if cb == nil {
        return ErrNilCallback
    }
    if strings.TrimSpace(userMessage) == "" {
        return ErrEmptyMessage
    }
    
    // ... rest of existing logic
}
```

##### 3. Replace sendFallback() with Typed Errors
**Remove:**
```go
// DELETE this function entirely
func (b *llmBrain) sendFallback(cb DeltaCallback) error {
    fallback := "_[The NPC stares at you blankly, lost in thought.]_"
    return cb(fallback)
}
```

**Replace line 115 (old fallback call):**
```go
// OLD:
resp, err := b.client.Do(req)
if err != nil {
    return b.sendFallback(cb)
}

// NEW:
resp, err := b.client.Do(req)
if err != nil {
    // Check timeout vs cancellation
    if errors.Is(ctx.Err(), context.DeadlineExceeded) {
        return fmt.Errorf("%w: request timed out after %dms", ErrTimeout, b.cfg.TimeoutMs)
    }
    if errors.Is(ctx.Err(), context.Canceled) {
        return context.Canceled
    }
    // Network error
    return fmt.Errorf("%w: %v", ErrNetwork, err)
}
```

##### 4. Categorize HTTP Status Errors
**Replace line 119-121:**
```go
// OLD:
if resp.StatusCode != http.StatusOK {
    return fmt.Errorf("LLM returned status %d", resp.StatusCode)
}

// NEW:
if resp.StatusCode != http.StatusOK {
    switch {
    case resp.StatusCode == 429:
        return fmt.Errorf("%w: %s", ErrRateLimited, resp.Status)
    case resp.StatusCode >= 500:
        return fmt.Errorf("%w: %s", ErrServer, resp.Status)
    case resp.StatusCode >= 400:
        return fmt.Errorf("%w: %s", ErrClient, resp.Status)
    default:
        return fmt.Errorf("unexpected status %d", resp.StatusCode)
    }
}
```

##### 5. SSE Scanner Hardening
**Modify streamResponse() at line 242:**
```go
func (b *llmBrain) streamResponse(body io.Reader, cb DeltaCallback) error {
    scanner := bufio.NewScanner(body)
    // Hardening: increase buffer size to handle large SSE lines
    // Default is ~64KB; set max to 1MB
    // TODO: make buffer size configurable if needed
    scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
    
    for scanner.Scan() {
        // ... existing logic
    }
    
    return scanner.Err()
}
```

#### Tests to Add

Create `/internal/brain/brain_hardening_test.go`:

```go
package brain

import (
    "context"
    "errors"
    "testing"
)

func TestGenerateNilCallback(t *testing.T) {
    // Test that nil callback returns ErrNilCallback
}

func TestGenerateEmptyMessage(t *testing.T) {
    // Test empty string returns ErrEmptyMessage
    // Test whitespace-only string returns ErrEmptyMessage
}

func TestGenerateErrorCategories(t *testing.T) {
    // Mock HTTP responses and verify error wrapping:
    // - 429 → ErrRateLimited
    // - 500, 502, 503, 504 → ErrServer
    // - 400, 401, 403, 404 → ErrClient
}

func TestGenerateTimeout(t *testing.T) {
    // Mock slow endpoint, verify ErrTimeout is returned
}

func TestGenerateCancellation(t *testing.T) {
    // Cancel parent context, verify context.Canceled is returned
}

func TestStreamResponseLargeSSELine(t *testing.T) {
    // Create SSE response with >64KB but <1MB data: line
    // Verify it parses successfully
}
```

**Test Validation:**
```bash
devbox run go test ./internal/brain -v
# All existing tests + 6 new tests should pass
```

**Deliverable:** Brain returns typed errors, validates inputs, handles large SSE lines

---

### 5.2: Executor Package (Orchestration Layer)
**Goal:** Create fallback orchestration without touching transport yet

**Commit message:** `feat(executor): add execution orchestration with fallback policy`

#### Files to Create
- `/internal/executor/executor.go` - Core types and execution logic
- `/internal/executor/policy.go` - Fallback policy implementations
- `/internal/executor/factory.go` - Brain factory with shared HTTP client
- `/internal/executor/executor_test.go` - Unit tests

#### Core Types (`executor.go`)

```go
package executor

import (
    "context"
    "fmt"
    "log"
    "sync/atomic"
    
    "npc_service/internal/brain"
    "npc_service/internal/npc"
    "npc_service/internal/registry"
    "npc_service/internal/router"
)

// Executor orchestrates LLM generation with fallback support
type Executor interface {
    Execute(ctx context.Context, req ExecuteRequest) error
}

// ExecuteRequest contains domain objects needed for generation
type ExecuteRequest struct {
    Plan          router.RoutePlan
    Persona       registry.Persona
    Session       npc.SessionContext
    UserMessage   string
    DeltaCallback brain.DeltaCallback
}

type executor struct {
    brainFactory BrainFactory
    policy       FallbackPolicy
}

// New creates a new Executor with the given factory and policy
func New(factory BrainFactory, policy FallbackPolicy) Executor {
    return &executor{
        brainFactory: factory,
        policy:       policy,
    }
}

// Execute attempts generation using the route plan, with fallback logic
func (e *executor) Execute(ctx context.Context, req ExecuteRequest) error {
    // Validate request
    if req.DeltaCallback == nil {
        return fmt.Errorf("delta callback cannot be nil")
    }
    
    var firstErr error
    
    // Track if any deltas have been emitted (concurrency-safe)
    var deltaEmitted atomic.Bool
    
    // Wrap callback to track streaming state
    wrappedCallback := func(delta string) error {
        deltaEmitted.Store(true)
        return req.DeltaCallback(delta)
    }
    
    // Try each model in the plan
    for i, target := range req.Plan.Models {
        b := e.brainFactory.NewBrain(target)
        
        err := b.Generate(ctx, req.Persona, req.Session, req.UserMessage, wrappedCallback)
        
        if err == nil {
            return nil // Success
        }
        
        // Capture first error for reporting
        if firstErr == nil {
            firstErr = err
        }
        
        // Fallback rules:
        
        // 1. Don't fallback if we've already streamed content to client
        if deltaEmitted.Load() {
            return fmt.Errorf("generation failed after streaming: %w", err)
        }
        
        // 2. Don't fallback if policy says this error is not retryable
        if !e.policy.ShouldFallback(err) {
            return fmt.Errorf("non-retryable error: %w", err)
        }
        
        // 3. Don't fallback if this was the last model
        if i == len(req.Plan.Models)-1 {
            return fmt.Errorf("all models failed, first error: %w", firstErr)
        }
        
        // Log and try next model
        log.Printf("Model %s failed (%v), trying fallback to %s", 
            target.Name, err, req.Plan.Models[i+1].Name)
    }
    
    // Should never reach here
    return firstErr
}
```

#### Fallback Policy (`policy.go`)

```go
package executor

import (
    "context"
    "errors"
    "log"
    
    "npc_service/internal/brain"
)

// FallbackPolicy determines which errors should trigger fallback to next model
type FallbackPolicy interface {
    ShouldFallback(err error) bool
}

// selectiveFallbackPolicy implements the recommended retry logic
type selectiveFallbackPolicy struct{}

// NewSelectiveFallbackPolicy creates the default fallback policy
func NewSelectiveFallbackPolicy() FallbackPolicy {
    return &selectiveFallbackPolicy{}
}

func (p *selectiveFallbackPolicy) ShouldFallback(err error) bool {
    // Fallback on known retryable errors
    if errors.Is(err, brain.ErrNetwork) ||
       errors.Is(err, brain.ErrTimeout) ||
       errors.Is(err, brain.ErrRateLimited) ||
       errors.Is(err, brain.ErrServer) {
        return true
    }
    
    // Don't fallback on client errors (bad request, auth, etc.)
    if errors.Is(err, brain.ErrClient) {
        return false
    }
    
    // Don't fallback on user cancellation
    if errors.Is(err, context.Canceled) {
        return false
    }
    
    // Unknown errors: fail loud (log and don't fallback)
    log.Printf("Unknown error type encountered, not falling back: %v", err)
    return false
}

// TODO: Additional policies (always, never, configurable) deferred to Phase 6
```

#### Brain Factory (`factory.go`)

```go
package executor

import (
    "net/http"
    "sync"
    "time"
    
    "npc_service/internal/brain"
    "npc_service/internal/config"
    "npc_service/internal/router"
)

// BrainFactory creates Brain instances for specific model targets
type BrainFactory interface {
    NewBrain(target router.ModelTarget) brain.Brain
}

// httpBrainFactory creates brain instances with a shared HTTP client
type httpBrainFactory struct {
    client *http.Client
}

// NewHTTPBrainFactory creates a factory that reuses a single HTTP client
// for connection pooling and efficient resource usage
func NewHTTPBrainFactory() BrainFactory {
    return &httpBrainFactory{
        client: &http.Client{
            // Use a reasonable default timeout; individual requests
            // will set their own context timeouts
            Timeout: 60 * time.Second,
        },
    }
}

func (f *httpBrainFactory) NewBrain(target router.ModelTarget) brain.Brain {
    cfg := config.LLMConfig{
        Endpoint:  target.Endpoint,
        Model:     target.Name,
        TimeoutMs: target.TimeoutMs,
        // Note: SystemPrompt, MaxPersonaTokens, MaxContextTokens
        // should come from target if we extend ModelTarget later
        // For now, using target's limited fields
    }
    
    // Create new brain instance (lightweight)
    // The expensive http.Client is shared via factory
    return brain.NewWithClient(cfg, f.client)
}
```

**Note:** This requires adding `brain.NewWithClient()` to brain package:

```go
// In /internal/brain/brain.go, add:

// NewWithClient creates a Brain with a custom HTTP client
// This allows connection pooling across multiple brain instances
func NewWithClient(cfg config.LLMConfig, client *http.Client) Brain {
    return &llmBrain{
        cfg:    cfg,
        client: client,
    }
}
```

#### Tests (`executor_test.go`)

```go
package executor

import (
    "context"
    "errors"
    "testing"
    
    "npc_service/internal/brain"
    "npc_service/internal/npc"
    "npc_service/internal/registry"
    "npc_service/internal/router"
)

// Mock brain for testing
type mockBrain struct {
    generateFunc func(context.Context, registry.Persona, npc.SessionContext, string, brain.DeltaCallback) error
}

func (m *mockBrain) Generate(ctx context.Context, p registry.Persona, s npc.SessionContext, msg string, cb brain.DeltaCallback) error {
    return m.generateFunc(ctx, p, s, msg, cb)
}

// Mock factory
type mockBrainFactory struct {
    brains []brain.Brain
    idx    int
}

func (f *mockBrainFactory) NewBrain(target router.ModelTarget) brain.Brain {
    b := f.brains[f.idx]
    f.idx++
    return b
}

func TestExecuteSuccess(t *testing.T) {
    // First model succeeds immediately
}

func TestExecuteFallbackSuccess(t *testing.T) {
    // First model fails with ErrServer (retryable)
    // Second model succeeds
}

func TestExecuteNoFallbackAfterStreaming(t *testing.T) {
    // First model emits deltas then fails
    // No fallback attempted, error returned
}

func TestExecuteNoFallbackClientError(t *testing.T) {
    // First model fails with ErrClient (non-retryable)
    // No fallback attempted
}

func TestExecuteAllModelsFail(t *testing.T) {
    // Both models fail with retryable errors
    // Returns first error
}

func TestExecuteUserCancellation(t *testing.T) {
    // Context canceled during execution
    // No fallback attempted
}

func TestFallbackPolicySelective(t *testing.T) {
    // Test each error type:
    // - ErrNetwork → fallback
    // - ErrTimeout → fallback
    // - ErrRateLimited → fallback
    // - ErrServer → fallback
    // - ErrClient → no fallback
    // - context.Canceled → no fallback
    // - unknown error → no fallback
}

func TestExecuteNilCallback(t *testing.T) {
    // Execute with nil callback
    // Expect error before any brain calls
}
```

**Test Validation:**
```bash
devbox run go test ./internal/executor -v
# All 10+ executor tests should pass
```

**Deliverable:** Executor package with clean fallback semantics, fully tested (no transport wiring yet)

---

### 5.3: Wire Executor into Transport
**Goal:** Replace direct Brain calls with Router + Executor in HTTP/WS handlers

**Commit message:** `refactor(transport): integrate router and executor for multi-model support`

#### Files to Modify
- `/cmd/asterine-router/main.go`
- `/internal/transport/http.go`
- `/internal/transport/ws.go`

#### main.go Changes

```go
func main() {
    // ... existing config load ...
    
    // Initialize router
    routerCfg := cfg.ToRouterConfig()
    rtr, err := router.NewRouter(routerCfg)
    if err != nil {
        log.Fatalf("Failed to initialize router: %v", err)
    }
    
    // Initialize executor
    brainFactory := executor.NewHTTPBrainFactory()
    policy := executor.NewSelectiveFallbackPolicy() // Hardcoded for Phase 5
    exec := executor.New(brainFactory, policy)
    
    // Initialize handlers with router + executor
    reg := registry.LoadFromDirectory("data/npcs")
    store := contextstore.New(cfg.Context.SessionTTLMinutes, cfg.Context.SweeperIntervalMinutes)
    ttsClient := tts.New(cfg.TTS)
    
    httpHandler := transport.NewHTTPHandler(rtr, exec, reg, store, ttsClient)
    wsHandler := transport.NewWSHandler(rtr, exec, reg, store, ttsClient)
    
    // ... rest of main (HTTP server setup) ...
}
```

#### HTTP Handler Changes (`http.go`)

**Update struct:**
```go
type HTTPHandler struct {
    router       router.Router
    executor     executor.Executor
    registry     *registry.Registry
    contextStore *contextstore.Store
    tts          tts.Client
}

func NewHTTPHandler(
    rtr router.Router,
    exec executor.Executor,
    reg *registry.Registry,
    store *contextstore.Store,
    ttsClient tts.Client,
) *HTTPHandler {
    return &HTTPHandler{
        router:       rtr,
        executor:     exec,
        registry:     reg,
        contextStore: store,
        tts:          ttsClient,
    }
}
```

**Update ServeHTTP logic:**
```go
func (h *HTTPHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
    // ... existing decode/validate logic ...
    
    // Plan the route
    plan, err := h.router.Plan(router.RouteRequest{
        PersonaID: req.NPC,
        SessionID: req.SessionID,
    })
    if err != nil {
        sendError(w, http.StatusInternalServerError, "Route planning failed")
        log.Printf("Route planning failed: %v", err)
        return
    }
    
    // Prepare session context
    ctxObj := h.contextStore.GetOrCreate(req.SessionID, req.NPC)
    
    // Collect response text for context storage
    var responseText strings.Builder
    var audioURL string
    
    // Execute with fallback
    err = h.executor.Execute(r.Context(), executor.ExecuteRequest{
        Plan:        plan,
        Persona:     persona,
        Session:     *ctxObj,
        UserMessage: req.Message,
        DeltaCallback: func(delta string) error {
            responseText.WriteString(delta)
            // TTS logic (existing)
            return nil
        },
    })
    
    if err != nil {
        sendError(w, http.StatusInternalServerError, "Generation failed")
        log.Printf("Generation failed: %v", err)
        return
    }
    
    // ... existing response logic (save to context, send JSON) ...
}
```

#### WS Handler Changes (`ws.go`)

**Update struct (same pattern as HTTP):**
```go
type WSHandler struct {
    router       router.Router
    executor     executor.Executor
    registry     *registry.Registry
    contextStore *contextstore.Store
    tts          tts.Client
}

func NewWSHandler(
    rtr router.Router,
    exec executor.Executor,
    reg *registry.Registry,
    store *contextstore.Store,
    ttsClient tts.Client,
) *WSHandler {
    return &WSHandler{
        router:       rtr,
        executor:     exec,
        registry:     reg,
        contextStore: store,
        tts:          ttsClient,
    }
}
```

**Update streamResponse helper:**
```go
func (h *WSHandler) streamResponse(
    ctx context.Context,
    conn *websocket.Conn,
    req *interactRequest,
    persona registry.Persona,
    ctxObj *npc.SessionContext,
) error {
    // Plan the route
    plan, err := h.router.Plan(router.RouteRequest{
        PersonaID: req.NPC,
        SessionID: req.SessionID,
    })
    if err != nil {
        return fmt.Errorf("route planning failed: %w", err)
    }
    
    var responseText strings.Builder
    
    // Execute with fallback
    err = h.executor.Execute(ctx, executor.ExecuteRequest{
        Plan:        plan,
        Persona:     persona,
        Session:     *ctxObj,
        UserMessage: req.Message,
        DeltaCallback: func(delta string) error {
            responseText.WriteString(delta)
            
            // Stream text frame
            if err := h.sendTextFrame(conn, delta); err != nil {
                return err
            }
            
            // TTS logic (existing)
            return nil
        },
    })
    
    return err
}
```

**Test Validation:**
```bash
devbox run go test ./internal/transport -v
# All existing transport tests should pass
# May need to update test mocks to include router/executor
```

**Deliverable:** Transport handlers use Router + Executor, Brain is called via factory

---

### 5.4: Config Support for Fallback Policy
**Status:** ⚠️ **DEFERRED TO PHASE 6**

**Rationale:** The real unlock is the Executor seam, not the config knob. Hardcoding `selective` policy in Phase 5 is sufficient for validation.

**Future work (Phase 6):**
- Add `ExecutorConfig` to `/internal/config/config.go`
- Add `executor:` section to `router.yaml`
- Implement `executor.NewFallbackPolicy(policyType string)` factory
- Wire policy type from config in `main.go`

**Placeholder for roadmap visibility.**

---

### 5.5: Integration Tests
**Goal:** Validate end-to-end fallback behavior

**Commit message:** `test(integration): add fallback scenario tests`

#### Test File
Create `/internal/integration/fallback_test.go` (or extend transport tests)

#### Test Scenarios

```go
package integration

import (
    "context"
    "net/http/httptest"
    "testing"
    
    // ... imports
)

func TestFallbackOnServerError(t *testing.T) {
    // Setup: Primary returns 503, fallback returns 200
    // Execute: Send HTTP request
    // Assert: Response succeeds, fallback logged
}

func TestNoFallbackAfterStreaming(t *testing.T) {
    // Setup: Primary streams 50 chars then errors
    // Execute: Send HTTP request
    // Assert: Error returned, no fallback attempted
}

func TestAllModelsFail(t *testing.T) {
    // Setup: Primary and fallback both return 500
    // Execute: Send HTTP request
    // Assert: Error returned with first error preserved
}
```

**Test Validation:**
```bash
devbox run go test ./internal/integration -v
# 3 integration tests should pass
```

**Deliverable:** End-to-end fallback behavior validated

---

## Implementation Checklist

### 5.1: Brain Hardening
- [ ] Add error sentinels (ErrNilCallback, ErrEmptyMessage, ErrNetwork, etc.)
- [ ] Add input validation to Generate()
- [ ] Remove sendFallback() function
- [ ] Replace fallback call with typed errors (timeout, network, cancellation)
- [ ] Categorize HTTP status codes (429 → ErrRateLimited, 5xx → ErrServer, etc.)
- [ ] Add SSE scanner buffer hardening (1MB max)
- [ ] Write 6 new tests (nil callback, empty message, error categories, timeout, cancellation, large SSE)
- [ ] Run `devbox run go test ./internal/brain -v`
- [ ] Commit: `refactor(brain): add input validation, typed errors, SSE hardening`

### 5.2: Executor Package
- [ ] Create `/internal/executor/executor.go` with core types
- [ ] Implement Execute() with atomic.Bool for delta tracking and nil callback validation
- [ ] Create `/internal/executor/policy.go` with SelectiveFallbackPolicy only
- [ ] Create `/internal/executor/factory.go` with shared HTTP client
- [ ] Add `brain.NewWithClient()` to `/internal/brain/brain.go`
- [ ] Write 8+ unit tests (success, fallback, streaming cutoff, nil callback, policy variations)
- [ ] Run `devbox run go test ./internal/executor -v`
- [ ] Commit: `feat(executor): add execution orchestration with fallback policy`

### 5.3: Wire Executor
- [ ] Update `/cmd/asterine-router/main.go` to create router + executor
- [ ] Update `/internal/transport/http.go` struct and constructor
- [ ] Replace Brain calls with Router.Plan() + Executor.Execute() in HTTP handler
- [ ] Update `/internal/transport/ws.go` struct and constructor
- [ ] Replace Brain calls with Router.Plan() + Executor.Execute() in WS handler
- [ ] Update transport test mocks if needed
- [ ] Run `devbox run go test ./internal/transport -v`
- [ ] Run `devbox run go test ./...` (all packages)
- [ ] Commit: `refactor(transport): integrate router and executor for multi-model support`

### 5.4: Config Support
- [ ] ⚠️ **DEFERRED TO PHASE 6** (placeholder only)

### 5.5: Integration Tests
- [ ] Create `/internal/integration/fallback_test.go`
- [ ] Write 3 integration tests (server error fallback, no fallback after streaming, all models fail)
- [ ] Run `devbox run go test ./internal/integration -v`
- [ ] Commit: `test(integration): add fallback scenario tests`

---

## Testing Strategy

### Unit Tests
- **Brain:** Input validation, error categorization, SSE hardening
- **Executor:** Fallback logic, selective policy behavior, streaming cutoff, nil callback validation
- **Factory:** Brain creation with shared client

### Integration Tests (3 scenarios)
- **Fallback success:** Retryable error triggers fallback to second model
- **Streaming cutoff:** No fallback after deltas emitted
- **All models fail:** First error preserved when all models fail

### Manual Testing (Optional)
```bash
# Start server
just run

# Test HTTP endpoint
just test-http

# Test WebSocket
just test-ws

# Check health
just health
```

---

## Success Criteria

### Functional
- [ ] All existing tests pass (no regressions)
- [ ] Brain returns typed errors instead of fallback messages
- [ ] Executor orchestrates fallback attempts correctly
- [ ] No fallback after streaming has started
- [ ] Client errors (4xx) do not trigger fallback
- [ ] Server errors (5xx) trigger fallback
- [ ] Transport handlers are thin (decode → validate → execute → stream)

### Code Quality
- [ ] No new lint warnings (`just lint`)
- [ ] All code formatted (`just fmt`)
- [ ] No panics on nil callbacks or empty messages
- [ ] Concurrency-safe delta tracking (atomic.Bool)
- [ ] SSE lines up to 1MB supported

### Documentation
- [ ] Error types documented with comments
- [ ] TODOs added for Phase 6 config work
- [ ] STUB markers preserved for token estimation

---

## Risk Mitigation

### High Risk Items
1. **Breaking transport tests:** Update mocks incrementally, test after each change
2. **Concurrency bugs in delta tracking:** Use atomic.Bool from the start
3. **Error wrapping depth:** Use `errors.Is()` consistently, avoid string matching

### Rollback Plan
- Each sub-phase is a separate commit
- Can revert individual commits if tests fail
- Keep main.go changes last (easier to isolate wiring issues)

---

## Future Work (Post-Phase 5)

### Phase 6: Configuration & Observability
- Add YAML config for fallback policy
- Add metrics/tracing for fallback attempts
- Add per-model override support in router.yaml

### Phase 7: Token Budget Management
- Replace STUB token estimation with real tokenization
- Implement model-specific token counting
- Add per-segment token limits

### Phase 8: Connection Lifecycle
- Implement WebSocket ping/pong heartbeat
- Add read/write deadlines
- Distinguish client disconnect from server errors

---

## Notes for Implementer

### Key Invariants
1. **Never fallback after streaming starts** - deltaEmitted flag is critical
2. **Unknown errors fail loud** - Don't paper over bugs with fallback
3. **User cancellation is not retryable** - context.Canceled stops immediately
4. **Brain is lightweight, HTTP client is shared** - Factory pattern enables this

### Common Pitfalls
- Forgetting to use atomic.Bool for delta tracking (concurrency bug)
- Wrapping context.Canceled as a brain error (breaks cancellation semantics)
- Not checking ctx.Err() before categorizing network errors (timeout vs cancel)
- Caching brains instead of HTTP clients (wrong optimization)

### Testing Tips
- Mock HTTP servers with httptest.Server for integration tests
- Use table-driven tests for error categorization
- Test streaming cutoff with callbacks that track invocation count
- Verify error wrapping with errors.Is(), not string matching

---

## Estimated Timeline

| Sub-phase | Effort | Cumulative |
|-----------|--------|------------|
| 5.1 Brain hardening | 1-2 hours | 1-2 hours |
| 5.2 Executor package | 3-4 hours | 4-6 hours |
| 5.3 Transport wiring | 2-3 hours | 6-9 hours |
| 5.4 Config support | Deferred | - |
| 5.5 Integration tests | 1-2 hours | 7-11 hours |

**Total:** ~7-11 hours focused work

---

## Completion Criteria

Phase 5 is complete when:
1. All unit tests pass (`devbox run go test ./...`)
2. All integration tests pass
3. Manual HTTP/WS interactions work
4. All 5.1-5.3 commits are pushed
5. This document is updated with actual results/learnings

---

**Status:** Ready for implementation
**Next Step:** Begin 5.1 (Brain hardening)
