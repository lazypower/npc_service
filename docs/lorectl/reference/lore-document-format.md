# Lore Document Format

This document specifies the format for lore documents processed by lorectl. Following these guidelines ensures optimal extraction quality.

## Frontmatter Schema

Lore documents use YAML frontmatter to declare metadata that flows through the extraction pipeline:

```yaml
---
type: faction                    # Entity type (person, faction, location, etc.)
id: fac_Beshat                   # Unique identifier with type prefix
title: Beshat                    # Display name
tier: public                     # Knowledge tier (required for access control)
world: thren                     # World/setting identifier
timeline: ancient                # Temporal context (optional)
aliases:
  - beshat
  - the_beshat_people
tags:
  - culture
  - koraf
source: "[[Beshat - Iron Mongers]]"  # Obsidian provenance link
---

# Document content starts here...
```

## Field Specifications

| Field | Required | Type | Default | Description |
|-------|----------|------|---------|-------------|
| `id` | Yes | string | - | Unique identifier with type prefix (e.g., `per_`, `fac_`, `loc_`) |
| `tier` | Yes | enum | `public` | Knowledge access tier |
| `type` | No | string | inferred | Entity type hint for classification |
| `title` | No | string | from id | Display name / canonical name |
| `world` | No | string | from config | World/setting for worldview filtering |
| `timeline` | No | string | null | Temporal context for time-based filtering |
| `aliases` | No | string[] | [] | Alternative names for entity resolution |
| `tags` | No | string[] | [] | Categorization tags for filtering/search |
| `source` | No | string | null | Obsidian wiki-link for provenance tracking |

### ID Prefixes

Use consistent prefixes for entity IDs:

| Prefix | Entity Type | Example |
|--------|-------------|---------|
| `per_` | Person | `per_marcus_aurelius` |
| `fac_` | Faction | `fac_iron_legion` |
| `loc_` | Location | `loc_narrow_pass` |
| `evt_` | Event | `evt_battle_of_narrow_pass` |
| `itm_` | Item | `itm_sword_of_dawn` |
| `org_` | Organization | `org_merchants_guild` |

### Tier Values

Tiers control NPC access to knowledge facts:

| Tier | Level | Description |
|------|-------|-------------|
| `public` | 0 | General knowledge, anyone can know |
| `private` | 1 | Personal/confidential (legacy alias: `rumors`) |
| `insider` | 2 | Faction/guild members only |
| `secret` | 3 | Very restricted knowledge |
| `forbidden` | 4 | Knowledge that shouldn't exist |

### Timeline Values (Optional)

When present, enables temporal filtering for worldview-aware NPCs:

| Value | Description |
|-------|-------------|
| `ancient` | Historical/pre-modern facts |
| `medieval` | Middle era facts |
| `modern` | Current era facts |
| `timeless` | Structural, non-event facts (default if omitted) |

## Document Structure

### Recommended Template

```markdown
---
type: faction
id: fac_iron_legion
title: The Iron Legion
tier: insider
world: thren
timeline: medieval
aliases:
  - Iron Guard
  - The Legion
tags:
  - military
  - faction
source: "[[Iron Legion - Origins]]"
---

# The Iron Legion

## Overview

The Iron Legion is an elite military order founded during the Age of Conquest.
They serve as the realm's primary defensive force against external threats.

## Leadership

General Marcus commands the Legion from the Northern Fortress.
His predecessor was Commander Elena, who died defending the Narrow Pass.

## Known Facts

- The Legion employs a defensive strategy known as "Iron Wall Formation"
- They consider surrender to be dishonorable
- Membership requires a blood oath

## Historical Events

### The Battle of Narrow Pass (Year 432)

Commander Elena led the Legion against the Orc Horde.
Despite being outnumbered 5-to-1, the Legion held for three days.
```

### Patterns That Maximize Extraction

**Subject-Verb-Object sentences:**
- "Marcus commands the Legion" (extractable)
- "The commander who leads..." (harder to extract)

**Named dates/eras:**
- "Year 432" or "Age of Conquest" (precise)
- "Long ago" (ambiguous, avoid)

**Hierarchical headers:**
- H1 > H2 > H3 provides context inheritance
- Claims inherit context from their heading path

**Entity introductions:**
- "The Iron Legion is an elite military order" (defines the entity)
- First mention should establish what something IS

**Explicit relationships:**
- "Elena's predecessor was Marcus"
- "The fortress belongs to the Legion"

**Bulleted facts:**
- Each bullet = one extractable claim
- Clear, self-contained statements

### Patterns to Avoid

**Nested prose with multiple clauses:**
```markdown
# Bad
The commander, who had been appointed after the war which followed
the uprising that started when the king died, led the army.

# Good
The commander was appointed after the war.
The war followed the uprising.
The uprising started when the king died.
The commander led the army.
```

**Pronouns without clear antecedent:**
```markdown
# Bad
He gave it to them.

# Good
Marcus gave the sword to the Legion.
```

**Ambiguous dates:**
```markdown
# Bad
Long ago, something happened.

# Good
In Year 432, the Battle of Narrow Pass occurred.
```

**Mixed tiers in one document:**
- Split into separate documents with different tier values
- Each document should have ONE tier

**Long paragraphs:**
- Paragraphs with more than 5 sentences are harder to extract from
- Break into smaller, focused paragraphs or bullet points

## Examples

### Person Document

```yaml
---
type: person
id: per_arkan
title: Arkan the Innkeeper
tier: public
world: thren
aliases:
  - arkan
  - the innkeeper
tags:
  - npc
  - merchant
source: "[[NPCs/Arkan]]"
---

# Arkan the Innkeeper

## Background

Arkan runs the Golden Goose tavern in the merchant district.
He moved to the city twenty years ago from the northern villages.

## Appearance

Arkan is a heavyset man in his fifties with a gray beard.
He wears a stained apron and carries a wooden club behind the bar.

## Relationships

- Arkan is married to Helena
- Arkan's daughter Mira helps at the tavern
- Arkan owes money to the Merchants Guild
```

### Location Document

```yaml
---
type: location
id: loc_narrow_pass
title: The Narrow Pass
tier: public
world: thren
timeline: timeless
tags:
  - geography
  - military
source: "[[Locations/Narrow Pass]]"
---

# The Narrow Pass

## Geography

The Narrow Pass connects the Northern Reaches to the Central Plains.
The pass is only wide enough for three horsemen to ride abreast.
Steep cliffs rise on both sides to a height of two hundred feet.

## Strategic Importance

The Narrow Pass is the only land route through the Iron Mountains.
Whoever controls the pass controls trade between north and south.
```

### Secret Knowledge Document

```yaml
---
type: faction
id: fac_shadow_council
title: The Shadow Council
tier: secret
world: thren
timeline: modern
tags:
  - conspiracy
  - government
source: "[[Factions/Shadow Council]]"
---

# The Shadow Council

## Existence

The Shadow Council secretly controls the kingdom's policies.
They operate from a hidden chamber beneath the palace.

## Members

- Lord Vance is the Council's leader
- Lady Sera manages their spy network
- Magister Thorne provides arcane support
```

## Backwards Compatibility

Documents without frontmatter are fully supported. The pipeline defaults to:

- `tier`: "public"
- `world`: from lorectl config
- `timeline`: null (timeless)
- Other fields: inferred from content

Existing documents continue to work without modification.

## Schema Version

This format is supported in lorectl schema version 0.5.0 and later.
