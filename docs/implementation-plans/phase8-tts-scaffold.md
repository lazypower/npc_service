🌑 PHASE 8 — Text-to-Speech Pipeline Specification

Asterine Runtime — Phase 8 of 10

This phase introduces a local-first, adapter-based TTS pipeline, centered on Kokoro FastAPI, with optional engines for future expansion (OpenAI TTS, Piper, XTTS).
It includes streaming + non-streaming output, router integration, main wiring, and WebSocket support.



0. Guiding Principles

1. Local-first

Kokoro FastAPI is the default engine.

2. Adapters for extensibility

Every engine lives behind a unified interface:

TTSAdapter

3. Streaming-first design

WAV chunk streaming through WebSockets.
HTTP POST → full WAV buffer for simple clients.

4. No transcoding in Phase 8

WAV is the output format across the board:
	•	Kokoro generates WAV natively
	•	Browser AudioContext can decode it
	•	No CPU burn
	•	No mp3 licensing issues

5. Router-managed policy

The router selects engines / voices using config.



1. New Configuration Fields

Add to router.yaml:

tts:
  enabled: true
  engine: kokoro           # "kokoro" | "openai" | "piper" | "mock"
  output_format: wav       # wav, pcm, mp3 (future-supported)
  voice: default           # engine-specific voice id
  sample_rate: 24000       # WAV sample rate
  kokoro:
    base_url: http://localhost:8000
    timeout_s: 10
  openai:
    model: gpt-4o-mini-tts
    voice: alloy
    api_key_env: OPENAI_API_KEY

Update ContextConfig → new TTSConfig:

type TTSConfig struct {
    Enabled     bool   `mapstructure:"enabled"`
    Engine      string `mapstructure:"engine"`
    OutputFmt   string `mapstructure:"output_format"`
    Voice       string `mapstructure:"voice"`
    SampleRate  int    `mapstructure:"sample_rate"`

    Kokoro struct {
        BaseURL   string `mapstructure:"base_url"`
        Timeout   int    `mapstructure:"timeout_s"`
    } `mapstructure:"kokoro"`

    OpenAI struct {
        Model      string `mapstructure:"model"`
        Voice      string `mapstructure:"voice"`
        APIKeyEnv  string `mapstructure:"api_key_env"`
    } `mapstructure:"openai"`
}

Add tests to ensure parsing.



2. TTSAdapter Interface

/internal/tts/adapter.go

type StreamChunk struct {
    Data []byte // raw wav bytes
    Err  error  // last chunk may carry error
}

type TTSAdapter interface {
    Synthesize(ctx context.Context, text string) ([]byte, error)
    Stream(ctx context.Context, text string) (<-chan StreamChunk, error)
}




3. Kokoro Adapter Spec (Primary)

/internal/tts/kokoro.go

3.1 Kokoro HTTP API Contract

Endpoint:

POST /tts
Content-Type: application/json

Input:

{
  "text": "Hello world",
  "voice": "default",
  "format": "wav"
}

Output:
	•	Non-streaming: full WAV buffer
	•	Streaming: Server-Sent Chunks or chunked HTTP body depending on configuration

We will assume chunked transfer for streaming (Kokoro supports it).



3.2 Non-streaming implementation

func (k *KokoroAdapter) Synthesize(ctx context.Context, text string) ([]byte, error)

Sends JSON body → receives full WAV → returns []byte.



3.3 Streaming implementation

func (k *KokoroAdapter) Stream(ctx context.Context, text string) (<-chan StreamChunk, error)

	•	Opens HTTP request
	•	Reads from resp.Body in 4KB chunks
	•	Sends StreamChunk{Data: buf} on channel
	•	On EOF: close channel
	•	If error: send StreamChunk{Err: err} then close channel



4. Mock Adapter

/internal/tts/mock.go

Used for tests:
	•	Returns 100ms delayed WAV tone
	•	Streaming: emits 5 fake chunks
	•	Allows deterministic test behavior



5. Optional Adapters (stubs only)

5.1 OpenAI TTS Adapter (stub, not fully implemented)

/internal/tts/openai.go

Implements:
	•	Synthesize (non-streaming)
	•	Stream returns error "streaming not supported yet"

5.2 Piper / XTTS Adapters (stubs)

We include files but mark not implemented:

/internal/tts/piper.go
/internal/tts/xtts.go



