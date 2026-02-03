# lorectl Processing Pipeline Operator Guide

This guide covers using `lorectl` to process lore documents into a knowledge graph and export to entity files for the NPC router.

## Overview

`lorectl` is an offline CLI tool that:
- Processes markdown lore documents through an LLM pipeline
- Extracts claims (facts) and relations between entities
- Builds a structured knowledge graph
- Exports to entity YAML files for router consumption

## Prerequisites

- Go 1.21+
- Ollama running with models for each phase
- Lore documents in markdown format

## Pipeline Phases

```
┌──────────────────────────────────────────────────────────────────────────┐
│                         lorectl run extraction <file>                           │
├──────────────────────────────────────────────────────────────────────────┤
│                                                                          │
│  Phase 0: Chunking                                                       │
│  ├── Split markdown into semantic chunks                                 │
│  └── Preserve code blocks and structure                                  │
│                                                                          │
│  Phase 1: Claim Extraction                                               │
│  ├── LLM extracts atomic facts from each chunk                          │
│  └── Tags with evidence anchors and entity mentions                      │
│                                                                          │
│  Phase 2: Entity Resolution                                              │
│  ├── Normalize entity names to canonical forms                          │
│  └── Merge duplicate entity references                                   │
│                                                                          │
│  Phase 3: Relation Extraction                                            │
│  ├── LLM identifies relationships between entities                      │
│  └── Validates relations with evidence                                   │
│                                                                          │
│  Phase 4: Relation Confirmation                                          │
│  ├── LLM validates extracted relations                                  │
│  └── Filters low-confidence relations                                    │
│                                                                          │
│  Phase 5: Graph Assembly                                                 │
│  ├── Deduplicate claims and relations                                   │
│  ├── Build entity nodes with claim references                           │
│  └── Output final knowledge graph                                        │
│                                                                          │
└──────────────────────────────────────────────────────────────────────────┘
                                    │
                                    ▼
┌──────────────────────────────────────────────────────────────────────────┐
│                    lorectl export loreengine                             │
├──────────────────────────────────────────────────────────────────────────┤
│                                                                          │
│  Phase 6: Entity Export                                                  │
│  ├── Convert graph entities to YAML format                              │
│  ├── Normalize IDs and names                                            │
│  ├── Validate all entities                                              │
│  └── Write individual entity files + index                               │
│                                                                          │
└──────────────────────────────────────────────────────────────────────────┘
```

## Installation

```bash
go build -o lorectl ./cmd/lorectl
# Or run directly:
devbox run -- go run ./cmd/lorectl
```

## Configuration

### `lorectl.yaml`

Create in project root or `~/.config/lorectl/config.yaml`:

```yaml
llm:
  base_url: "http://localhost:11434"
  api_key: ""
  model: "llama3"
  timeout: "60s"
  temperature: 0.0

phases:
  # Per-phase model overrides (optional)
  phase0:
    model: "phi3-medium"
  phase1:
    model: "mistral-small"
  phase2:
    model: "qwen2.5-7b-instruct"
    timeout: "90s"

chunking:
  max_tokens: 3500              # Max tokens per chunk

workspace:
  path: "./workspace"           # Working directory for outputs
  force: false                  # Overwrite existing outputs

retries:
  enabled: false
  max_attempts: 5
  backoff_initial_ms: 200
  backoff_multiplier: 1.5

# Phase 10.1: Relation quality heuristics
relation_quality:
  enabled: true
  min_relation_yield_ratio: 0.10
  low_yield_retry_attempts: 3
  fallback_model: ""
  fallback_enabled: false

# Phase 10.2: Context windows for claims
context:
  enabled: true
  pre_bytes: 80
  post_bytes: 80

# v2.2: Text normalization
normalization:
  mode: "v2.2"
  collapse_spaces: true
  preserve_code: true
  version: "v2.2.0"

# v2.2: Embedding settings
embedding:
  provider: "ollama"
  model_id: "nomic-embed-text"
  base_url: "http://localhost:11434"
  dimensions: 768
  batch_size: 32
  cache_enabled: true

# v2.2: Candidate pair generation
candidates:
  locality_window: 3
  similarity_threshold: 0.75
  top_k: 15
  max_pairs_per_doc: 500
  include_locality: true
  include_semantic: true

# v2.2: Caching
cache:
  llm_enabled: true
  embedding_enabled: true
  ttl_seconds: 0                # 0 = no expiry

# v2.2: Graph assembly
graph:
  deduplication_enabled: true
  claim_similarity_threshold: 0.92
  evidence_similarity_threshold: 0.85
  conflict_detection_enabled: true
  recompute_ids: true
```

