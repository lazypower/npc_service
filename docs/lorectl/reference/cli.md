# Lorectl CLI Reference

## Commands

### `lorectl chunk <path>`
Chunk a document and write a chunk manifest to `workspace/file.chunks.json`.

### `lorectl run extraction <path>`
Run the full pipeline (phases 0–2) with resume logic.

### `lorectl run phase <0|1|2> <path>`
Run a single phase:
- `0` Phase 0 eligibility
- `1` Phase 1 claims extraction
- `2` Phase 2 relation extraction

### `lorectl resume <path>`
Resume a previously started extraction run using workspace artifacts.

## Path Inputs
All commands that accept `<path>` support files or directories. Directory inputs are handled with deterministic rules so multi-file runs are stable.

- Directories are walked recursively.
- Only `.md` and `.txt` files are processed (case-insensitive).
- Hidden files and directories (name starts with `.`) are skipped.
- Targets are sorted lexicographically before processing.
- lorectl exits with a usage error if a directory contains no eligible files.

Examples:
```
lorectl run extraction ./docs
lorectl run phase 1 ./notes
lorectl chunk ./worldbuilding
```

## Global Flags
- `--config` Configuration file path (default `./lorectl.yaml` or `~/.config/lorectl/config.yaml`)
- `--llm-url` LLM API base URL (default `http://localhost:11434`)
- `--llm-model` LLM model name (default `llama3`)
- `--llm-api-key` API key for the LLM backend
- `--force` Reprocess all phases and overwrite existing outputs
- `--workspace` Workspace directory path
- `--debug` Log LLM request/response payloads
- `--relation-quality` Enable relation quality checking (RYR)
- `--min-ryr` Minimum relation yield ratio threshold
- `--relation-retry` Max retry attempts on low RYR
- `--fallback-model` Fallback model for low RYR
- `--context` Enable context window extraction
- `--context-pre` Bytes of context before evidence
- `--context-post` Bytes of context after evidence

## Configuration Keys
These keys live under `relation_quality` and `context` in the YAML config. CLI flags override them.

```yaml
relation_quality:
  enabled: true
  min_relation_yield_ratio: 0.10
  low_yield_retry_attempts: 3
  fallback_model: ""
  fallback_enabled: false

context:
  enabled: true
  pre_bytes: 80
  post_bytes: 80
```

## Output Locations
All outputs are written under `workspace/`.

- `workspace/file.chunks.json`
- `workspace/file.claims.json` (when manifests are written)
- `workspace/file.relations.json` (when manifests are written)
- `workspace/chunks/<chunk_id>.json`
- `workspace/chunks/<chunk_id>_claims.json`
- `workspace/chunks/<chunk_id>_relations.json`
