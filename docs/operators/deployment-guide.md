# Complete Deployment Guide: Lore Processing to NPC Router

This guide walks through deploying the complete knowledge-aware NPC system from scratch.

## Architecture Overview

```
┌─────────────────────────────────────────────────────────────────────────────┐
│                           OFFLINE PROCESSING                                │
│                                                                             │
│   Markdown Lore    ──►   lorectl run extraction   ──►   Knowledge Graph            │
│   Documents                                      (workspace/graph.json)     │
│                                                         │                   │
│                                                         ▼                   │
│                          lorectl export loreengine                          │
│                                                         │                   │
│                                                         ▼                   │
│                                                  Entity YAML Files          │
│                                                  (data/entities/*.yaml)     │
└─────────────────────────────────────────────────────────────────────────────┘
                                                          │
                                                          │ deploy
                                                          ▼
┌─────────────────────────────────────────────────────────────────────────────┐
│                            RUNTIME SERVICE                                  │
│                                                                             │
│   NPC Personas     ──►   asterine-router   ◄──   Entity YAML Files          │
│   (data/npcs/)                │                  (data/entities/)           │
│                               │                                             │
│                               ▼                                             │
│                          Knowledge-Aware                                    │
│                          NPC Responses                                      │
│                               │                                             │
│                               ▼                                             │
│   Game Client      ◄──────────┘                                             │
│                                                                             │
└─────────────────────────────────────────────────────────────────────────────┘
```

## Prerequisites

### Required Software

| Component | Version | Purpose |
|-----------|---------|---------|
| Go | 1.21+ | Build toolchain |
| Ollama | Latest | LLM inference |
| (Optional) Kokoro | Latest | Text-to-speech |

### Required Models

```bash
# Pull LLM models
ollama pull llama3:8b          # Router conversations
ollama pull mistral-small      # Claim extraction
ollama pull qwen2.5-7b-instruct # Entity resolution

# Pull embedding model
ollama pull nomic-embed-text   # Semantic similarity
```

## Step 1: Project Setup

### Clone and Build

```bash
git clone <repository>
cd npc_service

# Build both binaries
go build -o lorectl ./cmd/lorectl
go build -o asterine-router ./cmd/asterine-router
```

### Create Directory Structure

```bash
mkdir -p data/npcs
mkdir -p data/entities
mkdir -p docs/lore
mkdir -p workspace
mkdir -p audio
```

## Step 2: Create Lore Documents

Write your world lore as markdown files in `docs/lore/`:

### Example: `docs/lore/ornata-history.md`

```markdown
# The History of Ornata

## The Founding Era

The Kingdom of Ornata was founded in the Year of Silver Moons by King Aldric I.
He united the warring mountain clans through diplomacy rather than conquest.
The original capital was established at Thornhaven, chosen for its
defensible position in the valley.

## The Beshat Alliance

The Beshat, a faction of master ironworkers, joined the kingdom in its
second decade. They brought their legendary forging techniques from the
northern mountains. The alliance was sealed when King Aldric married
Seraphina of the Beshat, a union that produced three heirs.

The Beshat forges produced weapons of exceptional quality, giving Ornata
military superiority over neighboring realms. Their steel was said to
hold enchantments better than any other metal.

## The Trade Wars

In the third century, Ornata's prosperity attracted rivals. The Merchant
Guilds of the coastal cities attempted to monopolize trade routes, leading
to a series of conflicts known as the Trade Wars. These lasted forty years
and ended with the Treaty of Silver Harbors.
```

## Step 3: Process Lore with lorectl

### Configure lorectl

Create `lorectl.yaml`:

```yaml
llm:
  base_url: "http://localhost:11434"
  model: "llama3"
  timeout: "60s"
  temperature: 0.0

phases:
  phase1:
    model: "mistral-small"
  phase2:
    model: "qwen2.5-7b-instruct"

chunking:
  max_tokens: 3500

workspace:
  path: "./workspace"

cache:
  llm_enabled: true
  embedding_enabled: true

embedding:
  provider: "ollama"
  model_id: "nomic-embed-text"
  dimensions: 768

graph:
  deduplication_enabled: true
  recompute_ids: true
```

