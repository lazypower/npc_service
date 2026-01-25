# Resume a Run

Use `lorectl resume` to pick up a partially completed run using the workspace artifacts on disk.

## Resume a document
```
just lorectl-run resume world.md
```

## Resume a directory
Directory paths follow the same recursion and filtering rules as other commands.

```
just lorectl-run resume ./docs
```

The resume logic checks artifacts in order:
1. Phase 0 metadata (`<chunk_id>.json`)
2. Phase 1 claims (`<chunk_id>_claims.json`)
3. Phase 2 relations (`<chunk_id>_relations.json`)

If a file is missing, the phase is re-run. If a file exists but is corrupted, lorectl exits with code 2.

## Force a full re-run
Use `--force` to ignore all existing artifacts:

```
just lorectl-run resume world.md --force
```

## Troubleshooting
- If you see “file exists but is corrupted”, delete the bad artifact or re-run with `--force`.
- If a chunk is ineligible, Phase 1 and 2 are skipped.
- If Phase 1 produces zero claims, Phase 2 is skipped.
