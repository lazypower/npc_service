// internal/transport/npc_api.go
package transport

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"npc_service/internal/registry"
)

// NPCAPIHandler handles CRUD operations for NPCs at /api/v2/npcs
type NPCAPIHandler struct {
	Reg registry.MutableRegistry
}

// Response envelope for API responses
type apiResponse struct {
	Data  any       `json:"data,omitempty"`
	Error *apiError `json:"error,omitempty"`
	Meta  *apiMeta  `json:"meta,omitempty"`
}

type apiError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type apiMeta struct {
	Timestamp string `json:"timestamp"`
}

// NPC DTOs
type npcSummary struct {
	ID                 string   `json:"id"`
	Name               string   `json:"name,omitempty"`
	Voice              string   `json:"voice,omitempty"`
	VoiceSpeed         float64  `json:"voice_speed,omitempty"`
	VoicePitch         int      `json:"voice_pitch,omitempty"`
	Tags               []string `json:"tags,omitempty"`
	HasKnowledgeConfig bool     `json:"has_knowledge_config"`
}

type npcDetail struct {
	ID          string         `json:"id"`
	Name        string         `json:"name,omitempty"`
	Voice       string         `json:"voice,omitempty"`
	VoiceSpeed  float64        `json:"voice_speed,omitempty"`
	VoicePitch  int            `json:"voice_pitch,omitempty"`
	Tags        []string       `json:"tags,omitempty"`
	Body        string         `json:"body"`
	Frontmatter map[string]any `json:"frontmatter,omitempty"`
}

type npcListResponse struct {
	NPCs  []npcSummary `json:"npcs"`
	Total int          `json:"total"`
}

type npcCreateRequest struct {
	ID         string         `json:"id"`
	Name       string         `json:"name,omitempty"`
	Voice      string         `json:"voice,omitempty"`
	VoiceSpeed float64        `json:"voice_speed,omitempty"`
	VoicePitch int            `json:"voice_pitch,omitempty"`
	Tags       []string       `json:"tags,omitempty"`
	Body       string         `json:"body"`
	Knowledge  map[string]any `json:"knowledge,omitempty"`
}

type npcUpdateRequest struct {
	Name       string         `json:"name,omitempty"`
	Voice      string         `json:"voice,omitempty"`
	VoiceSpeed *float64       `json:"voice_speed,omitempty"`
	VoicePitch *int           `json:"voice_pitch,omitempty"`
	Tags       []string       `json:"tags,omitempty"`
	Body       string         `json:"body,omitempty"`
	Knowledge  map[string]any `json:"knowledge,omitempty"`
}

// ServeHTTP routes requests to appropriate handlers
func (h *NPCAPIHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// Parse path: /api/v2/npcs or /api/v2/npcs/{id}
	path := strings.TrimPrefix(r.URL.Path, "/api/v2/npcs")
	path = strings.TrimPrefix(path, "/")

	switch {
	case path == "" && r.Method == http.MethodGet:
		h.listNPCs(w, r)
	case path == "" && r.Method == http.MethodPost:
		h.createNPC(w, r)
	case path != "" && r.Method == http.MethodGet:
		h.getNPC(w, r, path)
	case path != "" && r.Method == http.MethodPut:
		h.updateNPC(w, r, path)
	case path != "" && r.Method == http.MethodPatch:
		h.patchNPC(w, r, path)
	case path != "" && r.Method == http.MethodDelete:
		h.deleteNPC(w, r, path)
	default:
		h.sendError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "Method not allowed")
	}
}

// GET /api/v2/npcs
func (h *NPCAPIHandler) listNPCs(w http.ResponseWriter, r *http.Request) {
	personas := h.Reg.List()

	npcs := make([]npcSummary, 0, len(personas))
	for _, p := range personas {
		_, hasKnowledge := p.Frontmatter["knowledge"]
		npcs = append(npcs, npcSummary{
			ID:                 p.ID,
			Name:               p.Name,
			Voice:              p.Voice,
			VoiceSpeed:         p.VoiceSpeed,
			VoicePitch:         p.VoicePitch,
			Tags:               registry.GetTags(p),
			HasKnowledgeConfig: hasKnowledge,
		})
	}

	h.sendJSON(w, http.StatusOK, apiResponse{
		Data: npcListResponse{
			NPCs:  npcs,
			Total: len(npcs),
		},
		Meta: h.meta(),
	})
}

// GET /api/v2/npcs/{id}
func (h *NPCAPIHandler) getNPC(w http.ResponseWriter, r *http.Request, npcID string) {
	persona, ok := h.Reg.Get(npcID)
	if !ok {
		h.sendError(w, http.StatusNotFound, "NPC_NOT_FOUND", "NPC not found: "+npcID)
		return
	}

	h.sendJSON(w, http.StatusOK, apiResponse{
		Data: npcDetail{
			ID:          persona.ID,
			Name:        persona.Name,
			Voice:       persona.Voice,
			VoiceSpeed:  persona.VoiceSpeed,
			VoicePitch:  persona.VoicePitch,
			Tags:        registry.GetTags(persona),
			Body:        persona.Body,
			Frontmatter: persona.Frontmatter,
		},
		Meta: h.meta(),
	})
}

