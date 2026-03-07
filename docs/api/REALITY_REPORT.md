# Asterine Router + LoreCtl Reality Report

> **Generated:** 2026-02-06
> **Source:** Direct code inspection - no speculation

---

## 1. NPC STORAGE FORMAT

### 1.1 NPC File Locations

**Production NPCs:** `/data/npcs/`
| File | ID |
|------|-----|
| `arkan.md` | arkan |
| `arkanthys.md` | arkanthys |
| `elara.md` | elara |
| `lorekeeper.md` | lorekeeper |

**Test NPCs:** `/testdata/npcs/`
| File | Purpose |
|------|---------|
| `valid.md` | Valid NPC with custom field |
| `no_id.md` | Missing required `id` field |
| `no_frontmatter.md` | No frontmatter delimiters |
| `invalid_frontmatter.md` | Malformed YAML |

---

### 1.2 Frontmatter Schema (Actual)

**Format:** YAML between `---` delimiters

| Field | Type | Required | Appears In |
|-------|------|----------|------------|
| `id` | string | **YES** | All 4 production NPCs |
| `name` | string | No | All 4 production NPCs |
| `voice` | string | No | All 4 production NPCs |
| `knowledge` | object | No | Only `lorekeeper.md` |
| `knowledge.default_level` | string | No | Only `lorekeeper.md` |
| (custom fields) | any | No | `valid.md` test file only |

**Raw Frontmatter Examples:**

```yaml
# arkan.md
---
id: arkan
name: Arkan the Innkeeper
voice: male_1
---
```

```yaml
# lorekeeper.md (only NPC with knowledge config)
---
id: lorekeeper
name: The Lorekeeper
voice: female_1
knowledge:
  default_level: public
---
```

**Inconsistencies Found:**
- Only 1 of 4 production NPCs has `knowledge` config
- No NPC uses `knowledge.entities`, `knowledge.rules`, `knowledge.taboos`, or `knowledge.emotional_coloring` (all v0.2+ features)
- Voice values are inconsistent: `male_1`, `female_1` (no validation)

---

### 1.3 Persona Body

**Structure:** Freeform markdown text after frontmatter

**Patterns observed:**
- Plain prose instructions (arkan, elara)
- Structured sections with headers (arkanthys uses `#`, `##`, `-` lists)
- Special placeholder `<<KNOWLEDGE>>` referenced in lorekeeper body

**Body lengths:**
| NPC | Approximate Lines |
|-----|-------------------|
| arkan | 7 |
| elara | 7 |
| lorekeeper | 8 |
| arkanthys | 95 (embedded lore) |

---

### 1.4 Schema Patterns Summary

**Universal fields (all production NPCs):**
- `id` (string, required)
- `name` (string)
- `voice` (string)

**Rare fields:**
- `knowledge` - 1/4 NPCs
- `knowledge.default_level` - 1/4 NPCs
- `knowledge.entities` - 0/4 NPCs
- `knowledge.rules` - 0/4 NPCs

**Unused/Placeholder fields (defined in code but not in files):**
- `knowledge.taboos`
- `knowledge.emotional_coloring`
- `knowledge.entities[].allowed_facts`
- `knowledge.entities[].forbidden_facts`
- `knowledge.rules[].match_world`
- `knowledge.rules[].match_tags`

---

## 2. NPC ROUTER INTERNAL DATA MODEL

### 2.1 Go Structs

**Persona** (`internal/registry/registry.go`):
```go
type Persona struct {
    ID          string         // Required, validated non-empty
    Name        string         // Optional
    Voice       string         // Optional
    Frontmatter map[string]any // Raw YAML frontmatter
    Body        string         // Markdown content
}
```
*No JSON/YAML tags - not serialized directly*

---