### Run Processing

```bash
# Build complete knowledge graph (phases 0-5)
./lorectl build docs/lore/ornata-history.md
```

For multiple documents:

```bash
for f in docs/lore/*.md; do
  echo "Processing $f..."
  ./lorectl build "$f" --force
done
```

### Verify Output

```bash
# Check the knowledge graph
cat workspace/graph.json | jq '.build_stats'
# {
#   "total_claims": 42,
#   "total_entities": 15,
#   "total_relations": 8
# }
```

## Step 4: Export to Entity Files

```bash
./lorectl export loreengine \
  --workspace ./workspace \
  --output ./data/entities \
  --world "Ornata"
```

### Verify Export

```bash
# List exported entities
ls data/entities/
# _index.yaml
# the-beshat.yaml
# ornata-kingdom.yaml
# ...

# Check entity count
cat data/entities/_index.yaml | grep "total_entities"
# total_entities: 15
```

## Step 5: Create NPC Personas

Create persona files in `data/npcs/`:

### Example: `data/npcs/merchant.md`

```markdown
---
id: merchant
name: Elara the Merchant
voice: female_warm
knowledge:
  default_level: insider
  rules:
    - match_domain: commerce
      level: secret
    - match_domain: politics
      level: rumors
---

You are Elara, a seasoned merchant who has traveled the roads of Ornata
for thirty years. You've seen the kingdom change and know its trade routes
better than anyone.

## Personality
- Friendly but shrewd in business dealings
- Loves to share stories of your travels
- Cautious about discussing politics openly

## Background
- Born in the coastal city of Velmar
- Built your fortune trading Beshat steel
- Lost your first husband to the Trade Wars

## Speech Style
- Uses merchant idioms: "That's worth its weight in silver"
- Occasionally references old trade routes by name
- Becomes animated when discussing quality goods
```

### Example: `data/npcs/guard.md`

```markdown
---
id: guard
name: Captain Vance
voice: male_gruff
knowledge:
  default_level: public
  entities:
    - entity_id: ornata-kingdom
      level: insider
---

You are Captain Vance of the Thornhaven city watch. You've served for
twenty years and take your duty seriously.

## Personality
- Stern but fair
- Protective of citizens
- Suspicious of outsiders

## Background
- Rose through the ranks from common soldier
- Veteran of border skirmishes
- Respects the old ways

## Speech Style
- Formal, uses military terminology
- Direct and to the point
- Softens only around children
```

## Step 6: Configure the Router

Create/update `router.yaml`:

```yaml
server:
  port: 8080
  read_timeout_ms: 5000
  write_timeout_ms: 10000

llm:
  ollama_endpoint: "http://localhost:11434"
  queue_size: 10
  timeout_ms: 30000

tts:
  enabled: false  # Set true if you have Kokoro running

context:
  idle_timeout_s: 300
  cleanup_interval_s: 60
  max_sessions: 512
  raw_turns: 4
  max_context_tokens: 2048
  summary_target_tokens: 256

executor:
  fallback_policy: "selective"

# Enable knowledge injection!
knowledge:
  enabled: true
  entities_dir: "data/entities"
  fact_token_budget: 300
  default_knowledge_level: "public"

routing:
  default_model: "llama3:8b"
  models:
    - id: "llama3:8b"
      enabled: true
      endpoint: "http://localhost:11434"
      timeout_ms: 30000
      max_persona_tokens: 2048
      max_context_tokens: 1024
```

## Step 7: Start the Router

```bash
./asterine-router
```

Expected startup output:

```
Starting Asterine Router...
Loaded 2 NPC personas:
  - Elara the Merchant (merchant)
  - Captain Vance (guard)
Context sweeper started (idle: 5m0s, interval: 1m0s, max: 512)
Router initialized (default model: llama3:8b)
Ollama client initialized (endpoint: http://localhost:11434, model: llama3:8b)
LLM queue started (size: 10)
Context shaper initialized (raw_turns: 4, max_tokens: 2048, summary_target: 256)
Knowledge middleware initialized (entities: 15, facts: 42, budget: 300, default_tier: public)
Executor initialized (fallback policy: selective)
Listening on :8080
NPC Message endpoint: http://localhost:8080/npc/message
```

