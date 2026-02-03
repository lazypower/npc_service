# Phase 10.4 Addendum - Graceful Degradation via Fail Queues

## Purpose
Enable lorectl extraction phases to continue processing when individual claims or relations fail to parse, rather than failing the entire phase. Failed items are queued for later review or reprocessing.

## Problem Statement
LLM outputs are inherently variable. Even with careful prompting, models occasionally produce:
- Malformed lines (missing delimiters, wrong format)
- Paraphrased evidence that doesn't match source text
- Extra commentary or partial outputs

Previously, a single malformed line would fail the entire phase after exhausting retries, losing all successfully parsed items from that chunk.

## Solution: Fail Queue Pattern
Instead of failing on first error, collect failures into a queue while continuing with successful parses. This provides:

1. **Pipeline continuity** - Extraction completes with available good data
2. **Visibility** - Failed items are logged with full context for review
3. **Quality filtering** - LLM's best work proceeds; garbage is set aside
4. **Debugging insight** - Patterns in failures reveal prompt or model issues

## Specification

### Queue Files
```
workspace/failed_claims.json    # Phase 1 failures
workspace/failed_relations.json # Phase 2 failures
```

### Queue Schema (v0.4.2)
```json
{
  "schema_version": "0.4.2",
  "updated_at": "2026-02-03T15:00:00Z",
  "failed": [
    {
      "chunk_id": "a17c943eb4f28d11",
      "raw_line": "- The Beshat are ironworkers",
      "error": "expected 3 parts, got 1",
      "phase": "parse",
      "attempts": 1,
      "timestamp": "2026-02-03T15:00:00Z",
      "abandoned": false
    }
  ]
}
```

### Failure Phases
- `parse` - Line format doesn't match expected structure
- `evidence_match` - Evidence string not found in chunk (even with fuzzy matching)
- `validate` - Parsed item fails validation rules

### Phase 1 Behavior
- `ParseClaimsOutputWithQueue()` collects failures instead of returning error
- Successfully parsed claims continue to Phase 2
- Output: `Phase 1: extracted 45 claims (3 queued for review)`

### Phase 2 Behavior
- `ParseRelationsOutputWithQueue()` collects failures instead of returning error
- Successfully parsed relations continue to Phase 3+
- Output: `Phase 2: extracted 38 relations (2 queued for review)`

### Queue Operations
- **Append on failure** - New failures are appended to existing queue
- **Create if missing** - Queue file created automatically on first failure
- **Atomic writes** - Temp file + rename pattern for crash safety

## Additional Fixes

### qwen3 Thinking Mode
The qwen3 model has a "thinking mode" that consumes tokens for chain-of-thought reasoning before producing output. This can exhaust the token limit before any response is generated.

Fix: Append `/no_think` to prompts when using qwen3 models to disable thinking mode.

### Token Limit
Increased `NumPredict` from 2000 to 4000 tokens to provide headroom for complex extraction tasks.

## Acceptance Criteria
- [ ] Phase 1 continues when individual claim lines fail to parse
- [ ] Phase 2 continues when individual relation lines fail to parse
- [ ] Failed items are persisted to queue files with full context
- [ ] Queue files are created automatically on first failure
- [ ] Output shows count of queued failures alongside successful extractions
- [ ] qwen3 models produce direct output without thinking overhead

## Future Considerations
- `lorectl show-failed` - Inspect queued failures
- `lorectl retry-failed` - Reprocess with different prompts/models
- `lorectl abandon-failed` - Mark failures as unrecoverable
- Automatic retry with fallback model for specific error patterns
