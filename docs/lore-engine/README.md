# Lore Engine

**A canonical lore entity schema with validation and normalization for tabletop RPG systems**

## Overview

The `loreengine` package provides a structured, YAML-first approach to defining game lore entities (locations, characters, factions, items, etc.) with:

- **Canonical facts** with unique IDs
- **Conflicting/unreliable accounts** with reliability ratings
- **Per-NPC perspective overrides** for asymmetric knowledge
- **Timeline support** for historical entities
- **Entity relationships** (hierarchical and typed)
- **Comprehensive validation** with detailed error reporting
- **Deterministic normalization** for consistent serialization

## Quick Start

### 1. Create a Lore Entity

Create a YAML file `entities/my-location.yaml`:

```yaml
id: ancient-temple
name: The Ancient Temple of Kor
world: arkanthys
domain: geography
category: location

summary:
  one_liner: A forgotten temple housing ancient secrets
  paragraph: Built millennia ago by a lost civilization, the Temple of Kor stands as a testament to architectural mastery and magical prowess.

canonical_facts:
  - id: ancient-construction
    text: The temple was built over 5000 years ago by the Elder Civilization
  - id: magical-wards
    text: Powerful protective wards still function after millennia
  - id: sealed-chamber
    text: A sealed inner chamber has never been opened

tags:
  - ancient
  - magical
  - ruins
```

### 2. Load and Validate

```go
package main

import (
    "fmt"
    "log"
    "os"
    
    "npc_service/internal/loreengine"
    "gopkg.in/yaml.v3"
)

func main() {
    // Load YAML
    data, _ := os.ReadFile("entities/my-location.yaml")
    
    var entity loreengine.Entity
    yaml.Unmarshal(data, &entity)
    
    // Validate
    errs := loreengine.ValidateEntity(&entity)
    if len(errs) > 0 {
        for _, err := range errs {
            fmt.Printf("[%s] %s: %s\n", err.Code, err.Path, err.Message)
        }
        log.Fatal("Validation failed")
    }
    
    // Normalize for clean output
    loreengine.NormalizeEntity(&entity)
    
    fmt.Printf("✓ Entity '%s' loaded successfully\n", entity.ID)
    fmt.Printf("  - %d canonical facts\n", len(entity.Facts))
    fmt.Printf("  - %d tags\n", len(entity.Tags))
}
```

## Core Concepts

### Canonical Facts

Facts are authoritative truths with unique IDs that can be referenced in perspective overrides:

```yaml
canonical_facts:
  - id: dragon-age
    text: The dragon is over 800 years old
  - id: dragon-hoard
    text: The dragon guards a vast treasure hoard
  - id: dragon-weakness
    text: The dragon's scales are vulnerable to moonstone weapons
```

### Conflicting Accounts

Unreliable or disputed information with source attribution:

```yaml
unreliable_or_conflicting_accounts:
  - source: Tavern rumors
    claim: The dragon can be bargained with
    reliability: low
  - source: Elder Mira's Account
    claim: The dragon is actually a polymorphed wizard
    reliability: medium
```

### Perspective Overrides

Control what each NPC knows and how they feel about an entity:

```yaml
perspective_overrides:
  elder-mira:
    knowledge_level: full
    emotional_coloring: fearful respect
    allowed_truths:
      - dragon-age
      - dragon-hoard
      - dragon-weakness
    taboos:
      - the failed expedition
      
  young-guard:
    knowledge_level: partial
    emotional_coloring: naive bravado
    allowed_truths:
      - dragon-age
    forbidden_truths:
      - dragon-weakness  # Knows it exists but sworn to secrecy
```

## Key Features

### ✅ Validation

Comprehensive validation catches errors early:

```go
errs := loreengine.ValidateEntity(entity)
// Returns detailed errors with:
// - Machine-readable error codes (ErrIDEmpty, ErrFactIDDuplicate, etc.)
// - Human-readable messages
// - JSON paths to problematic fields (e.g., "canonical_facts[2].id")
```

**Validation Rules**:
- Required fields: ID, Name, World, Domain, Category, Summary
- ID format: `^[a-z][a-z0-9-]*$` (lowercase, hyphens, starts with letter)
- Fact IDs must be unique
- Perspective fact references must exist
- Enum values validated (reliability levels, knowledge levels)

### 🔧 Normalization

Deterministic normalization ensures consistent YAML output:

