# Fish TTS Voice System — Specification

**Version:** 0.1 (draft)
**Status:** Design
**Supersedes:** Phase 8 TTS scaffold (Kokoro-centric)
**Depends On:** Phase 8 TTSAdapter interface (unchanged)

---

## 1. Overview

Replace the Kokoro-centric TTS pipeline with a Fish Speech adapter that includes
prosody annotation, a shared voice library, and a web UI for voice management.

The router becomes the full TTS orchestrator — no external tts-proxy dependency.
Fish Speech is called directly via its `/v1/tts` API with reference audio from
a curated voice library.

### Design Principles

1. **Router is the orchestrator.** TTS is a pipeline step, not a sidecar.
2. **Voices are shared assets.** Multiple NPCs can reference the same voice sample with per-NPC pitch/speed modifiers.
3. **Prosody annotation is deterministic.** Pure Go text processing — no LLM, no external calls.
4. **TTSAdapter interface is unchanged.** Fish is a drop-in engine alongside mock/kokoro/openai.

---

## 2. Architecture

```
NPC Message Flow:

  Client → Router → Executor → LLM → [response text]
                                          ↓
                                   Prosody Pipeline
                                    1. Sanitize (strip markdown, emoji, non-ASCII)
                                    2. Insert pacing (breath, break markers)
                                    3. Chunk sentences (5-14 word breath groups)
                                          ↓
                                   Fish Adapter
                                    1. Load voice WAV + transcript from library
                                    2. Base64 encode reference audio
                                    3. POST to Fish Speech /v1/tts per chunk
                                    4. Stream WAV bytes back
                                          ↓
                                   Client ← WAV audio
```

### Package Layout

```
internal/tts/
├── adapter.go          # TTSAdapter interface (existing, unchanged)
├── factory.go          # Engine factory (add "fish" case)
├── fish.go             # Fish Speech adapter
├── fish_test.go        # Fish adapter tests
├── prosody/
│   ├── sanitize.go     # Input cleaning (markdown, emoji, non-ASCII)
│   ├── pacing.go       # Breath/break marker insertion
│   ├── chunker.go      # Sentence + breath group splitting
│   ├── sanitize_test.go
│   ├── pacing_test.go
│   └── chunker_test.go
├── voices/
│   └── library.go      # Voice library loader + cache
├── kokoro.go           # (existing, retained)
├── mock.go             # (existing, retained)
├── openai.go           # (existing, retained)
└── ...

data/voices/
├── gruff_male.wav      # Reference audio sample (~10s)
├── gruff_male.txt      # Transcript of the reference audio
├── gentle_female.wav
├── gentle_female.txt
└── ...
```

---

## 3. Voice Library

### 3.1 Storage

Voice samples live in `data/voices/` as paired files:

| File | Purpose |
|------|---------|
| `{name}.wav` | Reference audio sample (5-15 seconds, 24kHz+ WAV) |
| `{name}.txt` | Transcript of the reference audio (improves prosody matching) |

The transcript is optional but significantly improves Fish Speech output quality.
Without it, Fish infers prosody from the audio alone.

### 3.2 Voice Library Loader

```go
// internal/tts/voices/library.go

type Voice struct {
    Name       string // e.g., "gruff_male"
    AudioData  []byte // raw WAV bytes
    Transcript string // optional transcript text
}

type Library struct {
    dir    string
    voices map[string]*Voice // loaded on startup, refreshable
}

func NewLibrary(dir string) (*Library, error)
func (l *Library) Get(name string) (*Voice, error)
func (l *Library) List() []string
func (l *Library) Reload() error
func (l *Library) Add(name string, wav []byte, transcript string) error
func (l *Library) Remove(name string) error
```

Voices are loaded into memory on startup (reference samples are small — 10s of
24kHz mono WAV is ~480KB). The library supports hot-reload for runtime additions
via the web UI.

### 3.3 NPC Voice Reference

NPCs reference voices from the library via frontmatter:

```yaml
---
id: arkan
name: Arkan the Innkeeper
voice: gruff_male           # references data/voices/gruff_male.wav
voice_speed: 0.9            # optional: speech rate multiplier (0.5-2.0, default 1.0)
voice_pitch: -2             # optional: semitone shift (post-processing, default 0)
tags: ["innkeeper", "friendly"]
---
```

