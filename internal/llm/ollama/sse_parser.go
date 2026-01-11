package ollama

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
)

// SSE response format from Ollama /api/generate endpoint.
type sseChunk struct {
	Response string `json:"response"`
	Done     bool   `json:"done"`
}

// parseSSEStream reads streaming JSON responses from the response body.
// Supports both SSE format (lines starting with "data: ") and NDJSON format (raw JSON per line).
// Ollama uses NDJSON format, not SSE, so we accept both for compatibility.
// Uses bufio.Reader instead of Scanner to handle lines >64KB.
// Calls the callback for each "response" field until "done":true is received.
func parseSSEStream(body io.Reader, callback func(string) error) error {
	reader := bufio.NewReader(body)

	for {
		// Read until newline (handles arbitrarily long lines)
		line, err := reader.ReadBytes('\n')
		if err != nil {
			// Return error as-is - let caller classify it
			// (Could be EOF, network error, context timeout, etc.)
			return err
		}

		// Trim whitespace
		line = bytes.TrimSpace(line)

		// Skip empty lines (SSE spec allows blank lines as keepalives)
		if len(line) == 0 {
			continue
		}

		// Ollama returns NDJSON (newline-delimited JSON), not SSE format
		// SSE lines start with "data: ", but Ollama just returns raw JSON
		var jsonData []byte
		if bytes.HasPrefix(line, []byte("data: ")) {
			// SSE format (for compatibility with other endpoints)
			jsonData = line[6:]
		} else {
			// NDJSON format (Ollama's actual format)
			jsonData = line
		}

		// Parse JSON chunk
		var chunk sseChunk
		if err := json.Unmarshal(jsonData, &chunk); err != nil {
			// Invalid JSON - treat as server error
			return fmt.Errorf("%w: invalid JSON in SSE stream: %v", ErrServer, err)
		}

		// If done, stop streaming
		if chunk.Done {
			return nil
		}

		// Emit response chunk via callback
		if chunk.Response != "" {
			if err := callback(chunk.Response); err != nil {
				// Callback requested abort
				return err
			}
		}
	}
}
