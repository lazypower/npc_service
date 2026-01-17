# Workspace Schema Reference

The lorectl workspace stores per-chunk artifacts plus manifest indexes.

## Workspace Layout
```
workspace/
  file.chunks.json
  file.claims.json
  file.relations.json
  chunks/
    <chunk_id>.json
    <chunk_id>_claims.json
    <chunk_id>_relations.json
```

## Phase 0: Chunk Metadata
`workspace/chunks/<chunk_id>.json`

- `schema_version` (string)
- `chunk_id` (string)
- `eligible_for_extraction` (bool)
- `reason` (string)
- `confidence` (int)
- `offset_bytes` (int)
- `offset_tokens` (int)
- `length_tokens` (int)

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

## Manifests
Manifest files are indexes only (no content duplication):

- `workspace/file.chunks.json` includes chunk IDs and offsets.
- `workspace/file.claims.json` includes claim IDs and chunk IDs.
- `workspace/file.relations.json` includes relation IDs, chunk IDs, and claim IDs.
