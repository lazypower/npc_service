# Lore Engine API Reference

**Version**: 1.0  
**Package**: `npc_service/internal/loreengine`  
**Go Version**: 1.25.5+

## Table of Contents

- [Overview](#overview)
- [Core Types](#core-types)
  - [Entity](#entity)
  - [SummarySection](#summarysection)
  - [CanonicalFact](#canonicalfact)
  - [ConflictingAccount](#conflictingaccount)
  - [TimelineSection](#timelinesection)
  - [RelationsSection](#relationssection)
  - [PerspectiveOverride](#perspectiveoverride)
  - [NotesSection](#notessection)
- [Enumerations](#enumerations)
  - [ReliabilityLevel](#reliabilitylevel)
  - [KnowledgeLevel](#knowledgelevel)
- [Validation](#validation)
  - [ValidateEntity](#validateentity)
  - [ValidationError](#validationerror)
  - [Error Codes](#error-codes)
- [Normalization](#normalization)
  - [NormalizeEntity](#normalizeentity)
- [Usage Examples](#usage-examples)
- [Best Practices](#best-practices)
- [Performance Considerations](#performance-considerations)

---

## Overview

The `loreengine` package provides a **canonical schema for tabletop RPG lore entities** with full validation and normalization capabilities. It enables game masters and developers to define rich, structured lore with:

- **Canonical facts** with unique IDs
- **Conflicting accounts** with reliability levels
- **Timeline events** and historical context
- **Entity relationships** (parents, children, related entities)
- **NPC perspective overrides** for asymmetric knowledge
- **Validation** to ensure schema compliance
- **Normalization** for deterministic YAML serialization

### Design Principles

1. **YAML-first**: Entities are designed for human-readable YAML authoring
2. **Validation-driven**: Catch errors early with comprehensive validation
3. **Deterministic**: Normalization ensures consistent serialization
4. **Perspective-aware**: NPCs can have different knowledge/emotions about entities
5. **Stateless**: All functions are pure; no shared mutable state

---

## Core Types

### Entity

The root type representing a complete lore entity.

```go
type Entity struct {
    ID       string `yaml:"id"`
    Name     string `yaml:"name"`
    World    string `yaml:"world"`
    Domain   string `yaml:"domain"`
    Category string `yaml:"category"`

    Summary SummarySection `yaml:"summary"`

    Facts     []CanonicalFact      `yaml:"canonical_facts,omitempty"`
    Conflicts []ConflictingAccount `yaml:"unreliable_or_conflicting_accounts,omitempty"`
    Timeline  *TimelineSection     `yaml:"timeline,omitempty"`

    Relations    *RelationsSection              `yaml:"relations,omitempty"`
    Perspectives map[string]PerspectiveOverride `yaml:"perspective_overrides,omitempty"`

    Tags  []string      `yaml:"tags,omitempty"`
    Notes *NotesSection `yaml:"notes,omitempty"`
}
```

#### Fields

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `ID` | `string` | **Yes** | Unique identifier matching `^[a-z][a-z0-9-]*$` |
| `Name` | `string` | **Yes** | Human-readable name |
| `World` | `string` | **Yes** | World/campaign identifier |
| `Domain` | `string` | **Yes** | Organizational domain (e.g., "geography", "character") |
| `Category` | `string` | **Yes** | Entity category (e.g., "location", "npc", "faction") |
| `Summary` | `SummarySection` | **Yes** | One-liner and paragraph summaries |
| `Facts` | `[]CanonicalFact` | No | Canonical, authoritative facts about the entity |
| `Conflicts` | `[]ConflictingAccount` | No | Unreliable or conflicting information |
| `Timeline` | `*TimelineSection` | No | Historical timeline data |
| `Relations` | `*RelationsSection` | No | Relationships to other entities |
| `Perspectives` | `map[string]PerspectiveOverride` | No | Per-NPC knowledge/emotion overrides |
| `Tags` | `[]string` | No | Searchable tags (must match ID format) |
| `Notes` | `*NotesSection` | No | GM-only notes |

#### Example

```yaml
id: threadscar
name: The Threadscar
world: arkanthys
domain: geography
category: location

summary:
  one_liner: A reality-torn canyon where the fabric of existence frays
  paragraph: The Threadscar is a jagged wound in the landscape where boundaries between worlds have worn thin.

canonical_facts:
  - id: dimensional-instability
    text: The canyon exhibits measurable dimensional instability

tags:
  - dangerous
  - dimensional
```

---

### SummarySection

Brief summaries for quick reference and embedding in prompts.

```go
type SummarySection struct {
    OneLiner  string `yaml:"one_liner"`
    Paragraph string `yaml:"paragraph"`
}
```

#### Fields

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `OneLiner` | `string` | **Yes** | Single-sentence summary (Twitter-length) |
| `Paragraph` | `string` | **Yes** | 2-4 sentence detailed summary |

#### Example

```yaml
summary:
  one_liner: A legendary sword that thirsts for blood
  paragraph: Forged in the fires of Mount Kar, the Bloodblade is said to grant its wielder immense power at a terrible cost. Each kill strengthens the blade while corrupting the soul of its bearer.
```

---

### CanonicalFact

A single authoritative fact about an entity. Facts have unique IDs so they can be referenced in perspective overrides.

```go
type CanonicalFact struct {
    ID   string `yaml:"id"`
    Text string `yaml:"text"`
}
```

#### Fields

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `ID` | `string` | **Yes** | Unique fact identifier (within this entity) matching `^[a-z][a-z0-9-]*$` |
| `Text` | `string` | **Yes** | The factual statement |

#### Example

```yaml
canonical_facts:
  - id: ancient-origin
    text: The temple was built over 3000 years ago by the Elder Civilization
  - id: magical-wards
    text: Powerful wards prevent unauthorized entry
  - id: guardian-construct
    text: A stone golem guards the inner sanctum
```

---

### ConflictingAccount

Represents unreliable, disputed, or conflicting information with a source and reliability rating.

```go
type ConflictingAccount struct {
    Source      string           `yaml:"source"`
    Claim       string           `yaml:"claim"`
    Reliability ReliabilityLevel `yaml:"reliability"`
}
```

#### Fields

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `Source` | `string` | **Yes** | Who made this claim (e.g., "Elder Mira", "Guild Report 782") |
| `Claim` | `string` | **Yes** | The conflicting or unreliable claim |
| `Reliability` | `ReliabilityLevel` | **Yes** | How reliable this source is (none/low/medium/high) |

#### Example

```yaml
unreliable_or_conflicting_accounts:
  - source: Tavern rumors
    claim: The dragon hoards enough gold to buy a kingdom
    reliability: low
  - source: Elder Mira's Account
    claim: The dragon is actually a polymorphed wizard
    reliability: medium
```

---

### TimelineSection

Historical timeline data for entities with temporal significance.

```go
type TimelineSection struct {
    Created       string         `yaml:"created,omitempty"`
    FirstRecorded string         `yaml:"first_recorded,omitempty"`
    KeyEpochs     []TimelineItem `yaml:"key_epochs,omitempty"`
}

type TimelineItem struct {
    Epoch       string `yaml:"epoch"`
    Description string `yaml:"description"`
}
```

#### Fields

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `Created` | `string` | No | When the entity was created (freeform) |
| `FirstRecorded` | `string` | No | When first recorded in history (freeform) |
| `KeyEpochs` | `[]TimelineItem` | No | Significant historical events |

#### TimelineItem Fields

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `Epoch` | `string` | **Yes** | Epoch identifier (e.g., "third-age-war") |
| `Description` | `string` | **Yes** | Event description |

#### Example

```yaml
timeline:
  created: Second Age, Year 127
  first_recorded: Second Age, Year 412
  key_epochs:
    - epoch: founding
      description: The city was founded by refugees from the southern kingdoms
    - epoch: great-fire
      description: A devastating fire destroyed the eastern quarter
```

---

### RelationsSection

Defines relationships between entities using a hierarchy model and typed links.

```go
type RelationsSection struct {
    Parents  []string       `yaml:"parents,omitempty"`
    Children []string       `yaml:"children,omitempty"`
    Related  []RelationLink `yaml:"related,omitempty"`
}

type RelationLink struct {
    Type     string `yaml:"type"`
    ID       string `yaml:"id"`
    Relation string `yaml:"relation"`
}
```

#### Fields

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `Parents` | `[]string` | No | IDs of parent entities (e.g., city's parent is kingdom) |
| `Children` | `[]string` | No | IDs of child entities (e.g., kingdom's children are cities) |
| `Related` | `[]RelationLink` | No | Typed relationships to other entities |

#### RelationLink Fields

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `Type` | `string` | **Yes** | Relationship type (e.g., "character", "location", "faction") |
| `ID` | `string` | **Yes** | Related entity ID (must match `^[a-z][a-z0-9-]*$`) |
| `Relation` | `string` | **Yes** | Description of the relationship |

#### Example

```yaml
relations:
  parents:
    - kingdom-of-valoria
  children:
    - merchant-district
    - temple-quarter
  related:
    - type: character
      id: lord-mayor-theron
      relation: governed by
    - type: faction
      id: merchants-guild
      relation: major economic influence
```

---

### PerspectiveOverride

Defines how a specific NPC perceives an entity, including knowledge level, emotional coloring, and fact-level access control.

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

#### Fields

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `KnowledgeLevel` | `KnowledgeLevel` | No* | How much the NPC knows: none/partial/full |
| `EmotionalColoring` | `string` | No | Emotional attitude (e.g., "deep resentment", "fearful respect") |
| `Taboos` | `[]string` | No | Topics the NPC refuses to discuss |
| `AllowedTruths` | `[]string` | No | Fact IDs this NPC knows (must reference canonical_facts) |
| `ForbiddenTruths` | `[]string` | No | Fact IDs this NPC must not reveal |
| `MemoryFragments` | `[]string` | No | Partial/fragmented memories |

*At least one field must be non-empty for the perspective override to be meaningful.

#### Example

```yaml
perspective_overrides:
  elder-mira:
    knowledge_level: full
    emotional_coloring: guilt and fascination
    allowed_truths:
      - dimensional-instability
      - temporal-anomalies
    taboos:
      - her role in the incident
  guard-captain-torres:
    knowledge_level: partial
    emotional_coloring: professional wariness
    allowed_truths:
      - dimensional-instability
    forbidden_truths:
      - temporal-anomalies
```

---

### NotesSection

GM-only notes that should never be revealed to players or included in NPC prompts.

```go
type NotesSection struct {
    GMOnly string `yaml:"gm_only"`
}
```

#### Fields

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `GMOnly` | `string` | **Yes** (if notes section exists) | GM-facing notes |

#### Example

```yaml
notes:
  gm_only: Players approaching the Threadscar should feel increasing unease. Use mirror-echo encounters sparingly for maximum impact. The true cause will be revealed in Session 12.
```

---

## Enumerations

### ReliabilityLevel

Reliability rating for conflicting accounts.

```go
type ReliabilityLevel string

const (
    ReliabilityNone   ReliabilityLevel = "none"   // Completely unreliable
    ReliabilityLow    ReliabilityLevel = "low"    // Likely false or exaggerated
    ReliabilityMedium ReliabilityLevel = "medium" // Partially true
    ReliabilityHigh   ReliabilityLevel = "high"   // Mostly accurate
)
```

**Valid Values**: `none`, `low`, `medium`, `high`

---

### KnowledgeLevel

How much an NPC knows about an entity.

```go
type KnowledgeLevel string

const (
    KnowledgeNone    KnowledgeLevel = "none"    // No knowledge
    KnowledgePartial KnowledgeLevel = "partial" // Limited knowledge
    KnowledgeFull    KnowledgeLevel = "full"    // Complete knowledge
)
```

**Valid Values**: `none`, `partial`, `full`

---

## Validation

### ValidateEntity

Validates an entity and returns a list of validation errors.

```go
func ValidateEntity(e *Entity) []ValidationError
```

#### Parameters

- `e *Entity` - The entity to validate (may be nil)

#### Returns

- `[]ValidationError` - List of validation errors, sorted by path then code
- `nil` - If entity is nil or passes all validation

#### Validation Rules

1. **Required fields**: `ID`, `Name`, `World`, `Domain`, `Category`, `Summary.OneLiner`, `Summary.Paragraph`
2. **ID format**: Must match `^[a-z][a-z0-9-]*$` (lowercase letters, digits, hyphens; starts with letter)
3. **Fact IDs**: Must be unique within the entity and match ID format
4. **Reliability levels**: Must be one of: `none`, `low`, `medium`, `high`
5. **Knowledge levels**: Must be one of: `none`, `partial`, `full`
6. **Perspective fact references**: `AllowedTruths` and `ForbiddenTruths` must reference existing fact IDs
7. **Relation IDs**: Parent, child, and related entity IDs must match ID format
8. **Tags**: Must match ID format
9. **Notes**: If `notes` section exists, `gm_only` must be non-empty

#### Example

```go
entity := &loreengine.Entity{
    ID:       "invalid-ID", // ERROR: uppercase not allowed
    Name:     "Test",
    World:    "arkanthys",
    Domain:   "geography",
    Category: "location",
    Summary: loreengine.SummarySection{
        OneLiner:  "A test location",
        Paragraph: "This is a test entity",
    },
}

errs := loreengine.ValidateEntity(entity)
if len(errs) > 0 {
    for _, err := range errs {
        fmt.Printf("[%s] %s: %s\n", err.Code, err.Path, err.Message)
    }
}

// Output:
// [ERR_ID_INVALID] id: entity id 'invalid-ID' must match ^[a-z][a-z0-9-]*$
```

---

### ValidationError

Represents a single validation error.

```go
type ValidationError struct {
    Code    ErrorCode
    Message string
    Path    string
}
```

#### Fields

- `Code` - Machine-readable error code (see [Error Codes](#error-codes))
- `Message` - Human-readable error message
- `Path` - JSON path to the invalid field (e.g., `"canonical_facts[2].id"`)

---

### Error Codes

All validation error codes as constants:

#### General Errors

| Code | Description |
|------|-------------|
| `ErrIDEmpty` | Entity ID is required |
| `ErrIDInvalid` | Entity ID format invalid |
| `ErrNameEmpty` | Entity name is required |
| `ErrWorldEmpty` | Entity world is required |
| `ErrDomainEmpty` | Entity domain is required |
| `ErrCategoryEmpty` | Entity category is required |
| `ErrSummaryOneLinerEmpty` | Summary one_liner is required |
| `ErrSummaryParagraphEmpty` | Summary paragraph is required |

#### Fact Errors

| Code | Description |
|------|-------------|
| `ErrFactIDEmpty` | Fact ID is required |
| `ErrFactIDInvalid` | Fact ID format invalid |
| `ErrFactTextEmpty` | Fact text is required |
| `ErrFactIDDuplicate` | Fact ID is duplicated |

#### Conflict Errors

| Code | Description |
|------|-------------|
| `ErrConflictSourceEmpty` | Conflict source is required |
| `ErrConflictClaimEmpty` | Conflict claim is required |
| `ErrConflictReliabilityInvalid` | Invalid reliability level |

#### Timeline Errors

| Code | Description |
|------|-------------|
| `ErrTimelineEpochEmpty` | Timeline epoch is required |
| `ErrTimelineDescriptionEmpty` | Timeline description is required |

#### Relation Errors

| Code | Description |
|------|-------------|
| `ErrRelationLinkTypeEmpty` | Relation link type is required |
| `ErrRelationLinkIDEmpty` | Relation link ID is required |
| `ErrRelationLinkIDInvalid` | Relation link ID format invalid |
| `ErrRelationLinkRelationEmpty` | Relation link relation is required |
| `ErrRelationParentIDInvalid` | Parent ID format invalid |
| `ErrRelationChildIDInvalid` | Child ID format invalid |

#### Perspective Errors

| Code | Description |
|------|-------------|
| `ErrKnowledgeLevelInvalid` | Invalid knowledge level |
| `ErrPerspectiveRefersToUnknownFact` | Perspective references unknown fact ID |

#### Tag Errors

| Code | Description |
|------|-------------|
| `ErrTagInvalidFormat` | Tag format invalid (must match ID format) |

#### Notes Errors

| Code | Description |
|------|-------------|
| `ErrNotesEmpty` | Notes section exists but gm_only is empty |

---

## Normalization

### NormalizeEntity

Normalizes an entity for deterministic YAML serialization.

```go
func NormalizeEntity(e *Entity)
```

#### Parameters

- `e *Entity` - The entity to normalize (modified in-place; no-op if nil)

#### Transformations

1. **Nil slices → empty slices**: Converts `nil` to `[]` for Facts, Conflicts, Tags
2. **Nil maps → empty maps**: Converts `nil` to `map[string]PerspectiveOverride{}`
3. **Trim and dedupe**: Removes whitespace, empty strings, and duplicates from string slices
4. **Sort collections**: Deterministic sorting of facts, conflicts, tags, relations
5. **Remove empty perspectives**: Deletes perspective overrides with no meaningful data
6. **Collapse empty sections**: Sets Timeline, Relations, Perspectives to `nil` if empty (for `omitempty`)

#### Invariants

- **Optional pointer sections** (Timeline, Relations) are set to `nil` when empty, so YAML `omitempty` works correctly
- **Collections are sorted deterministically**: Same input always produces same output
- **Idempotent**: Calling `NormalizeEntity` multiple times produces the same result

#### Example

```go
entity := &loreengine.Entity{
    ID:   "test",
    Name: "Test Entity",
    // ... other required fields ...
    Tags: []string{"  alpha ", "beta", "alpha", "  "}, // Duplicates and whitespace
    Perspectives: map[string]loreengine.PerspectiveOverride{
        "npc-1": {}, // Empty perspective (will be removed)
    },
}

loreengine.NormalizeEntity(entity)

// After normalization:
// entity.Tags == []string{"alpha", "beta"} (sorted, deduped, trimmed)
// entity.Perspectives == nil (empty perspectives removed)
```

---

## Usage Examples

### Complete Workflow: Load, Validate, Normalize, Save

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
    // Load YAML file
    data, err := os.ReadFile("entities/threadscar.yaml")
    if err != nil {
        log.Fatalf("Failed to read file: %v", err)
    }

    // Unmarshal into Entity
    var entity loreengine.Entity
    if err := yaml.Unmarshal(data, &entity); err != nil {
        log.Fatalf("Failed to unmarshal: %v", err)
    }

    // Validate
    errs := loreengine.ValidateEntity(&entity)
    if len(errs) > 0 {
        fmt.Println("Validation errors:")
        for _, e := range errs {
            fmt.Printf("  [%s] %s: %s\n", e.Code, e.Path, e.Message)
        }
        os.Exit(1)
    }

    // Normalize for deterministic output
    loreengine.NormalizeEntity(&entity)

    // Marshal back to YAML
    output, err := yaml.Marshal(&entity)
    if err != nil {
        log.Fatalf("Failed to marshal: %v", err)
    }

    // Save normalized entity
    if err := os.WriteFile("entities/threadscar-normalized.yaml", output, 0644); err != nil {
        log.Fatalf("Failed to write: %v", err)
    }

    fmt.Println("Entity validated and normalized successfully!")
}
```

---

### Creating an Entity Programmatically

```go
entity := &loreengine.Entity{
    ID:       "ancient-temple",
    Name:     "The Ancient Temple of Kor",
    World:    "arkanthys",
    Domain:   "geography",
    Category: "location",
    Summary: loreengine.SummarySection{
        OneLiner:  "A forgotten temple housing ancient secrets",
        Paragraph: "Built millennia ago by a lost civilization, the Temple of Kor stands as a testament to architectural mastery and magical prowess.",
    },
    Facts: []loreengine.CanonicalFact{
        {
            ID:   "ancient-construction",
            Text: "The temple was built over 5000 years ago",
        },
        {
            ID:   "magical-wards",
            Text: "Powerful protective wards still function after millennia",
        },
    },
    Conflicts: []loreengine.ConflictingAccount{
        {
            Source:      "Scholar Varin's Treatise",
            Claim:       "The temple was built by elves",
            Reliability: loreengine.ReliabilityMedium,
        },
    },
    Tags: []string{"ancient", "magical", "ruins"},
}

// Validate before use
if errs := loreengine.ValidateEntity(entity); len(errs) > 0 {
    log.Fatalf("Invalid entity: %+v", errs)
}

// Normalize for serialization
loreengine.NormalizeEntity(entity)
```

---

### Checking Perspective Overrides

```go
// Load entity with perspective overrides
var entity loreengine.Entity
yaml.Unmarshal(data, &entity)

npcID := "elder-mira"
if persp, ok := entity.Perspectives[npcID]; ok {
    fmt.Printf("NPC %s knowledge level: %s\n", npcID, persp.KnowledgeLevel)
    fmt.Printf("Emotional coloring: %s\n", persp.EmotionalColoring)
    
    // Check which facts this NPC knows
    fmt.Println("Allowed truths:")
    for _, factID := range persp.AllowedTruths {
        // Find the fact text
        for _, fact := range entity.Facts {
            if fact.ID == factID {
                fmt.Printf("  - %s: %s\n", factID, fact.Text)
            }
        }
    }
}
```

---

## Best Practices

### 1. Always Validate Before Normalization

```go
// GOOD: Validate first, then normalize
errs := loreengine.ValidateEntity(entity)
if len(errs) > 0 {
    return fmt.Errorf("validation failed")
}
loreengine.NormalizeEntity(entity)

// BAD: Normalizing invalid entity may hide errors
loreengine.NormalizeEntity(entity) // Don't do this first!
```

### 2. Use Normalization Before Serialization

Always normalize entities before writing to YAML to ensure deterministic output and proper `omitempty` behavior.

```go
loreengine.NormalizeEntity(entity)
yaml.Marshal(entity) // Now safe for consistent output
```

### 3. Handle Validation Errors Gracefully

```go
errs := loreengine.ValidateEntity(entity)
if len(errs) > 0 {
    // Group errors by path for better UX
    for _, err := range errs {
        log.Printf("Validation error at %s: %s (code: %s)", 
            err.Path, err.Message, err.Code)
    }
}
```

### 4. Use Fact IDs for Perspective Control

```go
// GOOD: Reference fact IDs in perspectives
perspective := loreengine.PerspectiveOverride{
    KnowledgeLevel: loreengine.KnowledgePartial,
    AllowedTruths:  []string{"ancient-construction"}, // Valid fact ID
}

// BAD: Don't use fact text or non-existent IDs
perspective := loreengine.PerspectiveOverride{
    AllowedTruths: []string{"The temple is old"}, // Invalid! Use fact ID
}
```

### 5. Collapse Empty Sections

```go
// GOOD: Let normalization handle empty sections
entity.Timeline = &loreengine.TimelineSection{} // Empty
loreengine.NormalizeEntity(entity)
// entity.Timeline is now nil, so YAML omitempty works

// BAD: Don't leave empty non-nil pointers
entity.Timeline = &loreengine.TimelineSection{} // Won't be omitted in YAML!
```

### 6. Use Typed Enums

```go
// GOOD: Use constants
conflict.Reliability = loreengine.ReliabilityMedium

// BAD: Don't use strings directly (typo risk)
conflict.Reliability = "medum" // Typo! Will fail validation
```

---

## Performance Considerations

### Memory Allocation

- **Normalization allocates minimally**: Only when trimming/deduplicating strings
- **Validation is read-only**: No allocations except for error slice
- **Recommended for large datasets**: Validate once, normalize once before save

### Concurrency

- **Stateless functions**: `ValidateEntity` and `NormalizeEntity` have no shared state
- **Thread-safe for read**: Safe to call `ValidateEntity` concurrently on different entities
- **Normalization mutates in-place**: Do NOT normalize the same entity concurrently

```go
// SAFE: Concurrent validation
var wg sync.WaitGroup
for _, entity := range entities {
    wg.Add(1)
    go func(e *loreengine.Entity) {
        defer wg.Done()
        errs := loreengine.ValidateEntity(e) // Safe
        // ...
    }(entity)
}
wg.Wait()

// UNSAFE: Concurrent normalization of same entity
go loreengine.NormalizeEntity(entity) // BAD
go loreengine.NormalizeEntity(entity) // Race condition!
```

### Validation Complexity

- **O(n) validation**: Linear in entity size (facts + perspectives + relations)
- **Fact ID deduplication**: O(n) using internal string set
- **Sorting**: O(n log n) for collections during normalization

### Recommended Patterns

1. **Batch validation**: Validate all entities on load, cache results
2. **Normalize before save**: Only normalize when writing to disk
3. **Lazy perspective checks**: Only validate perspectives for active NPCs

---

## Testing

The `loreengine` package includes comprehensive tests:

- `entity_test.go` - Core validation and round-trip tests
- `normalize_test.go` - Normalization behavior
- `validate_test.go` - Validation rules
- `errors_test.go` - Error code coverage

### Running Tests

```bash
# Run all tests
devbox run go test ./internal/loreengine

# Run with coverage
devbox run go test -cover ./internal/loreengine

# Run specific test
devbox run go test ./internal/loreengine -run TestValidateRequiredFields
```

### Example Test Data

Test entities are located in `testdata/loreengine/`:

- `valid/threadscar.yaml` - Complete example entity
- `valid/arkanthys.yaml` - World entity example
- `invalid/missing_id.yaml` - Validation failure examples
- `invalid/duplicate_fact_ids.yaml` - Duplicate fact IDs

---

## Integration Points

### With NPC System

Lore entities can be injected into NPC context via perspective overrides:

```go
// Get NPC's allowed facts
persp := entity.Perspectives[npcID]
for _, factID := range persp.AllowedTruths {
    // Add fact to NPC prompt context
}

// Respect taboos
if contains(persp.Taboos, topic) {
    // NPC refuses to discuss this topic
}
```

### With Vector Store

Lore entities can be vectorized for semantic search:

```go
// Vectorize canonical facts
for _, fact := range entity.Facts {
    vector := embedText(fact.Text)
    vectorStore.Store(entity.ID, fact.ID, vector)
}

// Query by perspective
allowedFactIDs := entity.Perspectives[npcID].AllowedTruths
results := vectorStore.QueryWithFilter(query, allowedFactIDs)
```

### With Content Classifier

Lore entities influence context classification:

```go
// Check if conversation mentions lore entity
loreWeight := calculateLoreWeight(conversationText, entity)
if loreWeight > threshold {
    // Include entity facts in context window
}
```

---

## Version History

- **1.0** (January 2026) - Initial release with validation and normalization

---

## See Also

- [Lore Engine Overview](README.md) - Quickstart and tutorials
- [Schema Guide](schema-guide.md) - Detailed schema explanations
- [Examples](examples/) - Practical usage examples
- [AGENTS.md](../../AGENTS.md) - Project conventions and tooling
