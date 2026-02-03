# NPC Router Operator Guide

This guide covers deploying and operating the Asterine NPC Router service.

## Overview

The NPC Router is an HTTP/WebSocket service that:
- Manages NPC personas loaded from markdown files
- Routes requests to LLM backends (Ollama)
- Maintains conversation sessions with context shaping
- Optionally injects world knowledge into NPC responses
- Provides text-to-speech synthesis

## Prerequisites

- Go 1.21+
- Ollama running with at least one model pulled
- (Optional) Kokoro TTS server for voice synthesis
- (Optional) Entity YAML files for knowledge injection

## Directory Structure

```
npc_service/
├── cmd/asterine-router/main.go   # Router entrypoint
├── router.yaml                   # Configuration file
├── data/
│   ├── npcs/                     # NPC persona markdown files
│   │   ├── merchant.md
│   │   ├── guard.md
│   │   └── ...
│   ├── entities/                 # Knowledge entity files (optional)
│   │   ├── the-beshat.yaml
│   │   ├── ornata-kingdom.yaml
│   │   └── _index.yaml
│   └── vectorstore.jsonl         # Post-classifier vector store
└── audio/                        # Generated audio files (TTS)
```

## Configuration Reference

### `router.yaml`

```yaml
server:
  port: 8080                    # HTTP listen port
  read_timeout_ms: 5000         # Request read timeout
  write_timeout_ms: 10000       # Response write timeout

llm:
  ollama_endpoint: "http://localhost:11434"
  queue_size: 10                # Max concurrent LLM requests
  timeout_ms: 30000             # Per-request timeout

tts:
  enabled: true                 # Enable text-to-speech
  engine: kokoro                # "kokoro" | "openai" | "piper" | "mock"
  output_format: wav            # "wav", "pcm", "mp3"
  voice: fi_default             # Engine-specific voice ID
  sample_rate: 24000
  kokoro:
    base_url: http://localhost:8000
    timeout_s: 10
  openai:
    model: gpt-4o-mini-tts
    voice: alloy
    api_key_env: OPENAI_API_KEY # Reads from environment variable

context:
  idle_timeout_s: 120           # Session expiry after inactivity
  cleanup_interval_s: 30        # Sweeper interval
  max_sessions: 512             # Hard cap on concurrent sessions
  raw_turns: 4                  # Recent turns kept verbatim
  max_context_tokens: 2048      # Total prompt budget
  summary_target_tokens: 256    # Compacted summary target size

executor:
  fallback_policy: "selective"  # "selective" | "always" | "never"

knowledge:
  enabled: false                # Enable knowledge injection
  entities_dir: "data/entities" # Path to entity YAML files
  fact_token_budget: 200        # Reserved tokens for facts
  default_knowledge_level: "public"  # Default NPC tier
  enable_semantic_search: false # v0.2 feature (not implemented)

routing:
  default_model: "llama3:8b"
  models:
    - id: "llama3:8b"
      enabled: true
      endpoint: "http://localhost:11434"
      timeout_ms: 30000
      max_persona_tokens: 2048
      max_context_tokens: 1024
      fallback_to: ""           # Fallback model ID (optional)
```

## NPC Persona Files

Each NPC is defined in a markdown file with YAML frontmatter:

```markdown
---
id: merchant
name: Elara the Merchant
voice: female_warm
knowledge:
  default_level: insider
  entities:
    - entity_id: ornata-kingdom
      level: secret
  rules:
    - match_domain: commerce
      level: forbidden
---

You are Elara, a seasoned merchant who has traveled the known world.
You speak with warmth but always have an eye on profit.

## Background
- Born in the coastal city of Velmar
- Has traded goods for 30 years
- Knows secrets about trade routes

## Personality
- Friendly but shrewd
- Loves haggling
- Distrusts nobility
```

### Persona Frontmatter Fields

| Field | Type | Description |
|-------|------|-------------|
| `id` | string | **Required.** Unique NPC identifier |
| `name` | string | Display name |
| `voice` | string | TTS voice ID override |
| `knowledge` | object | Knowledge access configuration |
| `knowledge.default_level` | string | Default tier: `public`, `rumors`, `insider`, `secret`, `forbidden` |
| `knowledge.entities` | array | Per-entity access overrides |
| `knowledge.rules` | array | Pattern-based access rules |

