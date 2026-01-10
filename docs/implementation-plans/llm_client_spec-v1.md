phase6-llm-client-and-queue-spec.md

No extra fluff. No roleplay bleed. Just the architecture doc written in your house style.

PHASE 6 — LLM Client + Global Work Queue Specification

Status: Draft for Implementation
Owner: Runtime Architecture (FIO / NPC Service)
Scope: Introduce a streaming LLM client (Ollama), typed error handling, and a global serialized work queue to safely handle concurrent sessions.


1. Overview

Phase 6 brings the NPC Service online with real LLM output by introducing:
	•	A minimal, testable LLM interface
	•	A concrete OllamaClient implementation
	•	A global LLM work queue to serialize model access
	•	Typed errors for integration with the Executor’s fallback rules
	•	End-to-end streaming support

Ollama enforces exclusive access to a model during generation. Without a queue, concurrent requests would block or fail unpredictably.
This phase prevents that by adding a controlled, observable queue layer.


2. Package Layout

internal/
  llm/
    client.go            # interface + request/response types
    types.go             # shared low-level types
    ollama/
        client.go        # SSE streaming client
        sse_parser.go    # long-line tolerant SSE parser
        errors.go        # typed error definitions
  executor/
    queue.go             # global LLM queue
    task.go              # LLM task definition

Transport, router, and brain remain unchanged aside from wiring.


3. LLM Interface

internal/llm/client.go

package llm

type DeltaCallback func(delta string) error

type GenerateRequest struct {
    Ctx      context.Context
    Persona  registry.Persona
    Session  npc.SessionContext
    Target   router.ModelTarget
    Prompt   string
}

type Client interface {
    Generate(req GenerateRequest, cb DeltaCallback) error
}

Requirements
	•	Must support streaming via callback
	•	Must cleanly surface timeouts, network errors, model missing
	•	Must cancel immediately on context cancellation


4. Ollama Client Specification

POST /api/generate
Content-Type: application/json
Accept: text/event-stream

Payload

{
  "model": "qwen2.5:7b",
  "prompt": "<compiled prompt>",
  "stream": true
}



4.1 SSE Format

Ollama emits lines like:

data: {"response":"Hel","done":false}
data: {"response":"lo","done":false}
data: {"done":true}

Requirements
	•	Use bufio.Reader, not Scanner (Scanner hard-caps at 64KB)
	•	Parse incrementally
	•	Emit each "response" via callback
	•	Stop when "done":true


4.2 Typed Error Model

internal/llm/ollama/errors.go

var (
    ErrTimeout      = errors.New("llm timeout")
    ErrNetwork      = errors.New("llm network error")
    ErrServer       = errors.New("llm server error")
    ErrModelMissing = errors.New("llm model not loaded")
)

Error Mappings

Scenario	Error Returned
context.DeadlineExceeded	ErrTimeout
Parent context canceled	raw context error
ECONNRESET / io errors	ErrNetwork
HTTP 500 / 503	ErrServer
HTTP 404 “model not found”	ErrModelMissing
JSON parsing failure	ErrServer

Timeout must detect if child context ended (model stall) vs parent cancellation.


5. Global LLM Work Queue

Ollama allows one active generation per model.
To guarantee correctness, introduce a single global queue with one worker.

5.1 Task Definition

type LLMTask struct {
    Req      llm.GenerateRequest
    Callback llm.DeltaCallback
    ResultCh chan error
}



5.2 Queue Implementation

type LLMQueue struct {
    tasks chan *LLMTask
}

func NewQueue(size int) *LLMQueue {
    return &LLMQueue{tasks: make(chan *LLMTask, size)}
}



5.3 Worker Loop

func (q *LLMQueue) Start(client llm.Client) {
    go func() {
        for task := range q.tasks {
            err := client.Generate(task.Req, task.Callback)
            task.ResultCh <- err
        }
    }()
}



5.4 Enqueueing

select {
case q.tasks <- task:
    return <-task.ResultCh
default:
    return ErrQueueFull
}

Queue Behavior Guarantees
	•	FIFO ordering
	•	No concurrent requests hitting Ollama
	•	Predictable latency and timeouts
	•	Executor remains agnostic to model concurrency limitations


6. Executor Integration

Executor no longer calls llm.Client directly — it uses the queue.

resultCh := make(chan error, 1)
task := &LLMTask{Req: req, Callback: cb, ResultCh: resultCh}

if !enqueue() { return ErrQueueFull }

return <-resultCh

No policy changes from Phase 5.


7. Testing Requirements

7.1 Ollama Client Unit Tests

Use httptest.NewServer.
	•	✔ Streams multiple chunks
	•	✔ Handles large single SSE lines (>64KB)
	•	✔ Handles malformed SSE data
	•	✔ Surfaces ErrModelMissing (404)
	•	✔ Surfaces ErrServer (500)
	•	✔ Surfaces ErrNetwork on disconnect
	•	✔ Detects model timeout (child ctx)
	•	✔ Distinguishes parent cancellation
	•	✔ Aborts on callback error


