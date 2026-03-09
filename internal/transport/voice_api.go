// internal/transport/voice_api.go
package transport

import (
	"encoding/json"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"npc_service/internal/registry"
	"npc_service/internal/tts/voices"
)

// VoiceAPIHandler handles voice library management at /api/v1/voices
type VoiceAPIHandler struct {
	Library *voices.Library
	Reg     registry.Registry
}

// Voice DTOs

type voiceSummary struct {
	Name           string   `json:"name"`
	HasTranscript  bool     `json:"has_transcript"`
	FileSizeBytes  int      `json:"file_size_bytes"`
	UsedBy         []string `json:"used_by"`
}

type voiceListResponse struct {
	Voices []voiceSummary `json:"voices"`
	Total  int            `json:"total"`
}

// ServeHTTP routes requests to appropriate voice handlers
func (h *VoiceAPIHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// Parse path: /api/v1/voices or /api/v1/voices/{name} or /api/v1/voices/{name}/preview etc.
	path := strings.TrimPrefix(r.URL.Path, "/api/v1/voices")
	path = strings.TrimPrefix(path, "/")

	// Split path into segments
	segments := strings.SplitN(path, "/", 2)
	name := segments[0]
	action := ""
	if len(segments) > 1 {
		action = segments[1]
	}

	switch {
	case name == "" && r.Method == http.MethodGet:
		h.listVoices(w, r)
	case name == "" && r.Method == http.MethodPost:
		h.uploadVoice(w, r)
	case name != "" && action == "" && r.Method == http.MethodGet:
		h.getVoice(w, r, name)
	case name != "" && action == "" && r.Method == http.MethodDelete:
		h.deleteVoice(w, r, name)
	case name != "" && action == "preview" && r.Method == http.MethodGet:
		h.previewVoice(w, r, name)
	case name != "" && action == "test" && r.Method == http.MethodPost:
		h.testVoice(w, r, name)
	default:
		h.sendError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "Method not allowed")
	}
}

// GET /api/v1/voices
func (h *VoiceAPIHandler) listVoices(w http.ResponseWriter, r *http.Request) {
	names := h.Library.List()
	usedByMap := h.buildUsedByMap()

	voiceList := make([]voiceSummary, 0, len(names))
	for _, name := range names {
		v, err := h.Library.Get(name)
		if err != nil {
			continue
		}
		usedBy := usedByMap[name]
		if usedBy == nil {
			usedBy = []string{}
		}
		voiceList = append(voiceList, voiceSummary{
			Name:          name,
			HasTranscript: v.Transcript != "",
			FileSizeBytes: len(v.AudioData),
			UsedBy:        usedBy,
		})
	}

	h.sendJSON(w, http.StatusOK, apiResponse{
		Data: voiceListResponse{
			Voices: voiceList,
			Total:  len(voiceList),
		},
		Meta: h.meta(),
	})
}

// GET /api/v1/voices/{name}
func (h *VoiceAPIHandler) getVoice(w http.ResponseWriter, r *http.Request, name string) {
	v, err := h.Library.Get(name)
	if err != nil {
		h.sendError(w, http.StatusNotFound, "VOICE_NOT_FOUND", "Voice not found: "+name)
		return
	}

	usedByMap := h.buildUsedByMap()
	usedBy := usedByMap[name]
	if usedBy == nil {
		usedBy = []string{}
	}

	h.sendJSON(w, http.StatusOK, apiResponse{
		Data: voiceSummary{
			Name:          v.Name,
			HasTranscript: v.Transcript != "",
			FileSizeBytes: len(v.AudioData),
			UsedBy:        usedBy,
		},
		Meta: h.meta(),
	})
}

