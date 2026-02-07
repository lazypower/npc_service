package transport

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"npc_service/internal/registry"
)

func setupTestRegistry(t *testing.T) registry.MutableRegistry {
	dir := t.TempDir()

	// Create initial NPC
	initialNPC := `---
id: test_npc
name: Test NPC
voice: test_voice
---

Test body content.
`
	if err := os.WriteFile(filepath.Join(dir, "test_npc.md"), []byte(initialNPC), 0644); err != nil {
		t.Fatalf("Failed to write initial NPC: %v", err)
	}

	reg, err := registry.NewFileRegistry(dir)
	if err != nil {
		t.Fatalf("Failed to create registry: %v", err)
	}
	return reg
}

func TestNPCAPIHandler_ListNPCs(t *testing.T) {
	reg := setupTestRegistry(t)
	handler := &NPCAPIHandler{Reg: reg}

	req := httptest.NewRequest(http.MethodGet, "/api/v2/npcs", nil)
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d", w.Code)
	}

	var resp apiResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("Failed to parse response: %v", err)
	}

	data, ok := resp.Data.(map[string]any)
	if !ok {
		t.Fatalf("Expected data to be map, got %T", resp.Data)
	}

	npcs, ok := data["npcs"].([]any)
	if !ok {
		t.Fatalf("Expected npcs to be array, got %T", data["npcs"])
	}

	if len(npcs) != 1 {
		t.Errorf("Expected 1 NPC, got %d", len(npcs))
	}
}

func TestNPCAPIHandler_GetNPC(t *testing.T) {
	reg := setupTestRegistry(t)
	handler := &NPCAPIHandler{Reg: reg}

	req := httptest.NewRequest(http.MethodGet, "/api/v2/npcs/test_npc", nil)
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d: %s", w.Code, w.Body.String())
	}

	var resp apiResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("Failed to parse response: %v", err)
	}

	data, ok := resp.Data.(map[string]any)
	if !ok {
		t.Fatalf("Expected data to be map, got %T", resp.Data)
	}

	if data["id"] != "test_npc" {
		t.Errorf("Expected id 'test_npc', got %v", data["id"])
	}
	if data["name"] != "Test NPC" {
		t.Errorf("Expected name 'Test NPC', got %v", data["name"])
	}
}

func TestNPCAPIHandler_GetNPC_NotFound(t *testing.T) {
	reg := setupTestRegistry(t)
	handler := &NPCAPIHandler{Reg: reg}

	req := httptest.NewRequest(http.MethodGet, "/api/v2/npcs/nonexistent", nil)
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("Expected status 404, got %d", w.Code)
	}

	var resp apiResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("Failed to parse response: %v", err)
	}

	if resp.Error == nil || resp.Error.Code != "NPC_NOT_FOUND" {
		t.Errorf("Expected NPC_NOT_FOUND error, got %+v", resp.Error)
	}
}

