NPC Schema v1 — Canonical Specification

Version: 1.0
Status: Authoritative Draft (pending your approval)

⸻

1. Purpose

This schema defines the complete, canonical, and IDE-compatible format for NPC files used by the Asterine Router, Graph Explorer, and LoreCtl.

It unifies:
	•	Current production NPCs
	•	Intended structured knowledge
	•	CRUD API requirements
	•	Graph Explorer integration

The schema is:
	•	Deterministic
	•	Backwards-compatible
	•	Extensible
	•	Human-writable
	•	Machine-validated

⸻

2. File Format

Each NPC lives in a single Markdown file:

/data/npcs/{id}.md

Structure:

---
<frontmatter: YAML>
---
<body: markdown>


⸻

3. Frontmatter Fields (Canonical)

All frontmatter keys must be valid YAML.

| Field                     | Type                     | Required | Default | Description                                      |
|---------------------------|--------------------------|----------|---------|--------------------------------------------------|
| id                        | string                   | **YES**  | —       | Must match filename; globally unique             |
| name                      | string                   | No       | id      | Display name                                     |
| voice                     | string                   | No       | ""      | TTS or persona voice identifier                  |
| tags                      | list[string]             | No       | []      | Classification tags for UI / filtering           |
| knowledge                 | object                   | No       | {}      | Structured knowledge profile                     |
| knowledge.default_level   | enum                     | No       | public  | Governs fallback visibility                      |
| knowledge.worldview       | enum                     | No       | modern  | Defines temporal/cultural boundary               |
| knowledge.entities        | list[EntityKnowledge]    | No       | []      | Per-entity knowledge permissions                 |
| knowledge.rules           | list[Rule]               | No       | []      | Higher-order factual gating rules                |
| custom fields             | any                      | No       | —       | Preserved verbatim, not validated                |

⸻

4. Knowledge Section Details

4.1 default_level (global fallback)

Determines whether NPC receives public graph knowledge.

Allowed values:
	•	public — modern NPCs, full access to public entities
	•	private — internal-only
	•	insider — privileged access
	•	forbidden — NPC knows nothing not explicitly listed (Arkanthys mode)

4.2 worldview

Defines era or ontological boundary for knowledge expansion.

Allowed values:
	•	modern — default
	•	pre-modern — ancient NPCs (e.g., Arkanthys)
	•	isolated — local-only intelligence
	•	omniscient — narrators, DM tools
	•	blind — knows nothing; reacts but doesn’t inform

4.3 EntityKnowledge Structure

| Field            | Type            | Required | Default | Description                                         |
|------------------|-----------------|----------|---------|-----------------------------------------------------|
| entity_id        | string          | **YES**  | —       | ID of the lore entity this knowledge refers to      |
| level            | enum            | **YES**  | —       | Access level: public / private / insider / forbidden |
| allowed_facts    | list[string]    | No       | []      | Whitelisted fact keys this NPC may reference        |
| forbidden_facts  | list[string]    | No       | []      | Blacklisted fact keys this NPC must ignore          |

```yaml
knowledge:
  entities:
    - entity_id: string        # required
      level: enum              # required: public/private/insider/forbidden
      allowed_facts: [string]  # optional
      forbidden_facts: [string]# optional
```

Behavior
	•	Explicitly whitelists which lore entities the NPC can reference
	•	Filters facts by access level
	•	Participates in graph expansion (1–2 hops depending on worldview)

4.4 Rule Structure

| Field        | Type            | Required | Default | Description                                                    |
|--------------|-----------------|----------|---------|----------------------------------------------------------------|
| match_world  | list[string]    | No       | []      | Worlds/domains this rule applies to                           |
| match_tags   | list[string]    | No       | []      | NPC or entity tags this rule filters on                       |
| allow        | list[string]    | No       | []      | Fact categories, tags, or IDs explicitly permitted            |
| deny         | list[string]    | No       | []      | Fact categories, tags, or IDs explicitly forbidden            |

```yaml
knowledge:
  rules:
    - match_world: [string]
      match_tags: [string]
      allow: [string]
      deny: [string]
```

Rules enable domain-wide inclusion/exclusion of facts.

⸻

5. Persona Body

Freeform Markdown content.

Constraints:
	•	Must not be empty
	•	May include structured sections, headers, bullet lists
	•	May include placeholders (e.g., <<KNOWLEDGE>>)
	•	Does not require machine parsing

The persona body + knowledge graph together form the NPC’s complete prompt.

⸻

6. Minimal Valid NPC Example

---
id: arkan
name: Arkan the Innkeeper
voice: male_1
---
You are Arkan the innkeeper.


⸻

7. Full Example (with knowledge)

---
id: lorekeeper
name: The Lorekeeper
voice: female_1
tags: ["ancient", "knowledge"]
knowledge:
  default_level: public
  worldview: modern
  entities:
    - entity_id: crystal_caves
      level: insider
      allowed_facts: ["origin_story"]
  rules:
    - match_world: ["thren"]
      allow: ["deep_history"]
---
You are the Lorekeeper.


⸻

8. Arkanthys Example (zero-trust ancient NPC)

---
id: arkanthys
name: Arkanthys — The Oracle of the Sphere
voice: male_1
tags: ["ancient", "vaultbound", "oracle"]
knowledge:
  default_level: forbidden
  worldview: pre-modern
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


⸻

9. Validation Rules
	•	id must be non-empty, filesystem-safe
	•	entities[].entity_id must be non-empty strings
	•	entities[].level must be valid enum
	•	Unknown fields allowed but not validated
	•	Body must exist (non-empty string)

⸻

10. Backwards Compatibility

Existing NPCs remain valid:
	•	Arkan, Elara: no knowledge section → valid
	•	Lorekeeper: partial knowledge → valid
	•	Arkanthys: updated using schema but older file loads fine

⸻

11. Future Schema Extensions (reserved)
	•	knowledge.emotional_coloring
	•	knowledge.taboos
	•	knowledge.entities[].confidence
	•	knowledge.rules[].when

These fields are intentionally omitted from v1 for stability.

⸻

End of NPC Schema v1