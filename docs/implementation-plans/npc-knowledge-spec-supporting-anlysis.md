Okay, yeah — your nervousness is valid. When a project has been iterated via lots of daily chat threads, “canon” gets mushy fast unless we pin it down in one authoritative snapshot.

Here’s the clean answer: I can reconstruct a lot from prior project context, but for integration planning (especially schema + contract work), you’ll move way faster if you hand me a small, surgical doc pack that locks what’s real right now.

Below is the doc pack that will most expedite a review + a glue-service implementation plan.

⸻

The minimum doc pack I want (high leverage, low effort)

1) Canon Snapshot: “Integration Truth v1” (1–2 pages)

This is the “stop arguing with history” document.

Include:
	•	What is canonical today about lorectl outputs (formats, IDs, entity model)
	•	What is canonical today about NPC Router inputs (file layout, persona fields, runtime expectations)
	•	What is explicitly not decided yet (so we don’t accidentally enshrine guesses)

This aligns with your capstone workflow approach: a stable north star + clear boundaries.  ￼

2) Concrete examples (MOST IMPORTANT)

Give me:
	•	1 real lore sheet input (or a redacted one)
	•	The exact lorectl output for it (JSON dump + any sidecar files)
	•	The NPC Router “golden” NPC markdown you consider correct (1–3 files)

Examples beat speculation every time.

3) Mapping Rules v0.1 (table is fine)

A simple mapping table like:

## Mapping Rules v0.1

| lorectl concept | npc-router target | rule | notes |
|---|---|---|---|
| entity.canonical_name | npc.name | direct | Use canonical display name. |
| entity.type | npc.tags | map | Map lore entity type → one or more router tags. |
| claim (fact) | npc.knowledge | summarized | Convert claims into short player-safe knowledge bullets/sentences. |
| evidence (source spans/refs) | npc.provenance | attach | Store references so the router can cite/trace claims back to source. |

4) Decisions that affect architecture

Even if you’re unsure, I want your current intent for these:
	•	Sync direction: graph → NPC Router only, or bidirectional? 
	•	Update mode: overwrite, merge, or append-only with versions? 
	•	Identity: what is the stable key? (entity_id, slug, canonical name?) Help me assign this
	•	Provenance policy: do we embed citations in NPC md, or keep them as separate metadata? 
	•	“Player-safe” vs “GM-only” partitioning (this matters a lot)

⸻

The “nice to have” pack (turns plan into implementation)

5) A quick “Current State” diagram

One picture is enough:
	•	lorectl pipeline outputs
	•	where the graph lives (file? sqlite? neo4j? json library service?)
	•	where NPC Router reads from (filesystem? library server?)
	•	where the glue service sits

6) Repo pointers

Just links/paths are fine:
	•	lorectl output structs + schema definition
	•	npc router loader/parser code
	•	any prior “library server” stubs you mentioned

7) ADRs / prior proposals (only if they exist)

If you have a “current proposal” doc, include it — but you do not need to shovel all prior phase docs at me unless you want historical traceability.

⸻

What I can reconstruct vs what I cannot

I can reconstruct / infer safely from project context:
	•	Your general philosophy: meaning-first extraction, determinism anchored in Go, avoid LLM as compiler, etc.
	•	The “diegetic NPC / oracle” constraints and tone-gating approach you’ve been developing (Orb Wizard / Arkanthys style constraints are relevant as a pattern).  ￼  ￼
	•	The campaign’s “don’t overdefine secrets; partition player vs GM” posture.  ￼

I cannot safely reconstruct without documents/examples:
	•	The exact lorectl output schema you’re now producing
	•	The exact npc router expected input format (fields, folder rules, optional sections)
	•	Your desired merge/conflict semantics (this is where projects silently implode)

So: you don’t need everything, but you do need a canon snapshot + real samples.

⸻

If you only give me 3 things, make them these
	1.	One lore sheet + its lorectl output
	2.	One “golden” NPC Router NPC file
	3.	A 1-page Integration Truth snapshot

With that, I can turn around:
	•	a proposed contract (schemas + mapping)
	•	a glue-service shape (CLI vs daemon, batch vs watch, etc.)
	•	edge cases + test plan
	•	“canon-preserving” rules (no accidental lore invention / leakage)

If you want, paste the current lorectl output JSON for one entity-rich lore sheet and one NPC markdown, and I’ll start drafting the mapping contract immediately—like, today energy.