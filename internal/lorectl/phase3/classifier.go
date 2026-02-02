package phase3

import (
	"context"
	"fmt"
	"regexp"
	"strings"
)

// LLMClient interface for dependency injection
type LLMClient interface {
	Generate(ctx context.Context, prompt string) (string, error)
}

// Phase3Prompt is the entity classification prompt template
const Phase3Prompt = `You are an entity classifier for a fantasy worldbuilding knowledge base.

Given a list of entity mentions and their surrounding context, classify each entity into exactly one type.

Allowed types: %s

Rules:
- Output ONLY the classification, no explanations
- If uncertain between types, prefer the more specific type
- If truly uncertain, use "concept" as fallback
- Each entity appears once in output

Output format:
ENTITIES:
- <entity_name> | <type>
- <entity_name> | <type>

---
Context snippets from source:
%s

Entities to classify:
%s

Classify each entity now.`

// ClassifyEntities uses LLM to classify entity types
func ClassifyEntities(ctx context.Context, client LLMClient, entities []Entity, cfg Config) ([]Entity, error) {
	if len(entities) == 0 {
		return entities, nil
	}

	if cfg.SkipClassify {
		// Mark all as default type with low confidence
		for i := range entities {
			entities[i].Type = cfg.DefaultType
			entities[i].ClassificationConfidence = "skipped"
		}
		return entities, nil
	}

	// Process in batches
	batchSize := cfg.BatchSize
	if batchSize <= 0 {
		batchSize = 50
	}

	result := make([]Entity, len(entities))
	copy(result, entities)

	for start := 0; start < len(entities); start += batchSize {
		end := start + batchSize
		if end > len(entities) {
			end = len(entities)
		}

		batch := entities[start:end]
		classifications, err := classifyBatch(ctx, client, batch, cfg)
		if err != nil {
			return nil, fmt.Errorf("classify batch %d-%d: %w", start, end, err)
		}

		// Apply classifications to result
		for i, e := range batch {
			canonical := e.CanonicalName
			if classType, ok := classifications[canonical]; ok {
				result[start+i].Type = classType
				result[start+i].ClassificationConfidence = "high"
			} else {
				// Entity not in LLM response - use default
				result[start+i].Type = cfg.DefaultType
				result[start+i].ClassificationConfidence = "low"
			}
		}
	}

	return result, nil
}

// classifyBatch classifies a batch of entities via single LLM call
func classifyBatch(ctx context.Context, client LLMClient, entities []Entity, cfg Config) (map[string]EntityType, error) {
	// Build prompt components
	typesStr := buildTypesString(cfg.EntityTypes)
	contextStr := buildContextString(entities)
	entitiesStr := buildEntitiesString(entities)

	prompt := fmt.Sprintf(Phase3Prompt, typesStr, contextStr, entitiesStr)

	raw, err := client.Generate(ctx, prompt)
	if err != nil {
		return nil, fmt.Errorf("LLM generate: %w", err)
	}

	classifications, err := parseClassificationOutput(raw, cfg)
	if err != nil {
		return nil, OutputError{Err: fmt.Errorf("parse output: %w", err)}
	}

	return classifications, nil
}

// buildTypesString creates comma-separated type list
func buildTypesString(types []EntityType) string {
	strs := make([]string, len(types))
	for i, t := range types {
		strs[i] = string(t)
	}
	return strings.Join(strs, ", ")
}

// buildContextString creates context snippet section
func buildContextString(entities []Entity) string {
	var lines []string
	seen := make(map[string]struct{})

	for _, e := range entities {
		for _, snippet := range e.ContextSnippets {
			if _, exists := seen[snippet]; exists {
				continue
			}
			seen[snippet] = struct{}{}
			lines = append(lines, fmt.Sprintf("- %s", snippet))
			if len(lines) >= 20 { // Limit total context
				break
			}
		}
		if len(lines) >= 20 {
			break
		}
	}

	if len(lines) == 0 {
		return "(no context available)"
	}

	return strings.Join(lines, "\n")
}

// buildEntitiesString creates entity list for prompt
func buildEntitiesString(entities []Entity) string {
	var lines []string
	for _, e := range entities {
		lines = append(lines, fmt.Sprintf("- %s", e.DisplayName))
	}
	return strings.Join(lines, "\n")
}

// entityLineRegex matches "- entity_name | type" format
var entityLineRegex = regexp.MustCompile(`^-\s*(.+?)\s*\|\s*(\w+)\s*$`)

// parseClassificationOutput extracts entity->type mappings from LLM response
func parseClassificationOutput(raw string, cfg Config) (map[string]EntityType, error) {
	lines := strings.Split(raw, "\n")
	result := make(map[string]EntityType)

	inEntities := false
	for _, line := range lines {
		line = strings.TrimSpace(line)

		if line == "ENTITIES:" {
			inEntities = true
			continue
		}

		if !inEntities {
			continue
		}

		// Stop on next section marker
		if strings.HasSuffix(line, ":") && line != "ENTITIES:" {
			break
		}

		// Skip empty lines
		if line == "" {
			continue
		}

		// Parse "- entity | type" format
		matches := entityLineRegex.FindStringSubmatch(line)
		if matches == nil {
			continue // Skip malformed lines
		}

		entityName := strings.TrimSpace(matches[1])
		typeStr := strings.ToLower(strings.TrimSpace(matches[2]))

		// Validate type
		var entityType EntityType
		if IsValidEntityType(typeStr) {
			entityType = EntityType(typeStr)
		} else {
			entityType = cfg.DefaultType
		}

		// Store by canonical name for matching
		canonical := canonicalizeEntityName(entityName)
		if canonical != "" {
			result[canonical] = entityType
		}
	}

	return result, nil
}

// ClassifyWithoutLLM assigns default type to all entities
// Useful for testing or when LLM is unavailable
func ClassifyWithoutLLM(entities []Entity, defaultType EntityType) []Entity {
	result := make([]Entity, len(entities))
	for i, e := range entities {
		result[i] = e
		result[i].Type = defaultType
		result[i].ClassificationConfidence = "default"
	}
	return result
}