| Field | Type | Required | Default | Description |
|-------|------|----------|---------|-------------|
| voice | string | No | "" | Voice library name; empty = TTS disabled for this NPC |
| voice_speed | float | No | 1.0 | Speech rate multiplier passed to Fish |
| voice_pitch | int | No | 0 | Semitone shift applied as WAV post-processing |

The `voice` field changes semantics from Phase 8: it was an opaque engine-specific
identifier, now it's a voice library reference. Existing values like `male_1` will
need corresponding voice samples in `data/voices/`.

---

## 4. Prosody Pipeline

Extracted from habitat's `cmd/tts-proxy/annotate.go`. Pure Go, deterministic,
zero external dependencies.

### 4.1 Sanitize (`prosody/sanitize.go`)

Prevents Fish Speech from drifting to non-English latent space.

**Operations:**
1. Strip markdown formatting (headers, bullets, numbered lists, horizontal rules)
2. Remove emoji and all non-ASCII characters (em dashes → commas, etc.)
3. Collapse multiple spaces and trim
4. Strip action markers (`*sighs*`, `*laughs*`) — these become effect markers in pacing

**Input:** Raw LLM response text
**Output:** Clean ASCII-only speech text

### 4.2 Pacing (`prosody/pacing.go`)

Inserts Fish Speech prosody markers for natural cadence.

**Rules:**
| Pattern | Marker | Effect |
|---------|--------|--------|
| Em dash / semicolon | `(break)` | Mid-sentence pause |
| Paragraph break (`\n\n`) | `(breath)` | Natural breath |
| Trailing ellipsis | `(long-break)` | Trailing off |
| Long clause (>12 words before conjunction) | `(break)` | Clause break |

**Action marker substitution:**
| Text Pattern | Fish Marker |
|-------------|-------------|
| `*sighs*`, `*sigh*` | `(sighing)` |
| `hahaha`, `lmao` | `(laughing)` |
| `haha`, `heh`, `lol` | `(chuckling)` |
| `ugh` | `(groaning)` |

### 4.3 Chunker (`prosody/chunker.go`)

Splits text into synthesis-ready chunks for streaming.

**Strategy:**
1. Split at sentence boundaries (`.`, `!`, `?`)
2. Long sentences (>14 words) split at commas/conjunctions into 5-14 word breath groups
3. Each chunk is independently synthesizable
4. Preserve pacing markers across chunk boundaries

```go
func ChunkText(text string) []string
```

Returns ordered chunks. Each chunk is sent to Fish as a separate synthesis
request, and WAV output is concatenated/streamed sequentially.

---

## 5. Fish Speech Adapter

### 5.1 Adapter Implementation

```go
// internal/tts/fish.go

type FishAdapter struct {
    client    *http.Client
    library   *voices.Library
    backendURL string
    voice      string  // default voice (from config)
    speed      float64 // default speed
}

func NewFishAdapter(cfg config.TTSConfig, library *voices.Library) *FishAdapter
```

Implements `TTSAdapter`:

- **`Synthesize(ctx, text)`**: Full pipeline → single concatenated WAV response
- **`Stream(ctx, text)`**: Full pipeline → one `StreamChunk` per sentence chunk

### 5.2 Fish Speech API Contract

```
POST {backend}/v1/tts
Content-Type: application/json

{
  "text": "annotated text chunk",
  "references": [
    {
      "audio": "<base64-encoded-wav>",
      "text": "transcript of the reference audio"
    }
  ],
  "speed": 1.0,
  "seed": 0
}

Response: audio/wav (raw WAV bytes)
```

### 5.3 Synthesis Flow

```
Synthesize(ctx, text):
  1. sanitized = prosody.Sanitize(text)
  2. paced = prosody.InsertPacing(sanitized)
  3. chunks = prosody.ChunkText(paced)
  4. voice = library.Get(adapterVoice)
  5. audioRef = base64.Encode(voice.AudioData)
  6. for each chunk:
       POST /v1/tts { text: chunk, references: [{audio: audioRef, text: voice.Transcript}], speed }
       append WAV data (skip headers after first chunk)
  7. return concatenated WAV
```

