# Asterine Router — Technical Interface Specification (v1.3.1)

**Status:** Implementation Ready (Finalized)

**Scope:** v1.x (Foundry Integration & Real-time TTS)

---

## 0. Scope and Goals

### Goals

- **Multi-NPC Routing**: A single service serving an arbitrary number of unique NPC profiles.
    
- **Low-Latency Streaming**: True streaming via interleaved JSON text and Binary PCM audio.
    
- **Short-Term Memory**: Per-NPC session context with a strict **120s idle reset**.
    
- **Resilient Reliability**: Graceful degradation—if LLM or TTS services fail, the NPC "stays in character" via fallback responses.
    

### Non-Goals

- Long-term vector RAG (reserved for v2.0).
    
- Persistent database storage (v1.x remains in-memory).
    
- Global world state or multi-user "group chat" logic.
    

---

## 1. High-Level Architecture

The Router acts as the central coordinator, managing the lifecycle of an interaction from request to audio playback.

---

## 2. Configuration Schema (`router.yaml`)

YAML

```
server:
  port: 8080
  read_timeout_ms: 5000
  write_timeout_ms: 10000

llm:
  endpoint: "http://localhost:11434/v1"
  model: "qwen2.5:3b"
  timeout_ms: 8000
  max_persona_tokens: 2048 
  max_context_tokens: 1024
  system_prompt: |
    You are an in-world NPC in a tabletop RPG. Stay in character at all times.
    Speak concisely. Use italics for physical actions.

tts:
  enabled: true
  endpoint: "http://localhost:8800"
  timeout_ms: 3000
  format: "pcm_16000" 
  chunk_size: 1024     # Target size for binary frames

context:
  idle_timeout_s: 120  
  cleanup_interval_s: 30
  max_sessions: 512    # Protection against memory exhaustion
```

---

## 3. Memory & Context Model

### 3.1 Context Structures

Go

```
type Turn struct {
    Role string // "user" | "npc"
    Text string
}

type SessionContext struct {
    NPCID       string    
    LastSeen    time.Time 
    RecentTurns []Turn    
}
```

### 3.2 Memory Invariants

- **Keying**: The context store is keyed by a composite of `(session_id + npc_id)`.
    
- **Liveness**: Every successful `interact.request` MUST update `LastSeen = time.Now()`.
    
- **Sweeper**: A background goroutine MUST purge expired sessions every 30s.
    
- **Eviction**: If `max_sessions` is reached, the Router MUST evict the Least Recently Used (LRU) session.
    
- **Truncation Strategy**: Before LLM calls, the Router MUST drop **the oldest Turn** from `RecentTurns` until the estimated token count (Persona + Turns + User Message) fits within `llm.max_context_tokens`.
    

---

## 4. Interaction Interfaces

### 4.1 WebSocket (`/ws/v1`) - **Primary Path**

**Message Enums:**

- **From Client**: `interact.request`
    
- **From Server (JSON)**: `interact.text`, `interact.done`, `error`
    
- **From Server (Binary)**: Raw Audio Chunks
    

Interleaving Contract:

To eliminate "dead air," the server MUST follow this sequence:

1. Receive text chunk from LLM.
    
2. Send JSON frame: `{"type": "interact.text", "delta": "..."}`.
    
3. Send 0..N Binary frames: `[Raw PCM Bytes]`. Binary frames MUST contain raw audio in the configured `tts.format`. While `tts.chunk_size` is the target, the Router MAY vary chunk sizes to accommodate TTS output.
    
4. Repeat for subsequent text chunks.
    
5. Finalize with `{"type": "interact.done"}`.
    

### 4.2 HTTP (`POST /v1/interact`) - **Fallback Path**

**Response Schema:**

JSON

```
{
  "npc": "arkan",
  "session_id": "foundry-actor-001",
  "text": "The full concatenated response from the LLM.",
  "audio_url": "http://server:8080/audio/arkan/session-123.wav" 
}
```

_Note: `audio_url` MUST be null or omitted if TTS is disabled or fails._

---

## 5. The Brain (Prompt Construction)

The prompt MUST be assembled in this strict order:

1. `[SYSTEM]` (From `router.yaml`)
    
2. `[PERSONA]` (Markdown body from NPC file)
    
3. `[CONTEXT]` (Iterated `RecentTurns` from context store)
    