// POST /api/v1/voices (multipart form: "name", "audio" file, optional "transcript")
func (h *VoiceAPIHandler) uploadVoice(w http.ResponseWriter, r *http.Request) {
	// Limit upload size to 50MB
	r.Body = http.MaxBytesReader(w, r.Body, 50<<20)

	if err := r.ParseMultipartForm(50 << 20); err != nil {
		h.sendError(w, http.StatusBadRequest, "INVALID_FORM", "Invalid multipart form: "+err.Error())
		return
	}

	name := r.FormValue("name")
	if name == "" {
		h.sendError(w, http.StatusBadRequest, "MISSING_FIELD", "Field 'name' is required")
		return
	}

	file, _, err := r.FormFile("audio")
	if err != nil {
		h.sendError(w, http.StatusBadRequest, "MISSING_FIELD", "Field 'audio' file is required")
		return
	}
	defer file.Close()

	audioData, err := io.ReadAll(file)
	if err != nil {
		h.sendError(w, http.StatusInternalServerError, "READ_ERROR", "Failed to read audio file")
		return
	}

	transcript := r.FormValue("transcript")

	if err := h.Library.Add(name, audioData, transcript); err != nil {
		if strings.Contains(err.Error(), "already exists") {
			h.sendError(w, http.StatusConflict, "VOICE_ALREADY_EXISTS", err.Error())
			return
		}
		log.Printf("Failed to add voice %s: %v", name, err)
		h.sendError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to add voice")
		return
	}

	log.Printf("Added voice: %s", name)

	h.sendJSON(w, http.StatusCreated, apiResponse{
		Data: voiceSummary{
			Name:          name,
			HasTranscript: transcript != "",
			FileSizeBytes: len(audioData),
			UsedBy:        []string{},
		},
		Meta: h.meta(),
	})
}

// DELETE /api/v1/voices/{name}
func (h *VoiceAPIHandler) deleteVoice(w http.ResponseWriter, r *http.Request, name string) {
	if err := h.Library.Remove(name); err != nil {
		if strings.Contains(err.Error(), "not found") {
			h.sendError(w, http.StatusNotFound, "VOICE_NOT_FOUND", "Voice not found: "+name)
			return
		}
		log.Printf("Failed to delete voice %s: %v", name, err)
		h.sendError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to delete voice")
		return
	}

	log.Printf("Deleted voice: %s", name)

	w.WriteHeader(http.StatusNoContent)
}

// GET /api/v1/voices/{name}/preview
func (h *VoiceAPIHandler) previewVoice(w http.ResponseWriter, r *http.Request, name string) {
	v, err := h.Library.Get(name)
	if err != nil {
		h.sendError(w, http.StatusNotFound, "VOICE_NOT_FOUND", "Voice not found: "+name)
		return
	}

	w.Header().Set("Content-Type", "audio/wav")
	w.Header().Set("Content-Disposition", "inline; filename=\""+name+".wav\"")
	w.WriteHeader(http.StatusOK)
	w.Write(v.AudioData)
}

// POST /api/v1/voices/{name}/test - synthesize test text (not implemented)
func (h *VoiceAPIHandler) testVoice(w http.ResponseWriter, r *http.Request, name string) {
	h.sendError(w, http.StatusNotImplemented, "NOT_IMPLEMENTED", "Voice test synthesis is not yet implemented")
}

// buildUsedByMap scans all NPCs and maps voice name -> list of NPC IDs using it.
func (h *VoiceAPIHandler) buildUsedByMap() map[string][]string {
	usedBy := make(map[string][]string)
	personas := h.Reg.List()
	for _, p := range personas {
		if p.Voice != "" {
			usedBy[p.Voice] = append(usedBy[p.Voice], p.ID)
		}
	}
	return usedBy
}

// Helper methods - same pattern as NPCAPIHandler

func (h *VoiceAPIHandler) sendJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

func (h *VoiceAPIHandler) sendError(w http.ResponseWriter, status int, code, message string) {
	h.sendJSON(w, status, apiResponse{
		Error: &apiError{
			Code:    code,
			Message: message,
		},
		Meta: h.meta(),
	})
}

func (h *VoiceAPIHandler) meta() *apiMeta {
	return &apiMeta{
		Timestamp: time.Now().UTC().Format(time.RFC3339),
	}
}
