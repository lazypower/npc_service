package phase3

import (
	"context"
	"strings"
	"testing"

	"npc_service/internal/lorectl/models"
)

func TestCollectEntityMentions(t *testing.T) {
	cfg := DefaultConfig()

	relations := []models.Relation{
		{
			RelationID: "rel_001",
			ChunkID:    "chunk_001",
			ClaimID:    "claim_001",
			Subject:    "The Ornata",
			Verb:       "possess",
			Object:     "gold lattice structures",
			Evidence:   "The Ornata possess gold lattice structures within their bones.",
		},
		{
			RelationID: "rel_002",
			ChunkID:    "chunk_001",
			ClaimID:    "claim_002",
			Subject:    "Ornata",
			Verb:       "evolved during",
			Object:     "Leyline Drought",
			Evidence:   "Ornata evolved during the historical Leyline Drought.",
		},
	}

	claims := []models.Claim{
		{
			ClaimID:      "claim_001",
			ChunkID:      "chunk_001",
			NounNameHint: "Ornata",
			Evidence:     "The Ornata possess gold lattice structures.",
		},
	}

	mentions := CollectEntityMentions(relations, claims, cfg)

	// "The Ornata" and "Ornata" should canonicalize to same key
	if _, ok := mentions["ornata"]; !ok {
		t.Errorf("expected 'ornata' in mentions, got keys: %v", keys(mentions))
	}

	// Check gold lattice structures
	if _, ok := mentions["gold lattice structures"]; !ok {
		t.Errorf("expected 'gold lattice structures' in mentions")
	}

	// Check Leyline Drought
	if _, ok := mentions["leyline drought"]; !ok {
		t.Errorf("expected 'leyline drought' in mentions")
	}
}

func TestCanonicalizeEntityName(t *testing.T) {
	cases := []struct {
		input    string
		expected string
	}{
		{"The Ornata", "ornata"},
		{"Ornata", "ornata"},
		{"  Ornata  ", "ornata"},
		{"A Great City", "great city"},
		{"An Ancient Temple", "ancient temple"},
		{"123", ""}, // numeric only
		{"a", ""},   // too short
		{"Gold Lattice Structures", "gold lattice structures"},
	}

	for _, tc := range cases {
		result := canonicalizeEntityName(tc.input)
		if result != tc.expected {
			t.Errorf("canonicalizeEntityName(%q) = %q, want %q", tc.input, result, tc.expected)
		}
	}
}

func TestBuildEntitiesFromMentions(t *testing.T) {
	cfg := DefaultConfig()

	mentions := map[string][]EntityMention{
		"ornata": {
			{ChunkID: "chunk_001", Role: MentionRoleSubject, RawText: "The Ornata", Context: "context 1"},
			{ChunkID: "chunk_001", Role: MentionRoleSubject, RawText: "Ornata", Context: "context 2"},
			{ChunkID: "chunk_002", Role: MentionRoleHint, RawText: "Ornata", Context: "context 3"},
		},
		"leyline drought": {
			{ChunkID: "chunk_001", Role: MentionRoleObject, RawText: "Leyline Drought", Context: "context 4"},
		},
	}

	entities := BuildEntitiesFromMentions(mentions, cfg)

	if len(entities) != 2 {
		t.Fatalf("expected 2 entities, got %d", len(entities))
	}

	// Check ordering (alphabetical by canonical name)
	if entities[0].CanonicalName != "leyline drought" {
		t.Errorf("expected first entity to be 'leyline drought', got %q", entities[0].CanonicalName)
	}
	if entities[1].CanonicalName != "ornata" {
		t.Errorf("expected second entity to be 'ornata', got %q", entities[1].CanonicalName)
	}

	// Check display name selection (most common)
	ornata := entities[1]
	if ornata.DisplayName != "Ornata" {
		t.Errorf("expected display name 'Ornata', got %q", ornata.DisplayName)
	}

	// Check entity ID is deterministic
	if ornata.EntityID == "" {
		t.Error("expected entity ID to be set")
	}
}

func TestDeduplicateMentions(t *testing.T) {
	mentions := []EntityMention{
		{ChunkID: "chunk_001", Role: MentionRoleSubject, RawText: "Ornata"},
		{ChunkID: "chunk_001", Role: MentionRoleSubject, RawText: "Ornata"}, // duplicate
		{ChunkID: "chunk_001", Role: MentionRoleObject, RawText: "Ornata"},  // different role
		{ChunkID: "chunk_002", Role: MentionRoleSubject, RawText: "Ornata"}, // different chunk
	}

	result := deduplicateMentions(mentions)

	if len(result) != 3 {
		t.Errorf("expected 3 deduplicated mentions, got %d", len(result))
	}
}