**SessionContext** (`internal/npc/persona.go`):
```go
type SessionContext struct {
    mu sync.RWMutex

    NPCID       string
    LastSeen    time.Time
    RecentTurns []Turn

    // Context shaping (Phase 7)
    SummaryHistory     string
    SummaryTokens      int
    DroppedTurns       int
    LastCompactionTime time.Time
    TotalCompactions   int

    // Knowledge middleware
    SelectedKnowledge []SelectedFact
    KnowledgeTokens   int

    // LCRM
    LastResolvedEntities []string
}
```

---

**Turn** (`internal/npc/persona.go`):
```go
type Turn struct {
    Role   string // "user" | "npc"
    Text   string
    Tokens int
}
```

---

**SelectedFact** (`internal/npc/persona.go`):
```go
type SelectedFact struct {
    EntityName string
    Text       string
    TokenCount int
}
```

---

**NPCKnowledgeConfig** (`internal/knowledge/filter.go`):
```go
type NPCKnowledgeConfig struct {
    DefaultLevel      KnowledgeTier            `yaml:"default_level,omitempty"`
    Entities          []NPCEntityAccess        `yaml:"entities,omitempty"`
    Rules             []NPCKnowledgeRule       `yaml:"rules,omitempty"`
    Taboos            []string                 `yaml:"taboos,omitempty"`            // v0.2+
    EmotionalColoring map[string]string        `yaml:"emotional_coloring,omitempty"` // v0.2+
}
```

---

**NPCEntityAccess** (`internal/knowledge/filter.go`):
```go
type NPCEntityAccess struct {
    EntityID       string        `yaml:"entity_id"`
    Level          KnowledgeTier `yaml:"level"`
    AllowedFacts   []string      `yaml:"allowed_facts,omitempty"`   // v0.2+
    ForbiddenFacts []string      `yaml:"forbidden_facts,omitempty"` // v0.2+
}
```

---

**NPCKnowledgeRule** (`internal/knowledge/filter.go`):
```go
type NPCKnowledgeRule struct {
    MatchCategory string        `yaml:"match_category,omitempty"`
    MatchDomain   string        `yaml:"match_domain,omitempty"`
    MatchWorld    string        `yaml:"match_world,omitempty"`  // v0.2+
    MatchTags     []string      `yaml:"match_tags,omitempty"`   // v0.2+
    Level         KnowledgeTier `yaml:"level"`
}
```

---

### 2.2 Parsing Logic

**Location:** `internal/registry/registry.go:79-116`

```go
func (r *fileRegistry) loadPersonaFile(path string) (Persona, error) {
    data, err := os.ReadFile(path)
    // ...

    // Split on "---" into 3 parts
    parts := bytes.SplitN(data, []byte("---"), 3)
    if len(parts) < 3 {
        return Persona{}, fmt.Errorf("invalid markdown format: missing frontmatter delimiters")
    }

    frontmatterBytes := parts[1]
    body := strings.TrimSpace(string(parts[2]))

    var frontmatter map[string]any
    yaml.Unmarshal(frontmatterBytes, &frontmatter)

    // REQUIRED: id must be non-empty string
    id, ok := frontmatter["id"].(string)
    if !ok || id == "" {
        return Persona{}, fmt.Errorf("missing or invalid 'id' in frontmatter")
    }

    // OPTIONAL: name, voice (type assertion, no validation)
    name, _ := frontmatter["name"].(string)
    voice, _ := frontmatter["voice"].(string)

    return Persona{ID: id, Name: name, Voice: voice, Frontmatter: frontmatter, Body: body}, nil
}
```

**Knowledge Config Extraction:** `internal/registry/knowledge.go:9-30`
```go
func GetKnowledgeConfig(p Persona) *knowledge.NPCKnowledgeConfig {
    kv, ok := p.Frontmatter["knowledge"]
    if !ok {
        return nil  // No knowledge config = use system defaults
    }
    // Marshal to YAML, unmarshal to typed struct
    data, _ := yaml.Marshal(kv)
    var cfg knowledge.NPCKnowledgeConfig
    yaml.Unmarshal(data, &cfg)
    return &cfg
}
```