```go
loreengine.NormalizeEntity(entity)
// - Converts nil slices to empty slices
// - Trims whitespace and removes duplicates
// - Sorts all collections deterministically
// - Collapses empty sections to nil (for YAML omitempty)
```

### 🎭 Perspective-Aware Knowledge

Different NPCs can have different knowledge and emotions:

```go
// Check what NPC knows
persp := entity.Perspectives["elder-mira"]
if contains(persp.AllowedTruths, "dragon-weakness") {
    // NPC knows the dragon's weakness
}

if contains(persp.Taboos, "the failed expedition") {
    // NPC refuses to discuss this topic
}
```

## Entity Schema

```yaml
id: entity-id           # Required: unique identifier
name: Display Name      # Required: human-readable name
world: world-id         # Required: campaign/world identifier
domain: domain-name     # Required: organizational domain
category: category-name # Required: entity type

summary:                # Required
  one_liner: Short summary
  paragraph: Detailed summary (2-4 sentences)

canonical_facts:        # Optional
  - id: fact-id
    text: Fact statement

unreliable_or_conflicting_accounts:  # Optional
  - source: Source name
    claim: Claim text
    reliability: none|low|medium|high

timeline:               # Optional
  created: Creation date
  first_recorded: First record date
  key_epochs:
    - epoch: epoch-id
      description: Event description

relations:              # Optional
  parents:              # Parent entity IDs
    - parent-id
  children:             # Child entity IDs
    - child-id
  related:              # Typed relationships
    - type: relation-type
      id: related-entity-id
      relation: Description

perspective_overrides:  # Optional
  npc-id:
    knowledge_level: none|partial|full
    emotional_coloring: Emotional description
    taboos:
      - Taboo topic
    allowed_truths:
      - fact-id         # Must reference canonical_facts
    forbidden_truths:
      - fact-id         # Must reference canonical_facts
    memory_fragments:
      - Partial memory

tags:                   # Optional
  - tag-id              # Must match ID format

notes:                  # Optional
  gm_only: GM-facing notes (never revealed to players)
```

## Common Workflows

### Validate All Entities in a Directory

```go
func ValidateAllEntities(dir string) error {
    files, _ := filepath.Glob(filepath.Join(dir, "*.yaml"))
    
    for _, file := range files {
        data, _ := os.ReadFile(file)
        
        var entity loreengine.Entity
        if err := yaml.Unmarshal(data, &entity); err != nil {
            return fmt.Errorf("%s: unmarshal failed: %w", file, err)
        }
        
        errs := loreengine.ValidateEntity(&entity)
        if len(errs) > 0 {
            fmt.Printf("❌ %s:\n", file)
            for _, e := range errs {
                fmt.Printf("  [%s] %s: %s\n", e.Code, e.Path, e.Message)
            }
            return fmt.Errorf("validation failed")
        }
        
        fmt.Printf("✓ %s\n", file)
    }
    
    return nil
}
```

### Normalize and Save

```go
func NormalizeAndSave(entity *loreengine.Entity, path string) error {
    // Validate first
    if errs := loreengine.ValidateEntity(entity); len(errs) > 0 {
        return fmt.Errorf("validation failed: %+v", errs)
    }
    
    // Normalize
    loreengine.NormalizeEntity(entity)
    
    // Marshal to YAML
    data, err := yaml.Marshal(entity)
    if err != nil {
        return err
    }
    
    // Save
    return os.WriteFile(path, data, 0644)
}
```

### Check NPC Knowledge

```go
func GetNPCKnownFacts(entity *loreengine.Entity, npcID string) []string {
    persp, ok := entity.Perspectives[npcID]
    if !ok {
        // NPC has no override; assume full knowledge
        return getAllFactIDs(entity.Facts)
    }
    
    switch persp.KnowledgeLevel {
    case loreengine.KnowledgeNone:
        return []string{}
    case loreengine.KnowledgePartial:
        return persp.AllowedTruths
    case loreengine.KnowledgeFull:
        return getAllFactIDs(entity.Facts)
    default:
        return persp.AllowedTruths
    }
}
```

## Examples

See `testdata/loreengine/valid/` for complete examples:

- **`threadscar.yaml`** - Location with timeline, relations, and perspective overrides
- **`arkanthys.yaml`** - World entity with hierarchical relations

## API Reference

For complete API documentation, see [api-reference.md](api-reference.md).

### Core Functions

- **`ValidateEntity(e *Entity) []ValidationError`** - Validate entity structure
- **`NormalizeEntity(e *Entity)`** - Normalize for deterministic serialization

