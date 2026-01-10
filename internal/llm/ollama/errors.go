package ollama

import "errors"

// Typed error sentinels for integration with Executor's fallback policies.
// These errors allow the Executor to decide whether to retry with a fallback model.

var (
	// ErrTimeout indicates the LLM generation exceeded the configured timeout.
	// Triggered when the child context (per-request timeout) expires.
	ErrTimeout = errors.New("llm timeout")

	// ErrNetwork indicates a network-level failure (connection reset, DNS failure, etc.).
	ErrNetwork = errors.New("llm network error")

	// ErrServer indicates the LLM server returned a 5xx error or invalid response.
	ErrServer = errors.New("llm server error")

	// ErrModelMissing indicates the requested model is not loaded on the Ollama server.
	// Typically triggered by HTTP 404 with "model not found" in the response.
	ErrModelMissing = errors.New("llm model not loaded")
)