**Validation Rules:**
- `id`: Required, must be non-empty string
- `name`: Optional, string type assertion (empty string if missing)
- `voice`: Optional, string type assertion (empty string if missing)
- `knowledge`: Optional, parsed separately via `GetKnowledgeConfig()`
- No validation on voice values, knowledge levels, etc.

---

### 2.3 Unused/Legacy Fields

| Field | Defined In | Used In Files | Status |
|-------|------------|---------------|--------|
| `knowledge.taboos` | filter.go | 0 NPCs | v0.2+ placeholder |
| `knowledge.emotional_coloring` | filter.go | 0 NPCs | v0.2+ placeholder |
| `knowledge.entities[].allowed_facts` | filter.go | 0 NPCs | v0.2+ placeholder |
| `knowledge.entities[].forbidden_facts` | filter.go | 0 NPCs | v0.2+ placeholder |
| `knowledge.rules[].match_world` | filter.go | 0 NPCs | v0.2+ placeholder |
| `knowledge.rules[].match_tags` | filter.go | 0 NPCs | v0.2+ placeholder |

---

## 3. KNOWLEDGE SYSTEM (LoreCtl) REALITY REPORT

### 3.1 Entity Model

**Runtime Entity** (`internal/knowledge/types.go`):
```go
type Entity struct {
    ID              string          `yaml:"id"`
    Name            string          `yaml:"name"`
    World           string          `yaml:"world"`
    Domain          string          `yaml:"domain"`
    Category        string          `yaml:"category"`
    Summary         EntitySummary   `yaml:"summary"`
    CanonicalFacts  []Fact          `yaml:"canonical_facts"`
    Relations       EntityRelations `yaml:"relations,omitempty"`
    GraphEntityID   string          `yaml:"_graph_entity_id"`
    SourceDocuments []string        `yaml:"_source_documents,omitempty"`
    Tags            []string        `yaml:"tags,omitempty"`
}
```

**EntitySummary:**
```go
type EntitySummary struct {
    OneLiner  string `yaml:"one_liner"`
    Paragraph string `yaml:"paragraph,omitempty"`
}
```

**Canonical Entity** (`internal/loreengine/entity.go`) - Schema definition:
```go
type Entity struct {
    ID           string                         `yaml:"id"`
    Name         string                         `yaml:"name"`
    World        string                         `yaml:"world"`
    Domain       string                         `yaml:"domain"`
    Category     string                         `yaml:"category"`
    Summary      SummarySection                 `yaml:"summary"`
    Facts        []CanonicalFact                `yaml:"canonical_facts,omitempty"`
    Conflicts    []ConflictingAccount           `yaml:"unreliable_or_conflicting_accounts,omitempty"`
    Timeline     *TimelineSection               `yaml:"timeline,omitempty"`
    Relations    *RelationsSection              `yaml:"relations,omitempty"`
    Perspectives map[string]PerspectiveOverride `yaml:"perspective_overrides,omitempty"`
    Tags         []string                       `yaml:"tags,omitempty"`
    Notes        *NotesSection                  `yaml:"notes,omitempty"`
}
```

**Validation** (`internal/knowledge/loader.go:81-102`):
```go
func ValidateEntity(e *Entity) error {
    if e.ID == "" { return fmt.Errorf("missing id") }
    if e.GraphEntityID == "" { return fmt.Errorf("missing _graph_entity_id") }
    if e.Name == "" { e.Name = e.ID }  // Fallback
    if e.Category == "" { return fmt.Errorf("missing category") }
    if len(e.CanonicalFacts) == 0 { return fmt.Errorf("skipping: no facts") }
    return nil
}
```

**Actual Entity Files:** 142 YAML files in `test/integration/knowledge/data/entities/`

Example (`gold.yaml`):
```yaml
id: gold
name: gold
world: thren
domain: artifacts
category: item
summary:
    one_liner: it's a maritime-civic league held together by gold...
    paragraph: ...
canonical_facts:
    - id: gold-001
      text: it's a maritime-civic league held together by gold...
      _tier: public
      _graph_claim_id: 0b27bd482911c024
relations:
    related:
        - type: does not hold
          id: elevated-status-in-their-culture
          relation: does not hold
          _graph_entity_id: 789e6287297355b2
_graph_entity_id: 24d7f03d8dc3c366
tags:
    - auto-generated
```

