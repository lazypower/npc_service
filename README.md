# Asterine Router

A Go-based multi-NPC interaction service with real-time streaming LLM and TTS capabilities for tabletop RPG applications.

## Features

- **Multi-NPC Routing**: Single service serving multiple unique NPC profiles
- **Low-Latency Streaming**: True streaming via interleaved JSON text and Binary PCM audio
- **Short-Term Memory**: Per-NPC session context with 120s idle reset
- **Graceful Degradation**: Fallback responses if LLM or TTS services fail
- **Dual Interfaces**: WebSocket (primary) and HTTP POST (fallback)

## Quick Start

### Prerequisites

1. **Devbox** (recommended) or Go 1.25+
2. **LLM Service**: OpenAI-compatible endpoint (e.g., Ollama)
3. **TTS Service** (optional): PCM audio streaming endpoint

### Running with Devbox

```bash
# Install dependencies
devbox install

# Run the server
devbox run go run cmd/asterine-router/main.go
```

### Running with Go

```bash
# Build
go build -o asterine-router cmd/asterine-router/main.go

# Run
./asterine-router
```

The server will start on port 8080 (configurable in `router.yaml`).

### Using Just (Recommended)

The project includes a Justfile with common workflows:

```bash
# See all available commands
just --list

# Build and run
just build
just run

# Run tests
just test

# Format and check code
just check

# Test HTTP endpoint
just test-http "What ales do you serve?"

# Create a new NPC
just new-npc "thorin"

# Show project stats
just stats
```

## Configuration

Edit `router.yaml` to configure:

- **Server**: Port and timeouts
- **LLM**: Endpoint (e.g., `http://localhost:11434/v1` for Ollama), model, timeouts
- **TTS**: Enable/disable, endpoint, audio format
- **Context**: Session timeout, cleanup interval, max sessions

### Example: Using with Ollama

```bash
# Start Ollama
ollama run qwen2.5:3b

# The default router.yaml is already configured for Ollama
```

## API Endpoints

### WebSocket: `/ws/v1` (Primary)

Send `interact.request`:
```json
{
  "type": "interact.request",
  "npc": "arkan",
  "session_id": "player-123",
  "message": "Hello, innkeeper!",
  "stream_audio": true
}
```

Receive interleaved:
- JSON `interact.text` frames with text deltas
- Binary audio frames (PCM)
- Final JSON `interact.done` frame

### HTTP POST: `/v1/interact` (Fallback)

Request:
```bash
curl -X POST http://localhost:8080/v1/interact \
  -H "Content-Type: application/json" \
  -d '{
    "npc": "arkan",
    "session_id": "player-123",
    "message": "What ales do you have?"
  }'
```

Response:
```json
{
  "npc": "arkan",
  "session_id": "player-123",
  "text": "Full NPC response here...",
  "audio_url": "http://localhost:8080/audio/arkan-player-123-1234567890.pcm"
}
```

### Health Check: `/health`

```bash
curl http://localhost:8080/health
```

## NPCs

NPC personas are defined as markdown files in `data/npcs/`:

```markdown
---
id: arkan
name: Arkan the Innkeeper
voice: male_1
---

You are Arkan, a gruff but kind-hearted innkeeper...
```

Included NPCs:
- **Arkan**: Innkeeper at The Prancing Pony
- **Elara**: Elderly sage and scholar

## Architecture

```
cmd/asterine-router/     → Main entry point
internal/
  ├── config/            → Configuration loading
  ├── npc/               → Shared types (Turn, SessionContext)
  ├── contextstore/      → In-memory session store with TTL/LRU
  ├── registry/          → NPC persona loader
  ├── brain/             → LLM integration with prompt assembly
  ├── tts/               → TTS streaming client
  └── transport/         → WebSocket and HTTP handlers
data/npcs/               → NPC persona markdown files
```

## Session Management

- **Composite Keys**: Sessions keyed by `sessionID::npcID`
- **Idle Timeout**: 120 seconds (configurable)
- **LRU Eviction**: When > 512 sessions (configurable)
- **Background Sweeper**: Runs every 30 seconds

## Development

### Build

```bash
devbox run go build ./cmd/asterine-router
```

### Test Compilation

```bash
devbox run go build ./internal/...
```

### Git Commits

The implementation follows a 6-commit roadmap:
1. Foundation & Context Store
2. NPC Registry
3. WebSocket Handler
4. Brain/LLM Integration
5. TTS Integration & Binary Interleaving
6. HTTP Fallback Endpoint

## Troubleshooting

### LLM Timeouts
- Default timeout is 8 seconds
- On timeout, returns fallback: "_[The NPC stares at you blankly, lost in thought.]_"
- Failed LLM responses do NOT save to session context

### TTS Failures
- Default timeout is 3 seconds
- On failure, text streaming continues without audio
- Graceful degradation ensures text always reaches client

### Session Memory
- Sessions auto-expire after 120 seconds of inactivity
- LRU eviction prevents memory exhaustion
- Check `/health` endpoint for active session count

## Specification

See `router_spec_v1.3.1.md` for the complete technical specification.

## License

Co-Authored-By: Claude Sonnet 4.5 <noreply@anthropic.com>
