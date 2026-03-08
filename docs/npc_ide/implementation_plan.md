# Asterine Graph Explorer - Implementation Plan

## Executive Summary

The Asterine Graph Explorer is a three-pane SvelteKit IDE for managing NPCs, exploring knowledge graphs, and testing NPC interactions in real-time. This plan covers a **phased implementation** starting with backend API additions, followed by frontend scaffolding, and then incremental feature delivery.

---

## Current State Analysis

### What Exists
| Component | Status | Notes |
|-----------|--------|-------|
| NPC CRUD API | **Complete** | `/api/v2/npcs` (note: plural, not `/npc` as spec says) |
| WebSocket | **Complete** | `/ws/v1` with streaming tokens |
| Knowledge Store | **Complete** | Entity/Fact storage with KAC v1.1 filtering |
| Semantic Search | **Complete** | Embedding index with cosine similarity |
| Graph API | **Missing** | No `/api/v1/graph/*` endpoints exist |
| Frontend | **Missing** | No `ui/` directory or SvelteKit project |

### API Contract Discrepancies
The spec defines `/api/v2/npc` but the actual implementation uses `/api/v2/npcs`. The IDE should use the **actual endpoints**.

---

## Phase 0: Backend Prerequisites (Graph API)

The spec requires graph endpoints that don't exist. These must be added to the router before the IDE can consume them.

### New Endpoints to Create

#### `GET /api/v1/graph/entities`
```go
// Handler: internal/transport/graph_api.go
// Returns all entities from the knowledge store
Response: [{
  "id": "e001",
  "canonical_name": "ornata",
  "type": "group",
  "description": "A lineage with gold lattice bones."
}]
```

#### `GET /api/v1/graph/claims`
```go
// Returns all facts as "claims" for graph rendering
Response: [{
  "id": "f001",
  "text": "The Ornata possess gold lattice bones.",
  "confidence": 0.92,
  "source_chunk": "entity:ornata"
}]
```

#### `GET /api/v1/graph/relations`
```go
// Returns entity relations
Response: [{
  "id": "r001",
  "source": "ornata",
  "target": "crystal_caves",
  "type": "located_in",
  "confidence": 1.0
}]
```

### Implementation Files

#### `internal/transport/graph_api.go` (new file)
```go
package transport

import (
    "encoding/json"
    "net/http"
    "npc_service/internal/knowledge"
)

type GraphAPIHandler struct {
    store *knowledge.Store
}

func NewGraphAPIHandler(store *knowledge.Store) *GraphAPIHandler {
    return &GraphAPIHandler{store: store}
}

func (h *GraphAPIHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
    switch r.URL.Path {
    case "/api/v1/graph/entities":
        h.handleEntities(w, r)
    case "/api/v1/graph/claims":
        h.handleClaims(w, r)
    case "/api/v1/graph/relations":
        h.handleRelations(w, r)
    default:
        http.NotFound(w, r)
    }
}
```

#### Route Registration (`cmd/asterine-router/main.go`)
Add after other API handlers:
```go
// Graph API (read-only knowledge graph)
if knowledgeStore != nil {
    graphAPI := transport.NewGraphAPIHandler(knowledgeStore)
    mux.Handle("/api/v1/graph/", graphAPI)
}
```

#### Data Transformation
The handler transforms `knowledge.Entity` → IDE `EntityNode` format:
- `entity.ID` → `id`
- `entity.Name` → `canonical_name`
- `entity.Category` → `type`
- `entity.Summary.OneLiner` → `description`

---

## Phase 1: Project Scaffolding

### Directory Structure
```
ui/
└── asterine-ide/
    ├── devbox.json           # Frontend-only toolchain
    ├── package.json
    ├── justfile              # UI-specific tasks
    ├── svelte.config.js
    ├── vite.config.ts
    ├── tailwind.config.js
    ├── tsconfig.json
    ├── src/
    │   ├── app.html
    │   ├── app.css           # Tailwind imports
    │   ├── routes/
    │   │   └── +page.svelte  # Main IDE layout
    │   ├── lib/
    │   │   ├── api/          # API client layer
    │   │   │   ├── npc.ts
    │   │   │   ├── graph.ts
    │   │   │   └── types.ts
    │   │   ├── stores/       # Svelte stores
    │   │   │   ├── npcs.ts
    │   │   │   ├── graph.ts
    │   │   │   └── session.ts
    │   │   ├── components/
    │   │   │   ├── NPCList.svelte
    │   │   │   ├── NPCEditor.svelte
    │   │   │   ├── GraphCanvas.svelte
    │   │   │   ├── ChatPanel.svelte
    │   │   │   └── ...
    │   │   └── graph/        # Cytoscape config
    │   │       ├── config.ts
    │   │       └── styles.ts
    │   └── tests/
    ├── static/
    └── tests/
```