---

### 3.2 Claim/Fact Model

**Fact** (`internal/knowledge/types.go`):
```go
type Fact struct {
    ID           string `yaml:"id"`
    Text         string `yaml:"text"`
    Tier         string `yaml:"_tier,omitempty"`
    GraphClaimID string `yaml:"_graph_claim_id"`

    // Runtime fields (not persisted)
    EntityID   string `yaml:"-"`
    TokenCount int    `yaml:"-"`
}
```

**Claim** (`internal/lorectl/models/models.go`) - LoreCtl extraction:
```go
type Claim struct {
    ClaimID          string `json:"claim_id"`
    ChunkID          string `json:"chunk_id"`
    ClaimText        string `json:"claim_text"`
    Evidence         string `json:"evidence"`
    OffsetStartBytes int    `json:"offset_start_bytes"`
    OffsetEndBytes   int    `json:"offset_end_bytes"`
    FullSentence     string `json:"full_sentence"`
    NounNameHint     string `json:"noun_name_hint"`

    // Phase 10.2
    ContextWindow string `json:"context_window,omitempty"`

    // v2.2: Canonical text
    CanonicalClaimText   string `json:"canonical_claim_text,omitempty"`
    CanonicalEvidence    string `json:"canonical_evidence,omitempty"`
    NormalizerVersion    string `json:"normalizer_version,omitempty"`
    CanonicalizerVersion string `json:"canonicalizer_version,omitempty"`

    // v2.2: Quality tracking
    ParseQuality string  `json:"parse_quality,omitempty"` // clean, partial, dirty
    MatchStatus  string  `json:"match_status,omitempty"`  // matched, ambiguous, not_found
    MatchScore   float64 `json:"match_score,omitempty"`

    // v2.2: Embedding
    Embedding            []float32 `json:"embedding,omitempty"`
    EmbeddingFingerprint string    `json:"embedding_fingerprint,omitempty"`

    // v2.2: Provenance
    Provenance *provenance.Record `json:"provenance,omitempty"`
}
```

**Confidence Model:** Not explicitly modeled. Claims have:
- `ParseQuality`: `clean`, `partial`, `dirty`
- `MatchStatus`: `matched`, `ambiguous`, `not_found`
- `MatchScore`: float64 (0.0-1.0)

**Provenance** (`internal/lorectl/provenance/provenance.go`):
```go
type Record struct {
    SourceDocumentID string `json:"source_document_id"`
    ChunkID          string `json:"chunk_id"`
    ExtractedAt      string `json:"extracted_at"` // ISO 8601
    ModelID          string `json:"model_id"`
    Phase            string `json:"phase"` // e.g., "phase1", "phase2"
}
```

---

### 3.3 Relation Model

**Relation** (`internal/lorectl/models/models.go`):
```go
type Relation struct {
    RelationID       string `json:"relation_id"`
    ChunkID          string `json:"chunk_id"`
    ClaimID          string `json:"claim_id"`
    Subject          string `json:"subject"`
    Verb             string `json:"relation"`
    Object           string `json:"object"`
    Evidence         string `json:"evidence"`
    OffsetStartBytes int    `json:"offset_start_bytes"`
    OffsetEndBytes   int    `json:"offset_end_bytes"`
    ContextWindow    string `json:"context_window,omitempty"`
    Provenance       *provenance.Record `json:"provenance,omitempty"`
}
```

**EntityRelations** (`internal/knowledge/types.go`):
```go
type EntityRelations struct {
    Related []RelatedEntity `yaml:"related,omitempty"`
}

type RelatedEntity struct {
    Type          string `yaml:"type"`
    ID            string `yaml:"id"`
    Relation      string `yaml:"relation"`
    GraphEntityID string `yaml:"_graph_entity_id,omitempty"`
}
```