## Basic Usage

### Full Pipeline (Recommended)

```bash
# Build complete knowledge graph (phases 0-5)
lorectl build docs/lore/ornata-history.md

# Export to entity YAML files (phase 6)
lorectl export loreengine \
  --workspace ./workspace \
  --output ./data/entities \
  --world "Ornata"
```

### Quick Reference

| Command | Phases | Description |
|---------|--------|-------------|
| `lorectl build <path>` | 0-5 | **Full pipeline** - build knowledge graph |
| `lorectl export loreengine` | 6 | Export to YAML |
| `lorectl run extraction <path>` | 0-2 | Partial: Chunking → Claims → Entities |
| `lorectl run phase <N> <path>` | N | Run single phase (for debugging) |
| `lorectl resume <path>` | - | Resume from checkpoint |

### Force Reprocessing

```bash
lorectl build docs/lore/ornata-history.md --force
```

### Resume Interrupted Processing

```bash
lorectl resume docs/lore/ornata-history.md
```

### Running Individual Phases (Advanced)

For debugging or targeted fixes, run phases individually:

```bash
lorectl run extraction docs/lore/ornata-history.md  # phases 0-2
lorectl run phase 3 docs/lore/ornata-history.md     # relation extraction
lorectl run phase 4 docs/lore/ornata-history.md     # relation confirmation
lorectl run phase 5 docs/lore/ornata-history.md     # graph assembly
```

## Workspace Structure

After processing, the workspace contains:

```
workspace/
├── graph.json                  # Final knowledge graph (Phase 5 output)
├── phase0_chunks.json          # Chunked document
├── phase1_claims.json          # Extracted claims
├── phase2_entities.json        # Resolved entities
├── phase3_relations.json       # Extracted relations
├── phase4_confirmed.json       # Confirmed relations
├── phase5_graph.json           # Assembled graph
├── embeddings/                 # Cached embeddings
│   └── *.json
├── cache/                      # LLM response cache
│   └── *.json
└── provenance.json             # Processing metadata
```

### `graph.json` Structure

```json
{
  "schema_version": "0.5.0",
  "graph": {
    "entities": {
      "abc123def456": {
        "canonical_name": "The Beshat",
        "display_name": "The Beshat",
        "type": "faction",
        "claim_refs": ["claim-001", "claim-002"],
        "documents": ["ornata-history.md"]
      }
    },
    "claims": {
      "claim-001": {
        "claim_text": "The Beshat are master ironworkers",
        "source_chunk_id": "chunk-3",
        "evidence": [{"text": "...", "offsets": [120, 180]}]
      }
    },
    "entity_relations": [
      {
        "source_entity_id": "abc123def456",
        "target_entity_id": "xyz789ghi012",
        "relation_type": "allied_with"
      }
    ]
  },
  "build_stats": {
    "total_claims": 42,
    "total_entities": 15,
    "total_relations": 8
  }
}
```

## Export Command

### Full Syntax

```bash
lorectl export loreengine [flags]

Flags:
  --workspace string   Workspace directory (default "./workspace")
  --output string      Output directory for entity files (default "./data/entities")
  --world string       World name to tag entities (default "default")
  --include-orphans    Include entities with no claims
```

