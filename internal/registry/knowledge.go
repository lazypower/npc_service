package registry

import (
	"fmt"

	"npc_service/internal/knowledge"

	"gopkg.in/yaml.v3"
)

// GetKnowledgeConfig extracts the NPCKnowledgeConfig from persona frontmatter.
// Returns nil if no knowledge config is present (NPC will use system defaults).
// The returned config is normalized to Schema v1 values.
// Use GetRawKnowledgeConfig + ValidateKnowledgeConfig if you need to validate
// before normalization (e.g., for API input validation).
func GetKnowledgeConfig(p Persona) *knowledge.NPCKnowledgeConfig {
	cfg := GetRawKnowledgeConfig(p)
	if cfg == nil {
		return nil
	}

	// Normalize to Schema v1 values
	cfg.Normalize()

	return cfg
}

// GetRawKnowledgeConfig extracts the NPCKnowledgeConfig without normalization.
// Use this when you need to validate the raw input before processing.
func GetRawKnowledgeConfig(p Persona) *knowledge.NPCKnowledgeConfig {
	kv, ok := p.Frontmatter["knowledge"]
	if !ok {
		return nil
	}

	// Marshal back to YAML and unmarshal into typed struct
	// This handles nested map[string]any -> struct conversion
	data, err := yaml.Marshal(kv)
	if err != nil {
		return nil
	}

	var cfg knowledge.NPCKnowledgeConfig
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil
	}

	return &cfg
}

// GetTags extracts tags from persona frontmatter.
// Returns empty slice if no tags are present.
func GetTags(p Persona) []string {
	tv, ok := p.Frontmatter["tags"]
	if !ok {
		return nil
	}

	// Handle []any from YAML parsing
	switch v := tv.(type) {
	case []any:
		tags := make([]string, 0, len(v))
		for _, item := range v {
			if s, ok := item.(string); ok {
				tags = append(tags, s)
			}
		}
		return tags
	case []string:
		return v
	default:
		return nil
	}
}

// ValidateKnowledgeConfig validates a knowledge config against Schema v1 rules.
// Returns nil if valid, or an error describing the validation failure.
func ValidateKnowledgeConfig(cfg *knowledge.NPCKnowledgeConfig) error {
	if cfg == nil {
		return nil // No config is valid (uses defaults)
	}

	// Validate default_level if specified
	if cfg.DefaultLevel != "" && !knowledge.ValidateTier(cfg.DefaultLevel) {
		return fmt.Errorf("invalid default_level: %q", cfg.DefaultLevel)
	}

	// Validate worldview if specified
	if cfg.Worldview != "" && !knowledge.ValidateWorldview(cfg.Worldview) {
		return fmt.Errorf("invalid worldview: %q", cfg.Worldview)
	}

	// Validate entity access entries
	for i, entity := range cfg.Entities {
		if entity.EntityID == "" {
			return fmt.Errorf("entities[%d]: entity_id is required", i)
		}
		if entity.Level == "" {
			return fmt.Errorf("entities[%d]: level is required for entity %q", i, entity.EntityID)
		}
		if !knowledge.ValidateTier(entity.Level) {
			return fmt.Errorf("entities[%d]: invalid level %q for entity %q", i, entity.Level, entity.EntityID)
		}
	}

	return nil
}

// ValidatePersonaBody validates that the persona body is non-empty.
func ValidatePersonaBody(body string) error {
	if body == "" {
		return fmt.Errorf("persona body must not be empty")
	}
	return nil
}