### Core Types

- **`Entity`** - Root lore entity type
- **`CanonicalFact`** - Authoritative fact with ID
- **`ConflictingAccount`** - Unreliable/disputed information
- **`PerspectiveOverride`** - Per-NPC knowledge and emotion
- **`TimelineSection`** - Historical timeline data
- **`RelationsSection`** - Entity relationships

### Enumerations

- **`ReliabilityLevel`** - `none`, `low`, `medium`, `high`
- **`KnowledgeLevel`** - `none`, `partial`, `full`

## Design Philosophy

### YAML-First

Lore entities are designed to be **human-authored in YAML**, not programmatically generated. The schema prioritizes:

- Readability over compactness
- Clear field names (`one_liner`, `gm_only`)
- Optional sections with `omitempty`

### Validation-Driven

**Fail early** with comprehensive validation:

- Catch typos in IDs and enum values
- Detect invalid fact references
- Ensure schema compliance before runtime

### Deterministic

Normalization ensures **identical output for identical input**:

- Sorted collections
- Deduplicated arrays
- Collapsed empty sections

This enables:
- Clean git diffs
- Reproducible builds
- Reliable round-trip serialization

### Stateless

All functions are **pure and stateless**:

- No global state
- No side effects
- Safe for concurrent use (with care; see [API Reference](api-reference.md#performance-considerations))

## Integration

### With NPC System

```go
// Build NPC context from lore entity
func BuildNPCContext(entity *loreengine.Entity, npcID string) string {
    var ctx strings.Builder
    
    ctx.WriteString(entity.Summary.Paragraph)
    ctx.WriteString("\n\nKnown facts:\n")
    
    persp := entity.Perspectives[npcID]
    for _, factID := range persp.AllowedTruths {
        for _, fact := range entity.Facts {
            if fact.ID == factID {
                ctx.WriteString("- " + fact.Text + "\n")
            }
        }
    }
    
    if persp.EmotionalColoring != "" {
        ctx.WriteString("\nEmotional attitude: " + persp.EmotionalColoring)
    }
    
    return ctx.String()
}
```

### With Vector Store

```go
// Vectorize canonical facts for semantic search
func VectorizeEntity(entity *loreengine.Entity, embedFn func(string) []float32) {
    for _, fact := range entity.Facts {
        vector := embedFn(fact.Text)
        vectorStore.Store(entity.ID, fact.ID, vector, fact.Text)
    }
}

// Query with NPC perspective filter
func QueryForNPC(query string, entityID, npcID string) []string {
    entity := loadEntity(entityID)
    persp := entity.Perspectives[npcID]
    
    // Only search facts this NPC knows
    results := vectorStore.QueryWithFilter(query, persp.AllowedTruths)
    return results
}
```

## Testing

```bash
# Run tests
devbox run go test ./internal/loreengine

# With coverage
devbox run go test -cover ./internal/loreengine

# Verbose
devbox run go test -v ./internal/loreengine
```

## Project Structure

```
internal/loreengine/
├── entity.go          # Core types (Entity, Fact, Relations, etc.)
├── validate.go        # Validation logic and error codes
├── normalize.go       # Normalization logic
├── errors.go          # Error code constants
├── id.go              # ID validation regex
├── helpers.go         # Sorting and helper functions
├── sets.go            # Internal string set utility
└── *_test.go          # Comprehensive test suite

testdata/loreengine/
├── valid/
│   ├── threadscar.yaml    # Complete location example
│   └── arkanthys.yaml     # World entity example
└── invalid/
    ├── missing_id.yaml    # Validation test case
    └── duplicate_fact_ids.yaml

docs/lore-engine/
├── README.md          # This file (overview & quickstart)
├── api-reference.md   # Complete API documentation
└── schema-guide.md    # (Future) Detailed schema explanations
```

## Next Steps

- **[API Reference](api-reference.md)** - Complete API documentation with all types, functions, and error codes
- **Schema Guide** *(coming soon)* - Deep dive into schema design decisions
- **Examples** *(coming soon)* - Practical integration examples

## See Also

- [AGENTS.md](../../AGENTS.md) - Project conventions and development workflows
- [testdata/loreengine/valid/](../../testdata/loreengine/valid/) - Example entities
- [gopkg.in/yaml.v3](https://pkg.go.dev/gopkg.in/yaml.v3) - YAML library documentation
