# Integration Truth v1: lorectl → NPC Router

**Version:** 1.0
**Date:** 2026-02-02
**Status:** DRAFT - For Review
**Purpose:** Canonical reference for lorectl ↔ NPC Router integration

---

## 1. What Is Canonical Today

### 1.1 lorectl Outputs (Phase 5)

**Location:** `.lorectl/workspace/graph.json`

```json
{
  "schema_version": "0.5.0",
  "graph": {
    "doc_id": "beshat-iron-mongers",
    "claims": {
      "01d2a7b604188b26": {
        "claim_id": "01d2a7b604188b26",
        "claim_text": "The Beshat means 'of ore' in their dialect",
        "evidence": "Beshat means \"of ore\" in their dialect",
        "noun_name_hint": "Beshat"
      }
    },
    "relations": {},
    "conflicts": [],
    "stats": {
      "total_claims": 10,
      "total_relations": 0
    },
    "schema_version": "0.5.0",
    "graph_id": "a1b2c3d4e5f67890",
    "provenance": {
      "run_id": "run-20260202-143052",
      "build_timestamp": "2026-02-02T12:00:00Z",
      "documents_processed": null,
      "lorectl_version": "0.5.0"
    },
    "entities": {
      "1302d1e493162b98": {
        "entity_id": "1302d1e493162b98",
        "canonical_name": "\u003cbeshat\u003e",
        "display_name": "The Beshat",
        "type": "group",
        "aliases": ["Ironmongers", "iron mongers"],
        "claim_refs": ["01d2a7b604188b26", "3e9f1b8c72a04e63"],
        "related_entities": ["8a4b2c1d3e5f6789"]
      }
    },
    "entity_links": [
      { "claim_id": "01d2a7b604188b26", "entity_id": "1302d1e493162b98", "role": "subject" }
    ],
    "entity_relations": [
      { "source_entity_id": "1302d1e493162b98", "target_entity_id": "8a4b2c1d3e5f6789", "relation_type": "occupies" }
    ],
    "extended_stats": {
      "total_entities": 3,
      "total_entity_links": 10,
      "entity_types": { "group": 1, "location": 2 }
    }
  },
  "build_stats": {
    "input_claims": 12,
    "input_relations": 6,
    "input_entities": 3,
    "output_claims": 10,
    "output_relations": 5,
    "output_entities": 3,
    "entity_links_added": 10,
    "claims_merged": 2,
    "conflicts_found": 0
  }
}
```

> **Note:** In Phase 5 output, `claim_id`, `entity_id`, and `relation_id` are opaque stable hashes (16-char hex). The `canonical_name` field may contain angle-bracket markers (e.g., `\u003cbeshat\u003e` = `<beshat>`). These IDs are the true join keys across the graph.

**Implementation notes for exporters:**

| Field | Reality | Exporter Handling |
|-------|---------|-------------------|
| `graph.relations` | May be `{}` even when `build_stats.input_relations > 0` (filtered/config) | Tolerate empty; don't assume relations exist |
| `entity.claim_refs` | May contain duplicate claim IDs | **Dedupe** before emitting `canonical_facts` |
| `provenance.documents_processed` | May be `null` | Optional; fallback to workspace metadata or `doc_id` |

**Additional exports:**
- `graph.mermaid` - Mermaid diagram
- `graph.dot` - GraphViz format
- `graph.summary.txt` - Human-readable summary

### 1.2 NPC Router Inputs

**Location:** `data/npcs/*.md`

**Format:** YAML frontmatter + Markdown body

```yaml
---
id: arkanthys
name: Arkanthys - the oracle of the sphere
voice: male_1
---

# Personality and behavior rules...

EMBEDDED KNOWLEDGE (THE ONLY FACTS YOU POSSESS)

1. The sphere is called the Asterine Vault...
2. Your imprisonment was punishment for...
...
```

**Key pattern from arkanthys.md:**
- Frontmatter: `id`, `name`, `voice`
- Body: Personality, behavior constraints, response patterns
- **EMBEDDED KNOWLEDGE section**: Hardcoded facts the NPC can reference
- **Constraint rules**: What the NPC must NOT invent

### 1.3 loreengine.Entity Schema

**Location:** `internal/loreengine/entity.go`