**Graph Relations** (`internal/lorectl/graph/types.go`):
```go
type RelationEdge struct {
    models.Relation
    SourceClaimID string `json:"source_claim_id"`
    TargetClaimID string `json:"target_claim_id"`
    Direction     string `json:"direction"` // "->", "<-", "undirected"
}
```

**Storage:** Relations stored in:
- Per-entity YAML files under `relations.related[]`
- Graph JSON with `RelationEdge` containing source/target claim IDs

---

### 3.4 Knowledge Levels & Permissions

**KnowledgeTier** (`internal/knowledge/types.go`):
```go
type KnowledgeTier string

const (
    TierPublic    KnowledgeTier = "public"    // Level 0
    TierRumors    KnowledgeTier = "rumors"    // Level 1
    TierInsider   KnowledgeTier = "insider"   // Level 2
    TierSecret    KnowledgeTier = "secret"    // Level 3
    TierForbidden KnowledgeTier = "forbidden" // Level 4
)
```

**Hierarchy:** `TierLevel()` returns 0-4, higher = more restricted

**Access Logic:**
```go
func CanAccess(accessorTier, factTier KnowledgeTier) bool {
    return TierLevel(accessorTier) >= TierLevel(factTier)
}
```

**KnowledgeLevel** (loreengine perspectives) (`internal/loreengine/entity.go`):
```go
type KnowledgeLevel string

const (
    KnowledgeNone    KnowledgeLevel = "none"
    KnowledgePartial KnowledgeLevel = "partial"
    KnowledgeFull    KnowledgeLevel = "full"
)
```

**PerspectiveOverride** (`internal/loreengine/entity.go`):
```go
type PerspectiveOverride struct {
    KnowledgeLevel    KnowledgeLevel `yaml:"knowledge_level"`
    EmotionalColoring string         `yaml:"emotional_coloring,omitempty"`
    Taboos            []string       `yaml:"taboos,omitempty"`
    AllowedTruths     []string       `yaml:"allowed_truths,omitempty"`
    ForbiddenTruths   []string       `yaml:"forbidden_truths,omitempty"`
    MemoryFragments   []string       `yaml:"memory_fragments,omitempty"`
}
```

**Reality:** In actual entity files, all facts have `_tier: public`. No secrets, no perspectives.

---

## 4. ENDPOINT INVENTORY

### 4.1 HTTP Endpoints

| Method | Path | Handler | Request | Response |
|--------|------|---------|---------|----------|
| POST | `/npc/message` | `NPCMessageHandler` | `{session_id, npc_id, text}` | `{text, audio}` |
| POST | `/v1/interact` | `HTTPHandler` | `{npc, session_id, message}` | `{npc, session_id, text, audio_url?}` |
| POST | `/tts/text` | `HTTPTTSHandler` | `{text, stream?}` | Binary WAV |
| GET | `/audio/{file}` | `http.FileServer` | - | Static file |
| GET | `/health` | Anonymous | - | `OK - N sessions active` |

**Request/Response Schemas:**

```go
// POST /npc/message
type npcMessageRequest struct {
    SessionID string `json:"session_id"` // required
    NPCID     string `json:"npc_id"`     // required
    Text      string `json:"text"`       // required
}

type npcMessageResponse struct {
    Text  string `json:"text"`
    Audio []byte `json:"audio"` // null or WAV bytes
}
```

```go
// POST /v1/interact
type httpRequest struct {
    NPC       string `json:"npc"`        // required
    SessionID string `json:"session_id"` // required
    Message   string `json:"message"`    // required
}

type httpResponse struct {
    NPC       string  `json:"npc"`
    SessionID string  `json:"session_id"`
    Text      string  `json:"text"`
    AudioURL  *string `json:"audio_url,omitempty"`
}
```

```go
// POST /tts/text
type httpTTSRequest struct {
    Text   string `json:"text"`   // required, max 5000 chars
    Stream bool   `json:"stream"` // ignored
}
// Response: binary audio/wav
```

---

