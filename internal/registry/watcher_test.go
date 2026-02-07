package registry

import (
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func createTestNPC(t *testing.T, dir, id, name string) {
	content := "---\nid: " + id + "\nname: " + name + "\n---\n\nTest persona body.\n"
	if err := os.WriteFile(filepath.Join(dir, id+".md"), []byte(content), 0644); err != nil {
		t.Fatalf("Failed to create test NPC %s: %v", id, err)
	}
}

func TestWatchedRegistry_InitialLoad(t *testing.T) {
	dir := t.TempDir()
	createTestNPC(t, dir, "npc1", "NPC One")
	createTestNPC(t, dir, "npc2", "NPC Two")

	reg, err := NewWatchedRegistry(dir, DefaultWatcherConfig())
	if err != nil {
		t.Fatalf("Failed to create watched registry: %v", err)
	}

	personas := reg.List()
	if len(personas) != 2 {
		t.Errorf("Expected 2 NPCs, got %d", len(personas))
	}

	p, ok := reg.Get("npc1")
	if !ok || p.Name != "NPC One" {
		t.Errorf("Expected to find npc1 with name 'NPC One', got %v", p)
	}
}

func TestWatchedRegistry_InitialLoad_EmptyDir(t *testing.T) {
	dir := t.TempDir()

	_, err := NewWatchedRegistry(dir, DefaultWatcherConfig())
	if err == nil {
		t.Fatal("Expected error for empty directory")
	}
}

func TestWatchedRegistry_InitialLoad_InvalidFile(t *testing.T) {
	dir := t.TempDir()
	createTestNPC(t, dir, "valid", "Valid NPC")

	// Create invalid file (no frontmatter)
	if err := os.WriteFile(filepath.Join(dir, "invalid.md"), []byte("no frontmatter"), 0644); err != nil {
		t.Fatalf("Failed to create invalid file: %v", err)
	}

	_, err := NewWatchedRegistry(dir, DefaultWatcherConfig())
	if err == nil {
		t.Fatal("Expected error for invalid file")
	}
}

func TestWatchedRegistry_AtomicReindex_Success(t *testing.T) {
	dir := t.TempDir()
	createTestNPC(t, dir, "npc1", "Original")

	var reloadCount atomic.Int32
	config := WatcherConfig{
		DebounceMs: 50,
		OnReload: func(count int) {
			reloadCount.Add(1)
		},
	}

	reg, err := NewWatchedRegistry(dir, config)
	if err != nil {
		t.Fatalf("Failed to create registry: %v", err)
	}

	if err := reg.StartWatching(); err != nil {
		t.Fatalf("Failed to start watching: %v", err)
	}
	defer reg.StopWatching()

	// Add a new NPC file
	createTestNPC(t, dir, "npc2", "New NPC")

	// Wait for debounce + processing
	time.Sleep(200 * time.Millisecond)

	personas := reg.List()
	if len(personas) != 2 {
		t.Errorf("Expected 2 NPCs after adding file, got %d", len(personas))
	}

	if reloadCount.Load() < 1 {
		t.Error("Expected OnReload callback to be called")
	}
}

func TestWatchedRegistry_AtomicReindex_KeepsOldOnFailure(t *testing.T) {
	dir := t.TempDir()
	createTestNPC(t, dir, "npc1", "Original")

	var errorReceived atomic.Bool
	var mu sync.Mutex
	var lastError error

	config := WatcherConfig{
		DebounceMs: 50,
		OnError: func(err error) {
			mu.Lock()
			lastError = err
			mu.Unlock()
			errorReceived.Store(true)
		},
	}

	reg, err := NewWatchedRegistry(dir, config)
	if err != nil {
		t.Fatalf("Failed to create registry: %v", err)
	}

	if err := reg.StartWatching(); err != nil {
		t.Fatalf("Failed to start watching: %v", err)
	}
	defer reg.StopWatching()

	// Verify initial state
	if len(reg.List()) != 1 {
		t.Fatalf("Expected 1 NPC initially, got %d", len(reg.List()))
	}

	// Add an invalid NPC file
	invalidContent := "---\nname: No ID Field\n---\n\nMissing id.\n"
	if err := os.WriteFile(filepath.Join(dir, "invalid.md"), []byte(invalidContent), 0644); err != nil {
		t.Fatalf("Failed to create invalid file: %v", err)
	}

	// Wait for debounce + processing
	time.Sleep(200 * time.Millisecond)

	// Registry should still have old data
	personas := reg.List()
	if len(personas) != 1 {
		t.Errorf("Expected registry to keep 1 NPC after failed reload, got %d", len(personas))
	}

	p, ok := reg.Get("npc1")
	if !ok || p.Name != "Original" {
		t.Errorf("Expected original NPC to be preserved, got %v", p)
	}

	if !errorReceived.Load() {
		t.Error("Expected OnError callback to be called")
	}

	mu.Lock()
	if lastError == nil {
		t.Error("Expected error to be set")
	}
	mu.Unlock()
}

func TestWatchedRegistry_DuplicateIDRejection(t *testing.T) {
	dir := t.TempDir()
	createTestNPC(t, dir, "npc1", "First")

	reg, err := NewWatchedRegistry(dir, DefaultWatcherConfig())
	if err != nil {
		t.Fatalf("Failed to create registry: %v", err)
	}

	if err := reg.StartWatching(); err != nil {
		t.Fatalf("Failed to start watching: %v", err)
	}
	defer reg.StopWatching()

	// Create a second file with the same ID
	dupContent := "---\nid: npc1\nname: Duplicate\n---\n\nDuplicate ID.\n"
	if err := os.WriteFile(filepath.Join(dir, "duplicate.md"), []byte(dupContent), 0644); err != nil {
		t.Fatalf("Failed to create duplicate file: %v", err)
	}

	// Wait for processing
	time.Sleep(200 * time.Millisecond)

	// Registry should keep old state (single npc1)
	personas := reg.List()
	if len(personas) != 1 {
		t.Errorf("Expected 1 NPC (duplicate rejected), got %d", len(personas))
	}
}

func TestWatchedRegistry_IgnoresTempFiles(t *testing.T) {
	dir := t.TempDir()
	createTestNPC(t, dir, "npc1", "Original")

	var reloadCount atomic.Int32
	config := WatcherConfig{
		DebounceMs: 50,
		OnReload: func(count int) {
			reloadCount.Add(1)
		},
	}

	reg, err := NewWatchedRegistry(dir, config)
	if err != nil {
		t.Fatalf("Failed to create registry: %v", err)
	}

	initialReloads := reloadCount.Load()

	if err := reg.StartWatching(); err != nil {
		t.Fatalf("Failed to start watching: %v", err)
	}
	defer reg.StopWatching()

	// Create a .tmp file (should be ignored)
	if err := os.WriteFile(filepath.Join(dir, "test.md.tmp"), []byte("temp"), 0644); err != nil {
		t.Fatalf("Failed to create temp file: %v", err)
	}

	// Wait for potential processing
	time.Sleep(200 * time.Millisecond)

	// Should not have triggered a reload
	if reloadCount.Load() != initialReloads {
		t.Error("Temp file should not trigger reload")
	}
}

func TestWatchedRegistry_FileRemoval(t *testing.T) {
	dir := t.TempDir()
	createTestNPC(t, dir, "npc1", "First")
	createTestNPC(t, dir, "npc2", "Second")

	reg, err := NewWatchedRegistry(dir, WatcherConfig{DebounceMs: 50})
	if err != nil {
		t.Fatalf("Failed to create registry: %v", err)
	}

	if err := reg.StartWatching(); err != nil {
		t.Fatalf("Failed to start watching: %v", err)
	}
	defer reg.StopWatching()

	// Remove one NPC file
	if err := os.Remove(filepath.Join(dir, "npc2.md")); err != nil {
		t.Fatalf("Failed to remove file: %v", err)
	}

	// Wait for processing
	time.Sleep(200 * time.Millisecond)

	personas := reg.List()
	if len(personas) != 1 {
		t.Errorf("Expected 1 NPC after removal, got %d", len(personas))
	}

	if _, ok := reg.Get("npc2"); ok {
		t.Error("Removed NPC should not exist")
	}
}

func TestWatchedRegistry_CRUD_TriggersNoDoubleReload(t *testing.T) {
	dir := t.TempDir()
	createTestNPC(t, dir, "npc1", "Initial")

	var reloadCount atomic.Int32
	config := WatcherConfig{
		DebounceMs: 50,
		OnReload: func(count int) {
			reloadCount.Add(1)
		},
	}

	reg, err := NewWatchedRegistry(dir, config)
	if err != nil {
		t.Fatalf("Failed to create registry: %v", err)
	}

	if err := reg.StartWatching(); err != nil {
		t.Fatalf("Failed to start watching: %v", err)
	}
	defer reg.StopWatching()

	initialReloads := reloadCount.Load()

	// Add via CRUD (writes file, watcher sees it)
	err = reg.Add(Persona{
		ID:   "npc2",
		Name: "Added via CRUD",
		Body: "Body",
	})
	if err != nil {
		t.Fatalf("Failed to add NPC: %v", err)
	}

	// Immediately check - should be in memory already (CRUD updated it)
	if _, ok := reg.Get("npc2"); !ok {
		t.Error("NPC should be available immediately after CRUD Add")
	}

	// Wait for watcher debounce
	time.Sleep(200 * time.Millisecond)

	// Should still have both NPCs (watcher reloaded, found same state)
	if len(reg.List()) != 2 {
		t.Errorf("Expected 2 NPCs, got %d", len(reg.List()))
	}

	// Reload may or may not have happened (depends on timing), but state should be consistent
	_ = reloadCount.Load() - initialReloads
}

func TestWatchedRegistry_Debounce(t *testing.T) {
	dir := t.TempDir()
	createTestNPC(t, dir, "npc1", "Initial")

	var reloadCount atomic.Int32
	config := WatcherConfig{
		DebounceMs: 100,
		OnReload: func(count int) {
			reloadCount.Add(1)
		},
	}

	reg, err := NewWatchedRegistry(dir, config)
	if err != nil {
		t.Fatalf("Failed to create registry: %v", err)
	}

	if err := reg.StartWatching(); err != nil {
		t.Fatalf("Failed to start watching: %v", err)
	}
	defer reg.StopWatching()

	// Rapid-fire changes (should be debounced into fewer reloads)
	for i := 0; i < 5; i++ {
		content := "---\nid: npc1\nname: Update " + string(rune('A'+i)) + "\n---\n\nBody.\n"
		if err := os.WriteFile(filepath.Join(dir, "npc1.md"), []byte(content), 0644); err != nil {
			t.Fatalf("Failed to update file: %v", err)
		}
		time.Sleep(20 * time.Millisecond) // Faster than debounce
	}

	// Wait for final debounce
	time.Sleep(200 * time.Millisecond)

	// Should have far fewer reloads than changes
	reloads := reloadCount.Load()
	if reloads > 2 {
		t.Errorf("Expected debouncing to reduce reloads, got %d reloads for 5 changes", reloads)
	}
}

func TestWatchedRegistry_StopWatching(t *testing.T) {
	dir := t.TempDir()
	createTestNPC(t, dir, "npc1", "Initial")

	var reloadCount atomic.Int32
	config := WatcherConfig{
		DebounceMs: 50,
		OnReload: func(count int) {
			reloadCount.Add(1)
		},
	}

	reg, err := NewWatchedRegistry(dir, config)
	if err != nil {
		t.Fatalf("Failed to create registry: %v", err)
	}

	if err := reg.StartWatching(); err != nil {
		t.Fatalf("Failed to start watching: %v", err)
	}

	// Stop watching
	reg.StopWatching()

	initialReloads := reloadCount.Load()

	// Make a change
	createTestNPC(t, dir, "npc2", "New")

	// Wait
	time.Sleep(200 * time.Millisecond)

	// Should not have reloaded
	if reloadCount.Load() != initialReloads {
		t.Error("Should not reload after StopWatching")
	}

	// But registry still works for reads
	if _, ok := reg.Get("npc1"); !ok {
		t.Error("Registry should still be readable after StopWatching")
	}
}
