package transport

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"npc_service/internal/knowledge"
)

func setupTestStore() *knowledge.Store {
	store := knowledge.NewStore(knowledge.DefaultStoreConfig())

	// Add test entities
	store.Add(&knowledge.Entity{
		ID:            "ornata",
		Name:          "Ornata",
		GraphEntityID: "e001",
		Category:      "group",
		Summary: knowledge.EntitySummary{
			OneLiner: "A lineage with gold lattice bones.",
		},
		CanonicalFacts: []knowledge.Fact{
			{
				ID:           "f1",
				Text:         "The Ornata possess gold lattice bones.",
				GraphClaimID: "c001",
			},
			{
				ID:           "f2",
				Text:         "Ornata are known for their resilience.",
				GraphClaimID: "c002",
			},
		},
		Relations: knowledge.EntityRelations{
			Related: []knowledge.RelatedEntity{
				{
					Type:          "place",
					ID:            "crystal_caves",
					Relation:      "located_in",
					GraphEntityID: "e002",
				},
			},
		},
	})

	store.Add(&knowledge.Entity{
		ID:            "crystal_caves",
		Name:          "Crystal Caves",
		GraphEntityID: "e002",
		Category:      "place",
		Summary: knowledge.EntitySummary{
			OneLiner: "Underground caverns filled with luminescent crystals.",
		},
		CanonicalFacts: []knowledge.Fact{
			{
				ID:           "f3",
				Text:         "The Crystal Caves glow with inner light.",
				GraphClaimID: "c003",
			},
		},
	})

	return store
}

func TestGraphAPIHandler_ListEntities(t *testing.T) {
	store := setupTestStore()
	handler := NewGraphAPIHandler(store)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/graph/entities", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rec.Code)
	}

	var resp apiResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to parse response: %v", err)
	}

	if resp.Error != nil {
		t.Fatalf("unexpected error: %s", resp.Error.Message)
	}

	data, ok := resp.Data.(map[string]any)
	if !ok {
		t.Fatalf("expected data to be a map")
	}

	entities, ok := data["entities"].([]any)
	if !ok {
		t.Fatalf("expected entities to be an array")
	}

	if len(entities) != 2 {
		t.Errorf("expected 2 entities, got %d", len(entities))
	}

	// Verify entity structure
	for _, e := range entities {
		entity := e.(map[string]any)
		if entity["type"] != "entity" {
			t.Errorf("expected type 'entity', got %v", entity["type"])
		}
		if entity["id"] == nil {
			t.Error("expected id to be set")
		}
		if entity["canonical_name"] == nil {
			t.Error("expected canonical_name to be set")
		}
	}
}

func TestGraphAPIHandler_ListClaims(t *testing.T) {
	store := setupTestStore()
	handler := NewGraphAPIHandler(store)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/graph/claims", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rec.Code)
	}

	var resp apiResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to parse response: %v", err)
	}

	data := resp.Data.(map[string]any)
	claims := data["claims"].([]any)

	// 2 facts from ornata + 1 from crystal_caves = 3
	if len(claims) != 3 {
		t.Errorf("expected 3 claims, got %d", len(claims))
	}

	// Verify claim structure
	for _, c := range claims {
		claim := c.(map[string]any)
		if claim["type"] != "claim" {
			t.Errorf("expected type 'claim', got %v", claim["type"])
		}
		if claim["text"] == nil {
			t.Error("expected text to be set")
		}
		if claim["source_chunk"] == nil {
			t.Error("expected source_chunk to be set")
		}
	}
}

func TestGraphAPIHandler_ListRelations(t *testing.T) {
	store := setupTestStore()
	handler := NewGraphAPIHandler(store)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/graph/relations", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rec.Code)
	}

	var resp apiResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to parse response: %v", err)
	}

	data := resp.Data.(map[string]any)
	relations := data["relations"].([]any)

	// 1 relation from ornata -> crystal_caves
	if len(relations) != 1 {
		t.Errorf("expected 1 relation, got %d", len(relations))
	}

	// Verify relation structure
	rel := relations[0].(map[string]any)
	if rel["source"] != "e001" {
		t.Errorf("expected source 'e001', got %v", rel["source"])
	}
	if rel["target"] != "e002" {
		t.Errorf("expected target 'e002', got %v", rel["target"])
	}
	if rel["type"] != "located_in" {
		t.Errorf("expected type 'located_in', got %v", rel["type"])
	}
}

func TestGraphAPIHandler_MethodNotAllowed(t *testing.T) {
	store := setupTestStore()
	handler := NewGraphAPIHandler(store)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/graph/entities", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("expected status 405, got %d", rec.Code)
	}
}

func TestGraphAPIHandler_NotFound(t *testing.T) {
	store := setupTestStore()
	handler := NewGraphAPIHandler(store)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/graph/unknown", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Errorf("expected status 404, got %d", rec.Code)
	}
}
