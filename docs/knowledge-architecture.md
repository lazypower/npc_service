# Knowledge System Architecture

This document describes the layered architecture of the NPC knowledge system.

## Layer Overview

| Layer | Package | Responsibility |
|-------|---------|----------------|
| **lorectl** | `internal/lorectl/` | Extract structured facts from prose documents |
| **Export** | `internal/lorectl/export/loreengine/` | Validate, clean, and export entities to YAML |
| **Store** | `internal/knowledge/` | Fast lookup, basic indexing, entity storage |
| **Middleware** | `internal/knowledge/` | NPC context injection, tier filtering, relevance boosting |
| **Embeddings** | *(future)* | Semantic similarity for query understanding |

## Data Flow

```
┌─────────────────────────────────────────────────────────────────┐
│                        AUTHORING TIME                           │
├─────────────────────────────────────────────────────────────────┤
│                                                                 │
│   Lore Documents (markdown)                                     │
│          │                                                      │
│          ▼                                                      │
│   ┌─────────────┐                                               │
│   │   lorectl   │  Phase 1: Claim extraction                    │
│   │             │  Phase 2: Relation extraction                 │
│   │             │  Phase 3-4: Entity resolution                 │
│   │             │  Phase 5: Graph construction + pruning        │
│   └──────┬──────┘                                               │
│          │                                                      │
│          ▼                                                      │
│   ┌─────────────┐                                               │
│   │   Export    │  Validation, hygiene filtering, YAML output  │
│   └──────┬──────┘                                               │
│          │                                                      │
│          ▼                                                      │
│   Entity YAML files (data/entities/*.yaml)                      │
│                                                                 │
└─────────────────────────────────────────────────────────────────┘

┌─────────────────────────────────────────────────────────────────┐
│                         RUNTIME                                 │
├─────────────────────────────────────────────────────────────────┤
│                                                                 │
│   Entity YAML files                                             │
│          │                                                      │
│          ▼                                                      │
│   ┌─────────────┐                                               │
│   │    Store    │  Load entities, build indexes                 │
│   │             │  - byGraphID: stable ID lookup                │
│   │             │  - bySlugID: human-readable lookup            │
│   │             │  - byName: mention matching                   │
│   └──────┬──────┘                                               │
│          │                                                      │
│          ▼                                                      │
│   ┌─────────────┐                                               │
│   │ Middleware  │  NPC context injection                        │
│   │             │  - Resolve "your clan" → NPC's faction        │
│   │             │  - Filter by knowledge tier                   │
│   │             │  - Boost affiliated entity facts              │
│   │             │  - Enforce token budget                       │
│   └──────┬──────┘                                               │
│          │                                                      │
│          ▼                                                      │
│   Facts injected into LLM prompt                                │
│                                                                 │
└─────────────────────────────────────────────────────────────────┘
```

## Layer Details

### lorectl (Authoring)

Extracts structured knowledge from prose lore documents.

**Input:** Markdown files with world lore
**Output:** Knowledge graph (claims, entities, relations)

Key phases:
- **Phase 1:** Extract claims with evidence anchors
- **Phase 2:** Extract relations between entities
- **Phase 3-4:** Resolve and deduplicate entities
- **Phase 5:** Build graph, prune orphans, link claims to entities

### Export (Authoring)

Converts knowledge graph to loreengine entity format.

**Input:** Phase 5 knowledge graph
**Output:** Entity YAML files

Key responsibilities:
- Lexical hygiene filtering (garbage entity patterns)
- Schema validation (required fields)
- Fact resolution (skip unresolved claim refs)
- Deterministic output (sorted, reproducible)

### Store (Runtime)

Fast in-memory entity storage with multiple indexes.

**Input:** Entity YAML files
**Output:** Entity/fact lookup results

Key capabilities:
- Load and validate entities at startup
- Index by graph ID, slug ID, and name
- Basic substring search on entity names
- Mention extraction from text

**Limitations (by design):**
- No NPC context awareness
- No semantic understanding
- Lexical matching only

### Middleware (Runtime)

Adds NPC context to knowledge retrieval.

**Input:** Query + NPC persona + Store
**Output:** Filtered, ranked facts for prompt injection

Key responsibilities:
- Resolve references ("your clan" → NPC's faction)
- Filter facts by NPC's knowledge tier
- Boost facts from affiliated entities
- Enforce token budget for fact injection
- Select most relevant facts for prompt

### Embeddings (Future)

Semantic similarity for intent-based retrieval.

**Input:** Query + fact corpus
**Output:** Semantically similar facts ranked by relevance

Key capabilities:
- Understand query intent (beliefs vs. items)
- Match meaning, not just words
- Rank by semantic similarity

**Combines with middleware:** Embeddings find relevant facts, middleware filters by NPC context.

## Design Principles

### Separation of Concerns

Each layer has a single job:
- **lorectl:** Extract structure from prose
- **Export:** Validate and serialize
- **Store:** Index and retrieve
- **Middleware:** Add NPC context
- **Embeddings:** Add semantic understanding

### Dumb Store, Smart Middleware

The store is intentionally naive:
- Fast lookups
- No business logic
- No NPC awareness

Intelligence lives in middleware:
- Context resolution
- Tier filtering
- Relevance scoring

This allows:
- Easy testing of store in isolation
- Swappable middleware strategies
- Clear debugging boundaries

### Defense in Depth

Multiple layers catch bad data:
1. **Phase 5:** Prune entities with no facts
2. **Export:** Lexical hygiene filter + validation
3. **Loader:** Schema validation at load time
4. **Store:** Skip empty names in index

### Graceful Degradation

Failures don't break the system:
- Failed claims → queued for review
- Empty entities → skipped with warning
- Unresolved refs → warning, entity still usable

## Future Enhancements

### Embedding Integration

```
Query → [Embed] → Vector
                     │
Facts → [Embed] → Vectors ──→ [Similarity Search] → Ranked Facts
                                      │
                              [Middleware Filter]
                                      │
                              Filtered, Ranked Facts
```

### Configurable Hygiene

```yaml
# workspace/hygiene.yaml
entity_hygiene:
  reject_prefixes: ["their-", "of-"]
  reject_exact: ["character", "conquest"]
  allow_exact: ["beshat", "ornata"]
  review_queue: []  # Auto-populated with skipped entities
```

### Relation-Based Retrieval

Query "How do the Beshat view the Ornata?" could traverse:
```
Beshat -[opinion_of]-> Ornata
       -[dismisses]-> gold mysticism
```

## See Also

- [NPC Router Setup](operators/npc-router-setup.md) - Operator guide
- [Lore Engine README](lore-engine/README.md) - Entity schema
- [lorectl Reference](lorectl/reference/cli.md) - CLI usage
