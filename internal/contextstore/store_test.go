package contextstore

import (
	"npc_service/internal/npc"
	"sync"
	"testing"
	"time"
)

func TestNewInMemoryStore(t *testing.T) {
	store := NewInMemoryStore()
	if store == nil {
		t.Fatal("NewInMemoryStore() returned nil")
	}

	if store.Size() != 0 {
		t.Errorf("New store size = %d, want 0", store.Size())
	}
}

func TestStore_PutAndGet(t *testing.T) {
	store := NewInMemoryStore()

	ctx := &npc.SessionContext{
		NPCID: "arkan",
		RecentTurns: []npc.Turn{
			{Role: "user", Text: "Hello"},
		},
	}

	// Put a session
	store.Put("session-1", "arkan", ctx)

	// Get it back
	got, ok := store.Get("session-1", "arkan")
	if !ok {
		t.Fatal("Get() returned ok=false, want true")
	}

	if got.NPCID != "arkan" {
		t.Errorf("NPCID = %q, want %q", got.NPCID, "arkan")
	}

	if len(got.RecentTurns) != 1 {
		t.Errorf("len(RecentTurns) = %d, want 1", len(got.RecentTurns))
	}

	// Verify LastSeen was set
	if got.LastSeen.IsZero() {
		t.Error("LastSeen was not set")
	}
}

func TestStore_CompositeKey(t *testing.T) {
	store := NewInMemoryStore()

	ctx1 := &npc.SessionContext{NPCID: "arkan"}
	ctx2 := &npc.SessionContext{NPCID: "elara"}

	// Same session, different NPCs
	store.Put("session-1", "arkan", ctx1)
	store.Put("session-1", "elara", ctx2)

	if store.Size() != 2 {
		t.Errorf("Size() = %d, want 2", store.Size())
	}

	// Verify both are retrievable
	got1, ok1 := store.Get("session-1", "arkan")
	got2, ok2 := store.Get("session-1", "elara")

	if !ok1 || !ok2 {
		t.Fatal("Failed to retrieve sessions")
	}

	if got1.NPCID != "arkan" {
		t.Errorf("got1.NPCID = %q, want %q", got1.NPCID, "arkan")
	}

	if got2.NPCID != "elara" {
		t.Errorf("got2.NPCID = %q, want %q", got2.NPCID, "elara")
	}
}

func TestStore_GetNonExistent(t *testing.T) {
	store := NewInMemoryStore()

	_, ok := store.Get("nonexistent", "npc")
	if ok {
		t.Error("Get() for nonexistent key returned ok=true, want false")
	}
}

func TestStore_Touch(t *testing.T) {
	store := NewInMemoryStore()

	ctx := &npc.SessionContext{NPCID: "arkan"}
	store.Put("session-1", "arkan", ctx)

	// Get initial LastSeen
	initial, _ := store.Get("session-1", "arkan")
	initialTime := initial.LastSeen
	time.Sleep(10 * time.Millisecond)

	// Touch the session
	store.Touch("session-1", "arkan")

	// Get updated LastSeen
	updated, _ := store.Get("session-1", "arkan")
	

	if !updated.LastSeen.After(initialTime) {
		t.Error("Touch() did not update LastSeen")
	}
}

func TestStore_TouchNonExistent(t *testing.T) {
	store := NewInMemoryStore()

	// Should not panic
	store.Touch("nonexistent", "npc")

	if store.Size() != 0 {
		t.Errorf("Size() = %d after touching nonexistent key, want 0", store.Size())
	}
}