7.2 Queue Unit Tests
	•	✔ Single task completes
	•	✔ Multiple tasks complete in order
	•	✔ Queue full → ErrQueueFull
	•	✔ Context canceled before start
	•	✔ Worker panics safely (recover)
	•	✔ Executor receives correct errors


7.3 Integration Tests (Basic)

Using stub client:
	•	✔ Executor → Queue → Client path works
	•	✔ Streaming callback → Transport handler
	•	✔ Error propagation works end-to-end

Full routing logic remains Phase 7 (multi-model fallback integration test).


8. Wiring (main.go)

ollamaClient := ollama.NewClient(cfg.LLM)
queue := executor.NewQueue(cfg.LLM.QueueSize)
queue.Start(ollamaClient)

exec := executor.New(queue)

Transport handlers are unchanged except constructor signature.


9. Out of Scope for Phase 6
	•	Multi-model fallback (already implemented in Phase 5)
	•	Multi-worker intelligent scheduling
	•	Persistent model warm pool
	•	GPU/VRAM-aware routing
	•	Hybrid-cloud execution (Ollama + Anthropic/OpenAI)


10. Definition of Done

✔ LLM client interface exists
✔ Ollama client implemented
✔ Streaming SSE fully supported
✔ Typed error hierarchy
✔ Global work queue built + wired
✔ Executor uses queue
✔ Brain unchanged (already uses Executor input)
✔ Full unit test suite
✔ Basic integration tests pass
✔ No regressions in all existing tests
✔ Ready for Phase 7 (router-driven multi-model planning)


11. Appendix — LLM Flow Diagram

11.1 Mermaid Sequence Diagram

```mermaid
sequenceDiagram
    autonumber

    participant T as Transport<br/>(HTTP/WS Handler)
    participant E as Executor
    participant Q as LLM Queue
    participant W as Queue Worker
    participant C as LLM Client<br/>(OllamaClient)
    participant O as Ollama Server

    T->>E: Execute(request, callback)
    Note right of E: Prepare wrapped<br/>DeltaCallback<br/>+ routing plan
    E->>Q: Enqueue(LLMTask)
    alt Queue Full
        Q-->>E: ErrQueueFull
        E-->>T: Return error
        return
    end

    Q->>W: Deliver task (FIFO)
    Note right of W: Worker goroutine<br/>processes tasks sequentially

    W->>C: Generate(req, wrappedCallback)
    Note right of C: Build JSON payload<br/>POST /api/generate<br/>Accept: text/event-stream

    C->>O: POST /api/generate<br/>stream=true
    O-->>C: HTTP 200 + SSE stream

    loop SSE Chunks
        O-->>C: data: {"response":"...","done":false}
        C->>E: cb(delta)
        E->>T: Stream text to client
    end

    O-->>C: data: {"done":true}
    C-->>W: nil (success)

    W-->>Q: Send result via task.ResultCh
    Q-->>E: Receive final result
    E-->>T: Complete request
```


11.2 Diagram Explanation (Line-by-Line)

This appendix explains each step in the diagram for future maintainers, contributors, or the unfortunate future-you who has to revisit the architecture in six months while sleep-deprived.


1–3. Transport Layer Initiates Execution

Transport (http.go or ws.go) calls:

executor.Execute(request)

Executor wraps the callback, gathers persona, session, and model target(s).


4–8. Executor Enqueues the Task

Executor prepares:
	•	GenerateRequest
	•	DeltaCallback
	•	LLMTask{Req, Callback, ResultCh}

Then sends it into the global queue:

queue.Enqueue(task)

If queue is full → error immediately returned.


9–11. Queue Worker Receives FIFO Task

The queue has a single worker goroutine:

for task := range q.tasks { ... }

This ensures Ollama isn’t hammered by parallel requests.

Worker writes the result to task.ResultCh when done.


12–15. Worker Invokes the Concrete LLM Client

Worker calls the interface:

llmClient.Generate(req, cb)

OllamaClient:
	•	Prepares JSON body
	•	POSTs to /api/generate
	•	Sets Accept: text/event-stream
	•	Streams responses via a robust SSE handler


16–20. Ollama Streams SSE Chunks

Ollama sends:

data: {"response":"He","done":false}
data: {"response":"llo","done":false}

Each chunk triggers:

cb(delta)

Executor forwards deltas → Transport → WebSocket/HTTP stream → User.

This is the core streaming path.


21. Completion Signal

When Ollama emits:

data: {"done":true}

The client returns nil.

Worker sends the result through:

task.ResultCh <- nil



22–23. Executor Completes Control Flow

Executor receives:
	•	nil → success
	•	or an error (typed)

Then returns control to transport.

Transport sends the final JSON payload (HTTP) or closes the WS stream cleanly.


11.3 Summary for Future Work

This diagram + appendix serves as the foundation for:
	•	Phase 7: Router-based multi-model sequencing
	•	Phase 8: TTS pipelining upgrades
	•	Phase 9: Advanced executor features (parallel lookahead, warm pools, token budgets)

The architecture is stable, modular, and ready to expand.
