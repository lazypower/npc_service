# Knowledge Graph Behavior Harness

A qualitative evaluation tool for testing the router's knowledge lookup behavior.

**This is not a test suite.** It's an exploration harness that shows you how the system behaves so you can make judgment calls about quality.

## What It Tests

1. **Lookup behavior** - Given a term, what entities surface? Order matters.
2. **Recall vs noise** - Does lexical matching pull junk? Miss obvious anchors?
3. **Narrative usability** - If an NPC asked this, would the results feel right?

## Setup

### 1. Generate test data from lorectl

```bash
# From the repo root, export your knowledge graph
lorectl export loreengine --output test/integration/knowledge/data/entities

# Or symlink an existing export
ln -s /path/to/your/workspace/entities test/integration/knowledge/data/entities
```

### 2. Run the harness

```bash
# From repo root
go run ./test/integration/knowledge

# Or with a custom queries file
go run ./test/integration/knowledge --queries custom-scenarios.yaml

# Run a single scenario
go run ./test/integration/knowledge --scenario beshat_identity
```

## Output

The harness prints each scenario with:
- The query and context
- Entities found (ranked)
- Facts surfaced (top N)
- Your evaluation notes as checkboxes

You read, you judge, you learn.

## Adding Scenarios

Edit `queries.yaml`. Each scenario has:

```yaml
- name: unique_identifier
  context: "Narrative framing - who's asking, why"
  query: "The actual search term or question"
  expected_notes:
    - observation to check for
    - another thing to look for
```

## Regenerating After Lore Changes

```bash
# Re-run lorectl on your documents
lorectl build /path/to/lore/

# Re-export to test data
lorectl export loreengine --output test/integration/knowledge/data/entities

# Re-run harness
go run ./test/integration/knowledge
```

## File Structure

```
test/integration/knowledge/
├── README.md         # This file
├── main.go           # The harness
├── queries.yaml      # Behavior scenarios
├── .gitignore        # Ignores data/
└── data/             # YOUR TEST DATA (gitignored)
    └── entities/     # Entity YAML files from lorectl export
```

The `data/` directory is gitignored. Template is committed, test data is not.