func TestStore_Size(t *testing.T) {
	tests := []struct {
		name     string
		sessions int
		want     int
	}{
		{"empty store", 0, 0},
		{"one session", 1, 1},
		{"multiple sessions", 5, 5},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := NewInMemoryStore()
			for i := 0; i < tt.sessions; i++ {
				ctx := &npc.SessionContext{NPCID: "npc"}
				store.Put("session-"+string(rune(i)), "npc", ctx)
			}

			if got := store.Size(); got != tt.want {
				t.Errorf("Size() = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestStore_TTLExpiration(t *testing.T) {
	store := NewInMemoryStore().(*inMemoryStore)

	ctx := &npc.SessionContext{NPCID: "arkan"}
	store.Put("session-1", "arkan", ctx)

	// Manually set LastSeen to old time
	store.mu.Lock()
	key := store.key("session-1", "arkan")
	oldCtx := store.sessions[key]
	oldCtx.LastSeen = time.Now().Add(-200 * time.Second) // 200s ago
	store.sessions[key] = oldCtx
	store.mu.Unlock()

	// Run sweep with 120s timeout
	store.sweep(120*time.Second, 0)

	// Should be removed
	if store.Size() != 0 {
		t.Errorf("Size() = %d after TTL expiration, want 0", store.Size())
	}
}

func TestStore_LRUEviction(t *testing.T) {
	store := NewInMemoryStore().(*inMemoryStore)

	// Add 5 sessions with staggered LastSeen times
	now := time.Now()
	for i := 0; i < 5; i++ {
		ctx := &npc.SessionContext{NPCID: "npc", LastSeen: now.Add(time.Duration(i) * time.Second)}
		store.mu.Lock()
		key := npc.ContextKey("session-"+string(rune('0'+i)), "npc")
		store.sessions[key] = ctx
		store.mu.Unlock()
	}

	// Sweep with max_sessions = 3 (should keep newest 3)
	store.sweep(1000*time.Second, 3)

	if store.Size() != 3 {
		t.Errorf("Size() = %d after LRU eviction, want 3", store.Size())
	}

	// Verify oldest sessions (0, 1) are gone and newest (2, 3, 4) remain
	_, ok0 := store.Get("session-0", "npc")
	_, ok1 := store.Get("session-1", "npc")
	_, ok2 := store.Get("session-2", "npc")
	_, ok3 := store.Get("session-3", "npc")
	_, ok4 := store.Get("session-4", "npc")

	if ok0 || ok1 {
		t.Error("Oldest sessions were not evicted")
	}

	if !ok2 || !ok3 || !ok4 {
		t.Error("Newest sessions were incorrectly evicted")
	}
}

func TestStore_LRUEvictionZeroOrNegativeMax(t *testing.T) {
	store := NewInMemoryStore().(*inMemoryStore)

	// Add 5 sessions
	for i := 0; i < 5; i++ {
		ctx := &npc.SessionContext{NPCID: "npc"}
		store.Put("session-"+string(rune('0'+i)), "npc", ctx)
	}

	// Sweep with maxSessions <= 0 should not evict
	store.sweep(1000*time.Second, 0)
	if store.Size() != 5 {
		t.Errorf("Size() = %d with maxSessions=0, want 5", store.Size())
	}

	store.sweep(1000*time.Second, -1)
	if store.Size() != 5 {
		t.Errorf("Size() = %d with maxSessions=-1, want 5", store.Size())
	}
}

func TestStore_SweeperGoroutine(t *testing.T) {
	store := NewInMemoryStore()
	stopCh := make(chan struct{})

	// Add a session that will expire
	ctx := &npc.SessionContext{NPCID: "arkan"}
	store.Put("session-1", "arkan", ctx)

	// Manually set to old time
	s := store.(*inMemoryStore)
	s.mu.Lock()
	key := s.key("session-1", "arkan")
	oldCtx := s.sessions[key]
	oldCtx.LastSeen = time.Now().Add(-200 * time.Second)
	s.sessions[key] = oldCtx
	s.mu.Unlock()

	// Start sweeper with short interval
	store.StartSweeper(100*time.Millisecond, 50*time.Millisecond, 100, stopCh)

	// Wait for sweep to occur
	time.Sleep(150 * time.Millisecond)

	// Stop sweeper
	close(stopCh)

	// Session should be gone
	if store.Size() != 0 {
		t.Errorf("Size() = %d after sweeper ran, want 0", store.Size())
	}
}

func TestStore_SweeperStop(t *testing.T) {
	store := NewInMemoryStore()
	stopCh := make(chan struct{})

	// Start sweeper
	store.StartSweeper(1*time.Second, 100*time.Millisecond, 100, stopCh)

	// Immediately stop
	close(stopCh)

	// Give it a moment to stop
	time.Sleep(50 * time.Millisecond)

	// Add session after stop - sweeper shouldn't remove it
	ctx := &npc.SessionContext{NPCID: "arkan"}
	store.Put("session-1", "arkan", ctx)

	// Manually set to old time
	s := store.(*inMemoryStore)
	s.mu.Lock()
	key := s.key("session-1", "arkan")
	oldCtx := s.sessions[key]
	oldCtx.LastSeen = time.Now().Add(-2 * time.Second)
	s.sessions[key] = oldCtx
	s.mu.Unlock()

	// Wait - sweeper should be stopped
	time.Sleep(200 * time.Millisecond)

	// Session should still be there (sweeper stopped)
	if store.Size() != 1 {
		t.Errorf("Size() = %d, sweeper didn't stop properly", store.Size())
	}
}

func TestStore_ConcurrentAccess(t *testing.T) {
	store := NewInMemoryStore()
	var wg sync.WaitGroup

	// Concurrent writes
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			ctx := &npc.SessionContext{NPCID: "npc"}
			store.Put("session-"+string(rune(id)), "npc", ctx)
		}(i)
	}

	// Concurrent reads
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			store.Get("session-"+string(rune(id)), "npc")
		}(i)
	}

	// Concurrent touches
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			store.Touch("session-"+string(rune(id)), "npc")
		}(i)
	}

	wg.Wait()

	// Should not panic and have some sessions
	if store.Size() == 0 {
		t.Error("Store is empty after concurrent operations")
	}
}

func TestStore_PutUpdatesNPCID(t *testing.T) {
	store := NewInMemoryStore()

	ctx := &npc.SessionContext{NPCID: "wrong_id"}
	store.Put("session-1", "correct_id", ctx)

	got, _ := store.Get("session-1", "correct_id")
	if got.NPCID != "correct_id" {
		t.Errorf("NPCID = %q, want %q (Put should override NPCID)", got.NPCID, "correct_id")
	}
}

func TestStore_RecentTurnsPreserved(t *testing.T) {
	store := NewInMemoryStore()

	turns := []npc.Turn{
		{Role: "user", Text: "Hello"},
		{Role: "npc", Text: "Greetings"},
		{Role: "user", Text: "How are you?"},
	}

	ctx := &npc.SessionContext{
		NPCID:       "arkan",
		RecentTurns: turns,
	}

	store.Put("session-1", "arkan", ctx)

	got, _ := store.Get("session-1", "arkan")

	if len(got.RecentTurns) != len(turns) {
		t.Errorf("len(RecentTurns) = %d, want %d", len(got.RecentTurns), len(turns))
	}

	for i, turn := range got.RecentTurns {
		if turn.Role != turns[i].Role || turn.Text != turns[i].Text {
			t.Errorf("Turn[%d] = {%q, %q}, want {%q, %q}",
				i, turn.Role, turn.Text, turns[i].Role, turns[i].Text)
		}
	}
}