### Entity File Output

Each entity becomes a YAML file:

```yaml
# ============================================================
# DO NOT EDIT - Generated by lorectl export loreengine
# This file is overwritten on each export. Manual edits will be lost.
# Generated: 2024-01-15T10:30:00Z
# ============================================================

id: the-beshat
name: The Beshat
world: Ornata
domain: factions
category: faction
summary:
  one_liner: The Beshat are master ironworkers who live in the mountains.
  paragraph: |
    The Beshat are a faction known for their exceptional ironworking skills.
    They inhabit the mountain regions and have a long tradition of crafting
    weapons and tools. Their forges are legendary throughout the land.
canonical_facts:
  - id: the-beshat-001
    text: The Beshat are master ironworkers
    tier: public
    _graph_claim_id: claim-001
  - id: the-beshat-002
    text: The Beshat live in the mountain regions
    tier: public
    _graph_claim_id: claim-002
relations:
  related:
    - type: allied_with
      id: ornata-kingdom
      relation: allied_with
      _graph_entity_id: xyz789ghi012
_graph_entity_id: abc123def456
_source_documents:
  - ornata-history.md
tags:
  - auto-generated
```

### Index File

An `_index.yaml` summarizes all exported entities:

```yaml
schema_version: "1.0.0"
generated: "2024-01-15T10:30:00Z"
total_entities: 15
entities:
  - id: the-beshat
    name: The Beshat
    category: faction
    domain: factions
    _graph_entity_id: abc123def456
    fact_count: 5
  - id: ornata-kingdom
    name: Ornata Kingdom
    category: location
    domain: geography
    _graph_entity_id: xyz789ghi012
    fact_count: 12
```

## Validation

The exporter validates entities before writing:

- `id` is required
- `name` is required
- `_graph_entity_id` is required
- `category` is required
- Each fact must have `id`, `text`, and `_graph_claim_id`

Invalid entities cause the export to **fail fast** with detailed error messages.

## Troubleshooting

### "No entities in graph"

The knowledge graph is empty. Check:
- Phase 5 completed successfully
- Source document contains extractable facts

### "Validation failed: N invalid entities"

Some entities are missing required fields. Review the error messages and check:
- Phase 2 entity resolution output
- Phase 5 graph assembly

### LLM Timeouts

Increase timeout in config:
```yaml
llm:
  timeout: "120s"
```

Or use a faster model for specific phases:
```yaml
phases:
  phase1:
    model: "phi3-mini"
    timeout: "30s"
```

### Low Relation Yield

If Phase 4 produces few relations:
```yaml
relation_quality:
  enabled: true
  min_relation_yield_ratio: 0.05  # Lower threshold
  low_yield_retry_attempts: 5     # More retries
```

### Resume Not Finding State

Ensure `--workspace` points to the correct directory containing phase output files.

## Performance Tips

1. **Enable caching**: Reduces redundant LLM calls on reruns
   ```yaml
   cache:
     llm_enabled: true
     embedding_enabled: true
   ```

2. **Use appropriate models**: Smaller models for simpler phases
   ```yaml
   phases:
     phase0:
       model: "phi3-mini"  # Chunking doesn't need large model
   ```

3. **Batch processing**: Process multiple documents, then export once

4. **Check embeddings**: Ensure embedding model is loaded in Ollama
   ```bash
   ollama pull nomic-embed-text
   ```

## Pipeline Integrity

### Idempotency

- Same input + same config = same output (when caching enabled)
- Graph entity IDs are content-hashed for stability

### Provenance Tracking

`provenance.json` records:
- Source documents processed
- Processing timestamps
- Config versions used
- Phase completion status

### Versioning

Schema versions ensure compatibility:
- `graph.json`: schema_version `0.5.0`
- Entity YAML: implicit v1.0 format
- Index: schema_version `1.0.0`
