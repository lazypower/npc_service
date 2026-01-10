package executor

import "npc_service/internal/llm"

// LLMTask represents a queued LLM generation request.
type LLMTask struct {
	Req      llm.GenerateRequest
	Callback llm.DeltaCallback
	ResultCh chan error
}
