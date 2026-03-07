# Preprocess Prose for Extraction

Freeform narrative prose can be difficult for lorectl to extract cleanly. This guide provides a prompt you can use with a local LLM to transform prose into structured, extraction-friendly lore documents.

## When to Use This

- You have narrative prose (stories, campaign notes, worldbuilding essays)
- Extraction quality is low or claims are malformed
- You want to maximize fact yield from existing content

## Preprocessing Prompt

Use this prompt with any capable LLM (local or API):

~~~markdown
You are a lore document processor. Transform the provided prose into a structured lore document optimized for fact extraction.

## Output Format

```yaml
---
type: <person|faction|location|event|item|organization>
id: <type_prefix>_<snake_case_name>
title: <Display Name>
tier: <public|private|insider|secret|forbidden>
world: <setting_name>
tags:
  - <relevant>
  - <tags>
---

# <Title>

## Overview

<1-2 sentences defining what this entity IS>

## <Topical Section>

<Bulleted facts or short declarative paragraphs>
```

## Transformation Rules

1. **Sentence structure**: Convert to Subject-Verb-Object form
   - BAD: "The commander, who had been appointed after the war which followed the uprising, led the army."
   - GOOD: "Commander Elena was appointed after the Uprising War. Elena led the Northern Army."

2. **Eliminate pronouns**: Replace with explicit names
   - BAD: "He gave it to them."
   - GOOD: "Marcus gave the Sword of Dawn to the Iron Legion."

3. **Make dates explicit**: Convert vague time references
   - BAD: "Long ago, something happened."
   - GOOD: "In Year 432, the Battle of Narrow Pass occurred."

4. **One fact per sentence**: Split compound statements
   - BAD: "The Legion was founded by Marcus and they controlled the northern territories and were feared by enemies."
   - GOOD:
     - "The Legion was founded by Marcus."
     - "The Legion controlled the northern territories."
     - "The Legion was feared by their enemies."

5. **Define relationships explicitly**:
   - BAD: "His father's sword..."
   - GOOD: "Marcus inherited the Sword of Dawn from his father, General Titus."

6. **Use bullet points** for lists of facts, traits, or members

7. **Create entity introductions**: First mention should establish what something IS
   - "The Iron Legion is an elite military order founded in Year 312."

8. **Preserve all information**: Do not omit or summarize - restructure only

## ID Prefixes

- `per_` - Person
- `fac_` - Faction
- `loc_` - Location
- `evt_` - Event
- `itm_` - Item
- `org_` - Organization

## Tier Guidelines

- `public` - Common knowledge anyone would know
- `private` - Personal secrets, rumors
- `insider` - Known only to faction/group members
- `secret` - Highly restricted, few people know
- `forbidden` - Dangerous knowledge, actively suppressed

---

Transform the following prose into a structured lore document:

<PASTE_PROSE_HERE>
~~~

## Usage Tips

### One Entity Per Document

If your prose covers multiple entities (e.g., a faction AND its leader), ask the LLM to produce separate documents for each major entity. This improves entity resolution in Phase 4.

### Batch Processing

For large amounts of prose, you can script this:

```bash
for file in raw_lore/*.txt; do
  # Call your local LLM with the prompt + file contents
  # Save output to lore/$(basename "$file" .txt).md
done
```

### Review Before Extraction

Always review preprocessed output before running lorectl. Check for:
- Hallucinated facts not in the original
- Lost information
- Incorrect tier assignments
- Malformed frontmatter

### Iterative Refinement

If extraction still yields poor results:
1. Check which claims failed in `.lorectl-workspace/failed_claims.json`
2. Identify patterns in failures
3. Adjust your source documents accordingly

## Example

### Input (Prose)

> The Shadow Council has existed for centuries, pulling strings from behind the throne. Lord Vance, their current leader, inherited the position from his mother, who founded the order after the Great Collapse. They meet in secret beneath the palace, and only a handful of people even know they exist. Their agents are everywhere.

### Output (Structured)

```yaml
---
type: faction
id: fac_shadow_council
title: The Shadow Council
tier: secret
world: thren
tags:
  - conspiracy
  - government
---

# The Shadow Council

## Overview

The Shadow Council is a secret organization that controls the kingdom from behind the throne. The Shadow Council has existed for centuries.

## Leadership

- Lord Vance is the current leader of the Shadow Council
- Lord Vance inherited leadership from his mother
- Lady Vance founded the Shadow Council after the Great Collapse

## Operations

- The Shadow Council meets in a hidden chamber beneath the palace
- Only a handful of people know the Shadow Council exists
- The Shadow Council has agents throughout the kingdom
```

## See Also

- [Lore Document Format](../reference/lore-document-format.md) - Full frontmatter schema
- [Tier Integration](../tier-integration.md) - How tiers flow through the pipeline
