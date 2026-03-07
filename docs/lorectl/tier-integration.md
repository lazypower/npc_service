# Knowledge Tier Integration

This document describes how knowledge tiers flow through the lorectl extraction pipeline from source documents to runtime entities.

## Overview

Knowledge tiers control which NPCs can access which facts. A fact marked as `insider` tier will only be available to NPCs with `insider` or higher access to that entity's domain.

Prior to schema version 0.5.0, all facts were exported as `public` tier. This document describes the tier propagation system introduced in 0.5.0.

## Pipeline Flow

```
┌─────────────────────┐
│   Lore Document     │  tier: insider (in YAML frontmatter)
│   (Markdown + FM)   │
└─────────┬───────────┘
          │
          ▼
┌─────────────────────┐
│   Phase 0: Chunk    │  DocumentTier: "insider" (in ChunkMetadata)
│   + Metadata        │
└─────────┬───────────┘
          │
          ▼
┌─────────────────────┐
│   Phase 1: Claims   │  Tier: "insider" (in each Claim)
│   Extraction        │
└─────────┬───────────┘
          │
          ▼
┌─────────────────────┐
│   Phase 2-5: Graph  │  Claims retain Tier through assembly
│   Assembly          │
└─────────┬───────────┘
          │
          ▼
┌─────────────────────┐
│   Export: Entities  │  _tier: "insider" (in CanonicalFact)
│   (YAML)            │
└─────────────────────┘
```

## Phase Details

### Metadata Extraction (Phase 0)

The `ExtractFrontmatter()` function parses YAML frontmatter from lore documents:

```go
type DocumentFrontmatter struct {
    ID       string   `yaml:"id"`
    Type     string   `yaml:"type"`
    Title    string   `yaml:"title"`
    Tier     string   `yaml:"tier"`
    World    string   `yaml:"world"`
    Timeline string   `yaml:"timeline"`
    Aliases  []string `yaml:"aliases"`
    Tags     []string `yaml:"tags"`
    Source   string   `yaml:"source"`
}
```

The tier is normalized to lowercase and validated. Invalid tiers default to `public`:

```go
func NormalizeTier(tier string) string {
    switch strings.ToLower(tier) {
    case "public", "private", "insider", "secret", "forbidden":
        return strings.ToLower(tier)
    case "rumors":
        return "private"  // Legacy alias
    default:
        return "public"   // Invalid → default
    }
}
```

### Chunk Metadata Binding

`RunPhase0WithMetadata()` copies frontmatter fields to `ChunkMetadata`:

```go
if rawMeta.Frontmatter != nil {
    meta.DocumentTier = rawMeta.Frontmatter.Tier
    meta.DocumentWorld = rawMeta.Frontmatter.World
    meta.DocumentTimeline = rawMeta.Frontmatter.Timeline
    // ... other fields
}
```

### Claim Propagation (Phase 1)

`parseClaimLine()` inherits tier/world/timeline from chunk metadata:

```go
var tier string
if chunkMeta != nil {
    tier = chunkMeta.DocumentTier
}
if tier == "" {
    tier = "public"
}

return models.Claim{
    // ...
    Tier:     tier,
    World:    chunkMeta.DocumentWorld,
    Timeline: chunkMeta.DocumentTimeline,
}
```

### Graph Assembly (Phases 2-5)

Claims retain their tier through:
- Deduplication (canonical claim keeps original tier)
- Conflict detection
- Entity linking
- Graph export

### Entity Export

The converter reads tier from claims when building facts:

```go
tier := claim.Tier
if tier == "" {
    tier = "public"
}

fact := CanonicalFact{
    ID:   factID,
    Text: claim.ClaimText,
    Tier: tier,
}
```

## Backwards Compatibility

### Documents Without Frontmatter

Documents without YAML frontmatter are fully supported:

1. `ExtractFrontmatter()` returns `nil`
2. `ChunkMetadata.DocumentTier` remains empty
3. Claims default to `tier: "public"`
4. Exported facts have `_tier: "public"`

This matches the pre-0.5.0 behavior exactly.

### Existing Workspaces

Existing workspace caches remain valid:
- Chunk IDs are content-based (unaffected by metadata)
- The `SchemaVersion` bump to 0.5.0 is informational
- Old workspace files can be read by new code

### Legacy Tier Aliases

The `rumors` tier is automatically converted to `private` for backwards compatibility with older documents.

## Schema Version History

| Version | Changes |
|---------|---------|
| 0.5.0 | Added DocumentTier, DocumentWorld, DocumentTimeline to ChunkMetadata; Added Tier, World, Timeline to Claim; Tier propagates to export |
| 0.4.2 | Added context windows for human interpretability |
| 0.4.1 | Added dual-pass metadata extraction |
| 0.3.0 | Initial stable schema |

## Testing

### Unit Tests

```go
// Frontmatter parsing
func TestExtractFrontmatter(t *testing.T)
func TestNormalizeTier(t *testing.T)

// Metadata with frontmatter
func TestExtractRawMetadataWithFrontmatter(t *testing.T)
func TestExtractRawMetadataWithoutFrontmatter(t *testing.T)
```

### Integration Tests

To verify tier propagation end-to-end:

1. Create a test document with `tier: insider`
2. Run lorectl extract
3. Verify claims have `Tier: "insider"`
4. Run lorectl export
5. Verify entity facts have `_tier: "insider"`

## Troubleshooting

### Tier Not Propagating

1. Check frontmatter syntax (must have `---` delimiters)
2. Verify tier value is valid (`public`, `private`, `insider`, `secret`, `forbidden`)
3. Check for YAML parsing errors in logs
4. Ensure Phase 0 ran with `RunPhase0WithMetadata` (not legacy `RunPhase0`)

### All Facts Show Public

This occurs when:
- Documents lack frontmatter (expected - defaults to public)
- Frontmatter has syntax errors (warning logged)
- Using legacy pipeline functions

### Mixed Tiers in Output

Each document should have ONE tier. If an entity has facts from multiple documents with different tiers, each fact retains its source document's tier.

## Future Work

- **Worldview filtering**: Use `DocumentWorld` to filter facts by world/setting
- **Timeline filtering**: Use `DocumentTimeline` for time-period-aware NPCs
- **Tier inference**: Automatically detect tier from content patterns
