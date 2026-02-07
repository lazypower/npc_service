# Asterine Router vNext API Proposal

> **Status:** Draft
> **Version:** v2.0-proposal
> **Date:** 2026-02-06

## Overview

This document proposes new API endpoints for NPC lifecycle management (CRUD) and metadata introspection. The current API focuses on runtime interaction (`/npc/message`, `/ws/v1`); this proposal adds the management plane.

---

## Design Principles

1. **RESTful semantics** for CRUD operations
2. **Consistent response envelopes** with `data` and `error` fields
3. **Idempotent operations** where possible
4. **Backward compatibility** - existing endpoints unchanged
5. **File-backed persistence** - writes update `data/npcs/*.md` files

---

## API Base Path

All new management endpoints live under `/api/v2/`.

Runtime endpoints remain at their current paths for backward compatibility.

---

## Response Envelope

All responses use a consistent envelope:

```json
{
  "data": { ... },
  "meta": {
    "request_id": "uuid",
    "timestamp": "2026-02-06T12:00:00Z"
  }
}
```

Error responses:

```json
{
  "error": {
    "code": "NPC_NOT_FOUND",
    "message": "NPC with ID 'arkan' not found",
    "details": {}
  },
  "meta": {
    "request_id": "uuid",
    "timestamp": "2026-02-06T12:00:00Z"
  }
}
```

---

## NPC CRUD Endpoints

### List NPCs

```
GET /api/v2/npcs
```

**Query Parameters:**
| Param | Type | Description |
|-------|------|-------------|
| `fields` | string | Comma-separated fields to include (default: `id,name,voice`) |
| `include_body` | bool | Include full persona body (default: `false`) |

**Response:**
```json
{
  "data": {
    "npcs": [
      {
        "id": "arkan",
        "name": "Arkan the Innkeeper",
        "voice": "male_1",
        "has_knowledge_config": true
      },
      {
        "id": "sera",
        "name": "Sera the Wanderer",
        "voice": "female_1",
        "has_knowledge_config": false
      }
    ],
    "total": 2
  }
}
```

---

### Get NPC

```
GET /api/v2/npcs/{npc_id}
```

**Query Parameters:**
| Param | Type | Description |
|-------|------|-------------|
| `include` | string | Comma-separated: `knowledge`, `sessions`, `stats` |

**Response:**
```json
{
  "data": {
    "id": "arkan",
    "name": "Arkan the Innkeeper",
    "voice": "male_1",
    "body": "You are Arkan, a gruff but kind-hearted innkeeper...",
    "frontmatter": {
      "id": "arkan",
      "name": "Arkan the Innkeeper",
      "voice": "male_1",
      "knowledge": {
        "default_level": "public",
        "entities": []
      }
    },
    "created_at": "2026-01-15T10:00:00Z",
    "updated_at": "2026-02-01T14:30:00Z"
  }
}
```

**With `?include=knowledge`:**
```json
{
  "data": {
    "id": "arkan",
    "name": "Arkan the Innkeeper",
    "...": "...",
    "knowledge": {
      "default_level": "public",
      "entity_overrides": [
        {
          "entity_id": "crystal_caves",
          "level": "insider",
          "allowed_facts": ["location", "history"],
          "forbidden_facts": ["secret_entrance"]
        }
      ],
      "rules": [
        {
          "match_category": "tavern",
          "level": "full"
        }
      ],
      "taboos": ["dark_ritual"],
      "emotional_coloring": {
        "the_war": "speaks with quiet sadness"
      }
    }
  }
}
```

**With `?include=sessions`:**
```json
{
  "data": {
    "id": "arkan",
    "...": "...",
    "sessions": {
      "active_count": 3,
      "sessions": [
        {
          "session_id": "user-123::arkan",
          "last_seen": "2026-02-06T11:45:00Z",
          "turn_count": 12,
          "summary_tokens": 256
        }
      ]
    }
  }
}
```

