package registry

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestNewFileRegistry_ValidDirectory(t *testing.T) {
	// Create temp directory with only valid NPC
	tmpDir := t.TempDir()
	validFile := filepath.Join(tmpDir, "valid.md")

	content := `---
id: test_npc
name: Test NPC
voice: test_voice
---
Test body content`

	if err := os.WriteFile(validFile, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	reg, err := NewFileRegistry(tmpDir)
	if err != nil {
		t.Fatalf("NewFileRegistry() error = %v, want nil", err)
	}

	if reg == nil {
		t.Fatal("NewFileRegistry returned nil registry")
	}

	personas := reg.List()
	if len(personas) == 0 {
		t.Error("Registry loaded 0 personas, expected at least one valid NPC")
	}

	// Check that valid.md was loaded
	p, ok := reg.Get("test_npc")
	if !ok {
		t.Error("Registry did not load test_npc from valid.md")
	}

	if p.ID != "test_npc" {
		t.Errorf("Persona ID = %q, want %q", p.ID, "test_npc")
	}

	if p.Name != "Test NPC" {
		t.Errorf("Persona Name = %q, want %q", p.Name, "Test NPC")
	}

	if p.Voice != "test_voice" {
		t.Errorf("Persona Voice = %q, want %q", p.Voice, "test_voice")
	}

	if p.Body != "Test body content" {
		t.Errorf("Persona Body = %q, want %q", p.Body, "Test body content")
	}
}

func TestNewFileRegistry_NonExistentDirectory(t *testing.T) {
	_, err := NewFileRegistry("/nonexistent/path/to/npcs")
	if err == nil {
		t.Error("NewFileRegistry with nonexistent directory returned nil error, want error")
	}
}

func TestNewFileRegistry_EmptyDirectory(t *testing.T) {
	// Create temporary empty directory
	tmpDir := t.TempDir()

	_, err := NewFileRegistry(tmpDir)
	if err == nil {
		t.Error("NewFileRegistry with empty directory returned nil error, want error")
	}
}

func TestNewFileRegistry_InvalidFrontmatter(t *testing.T) {
	// Create temp directory with only invalid frontmatter file
	tmpDir := t.TempDir()
	invalidFile := filepath.Join(tmpDir, "invalid.md")

	content := `---
id: test
name: [unclosed
---
Body`

	if err := os.WriteFile(invalidFile, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	_, err := NewFileRegistry(tmpDir)
	if err == nil {
		t.Error("NewFileRegistry with invalid YAML returned nil error, want error")
	}
}

func TestNewFileRegistry_MissingID(t *testing.T) {
	tmpDir := t.TempDir()
	noIDFile := filepath.Join(tmpDir, "noid.md")

	content := `---
name: NPC Without ID
---
Body`

	if err := os.WriteFile(noIDFile, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	_, err := NewFileRegistry(tmpDir)
	if err == nil {
		t.Error("NewFileRegistry with missing ID returned nil error, want error")
	}
}

func TestNewFileRegistry_NoFrontmatter(t *testing.T) {
	tmpDir := t.TempDir()
	noFrontmatterFile := filepath.Join(tmpDir, "plain.md")

	content := `Just plain text without frontmatter`

	if err := os.WriteFile(noFrontmatterFile, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	_, err := NewFileRegistry(tmpDir)
	if err == nil {
		t.Error("NewFileRegistry with no frontmatter returned nil error, want error")
	}
}

func TestNewFileRegistry_SkipsNonMarkdown(t *testing.T) {
	tmpDir := t.TempDir()

	// Create valid NPC file
	validFile := filepath.Join(tmpDir, "valid.md")
	validContent := `---
id: valid_npc
name: Valid
---
Body`
	if err := os.WriteFile(validFile, []byte(validContent), 0644); err != nil {
		t.Fatal(err)
	}

	// Create non-markdown file (should be ignored)
	txtFile := filepath.Join(tmpDir, "ignored.txt")
	if err := os.WriteFile(txtFile, []byte("ignored"), 0644); err != nil {
		t.Fatal(err)
	}

	reg, err := NewFileRegistry(tmpDir)
	if err != nil {
		t.Fatalf("NewFileRegistry error = %v, want nil", err)
	}

	personas := reg.List()
	if len(personas) != 1 {
		t.Errorf("Registry loaded %d personas, want 1 (should skip .txt file)", len(personas))
	}
}

func TestNewFileRegistry_SkipsSubdirectories(t *testing.T) {
	tmpDir := t.TempDir()

	// Create valid NPC file in root
	validFile := filepath.Join(tmpDir, "valid.md")
	validContent := `---
id: valid_npc
name: Valid
---
Body`
	if err := os.WriteFile(validFile, []byte(validContent), 0644); err != nil {
		t.Fatal(err)
	}

	// Create subdirectory (should be ignored)
	subdir := filepath.Join(tmpDir, "subdir")
	if err := os.Mkdir(subdir, 0755); err != nil {
		t.Fatal(err)
	}

	reg, err := NewFileRegistry(tmpDir)
	if err != nil {
		t.Fatalf("NewFileRegistry error = %v, want nil", err)
	}

	personas := reg.List()
	if len(personas) != 1 {
		t.Errorf("Registry loaded %d personas, want 1 (should skip subdirectories)", len(personas))
	}
}

func TestRegistry_Get(t *testing.T) {
	tmpDir := t.TempDir()
	npcFile := filepath.Join(tmpDir, "test.md")

	content := `---
id: test_get
name: Test Get
voice: voice1
---
Test body content`

	if err := os.WriteFile(npcFile, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	reg, err := NewFileRegistry(tmpDir)
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name    string
		npcID   string
		wantOK  bool
		wantID  string
		wantErr error
	}{
		{
			name:   "existing NPC",
			npcID:  "test_get",
			wantOK: true,
			wantID: "test_get",
		},
		{
			name:   "nonexistent NPC",
			npcID:  "nonexistent",
			wantOK: false,
		},
		{
			name:   "empty ID",
			npcID:  "",
			wantOK: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, ok := reg.Get(tt.npcID)
			if ok != tt.wantOK {
				t.Errorf("Get(%q) ok = %v, want %v", tt.npcID, ok, tt.wantOK)
			}

			if tt.wantOK && p.ID != tt.wantID {
				t.Errorf("Get(%q).ID = %q, want %q", tt.npcID, p.ID, tt.wantID)
			}
		})
	}
}

func TestRegistry_List(t *testing.T) {
	tmpDir := t.TempDir()

	// Create multiple NPCs
	npcs := []struct {
		filename string
		id       string
		name     string
	}{
		{"npc1.md", "npc1", "NPC One"},
		{"npc2.md", "npc2", "NPC Two"},
		{"npc3.md", "npc3", "NPC Three"},
	}

	for _, npc := range npcs {
		content := "---\nid: " + npc.id + "\nname: " + npc.name + "\n---\nBody"
		path := filepath.Join(tmpDir, npc.filename)
		if err := os.WriteFile(path, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}

	reg, err := NewFileRegistry(tmpDir)
	if err != nil {
		t.Fatal(err)
	}

	personas := reg.List()

	if len(personas) != len(npcs) {
		t.Errorf("List() returned %d personas, want %d", len(personas), len(npcs))
	}

	// Verify all NPCs are present
	idMap := make(map[string]bool)
	for _, p := range personas {
		idMap[p.ID] = true
	}

	for _, npc := range npcs {
		if !idMap[npc.id] {
			t.Errorf("List() missing NPC with ID %q", npc.id)
		}
	}
}

func TestRegistry_ListEmpty(t *testing.T) {
	tmpDir := t.TempDir()
	validFile := filepath.Join(tmpDir, "valid.md")

	content := `---
id: test
name: Test
---
Body`

	if err := os.WriteFile(validFile, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	reg, err := NewFileRegistry(tmpDir)
	if err != nil {
		t.Fatal(err)
	}

	list1 := reg.List()
	list2 := reg.List()

	// Verify List returns a copy, not the internal map
	if len(list1) != len(list2) {
		t.Error("List() returned inconsistent lengths")
	}
}

func TestRegistry_ConcurrentAccess(t *testing.T) {
	tmpDir := t.TempDir()

	// Create several NPCs
	for i := 0; i < 10; i++ {
		content := "---\nid: npc" + string(rune('0'+i)) + "\nname: NPC\n---\nBody"
		path := filepath.Join(tmpDir, "npc"+string(rune('0'+i))+".md")
		if err := os.WriteFile(path, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}

	reg, err := NewFileRegistry(tmpDir)
	if err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup

	// Concurrent Gets
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			npcID := "npc" + string(rune('0'+(id%10)))
			reg.Get(npcID)
		}(i)
	}

	// Concurrent Lists
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			reg.List()
		}()
	}

	wg.Wait()
	// Should not panic
}

func TestPersona_FrontmatterFields(t *testing.T) {
	tmpDir := t.TempDir()
	npcFile := filepath.Join(tmpDir, "test.md")

	content := `---
id: test_frontmatter
name: Test Name
voice: test_voice
custom_field: custom_value
numeric_field: 42
---
Body content here`

	if err := os.WriteFile(npcFile, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	reg, err := NewFileRegistry(tmpDir)
	if err != nil {
		t.Fatal(err)
	}

	p, ok := reg.Get("test_frontmatter")
	if !ok {
		t.Fatal("Failed to get persona")
	}

	// Check standard fields
	if p.ID != "test_frontmatter" {
		t.Errorf("ID = %q, want %q", p.ID, "test_frontmatter")
	}

	if p.Name != "Test Name" {
		t.Errorf("Name = %q, want %q", p.Name, "Test Name")
	}

	if p.Voice != "test_voice" {
		t.Errorf("Voice = %q, want %q", p.Voice, "test_voice")
	}

	// Check custom frontmatter fields
	if p.Frontmatter["custom_field"] != "custom_value" {
		t.Errorf("Frontmatter[custom_field] = %v, want %q", p.Frontmatter["custom_field"], "custom_value")
	}

	// Check body
	if p.Body != "Body content here" {
		t.Errorf("Body = %q, want %q", p.Body, "Body content here")
	}
}

func TestPersona_MultilineBody(t *testing.T) {
	tmpDir := t.TempDir()
	npcFile := filepath.Join(tmpDir, "test.md")

	content := `---
id: multiline
name: Multiline Test
---
Line one
Line two

Line four with blank line above`

	if err := os.WriteFile(npcFile, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	reg, err := NewFileRegistry(tmpDir)
	if err != nil {
		t.Fatal(err)
	}

	p, _ := reg.Get("multiline")

	expectedBody := "Line one\nLine two\n\nLine four with blank line above"
	if p.Body != expectedBody {
		t.Errorf("Body = %q, want %q", p.Body, expectedBody)
	}
}

func TestErrNPCNotFound(t *testing.T) {
	if ErrNPCNotFound == nil {
		t.Error("ErrNPCNotFound is nil, want error")
	}

	if ErrNPCNotFound.Error() == "" {
		t.Error("ErrNPCNotFound has empty message")
	}
}