4. `[USER]` (Current message)
    

---

## 6. Execution Invariants (Graceful Degradation)

|**Failure**|**Condition**|**Fallback Action**|
|---|---|---|
|**LLM**|Timeout (>8s)|Cancel request; return Appendix A text; do NOT save to context.|
|**TTS**|Timeout (>3s)|Skip binary frames; continue sending JSON text deltas.|
|**Registry**|Unknown NPC|Return `{"type": "error", "code": "NPC_NOT_FOUND", "message": "..."}`|
|**Store**|Full (>512)|Evict the Least Recently Used (LRU) session.|

---

## 7. Implementation Roadmap (Commit Order)

1. **Commit 1**: `internal/contextstore` with Mutex-protected map and `StartSweeper`.
    
2. **Commit 2**: `internal/registry` to load and parse NPC Markdown files.
    
3. **Commit 3**: WebSocket handler with basic JSON echo and `SessionContext` lookup.
    
4. **Commit 4**: `internal/brain` with prompt assembly, `context.WithTimeout`, and truncation logic.
    
5. **Commit 5**: `internal/tts` streaming integration and binary interleaving in the WS loop.
    
6. **Commit 6**: HTTP fallback endpoint and Appendix A fallback responses.
    

---

## Appendix A: Safe Fallback Strings

- **Standard**: "_[The NPC stares at you blankly, lost in thought.]_"
    
- **Standard**: "_The connection to the weave flickers; the voice you seek fades momentarily._"
    


## Appendix B : ## **Go package layout (concrete)**


```
cmd/
  asterine-router/
    main.go

internal/
  config/
    config.go
  contextstore/
    store.go
  registry/
    registry.go
  brain/
    brain.go
  tts/
    tts.go
  transport/
    ws.go
    http.go
  npc/
    persona.go  // optional: types shared by registry/brain
```

You can collapse npc into registry if you want, but I’ll show it as a clean seam.

---

## **3️⃣ Core types & interfaces**

  

### **3.1 Config**

```
// internal/config/config.go
package config

type ServerConfig struct {
    Port          int `mapstructure:"port"`
    ReadTimeoutMs int `mapstructure:"read_timeout_ms"`
    WriteTimeoutMs int `mapstructure:"write_timeout_ms"`
}

type LLMConfig struct {
    Endpoint          string `mapstructure:"endpoint"`
    Model             string `mapstructure:"model"`
    TimeoutMs         int    `mapstructure:"timeout_ms"`
    MaxPersonaTokens  int    `mapstructure:"max_persona_tokens"`
    MaxContextTokens  int    `mapstructure:"max_context_tokens"`
    SystemPrompt      string `mapstructure:"system_prompt"`
}

type TTSConfig struct {
    Enabled    bool   `mapstructure:"enabled"`
    Endpoint   string `mapstructure:"endpoint"`
    TimeoutMs  int    `mapstructure:"timeout_ms"`
    Format     string `mapstructure:"format"`
    ChunkSize  int    `mapstructure:"chunk_size"`
}

type ContextConfig struct {
    IdleTimeoutSec    int `mapstructure:"idle_timeout_s"`
    CleanupIntervalSec int `mapstructure:"cleanup_interval_s"`
    MaxSessions       int `mapstructure:"max_sessions"`
}

type Config struct {
    Server  ServerConfig  `mapstructure:"server"`
    LLM     LLMConfig     `mapstructure:"llm"`
    TTS     TTSConfig     `mapstructure:"tts"`
    Context ContextConfig `mapstructure:"context"`
}
```

### **3.2 Shared NPC / context model**

```
// internal/npc/persona.go
package npc

type Turn struct {
    Role string // "user" | "npc"
    Text string
}

type SessionContext struct {
    NPCID       string
    LastSeen    time.Time
    RecentTurns []Turn
}

// Simple composite key helper, per spec (session_id + npc_id).
func ContextKey(sessionID, npcID string) string {
    return sessionID + "::" + npcID
}
```

---

## **4️⃣ Context Store (Commit 1)**