6. TTS Engine Factory

/internal/tts/factory.go

func NewAdapter(cfg config.TTSConfig) (TTSAdapter, error) {
    switch strings.ToLower(cfg.Engine) {
    case "kokoro":
        return NewKokoroAdapter(cfg), nil
    case "mock":
        return NewMockAdapter(cfg), nil
    case "openai":
        return NewOpenAIAdapter(cfg), nil
    case "piper":
        return NewPiperAdapter(cfg), nil
    default:
        return nil, fmt.Errorf("unknown TTS engine: %s", cfg.Engine)
    }
}




7. HTTP TTS Endpoint

Add to router:

POST /tts/text
Body:
{
  "text": "Hello",
  "stream": false
}

Returns:
	•	audio/wav body



8. WebSocket Streaming Endpoint

Path:

ws://host/tts/stream

Client → Server

{
  "text": "Hello traveler."
}

Server → Client stream of binary frames:

binary: <wav_chunk>
binary: <wav_chunk>
binary: <wav_chunk>

If error:

text: { "error": "..." }




9. Prompt → Executor → TTS Flow

This integrates with Phase 7 shaping.

Sequence Diagram

sequenceDiagram
    participant C as Client
    participant R as Router API
    participant E as Executor
    participant L as LLM Queue/Ollama
    participant S as TTS Adapter (Kokoro)

    C->>R: POST /npc/message { text }
    R->>E: Execute(text)
    E->>L: Prompt (shaped)
    L-->>E: Response text

    alt TTS Disabled
        E-->>R: Return text only
        R-->>C: JSON { text }
    else TTS Enabled
        E->>S: Synthesize(response_text)
        S-->>E: wav_bytes
        E-->>R: { text, wav }
        R-->>C: JSON + audio/wav
    end




10. WebSocket Flow Diagram

sequenceDiagram
    participant C as Client (WS)
    participant R as Router WS Handler
    participant E as Executor
    participant L as LLM
    participant S as TTS Engine (Stream)

    C->>R: WS Connect
    C->>R: { "text": "Hi" }
    R->>E: Execute(text)
    E->>L: Prompt
    L-->>E: Response text
    E->>S: Stream(response_text)

    loop chunks
        S-->>E: wav_chunk
        E-->>R: wav_chunk
        R-->>C: binary_frame(chunk)
    end

    R-->>C: text_frame { done: true }




11. Go Package Layout

/internal/tts/
    adapter.go
    kokoro.go
    mock.go
    openai.go
    piper.go
    xtts.go
    factory.go

Router / Handlers:

/internal/server/http_tts.go
/internal/server/ws_tts.go

Main wiring:

cmd/asterine-router/main.go




12. Executor Changes

Executor gains:

type Executor struct {
    llm LLMClient
    shaper *contextshaper.Shaper
    tts tts.TTSAdapter // optional
}

On LLM completion:

if e.tts != nil && cfg.TTS.Enabled {
    audio, err := e.tts.Synthesize(ctx, llmResp.Text)
    resp.Audio = audio
}

Streaming will be in WS handler, not executor.



13. Tests

Unit Tests
	•	KokoroAdapter:
	•	mocks HTTP server
	•	chunked streaming
	•	error propagation
	•	MockAdapter:
	•	deterministic audio
	•	Factory:
	•	loads correct engine from config
	•	WS handler:
	•	sends binary frames
	•	error handling
	•	HTTP handler:
	•	correct audio/wav headers

Integration Tests
	•	Full message → LLM → WAV
	•	Streamed conversation producing chunks
	•	Config selecting different engines



14. Performance Requirements
	•	WAV chunk latency: < 25ms per chunk
	•	Full synthesis timeout configurable
	•	Router must not block LLM queue:
	•	TTS occurs after LLM completes
	•	WebSocket streaming happens in goroutine



15. router.yaml (complete section)

tts:
  enabled: true
  engine: kokoro
  output_format: wav
  voice: "fi_default"
  sample_rate: 24000

  kokoro:
    base_url: http://localhost:8000
    timeout_s: 10

  openai:
    model: gpt-4o-mini-tts
    voice: alloy
    api_key_env: OPENAI_API_KEY




16. Appendix: Mermaid — Package Interaction

graph TD

A[Executor] --> B[LLM Client]
A --> C[TTS Adapter]