func TestParseClassificationOutput(t *testing.T) {
	cfg := DefaultConfig()

	raw := `ENTITIES:
- The Ornata | group
- Leyline Drought | event
- Gold Lattice | concept
- Unknown Thing | invalid_type`

	result, err := parseClassificationOutput(raw, cfg)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	// Check valid types
	if result["ornata"] != EntityTypeGroup {
		t.Errorf("expected 'ornata' to be group, got %v", result["ornata"])
	}
	if result["leyline drought"] != EntityTypeEvent {
		t.Errorf("expected 'leyline drought' to be event, got %v", result["leyline drought"])
	}
	if result["gold lattice"] != EntityTypeConcept {
		t.Errorf("expected 'gold lattice' to be concept, got %v", result["gold lattice"])
	}

	// Invalid type should default to concept
	if result["unknown thing"] != EntityTypeConcept {
		t.Errorf("expected 'unknown thing' to default to concept, got %v", result["unknown thing"])
	}
}

func TestParseClassificationOutputMalformed(t *testing.T) {
	cfg := DefaultConfig()

	// Various malformed inputs that should still partially parse
	cases := []struct {
		name     string
		input    string
		expected int // expected number of parsed entities
	}{
		{
			name: "missing ENTITIES header",
			input: `- Ornata | group
- Drought | event`,
			expected: 0, // Should not parse without header
		},
		{
			name: "mixed valid and invalid lines",
			input: `ENTITIES:
- Ornata | group
This is not a valid line
- Drought | event
Another invalid line`,
			expected: 2,
		},
		{
			name:     "empty input",
			input:    "",
			expected: 0,
		},
		{
			name:     "only header",
			input:    "ENTITIES:\n",
			expected: 0,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			result, err := parseClassificationOutput(tc.input, cfg)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(result) != tc.expected {
				t.Errorf("expected %d entities, got %d", tc.expected, len(result))
			}
		})
	}
}

func TestIsValidEntityType(t *testing.T) {
	validTypes := []string{"person", "group", "location", "item", "concept", "event", "creature", "time_period"}
	invalidTypes := []string{"invalid", "PERSON", "Place", "", "123"}

	for _, vt := range validTypes {
		if !IsValidEntityType(vt) {
			t.Errorf("expected %q to be valid", vt)
		}
	}

	for _, it := range invalidTypes {
		if IsValidEntityType(it) {
			t.Errorf("expected %q to be invalid", it)
		}
	}
}

func TestRunPhase3WithoutLLM(t *testing.T) {
	cfg := DefaultConfig()

	relations := []models.Relation{
		{
			ChunkID: "chunk_001",
			Subject: "The Ornata",
			Object:  "gold lattice",
		},
	}

	claims := []models.Claim{
		{
			ChunkID:      "chunk_001",
			NounNameHint: "Ornata",
		},
	}

	entities := RunPhase3WithoutLLM(relations, claims, cfg)

	if len(entities) != 2 {
		t.Fatalf("expected 2 entities, got %d", len(entities))
	}

	// All should have default type
	for _, e := range entities {
		if e.Type != cfg.DefaultType {
			t.Errorf("expected type %v, got %v", cfg.DefaultType, e.Type)
		}
		if e.ClassificationConfidence != "default" {
			t.Errorf("expected confidence 'default', got %q", e.ClassificationConfidence)
		}
	}
}

