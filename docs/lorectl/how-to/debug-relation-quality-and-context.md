# Debug Relation Quality and Context Windows

Use relation-quality checks (RYR) and context windows to audit extraction quality, investigate low-yield chunks, and confirm evidence offsets.

## Relation quality (RYR)
RYR is the relations-to-claims ratio per chunk. lorectl retries Phase 2 when the ratio drops below the configured threshold.

Enable or tune RYR checks when Phase 2 returns too few relations. Disable them if you need faster runs or already have external quality gating.

### Common commands
```
just lorectl-run run extraction world.md --min-ryr 0.20 --relation-retry 5
```

```
just lorectl-run run extraction world.md --relation-quality=false
```

```
just lorectl-run run extraction world.md --fallback-model gpt-4o-mini --relation-retry 2
```

### Expected behavior
- If RYR is below the threshold, lorectl retries Phase 2 up to `--relation-retry` times.
- Phase 2 output lines include `RYR=<value>` and `LOW-CONFIDENCE` when retries are exhausted.
- RYR metadata is written to `workspace/chunks/<chunk_id>_ryr.json` for auditing.

If you set RYR in `lorectl.yaml`, enable fallbacks by pairing `relation_quality.fallback_model` with `relation_quality.fallback_enabled: true`.

### What to inspect
```
jq '.' workspace/chunks/<chunk_id>_ryr.json
```

## Context windows
Context windows attach a deterministic, immutable byte slice around each claim or relation evidence. They are derived from `raw_text` in the dual-pass metadata using evidence byte offsets, are non-semantic, and are not used for hashing.

Enable context windows when you need to audit offsets or provide human reviewers a local excerpt. Disable them when you want to minimize output size.

### Common commands
```
just lorectl-run run extraction world.md --context-pre 120 --context-post 120
```

```
just lorectl-run run extraction world.md --context=false
```

### Expected behavior
- Claims and relations include `context_window` when `context.enabled` is true and `raw_text` is available.
- When context windows are disabled or raw text is missing, `context_window` is empty.
- Context windows are not logged by default; debug logs only include their lengths.

### What to inspect
```
jq '.claims[0].context_window' workspace/chunks/<chunk_id>_claims.json
jq '.relations[0].context_window' workspace/chunks/<chunk_id>_relations.json
```
