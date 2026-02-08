// internal/transport/graph_api.go
package transport

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"npc_service/internal/knowledge"
)

// GraphAPIHandler serves read-only knowledge graph data at /api/v1/graph/*
type GraphAPIHandler struct {
	store *knowledge.Store
}

// NewGraphAPIHandler creates a new handler for graph endpoints.
func NewGraphAPIHandler(store *knowledge.Store) *GraphAPIHandler {
	return &GraphAPIHandler{store: store}
}

// Response DTOs with discriminant "type" field for frontend node styling

// EntityResponse represents an entity node in the graph.
type EntityResponse struct {
	ID            string `json:"id"`
	Type          string `json:"type"`          // always "entity" (node kind discriminant)
	EntityType    string `json:"entity_type"`   // domain category (group, faction, place, etc.)
	CanonicalName string `json:"canonical_name"`
	Description   string `json:"description"`
}

// ClaimResponse represents a fact/claim node in the graph.
type ClaimResponse struct {
	ID          string  `json:"id"`
	Type        string  `json:"type"` // always "claim" (node kind discriminant)
	Text        string  `json:"text"`
	Tier        string  `json:"tier"`
	Confidence  float64 `json:"confidence"`
	SourceChunk string  `json:"source_chunk"`
}

// RelationResponse represents an edge between nodes.
type RelationResponse struct {
	ID         string  `json:"id"`
	Source     string  `json:"source"`
	Target     string  `json:"target"`
	Type       string  `json:"type"` // relation kind (located_in, member_of, etc.)
	Confidence float64 `json:"confidence,omitempty"`
}

// entitiesListResponse wraps entity list for JSON response.
type entitiesListResponse struct {
	Entities []EntityResponse `json:"entities"`
	Total    int              `json:"total"`
}

// claimsListResponse wraps claims list for JSON response.
type claimsListResponse struct {
	Claims []ClaimResponse `json:"claims"`
	Total  int             `json:"total"`
}

// relationsListResponse wraps relations list for JSON response.
type relationsListResponse struct {
	Relations []RelationResponse `json:"relations"`
	Total     int                `json:"total"`
}

// ServeHTTP routes requests to appropriate handlers.
func (h *GraphAPIHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		h.sendError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "Only GET is allowed")
		return
	}

	// Parse path: /api/v1/graph/entities, /api/v1/graph/claims, /api/v1/graph/relations
	path := strings.TrimPrefix(r.URL.Path, "/api/v1/graph/")

	switch path {
	case "entities":
		h.listEntities(w, r)
	case "claims":
		h.listClaims(w, r)
	case "relations":
		h.listRelations(w, r)
	default:
		h.sendError(w, http.StatusNotFound, "NOT_FOUND", "Unknown graph endpoint: "+path)
	}
}

// GET /api/v1/graph/entities
func (h *GraphAPIHandler) listEntities(w http.ResponseWriter, r *http.Request) {
	entities := h.store.All()

	responses := make([]EntityResponse, 0, len(entities))
	for _, e := range entities {
		responses = append(responses, EntityResponse{
			ID:            e.GraphEntityID,
			Type:          "entity",
			EntityType:    e.Category,
			CanonicalName: e.Name,
			Description:   e.Summary.OneLiner,
		})
	}

	h.sendJSON(w, http.StatusOK, apiResponse{
		Data: entitiesListResponse{
			Entities: responses,
			Total:    len(responses),
		},
		Meta: h.meta(),
	})
}

// GET /api/v1/graph/claims
func (h *GraphAPIHandler) listClaims(w http.ResponseWriter, r *http.Request) {
	entities := h.store.All()

	var claims []ClaimResponse
	for _, e := range entities {
		for _, f := range e.CanonicalFacts {
			claims = append(claims, ClaimResponse{
				ID:          f.GraphClaimID,
				Type:        "claim",
				Text:        f.Text,
				Tier:        f.Tier,
				Confidence:  1.0, // Facts from entities are canonical
				SourceChunk: e.GraphEntityID,
			})
		}
	}

	h.sendJSON(w, http.StatusOK, apiResponse{
		Data: claimsListResponse{
			Claims: claims,
			Total:  len(claims),
		},
		Meta: h.meta(),
	})
}

// GET /api/v1/graph/relations
func (h *GraphAPIHandler) listRelations(w http.ResponseWriter, r *http.Request) {
	entities := h.store.All()

	var relations []RelationResponse
	relID := 0
	for _, e := range entities {
		for _, rel := range e.Relations.Related {
			relID++
			relations = append(relations, RelationResponse{
				ID:         rel.GraphEntityID, // Use the relation's graph ID if available
				Source:     e.GraphEntityID,
				Target:     rel.GraphEntityID,
				Type:       rel.Relation,
				Confidence: 1.0,
			})
		}
	}

	h.sendJSON(w, http.StatusOK, apiResponse{
		Data: relationsListResponse{
			Relations: relations,
			Total:     len(relations),
		},
		Meta: h.meta(),
	})
}

// Helper methods (reuse apiResponse from npc_api.go)

func (h *GraphAPIHandler) sendJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}

func (h *GraphAPIHandler) sendError(w http.ResponseWriter, status int, code, message string) {
	h.sendJSON(w, status, apiResponse{
		Error: &apiError{
			Code:    code,
			Message: message,
		},
		Meta: h.meta(),
	})
}

func (h *GraphAPIHandler) meta() *apiMeta {
	return &apiMeta{
		Timestamp: time.Now().UTC().Format(time.RFC3339),
	}
}
