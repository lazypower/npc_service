package ollama

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

// OllamaChunk represents a single NDJSON line from Ollama's streaming response.
// Ollama streams output as newline-delimited JSON (NDJSON), NOT Server-Sent Events.
// Each line is a complete JSON object with model, response text, and done flag.
type OllamaChunk struct {
	Model    string `json:"model"`
	Response string `json:"response"`
	Done     bool   `json:"done"`
}

// parseSSEStream reads NDJSON streaming responses from Ollama.
// Despite the name (kept for backward compatibility), this parses NDJSON, not SSE.
// Ollama sends one JSON object per line, terminated with a chunk where done=true.
//
// The function:
// - Uses bufio.Scanner to read line-by-line
// - Skips empty lines (keepalive or trailing whitespace)
// - Unmarshals each line into OllamaChunk
// - Calls the callback with each response text fragment
// - Stops when done=true is received
// - Returns nil on successful completion, error otherwise
func parseSSEStream(body io.Reader, callback func(string) error) error {
	scanner := bufio.NewScanner(body)

	// Set a large max token size to handle long responses (default is 64KB)
	// Ollama can send large chunks, especially for code or verbose responses
	const maxTokenSize = 1024 * 1024 // 1MB
	buf := make([]byte, maxTokenSize)
	scanner.Buffer(buf, maxTokenSize)

	for scanner.Scan() {
		line := scanner.Text()

		// Skip empty lines - Ollama sometimes sends these as keepalives
		// or there may be trailing whitespace
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		// Parse the NDJSON line into OllamaChunk
		var chunk OllamaChunk
		if err := json.Unmarshal([]byte(line), &chunk); err != nil {
			// Invalid JSON - this is a server error, possibly corrupted stream
			return fmt.Errorf("%w: invalid JSON in NDJSON stream (line: %q): %v", ErrServer, line, err)
		}

		// If this is the final chunk (done=true), stop streaming
		// Ollama sends a final chunk with done=true and empty response
		if chunk.Done {
			return nil
		}

		// Emit the response text fragment via callback
		// Some chunks may have empty response text (e.g., metadata chunks)
		if chunk.Response != "" {
			if err := callback(chunk.Response); err != nil {
				// Callback requested abort (e.g., client disconnect, context cancel)
				return err
			}
		}
	}

	// Check for scanner errors (e.g., token too large, I/O errors)
	if err := scanner.Err(); err != nil {
		// Scanner error - could be network issue, context timeout, or malformed input
		// Let the caller classify the error type (network vs timeout vs other)
		return fmt.Errorf("NDJSON scanner error: %w", err)
	}

	// If we reach here without seeing done=true, the stream was incomplete
	// This could happen if Ollama crashes or the connection drops
	return fmt.Errorf("%w: NDJSON stream ended without done=true", ErrServer)
}