```
// internal/contextstore/store.go
package contextstore

import (
    "sync"
    "time"

    "asterine/internal/npc"
)

type Store interface {
    Get(sessionID, npcID string) (npc.SessionContext, bool)
    Put(sessionID, npcID string, ctx npc.SessionContext)
    Touch(sessionID, npcID string)
    Size() int
    StartSweeper(idleTimeout, interval time.Duration, maxSessions int, stop <-chan struct{})
}

type entry struct {
    key   string
    value npc.SessionContext
}

type inMemoryStore struct {
    mu       sync.RWMutex
    sessions map[string]npc.SessionContext // key: composite (sessionID::npcID)
}

func NewInMemoryStore() Store {
    return &inMemoryStore{
        sessions: make(map[string]npc.SessionContext),
    }
}

func (s *inMemoryStore) key(sessionID, npcID string) string {
    return sessionID + "::" + npcID
}

func (s *inMemoryStore) Get(sessionID, npcID string) (npc.SessionContext, bool) {
    s.mu.RLock()
    defer s.mu.RUnlock()
    ctx, ok := s.sessions[s.key(sessionID, npcID)]
    return ctx, ok
}

func (s *inMemoryStore) Put(sessionID, npcID string, ctx npc.SessionContext) {
    s.mu.Lock()
    defer s.mu.Unlock()
    ctx.LastSeen = time.Now()
    ctx.NPCID = npcID
    s.sessions[s.key(sessionID, npcID)] = ctx
}

func (s *inMemoryStore) Touch(sessionID, npcID string) {
    s.mu.Lock()
    defer s.mu.Unlock()
    k := s.key(sessionID, npcID)
    ctx, ok := s.sessions[k]
    if !ok {
        return
    }
    ctx.LastSeen = time.Now()
    s.sessions[k] = ctx
}

func (s *inMemoryStore) Size() int {
    s.mu.RLock()
    defer s.mu.RUnlock()
    return len(s.sessions)
}

func (s *inMemoryStore) StartSweeper(
    idleTimeout, interval time.Duration,
    maxSessions int,
    stop <-chan struct{},
) {
    ticker := time.NewTicker(interval)

    go func() {
        defer ticker.Stop()
        for {
            select {
            case <-ticker.C:
                s.sweep(idleTimeout, maxSessions)
            case <-stop:
                return
            }
        }
    }()
}

// Implements: idle_timeout_s purge + LRU eviction when > max_sessions.
func (s *inMemoryStore) sweep(idleTimeout time.Duration, maxSessions int) {
    s.mu.Lock()
    defer s.mu.Unlock()

    now := time.Now()
    // 1) Remove idle sessions
    for k, ctx := range s.sessions {
        if now.Sub(ctx.LastSeen) > idleTimeout {
            delete(s.sessions, k)
        }
    }

    // 2) LRU eviction if still too many
    if maxSessions <= 0 || len(s.sessions) <= maxSessions {
        return
    }

    // Build slice for LRU ordering
    entries := make([]entry, 0, len(s.sessions))
    for k, v := range s.sessions {
        entries = append(entries, entry{key: k, value: v})
    }

    sort.Slice(entries, func(i, j int) bool {
        return entries[i].value.LastSeen.Before(entries[j].value.LastSeen)
    })

    overflow := len(entries) - maxSessions
    for i := 0; i < overflow; i++ {
        delete(s.sessions, entries[i].key)
    }
}
```

That nails the TTL + LRU invariants.

---

## **5️⃣ Registry (Commit 2)**

```
// internal/registry/registry.go
package registry

import (
    "fmt"
    "sync"
)

// Simplified persona representation; you can expand with tags later.
type Persona struct {
    ID       string
    Frontmatter map[string]any
    Body     string // markdown body
}

type Registry interface {
    Get(npcID string) (Persona, bool)
    List() []Persona
}

type fileRegistry struct {
    mu       sync.RWMutex
    personas map[string]Persona
}

func NewFileRegistry(dir string) (Registry, error) {
    r := &fileRegistry{
        personas: make(map[string]Persona),
    }
    // TODO: walk dir, load *.md, parse frontmatter+body, fill map.
    // out of scope for this snippet.
    _ = dir
    return r, nil
}

func (r *fileRegistry) Get(npcID string) (Persona, bool) {
    r.mu.RLock()
    defer r.mu.RUnlock()
    p, ok := r.personas[npcID]
    return p, ok
}

func (r *fileRegistry) List() []Persona {
    r.mu.RLock()
    defer r.mu.RUnlock()
    out := make([]Persona, 0, len(r.personas))
    for _, p := range r.personas {
        out = append(out, p)
    }
    return out
}

var ErrNPCNotFound = fmt.Errorf("npc not found")
```