C --> C1[Kokoro Adapter]
C --> C2[Mock Adapter]
C --> C3[OpenAI Adapter]
C --> C4[Piper Adapter]




17. Phase 8 Deliverables Summary

You will deliver:
	•	TTS adapter layer (engine-agnostic)
	•	Kokoro engine implementation (full streaming)
	•	Router + WS + HTTP endpoints
	•	Wiring into main
	•	Optional OpenAI/piper stubs
	•	WAV-first architecture
	•	Tests + integration coverage

After Phase 8:
	•	NPC chat will speak
	•	WS clients will receive live audio
	•	Architecture will support drop-in future TTS engines


---

## 18. Implementation Task List

**Status:** Planning  
**Phase:** 8 of 10  
**Depends On:** Phase 7 (Context Shaping) ✅  
**Estimated Effort:** Large (5-7 days)

### Important directive
Invariant: All TTS adapters MUST be stateless, concurrency-safe, and free of shared mutable state. Each request must operate independently, using only local variables. No adapter may cache or reuse buffers unless protected by synchronization primitives.


### Step 1: Update Configuration ⏳
**Files:** `/internal/config/config.go`, `/router.yaml`, `/testdata/test_router.yaml`

- [ ] Update existing `TTSConfig` struct with Phase 8 fields:
  ```go
  type TTSConfig struct {
      Enabled      bool   `mapstructure:"enabled"`
      Engine       string `mapstructure:"engine"`       // "kokoro" | "openai" | "piper" | "mock"
      OutputFormat string `mapstructure:"output_format"` // "wav", "pcm", "mp3"
      Voice        string `mapstructure:"voice"`
      SampleRate   int    `mapstructure:"sample_rate"`
      
      Kokoro struct {
          BaseURL   string `mapstructure:"base_url"`
          TimeoutS  int    `mapstructure:"timeout_s"`
      } `mapstructure:"kokoro"`
      
      OpenAI struct {
          Model     string `mapstructure:"model"`
          Voice     string `mapstructure:"voice"`
          APIKeyEnv string `mapstructure:"api_key_env"`
      } `mapstructure:"openai"`
  }
  ```
- [ ] Remove old TTS config fields (Endpoint, TimeoutMs, Format, ChunkSize)
- [ ] Update `/router.yaml` with new TTS configuration:
  ```yaml
  tts:
    enabled: true
    engine: kokoro
    output_format: wav
    voice: fi_default
    sample_rate: 24000
    kokoro:
      base_url: http://localhost:8000
      timeout_s: 10
    openai:
      model: gpt-4o-mini-tts
      voice: alloy
      api_key_env: OPENAI_API_KEY
  ```
- [ ] Update `/testdata/test_router.yaml` with test TTS config
- [ ] Update `/internal/config/config_test.go` to verify new TTS fields
- [ ] Run config tests: `devbox run go test ./internal/config`

**Acceptance:** Configuration supports adapter-based TTS with engine selection

---

### Step 2: Create TTS Adapter Interface ⏳
**Files:** `/internal/tts/adapter.go` (new)

- [ ] Create `/internal/tts/adapter.go` with core types:
  ```go
  type StreamChunk struct {
      Data []byte // raw WAV bytes
      Err  error  // last chunk may carry error
  }
  
  type TTSAdapter interface {
      Synthesize(ctx context.Context, text string) ([]byte, error)
      Stream(ctx context.Context, text string) (<-chan StreamChunk, error)
  }
  ```
- [ ] Add package documentation explaining adapter pattern
- [ ] Document WAV-first architecture decision
- [ ] Note: No transcoding in Phase 8 (WAV only)

**Acceptance:** TTSAdapter interface defined for engine-agnostic TTS

---

### Step 3: Implement Mock Adapter ⏳
**Files:** `/internal/tts/mock.go`, `/internal/tts/mock_test.go` (new)

- [ ] Create `/internal/tts/mock.go`:
  ```go
  type MockAdapter struct {
      cfg config.TTSConfig
  }
  
  func NewMockAdapter(cfg config.TTSConfig) *MockAdapter
  ```