// POST /api/v2/npcs
func (h *NPCAPIHandler) createNPC(w http.ResponseWriter, r *http.Request) {
	var req npcCreateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.sendError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid JSON: "+err.Error())
		return
	}

	// Validate required fields
	if req.ID == "" {
		h.sendError(w, http.StatusBadRequest, "MISSING_FIELD", "Field 'id' is required")
		return
	}
	if req.Body == "" {
		h.sendError(w, http.StatusBadRequest, "MISSING_FIELD", "Field 'body' is required")
		return
	}

	// Build frontmatter
	frontmatter := make(map[string]any)
	frontmatter["id"] = req.ID
	if req.Name != "" {
		frontmatter["name"] = req.Name
	}
	if req.Voice != "" {
		frontmatter["voice"] = req.Voice
	}
	if req.VoiceSpeed != 0 && req.VoiceSpeed != 1.0 {
		frontmatter["voice_speed"] = req.VoiceSpeed
	}
	if req.VoicePitch != 0 {
		frontmatter["voice_pitch"] = req.VoicePitch
	}
	if len(req.Tags) > 0 {
		frontmatter["tags"] = req.Tags
	}
	if req.Knowledge != nil {
		frontmatter["knowledge"] = req.Knowledge
	}

	voiceSpeed := req.VoiceSpeed
	if voiceSpeed == 0 {
		voiceSpeed = 1.0
	}

	persona := registry.Persona{
		ID:          req.ID,
		Name:        req.Name,
		Voice:       req.Voice,
		VoiceSpeed:  voiceSpeed,
		VoicePitch:  req.VoicePitch,
		Frontmatter: frontmatter,
		Body:        req.Body,
	}

	// Validate knowledge config if provided (use raw config before normalization)
	if req.Knowledge != nil {
		cfg := registry.GetRawKnowledgeConfig(persona)
		if err := registry.ValidateKnowledgeConfig(cfg); err != nil {
			h.sendError(w, http.StatusBadRequest, "INVALID_KNOWLEDGE_CONFIG", err.Error())
			return
		}
	}

	if err := h.Reg.Add(persona); err != nil {
		if errors.Is(err, registry.ErrNPCAlreadyExists) {
			h.sendError(w, http.StatusConflict, "NPC_ALREADY_EXISTS", "NPC already exists: "+req.ID)
			return
		}
		if errors.Is(err, registry.ErrInvalidID) {
			h.sendError(w, http.StatusBadRequest, "INVALID_ID", err.Error())
			return
		}
		log.Printf("Failed to create NPC %s: %v", req.ID, err)
		h.sendError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to create NPC")
		return
	}

	log.Printf("Created NPC: %s", req.ID)

	h.sendJSON(w, http.StatusCreated, apiResponse{
		Data: npcDetail{
			ID:          persona.ID,
			Name:        persona.Name,
			Voice:       persona.Voice,
			VoiceSpeed:  persona.VoiceSpeed,
			VoicePitch:  persona.VoicePitch,
			Tags:        req.Tags,
			Body:        persona.Body,
			Frontmatter: persona.Frontmatter,
		},
		Meta: h.meta(),
	})
}

// PUT /api/v2/npcs/{id} - full replacement
func (h *NPCAPIHandler) updateNPC(w http.ResponseWriter, r *http.Request, npcID string) {
	var req npcCreateRequest // reuse, ID from path
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.sendError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid JSON: "+err.Error())
		return
	}

	// Body is required for full replacement
	if req.Body == "" {
		h.sendError(w, http.StatusBadRequest, "MISSING_FIELD", "Field 'body' is required for PUT")
		return
	}

	// Build frontmatter
	frontmatter := make(map[string]any)
	frontmatter["id"] = npcID
	if req.Name != "" {
		frontmatter["name"] = req.Name
	}
	if req.Voice != "" {
		frontmatter["voice"] = req.Voice
	}
	if req.VoiceSpeed != 0 && req.VoiceSpeed != 1.0 {
		frontmatter["voice_speed"] = req.VoiceSpeed
	}
	if req.VoicePitch != 0 {
		frontmatter["voice_pitch"] = req.VoicePitch
	}
	if len(req.Tags) > 0 {
		frontmatter["tags"] = req.Tags
	}
	if req.Knowledge != nil {
		frontmatter["knowledge"] = req.Knowledge
	}

	voiceSpeed := req.VoiceSpeed
	if voiceSpeed == 0 {
		voiceSpeed = 1.0
	}

	persona := registry.Persona{
		ID:          npcID,
		Name:        req.Name,
		Voice:       req.Voice,
		VoiceSpeed:  voiceSpeed,
		VoicePitch:  req.VoicePitch,
		Frontmatter: frontmatter,
		Body:        req.Body,
	}

	// Validate knowledge config if provided (use raw config before normalization)
	if req.Knowledge != nil {
		cfg := registry.GetRawKnowledgeConfig(persona)
		if err := registry.ValidateKnowledgeConfig(cfg); err != nil {
			h.sendError(w, http.StatusBadRequest, "INVALID_KNOWLEDGE_CONFIG", err.Error())
			return
		}
	}

	if err := h.Reg.Update(npcID, persona); err != nil {
		if errors.Is(err, registry.ErrNPCNotFound) {
			h.sendError(w, http.StatusNotFound, "NPC_NOT_FOUND", "NPC not found: "+npcID)
			return
		}
		log.Printf("Failed to update NPC %s: %v", npcID, err)
		h.sendError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to update NPC")
		return
	}

	log.Printf("Updated NPC: %s", npcID)

	h.sendJSON(w, http.StatusOK, apiResponse{
		Data: npcDetail{
			ID:          persona.ID,
			Name:        persona.Name,
			Voice:       persona.Voice,
			VoiceSpeed:  persona.VoiceSpeed,
			VoicePitch:  persona.VoicePitch,
			Tags:        req.Tags,
			Body:        persona.Body,
			Frontmatter: persona.Frontmatter,
		},
		Meta: h.meta(),
	})
}

