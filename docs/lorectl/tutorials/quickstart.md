# Lorectl Quickstart

This tutorial walks through a minimal end-to-end extraction run using the default lorectl settings.

## Before you begin
- Ensure you can run `lorectl` (or use `just lorectl-run`).
- Start your LLM backend and set flags if it differs from defaults.

Default LLM settings:
- Base URL: `http://localhost:11434`
- Model: `llama3`

## 1. Prepare a document
Create a Markdown file (example `world.md`):

```
The city of Ornata stands tall. It was founded in 1204.
```

## 2. Run the extraction
Run the pipeline (phases 0 → 2):

```
just lorectl-run run extraction world.md
```

To run the same pipeline on a directory, pass a folder path instead. lorectl walks directories recursively, processes only `.md`/`.txt` files, skips hidden paths, and runs files in lexicographic order:

```
just lorectl-run run extraction ./docs
```

You should see per-chunk progress logs, including Phase 0 eligibility and Phase 1/2 counts.

## 3. Inspect outputs
lorectl writes outputs under `workspace/`:

- `workspace/file.chunks.json` (document chunk manifest)
- `workspace/chunks/<chunk_id>.json` (phase 0 metadata)
- `workspace/chunks/<chunk_id>_claims.json` (phase 1 claims)
- `workspace/chunks/<chunk_id>_relations.json` (phase 2 relations)

## 4. Re-run safely
Run again and lorectl will skip completed artifacts:

```
just lorectl-run run extraction world.md
```

Use `--force` to reprocess everything:

```
just lorectl-run run extraction world.md --force
```
