package executor

import (
	"errors"
	"log"

	"npc_service/internal/llm"
)

// Queue behavior errors
var (
	ErrQueueFull = errors.New("llm queue full")
)

// LLMQueue serializes LLM requests to prevent concurrent access to Ollama.
// Ollama allows only one active generation per model, so we use a single-worker queue.
type LLMQueue struct {
	tasks chan *LLMTask
}

// NewQueue creates a new LLM queue with the specified buffer size.
func NewQueue(size int) *LLMQueue {
	return &LLMQueue{
		tasks: make(chan *LLMTask, size),
	}
}

// Start begins the worker goroutine that processes tasks sequentially.
// The worker continues until the queue is closed.
func (q *LLMQueue) Start(client llm.Client) {
	go func() {
		// Recover from panics to prevent crashing the entire service
		defer func() {
			if r := recover(); r != nil {
				log.Printf("LLM queue worker panic (recovered): %v", r)
			}
		}()

		for task := range q.tasks {
			// Process task sequentially
			err := client.Generate(task.Req, task.Callback)

			// Send result back to caller
			task.ResultCh <- err
		}
	}()
}

// Enqueue adds a task to the queue and blocks until it completes.
// Returns ErrQueueFull if the queue is at capacity (non-blocking check).
func (q *LLMQueue) Enqueue(task *LLMTask) error {
	// Non-blocking enqueue
	select {
	case q.tasks <- task:
		// Task queued - wait for result
		return <-task.ResultCh
	default:
		// Queue full
		return ErrQueueFull
	}
}