- [ ] Implement `Synthesize()` - return minimal valid WAV header + 100ms silence
- [ ] Implement `Stream()` - emit 5 fake WAV chunks with 20ms delay between
- [ ] Generate deterministic WAV data for reproducible tests
- [ ] Create `/internal/tts/mock_test.go`:
  - [ ] Test Synthesize returns valid WAV
  - [ ] Test Stream emits expected number of chunks
  - [ ] Test Stream respects context cancellation
  - [ ] Test error handling

**Acceptance:** Mock adapter provides deterministic test behavior

---

### Step 4: Implement Kokoro Adapter (Primary) ⏳
**Files:** `/internal/tts/kokoro.go`, `/internal/tts/kokoro_test.go` (new)

#### 4.1: Non-streaming Implementation
- [ ] Create `/internal/tts/kokoro.go`:
  ```go
  type KokoroAdapter struct {
      cfg    config.TTSConfig
      client *http.Client
  }
  
  func NewKokoroAdapter(cfg config.TTSConfig) *KokoroAdapter
  ```
- [ ] Implement `Synthesize()`:
  - [ ] Build JSON request: `{"text": text, "voice": cfg.Voice, "format": "wav"}`
  - [ ] POST to `{baseURL}/tts` with timeout
  - [ ] Read full response body
  - [ ] Validate WAV header (basic check)
  - [ ] Return WAV bytes
  - [ ] Handle HTTP errors (timeout, 404, 500)

#### 4.2: Streaming Implementation
- [ ] Implement `Stream()`:
  - [ ] Open HTTP POST with same JSON body
  - [ ] Spawn goroutine to read resp.Body in 4KB chunks
  - [ ] Send `StreamChunk{Data: buf}` on channel
  - [ ] On EOF: close channel
  - [ ] On error: send `StreamChunk{Err: err}` then close
  - [ ] Respect context cancellation
- [ ] Add typed errors:
  ```go
  var (
      ErrKokoroTimeout    = errors.New("kokoro tts timeout")
      ErrKokoroUnavailable = errors.New("kokoro service unavailable")
      ErrInvalidWAV       = errors.New("invalid wav response")
  )
  ```

#### 4.3: Tests
- [ ] Create `/internal/tts/kokoro_test.go`:
  - [ ] Mock HTTP server with chunked WAV response
  - [ ] Test Synthesize success path
  - [ ] Test Synthesize with 500 error
  - [ ] Test Synthesize timeout
  - [ ] Test Stream emits multiple chunks
  - [ ] Test Stream handles large responses (>1MB)
  - [ ] Test Stream context cancellation mid-stream
  - [ ] Test error propagation in final chunk

**Acceptance:** Kokoro adapter implements full streaming WAV synthesis

---

### Step 5: Implement OpenAI Adapter (Stub) ⏳
**Files:** `/internal/tts/openai.go` (new)

- [ ] Create `/internal/tts/openai.go`:
  ```go
  type OpenAIAdapter struct {
      cfg config.TTSConfig
  }
  
  func NewOpenAIAdapter(cfg config.TTSConfig) *OpenAIAdapter
  ```
- [ ] Implement `Synthesize()`:
  - [ ] Read API key from env var (cfg.OpenAI.APIKeyEnv)
  - [ ] POST to OpenAI TTS endpoint with model/voice
  - [ ] Return audio bytes
  - [ ] Mark as "basic implementation, not fully tested"
- [ ] Implement `Stream()`:
  ```go
  return nil, errors.New("streaming not supported for OpenAI adapter in Phase 8")
  ```
- [ ] Document: Full implementation deferred to future phase

**Acceptance:** OpenAI adapter stub allows non-streaming synthesis

---

### Step 6: Implement Piper/XTTS Stubs ⏳
**Files:** `/internal/tts/piper.go`, `/internal/tts/xtts.go` (new)

- [ ] Create `/internal/tts/piper.go`:
  ```go
  type PiperAdapter struct{}
  func NewPiperAdapter(cfg config.TTSConfig) *PiperAdapter
  func (p *PiperAdapter) Synthesize(ctx context.Context, text string) ([]byte, error) {
      return nil, errors.New("piper adapter not implemented in Phase 8")
  }
  func (p *PiperAdapter) Stream(ctx context.Context, text string) (<-chan StreamChunk, error) {
      return nil, errors.New("piper adapter not implemented in Phase 8")
  }
  ```
- [ ] Create `/internal/tts/xtts.go` with same stub structure
- [ ] Document: Placeholders for future expansion

**Acceptance:** Stub adapters prevent compilation errors, clear not-implemented errors