---

## **6️⃣ Brain (Commit 4)**

```
// internal/brain/brain.go
package brain

import (
    "context"
    "time"

    "asterine/internal/config"
    "asterine/internal/npc"
    "asterine/internal/registry"
)

type DeltaCallback func(textDelta string) error

type Brain interface {
    Generate(
        ctx context.Context,
        persona registry.Persona,
        session npc.SessionContext,
        userMessage string,
        cb DeltaCallback,
    ) error
}

type llmBrain struct {
    cfg config.LLMConfig
    // http client, tokenizer/estimator, etc.
}

func New(cfg config.LLMConfig) Brain {
    return &llmBrain{cfg: cfg}
}

func (b *llmBrain) Generate(
    parent context.Context,
    persona registry.Persona,
    session npc.SessionContext,
    userMessage string,
    cb DeltaCallback,
) error {
    ctx, cancel := context.WithTimeout(parent, time.Duration(b.cfg.TimeoutMs)*time.Millisecond)
    defer cancel()

    prompt := b.buildPrompt(persona, session, userMessage)

    // TODO: call LLM streaming endpoint, for each chunk:
    //   cb(delta)
    _ = ctx
    _ = prompt

    return nil
}

func (b *llmBrain) buildPrompt(
    persona registry.Persona,
    session npc.SessionContext,
    userMessage string,
) string {
    // Apply truncation strategy:
    // Drop oldest Turn until estimated tokens <= MaxContextTokens.
    turns := truncateTurns(session.RecentTurns, b.cfg.MaxContextTokens)

    // Assemble:
    // [SYSTEM] [PERSONA] [CONTEXT] [USER]
    // This matches spec order exactly.
    // Placeholder implementation:
    return "" // build actual string here.
}

// truncateTurns implements: drop oldest until token budget fits.
// Exact estimation logic is up to you.
func truncateTurns(turns []npc.Turn, maxContextTokens int) []npc.Turn {
    _ = maxContextTokens
    // stub: return as-is for now
    return turns
}
```

You’ll wire in actual HTTP + token estimation later; the important part is the interface and prompt order are locked.

---

## **7️⃣ TTS (Commit 5)**

```
// internal/tts/tts.go
package tts

import (
    "context"
    "time"

    "asterine/internal/config"
)

type BinaryWriter func([]byte) error

type Streamer interface {
    Stream(ctx context.Context, text string, write BinaryWriter) error
}

type kokoroStreamer struct {
    cfg config.TTSConfig
    // http client, etc.
}

func New(cfg config.TTSConfig) Streamer {
    return &kokoroStreamer{cfg: cfg}
}

func (k *kokoroStreamer) Stream(parent context.Context, text string, write BinaryWriter) error {
    if !k.cfg.Enabled {
        return nil
    }

    ctx, cancel := context.WithTimeout(parent, time.Duration(k.cfg.TimeoutMs)*time.Millisecond)
    defer cancel()

    // TODO: call TTS endpoint, stream PCM audio; chunk into ~cfg.ChunkSize
    // and call write(chunk) for each.
    _ = text
    _ = ctx
    _ = write

    return nil
}
```

This is enough to hook into the WS loop.

---

## **8️⃣ WebSocket handler (Commit 3 + 5 combined)**