## Running the Router

### Build

```bash
go build -o asterine-router ./cmd/asterine-router
```

### Start

```bash
./asterine-router
# Or with devbox:
devbox run -- go run ./cmd/asterine-router
```

### Startup Logs

```
Starting Asterine Router...
Loaded 5 NPC personas:
  - Elara the Merchant (merchant)
  - Captain Vance (guard)
  ...
Context sweeper started (idle: 2m0s, interval: 30s, max: 512)
Router initialized (default model: llama3:8b)
Ollama client initialized (endpoint: http://localhost:11434, model: llama3:8b)
LLM queue started (size: 10)
Context shaper initialized (raw_turns: 4, max_tokens: 2048, summary_target: 256)
Knowledge middleware initialized (entities: 42, facts: 187, budget: 200, default_tier: public)
Executor initialized (fallback policy: selective)
TTS initialized (engine: kokoro, format: wav, sample_rate: 24000)
Listening on :8080
```

## API Endpoints

### POST `/npc/message`

Primary endpoint for NPC interactions.

**Request:**
```json
{
  "session_id": "player-123",
  "npc_id": "merchant",
  "message": "What goods do you have today?",
  "include_audio": true
}
```

**Response (SSE stream):**
```
data: {"type":"delta","content":"Ah, a customer!"}
data: {"type":"delta","content":" I have fine silks..."}
data: {"type":"complete","audio_url":"/audio/abc123.wav"}
```

### WebSocket `/ws/v1`

Real-time bidirectional communication.

### GET `/health`

Returns `OK - N sessions active`.

### GET `/audio/{filename}`

Serves generated audio files.

## Knowledge System

When `knowledge.enabled: true`, the router:

1. **Loads entities** from `entities_dir` at startup
2. **Extracts mentions** from user messages (substring matching)
3. **Filters facts** by NPC's knowledge tier
4. **Injects facts** into prompt within `fact_token_budget`

### Knowledge Tiers

| Tier | Level | Description |
|------|-------|-------------|
| `public` | 0 | Common knowledge anyone knows |
| `rumors` | 1 | Hearsay, may be unreliable |
| `insider` | 2 | Known to members/locals |
| `secret` | 3 | Closely guarded information |
| `forbidden` | 4 | Dangerous knowledge |

NPCs can access facts at or below their tier level.

### Token Budgeting (Pattern A)

```
Total Budget: max_context_tokens (2048)
├── Knowledge Budget: fact_token_budget (200) ← reserved first
└── Shaper Budget: 2048 - 200 = 1848 ← for persona + turns + summary
```

## Monitoring

### Health Check

```bash
curl http://localhost:8080/health
# OK - 12 sessions active
```

### Log Output

The router logs:
- Session creation/cleanup
- Context compaction events
- Knowledge selection counts
- LLM fallback events
- TTS generation

### Key Metrics to Watch

- Active session count (memory usage)
- LLM queue depth (backpressure)
- Context compaction frequency (conversation length)
- Knowledge fact selection (relevance)

## Troubleshooting

### "No personas loaded"

Check that `data/npcs/` contains `.md` files with valid frontmatter.

### "Ollama health check failed"

Ollama isn't running or model isn't pulled:
```bash
ollama pull llama3:8b
ollama serve
```

### "Knowledge store load failed"

Entity YAML files are invalid or directory doesn't exist. Check:
- `entities_dir` path is correct
- YAML files have required fields (`id`, `_graph_entity_id`)

### Sessions expiring too quickly

Increase `context.idle_timeout_s`.

### Context too large errors

Reduce `context.max_context_tokens` or increase `context.raw_turns` to keep fewer verbatim turns.

## Production Considerations

1. **Reverse proxy**: Put nginx/caddy in front for TLS termination
2. **Session limits**: Set `max_sessions` based on available memory (~1KB per session)
3. **LLM scaling**: Increase `queue_size` if you have GPU headroom
4. **Audio cleanup**: Implement periodic cleanup of `audio/` directory
5. **Monitoring**: Export metrics to Prometheus (future feature)