---

### Step 7: Create TTS Factory ⏳
**Files:** `/internal/tts/factory.go`, `/internal/tts/factory_test.go` (new)

- [ ] Create `/internal/tts/factory.go`:
  ```go
  func NewAdapter(cfg config.TTSConfig) (TTSAdapter, error) {
      switch strings.ToLower(cfg.Engine) {
      case "kokoro":
          return NewKokoroAdapter(cfg), nil
      case "mock":
          return NewMockAdapter(cfg), nil
      case "openai":
          return NewOpenAIAdapter(cfg), nil
      case "piper":
          return NewPiperAdapter(cfg), nil
      case "xtts":
          return NewXTTSAdapter(cfg), nil
      default:
          return nil, fmt.Errorf("unknown TTS engine: %s", cfg.Engine)
      }
  }
  ```
- [ ] Create `/internal/tts/factory_test.go`:
  - [ ] Test factory returns correct adapter for each engine
  - [ ] Test factory returns error for unknown engine
  - [ ] Test adapter receives correct config

**Acceptance:** Factory enables engine selection via configuration

---

### Step 8: Add HTTP TTS Endpoint ⏳
**Files:** `/internal/transport/http_tts.go` (new or update existing)

- [ ] Check if `/internal/server/` exists, otherwise use `/internal/transport/`
- [ ] Create HTTP handler for `POST /tts/text`:
  ```go
  type TTSRequest struct {
      Text   string `json:"text"`
      Stream bool   `json:"stream"` // ignored in HTTP, always non-streaming
  }
  ```
- [ ] Implementation:
  - [ ] Parse JSON request body
  - [ ] Validate text (max length, non-empty)
  - [ ] Call `ttsAdapter.Synthesize(ctx, req.Text)`
  - [ ] Set headers: `Content-Type: audio/wav`
  - [ ] Write WAV bytes to response
  - [ ] Handle errors with appropriate HTTP status codes
- [ ] Add tests:
  - [ ] Test successful synthesis
  - [ ] Test error responses (400, 500, 503)
  - [ ] Test Content-Type header
  - [ ] Test with mock adapter

**Acceptance:** HTTP endpoint returns WAV audio for text input

---

### Step 9: Add WebSocket TTS Endpoint ⏳
**Files:** `/internal/transport/ws_tts.go` (new)

- [ ] Create WebSocket handler for `/tts/stream`:
  ```go
  type WSTTSMessage struct {
      Text string `json:"text"`
  }
  ```
- [ ] Implementation:
  - [ ] Upgrade HTTP to WebSocket
  - [ ] Read text message from client
  - [ ] Call `ttsAdapter.Stream(ctx, msg.Text)`
  - [ ] Stream WAV chunks as binary frames:
    ```go
    for chunk := range chunkChan {
        if chunk.Err != nil {
            conn.WriteMessage(websocket.TextMessage, []byte(`{"error": "..."}`))
            break
        }
        conn.WriteMessage(websocket.BinaryMessage, chunk.Data)
    }
    ```
  - [ ] Send completion message: `{"done": true}`
  - [ ] Handle context cancellation
- [ ] Add tests:
  - [ ] Test binary frames received
  - [ ] Test multiple chunks
  - [ ] Test error handling
  - [ ] Test client disconnect mid-stream

**Acceptance:** WebSocket streams WAV chunks to client in real-time

---

### Step 10: Integrate TTS with Executor ⏳
**Files:** `/internal/executor/executor.go`

- [ ] Add TTS adapter to executor struct:
  ```go
  type executor struct {
      queue  *LLMQueue
      policy FallbackPolicy
      shaper *contextshaper.Shaper
      tts    tts.TTSAdapter // optional, may be nil
  }
  ```
- [ ] Update `New()` constructor to accept optional TTS adapter
- [ ] After LLM generation completes, optionally synthesize audio:
  ```go
  // After LLM response received
  var audioData []byte
  if e.tts != nil {
      audioData, err = e.tts.Synthesize(ctx, llmResponse)
      if err != nil {
          log.Printf("TTS synthesis failed: %v", err)
          // Don't fail the request, just skip audio
      }
  }
  ```
- [ ] Update `ExecuteRequest` to return both text and audio:
  - [ ] Option 1: Add callback for audio
  - [ ] Option 2: Return struct with `{Text string, Audio []byte}`
  - [ ] Decide based on existing callback pattern
