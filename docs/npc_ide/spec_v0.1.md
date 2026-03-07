# Asterine Graph Explorer — v0.1 Design Specification (SvelteKit Edition)

*(Implementation-ready; optimized for SvelteKit, Cytoscape, Devbox, and your homelab ecosystem)*

---

## 0. Purpose & High-Level Intent

The Graph Explorer is a **unified visualization + editing interface** for:

* NPC personas (Asterine Router)
* Knowledge entities, claims, and **semantic nodes sourced from LoreEngine** 
* Semantic graph relations
* Live persona & knowledge editing

It should feel like navigating a living web of Thren’s lore — part Obsidian graph view, part knowledge IDE.

UI must be clean, reactive, and extremely fast.

---

## 0.5 Development Environment (Required)

### **Repository Structure (Mandatory for v0.1)**

The Asterine IDE must live *inside the same repository* as the Router and LoreEngine, but in a **cleanly isolated directory** to preserve backend purity.

### **High‑Level Repo Layout (v0.1)**

```
.
├── cmd/
│   ├── asterine-router/        # Go router executable
│   └── lorectl/                # LoreCtl CLI
│
├── internal/                   # All Go backend logic
│   ├── router/
│   ├── loreengine/
│   ├── registry/
│   ├── knowledge/
│   └── ...
│
├── ui/                         # ← NEW: all frontend/UI code lives here
│   └── asterine-ide/           # SvelteKit IDE project root
│       ├── devbox.json         # isolated JS toolchain
│       ├── package.json
│       ├── justfile            # UI-specific tasks
│       ├── src/
│       ├── static/
│       └── tests/
│
├── docs/                       # Specifications, schemas, diagrams
│   ├── npc_schema_v1.md
│   ├── knowledge-architecture.md
│   └── ide_spec.md             # ← NEW: this document
│
└── ...
```

### **Repository Principles**

* **Frontend isolation:** No Node/Bun/npm dependencies live outside `ui/asterine-ide/`.
* **Backend purity:** Go services remain unaffected by UI tooling.
* **Shared context:** The IDE reads NPC Schema, KAC rules, and API contracts from `/docs` and `/internal`.
* **No cross‑repo fragmentation:** All components ship from one repository.
* **Independent tooling:** The IDE has its own Devbox, its own Justfile, and does not modify backend build steps.

### **Devbox Separation**

* **Root devbox** → Go toolchain, router, loreengine
* **UI devbox** → nodejs, bun, npm (frontend only)

### **Integration Boundaries **

The IDE communicates **exclusively** with the **Asterine Router**, which is the *only* active backend service.

✔ **NPC Router CRUD API** (`/api/v2/npcs/...`)

✔ **NPC Router WebSocket** (`/ws/v1`)

✔ **Router-provided knowledge surfaces** (anything derived from LoreEngine *after* Router processing)

LoreCtl → produces artifacts → Router consumes them → IDE consumes Router output.

No backend mutation beyond CRUD.
No direct filesystem access.
No schema inference — the UI must consume schema as-is.

No backend mutation beyond CRUD.
No schema inference — the UI must consume schema as‑is.

---

## 1. Technical Stack

### **Devbox as the Environment Manager (Mandatory)**

This project **must** be developed and run inside a **Devbox-managed environment** for reproducibility and controlled dependencies.

Claude must produce a `devbox.json` containing:

```
nodejs
npm
bun
```

(Optional stubs only: `bun` for test acceleration.)

### **Devbox Shell Hooks**

Hooks should automate:

* `npm install`
* `npm run dev`
* `npm run build`
* running tests

### **Strict Constraint**

As of v0.1, **only two backends exist**:

* **NPC Router API** (personas, knowledge access, CRUD)
* **LoreEngine Graph API** (read‑only semantic graph served by the Router package)

There is **no combined or fused view** yet. All stitching and unified-graph construction must be performed **client-side in memory**.

Claude must:

* build a mock API layer
* write strongly-typed API clients
* avoid assuming any backend beyond Router + LoreEngine

---

## 1. Technical Stack

### **1.1 Framework**

* **SvelteKit** (SSR or static build)
* **TypeScript**
* **TailwindCSS**
* **Cytoscape.js** for graph rendering (or d3-force if justified)
* Svelte stores for state management and caching

### **1.2 Architecture Goals**

* Responsive split-view layout
* Fast graph rendering with thousands of nodes
* API abstraction layer
* Modular component structure

---

## 2. Application Layout

### **2.1 Main Layout (Three-Pane IDE View)**

#### **Left Pane (30%) — NPC Management**