**With `?include=stats`:**
```json
{
  "data": {
    "id": "arkan",
    "...": "...",
    "stats": {
      "total_sessions": 47,
      "total_messages": 1234,
      "avg_response_tokens": 89,
      "knowledge_facts_referenced": 23
    }
  }
}
```

---

### Create NPC

```
POST /api/v2/npcs
```

**Request Body:**
```json
{
  "id": "bartok",
  "name": "Bartok the Smith",
  "voice": "male_2",
  "body": "You are Bartok, a burly blacksmith with soot-stained hands...",
  "knowledge": {
    "default_level": "public",
    "entities": [
      {
        "entity_id": "iron_mines",
        "level": "insider"
      }
    ]
  }
}
```

**Response:** `201 Created`
```json
{
  "data": {
    "id": "bartok",
    "name": "Bartok the Smith",
    "voice": "male_2",
    "body": "You are Bartok...",
    "created_at": "2026-02-06T12:00:00Z",
    "file_path": "data/npcs/bartok.md"
  }
}
```

**Errors:**
- `409 Conflict` - NPC with ID already exists
- `400 Bad Request` - Missing required fields (`id`, `body`)

---

### Update NPC

```
PUT /api/v2/npcs/{npc_id}
```

Full replacement of NPC definition.

**Request Body:**
```json
{
  "name": "Bartok the Master Smith",
  "voice": "male_2",
  "body": "You are Bartok, master blacksmith of the northern forge...",
  "knowledge": {
    "default_level": "rumors"
  }
}
```

**Response:** `200 OK`
```json
{
  "data": {
    "id": "bartok",
    "name": "Bartok the Master Smith",
    "updated_at": "2026-02-06T12:30:00Z"
  }
}
```

---

### Patch NPC

```
PATCH /api/v2/npcs/{npc_id}
```

Partial update - only modifies specified fields.

**Request Body:**
```json
{
  "voice": "male_3",
  "knowledge": {
    "default_level": "insider"
  }
}
```

**Response:** `200 OK` (same as PUT)

**Merge Semantics:**
- Top-level fields are replaced
- `knowledge` object is deep-merged (add/update entities, rules)
- To remove a field, set it to `null`

---

### Delete NPC

```
DELETE /api/v2/npcs/{npc_id}
```

**Query Parameters:**
| Param | Type | Description |
|-------|------|-------------|
| `purge_sessions` | bool | Also delete active sessions (default: `false`) |

**Response:** `204 No Content`

**Errors:**
- `404 Not Found` - NPC does not exist
- `409 Conflict` - Active sessions exist and `purge_sessions=false`

---

## Metadata Introspection Endpoints

### Get Server Info

```
GET /api/v2/info
```

**Response:**
```json
{
  "data": {
    "version": "2.0.0",
    "uptime_seconds": 3600,
    "config": {
      "tts_enabled": true,
      "tts_engine": "kokoro",
      "knowledge_enabled": true,
      "default_model": "llama3:8b",
      "max_sessions": 512
    },
    "npcs_loaded": 5,
    "sessions_active": 12
  }
}
```

---

### List Models

```
GET /api/v2/models
```

**Response:**
```json
{
  "data": {
    "models": [
      {
        "id": "llama3:8b",
        "enabled": true,
        "endpoint": "http://localhost:11434",
        "timeout_ms": 30000,
        "max_persona_tokens": 2048,
        "max_context_tokens": 1024,
        "fallback_to": "qwen2.5:3b"
      },
      {
        "id": "qwen2.5:3b",
        "enabled": true,
        "endpoint": "http://localhost:11434",
        "timeout_ms": 15000,
        "max_persona_tokens": 1024,
        "max_context_tokens": 512,
        "fallback_to": ""
      }
    ],
    "default_model": "llama3:8b"
  }
}
```

---

### List Voices

```
GET /api/v2/voices
```

**Response:**
```json
{
  "data": {
    "voices": [
      {
        "id": "male_1",
        "name": "Deep Male",
        "engine": "kokoro",
        "sample_url": "/audio/samples/male_1.wav"
      },
      {
        "id": "female_1",
        "name": "Soft Female",
        "engine": "kokoro",
        "sample_url": "/audio/samples/female_1.wav"
      }
    ]
  }
}
```