### Devbox Configuration
```json
{
  "packages": ["nodejs@20", "npm@latest"],
  "shell": {
    "init_hook": ["cd ui/asterine-ide && npm install"],
    "scripts": {
      "dev": "npm run dev",
      "build": "npm run build",
      "test": "npm run test"
    }
  }
}
```

### Justfile
```make
dev:
    npm run dev -- --host --port 5173

build:
    npm run build

check:
    npm run check

test:
    npm run test
```

---

## Phase 2: API Client Layer

### Type Definitions (`src/lib/api/types.ts`)
```typescript
// NPC types (matching actual /api/v2/npcs responses)
export interface NPCListItem {
  id: string;
  name: string;
  voice: string;
  tags: string[];
  has_knowledge_config: boolean;
}

export interface NPCDetail {
  id: string;
  name: string;
  voice: string;
  tags: string[];
  body: string;
  frontmatter: Record<string, unknown>;
}

// Graph types
export interface EntityNode {
  id: string;
  type: "entity";
  canonical_name: string;
  entity_type: string;
  description: string;
}

export interface ClaimNode {
  id: string;
  type: "claim";
  text: string;
  confidence: number;
  source_chunk: string;
}

export interface Relation {
  id: string;
  source: string;
  target: string;
  type: string;
  confidence?: number;
}

// WebSocket message types
export interface WSUserMessage {
  type: "interact.request";
  npc: string;
  session_id: string;
  message: string;
}

export interface WSTokenFrame {
  type: "interact.text" | "interact.done" | "error";
  delta?: string;
  code?: string;
  msg?: string;
}
```

### API Client (`src/lib/api/npc.ts`)
```typescript
const BASE_URL = import.meta.env.VITE_API_URL || 'http://localhost:8080';

export async function listNPCs(): Promise<NPCListItem[]> {
  const res = await fetch(`${BASE_URL}/api/v2/npcs`);
  const json = await res.json();
  return json.data.npcs;
}

export async function getNPC(id: string): Promise<NPCDetail> {
  const res = await fetch(`${BASE_URL}/api/v2/npcs/${id}`);
  const json = await res.json();
  return json.data;
}

export async function updateNPC(id: string, data: Partial<NPCDetail>): Promise<void> {
  await fetch(`${BASE_URL}/api/v2/npcs/${id}`, {
    method: 'PATCH',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(data),
  });
}
```

### Mock API Fallback
For development without a running router, provide mock responses in `src/lib/api/mock.ts`.

---

## Phase 3: Core Components

### 3.1 Main Layout (`src/routes/+page.svelte`)
Three-pane resizable layout using CSS Grid or a library like `svelte-splitpanes`.

```
┌─────────────┬────────────────────┬─────────────┐
│   NPCList   │   GraphCanvas      │  ChatPanel  │
│   (30%)     │   (40%)            │   (30%)     │
│             │                    │             │
│  ┌───────┐  │   ┌──────────┐     │  ┌───────┐  │
│  │Editor │  │   │ Cytoscape│     │  │ Chat  │  │
│  │       │  │   │  Canvas  │     │  │ Input │  │
│  └───────┘  │   └──────────┘     │  └───────┘  │
└─────────────┴────────────────────┴─────────────┘
```

### 3.2 NPCList Component
- Searchable/filterable list
- Click to select NPC
- Shows name, voice, tag count
- "Create New" button

### 3.3 NPCEditor Component
- Inline persona markdown editor
- Knowledge config form (default_level, worldview, entities, rules)
- Save/Reset buttons
- Diff preview before save

### 3.4 GraphCanvas Component
- Cytoscape.js integration
- Node types: NPC (center), Entity (gold clusters), Claim (gray)
- Edge types with labels
- Filters: node type toggles, depth slider, confidence threshold
- Click handler → metadata sidecard

### 3.5 ChatPanel Component
- WebSocket connection to `/ws/v1`
- Streaming token display
- Message history
- Session reset button
- "Activated facts" display (when available)

---

## Phase 4: Cytoscape Graph Engine

### Configuration (`src/lib/graph/config.ts`)
```typescript
import cytoscape from 'cytoscape';
import coseBilkent from 'cytoscape-cose-bilkent';

cytoscape.use(coseBilkent);

export const layoutOptions = {
  name: 'cose-bilkent',
  quality: 'proof',
  nodeDimensionsIncludeLabels: true,
  animate: false,
  idealEdgeLength: 100,
};
```

### Styles (`src/lib/graph/styles.ts`)
```typescript
export const nodeStyles = [
  {
    selector: 'node[type="npc"]',
    style: {
      'background-color': '#6366f1',
      'label': 'data(name)',
      'shape': 'ellipse',
    }
  },
  {
    selector: 'node[type="entity"]',
    style: {
      'background-color': '#f59e0b',
      'label': 'data(canonical_name)',
    }
  },
  {
    selector: 'node[type="claim"]',
    style: {
      'background-color': '#6b7280',
      'shape': 'round-rectangle',
    }
  },
];
```

