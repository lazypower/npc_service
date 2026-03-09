# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Devbox Sandboxes

This repo has two separate devbox environments with different toolchains:

| Directory | Toolchain | Commands |
|-----------|-----------|----------|
| `.` (root) | Go | `devbox run go ...`, `just` recipes |
| `ui/asterine-ide` | Node.js | `npm run ...`, `npx ...` |

**Important:** Always run commands from the correct directory. Running `devbox run go` from `ui/asterine-ide` will fail (npm-only sandbox). Running `npm` from root will fail (Go-only sandbox).

```bash
# Go commands - run from project root
cd /path/to/npc_service
devbox run go test ./...

# Node.js commands - run from ui directory
cd /path/to/npc_service/ui/asterine-ide
npm run dev
npx svelte-check
```

## Build & Test Commands

All Go commands require devbox. Use `devbox run` prefix or `just` recipes.

```bash
# Build
just build                    # Build asterine-router and lorectl binaries
devbox run go build ./...     # Compile all packages

# Test
just test                     # Run all tests
devbox run go test ./...      # Run all tests
devbox run go test ./internal/registry/... -v  # Run specific package tests
devbox run go test ./... -run TestName         # Run single test

# Verify
just check                    # Format + vet
devbox run go vet ./...       # Static analysis
devbox run go fmt ./...       # Format code

# Coverage
just test-coverage            # Generate coverage.html report
```

## Architecture Overview

This repository contains two main applications:

### Asterine Router (`cmd/asterine-router`)
A real-time NPC interaction service for tabletop RPGs. Handles WebSocket streaming and HTTP fallback for LLM-powered NPC conversations with optional TTS.

**Request flow:**
1. `transport/` handlers receive requests (WebSocket `/ws/v1` or HTTP `/v1/interact`, `/npc/message`)
2. `registry/` loads NPC personas from `data/npcs/*.md` (YAML frontmatter + markdown body)
3. `router/` plans which LLM model to use (with fallback chains)
4. `contextstore/` manages per-session conversation history (TTL-based, LRU eviction)
5. `contextshaper/` compacts long conversations into summaries
6. `knowledge/` middleware injects relevant lore facts into prompts
7. `executor/` orchestrates LLM generation with streaming callbacks
8. `tts/` synthesizes audio via Fish Speech (prosody → chunking → voice cloning)

**Key packages:**
- `internal/registry` - NPC persona CRUD with atomic file writes and FSWatch
- `internal/knowledge` - Entity store, fact selection, NPC access filtering
- `internal/contextstore` - In-memory session store with sweeper
- `internal/executor` - LLM execution with fallback support
- `internal/tts` - TTS adapter layer (Fish Speech, Kokoro, mock)
- `internal/tts/prosody` - Deterministic prosody annotation (sanitize, pacing, breath groups)
- `internal/tts/voices` - Voice library for shared WAV reference samples

**Registry types:**
- `Registry` - Read-only interface (Get, List)
- `MutableRegistry` - Adds CRUD operations (Add, Update, Remove)
- `WatchableRegistry` - Adds FSWatch with atomic reindexing (StartWatching, StopWatching)

### LoreCtl (`cmd/lorectl`)
CLI tool for extracting structured knowledge from lore documents. Processes markdown/text into claims, relations, and entities.

**Pipeline phases:**
- Phase 0: Chunk documents
- Phase 1: Extract claims from chunks
- Phase 2: Extract relations between claims
- Phase 3: Classify claims
- Phase 4: Cluster entities
- Phase 5: Link relations
- Export: Generate entity YAML files for the knowledge system

**Key packages:**
- `internal/lorectl/models` - Claim, Relation, Chunk structs
- `internal/lorectl/graph` - Graph assembly with deduplication and conflict detection
- `internal/lorectl/export/loreengine` - Export to runtime entity format

## NPC File Format

NPCs are stored in `data/npcs/{id}.md`:

```yaml
---
id: arkan
name: Arkan the Innkeeper
voice: gruff_male              # references data/voices/gruff_male.wav
voice_speed: 0.9               # optional: speech rate (0.5-2.0, default 1.0)
voice_pitch: -2                # optional: semitone shift (-6 to +6, default 0)
knowledge:                     # optional
  default_level: public
---

Persona instructions in markdown...
```

Required field: `id`. The `voice` field references a WAV sample in `data/voices/`. The `knowledge` block controls access to lore entities.

## Voice Library

Shared voice reference samples live in `data/voices/`:

```
data/voices/
├── gruff_male.wav       # 5-15s reference audio (24kHz+ WAV)
├── gruff_male.txt       # optional transcript of the reference audio
├── gentle_female.wav
└── gentle_female.txt
```

Multiple NPCs can share the same voice with different `voice_speed` and `voice_pitch` modifiers. Voices are managed via the IDE voice panel or the `/api/v1/voices` REST API.

## Configuration

- `router.yaml` - Server, LLM, TTS, context, and knowledge settings
  - TTS engine: `fish` (Fish Speech), `kokoro`, `openai`, `mock`
  - Fish config: `backend_url`, `voices_dir`, `timeout_s`, `default_speed`
- `lorectl.yaml` - LoreCtl extraction settings

## Testing Conventions

- Use table-driven tests
- Target 80% code coverage
- Tests must pass `go vet`
- Test files: `*_test.go` alongside source files

## Versioning

This project follows [Semantic Versioning](https://semver.org/). Component versions should be updated as part of feature/bugfix work:

- **MAJOR**: Breaking changes to APIs or data formats
- **MINOR**: New features, backwards-compatible
- **PATCH**: Bug fixes, backwards-compatible

### Version Locations

| Component | Version Location | Notes |
|-----------|------------------|-------|
| asterine-router | `internal/version/version.go` → `RouterVersion` | Printed on startup |
| lorectl | `internal/version/version.go` → `LorectlVersion` | Shown via `--version` |
| asterine-ide | `ui/asterine-ide/package.json` → `version` | Displayed in header |

**Important:** When updating `IDEVersion` in `internal/version/version.go`, also update `version` in `ui/asterine-ide/package.json` to keep them in sync.

### When to Update Versions

- **New feature**: Bump MINOR version (e.g., 0.1.0 → 0.2.0)
- **Bug fix**: Bump PATCH version (e.g., 0.1.0 → 0.1.1)
- **Breaking change**: Bump MAJOR version (e.g., 0.1.0 → 1.0.0)

Update versions as part of the PR that introduces the change, not as a separate commit.
