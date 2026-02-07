package registry

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMutableRegistry_Add(t *testing.T) {
	// Create temp directory
	dir := t.TempDir()

	// Create initial NPC file
	initialNPC := `---
id: existing
name: Existing NPC
voice: test_voice
---

Initial body.
`
	if err := os.WriteFile(filepath.Join(dir, "existing.md"), []byte(initialNPC), 0644); err != nil {
		t.Fatalf("Failed to write initial NPC: %v", err)
	}

	// Create registry
	reg, err := NewFileRegistry(dir)
	if err != nil {
		t.Fatalf("Failed to create registry: %v", err)
	}

	// Test adding new NPC
	newPersona := Persona{
		ID:    "new_npc",
		Name:  "New NPC",
		Voice: "new_voice",
		Frontmatter: map[string]any{
			"id":    "new_npc",
			"name":  "New NPC",
			"voice": "new_voice",
		},
		Body: "This is a new NPC.",
	}

	if err := reg.Add(newPersona); err != nil {
		t.Fatalf("Failed to add NPC: %v", err)
	}

	// Verify in memory
	p, ok := reg.Get("new_npc")
	if !ok {
		t.Fatal("NPC not found in registry after add")
	}
	if p.Name != "New NPC" {
		t.Errorf("Expected name 'New NPC', got %q", p.Name)
	}

	// Verify file was created
	filePath := filepath.Join(dir, "new_npc.md")
	if _, err := os.Stat(filePath); os.IsNotExist(err) {
		t.Fatal("NPC file was not created")
	}

	// Verify file content
	data, err := os.ReadFile(filePath)
	if err != nil {
		t.Fatalf("Failed to read NPC file: %v", err)
	}
	content := string(data)
	if !contains(content, "id: new_npc") {
		t.Errorf("File missing id field: %s", content)
	}
	if !contains(content, "This is a new NPC.") {
		t.Errorf("File missing body: %s", content)
	}
}

func TestMutableRegistry_Add_AlreadyExists(t *testing.T) {
	dir := t.TempDir()

	// Create initial NPC
	initialNPC := `---
id: existing
name: Existing
---

Body.
`
	if err := os.WriteFile(filepath.Join(dir, "existing.md"), []byte(initialNPC), 0644); err != nil {
		t.Fatalf("Failed to write initial NPC: %v", err)
	}

	reg, err := NewFileRegistry(dir)
	if err != nil {
		t.Fatalf("Failed to create registry: %v", err)
	}

	// Try to add duplicate
	err = reg.Add(Persona{ID: "existing", Body: "duplicate"})
	if err != ErrNPCAlreadyExists {
		t.Errorf("Expected ErrNPCAlreadyExists, got %v", err)
	}
}

func TestMutableRegistry_Update(t *testing.T) {
	dir := t.TempDir()

	initialNPC := `---
id: test
name: Original Name
voice: original_voice
---

Original body.
`
	if err := os.WriteFile(filepath.Join(dir, "test.md"), []byte(initialNPC), 0644); err != nil {
		t.Fatalf("Failed to write initial NPC: %v", err)
	}

	reg, err := NewFileRegistry(dir)
	if err != nil {
		t.Fatalf("Failed to create registry: %v", err)
	}

	// Update NPC
	updated := Persona{
		ID:    "test",
		Name:  "Updated Name",
		Voice: "updated_voice",
		Frontmatter: map[string]any{
			"id":    "test",
			"name":  "Updated Name",
			"voice": "updated_voice",
		},
		Body: "Updated body.",
	}

	if err := reg.Update("test", updated); err != nil {
		t.Fatalf("Failed to update NPC: %v", err)
	}

	// Verify in memory
	p, ok := reg.Get("test")
	if !ok {
		t.Fatal("NPC not found after update")
	}
	if p.Name != "Updated Name" {
		t.Errorf("Expected name 'Updated Name', got %q", p.Name)
	}
	if p.Body != "Updated body." {
		t.Errorf("Expected body 'Updated body.', got %q", p.Body)
	}

	// Verify file was updated
	data, err := os.ReadFile(filepath.Join(dir, "test.md"))
	if err != nil {
		t.Fatalf("Failed to read NPC file: %v", err)
	}
	content := string(data)
	if !contains(content, "name: Updated Name") {
		t.Errorf("File not updated with new name: %s", content)
	}
	if !contains(content, "Updated body.") {
		t.Errorf("File not updated with new body: %s", content)
	}
}