---

### List Sessions

```
GET /api/v2/sessions
```

**Query Parameters:**
| Param | Type | Description |
|-------|------|-------------|
| `npc_id` | string | Filter by NPC |
| `limit` | int | Max results (default: 50) |
| `offset` | int | Pagination offset |

**Response:**
```json
{
  "data": {
    "sessions": [
      {
        "session_id": "user-123",
        "npc_id": "arkan",
        "composite_key": "user-123::arkan",
        "last_seen": "2026-02-06T11:45:00Z",
        "turn_count": 12,
        "summary_tokens": 256,
        "knowledge_facts_count": 3
      }
    ],
    "total": 47,
    "limit": 50,
    "offset": 0
  }
}
```

---

### Get Session Detail

```
GET /api/v2/sessions/{composite_key}
```

**Response:**
```json
{
  "data": {
    "session_id": "user-123",
    "npc_id": "arkan",
    "composite_key": "user-123::arkan",
    "last_seen": "2026-02-06T11:45:00Z",
    "recent_turns": [
      {"role": "user", "text": "What's on the menu tonight?"},
      {"role": "npc", "text": "We've got a fine mutton stew..."}
    ],
    "summary_history": "User previously asked about rooms...",
    "summary_tokens": 256,
    "dropped_turns": 8,
    "total_compactions": 2,
    "selected_knowledge": [
      {
        "entity_id": "tavern_menu",
        "fact_id": "daily_special",
        "text": "The daily special is mutton stew"
      }
    ],
    "last_resolved_entities": ["tavern_menu", "arkan_backstory"]
  }
}
```

---

### Delete Session

```
DELETE /api/v2/sessions/{composite_key}
```

**Response:** `204 No Content`

---

## Knowledge Graph Introspection

### List Knowledge Entities

```
GET /api/v2/knowledge/entities
```

**Query Parameters:**
| Param | Type | Description |
|-------|------|-------------|
| `world` | string | Filter by world |
| `domain` | string | Filter by domain |
| `category` | string | Filter by category |
| `limit` | int | Max results (default: 100) |

**Response:**
```json
{
  "data": {
    "entities": [
      {
        "id": "crystal_caves",
        "name": "The Crystal Caves",
        "world": "eldoria",
        "domain": "geography",
        "category": "location",
        "fact_count": 7,
        "tags": ["underground", "magical", "dangerous"]
      }
    ],
    "total": 23
  }
}
```

---

### Get Knowledge Entity

```
GET /api/v2/knowledge/entities/{entity_id}
```

**Query Parameters:**
| Param | Type | Description |
|-------|------|-------------|
| `perspective` | string | NPC ID to view facts through their knowledge filter |

**Response:**
```json
{
  "data": {
    "id": "crystal_caves",
    "name": "The Crystal Caves",
    "world": "eldoria",
    "domain": "geography",
    "category": "location",
    "summary": {
      "public": "A network of caves known for their glowing crystals.",
      "secret": "The caves are a gateway to the underworld."
    },
    "facts": [
      {
        "id": "location",
        "tier": "public",
        "text": "Located three days north of the capital."
      },
      {
        "id": "secret_entrance",
        "tier": "secret",
        "text": "A hidden entrance exists behind the waterfall."
      }
    ],
    "relations": [
      {
        "type": "located_in",
        "target_id": "northern_mountains"
      }
    ],
    "perspectives": {
      "arkan": {
        "knowledge_level": "partial",
        "emotional_coloring": "speaks with fear",
        "taboos": ["what happened to his brother"]
      }
    }
  }
}
```

**With `?perspective=arkan`:**
Only returns facts that Arkan can access, filtered by his knowledge config.

---

### Search Knowledge

```
POST /api/v2/knowledge/search
```

**Request Body:**
```json
{
  "query": "crystal caves entrance",
  "npc_id": "arkan",
  "limit": 10,
  "include_embeddings": false
}
```