- [ ] Update executor tests:
  - [ ] Test with nil TTS (no audio)
  - [ ] Test with mock TTS (audio generated)
  - [ ] Test TTS error doesn't fail LLM response

**Acceptance:** Executor optionally synthesizes audio after LLM generation

---

### Step 11: Wire TTS in main.go ⏳
**Files:** `/cmd/asterine-router/main.go`

- [ ] Initialize TTS adapter after config load:
  ```go
  var ttsAdapter tts.TTSAdapter
  if cfg.TTS.Enabled {
      adapter, err := tts.NewAdapter(cfg.TTS)
      if err != nil {
          log.Fatalf("Failed to initialize TTS adapter: %v", err)
      }
      ttsAdapter = adapter
      log.Printf("TTS initialized (engine: %s, format: %s, sample_rate: %d)",
          cfg.TTS.Engine, cfg.TTS.OutputFormat, cfg.TTS.SampleRate)
  } else {
      log.Println("TTS disabled")
  }
  ```
- [ ] Pass TTS adapter to executor:
  ```go
  exec := executor.New(queue, policy, shaper, ttsAdapter)
  ```
- [ ] Register HTTP TTS endpoint:
  ```go
  http.HandleFunc("/tts/text", httpTTSHandler(ttsAdapter))
  ```
- [ ] Register WebSocket TTS endpoint:
  ```go
  http.HandleFunc("/tts/stream", wsTTSHandler(ttsAdapter))
  ```
- [ ] Add health check log for TTS service (if Kokoro):
  ```go
  if cfg.TTS.Engine == "kokoro" {
      // Optional: ping Kokoro /health endpoint
  }
  ```

**Acceptance:** Server initializes with TTS adapter and exposes endpoints

---

### Step 12: Update Transport Layer for Audio Response ⏳
**Files:** `/internal/transport/http.go`, `/internal/transport/ws.go`

- [ ] Update HTTP `/v1/interact` response to include audio:
  ```go
  type InteractResponse struct {
      Text     string `json:"text"`
      AudioURL string `json:"audio_url,omitempty"` // if audio generated
  }
  ```
- [ ] Save audio to `/audio/{session_id}_{timestamp}.wav`
- [ ] Return audio URL in response
- [ ] Update WebSocket handler to stream audio chunks after text:
  ```go
  // After LLM streaming completes
  if audioData != nil {
      conn.WriteMessage(websocket.BinaryMessage, audioData)
  }
  conn.WriteMessage(websocket.TextMessage, []byte(`{"type":"interact.done"}`))
  ```
- [ ] Update transport tests for audio responses

**Acceptance:** HTTP and WebSocket handlers support audio output

---

### Step 13: Remove Old TTS Package ⏳
**Files:** `/internal/tts/` (existing old implementation)

- [ ] **CRITICAL:** Check if old TTS package conflicts with new adapter structure
- [ ] If `/internal/tts/tts.go` exists with old implementation:
  - [ ] Rename to `/internal/tts/legacy.go` temporarily
  - [ ] Or delete entirely after verifying new implementation works
- [ ] Update any imports from old TTS package
- [ ] Run all tests to ensure no breakage

**Acceptance:** Old TTS implementation removed without breaking existing code

---

### Step 14: Integration Testing ⏳
**Files:** `/internal/tts/integration_test.go` (new)

- [ ] Create integration tests:
  - [ ] **Full flow:** User message → LLM → TTS → WAV
  - [ ] **HTTP endpoint:** POST to `/tts/text` returns valid WAV
  - [ ] **WebSocket endpoint:** Streaming chunks received
  - [ ] **Engine selection:** Config switches between mock/kokoro
  - [ ] **Error handling:** TTS failure doesn't break LLM response
  - [ ] **Large text:** > 500 characters synthesizes correctly
  - [ ] **Concurrent requests:** Multiple TTS requests don't block each other
- [ ] Use mock adapter for deterministic tests
- [ ] Document: Kokoro integration tests require running Kokoro service

**Acceptance:** Integration tests verify end-to-end TTS functionality

---

### Step 15: Performance Validation ⏳
**Files:** `/internal/tts/benchmark_test.go` (new)

