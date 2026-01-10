# AGENTS.md

## Purpose for Agents
- This file anchors guidance for automated agents working in *npc_service*.
- Include commands, conventions, and contextual notes that keep every edit consistent.
- Report any deviations from the instructions in follow-up messages if you cannot follow them.

## Project Layout and Intent
- `cmd/asterine-router/` contains the single Go entry point that wires transports, brain, TTS, and context store.
- `internal/` holds the reusable packages (`brain`, `config`, `contextstore`, `npc`, `registry`, `transport`, `tts`).
- `data/npcs/` stores NPC markdown personas with YAML frontmatter and story body text.
- `router.yaml` defines the active configuration for server, LLM, TTS, and context settings.
- Tests live alongside Go packages; there is no separate `tests/` directory.

## Environment & Toolchain
- Go tooling is pinned via `go.mod` (`go 1.25.5`, module `npc_service`).
- Devbox is the recommended workspace: run `devbox install` once to bootstrap the Go toolchain.
- Most commands wrap `go` invocations with `devbox run` to ensure reproducible versions.
- Native Go commands are still available (`just build-native`, `go test`, `go run`).
- `Justfile` mirrors the workflows; use `just --list` to see every recipe before modifying them.

## Command Reference
### Building
- `just build` → `devbox run go build -o asterine-router cmd/asterine-router/main.go` (default build).
- `just build-native` → runs `go build` without Devbox; use on machines where Devbox is unavailable.
- `just build-all` → `devbox run go build ./...` for verifying every package compiles.
- `go build ./cmd/asterine-router` is acceptable when scripting outside `just`.

### Running
- `just run` → `devbox run go run cmd/asterine-router/main.go` (main entry with Devbox tooling).
- `just run-native` if you prefer the host Go toolchain.
- `just run-config CONFIG` lets you pass alternate configs (e.g., `just run-config router-local.yaml`).
- `just health` and `just test-http` help quickly verify endpoints after startup.

### Testing
- `just test` → `devbox run go test ./...` (covers all packages).
- `just test-verbose` for verbose `go test -v ./...` logging.
- `just test-coverage` runs `go test -cover` + coverage HTML.
- To run a single test case: `devbox run go test ./internal/registry -run '^TestLoadPersonaFile$'` (replace package and test name accordingly).
- Unit tests should focus on internal packages and keep external dependencies mocked or stubbed.

### Formatting & Linting
- `just fmt` → `devbox run go fmt ./...` (always run after editing Go files).
- Use `gofmt -w` or editor integrations to keep formatting consistent; never commit unformatted Go code.
- `just lint` requires `golangci-lint` (install via `just install-tools` or `go install github.com/golangci/golangci-lint/cmd/golangci-lint@latest`).
- `just vet` runs `devbox run go vet ./...` to catch suspicious code.
- `just check` runs `fmt` and `vet`; include this in pre-commit checks (`just pre-commit`).

### Utilities & Helpers
- `just clean` removes the binary, coverage artifacts, and `audio/` directory (use before packaging).
- `just list-npcs` lists persona IDs based on markdown filenames.
- `just validate-config` currently runs the server with `-validate`; expect the placeholder message if the flag is unimplemented.
- `just new-npc NAME` scaffolds a markdown persona with YAML frontmatter and narrative body.
- `just stats` prints code/file counts and optionally hits `/health`; useful for diagnostics.
- `just install-tools` installs lint tooling; run it after cloning the repository before linting.

### Dev Experience Commands
- `just watch` and `just dev` rely on `watchexec`; install `watchexec` (e.g., via `brew install watchexec`) before using them.
- `just test-ws` prints instructions for using `wscat`; install `wscat` globally (`npm install -g wscat`).
- Editor tooling may also use `devbox run go test` to keep within the Devbox shell.

## Coding Style Guidelines
### Formatting & Imports
- Always run `gofmt` on Go files before committing; prefer `goimports` if you need import cleanup.
- Imports group: standard library first, blank line, then `npc_service/internal/...`, then third-party packages.
- Avoid stray blank lines inside functions unless separating logical blocks; follow existing spacing (single blank lines between logic blocks).

### Naming & Declarations
- Exported identifiers are `UpperCamelCase`; unexported ones are `lowerCamelCase` (e.g., `HTTPHandler`, `ctxObj`).
- Struct fields match configuration tags and JSON keys when exported; keep `mapstructure` tags aligned with YAML keys.
- Constants and sentinel errors use `camelCase` or `CamelCase` with descriptive prefixes (e.g., `ErrNPCNotFound`).
- Function parameters and variable names should be descriptive; avoid single-letter names except for conventional loop counters like `i`.

### Error Handling & Logging
- Wrap lower-level errors with `fmt.Errorf("context: %w", err)` before returning to preserve stack context.
- Do not ignore errors silently; if degradation is intentional (e.g., TTS failure), note it in a comment and log when appropriate.
- Runtime errors (HTTP handling, WebSocket upgrade, LLM generation) use `log.Printf` or `log.Fatalf` in `main` only.
- Prefer returning errors instead of `panic`; panic is reserved for unrecoverable initialization failures.