* Searchable / filterable NPC list
* NPC metadata summary
* Editable persona text
* Knowledge level toggles
* Buttons:

  * Save Persona
  * Re-index NPC
  * **Create New NPC** (new)
  * **Clone NPC** (new)

#### **Center Pane (40%) — Graph Explorer**

* Cytoscape graph canvas
* Zoom / pan
* Node click reveals metadata sidecard
* Filter controls:

  * Node type toggles
  * Domain/topic filters (Trowen, Ornata, Beshat, etc.)
  * Confidence slider
  * Depth slider (1–4 hops)
* Graph reset / recenter
* **Highlight active knowledge** (new)
* **Live update for knowledge referenced during interaction** (new)

#### **Right Pane (30%) — Live NPC Interaction Sandbox**

* WebSocket-based chat panel (connects to `/ws/v1`)
* Text input box for sending user messages
* Streaming NPC responses (token-by-token)
* **Display of activated knowledge facts** (new)
* **TTS preview using**
* **Session summary + reset session button** (new)
* **Persona diff preview** (shows what changed since last save)

---

## 3. Data Model (Client Side)

### **Node Types**

* **NPC Nodes:** central cluster, editable
* **Entity Nodes:** gold groupings by domain
* **Claim Nodes:** neutral gray, confidence-weighted

### **TypeScript Shapes**

```ts
type NpcNode = {
  id: string;
  type: "npc";
  name: string;
  persona: string;
  tags: string[];
  knowledgeLevel: "public" | "private" | "internal";
};

type EntityNode = {
  id: string;
  type: "entity";
  canonicalName: string;
  entityType: string;
  description: string;
};

type ClaimNode = {
  id: string;
  type: "claim";
  text: string;
  confidence: number;
  sourceChunk: string;
};

type Relation = {
  id: string;
  source: string;
  target: string;
  type: string;
  confidence?: number;
};
```

---

## 4. Backend API Contract

### **4.1 NPC Router**

* `GET /npc`
* `GET /npc/:id`
* `POST /npc/:id`
* `POST /npc/:id/reindex`

### **4.2 LoreEngine**

* `GET /graph/entities`
* `GET /graph/claims`
* `GET /graph/relations`

### **4.3 Aggregator Service**

Does **not exist yet**.
Any references must be stubbed and not implemented.

---

## 5. Graph Semantics & Layout Rules

### **Node Layout**

* NPC → center
* Entities → radial clusters
* Claims → orbit nearest authoritative node

### **Edges**

Typed edges such as:

* knows
* witnessed
* heard_of
* located_in
* affiliated_with
* member_of
* conflict_with
* faction_of
* caused_by

Edges display:

* type
* confidence
* provenance

---

## 6. Filtering System

Filters must include:

* Node type toggles
* Domain/topic filters
* Confidence threshold slider
* Depth control (1–4 hops)

---

## 7. Editing Workflow

### **7.1 NPC Editing**

1. Select NPC
2. Inline persona edit
3. Save triggers:

   * `POST /npc/:id`
   * `POST /npc/:id/reindex`
4. Graph refreshes

### **7.2 Entity/Claim Editing**

Phase 2 feature.
Claude must include stubs only.

---

## 8. Non-Functional Requirements

* Handle **5,000 nodes** smoothly
* `< 500ms` load time after warm start
* Abortable network requests
* Dark theme default
* No UI-blocking animations

---

## 9. Deliverables for Claude

### **Frontend**

* SvelteKit scaffold
* Components:

  * Graph view
  * NPC editor
  * Filters bar
  * Metadata sidecard
* Tailwind configuration

### **Backend Integration**

* API wrapper functions in `/src/lib/api`
* Strong types for all responses
* Mock API fallback in dev mode

### **Graph Engine**

* Cytoscape configuration + theme
* Node/edge styles
* Interaction handlers
* Force layout tuning

### **Testing**

* Basic unit tests
* Snapshot tests for graph configuration
* Mock API tests

---

# **End of SvelteKit Spec**

---

# 8. API Contract Specification (Mandatory for v0.1)

This section defines the **exact request/response formats**, **WebSocket message schemas**, and **normalization rules** required for the IDE to interoperate with the Asterine Router.

This is authoritative. No inference. No guessing.

---

## 8.1 NPC CRUD API (Router)

All NPC operations occur through the Router’s REST interface.
Version: **API v2**
Base path: `/api/v2/npc`

### **GET `/api/v2/npc` – List all NPCs**

Returns lightweight metadata used to populate the left‑pane NPC list.

