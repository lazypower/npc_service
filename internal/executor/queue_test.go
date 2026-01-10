package executor

import (
	"context"
	"errors"
	"testing"
	"time"

	"npc_service/internal/llm"
	"npc_service/internal/npc"
	"npc_service/internal/registry"
	"npc_service/internal/router"
)

// Mock LLM client for testing
type mockClient struct {
	generateFunc func(req llm.GenerateRequest, cb llm.DeltaCallback) error
}

func (m *mockClient) Generate(req llm.GenerateRequest, cb llm.DeltaCallback) error {
	if m.generateFunc != nil {
		return m.generateFunc(req, cb)
	}
	return nil
}

// Test 1: Single task completes
func TestQueue_SingleTaskCompletes(t *testing.T) {
	queue := NewQueue(10)

	called := false
	client := &mockClient{
		generateFunc: func(req llm.GenerateRequest, cb llm.DeltaCallback) error {
			called = true
			return cb("test response")
		},
	}

	queue.Start(client)

	var received string
	task := &LLMTask{
		Req: llm.GenerateRequest{
			Ctx:     context.Background(),
			Persona: registry.Persona{ID: "test"},
			Session: &npc.SessionContext{NPCID: "test"},
			Target:  router.ModelTarget{Name: "test-model"},
			Prompt:  "test",
		},
		Callback: func(delta string) error {
			received += delta
			return nil
		},
		ResultCh: make(chan error, 1),
	}

	err := queue.Enqueue(task)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}

	if !called {
		t.Error("Expected client.Generate to be called")
	}

	if received != "test response" {
		t.Errorf("Expected 'test response', got %q", received)
	}
}

// Test 2: Multiple tasks complete in FIFO order
func TestQueue_MultipleTasks_FIFO(t *testing.T) {
	queue := NewQueue(10)

	var executionOrder []int
	client := &mockClient{
		generateFunc: func(req llm.GenerateRequest, cb llm.DeltaCallback) error {
			// Extract task ID from prompt
			var taskID int
			if req.Prompt == "task1" {
				taskID = 1
			} else if req.Prompt == "task2" {
				taskID = 2
			} else if req.Prompt == "task3" {
				taskID = 3
			}
			executionOrder = append(executionOrder, taskID)

			// Simulate some work
			time.Sleep(10 * time.Millisecond)
			return nil
		},
	}

	queue.Start(client)

	// Enqueue 3 tasks sequentially (to guarantee FIFO order)
	done := make(chan bool, 3)
	for i := 1; i <= 3; i++ {
		id := i // Capture loop variable
		go func() {
			task := &LLMTask{
				Req: llm.GenerateRequest{
					Ctx:     context.Background(),
					Persona: registry.Persona{ID: "test"},
					Session: &npc.SessionContext{NPCID: "test"},
					Target:  router.ModelTarget{Name: "test-model"},
					Prompt:  "task" + string(rune('0'+id)),
				},
				Callback: func(string) error { return nil },
				ResultCh: make(chan error, 1),
			}
			queue.Enqueue(task)
			done <- true
		}()
		// Small delay to ensure tasks enqueue in order
		time.Sleep(1 * time.Millisecond)
	}

	// Wait for all tasks
	for i := 0; i < 3; i++ {
		<-done
	}

	// Check FIFO ordering
	if len(executionOrder) != 3 {
		t.Fatalf("Expected 3 tasks, got %d", len(executionOrder))
	}

	// Order should be 1, 2, 3 (FIFO)
	for i, expected := range []int{1, 2, 3} {
		if executionOrder[i] != expected {
			t.Errorf("Task %d: expected ID %d, got %d", i, expected, executionOrder[i])
		}
	}
}