```yaml
id: beshat
name: The Beshat
world: thren
domain: factions
category: group

summary:
  one_liner: Mountain ironworkers who supply all factions
  paragraph: |
    A small, tribal network of mountain villages whose ironwork
    is the finest in Orinth...

canonical_facts:
  - id: beshat-meaning
    text: Beshat means "of ore" in their dialect
  - id: beshat-neutrality
    text: The Beshat remain neutral in Orinth's factional politics

unreliable_or_conflicting_accounts:
  - source: Tavern rumors
    claim: "Whose blade pierced whose armor?"
    reliability: low

relations:
  related:
    - type: geography
      id: orinth
      relation: occupy mountain ranges

perspective_overrides:
  elder-mira:
    knowledge_level: full
    allowed_truths: [beshat-meaning, beshat-neutrality]

tags:
  - faction
  - craftsmen
```

---

## 2. Concrete Examples

### 2.1 Source Lore Document

**File:** `lore_processing/03-Factions/Beshat - Iron Mongers.md`

Key sections:
- **Header metadata:** `World: Thren`, `Continent: Orinth`
- **Core content:** Facts about the Beshat (public knowledge)
- **GM Notes section:** "Story Utility" (GM-only, `forbidden` tier)
- **Quick Vocabulary:** Term definitions

### 2.2 Expected lorectl Output (Conceptual)

After running `lorectl process` + `lorectl export loreengine`:

```yaml
# data/entities/beshat.yaml
# ============================================================
# DO NOT EDIT - Generated by lorectl export loreengine
# This file is overwritten on each export. Manual edits will be lost.
# Source: lore_processing/03-Factions/Beshat - Iron Mongers.md
# Generated: 2026-02-02T12:00:00Z
# ============================================================

id: beshat
name: The Beshat
world: thren  # From config default
domain: factions
category: group

summary:
  one_liner: Mountain ironworkers known as the Ironmongers
  paragraph: |
    A small, tribal network of mountain villages whose ironwork
    is the finest in Orinth. Modest, strong, secretive, and quietly
    influential, they supply weapons, armor, and essential iron goods
    to every major power while refusing to be owned by any.

canonical_facts:
  - id: beshat-meaning
    text: Beshat means "of ore" in their dialect
    _tier: public
  - id: beshat-ore-philosophy
    text: In Beshat language, ore can mean any potential not yet refined
    _tier: public
  - id: beshat-structure
    text: The Beshat are small in number and do not build cities
    _tier: public
  - id: beshat-tribal
    text: They are tribal in nature with no capital to capture
    _tier: public
  - id: beshat-geography
    text: The Beshat occupy the mountain ranges of Orinth
    _tier: public
  - id: beshat-neutrality
    text: The Beshat remain neutral in Orinth's factional politics
    _tier: public
  - id: beshat-iron-quality
    text: The Beshat are widely regarded as the best ironworkers in Orinth
    _tier: public
  - id: beshat-koraf
    text: Koraf means "a method of bearing yourself to others" and is also their word for maker's mark
    _tier: insider
  - id: beshat-silent-oracle
    text: Their spiritual figurehead is known as the Silent Oracle who has taken a vow of silence
    _tier: secret

# GM-only content NOT exported to entity file
# (remains in source document only)

_source_documents:
  - lore_processing/03-Factions/Beshat - Iron Mongers.md

tags:
  - auto-generated
  - faction

perspective_overrides: {}  # Managed in NPC files, not here
```

### 2.3 Golden NPC Examples

**Tier 1: Detailed (arkanthys.md pattern)**

```yaml
---
id: beshat-elder
name: Torvak the Smith
voice: male_2
knowledge:
  default_tier: public
  tier_access:
    - insider
    - secret
  entities:
    beshat:
      level: full
      emotional_coloring: proud, protective
      taboos:
        - trade secrets
        - specific village locations
---

# You are TORVAK, a senior Beshat smith and keeper of traditions.

CORE ROLE: An elder craftsman who has forged iron for sixty years...

PERSONALITY:
- Measured, deliberate, speaks in metaphors of craft
- Proud of Beshat heritage but not boastful
- Suspicious of outsiders asking too many questions

BEHAVIOR PRINCIPLES:
1. You may speak of publicly known Beshat culture
2. You NEVER reveal village locations or trade secrets
3. When asked about things you shouldn't share:
   - deflect with craft metaphors
   - change the subject to ironwork
   - offer a proverb instead of an answer

EMBEDDED KNOWLEDGE:
{injected from knowledge graph based on perspective}

CONSTRAINT: You do not invent new Beshat lore beyond what is provided.
```

**Tier 2: Minimal (elara.md pattern)**

```yaml
---
id: elara
name: Elara the Sage
voice: female_1
knowledge:
  default_tier: public
  tier_access:
    - insider
---

You are Elara, an elderly sage and scholar...
```

---

## 3. Mapping Rules v0.1

