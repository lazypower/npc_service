package queue

import (
	"npc_service/internal/context/hysteresis"
	"npc_service/internal/registry"
)

// PostClassificationJob captures the data needed for post-LLM classification.
type PostClassificationJob struct {
	SessionID string
	Window    hysteresis.Window3
	NPCReply  string
	Persona   registry.Persona
}
