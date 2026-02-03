package registry

import (
	"npc_service/internal/knowledge"

	"gopkg.in/yaml.v3"
)

// GetKnowledgeConfig extracts the NPCKnowledgeConfig from persona frontmatter.
// Returns nil if no knowledge config is present (NPC will use system defaults).
func GetKnowledgeConfig(p Persona) *knowledge.NPCKnowledgeConfig {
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
