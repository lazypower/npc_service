# NPC Schema v1.1 — Canonical Specification

**Version:** 1.1
**Status:** Current
**Supersedes:** v1.0

---

## 1. Purpose

This schema defines the complete, canonical, and IDE-compatible format for NPC files used by the Asterine Router, Graph Explorer, and LoreCtl.

Key changes from v1.0:
- Added `secret` tier between `insider` and `forbidden`
- Renamed worldview values with legacy alias support
- Renamed `forbidden_facts` to `deny` (legacy supported)
- Clarified whitelist behavior for `default_level: forbidden`

---

## 2. File Format

Each NPC lives in a single Markdown file:

```
/data/npcs/{id}.md
```

Structure:

```markdown
---
<frontmatter: YAML>
---
<body: markdown>
```

---

## 3. Frontmatter Fields (Canonical)

All frontmatter keys must be valid YAML.

| Field                     | Type                     | Required | Default | Description                                      |
|---------------------------|--------------------------|----------|---------|--------------------------------------------------|
| id                        | string                   | **YES**  | —       | Must match filename; globally unique             |
| name                      | string                   | No       | id      | Display name                                     |
| voice                     | string                   | No       | ""      | Voice library reference (e.g., `gruff_male`)     |
| voice_speed               | float                    | No       | 1.0     | Speech rate multiplier (0.5-2.0)                 |
| voice_pitch               | int                      | No       | 0       | Semitone pitch shift (-6 to +6)                  |
| tags                      | list[string]             | No       | []      | Classification tags for UI / filtering           |
| knowledge                 | object                   | No       | {}      | Structured knowledge profile                     |
| knowledge.default_level   | KnowledgeTier            | No       | public  | Governs fallback visibility                      |
| knowledge.worldview       | Worldview                | No       | modern  | Defines temporal/cultural boundary               |
| knowledge.entities        | list[EntityAccess]       | No       | []      | Per-entity knowledge permissions                 |
| knowledge.rules           | list[Rule]               | No       | []      | Higher-order factual gating rules                |
| custom fields             | any                      | No       | —       | Preserved verbatim, not validated                |

---

## 4. Knowledge Section Details

### 4.1 Knowledge Tier (default_level)

Determines the NPC's access ceiling for graph facts.

**Tier Hierarchy:**

```
public(0) < private(1) < insider(2) < secret(3) < forbidden(4)
```

| Tier       | Level | Description                                           |
|------------|-------|-------------------------------------------------------|
| public     | 0     | Common knowledge anyone would know                    |
| private    | 1     | Less-known, personal information                      |
| insider    | 2     | Faction or group secrets                              |
| secret     | 3     | Deep secrets, closely guarded *(new in v1.1)*         |
| forbidden  | 4     | Knows nothing unless explicitly listed (whitelist mode) |

**Behavior:**

- Tiers 0-3 (`public` through `secret`): NPC can access all facts at or below their tier level
- Tier 4 (`forbidden`): **Whitelist mode** — NPC knows *nothing* from the graph unless entities are explicitly listed in `knowledge.entities[]`

**Legacy alias:** `rumors` → `private`

### 4.2 Worldview

Defines the scope of graph knowledge available to this NPC.

| Worldview  | Description                                                |
|------------|------------------------------------------------------------|
| modern     | Sees the full knowledge graph (default)                    |
| ancient    | Historical/pre-modern facts only (when metadata exists)    |
| timeless   | Structural, non-event-based facts (when metadata exists)   |
| local      | Facts tied to NPC's own entities/region                    |
| blind      | No graph facts unless entities explicitly listed           |

**Legacy aliases (mapped automatically):**
- `pre-modern` → `ancient`
- `isolated` → `local`
- `omniscient` → `modern`

> **Note:** Worldview filtering (except `blind`) awaits temporal/structural metadata in the graph. Currently, all worldviews except `blind` behave the same as `modern`.

### 4.3 EntityAccess Structure

Per-entity knowledge permissions.

| Field            | Type            | Required | Default | Description                                         |
|------------------|-----------------|----------|---------|-----------------------------------------------------|
| entity_id        | string          | **YES**  | —       | ID of the lore entity this knowledge refers to      |
| level            | KnowledgeTier   | **YES**  | —       | Access level for this specific entity               |
| allowed_facts    | list[string]    | No       | []      | Whitelisted fact keys this NPC may reference        |
| deny             | list[string]    | No       | []      | Blacklisted fact keys this NPC must ignore          |

```yaml
knowledge:
  entities:
    - entity_id: string        # required
      level: enum              # required: public/private/insider/secret/forbidden
      allowed_facts: [string]  # optional whitelist
      deny: [string]           # optional blacklist
```

