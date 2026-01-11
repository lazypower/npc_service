// internal/contextstore/store.go
package contextstore

import (
	"sort"
	"sync"
	"time"

	"npc_service/internal/npc"
)

// Store manages session contexts with TTL and LRU eviction
type Store interface {
	Get(sessionID, npcID string) (*npc.SessionContext, bool)
	Put(sessionID, npcID string, ctx *npc.SessionContext)
	Touch(sessionID, npcID string)
	Size() int
	StartSweeper(idleTimeout, interval time.Duration, maxSessions int, stop <-chan struct{})
}

type entry struct {
	key   string
	value *npc.SessionContext
}

type inMemoryStore struct {
	mu       sync.RWMutex
	sessions map[string]*npc.SessionContext // key: composite (sessionID::npcID)
}

// NewInMemoryStore creates a new in-memory context store
func NewInMemoryStore() Store {
	sessionContext := make(map[string]*npc.SessionContext)
	return &inMemoryStore{
		sessions: sessionContext,
	}
}

func (s *inMemoryStore) key(sessionID, npcID string) string {
	return npc.ContextKey(sessionID, npcID)
}

// Get retrieves a session context
func (s *inMemoryStore) Get(sessionID, npcID string) (*npc.SessionContext, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	ctx, ok := s.sessions[s.key(sessionID, npcID)]
	return ctx, ok
}

// Put stores a session context and updates LastSeen
func (s *inMemoryStore) Put(sessionID, npcID string, ctx *npc.SessionContext) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ctx.LastSeen = time.Now()
	ctx.NPCID = npcID
	s.sessions[s.key(sessionID, npcID)] = ctx
}

// Touch updates the LastSeen timestamp for a session
func (s *inMemoryStore) Touch(sessionID, npcID string) {
    s.mu.Lock()
    defer s.mu.Unlock()

    k := s.key(sessionID, npcID)
    ctxPtr, ok := s.sessions[k]
    if !ok {
        return
    }

    now := time.Now()
    if !now.After(ctxPtr.LastSeen) {
        now = ctxPtr.LastSeen.Add(time.Nanosecond)
    }

    ctxPtr.LastSeen = now

    // DO NOT reassign the pointer
    // s.sessions[k] = ctxPtr   ← REMOVE THIS
}

// Size returns the number of sessions currently stored
func (s *inMemoryStore) Size() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.sessions)
}

// StartSweeper starts a background goroutine that periodically removes
// idle sessions and enforces LRU eviction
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

// sweep implements idle_timeout_s purge + LRU eviction when > max_sessions
func (s *inMemoryStore) sweep(idleTimeout time.Duration, maxSessions int) {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now()

	// 1) Remove idle sessions
	for k, ctxPtr := range s.sessions {
		if now.Sub(ctxPtr.LastSeen) > idleTimeout {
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

	// Sort by LastSeen (oldest first)
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].value.LastSeen.Before(entries[j].value.LastSeen)
	})

	// Evict oldest sessions
	overflow := len(entries) - maxSessions
	for i := 0; i < overflow; i++ {
		delete(s.sessions, entries[i].key)
	}
}
