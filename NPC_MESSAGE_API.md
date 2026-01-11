# NPC Message API

Simple endpoint for NPC conversations with optional TTS audio.

## Endpoint

```
POST /npc/message
```

## Request Format

```json
{
  "session_id": "some-id",
  "text": "hello"
}
```

### Fields

- `session_id` (required): Unique identifier for the conversation session. Use the same ID to maintain conversation context.
- `text` (required): The user's message to the NPC.

## Response Format

```json
{
  "text": "npc reply",
  "audio": null
}
```

### Fields

- `text`: The NPC's text response
- `audio`: WAV audio bytes (base64-encoded in JSON) or `null` if TTS is disabled/unavailable

## Examples

### Basic conversation

```bash
# First message
curl -X POST http://localhost:8080/npc/message \
  -H "Content-Type: application/json" \
  -d '{"session_id":"demo","text":"Hello, who are you?"}'

# Response:
# {
#   "text": "I'm Arkan, innkeeper of The Prancing Pony...",
#   "audio": null
# }

# Follow-up message (same session maintains context)
curl -X POST http://localhost:8080/npc/message \
  -H "Content-Type: application/json" \
  -d '{"session_id":"demo","text":"Tell me about this place"}'
```

### New session

Each unique `session_id` creates a separate conversation:

```bash
curl -X POST http://localhost:8080/npc/message \
  -H "Content-Type: application/json" \
  -d '{"session_id":"new-session","text":"Hi there!"}'
```

## Notes

- The endpoint uses the first available NPC in the registry
- Sessions are automatically managed and cleaned up after inactivity
- Audio is only included if TTS is enabled and available
- Conversation history is maintained per session
- All responses are JSON with `Content-Type: application/json`
- **CORS enabled** - All endpoints support cross-origin requests for local development

## Error Responses

- `400 Bad Request`: Missing required fields or invalid JSON
- `405 Method Not Allowed`: Non-POST request
- `500 Internal Server Error`: LLM generation failed or no NPCs available