**Response:**
```json
{
  "data": {
    "results": [
      {
        "entity_id": "crystal_caves",
        "fact_id": "location",
        "text": "Located three days north of the capital.",
        "score": 0.87,
        "accessible": true
      },
      {
        "entity_id": "crystal_caves",
        "fact_id": "secret_entrance",
        "text": "A hidden entrance exists behind the waterfall.",
        "score": 0.92,
        "accessible": false,
        "reason": "tier 'secret' exceeds NPC default level 'public'"
      }
    ]
  }
}
```

---

## Error Codes

| Code | HTTP Status | Description |
|------|-------------|-------------|
| `NPC_NOT_FOUND` | 404 | NPC with given ID does not exist |
| `NPC_ALREADY_EXISTS` | 409 | NPC ID already taken |
| `SESSION_NOT_FOUND` | 404 | Session does not exist |
| `SESSION_ACTIVE` | 409 | Cannot delete NPC with active sessions |
| `ENTITY_NOT_FOUND` | 404 | Knowledge entity not found |
| `INVALID_REQUEST` | 400 | Malformed request body |
| `MISSING_FIELD` | 400 | Required field missing |
| `VALIDATION_ERROR` | 422 | Field validation failed |
| `INTERNAL_ERROR` | 500 | Server error |

---

## Implementation Notes

### File Persistence

NPC CRUD operations modify files in `data/npcs/`:

```
POST /api/v2/npcs          -> Creates data/npcs/{id}.md
PUT  /api/v2/npcs/{id}     -> Overwrites data/npcs/{id}.md
PATCH /api/v2/npcs/{id}    -> Reads, merges, writes data/npcs/{id}.md
DELETE /api/v2/npcs/{id}   -> Removes data/npcs/{id}.md
```

The in-memory registry is updated atomically after successful file writes.

### Registry Hot Reload

Add a `Reload()` method to the registry interface:

```go
type Registry interface {
    Get(npcID string) (Persona, bool)
    List() []Persona

    // New methods for CRUD
    Add(persona Persona) error
    Update(npcID string, persona Persona) error
    Remove(npcID string) error
    Reload() error  // Re-scan directory
}
```

### Thread Safety

- File writes use atomic rename pattern (write temp, rename)
- Registry updates protected by write lock
- Session store already thread-safe

---

## Migration Path

1. **Phase 1:** Implement read-only introspection endpoints (`GET` only)
2. **Phase 2:** Add NPC CRUD with file persistence
3. **Phase 3:** Add session management endpoints
4. **Phase 4:** Add knowledge graph introspection
5. **Phase 5:** (Optional) OpenAPI spec generation

---

## Open Questions

1. **Authentication/Authorization:** Should management endpoints require auth?
2. **Audit logging:** Track who created/modified NPCs?
3. **Validation:** How strict should persona body validation be?
4. **Backup:** Auto-backup before destructive operations?
5. **WebSocket notifications:** Push updates when NPCs change?

---

## Appendix: Full Endpoint Summary

| Method | Path | Description |
|--------|------|-------------|
| GET | `/api/v2/npcs` | List all NPCs |
| GET | `/api/v2/npcs/{id}` | Get NPC details |
| POST | `/api/v2/npcs` | Create NPC |
| PUT | `/api/v2/npcs/{id}` | Replace NPC |
| PATCH | `/api/v2/npcs/{id}` | Partial update NPC |
| DELETE | `/api/v2/npcs/{id}` | Delete NPC |
| GET | `/api/v2/info` | Server info |
| GET | `/api/v2/models` | List LLM models |
| GET | `/api/v2/voices` | List TTS voices |
| GET | `/api/v2/sessions` | List sessions |
| GET | `/api/v2/sessions/{key}` | Get session detail |
| DELETE | `/api/v2/sessions/{key}` | Delete session |
| GET | `/api/v2/knowledge/entities` | List knowledge entities |
| GET | `/api/v2/knowledge/entities/{id}` | Get entity details |
| POST | `/api/v2/knowledge/search` | Semantic search |