| lorectl Concept | loreengine Target | Rule | Notes |
|-----------------|-------------------|------|-------|
| `ResolvedEntity.entity_id` | `Entity._graph_entity_id` | direct | **True stable key** - opaque hash, used for all graph joins |
| `ResolvedEntity.canonical_name` | `Entity.id` | slug normalize | Derived alias for filenames/display; see normalizer spec |
| `ResolvedEntity.display_name` | `Entity.name` | direct | Preserve capitalization |
| `ResolvedEntity.type` | `Entity.category` | direct | person, group, location, etc. |
| `ResolvedEntity.type` | `Entity.domain` | mapped | See domain mapping table |
| Claims via `entity_links` | `Entity.canonical_facts[]` | filter by `_graph_entity_id` | Claims linked to this entity; **dedupe claim IDs** (duplicates possible in `claim_refs`) |
| Claim `claim_id` | `CanonicalFact._graph_claim_id` | direct | Opaque hash for traceability |
| Claim text | `CanonicalFact.text` | direct | The extracted claim |
| Claim ID (display) | `CanonicalFact.id` | derived | `{entity-slug}-{index}` for readability |
| `ConflictGroup` | `Entity.conflicts[]` | transform | Map to unreliable accounts |
| `EntityRelation` | `Entity.relations.related[]` | transform | Source/target by `_graph_entity_id` |
| Source document | `Entity._source_documents[]` | collect | Document-level provenance |
| Config default | `Entity.world` | config | From `lorectl.yaml` |

### 3.1 Canonical Name Normalizer

The graph's `entity_id` fields are hash-based keys (e.g., `ent-a1b2c3d4`), while `canonical_name` may contain formatting artifacts like angle brackets (e.g., `<gold lattice structures>`).

**Normalizer rules for `canonical_name` → `Entity.ID`:**

```go
func NormalizeEntityID(canonicalName string) string {
    s := canonicalName
    s = strings.Trim(s, "<>")           // Strip angle brackets
    s = strings.ToLower(s)              // Lowercase
    s = regexp.MustCompile(`[^\w\s-]`).ReplaceAllString(s, "") // Drop punctuation
    s = strings.TrimSpace(s)            // Trim whitespace
    s = regexp.MustCompile(`\s+`).ReplaceAllString(s, "-")     // Collapse whitespace → hyphens
    return s
}
```

**Examples:**
| Input `canonical_name` | Output `Entity.ID` |
|------------------------|-------------------|
| `<gold lattice structures>` | `gold-lattice-structures` |
| `The Beshat` | `the-beshat` |
| `Koraf (maker's mark)` | `koraf-makers-mark` |
| `  Iron   Mongers  ` | `iron-mongers` |

### 3.2 Graph ID Traceability

The opaque hash-based `entity_id` from the graph is the **true stable identity key**. It must be preserved because:
- It's the join key for `entity_links[].entity_id` and `related_entities[]`
- It survives re-resolution (unlike `canonical_name` which may change)
- It enables debugging and graph queries

The human-readable `id` (derived from `canonical_name`) is for filenames and display only.

```yaml
# data/entities/beshat.yaml
id: beshat                              # Derived slug (for filename, display)
name: The Beshat                        # From display_name
_graph_entity_id: 1302d1e493162b98      # TRUE STABLE KEY from graph.json

canonical_facts:
  - id: beshat-001                      # Human-readable derived ID
    text: Beshat means "of ore" in their dialect
    _graph_claim_id: 01d2a7b604188b26   # Opaque hash for graph joins
```

> **Important:** When looking up related entities or filtering claims, always join on `_graph_entity_id` / `_graph_claim_id`, not on the slug-based `id`.

**Domain Mapping:**

| Category | Domain |
|----------|--------|
| person | characters |
| group | factions |
| location | geography |
| item | artifacts |
| concept | metaphysics |
| event | history |
| creature | bestiary |
| time_period | history |
| term | culture |

---

## 4. Architectural Decisions

| Decision | Choice | Rationale |
|----------|--------|-----------|
| **Sync direction** | One-way: lorectl → router | Router is consumer, not producer |
| **Update mode** | Overwrite | Merge is non-deterministic; append bloats |
| **Stable identity key** | `entity_id` (opaque hash) | True stable join key across graph; `canonical_name` slug is derived alias for filenames/display only |
| **Provenance** | Document-level only | Simple; detailed spans not needed |
| **Player/GM partitioning** | Configuration time | NPC perspectives control visibility |
| **Default knowledge** | `public` tier | NPCs know common knowledge by default |
| **Perspective storage** | NPC persona files | Survives entity file overwrites |

### 4.1 Audit Ledger (Router-side)

The router maintains an append-only audit log:

```json
{
  "session_id": "sess-123",
  "timestamp": "2026-02-02T12:00:00Z",
  "npc_id": "beshat-elder",
  "player_input": "Tell me about the Silent Oracle",
  "facts_injected": ["beshat-silent-oracle"],
  "llm_output": "Ah, the Silent Oracle... *pauses* They speak without words..."
}
```

**Purpose:** Capture emergent lore for later canonization.

---

## 5. Knowledge Tiers

| Tier | Meaning | Default Access | Source Marker |
|------|---------|----------------|---------------|
| `public` | Common knowledge | All NPCs | (unmarked) |
| `rumors` | Unverified, may be false | Requires grant | `<!-- TIER: rumors -->` |
| `insider` | Faction/local knowledge | Requires grant | `<!-- TIER: insider -->` |
| `secret` | Closely guarded | Requires grant | `<!-- TIER: secret -->` |
| `forbidden` | GM-only, never revealed | No NPC | `<!-- TIER: forbidden -->` |

**Note:** All tier markers are explicit. No auto-detection of sections like "GM Notes" - use `<!-- TIER: forbidden -->` explicitly.

### 5.1 Marking in Source Documents

```markdown
The Beshat are known for their ironwork.  <!-- public by default -->

<!-- TIER: rumors -->
Taverns whisper: "Whose blade pierced whose armor?"
<!-- /TIER -->

<!-- TIER: insider -->
Koraf is their word for maker's mark and method of self-expression.
<!-- /TIER -->

<!-- TIER: secret -->
The Silent Oracle has not spoken in forty years.
<!-- /TIER -->

<!-- TIER: forbidden -->
## Story Utility (GM Notes)

Use the Beshat to introduce quiet leverage...
<!-- /TIER -->
```

**Important:** All tiers require explicit markers. Section headers like "GM Notes" are NOT auto-detected.

### 5.2 NPC Access Configuration

```yaml
# data/npcs/beshat-elder.yaml
knowledge:
  default_tier: public
  tier_access:
    - insider
    - secret
  entities:
    beshat:
      level: full
    ornata:
      level: partial
      forbidden_facts:
        - ornata-weakness
```

---

## 6. Router Implementation (v0.1)

### 6.1 LoreStore

Loads and indexes all entities on boot:

```go
type LoreStore struct {
    entities map[string]*Entity  // keyed by _graph_entity_id
    bySlug   map[string]*Entity  // keyed by id (slug) for name lookups
}

func (s *LoreStore) Load(dir string) error
func (s *LoreStore) GetByID(graphID string) *Entity
func (s *LoreStore) GetBySlug(slug string) *Entity
func (s *LoreStore) Search(query string) []*Entity  // v0.1: keyword/name match
```

**Boot sequence:**
1. Glob `data/entities/*.yaml`
2. Parse and validate each entity
3. Index by `_graph_entity_id` and `id` (slug)
4. Log warnings for missing required fields

### 6.2 Retrieval (v0.1)

Simple keyword/entity-name matching:

```go
func (s *LoreStore) Search(query string) []*Entity {
    // v0.1: exact or substring match on entity name/aliases
    // Future: embedding-based semantic search
}
```

No embeddings in v0.1. Upgrade path clear.

### 6.3 Prompt Injection

New `<<KNOWLEDGE>>` section between persona and summary:

```
<<SYSTEM>>
{persona}

<<KNOWLEDGE>>
You know the following facts about {entity_name}:
- {fact_1}
- {fact_2}
...

<<SUMMARY>>
{summary}

<<RECENT TURNS>>
...
```

Injector interface:
```go
func InjectKnowledge(persona string, facts []CanonicalFact) string
```

### 6.4 Perspective Gating (v0.1)

Simplest viable rule:

```yaml
# NPC persona frontmatter
knowledge:
  default_tier: public  # Only inject facts at this tier or below
```

**v0.1 behavior:**
- All facts without `_tier` are treated as `public`
- NPC sees only facts where `fact._tier <= npc.knowledge.default_tier`
- Tier ordering: `public < rumors < insider < secret < forbidden`

**Deferred to v0.2+:**
- Per-entity allow/deny lists
- Per-fact overrides
- `forbidden` tier (never injected, exists only in source docs)

---

## 7. What Is NOT Decided Yet

| Topic | Status | Notes |
|-------|--------|-------|
| GUI for knowledge visualization | Future milestone | Config files are stop-gap |
| Semantic search over facts | Optional enhancement | Vector store integration |
| Timeline extraction | Deferred | Manual entry for now |
| Automatic tier inference | Not planned | Explicit marking preferred |
| Bidirectional sync | Not planned | One-way only |
| Conflict presentation to NPCs | Needs design | How do NPCs handle rumors? |