// PATCH /api/v2/npcs/{id} - partial update
func (h *NPCAPIHandler) patchNPC(w http.ResponseWriter, r *http.Request, npcID string) {
	// Get existing persona
	existing, ok := h.Reg.Get(npcID)
	if !ok {
		h.sendError(w, http.StatusNotFound, "NPC_NOT_FOUND", "NPC not found: "+npcID)
		return
	}

	var req npcUpdateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.sendError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid JSON: "+err.Error())
		return
	}

	// Merge fields
	if req.Name != "" {
		existing.Name = req.Name
		existing.Frontmatter["name"] = req.Name
	}
	if req.Voice != "" {
		existing.Voice = req.Voice
		existing.Frontmatter["voice"] = req.Voice
	}
	if req.VoiceSpeed != nil {
		existing.VoiceSpeed = *req.VoiceSpeed
		if *req.VoiceSpeed != 1.0 {
			existing.Frontmatter["voice_speed"] = *req.VoiceSpeed
		} else {
			delete(existing.Frontmatter, "voice_speed")
		}
	}
	if req.VoicePitch != nil {
		existing.VoicePitch = *req.VoicePitch
		if *req.VoicePitch != 0 {
			existing.Frontmatter["voice_pitch"] = *req.VoicePitch
		} else {
			delete(existing.Frontmatter, "voice_pitch")
		}
	}
	if len(req.Tags) > 0 {
		existing.Frontmatter["tags"] = req.Tags
	}
	if req.Body != "" {
		existing.Body = req.Body
	}
	if req.Knowledge != nil {
		existing.Frontmatter["knowledge"] = req.Knowledge
	}

	// Validate knowledge config if updated (use raw config before normalization)
	if req.Knowledge != nil {
		cfg := registry.GetRawKnowledgeConfig(existing)
		if err := registry.ValidateKnowledgeConfig(cfg); err != nil {
			h.sendError(w, http.StatusBadRequest, "INVALID_KNOWLEDGE_CONFIG", err.Error())
			return
		}
	}

	if err := h.Reg.Update(npcID, existing); err != nil {
		log.Printf("Failed to patch NPC %s: %v", npcID, err)
		h.sendError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to update NPC")
		return
	}

	log.Printf("Patched NPC: %s", npcID)

	h.sendJSON(w, http.StatusOK, apiResponse{
		Data: npcDetail{
			ID:          existing.ID,
			Name:        existing.Name,
			Voice:       existing.Voice,
			VoiceSpeed:  existing.VoiceSpeed,
			VoicePitch:  existing.VoicePitch,
			Tags:        registry.GetTags(existing),
			Body:        existing.Body,
			Frontmatter: existing.Frontmatter,
		},
		Meta: h.meta(),
	})
}

// DELETE /api/v2/npcs/{id}
func (h *NPCAPIHandler) deleteNPC(w http.ResponseWriter, r *http.Request, npcID string) {
	if err := h.Reg.Remove(npcID); err != nil {
		if errors.Is(err, registry.ErrNPCNotFound) {
			h.sendError(w, http.StatusNotFound, "NPC_NOT_FOUND", "NPC not found: "+npcID)
			return
		}
		log.Printf("Failed to delete NPC %s: %v", npcID, err)
		h.sendError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to delete NPC")
		return
	}

	log.Printf("Deleted NPC: %s", npcID)

	w.WriteHeader(http.StatusNoContent)
}

// Helper methods

func (h *NPCAPIHandler) sendJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}

func (h *NPCAPIHandler) sendError(w http.ResponseWriter, status int, code, message string) {
	h.sendJSON(w, status, apiResponse{
		Error: &apiError{
			Code:    code,
			Message: message,
		},
		Meta: h.meta(),
	})
}

func (h *NPCAPIHandler) meta() *apiMeta {
	return &apiMeta{
		Timestamp: time.Now().UTC().Format(time.RFC3339),
	}
}