### 4.2 WebSocket Endpoints

| Path | Handler | Purpose |
|------|---------|---------|
| `/ws/v1` | `WSHandler` | Primary streaming NPC interaction |
| `/tts/stream` | `WSTTSHandler` | Streaming TTS |

**`/ws/v1` Message Types:**

Inbound:
```go
type interactRequest struct {
    Type        string `json:"type"`         // must be "interact.request"
    NPC         string `json:"npc"`          // required
    SessionID   string `json:"session_id"`   // required
    Message     string `json:"message"`      // required
    StreamAudio bool   `json:"stream_audio"` // optional
}
```

Outbound:
```go
// Text delta
{"type": "interact.text", "delta": "..."}

// Completion
{"type": "interact.done"}

// Error
{"type": "error", "code": "...", "message": "..."}
```

Binary frames: Raw audio chunks (if `stream_audio: true`)

**`/tts/stream` Message Types:**

Inbound:
```json
{"text": "..."}
```

Outbound:
- Binary frames: Audio chunks
- JSON: `{"done": true}` or `{"error": "..."}`

---

### 4.3 LoreCtl Endpoints

**LoreCtl is a CLI tool, not an HTTP service.** No HTTP endpoints.

**CLI Commands** (`cmd/lorectl/main.go`):

| Command | Purpose |
|---------|---------|
| `lorectl chunk` | Chunk documents |
| `lorectl run` | Run extraction pipeline |
| `lorectl run extraction` | Run claim extraction |
| `lorectl run phase` | Run specific phase |
| `lorectl resume` | Resume interrupted run |
| `lorectl export loreengine` | Export to loreengine format |
| `lorectl build` | Build graph from workspace |

---

## 5. FILE STRUCTURE

### 5.1 NPC Storage

```
data/
├── npcs/
│   ├── arkan.md
│   ├── arkanthys.md
│   ├── elara.md
│   └── lorekeeper.md
└── vectorstore.jsonl

testdata/
└── npcs/
    ├── valid.md
    ├── no_id.md
    ├── no_frontmatter.md
    └── invalid_frontmatter.md
```

### 5.2 LoreCtl Data

```
test/integration/knowledge/data/
└── entities/
    ├── beshat.yaml (17KB, 66 facts)
    ├── gold.yaml
    ├── knowledge.yaml
    ├── orinth.yaml
    └── ... (142 YAML files total)
```

### 5.3 LoreCtl Package Structure

```
internal/lorectl/
├── cache/           # LLM response caching
├── candidates/      # Entity candidate generation
├── chunk/           # Document chunking
├── config/          # Configuration loading
├── context/         # Context window management
├── embedding/       # Embedding providers (ollama, openai)
├── exitcodes/       # Exit code constants
├── export/
│   └── loreengine/  # Export format + embindex
├── graph/           # Graph assembly, conflicts, dedup
├── llm/             # LLM client
├── metadata/        # Metadata extraction
├── models/          # Core data models (Claim, Relation, etc.)
├── normalize/       # Text normalization
├── paths/           # Path resolution
├── phase0/          # Chunk eligibility
├── phase1/          # Claim extraction
├── phase2/          # Relation extraction
├── phase3/          # Classification
├── phase4/          # Entity clustering
├── phase5/          # Relation linking
├── provenance/      # Provenance tracking
├── resume/          # Pipeline resumption
├── retry/           # Retry logic
├── ryr/             # Relation Yield Ratio
├── salvage/         # Failed parse recovery
├── validation/      # (empty)
└── workspace/       # Workspace management
```

### 5.4 Knowledge Package Structure

```
internal/knowledge/
├── types.go           # Entity, Fact, KnowledgeTier
├── store.go           # In-memory entity store
├── loader.go          # YAML entity loading
├── mention.go         # Entity mention extraction
├── filter.go          # NPC access control
├── selector.go        # Fact selection & budgeting
├── semantic.go        # Semantic search ranking
├── embedding_index.go # Embedding index loading
├── middleware.go      # Knowledge middleware
└── lcrm_test.go       # LCRM tests
```