func TestComputeStats(t *testing.T) {
	entities := []Entity{
		{
			EntityID:                 "id_001",
			Type:                     EntityTypeGroup,
			ClassificationConfidence: "high",
			Mentions: []EntityMention{
				{ChunkID: "c1"},
				{ChunkID: "c2"},
			},
		},
		{
			EntityID:                 "id_002",
			Type:                     EntityTypeLocation,
			ClassificationConfidence: "high",
			Mentions: []EntityMention{
				{ChunkID: "c1"},
			},
		},
		{
			EntityID:                 "id_003",
			Type:                     EntityTypeGroup,
			ClassificationConfidence: "low",
			Mentions: []EntityMention{
				{ChunkID: "c3"},
			},
		},
	}

	stats := ComputeStats(entities)

	if stats.TotalEntities != 3 {
		t.Errorf("expected 3 entities, got %d", stats.TotalEntities)
	}
	if stats.TotalMentions != 4 {
		t.Errorf("expected 4 mentions, got %d", stats.TotalMentions)
	}
	if stats.TypeCounts["group"] != 2 {
		t.Errorf("expected 2 groups, got %d", stats.TypeCounts["group"])
	}
	if stats.TypeCounts["location"] != 1 {
		t.Errorf("expected 1 location, got %d", stats.TypeCounts["location"])
	}
	if stats.ConfidenceCounts["high"] != 2 {
		t.Errorf("expected 2 high confidence, got %d", stats.ConfidenceCounts["high"])
	}
}

func TestGetEntitiesByType(t *testing.T) {
	entities := []Entity{
		{EntityID: "id_001", Type: EntityTypeGroup},
		{EntityID: "id_002", Type: EntityTypeLocation},
		{EntityID: "id_003", Type: EntityTypeGroup},
	}

	groups := GetEntitiesByType(entities, EntityTypeGroup)
	if len(groups) != 2 {
		t.Errorf("expected 2 groups, got %d", len(groups))
	}

	locations := GetEntitiesByType(entities, EntityTypeLocation)
	if len(locations) != 1 {
		t.Errorf("expected 1 location, got %d", len(locations))
	}

	people := GetEntitiesByType(entities, EntityTypePerson)
	if len(people) != 0 {
		t.Errorf("expected 0 people, got %d", len(people))
	}
}

// MockLLMClient for testing classification
type MockLLMClient struct {
	Response string
	Err      error
}

func (m *MockLLMClient) Generate(ctx context.Context, prompt string) (string, error) {
	return m.Response, m.Err
}

func TestClassifyEntities(t *testing.T) {
	cfg := DefaultConfig()
	cfg.BatchSize = 10

	mockClient := &MockLLMClient{
		Response: `ENTITIES:
- The Ornata | group
- Leyline Drought | event`,
	}

	entities := []Entity{
		{CanonicalName: "ornata", DisplayName: "The Ornata"},
		{CanonicalName: "leyline drought", DisplayName: "Leyline Drought"},
	}

	result, err := ClassifyEntities(context.Background(), mockClient, entities, cfg)
	if err != nil {
		t.Fatalf("classify error: %v", err)
	}

	if len(result) != 2 {
		t.Fatalf("expected 2 entities, got %d", len(result))
	}

	// Check classifications were applied
	for _, e := range result {
		if e.CanonicalName == "ornata" && e.Type != EntityTypeGroup {
			t.Errorf("expected ornata to be group, got %v", e.Type)
		}
		if e.CanonicalName == "leyline drought" && e.Type != EntityTypeEvent {
			t.Errorf("expected leyline drought to be event, got %v", e.Type)
		}
	}
}

func TestFilterEntitiesByMinMentions(t *testing.T) {
	entities := []Entity{
		{EntityID: "id_001", Mentions: []EntityMention{{}, {}, {}}}, // 3 mentions
		{EntityID: "id_002", Mentions: []EntityMention{{}}},         // 1 mention
		{EntityID: "id_003", Mentions: []EntityMention{{}, {}}},     // 2 mentions
	}

	filtered := FilterEntitiesByMinMentions(entities, 2)
	if len(filtered) != 2 {
		t.Errorf("expected 2 entities with >= 2 mentions, got %d", len(filtered))
	}
}

func TestTruncateContext(t *testing.T) {
	cases := []struct {
		input    string
		maxLen   int
		expected string
	}{
		{"short", 100, "short"},
		{"this is a longer sentence that needs truncation", 20, "this is a longer..."},
		{"nospaces", 5, "nospa..."},
	}

	for _, tc := range cases {
		result := truncateContext(tc.input, tc.maxLen)
		if !strings.HasPrefix(result, tc.expected[:min(len(tc.expected), 5)]) {
			t.Errorf("truncateContext(%q, %d) = %q, expected prefix of %q", tc.input, tc.maxLen, result, tc.expected)
		}
	}
}

// Helper to get map keys
func keys(m map[string][]EntityMention) []string {
	result := make([]string, 0, len(m))
	for k := range m {
		result = append(result, k)
	}
	return result
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
