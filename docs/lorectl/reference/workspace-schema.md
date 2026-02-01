# Workspace Schema Reference

The lorectl workspace stores per-chunk artifacts plus manifest indexes.

## Workspace Layout
```
workspace/
  file.chunks.json
  file.claims.json
  file.relations.json
  workspace.metadata.json
  chunks/
    <chunk_id>.json
    <chunk_id>_claims.json
    <chunk_id>_relations.json
    <chunk_id>_ryr.json
```

## Phase 0: Chunk Metadata
`workspace/chunks/<chunk_id>.json`

Phase 10.1 writes dual-pass metadata: `raw_text` preserves the original chunk for context windows, while `sanitized_text` is used for LLM extraction.

- `schema_version` (string)
- `chunk_id` (string)
- `eligible_for_extraction` (bool)
- `reason` (string)
- `confidence` (int)
- `offset_bytes` (int)
- `offset_tokens` (int)
- `length_tokens` (int)
- `sanitized_hash` (string)
- `raw_hash` (string)
- `raw_text` (string, optional)
- `sanitized_text` (string, optional)
- `file_path` (string)
- `heading_path` (array of strings)
- `top_level_title` (string)
- `first_proper_noun` (string)

## Phase 1: Claims
`workspace/chunks/<chunk_id>_claims.json`

Wrapper:
- `schema_version` (string)
- `claims` (array)

Claim fields:
- `claim_id` (string)
- `chunk_id` (string)
- `claim_text` (string)
- `evidence` (string)
- `offset_start_bytes` (int)
- `offset_end_bytes` (int)
- `full_sentence` (string)
- `noun_name_hint` (string)
- `context_window` (string, optional)

`context_window` is a raw-text excerpt around the evidence offsets when context extraction is enabled.

## Phase 2: Relations
`workspace/chunks/<chunk_id>_relations.json`

Wrapper:
- `schema_version` (string)
- `relations` (array)

Relation fields:
- `relation_id` (string)
- `chunk_id` (string)
- `claim_id` (string)
- `subject` (string)
- `relation` (string)
- `object` (string)
- `evidence` (string)
- `offset_start_bytes` (int)
- `offset_end_bytes` (int)
- `context_window` (string, optional)

`context_window` is a raw-text excerpt around the evidence offsets when context extraction is enabled.

## Phase 2: Relation Quality Metadata (RYR)
`workspace/chunks/<chunk_id>_ryr.json`

- `chunk_id` (string)
- `claims_count` (int)
- `relations_count` (int)
- `ryr` (float)
- `threshold` (float)
- `passed` (bool)
- `attempts` (int)
- `low_confidence` (bool)

## Manifests
Manifest files are indexes only (no content duplication):

- `workspace/file.chunks.json` includes chunk IDs and offsets.
- `workspace/file.claims.json` includes claim IDs and chunk IDs.
- `workspace/file.relations.json` includes relation IDs, chunk IDs, and claim IDs.