Streaming variant sends each chunk's WAV on the channel as it completes.

### 5.4 Per-NPC Voice Override

The adapter receives voice/speed/pitch from the NPC persona at synthesis time.
This requires extending the `TTSAdapter` interface or passing options alongside
the text.

**Option A — Context-based:** Embed voice config in context (fragile, implicit).

**Option B — Options pattern:**

```go
type SynthesisOptions struct {
    Voice      string  // voice library name
    Speed      float64 // rate multiplier
    PitchShift int     // semitones
}

// Extended interface (Fish-specific, wraps TTSAdapter)
type VoiceAwareSynthesizer interface {
    TTSAdapter
    SynthesizeWithVoice(ctx context.Context, text string, opts SynthesisOptions) ([]byte, error)
    StreamWithVoice(ctx context.Context, text string, opts SynthesisOptions) (<-chan StreamChunk, error)
}
```

**Option C — Adapter-per-NPC:** Create a configured adapter instance per NPC at
session start. Simple, stateless, no interface change.

**Recommended: Option C.** The factory creates a base adapter; the router clones
it with NPC-specific voice/speed/pitch when handling a request. Each clone is
lightweight (shares the library reference, only differs in voice selection).

### 5.5 Pitch Shifting

Applied as post-processing on the output WAV. Pitch shifting by N semitones is
a sample-rate resampling operation:

```
new_rate = original_rate * 2^(semitones/12)
```

Resample the audio data to the new rate, then write with the original sample rate.
This shifts pitch without changing duration. Implementation is ~30 lines of Go
with linear interpolation (no external dependencies).

### 5.6 WAV Concatenation

When `chunk: true` (streaming), multiple WAV responses are concatenated:
1. Write WAV header with maximum RIFF/data sizes
2. Append raw PCM data from each chunk (strip individual WAV headers)
3. For `Synthesize()`: fix up header sizes at the end
4. For `Stream()`: each chunk streams independently (client handles concatenation)

---

## 6. Configuration

### 6.1 router.yaml

```yaml
tts:
  enabled: true
  engine: fish                   # "fish" | "kokoro" | "openai" | "mock"
  output_format: wav
  voice: gruff_male              # default voice (voice library name)
  sample_rate: 24000

  fish:
    backend_url: http://192.168.1.236:8080  # Fish Speech server
    voices_dir: data/voices                  # voice library directory
    timeout_s: 30                            # per-chunk synthesis timeout
    default_speed: 1.0                       # default speech rate

  kokoro:
    base_url: http://localhost:8000
    timeout_s: 10

  openai:
    model: gpt-4o-mini-tts
    voice: alloy
    api_key_env: OPENAI_API_KEY
```

### 6.2 Config Struct

```go
type FishConfig struct {
    BackendURL   string  `mapstructure:"backend_url"`
    VoicesDir    string  `mapstructure:"voices_dir"`
    TimeoutS     int     `mapstructure:"timeout_s"`
    DefaultSpeed float64 `mapstructure:"default_speed"`
}
```

Added to existing `TTSConfig` alongside `Kokoro` and `OpenAI`.

---

## 7. Voice Management Web UI

### 7.1 API Endpoints

New REST endpoints on the router:

| Method | Path | Description |
|--------|------|-------------|
| `GET` | `/api/v1/voices` | List all voices in library |
| `GET` | `/api/v1/voices/{name}` | Get voice metadata (name, has transcript, file size, duration) |
| `POST` | `/api/v1/voices` | Upload new voice (multipart: wav file + optional transcript) |
| `DELETE` | `/api/v1/voices/{name}` | Remove voice from library |
| `GET` | `/api/v1/voices/{name}/preview` | Stream the reference WAV for playback |
| `POST` | `/api/v1/voices/{name}/test` | Synthesize test phrase with this voice |

**List response:**
```json
{
  "voices": [
    {
      "name": "gruff_male",
      "has_transcript": true,
      "file_size_bytes": 481234,
      "duration_seconds": 10.2,
      "used_by": ["arkan", "blacksmith_gord"]
    }
  ]
}
```