```json
[
  {
    "id": "arkan",
    "name": "Arkan the Innkeeper",
    "voice": "male_1",
    "tags": ["innkeeper"],
    "knowledge": {
      "default_level": "public",
      "worldview": "modern",
      "entities": [],
      "rules": []
    }
  }
]
```

### **GET `/api/v2/npc/:id` – Get full NPC definition**

Includes frontmatter + body.

```json
{
  "id": "arkan",
  "frontmatter": {
    "id": "arkan",
    "name": "Arkan the Innkeeper",
    "voice": "male_1",
    "tags": ["innkeeper"],
    "knowledge": {
      "default_level": "public",
      "worldview": "modern",
      "entities": [],
      "rules": []
    }
  },
  "body": "You are Arkan the Innkeeper..."
}
```

### **POST `/api/v2/npc/:id` – Save NPC (frontmatter + body)**

The IDE submits edits using this structure:

```json
{
  "frontmatter": {
    "id": "arkan",
    "name": "Arkan the Innkeeper",
    "voice": "male_1",
    "tags": [],
    "knowledge": {
      "default_level": "public",
      "worldview": "modern",
      "entities": [],
      "rules": []
    }
  },
  "body": "Updated persona text..."
}
```

### **POST `/api/v2/npc/:id/reindex` – Trigger NPC reindex**

Rebuilds embeddings + knowledge surfaces.

```json
{ "status": "ok", "updated": true }
```

---

## 8.2 Knowledge Activation WebSocket (`/ws/v1`)

The IDE uses this channel to:

* send user messages to the NPC
* receive streamed NPC replies
* receive activated facts (KAC‑filtered)

WebSocket URL: `/ws/v1`
Protocol: JSON envelopes

---

### **Client → Server Messages**

#### **User message**

```json
{
  "type": "user_message",
  "npc_id": "arkan",
  "text": "Tell me about the Ornata."
}
```

#### **Session Reset**

```json
{
  "type": "reset_session",
  "npc_id": "arkan"
}
```

---

### **Server → Client Messages**

#### **Token stream**

```json
{
  "type": "npc_response",
  "npc_id": "arkan",
  "token": "Well,"
}
```

#### **Activated facts**

Activated by KAC v1.1.

```json
{
  "type": "activated_facts",
  "npc_id": "arkan",
  "facts": [
    {
      "id": "f027",
      "text": "Innkeepers maintain small shrines.",
      "confidence": 0.84
    }
  ]
}
```

#### **Session summary (optional future)**

```json
{
  "type": "session_summary",
  "npc_id": "arkan",
  "messages": [...]
}
```

---

## 8.3 LoreEngine Graph Endpoints (Router-Served)

Version: **API v1**
Base path: `/api/v1/graph`

### **GET `/entities`**

```json
[
  {
    "id": "e001",
    "canonical_name": "ornata",
    "type": "group",
    "description": "A lineage with gold lattice bones."
  }
]
```

### **GET `/claims`**

```json
[
  {
    "id": "c874",
    "text": "The Ornata possess gold lattice bones.",
    "confidence": 0.92,
    "source_chunk": "src_443"
  }
]
```

### **GET `/relations`**

```json
[
  {
    "id": "r991",
    "source": "e001",
    "target": "c874",
    "type": "describes",
    "confidence": 0.88
  }
]
```

---

## 8.4 Error Response Format

All routes (REST + WS error envelopes) share this format:

```json
{
  "error": {
    "message": "Invalid frontmatter: missing id",
    "code": "invalid_frontmatter",
    "details": {}
  }
}
```

Standard error codes:

* `invalid_frontmatter`
* `invalid_yaml`
* `validation_error`
* `not_found`
* `conflict`
* `internal_error`

---

## 8.5 Normalization Rules (Client-Side)

When fields are missing from NPC frontmatter, the IDE must:

### **Normalize but NEVER write back defaults**

Missing → IDE-only fallbacks:

```json
{
  "tags": [],
  "knowledge": {
    "default_level": "public",
    "worldview": "modern",
    "entities": [],
    "rules": []
  }
}
```

These defaults are **NOT persisted** unless the user explicitly edits them.

---

## 8.6 Versioning Rules

* NPC CRUD routes → **API v2**
* Graph endpoints → **API v1**
* WebSocket → **WS v1**
* Any future cross‑graph mutation features → **API v3**

Breaking changes **must** bump version.

---

## 8.7 IDE Responsibilities (Client)

The IDE must:

* Hydrate all graph data client‑side
* Maintain local state caches
* Perform schema validation on save
* Display diff previews before applying NPC changes
* Handle WS reconnects gracefully
* Abort stale network requests

---

# **End of API Contract Specification****

