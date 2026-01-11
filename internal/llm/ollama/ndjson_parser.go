package ollama

import (
    "bufio"
    "encoding/json"
    "io"
    "strings"
)

// NDJSONChunk represents one parsed line from an NDJSON stream.
// Ollama sends chunks like: {"delta":"hi"} and final: {"done":true}
type NDJSONChunk struct {
    Delta string `json:"delta,omitempty"`
    Done  bool   `json:"done,omitempty"`
}

// NDJSONParser turns an io.Reader into a streaming NDJSON decoder.
type NDJSONParser struct {
    r *bufio.Reader
}

// NewNDJSONParser creates a new parser from a reader.
func NewNDJSONParser(r io.Reader) *NDJSONParser {
    return &NDJSONParser{
        r: bufio.NewReader(r),
    }
}

// Next reads the next valid NDJSON chunk.
// Returns:
//   - (chunk, nil) for a valid delta
//   - (chunk{Done:true}, io.EOF) when the stream ends normally
//   - (_, io.EOF) for harmless termination
//   - (_, io.ErrUnexpectedEOF) for truncated final JSON
//   - (_, fatalErr) if a *real* I/O error occurs (rare)
func (p *NDJSONParser) Next() (NDJSONChunk, error) {
    for {
        line, err := p.r.ReadString('\n')

        // If EOF but we have some content, try to parse it
        if err == io.EOF && len(line) > 0 {
            line = strings.TrimSpace(line)

            var chunk NDJSONChunk
            if jerr := json.Unmarshal([]byte(line), &chunk); jerr == nil {
                if chunk.Done {
                    return chunk, io.EOF
                }
                return chunk, io.ErrUnexpectedEOF
            }

            // If it's not JSON but EOF, just treat as final frame
            return NDJSONChunk{}, io.EOF
        }

        // Real I/O error?
        if err != nil {
            return NDJSONChunk{}, err
        }

        // Clean up whitespace
        line = strings.TrimSpace(line)
        if line == "" || line == "{}" {
            // Ollama sends these; ignore them silently
            continue
        }

        // Parse JSON object
        var chunk NDJSONChunk
        if jerr := json.Unmarshal([]byte(line), &chunk); jerr != nil {
            // Ignore malformed frames — Ollama sometimes sends non-delta lines
            continue
        }

        // Proper end of stream
        if chunk.Done {
            return chunk, io.EOF
        }

        // Support alternative keys: sometimes it's {"response": "..."}
        if chunk.Delta == "" {
            var alt map[string]interface{}
            if jerr := json.Unmarshal([]byte(line), &alt); jerr == nil {
                if v, ok := alt["response"]; ok {
                    if s, ok := v.(string); ok {
                        chunk.Delta = s
                    }
                }
            }
        }

        // If it's STILL empty, skip it
        if chunk.Delta == "" {
            continue
        }

        // Valid delta frame
        return chunk, nil
    }
}