func TestNPCAPIHandler_CreateNPC(t *testing.T) {
	reg := setupTestRegistry(t)
	handler := &NPCAPIHandler{Reg: reg}

	body := `{
		"id": "new_npc",
		"name": "New NPC",
		"voice": "new_voice",
		"body": "This is a new NPC persona."
	}`

	req := httptest.NewRequest(http.MethodPost, "/api/v2/npcs", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	if w.Code != http.StatusCreated {
		t.Errorf("Expected status 201, got %d: %s", w.Code, w.Body.String())
	}

	// Verify NPC was created
	p, ok := reg.Get("new_npc")
	if !ok {
		t.Fatal("NPC was not created in registry")
	}
	if p.Name != "New NPC" {
		t.Errorf("Expected name 'New NPC', got %q", p.Name)
	}
}

func TestNPCAPIHandler_CreateNPC_MissingFields(t *testing.T) {
	reg := setupTestRegistry(t)
	handler := &NPCAPIHandler{Reg: reg}

	// Missing id
	body := `{"body": "test"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v2/npcs", bytes.NewBufferString(body))
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("Expected status 400 for missing id, got %d", w.Code)
	}

	// Missing body
	body = `{"id": "test"}`
	req = httptest.NewRequest(http.MethodPost, "/api/v2/npcs", bytes.NewBufferString(body))
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("Expected status 400 for missing body, got %d", w.Code)
	}
}

func TestNPCAPIHandler_CreateNPC_AlreadyExists(t *testing.T) {
	reg := setupTestRegistry(t)
	handler := &NPCAPIHandler{Reg: reg}

	body := `{
		"id": "test_npc",
		"body": "duplicate"
	}`

	req := httptest.NewRequest(http.MethodPost, "/api/v2/npcs", bytes.NewBufferString(body))
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	if w.Code != http.StatusConflict {
		t.Errorf("Expected status 409, got %d: %s", w.Code, w.Body.String())
	}
}

func TestNPCAPIHandler_UpdateNPC(t *testing.T) {
	reg := setupTestRegistry(t)
	handler := &NPCAPIHandler{Reg: reg}

	body := `{
		"name": "Updated NPC",
		"voice": "updated_voice",
		"body": "Updated body content."
	}`

	req := httptest.NewRequest(http.MethodPut, "/api/v2/npcs/test_npc", bytes.NewBufferString(body))
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d: %s", w.Code, w.Body.String())
	}

	// Verify update
	p, _ := reg.Get("test_npc")
	if p.Name != "Updated NPC" {
		t.Errorf("Expected name 'Updated NPC', got %q", p.Name)
	}
	if p.Body != "Updated body content." {
		t.Errorf("Expected updated body, got %q", p.Body)
	}
}

func TestNPCAPIHandler_PatchNPC(t *testing.T) {
	reg := setupTestRegistry(t)
	handler := &NPCAPIHandler{Reg: reg}

	// Only update name, keep other fields
	body := `{"name": "Patched Name"}`

	req := httptest.NewRequest(http.MethodPatch, "/api/v2/npcs/test_npc", bytes.NewBufferString(body))
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d: %s", w.Code, w.Body.String())
	}

	// Verify patch - name updated, voice preserved
	p, _ := reg.Get("test_npc")
	if p.Name != "Patched Name" {
		t.Errorf("Expected name 'Patched Name', got %q", p.Name)
	}
	if p.Voice != "test_voice" {
		t.Errorf("Expected voice 'test_voice' to be preserved, got %q", p.Voice)
	}
}

func TestNPCAPIHandler_DeleteNPC(t *testing.T) {
	reg := setupTestRegistry(t)
	handler := &NPCAPIHandler{Reg: reg}

	req := httptest.NewRequest(http.MethodDelete, "/api/v2/npcs/test_npc", nil)
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	if w.Code != http.StatusNoContent {
		t.Errorf("Expected status 204, got %d: %s", w.Code, w.Body.String())
	}

	// Verify deleted
	if _, ok := reg.Get("test_npc"); ok {
		t.Error("NPC should have been deleted")
	}
}

func TestNPCAPIHandler_DeleteNPC_NotFound(t *testing.T) {
	reg := setupTestRegistry(t)
	handler := &NPCAPIHandler{Reg: reg}

	req := httptest.NewRequest(http.MethodDelete, "/api/v2/npcs/nonexistent", nil)
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("Expected status 404, got %d", w.Code)
	}
}

func TestNPCAPIHandler_CreateNPC_WithKnowledge(t *testing.T) {
	reg := setupTestRegistry(t)
	handler := &NPCAPIHandler{Reg: reg}

	body := `{
		"id": "lorekeeper",
		"name": "The Lorekeeper",
		"voice": "female_1",
		"body": "You are a lorekeeper.",
		"knowledge": {
			"default_level": "public",
			"entities": [
				{"entity_id": "crystal_caves", "level": "insider"}
			]
		}
	}`

	req := httptest.NewRequest(http.MethodPost, "/api/v2/npcs", bytes.NewBufferString(body))
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	if w.Code != http.StatusCreated {
		t.Errorf("Expected status 201, got %d: %s", w.Code, w.Body.String())
	}

	// Verify knowledge config was stored
	p, ok := reg.Get("lorekeeper")
	if !ok {
		t.Fatal("NPC was not created")
	}

	knowledge, ok := p.Frontmatter["knowledge"].(map[string]any)
	if !ok {
		t.Fatalf("Expected knowledge to be map, got %T", p.Frontmatter["knowledge"])
	}

	if knowledge["default_level"] != "public" {
		t.Errorf("Expected default_level 'public', got %v", knowledge["default_level"])
	}
}

func TestNPCAPIHandler_CreateNPC_WithTags(t *testing.T) {
	reg := setupTestRegistry(t)
	handler := &NPCAPIHandler{Reg: reg}

	body := `{
		"id": "arkanthys",
		"name": "Arkanthys",
		"body": "You are an ancient oracle.",
		"tags": ["ancient", "oracle", "vaultbound"]
	}`

	req := httptest.NewRequest(http.MethodPost, "/api/v2/npcs", bytes.NewBufferString(body))
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	if w.Code != http.StatusCreated {
		t.Errorf("Expected status 201, got %d: %s", w.Code, w.Body.String())
	}

	// Verify tags in response
	var resp apiResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("Failed to parse response: %v", err)
	}

	data := resp.Data.(map[string]any)
	tags := data["tags"].([]any)
	if len(tags) != 3 {
		t.Errorf("Expected 3 tags, got %d", len(tags))
	}

	// Verify tags in registry
	p, _ := reg.Get("arkanthys")
	storedTags := registry.GetTags(p)
	if len(storedTags) != 3 {
		t.Errorf("Expected 3 stored tags, got %d", len(storedTags))
	}
}

func TestNPCAPIHandler_CreateNPC_InvalidKnowledge(t *testing.T) {
	reg := setupTestRegistry(t)
	handler := &NPCAPIHandler{Reg: reg}

	// Invalid default_level
	body := `{
		"id": "invalid_npc",
		"body": "Test body.",
		"knowledge": {
			"default_level": "invalid_tier"
		}
	}`

	req := httptest.NewRequest(http.MethodPost, "/api/v2/npcs", bytes.NewBufferString(body))
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("Expected status 400 for invalid knowledge, got %d: %s", w.Code, w.Body.String())
	}

	var resp apiResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("Failed to parse response: %v", err)
	}

	if resp.Error == nil || resp.Error.Code != "INVALID_KNOWLEDGE_CONFIG" {
		t.Errorf("Expected INVALID_KNOWLEDGE_CONFIG error, got %+v", resp.Error)
	}
}

func TestNPCAPIHandler_CreateNPC_InvalidEntityLevel(t *testing.T) {
	reg := setupTestRegistry(t)
	handler := &NPCAPIHandler{Reg: reg}

	// Entity with missing level
	body := `{
		"id": "invalid_npc",
		"body": "Test body.",
		"knowledge": {
			"entities": [
				{"entity_id": "test", "level": ""}
			]
		}
	}`

	req := httptest.NewRequest(http.MethodPost, "/api/v2/npcs", bytes.NewBufferString(body))
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("Expected status 400 for missing entity level, got %d: %s", w.Code, w.Body.String())
	}
}

func TestNPCAPIHandler_CreateNPC_SchemaV1Full(t *testing.T) {
	reg := setupTestRegistry(t)
	handler := &NPCAPIHandler{Reg: reg}

	// Full Schema v1 NPC
	body := `{
		"id": "lorekeeper_v1",
		"name": "The Lorekeeper",
		"voice": "female_1",
		"tags": ["ancient", "knowledge"],
		"body": "You are the Lorekeeper.",
		"knowledge": {
			"default_level": "public",
			"worldview": "modern",
			"entities": [
				{
					"entity_id": "crystal_caves",
					"level": "insider",
					"allowed_facts": ["origin_story"]
				}
			],
			"rules": [
				{
					"match_world": ["thren"],
					"allow": ["deep_history"]
				}
			]
		}
	}`

	req := httptest.NewRequest(http.MethodPost, "/api/v2/npcs", bytes.NewBufferString(body))
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	if w.Code != http.StatusCreated {
		t.Errorf("Expected status 201, got %d: %s", w.Code, w.Body.String())
	}

	// Verify full config stored
	p, ok := reg.Get("lorekeeper_v1")
	if !ok {
		t.Fatal("NPC was not created")
	}

	cfg := registry.GetKnowledgeConfig(p)
	if cfg == nil {
		t.Fatal("Expected knowledge config")
	}

	if cfg.Worldview != "modern" {
		t.Errorf("Expected worldview 'modern', got %q", cfg.Worldview)
	}

	if len(cfg.Entities) != 1 {
		t.Errorf("Expected 1 entity, got %d", len(cfg.Entities))
	}

	if len(cfg.Rules) != 1 {
		t.Errorf("Expected 1 rule, got %d", len(cfg.Rules))
	}
}

func TestNPCAPIHandler_PatchNPC_WithTags(t *testing.T) {
	reg := setupTestRegistry(t)
	handler := &NPCAPIHandler{Reg: reg}

	// Add tags via PATCH
	body := `{"tags": ["patched", "tags"]}`

	req := httptest.NewRequest(http.MethodPatch, "/api/v2/npcs/test_npc", bytes.NewBufferString(body))
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d: %s", w.Code, w.Body.String())
	}

	// Verify tags in response
	var resp apiResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("Failed to parse response: %v", err)
	}

	data := resp.Data.(map[string]any)
	tags := data["tags"].([]any)
	if len(tags) != 2 {
		t.Errorf("Expected 2 tags, got %d", len(tags))
	}
}