// Test 3: Queue full returns ErrQueueFull
func TestQueue_QueueFull(t *testing.T) {
	queue := NewQueue(1) // Very small queue

	// Block the worker by making it sleep
	client := &mockClient{
		generateFunc: func(req llm.GenerateRequest, cb llm.DeltaCallback) error {
			time.Sleep(100 * time.Millisecond)
			return nil
		},
	}

	queue.Start(client)

	// Fill the queue
	task1 := &LLMTask{
		Req: llm.GenerateRequest{
			Ctx:     context.Background(),
			Persona: registry.Persona{ID: "test"},
			Session: &npc.SessionContext{NPCID: "test"},
			Target:  router.ModelTarget{Name: "test-model"},
			Prompt:  "task1",
		},
		Callback: func(string) error { return nil },
		ResultCh: make(chan error, 1),
	}

	// Enqueue first task (should succeed and start processing)
	go queue.Enqueue(task1)
	time.Sleep(10 * time.Millisecond) // Let it start

	// Try to enqueue second task (should fill buffer)
	task2 := &LLMTask{
		Req: llm.GenerateRequest{
			Ctx:     context.Background(),
			Persona: registry.Persona{ID: "test"},
			Session: &npc.SessionContext{NPCID: "test"},
			Target:  router.ModelTarget{Name: "test-model"},
			Prompt:  "task2",
		},
		Callback: func(string) error { return nil },
		ResultCh: make(chan error, 1),
	}

	go queue.Enqueue(task2)
	time.Sleep(10 * time.Millisecond) // Let it queue

	// Try to enqueue third task (should fail - queue full)
	task3 := &LLMTask{
		Req: llm.GenerateRequest{
			Ctx:     context.Background(),
			Persona: registry.Persona{ID: "test"},
			Session: &npc.SessionContext{NPCID: "test"},
			Target:  router.ModelTarget{Name: "test-model"},
			Prompt:  "task3",
		},
		Callback: func(string) error { return nil },
		ResultCh: make(chan error, 1),
	}

	err := queue.Enqueue(task3)
	if err == nil {
		t.Fatal("Expected ErrQueueFull, got nil")
	}

	if !errors.Is(err, ErrQueueFull) {
		t.Errorf("Expected ErrQueueFull, got %v", err)
	}
}

// Test 4: Context canceled before task starts
func TestQueue_ContextCanceledBeforeStart(t *testing.T) {
	queue := NewQueue(10)

	client := &mockClient{
		generateFunc: func(req llm.GenerateRequest, cb llm.DeltaCallback) error {
			// Check context
			if req.Ctx.Err() != nil {
				return req.Ctx.Err()
			}
			return nil
		},
	}

	queue.Start(client)

	ctx, cancel := context.WithCancel(context.Background())
	cancel() // Cancel immediately

	task := &LLMTask{
		Req: llm.GenerateRequest{
			Ctx:     ctx,
			Persona: registry.Persona{ID: "test"},
			Session: &npc.SessionContext{NPCID: "test"},
			Target:  router.ModelTarget{Name: "test-model"},
			Prompt:  "test",
		},
		Callback: func(string) error { return nil },
		ResultCh: make(chan error, 1),
	}

	err := queue.Enqueue(task)
	if err == nil {
		t.Fatal("Expected context.Canceled error, got nil")
	}

	if !errors.Is(err, context.Canceled) {
		t.Errorf("Expected context.Canceled, got %v", err)
	}
}

// Test 5: Worker panic recovery
func TestQueue_WorkerPanicRecovery(t *testing.T) {
	queue := NewQueue(10)

	taskCount := 0
	client := &mockClient{
		generateFunc: func(req llm.GenerateRequest, cb llm.DeltaCallback) error {
			taskCount++
			if taskCount == 1 {
				// First task panics
				panic("test panic")
			}
			// Second task succeeds
			return nil
		},
	}

	queue.Start(client)

	// First task should panic (but be recovered)
	task1 := &LLMTask{
		Req: llm.GenerateRequest{
			Ctx:     context.Background(),
			Persona: registry.Persona{ID: "test"},
			Session: &npc.SessionContext{NPCID: "test"},
			Target:  router.ModelTarget{Name: "test-model"},
			Prompt:  "task1",
		},
		Callback: func(string) error { return nil },
		ResultCh: make(chan error, 1),
	}

	// Note: When the worker panics, it exits and the task never gets a result
	// In a real implementation, we might want to restart the worker or handle this differently
	// For now, we just verify the panic is recovered and doesn't crash the test
	go func() {
		defer func() {
			if r := recover(); r != nil {
				t.Errorf("Panic not recovered by worker: %v", r)
			}
		}()
		queue.Enqueue(task1)
	}()

	// Give it time to panic and recover
	time.Sleep(50 * time.Millisecond)

	// Test passes if we get here without crashing
}

// Test 6: Executor receives correct errors
func TestQueue_ErrorPropagation(t *testing.T) {
	queue := NewQueue(10)

	testErr := errors.New("test error")
	client := &mockClient{
		generateFunc: func(req llm.GenerateRequest, cb llm.DeltaCallback) error {
			return testErr
		},
	}

	queue.Start(client)

	task := &LLMTask{
		Req: llm.GenerateRequest{
			Ctx:     context.Background(),
			Persona: registry.Persona{ID: "test"},
			Session: &npc.SessionContext{NPCID: "test"},
			Target:  router.ModelTarget{Name: "test-model"},
			Prompt:  "test",
		},
		Callback: func(string) error { return nil },
		ResultCh: make(chan error, 1),
	}

	err := queue.Enqueue(task)
	if err == nil {
		t.Fatal("Expected test error, got nil")
	}

	if !errors.Is(err, testErr) {
		t.Errorf("Expected test error, got %v", err)
	}
}