### Concurrency & Context
- Accept `context.Context` for any I/O or network request; propagate deadlines and cancellation (see `brain.Generate`, `tts.Stream`).
- Use `defer cancel()` after `context.WithTimeout` and `defer resp.Body.Close()` for HTTP responses.
- Protect shared state with `sync.RWMutex` (see `contextstore`) and keep goroutines simple (e.g., sweeper uses `stop` channel).

### Structuring & Comments
- Key structs include brief comments on exported types (e.g., `// HTTPHandler handles HTTP POST requests`).
- Document exported functions and interfaces with full sentences; internal helpers may have shorter inline comments.
- Keep comments aligned with the intent; do not restate the code (e.g., `// Append user turn` before `ctxObj.RecentTurns = append...`).

### Configuration & Data Handling
- `router.yaml` defines `server`, `llm`, `tts`, and `context` sections; match struct tags with `mapstructure` keys (lower snake_case).
- NPC definitions live in `data/npcs/*.md`; frontmatter requires at least `id`, optional `name`, `voice`, and any custom metadata.
- Markdown bodies represent persona scripts; do not strip formatting—preserve italics/markdown for downstream rendering.
- When loading persona files, maintain YAML frontmatter parsing (see `registry.loadPersonaFile`).

## Package-Specific Notes
- `config` uses `viper` for YAML parsing and exposes `Load`/`LoadDefault` helpers.
- `contextstore` keeps sessions keyed by `sessionID::npcID` and sweeps idle contexts periodically.
- `brain` streams from an OpenAI-compatible endpoint; `DeltaCallback` should respect errors from the callback.
- `transport` exposes both HTTP and WebSocket handlers; HTTP responses always JSON, and WebSocket interactions follow `interact.text`/`interact.done` frames.
- `tts` gracefully degrades on failures (returns `nil` when the upstream TTS fails) and chunks audio via `BinaryWriter`.

## Testing & Observability
- Hit `/health`, `/ws/v1`, and `/v1/interact` to validate runtime behavior.
- Use `just test-http` for HTTP integration tests, and `just test-ws` for WebSocket manual tests (with `wscat`).
- `just stats` uses `curl` to poll `/health`; expect `Server not running` when the binary is offline.
- Coverage artifacts (`coverage.out`, `coverage.html`) are generated by `just test-coverage` and cleaned by `just clean`.

## Tooling Notes
- Node tooling is minimal; the only npm dependency is `wscat`, so a full `npm install` is not strictly necessary unless you use `wscat`.
- `audio/` stores PCM files created during HTTP interactions; treat it as a generated artifact and clean it regularly.
- Binary artifacts (`asterine-router`) and coverage outputs belong to the root and are removed by `just clean`.

## Dependencies & Modules
- Module `npc_service` builds with Go 1.25.5 and keeps dependencies tracked in `go.mod` and `go.sum`.
- Only add indirect dependencies when required; run `devbox run go mod tidy` after editing imports to keep `go.sum` tidy.
- Node support is intentionally limited to `wscat`; avoid checking in unrelated npm packages or lockfile drift.
- `router_spec_v1.3.1.md` documents the canonical API contract; consult it before extending endpoints or response formats.

## NPC & Audio Workflows
- NPC persona files require `id` frontmatter and optional metadata; keep YAML separators and markdown body intact.
- The `audio/` directory hosts PCM files created during HTTP interactions; do not commit its contents.
- HTTP interactions always return JSON (`Content-Type: application/json`) and include `audio_url` when TTS produces output.
- WebSocket interactions stream `interact.text`/`interact.done` frames and binary audio chunks; follow the existing handler for new protocol messages.
- When touching session state, use `contextstore` to maintain TTL/LastSeen logic and avoid persisting partial LLM responses when generation errors occur.

## Configuration & Spec Reference
- `router.yaml` is the source of truth for server port/timeouts, LLM endpoint/model, TTS settings, and context sweeper thresholds.
- Keep `router.yaml` aligned with the structs in `internal/config` (mapstructure tags, snake_case field names).
- When experimenting with configurations, duplicate `router.yaml` (e.g., `router-local.yaml`) and run `just run-config router-local.yaml`.
- Before modifying API behavior, review `router_spec_v1.3.1.md` to ensure compatibility with existing clients.

## Observability & Logging Practices
- Keep `log.Printf` for runtime warnings; add context about NPC/session when you log.
- Reserve `log.Fatalf` for startup failures in `main`.
- The `/health` endpoint reports session count (hit via `just health` or `curl`).
- Use `just stats` to batch-check Go lines, NPC count, and active sessions.
- When extending handlers, emit logs sparingly so streaming clients do not see duplicates.
- Document logging behavior inline when skipping audio or context updates.

## NPC Persona Workflow
- `just new-npc NAME` scaffolds persona markdown; edit frontmatter to include `id`, `name`, `voice`, and optional metadata.
- Keep persona stories in `data/npcs/` and run `just list-npcs` to confirm new IDs.
- Lean on `router_spec_v1.3.1.md` to shape persona expectations (text vs audio channels).
- Reuse existing voice names (e.g., `male_1`, `neutral`) unless you update TTS config accordingly.
- When persona files change, ensure registry reloads pick up the new text (manual restart or file watch).

## Cursor & Copilot Rules
- There are no `.cursor/rules` or `.cursorrules` files in this repository.
- There is no `.github/copilot-instructions.md`; Copilot-specific guidance is absent.
- If you add such files in the future, update this section immediately so downstream agents see the rules.
