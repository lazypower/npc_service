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

## Global Flags
- `--llm-url` LLM API base URL (default `http://localhost:11434`)
- `--llm-model` LLM model name (default `llama3`)
- `--llm-api-key` API key for the LLM backend
- `--force` Reprocess all phases and overwrite existing outputs

## Output Locations
All outputs are written under `workspace/`.

- `workspace/file.chunks.json`
- `workspace/file.claims.json` (when manifests are written)
- `workspace/file.relations.json` (when manifests are written)
- `workspace/chunks/<chunk_id>.json`
- `workspace/chunks/<chunk_id>_claims.json`
- `workspace/chunks/<chunk_id>_relations.json`