**Upload request:**
```
POST /api/v1/voices
Content-Type: multipart/form-data

name: gentle_female
audio: <wav file>
transcript: "This is the transcript of the reference audio."
```

**Test synthesis request:**
```json
POST /api/v1/voices/gruff_male/test
{
  "text": "Well met, traveler. What brings you to my inn?",
  "speed": 1.0
}

Response: audio/wav
```

### 7.2 Frontend Components

New route in Asterine IDE: voice management panel.

**Location:** `ui/asterine-ide/src/lib/components/VoiceLibrary.svelte`

**UI Layout:**
```
┌──────────────────────────────────────────┐
│ Voice Library                    [Upload] │
├──────────────────────────────────────────┤
│ ┌──────────────────────────────────────┐ │
│ │ gruff_male              10.2s  480KB │ │
│ │ Transcript: ✓                        │ │
│ │ Used by: arkan, blacksmith_gord      │ │
│ │ [▶ Preview]  [🔊 Test]  [✕ Delete]  │ │
│ └──────────────────────────────────────┘ │
│ ┌──────────────────────────────────────┐ │
│ │ gentle_female            8.5s  390KB │ │
│ │ Transcript: ✗                        │ │
│ │ Used by: lorekeeper                  │ │
│ │ [▶ Preview]  [🔊 Test]  [✕ Delete]  │ │
│ └──────────────────────────────────────┘ │
└──────────────────────────────────────────┘
```

**Features:**
- List voices with metadata (duration, size, transcript status, NPC usage)
- Preview: play the reference WAV sample in browser
- Test: type a phrase, synthesize with this voice, play result
- Upload: drag-and-drop WAV + optional transcript text
- Delete: with confirmation (warns if NPCs reference this voice)

**Audio playback:** Uses Web Audio API (`AudioContext`) to decode and play WAV.
No transcoding needed — WAV decodes natively in all browsers.

### 7.3 API Client

```typescript
// ui/asterine-ide/src/lib/api/client.ts (additions)

interface VoiceInfo {
  name: string;
  has_transcript: boolean;
  file_size_bytes: number;
  duration_seconds: number;
  used_by: string[];
}

async function listVoices(): Promise<VoiceInfo[]>
async function uploadVoice(name: string, audio: File, transcript?: string): Promise<void>
async function deleteVoice(name: string): Promise<void>
async function previewVoice(name: string): Promise<ArrayBuffer>
async function testVoice(name: string, text: string, speed?: number): Promise<ArrayBuffer>
```

### 7.4 NPC Editor Integration

The existing `NPCEditor.svelte` voice field changes from a free-text input to a
dropdown populated from the voice library:

```svelte
<select bind:value={voice}>
  <option value="">None (TTS disabled)</option>
  {#each voices as v}
    <option value={v.name}>{v.name} ({v.duration_seconds}s)</option>
  {/each}
</select>

<label>Speed: <input type="range" min="0.5" max="2.0" step="0.1" bind:value={voiceSpeed} /></label>
<label>Pitch: <input type="range" min="-6" max="6" step="1" bind:value={voicePitch} /> {voicePitch} st</label>
```

This requires adding `voice_speed` and `voice_pitch` to the NPC update API.

---

## 8. NPC Schema Changes

### 8.1 New Frontmatter Fields

| Field | Type | Required | Default | Description |
|-------|------|----------|---------|-------------|
| voice_speed | float | No | 1.0 | Speech rate multiplier (0.5-2.0) |
| voice_pitch | int | No | 0 | Semitone pitch shift (-6 to +6) |

These are additive — no breaking changes to NPC Schema v1.1.

### 8.2 Registry Changes

The NPC registry parser (`internal/registry/`) needs to extract `voice_speed`
and `voice_pitch` from frontmatter and expose them on the NPC struct.

```go
type NPC struct {
    // ... existing fields ...
    VoiceSpeed float64 `yaml:"voice_speed"`
    VoicePitch int     `yaml:"voice_pitch"`
}
```

### 8.3 API Changes