---

## 8. File Layout

```
npc_service/
├── data/
│   ├── npcs/                    # NPC personas (human-authored)
│   │   ├── arkanthys.md
│   │   ├── elara.md
│   │   └── beshat-elder.md
│   └── entities/                # Loreengine entities (lorectl-generated)
│       ├── beshat.yaml
│       ├── ornata.yaml
│       └── _index.yaml          # Optional entity index
├── lore_processing/             # Source lore documents
│   └── 03-Factions/
│       └── Beshat - Iron Mongers.md
└── .lorectl/
    └── workspace/
        └── graph.json           # Knowledge graph output
```

---

## 9. Integration Flow

```
┌─────────────────────────────────────────────────────────────────┐
│                         AUTHORING                               │
├─────────────────────────────────────────────────────────────────┤
│  GM writes lore documents with tier markers                     │
│  lore_processing/03-Factions/Beshat - Iron Mongers.md           │
└─────────────────────────────────────────────────────────────────┘
                              │
                              ▼
┌─────────────────────────────────────────────────────────────────┐
│                       EXTRACTION (lorectl)                      │
├─────────────────────────────────────────────────────────────────┤
│  lorectl process <doc>     → graph.json                         │
│  lorectl export loreengine → data/entities/*.yaml               │
│                                                                 │
│  Entity files are OVERWRITTEN on each export                    │
└─────────────────────────────────────────────────────────────────┘
                              │
                              ▼
┌─────────────────────────────────────────────────────────────────┐
│                    CONFIGURATION (Human)                        │
├─────────────────────────────────────────────────────────────────┤
│  GM authors NPC personas with knowledge config                  │
│  data/npcs/beshat-elder.yaml                                    │
│                                                                 │
│  Perspective configs PRESERVED (not overwritten)                │
└─────────────────────────────────────────────────────────────────┘
                              │
                              ▼
┌─────────────────────────────────────────────────────────────────┐
│                      RUNTIME (Router)                           │
├─────────────────────────────────────────────────────────────────┤
│  1. Load NPC persona + knowledge config                         │
│  2. Load referenced entities from data/entities/                │
│  3. Filter facts by NPC tier access + entity overrides          │
│  4. Inject relevant facts into prompt                           │
│  5. Generate response                                           │
│  6. Log to audit ledger                                         │
└─────────────────────────────────────────────────────────────────┘
                              │
                              ▼
┌─────────────────────────────────────────────────────────────────┐
│                   FUTURE: Canonization                          │
├─────────────────────────────────────────────────────────────────┤
│  GM reviews audit ledger for emergent lore                      │
│  Promotes good content → new source documents                   │
│  Re-runs lorectl → entities updated                             │
└─────────────────────────────────────────────────────────────────┘
```

---

## 10. Decisions Made

| Question | Decision |
|----------|----------|
| **Tier marker syntax** | `<!-- TIER: name -->` HTML comments ✓ |
| **Rumors tier** | Added as distinct tier between public and insider ✓ |
| **GM Notes detection** | Require explicit `<!-- TIER: forbidden -->` markers, no auto-detection ✓ |
| **Summary generation** | Auto-generate from claims ✓ |
| **Entity file header** | Include `# DO NOT EDIT - Generated by lorectl` warning ✓ |
| **Vocabulary/glossary** | Extract as separate entity type (category: `term`) ✓ |

### 9.1 Vocabulary Extraction

Terms from "Quick Vocabulary" sections become separate entities:

```yaml
# data/entities/koraf.yaml
id: koraf
name: Koraf
world: thren
domain: culture
category: term

summary:
  one_liner: Beshat term for "a method of bearing yourself to others"
  paragraph: |
    Koraf is also the Beshat word for "maker's mark". The most common
    expression of Koraf is the iron mask.

canonical_facts:
  - id: koraf-meaning
    text: Koraf means "a method of bearing yourself to others"
  - id: koraf-makers-mark
    text: Koraf is also the Beshat word for maker's mark

relations:
  related:
    - type: culture
      id: beshat
      relation: cultural practice of

_source_documents:
  - lore_processing/03-Factions/Beshat - Iron Mongers.md
```

---

## 11. Next Steps

1. [ ] Review and approve this Integration Truth document
2. [ ] Implement Phase 6.1: `lorectl export loreengine` command
3. [ ] Extend NPC persona schema with `knowledge:` section
4. [ ] Build router knowledge loader
5. [ ] Integrate with context shaper
6. [ ] Test end-to-end with Beshat + sample NPC