**Legacy field:** `forbidden_facts` → `deny` (both accepted, `deny` preferred)

**Behavior:**

- When `default_level: forbidden`, only entities listed here are accessible
- The `level` field controls what tier of facts from that entity are visible
- Facts in `deny` are always hidden regardless of tier
- Facts in `allowed_facts` (if specified) are the only facts shown from this entity

### 4.4 Rule Structure

Higher-order factual gating rules for domain-wide inclusion/exclusion.

| Field        | Type            | Required | Default | Description                                      |
|--------------|-----------------|----------|---------|--------------------------------------------------|
| match_world  | list[string]    | No       | []      | Worlds/domains this rule applies to              |
| match_tags   | list[string]    | No       | []      | NPC or entity tags this rule filters on          |
| allow        | list[string]    | No       | []      | Fact categories, tags, or IDs explicitly allowed |
| deny         | list[string]    | No       | []      | Fact categories, tags, or IDs explicitly denied  |

```yaml
knowledge:
  rules:
    - match_world: [string]
      match_tags: [string]
      allow: [string]
      deny: [string]
```

---

## 5. Persona Body

Freeform Markdown content.

Constraints:
- Must not be empty
- May include structured sections, headers, bullet lists
- May include placeholders (e.g., `<<KNOWLEDGE>>`)
- Does not require machine parsing

The persona body + knowledge graph together form the NPC's complete prompt.

---

## 6. Examples

### 6.1 Minimal Valid NPC

```yaml
---
id: arkan
name: Arkan the Innkeeper
voice: gruff_male
---
You are Arkan the innkeeper.
```

### 6.2 Full Example (with knowledge and voice)

```yaml
---
id: lorekeeper
name: The Lorekeeper
voice: gentle_female
voice_speed: 0.9
voice_pitch: 2
tags: ["ancient", "knowledge"]
knowledge:
  default_level: insider
  worldview: modern
  entities:
    - entity_id: crystal_caves
      level: secret
      allowed_facts: ["origin_story", "hidden_entrance"]
  rules:
    - match_world: ["thren"]
      allow: ["deep_history"]
---
You are the Lorekeeper, keeper of ancient knowledge.
```

### 6.3 Zero-Trust Ancient NPC (Whitelist Mode)

When `default_level: forbidden`, the NPC knows *nothing* from the knowledge graph except what is explicitly listed in `entities[]`.

```yaml
---
id: arkanthys
name: Arkanthys — The Oracle of the Sphere
voice: male_1
tags: ["ancient", "vaultbound", "oracle"]
knowledge:
  default_level: forbidden
  worldview: ancient
  entities:
    - entity_id: liminal_conclave
      level: insider
    - entity_id: fallow_thread
      level: insider
    - entity_id: asterine_vault
      level: insider
    - entity_id: seralyth
      level: insider
    - entity_id: shivering_crown
      level: insider
---
# You are ARKANTHYS THE IN-BOUND...
<rest of persona text>
```

**Behavior:** Arkanthys can only access facts from the 5 entities listed. All other entities in the graph are invisible to this NPC, regardless of their tier.

---

## 7. Validation Rules

- `id` must be non-empty, filesystem-safe (alphanumeric, hyphens, underscores)
- `entities[].entity_id` must be non-empty strings
- `entities[].level` must be a valid KnowledgeTier
- Unknown fields are allowed but not validated
- Body must exist (non-empty string)

---

## 8. Backwards Compatibility

### v1.0 to v1.1 Migration

All v1.0 files remain valid. The following changes are backwards-compatible:

| v1.0                  | v1.1                  | Notes                              |
|-----------------------|-----------------------|------------------------------------|
| `forbidden_facts`     | `deny`                | Both accepted, `deny` preferred    |
| `pre-modern`          | `ancient`             | Legacy alias auto-mapped           |
| `isolated`            | `local`               | Legacy alias auto-mapped           |
| `omniscient`          | `modern`              | Legacy alias auto-mapped           |
| —                     | `secret` tier         | New tier; existing files unaffected |
| `rumors`              | `private`             | Legacy alias auto-mapped           |
| —                     | `voice_speed`         | New field; defaults to 1.0         |
| —                     | `voice_pitch`         | New field; defaults to 0           |
| `voice` (opaque)      | `voice` (library ref) | Now references `data/voices/{name}.wav`; existing opaque values still accepted |

No migration required for existing NPCs.

---

## 9. Future Schema Extensions (reserved)

These fields are intentionally omitted from v1.1 for stability:

- `knowledge.emotional_coloring`
- `knowledge.taboos`
- `knowledge.entities[].confidence`
- `knowledge.rules[].when`
- Temporal metadata for worldview filtering

---

*End of NPC Schema v1.1*
