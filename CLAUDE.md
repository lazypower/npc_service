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
8. `tts/` synthesizes audio (optional)

**Key packages:**
- `internal/registry` - NPC persona CRUD with atomic file writes and FSWatch
- `internal/knowledge` - Entity store, fact selection, NPC access filtering
- `internal/contextstore` - In-memory session store with sweeper
- `internal/executor` - LLM execution with fallback support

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
voice: male_1
knowledge:           # optional
  default_level: public
---

Persona instructions in markdown...
```

Required field: `id`. The `knowledge` block controls access to lore entities.

## Configuration

- `router.yaml` - Server, LLM, TTS, context, and knowledge settings
- `lorectl.yaml` - LoreCtl extraction settings

## Testing Conventions

- Use table-driven tests
- Target 80% code coverage
- Tests must pass `go vet`
- Test files: `*_test.go` alongside source files