## Step 8: Test the System

### Simple Test

```bash
curl -X POST http://localhost:8080/npc/message \
  -H "Content-Type: application/json" \
  -d '{
    "session_id": "test-1",
    "npc_id": "merchant",
    "message": "Tell me about the Beshat"
  }'
```

Expected behavior:
1. Router extracts "Beshat" mention
2. Loads Beshat entity facts (filtered by merchant's `insider` level)
3. Injects facts into prompt
4. LLM generates response using injected knowledge

### Verify Knowledge Injection

Check logs for:
```
[Knowledge] selected 3 facts using 45 tokens (budget: 300)
```

### Test Different NPCs

```bash
# Guard has only public access - should know less
curl -X POST http://localhost:8080/npc/message \
  -H "Content-Type: application/json" \
  -d '{
    "session_id": "test-2",
    "npc_id": "guard",
    "message": "What do you know about the Beshat?"
  }'
```

## Step 9: Iterate on Lore

### Add More Documents

```bash
# Write new lore
vim docs/lore/beshat-traditions.md

# Build knowledge graph
./lorectl build docs/lore/beshat-traditions.md

# Re-export entities
./lorectl export loreengine \
  --workspace ./workspace \
  --output ./data/entities \
  --world "Ornata"

# Restart router to reload entities
# (hot-reload coming in future version)
```

### Adjust Knowledge Tiers

Edit entity files to add tier information:

```yaml
# data/entities/the-beshat.yaml
canonical_facts:
  - id: the-beshat-001
    text: The Beshat are master ironworkers
    tier: public          # Everyone knows this
  - id: the-beshat-002
    text: Their steel holds enchantments
    tier: rumors          # Hearsay
  - id: the-beshat-003
    text: The forging ritual requires blood sacrifice
    tier: secret          # Only insiders know
```

## Operational Checklist

### Pre-Deployment

- [ ] All lore documents processed without errors
- [ ] Entity export validation passed
- [ ] NPC personas have valid frontmatter
- [ ] Knowledge tiers assigned appropriately
- [ ] Router config reviewed

### Deployment

- [ ] Ollama running with required models
- [ ] Router starts without errors
- [ ] Knowledge middleware reports entity count
- [ ] Health endpoint returns OK

### Post-Deployment Verification

- [ ] Test each NPC responds
- [ ] Verify knowledge injection in logs
- [ ] Confirm tier filtering works
- [ ] Test session continuity

## Maintenance

### Adding New Lore

1. Write markdown document
2. Run `lorectl build <file>` (full pipeline phases 0-5)
3. Run `lorectl export loreengine`
4. Restart router (or wait for hot-reload)

### Updating NPC Knowledge Access

1. Edit persona frontmatter
2. Restart router

### Monitoring

```bash
# Check active sessions
curl http://localhost:8080/health

# Watch logs for issues
./asterine-router 2>&1 | grep -E "(ERROR|WARNING|Knowledge)"
```

### Backup

Critical files to backup:
- `workspace/graph.json` - The knowledge graph
- `data/entities/` - Exported entities
- `data/npcs/` - NPC personas
- `router.yaml` - Router configuration
- `lorectl.yaml` - Processing configuration

## Troubleshooting Quick Reference

| Symptom | Check | Fix |
|---------|-------|-----|
| "No personas loaded" | `data/npcs/*.md` exists | Create persona files |
| "Knowledge store load failed" | `data/entities/` path | Run export, check path |
| NPC doesn't know facts | Knowledge tier levels | Raise NPC's `default_level` |
| Slow responses | Ollama GPU usage | Reduce model size or queue_size |
| Session memory growth | `max_sessions` setting | Lower limit, reduce timeout |
| "Context too large" | Token budgets | Reduce `max_context_tokens` |