`NPCDetail` response and `NPCUpdateRequest` gain `voice_speed` and `voice_pitch`
fields. The TypeScript types in `api/types.ts` are updated to match.

---

## 9. Chat Panel Audio Playback

### 9.1 Interaction Flow

When TTS is enabled and the NPC has a voice configured:

1. User sends message via WebSocket
2. Router generates LLM response (streamed as text frames)
3. After text completes, router runs prosody pipeline + Fish synthesis
4. Audio sent as binary WebSocket frame(s)
5. Client receives `interact.done` with `has_audio: true`
6. Client plays audio via Web Audio API

### 9.2 WebSocket Protocol Extension

Current done frame:
```json
{"type": "interact.done"}
```

Extended:
```json
{"type": "interact.done", "has_audio": true}
```

Binary frames between last text frame and done frame are audio data.

### 9.3 ChatPanel Audio Component

```svelte
<!-- Audio playback on NPC messages -->
{#if message.audioData}
  <button on:click={() => playAudio(message.audioData)}>
    ▶ Play
  </button>
{/if}
```

The `session.ts` store accumulates binary frames into an `ArrayBuffer` and
attaches it to the message when `interact.done` arrives.

---

## 10. Implementation Phases

### Phase A: Prosody Pipeline (no Fish dependency)

1. Create `internal/tts/prosody/sanitize.go` — port from habitat
2. Create `internal/tts/prosody/pacing.go` — port from habitat
3. Create `internal/tts/prosody/chunker.go` — port from habitat
4. Tests for all three (port habitat's `annotate_test.go`)

**Testable independently.** No network calls, no Fish server needed.

### Phase B: Voice Library

1. Create `data/voices/` directory
2. Implement `internal/tts/voices/library.go`
3. Source 2-3 initial voice samples (or record placeholder clips)
4. Add voice CRUD API endpoints to router
5. Tests with fixture WAV files

### Phase C: Fish Adapter

1. Implement `internal/tts/fish.go` with prosody + library integration
2. Add `fish` case to factory
3. Update config struct and `router.yaml`
4. Tests with mock HTTP server (no Fish needed)
5. Integration test with live Fish server (skipped in CI)

### Phase D: NPC Schema + Registry

1. Add `voice_speed`, `voice_pitch` to NPC struct and parser
2. Update NPC CRUD API to include new fields
3. Update TypeScript types
4. Wire voice config through to Fish adapter at synthesis time

### Phase E: Frontend — Voice Management

1. Add voice API client functions
2. Build `VoiceLibrary.svelte` component
3. Add audio playback utility (Web Audio API)
4. Update `NPCEditor.svelte` with voice dropdown + speed/pitch controls

### Phase F: Frontend — Chat Audio

1. Extend WebSocket handler to accumulate binary frames
2. Update `session.ts` store to attach audio to messages
3. Add play button to `ChatPanel.svelte`
4. Test with mock adapter end-to-end

---

## 11. Testing Strategy

| Layer | Approach |
|-------|----------|
| Prosody | Unit tests with known input→output pairs (ported from habitat) |
| Voice Library | Unit tests with fixture WAV files |
| Fish Adapter | Mock HTTP server returning canned WAV; test full pipeline |
| API Endpoints | HTTP test server with mock library |
| Frontend | Vitest for API client; Playwright for voice upload flow |
| Integration | Live Fish server (manual/optional, not CI) |

---

## 12. Open Questions

1. **Archetype palettes:** Should NPCs have emotion palettes (like habitat lanes
   but NPC-flavored)? Deferred — get basic voice working first, add emotional
   coloring later as a prosody pipeline extension.

2. **Audio caching:** Identical text + voice + speed should return cached audio.
   Worth doing? Deferred — measure synthesis latency first.

3. **Concurrent synthesis:** Fish Speech handles one request at a time (GPU-bound).
   Multiple simultaneous NPC conversations will queue. Acceptable for now;
   consider batching or multiple Fish instances later.

4. **Voice sample sourcing:** Where do initial voice samples come from? Options:
   record custom clips, use public domain voice datasets, or use Fish's
   built-in voice models without reference audio.

---

*End of Fish TTS Voice System specification.*