---

## 6. DIFF REPORT: vNext Proposal vs Reality

### 6.1 Mismatches in NPC Model

| vNext Proposal | Reality |
|----------------|---------|
| `created_at`, `updated_at` timestamps | **Not in code or files** |
| `has_knowledge_config` computed field | **Not in code** |
| File path in response | **Not exposed** |
| Stats (total_sessions, total_messages, avg_response_tokens) | **Not tracked** |

### 6.2 Missing Knowledge Features

| vNext Proposal | Reality |
|----------------|---------|
| `knowledge.taboos` | Defined but unused (0/4 NPCs) |
| `knowledge.emotional_coloring` | Defined but unused |
| `knowledge.entities[].allowed_facts` | Defined but unused |
| `knowledge.entities[].forbidden_facts` | Defined but unused |
| `knowledge.rules[].match_world` | Defined but unused |
| `knowledge.rules[].match_tags` | Defined but unused |
| Tiered facts (rumors, insider, secret, forbidden) | **All facts are `public`** |
| Perspective overrides per NPC | Defined in loreengine, not in entity files |

### 6.3 Incorrect Assumptions

| vNext Proposal | Reality |
|----------------|---------|
| "Entity with perspectives map" | Entity files have no perspectives |
| "Facts with varied tiers" | All facts are `_tier: public` |
| "NPC sessions endpoint" | Sessions are ephemeral, no persistence |
| "Knowledge search endpoint" | No HTTP endpoint, only internal `Selector` |

### 6.4 Missing from vNext

| Exists in Code | Missing from Proposal |
|----------------|----------------------|
| `vectorstore.jsonl` - conversation shard storage | Not mentioned |
| LCRM (LastResolvedEntities) | Not exposed via API |
| Context shaping (SummaryHistory, DroppedTurns) | Not exposed |
| LoreCtl CLI commands | Not documented as management interface |
| Graph structure (Claims, Relations, Conflicts) | Conflated with Entity model |

### 6.5 Structural Gaps

**Two distinct knowledge models:**
1. **LoreCtl models** (`internal/lorectl/models/`) - Extraction pipeline
   - `Claim`, `Relation`, `Chunk` with provenance
   - Graph assembly with `ClaimNode`, `RelationEdge`, `ConflictGroup`

2. **Runtime knowledge models** (`internal/knowledge/`) - Query time
   - `Entity`, `Fact`, `SelectedFact`
   - Simplified for prompt injection

**vNext proposal conflates these.** The CRUD API should clarify:
- Are we managing raw claims/relations (lorectl workspace)?
- Or exported entities (knowledge store)?

### 6.6 Reality Summary

| Feature | Status |
|---------|--------|
| NPC CRUD | **Not implemented** - registry is read-only at startup |
| Session introspection | **Not implemented** - in-memory only |
| Knowledge entity CRUD | **Not implemented** - lorectl CLI only |
| Fact tier filtering | **Implemented** but all facts are public |
| Perspective overrides | **Schema exists**, no data uses it |
| File timestamps | **Not tracked** |
| Stats/metrics | **Not implemented** |

---

## Appendix: Key Files Reference

| Purpose | Path |
|---------|------|
| NPC Registry | `internal/registry/registry.go` |
| Knowledge Config | `internal/registry/knowledge.go` |
| Session Context | `internal/npc/persona.go` |
| Knowledge Types | `internal/knowledge/types.go` |
| Knowledge Filter | `internal/knowledge/filter.go` |
| LoreEngine Entity Schema | `internal/loreengine/entity.go` |
| LoreCtl Models | `internal/lorectl/models/models.go` |
| Graph Types | `internal/lorectl/graph/types.go` |
| HTTP Handlers | `internal/transport/http.go`, `npc_message.go` |
| WebSocket Handler | `internal/transport/ws.go` |
| Main Entry | `cmd/asterine-router/main.go` |
| LoreCtl CLI | `cmd/lorectl/main.go` |