- [ ] Create benchmarks:
  ```go
  BenchmarkKokoroSynthesize_Short     // < 50 chars
  BenchmarkKokoroSynthesize_Medium    // 100-200 chars
  BenchmarkKokoroSynthesize_Long      // > 500 chars
  BenchmarkKokoroStream_Chunking      // measure chunk latency
  BenchmarkMockAdapter_Overhead       // ensure mock is fast
  ```
- [ ] Run benchmarks: `devbox run go test ./internal/tts -bench=. -benchmem`
- [ ] Verify performance targets:
  - [ ] WAV chunk latency < 25ms per chunk
  - [ ] Full synthesis completes within timeout
  - [ ] No memory leaks in streaming (check with `-benchmem`)
- [ ] Profile if performance issues found: `go test -cpuprofile=cpu.prof -bench=.`

**Acceptance:** TTS performance meets < 25ms chunk latency target

---

### Step 16: Documentation ⏳
**Files:** `AGENTS.md`, package docs, inline comments

- [ ] Update `AGENTS.md` with TTS section:
  - [ ] Adapter pattern explanation
  - [ ] Engine selection (kokoro, mock, openai, piper, xtts)
  - [ ] WAV-first architecture decision
  - [ ] Configuration examples
  - [ ] Future work (mp3 transcoding, streaming improvements)
- [ ] Add package documentation to `/internal/tts/doc.go`:
  ```go
  // Package tts provides engine-agnostic text-to-speech synthesis.
  // 
  // Supported engines:
  //   - Kokoro (local, streaming, primary)
  //   - Mock (testing)
  //   - OpenAI (non-streaming stub)
  //   - Piper (stub, not implemented)
  //   - XTTS (stub, not implemented)
  //
  // All adapters output WAV format in Phase 8.
  ```
- [ ] Document all exported types and functions with GoDoc comments
- [ ] Add examples for using TTS adapters

**Acceptance:** Phase 8 TTS implementation is well-documented

---

### Step 17: Full Test Suite & Commit ⏳
**Files:** All Phase 8 files

- [ ] Run full test suite: `devbox run go test ./...`
- [ ] Verify all existing tests still pass (90+ from Phase 7)
- [ ] Verify new tests pass (expect 20+ new TTS tests)
- [ ] Run linter: `just lint` (if available)
- [ ] Run formatter: `just fmt`
- [ ] Build server: `devbox run go build ./cmd/asterine-router`
- [ ] Manual smoke test:
  - [ ] Start Kokoro service (if available): `docker run -p 8000:8000 kokoro-tts`
  - [ ] Start Asterine server
  - [ ] Test HTTP TTS: `curl -X POST http://localhost:8080/tts/text -d '{"text":"Hello"}'  > test.wav`
  - [ ] Test WebSocket TTS: `wscat -c ws://localhost:8080/tts/stream`
  - [ ] Verify WAV files playable: `ffplay test.wav`
- [ ] Commit Phase 8:
  ```
  git add -A
  git commit -m "feat(phase8): Implement adapter-based TTS pipeline

  Add engine-agnostic TTS layer with Kokoro as primary engine:
  - TTSAdapter interface (Synthesize, Stream)
  - Kokoro adapter with full streaming support
  - Mock adapter for deterministic testing
  - OpenAI/Piper/XTTS stubs for future expansion
  - Factory pattern for engine selection
  
  Endpoints:
  - HTTP POST /tts/text (non-streaming WAV)
  - WebSocket /tts/stream (streaming WAV chunks)
  
  Integration:
  - Executor optionally synthesizes audio after LLM
  - Transport layer returns audio URLs or streams chunks
  - Configuration-driven engine selection
  
  Architecture:
  - WAV-first design (no transcoding in Phase 8)
  - Streaming-first with chunked transfer
  - Local-first (Kokoro default)
  - No global state, adapter pattern
  
  Tests:
  - 20+ new TTS tests (mock, kokoro, factory, endpoints)
  - Integration tests (full LLM→TTS flow)
  - Performance benchmarks (< 25ms chunk latency verified)
  
  Configuration:
  - New TTS config structure (engine, output_format, voice, sample_rate)
  - Kokoro/OpenAI-specific settings
  - Backward compatible (TTS can be disabled)
  
  Phase 8 complete: NPC chat now speaks via WAV streaming"
  ```

**Acceptance:** Phase 8 committed, all tests passing, TTS operational