```
// internal/transport/ws.go
package transport

import (
    "context"
    "encoding/json"
    "net/http"

    "github.com/gorilla/websocket"

    "asterine/internal/brain"
    "asterine/internal/contextstore"
    "asterine/internal/npc"
    "asterine/internal/registry"
    "asterine/internal/tts"
)

type WSHandler struct {
    Store    contextstore.Store
    Reg      registry.Registry
    Brain    brain.Brain
    TTS      tts.Streamer
}

type interactRequest struct {
    Type        string `json:"type"`
    NPC         string `json:"npc"`
    SessionID   string `json:"session_id"`
    Message     string `json:"message"`
    StreamAudio bool   `json:"stream_audio"`
}

type textFrame struct {
    Type  string `json:"type"`  // "interact.text" or "interact.done" or "error"
    Delta string `json:"delta,omitempty"`
    Code  string `json:"code,omitempty"`
    Msg   string `json:"message,omitempty"`
}

var upgrader = websocket.Upgrader{
    CheckOrigin: func(r *http.Request) bool { return true },
}

func (h *WSHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
    conn, err := upgrader.Upgrade(w, r, nil)
    if err != nil {
        return
    }
    defer conn.Close()

    var req interactRequest
    _, data, err := conn.ReadMessage()
    if err != nil {
        return
    }
    if err := json.Unmarshal(data, &req); err != nil || req.Type != "interact.request" {
        _ = conn.WriteJSON(textFrame{
            Type: "error", Code: "BAD_REQUEST", Msg: "invalid interact.request",
        })
        return
    }

    persona, ok := h.Reg.Get(req.NPC)
    if !ok {
        _ = conn.WriteJSON(textFrame{
            Type: "error", Code: "NPC_NOT_FOUND", Msg: "Unknown entity in this realm.",
        })
        return
    }

    // Fetch or create session context
    ctxObj, ok := h.Store.Get(req.SessionID, req.NPC)
    if !ok {
        ctxObj = npc.SessionContext{
            NPCID:       req.NPC,
            LastSeen:    time.Now(),
            RecentTurns: nil,
        }
    }
    h.Store.Touch(req.SessionID, req.NPC)

    // Append user turn
    ctxObj.RecentTurns = append(ctxObj.RecentTurns, npc.Turn{
        Role: "user", Text: req.Message,
    })

    // Outer context for this interaction
    ctx := r.Context()

    // LLM streaming → text frames (+ optional TTS audio)
    err = h.Brain.Generate(ctx, persona, ctxObj, req.Message, func(delta string) error {
        // 1) send JSON text frame
        if err := conn.WriteJSON(textFrame{
            Type: "interact.text",
            Delta: delta,
        }); err != nil {
            return err
        }

        // 2) stream audio chunks if requested
        if req.StreamAudio {
            _ = h.TTS.Stream(ctx, delta, func(b []byte) error {
                // Binary frame
                return conn.WriteMessage(websocket.BinaryMessage, b)
            })
        }

        // 3) append NPC turn as we go
        ctxObj.RecentTurns = append(ctxObj.RecentTurns, npc.Turn{
            Role: "npc", Text: delta,
        })

        return nil
    })

    if err != nil {
        // Here is where you'd map LLM timeout → Appendix A fallback etc.
        // e.g., send one fallback textFrame and skip context update.
    } else {
        // Persist updated context (as long as LLM didn't hard-fail)
        h.Store.Put(req.SessionID, req.NPC, ctxObj)
    }

    // Final done frame
    _ = conn.WriteJSON(textFrame{Type: "interact.done"})
}
```

This respects:

- interact.request → interact.text → binary → interact.done
    
- composite context key (session_id, npc)
    
- TTS timeout is handled inside Stream by “just not writing more binary”
    

  

You’ll still need to wire in the LLM timeout + Appendix A fallback behavior in Brain.Generate and propagate an error type up so the handler can decide whether to save context.

---

## **9️⃣ HTTP fallback handler (Commit 6)**

  

Very similar wiring, no streaming:

```
// internal/transport/http.go
package transport

type HTTPHandler struct {
    Store contextstore.Store
    Reg   registry.Registry
    Brain brain.Brain
    TTS   tts.Streamer
}

type httpRequest struct {
    NPC       string `json:"npc"`
    SessionID string `json:"session_id"`
    Message   string `json:"message"`
}

type httpResponse struct {
    NPC       string  `json:"npc"`
    SessionID string  `json:"session_id"`
    Text      string  `json:"text"`
    AudioURL  *string `json:"audio_url,omitempty"`
}

// Implement: parse, call Brain.Generate (buffering into a string),
// optionally call TTS once and write a file, return URL.
```

I’ll keep that one high-level so we don’t drown in code, but you can see how it follows the spec’s response shape.

---

## **🔟 main.go wiring**

```
// cmd/asterine-router/main.go
package main

func main() {
    // 1) load config
    // 2) init registry, context store, brain, tts
    // 3) start sweeper with idle_timeout, cleanup_interval, max_sessions
    // 4) register /ws/v1 and /v1/interact handlers
    // 5) start http.Server with read/write timeouts from config
}
```