### Performance Targets
- Handle 5,000 nodes
- <500ms initial render
- Use `batch()` for bulk operations
- Progressive loading for large graphs

---

## Phase 5: WebSocket Integration

### Store (`src/lib/stores/session.ts`)
```typescript
import { writable, derived } from 'svelte/store';

interface Message {
  role: 'user' | 'npc';
  content: string;
  timestamp: number;
}

export const messages = writable<Message[]>([]);
export const currentNPC = writable<string | null>(null);
export const sessionID = writable<string>(crypto.randomUUID());
export const isStreaming = writable(false);
```

### WebSocket Client
```typescript
export function connectWS(npcId: string, sessionId: string) {
  const ws = new WebSocket(`ws://localhost:8080/ws/v1`);

  ws.onmessage = (event) => {
    const frame = JSON.parse(event.data);
    if (frame.type === 'interact.text') {
      appendToken(frame.delta);
    } else if (frame.type === 'interact.done') {
      finishMessage();
    }
  };

  return ws;
}
```

---

## Phase 6: Testing Strategy

### Unit Tests
- API client functions with mocked fetch
- Store reactivity
- Graph data transformation

### Component Tests
- Vitest + @testing-library/svelte
- Snapshot tests for graph configuration

### Integration Tests
- Full layout rendering
- WebSocket mock server
- NPC CRUD flow

### E2E Tests (Optional)
- Playwright for full browser testing
- Requires running router

---

## Implementation Order

| Order | Phase | Deliverable | Effort |
|-------|-------|-------------|--------|
| 1 | Phase 0 | Graph API endpoints (backend) | 2-3 hours |
| 2 | Phase 1 | SvelteKit project scaffold | 1-2 hours |
| 3 | Phase 2 | API client + types | 2 hours |
| 4 | Phase 3a | Main layout + NPCList | 2-3 hours |
| 5 | Phase 3b | NPCEditor | 2-3 hours |
| 6 | Phase 4 | GraphCanvas + Cytoscape | 4-5 hours |
| 7 | Phase 3c | ChatPanel | 2-3 hours |
| 8 | Phase 5 | WebSocket integration | 2 hours |
| 9 | Phase 6 | Tests | 2-3 hours |

**Total estimated effort: 20-25 hours**

---

## Design Decisions (Confirmed)

1. **Graph API:** Implement real endpoints first (`/api/v1/graph/*`) before frontend work
2. **Build Target:** Static build - generates HTML/JS/CSS served by the router
3. **Deployment:** Bundled with router - static files served from `/` by the Go router
4. **State Persistence:** Session state in Svelte stores (ephemeral), with optional localStorage for preferences

---

## Static Bundle Integration

The IDE will be served by the Go router as static files:

### Build Output
```bash
cd ui/asterine-ide && npm run build
# Outputs to: ui/asterine-ide/build/
```

### Router Integration (`cmd/asterine-router/main.go`)
```go
// Serve static IDE files from /
ideFS := http.FileServer(http.Dir("ui/asterine-ide/build"))
mux.Handle("/", ideFS)

// API routes take precedence (already registered)
mux.Handle("/api/", apiHandler)
mux.Handle("/ws/", wsHandler)
```

### SvelteKit Adapter (`svelte.config.js`)
```javascript
import adapter from '@sveltejs/adapter-static';

export default {
  kit: {
    adapter: adapter({
      pages: 'build',
      assets: 'build',
      fallback: 'index.html', // SPA fallback
      precompress: false,
    }),
    paths: {
      base: '',
    }
  }
};
```

### Justfile (root level additions)
```make
ide-build:
    cd ui/asterine-ide && npm run build

ide-dev:
    cd ui/asterine-ide && npm run dev -- --host

build-all: build ide-build
    @echo "Built router + IDE"
```

---

## Verification Plan

1. **Backend verification:**
   - `curl http://localhost:8080/api/v1/graph/entities` returns entity list
   - `curl http://localhost:8080/api/v2/npcs` returns NPC list

2. **Frontend verification:**
   - `cd ui/asterine-ide && npm run dev` starts dev server
   - Navigate to `http://localhost:5173` shows three-pane layout
   - NPC list populates from API
   - Graph renders entities and claims
   - Chat panel sends/receives WebSocket messages

3. **Test verification:**
   - `npm run test` passes all unit tests
   - `npm run check` passes TypeScript checks

4. **Bundled deployment verification:**
   - `just build-all` builds router + IDE
   - Start router: `./asterine-router`
   - Navigate to `http://localhost:8080/` loads IDE from static bundle
   - API calls work without CORS issues (same origin)