---

## 19. Success Criteria

Phase 8 is complete when:

- [ ] TTSAdapter interface supports both Synthesize and Stream
- [ ] Kokoro adapter implements full streaming WAV synthesis
- [ ] Mock adapter provides deterministic test behavior
- [ ] OpenAI adapter stub supports basic synthesis
- [ ] Factory selects correct engine from configuration
- [ ] HTTP endpoint `/tts/text` returns WAV audio
- [ ] WebSocket endpoint `/tts/stream` streams WAV chunks
- [ ] Executor optionally generates audio after LLM response
- [ ] Transport layer includes audio in responses
- [ ] All tests pass (110+ tests total)
- [ ] Performance < 25ms chunk latency
- [ ] Documentation covers adapter pattern and usage
- [ ] Server starts with TTS enabled/disabled based on config

---

## 20. Known Limitations (Intentional Deferrals)

1. **WAV-only output format**
   - **Future:** Add mp3/opus transcoding for bandwidth optimization
   - **Impact:** Larger payload sizes, acceptable for Phase 8

2. **OpenAI adapter is stub**
   - **Future:** Full implementation with error handling and streaming
   - **Impact:** Limited to Kokoro for production use in Phase 8

3. **Piper/XTTS not implemented**
   - **Future:** Add when local alternatives needed
   - **Impact:** Kokoro is only local option in Phase 8

4. **No voice selection UI**
   - **Future:** API to list available voices per engine
   - **Impact:** Voice configured statically in router.yaml

5. **No audio caching**
   - **Future:** Cache common phrases/responses
   - **Impact:** Every synthesis hits TTS service

6. **No SSML support**
   - **Future:** Pass SSML tags for prosody control
   - **Impact:** Limited voice modulation control

---

## 21. Dependencies

**Requires (from previous phases):**
- ✅ Phase 6: Ollama client, LLM queue, executor framework
- ✅ Phase 7: Context shaping (provides shaped prompts for TTS)

**Provides (for future phases):**
- ⏳ Phase 9: Audio+text multimodal responses
- ⏳ Phase 10: Production deployment with TTS scaling

**External dependencies:**
- Kokoro FastAPI service (default engine)
- Optional: OpenAI API key for OpenAI TTS

---

## 22. Estimated Timeline

- **Step 1:** Configuration updates (2-3 hours)
- **Step 2:** TTSAdapter interface (1 hour)
- **Step 3:** Mock adapter (2-3 hours)
- **Step 4:** Kokoro adapter (8-10 hours)
- **Step 5:** OpenAI adapter stub (2-3 hours)
- **Step 6:** Piper/XTTS stubs (1 hour)
- **Step 7:** TTS factory (2 hours)
- **Step 8:** HTTP TTS endpoint (3-4 hours)
- **Step 9:** WebSocket TTS endpoint (4-5 hours)
- **Step 10:** Executor integration (3-4 hours)
- **Step 11:** main.go wiring (2-3 hours)
- **Step 12:** Transport layer updates (3-4 hours)
- **Step 13:** Remove old TTS (1-2 hours)
- **Step 14:** Integration testing (4-6 hours)
- **Step 15:** Performance validation (2-3 hours)
- **Step 16:** Documentation (3-4 hours)
- **Step 17:** Full test suite & commit (2-3 hours)

**Total:** 45-63 hours (5-7 days for focused implementation)

---

## 23. Risk Mitigation

**Risk:** Kokoro service unavailable during development
- **Mitigation:** Use mock adapter for all tests, Kokoro optional
- **Validation:** All tests pass with engine=mock

**Risk:** WAV format too large for production
- **Mitigation:** Document issue, plan mp3 transcoding for Phase 9
- **Validation:** Measure payload sizes in integration tests

**Risk:** Streaming chunks arrive out of order
- **Mitigation:** Use buffered channels, sequential write to WebSocket
- **Validation:** Integration test verifies chunk order

**Risk:** TTS timeout blocks LLM responses
- **Mitigation:** TTS failure only logs warning, doesn't fail request
- **Validation:** Test TTS timeout doesn't propagate error

**Risk:** Memory leak in streaming
- **Mitigation:** Close channels properly, use defer for cleanup
- **Validation:** Run benchmarks with `-benchmem`, check allocations

---

**Phase 8 task list ready for implementation.**