func TestMutableRegistry_Update_NotFound(t *testing.T) {
	dir := t.TempDir()

	initialNPC := `---
id: existing
---

Body.
`
	if err := os.WriteFile(filepath.Join(dir, "existing.md"), []byte(initialNPC), 0644); err != nil {
		t.Fatalf("Failed to write initial NPC: %v", err)
	}

	reg, err := NewFileRegistry(dir)
	if err != nil {
		t.Fatalf("Failed to create registry: %v", err)
	}

	err = reg.Update("nonexistent", Persona{ID: "nonexistent", Body: "test"})
	if err != ErrNPCNotFound {
		t.Errorf("Expected ErrNPCNotFound, got %v", err)
	}
}

func TestMutableRegistry_Remove(t *testing.T) {
	dir := t.TempDir()

	initialNPC := `---
id: todelete
name: To Delete
---

Body.
`
	if err := os.WriteFile(filepath.Join(dir, "todelete.md"), []byte(initialNPC), 0644); err != nil {
		t.Fatalf("Failed to write initial NPC: %v", err)
	}

	reg, err := NewFileRegistry(dir)
	if err != nil {
		t.Fatalf("Failed to create registry: %v", err)
	}

	// Verify exists
	if _, ok := reg.Get("todelete"); !ok {
		t.Fatal("NPC should exist before delete")
	}

	// Remove
	if err := reg.Remove("todelete"); err != nil {
		t.Fatalf("Failed to remove NPC: %v", err)
	}

	// Verify removed from memory
	if _, ok := reg.Get("todelete"); ok {
		t.Error("NPC should not exist after delete")
	}

	// Verify file removed
	filePath := filepath.Join(dir, "todelete.md")
	if _, err := os.Stat(filePath); !os.IsNotExist(err) {
		t.Error("NPC file should have been deleted")
	}
}

func TestMutableRegistry_Remove_NotFound(t *testing.T) {
	dir := t.TempDir()

	initialNPC := `---
id: existing
---

Body.
`
	if err := os.WriteFile(filepath.Join(dir, "existing.md"), []byte(initialNPC), 0644); err != nil {
		t.Fatalf("Failed to write initial NPC: %v", err)
	}

	reg, err := NewFileRegistry(dir)
	if err != nil {
		t.Fatalf("Failed to create registry: %v", err)
	}

	err = reg.Remove("nonexistent")
	if err != ErrNPCNotFound {
		t.Errorf("Expected ErrNPCNotFound, got %v", err)
	}
}

func TestValidatePersonaID(t *testing.T) {
	tests := []struct {
		id      string
		wantErr bool
	}{
		{"valid_id", false},
		{"valid-id", false},
		{"ValidID123", false},
		{"", true},                   // empty
		{"path/traversal", true},     // contains /
		{"path\\traversal", true},    // contains \
		{"file:name", true},          // contains :
		{".", true},                  // reserved
		{"..", true},                 // reserved
		{"file<name", true},          // contains <
		{"file>name", true},          // contains >
		{"file|name", true},          // contains |
		{"file*name", true},          // contains *
		{"file?name", true},          // contains ?
		{"file\"name", true},         // contains "
	}

	for _, tt := range tests {
		err := validatePersonaID(tt.id)
		if (err != nil) != tt.wantErr {
			t.Errorf("validatePersonaID(%q) error = %v, wantErr %v", tt.id, err, tt.wantErr)
		}
	}
}

func TestMutableRegistry_Add_WithKnowledge(t *testing.T) {
	dir := t.TempDir()

	// Create initial NPC
	initialNPC := `---
id: existing
---

Body.
`
	if err := os.WriteFile(filepath.Join(dir, "existing.md"), []byte(initialNPC), 0644); err != nil {
		t.Fatalf("Failed to write initial NPC: %v", err)
	}

	reg, err := NewFileRegistry(dir)
	if err != nil {
		t.Fatalf("Failed to create registry: %v", err)
	}

	// Add NPC with knowledge config
	persona := Persona{
		ID:    "lorekeeper_test",
		Name:  "Test Lorekeeper",
		Voice: "female_1",
		Frontmatter: map[string]any{
			"id":    "lorekeeper_test",
			"name":  "Test Lorekeeper",
			"voice": "female_1",
			"knowledge": map[string]any{
				"default_level": "public",
				"entities": []any{
					map[string]any{
						"entity_id": "crystal_caves",
						"level":     "insider",
					},
				},
			},
		},
		Body: "You are a lorekeeper.",
	}

	if err := reg.Add(persona); err != nil {
		t.Fatalf("Failed to add NPC with knowledge: %v", err)
	}

	// Verify file contains knowledge config
	data, err := os.ReadFile(filepath.Join(dir, "lorekeeper_test.md"))
	if err != nil {
		t.Fatalf("Failed to read NPC file: %v", err)
	}
	content := string(data)
	if !contains(content, "knowledge:") {
		t.Errorf("File missing knowledge section: %s", content)
	}
	if !contains(content, "default_level: public") {
		t.Errorf("File missing default_level: %s", content)
	}
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > 0 && containsHelper(s, substr))
}

func containsHelper(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
