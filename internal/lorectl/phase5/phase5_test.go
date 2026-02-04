package phase5

import (
	"testing"

	"npc_service/internal/lorectl/models"
	"npc_service/internal/lorectl/phase4"
)

func TestNewEntityLinker(t *testing.T) {
	entities := []phase4.ResolvedEntity{
		{
			EntityID:      "e001",
			CanonicalName: "ornata",
			DisplayName:   "The Ornata",
			Type:          "group",
			Aliases:       []string{"Ornata people", "gold-lattice folk"},
		},
		{
			EntityID:      "e002",
			CanonicalName: "leyline drought",
			DisplayName:   "Leyline Drought",
			Type:          "event",
		},
	}

	linker := NewEntityLinker(entities)

	// Test canonical lookup
	e := linker.findEntity("ornata")
	if e == nil || e.EntityID != "e001" {
		t.Error("expected to find ornata by canonical name")
	}

	// Test display name lookup
	e = linker.findEntity("The Ornata")
	if e == nil || e.EntityID != "e001" {
		t.Error("expected to find ornata by display name")
	}

	// Test alias lookup
	e = linker.findEntity("Ornata people")
	if e == nil || e.EntityID != "e001" {
		t.Error("expected to find ornata by alias")
	}

	// Test case insensitivity
	e = linker.findEntity("LEYLINE DROUGHT")
	if e == nil || e.EntityID != "e002" {
		t.Error("expected to find leyline drought case-insensitively")
	}
}

func TestLinkClaims(t *testing.T) {
	entities := []phase4.ResolvedEntity{
		{
			EntityID:      "e001",
			CanonicalName: "ornata",
			DisplayName:   "The Ornata",
			Type:          "group",
		},
	}

	claims := []models.Claim{
		{
			ClaimID:      "c001",
			ClaimText:    "The Ornata possess gold lattice structures",
			NounNameHint: "Ornata",
		},
		{
			ClaimID:   "c002",
			ClaimText: "Something unrelated to known entities",
		},
	}

	linker := NewEntityLinker(entities)
	links := linker.LinkClaims(claims)

	// Should have at least one link from c001 to e001
	hasLink := false
	for _, link := range links {
		if link.ClaimID == "c001" && link.EntityID == "e001" {
			hasLink = true
			break
		}
	}
	if !hasLink {
		t.Error("expected link from c001 to e001")
	}
}

func TestLinkRelations(t *testing.T) {
	entities := []phase4.ResolvedEntity{
		{
			EntityID:      "e001",
			CanonicalName: "ornata",
			DisplayName:   "The Ornata",
			Type:          "group",
		},
		{
			EntityID:      "e002",
			CanonicalName: "gold lattice",
			DisplayName:   "Gold Lattice",
			Type:          "item",
		},
	}

	relations := []models.Relation{
		{
			RelationID: "r001",
			ClaimID:    "c001",
			Subject:    "The Ornata",
			Object:     "gold lattice",
			Verb:       "possess",
		},
	}

	linker := NewEntityLinker(entities)
	links := linker.LinkRelations(relations)

	// Should have links for subject and object
	hasSubject := false
	hasObject := false
	for _, link := range links {
		if link.EntityID == "e001" && link.Role == "subject" {
			hasSubject = true
		}
		if link.EntityID == "e002" && link.Role == "object" {
			hasObject = true
		}
	}

	if !hasSubject {
		t.Error("expected subject link to ornata")
	}
	if !hasObject {
		t.Error("expected object link to gold lattice")
	}
}

func TestDeriveEntityRelations(t *testing.T) {
	entities := []phase4.ResolvedEntity{
		{EntityID: "e001", CanonicalName: "ornata"},
		{EntityID: "e002", CanonicalName: "gold lattice"},
	}

	relations := []models.Relation{
		{
			RelationID: "r001",
			ClaimID:    "c001",
			Subject:    "ornata",
			Object:     "gold lattice",
			Verb:       "possess",
		},
	}

	linker := NewEntityLinker(entities)
	links := linker.LinkRelations(relations)
	linkIndex := BuildLinkIndex(links)

	entityRels := linker.DeriveEntityRelations(relations, linkIndex)

	if len(entityRels) == 0 {
		t.Fatal("expected at least one entity relation")
	}

	// Find the derived relation
	found := false
	for _, rel := range entityRels {
		if rel.SourceEntityID == "e001" && rel.TargetEntityID == "e002" && rel.RelationType == "possess" {
			found = true
			break
		}
	}
	if !found {
		t.Error("expected entity relation from ornata to gold lattice")
	}
}

func TestBuildLinkIndex(t *testing.T) {
	links := []EntityLink{
		{ClaimID: "c001", EntityID: "e001", Role: "subject"},
		{ClaimID: "c001", EntityID: "e002", Role: "object"},
		{ClaimID: "c002", EntityID: "e001", Role: "mention"},
	}

	index := BuildLinkIndex(links)

	if len(index["c001"]) != 2 {
		t.Errorf("expected 2 links for c001, got %d", len(index["c001"]))
	}
	if len(index["c002"]) != 1 {
		t.Errorf("expected 1 link for c002, got %d", len(index["c002"]))
	}
}

func TestBuildEntityRefIndex(t *testing.T) {
	links := []EntityLink{
		{ClaimID: "c001", EntityID: "e001", Role: "subject"},
		{ClaimID: "c002", EntityID: "e001", Role: "mention"},
		{ClaimID: "c001", EntityID: "e002", Role: "object"},
	}

	index := BuildEntityRefIndex(links)

	if len(index["e001"]) != 2 {
		t.Errorf("expected 2 claim refs for e001, got %d", len(index["e001"]))
	}
	if len(index["e002"]) != 1 {
		t.Errorf("expected 1 claim ref for e002, got %d", len(index["e002"]))
	}
}

func TestRunPhase5(t *testing.T) {
	entities := []phase4.ResolvedEntity{
		{
			EntityID:      "e001",
			CanonicalName: "ornata",
			DisplayName:   "The Ornata",
			Type:          "group",
		},
		{
			EntityID:      "e002",
			CanonicalName: "gold lattice",
			DisplayName:   "Gold Lattice",
			Type:          "item",
		},
	}

	claims := []models.Claim{
		{
			ClaimID:      "c001",
			ClaimText:    "The Ornata possess gold lattice structures",
			NounNameHint: "Ornata",
			Evidence:     "gold lattice structures within their bones",
		},
		{
			ClaimID:   "c002",
			ClaimText: "The gold lattice is rare",
			Evidence:  "rare mineral formations",
		},
	}

	relations := []models.Relation{
		{
			RelationID: "r001",
			ClaimID:    "c001",
			Subject:    "The Ornata",
			Object:     "gold lattice",
			Verb:       "possess",
		},
	}

	cfg := DefaultConfig()
	kg, stats, err := RunPhase5(entities, claims, relations, cfg)
	if err != nil {
		t.Fatalf("RunPhase5 failed: %v", err)
	}

	// Check stats
	if stats.InputEntities != 2 {
		t.Errorf("expected 2 input entities, got %d", stats.InputEntities)
	}
	if stats.InputClaims != 2 {
		t.Errorf("expected 2 input claims, got %d", stats.InputClaims)
	}

	// Check knowledge graph
	if len(kg.Entities) != 2 {
		t.Errorf("expected 2 entities in graph, got %d", len(kg.Entities))
	}
	if len(kg.Claims) != 2 {
		t.Errorf("expected 2 claims in graph, got %d", len(kg.Claims))
	}

	// Check entity links exist
	if len(kg.EntityLinks) == 0 {
		t.Error("expected entity links")
	}
}

func TestKnowledgeGraphQueries(t *testing.T) {
	entities := []phase4.ResolvedEntity{
		{
			EntityID:      "e001",
			CanonicalName: "ornata",
			DisplayName:   "The Ornata",
			Type:          "group",
		},
		{
			EntityID:      "e002",
			CanonicalName: "beshat",
			DisplayName:   "The Beshat",
			Type:          "group",
		},
	}

	claims := []models.Claim{
		{
			ClaimID:      "c001",
			ClaimText:    "The Ornata exist",
			NounNameHint: "Ornata",
		},
		{
			ClaimID:      "c002",
			ClaimText:    "The Beshat are ironworkers",
			NounNameHint: "Beshat",
		},
	}

	cfg := DefaultConfig()
	kg, _, _ := RunPhase5(entities, claims, nil, cfg)

	// Test GetEntityByID
	e := kg.GetEntityByID("e001")
	if e == nil || e.CanonicalName != "ornata" {
		t.Error("GetEntityByID failed")
	}

	// Test GetEntityByName
	e = kg.GetEntityByName("Ornata")
	if e == nil || e.EntityID != "e001" {
		t.Error("GetEntityByName failed")
	}

	// Test GetEntitiesByType
	groups := kg.GetEntitiesByType("group")
	if len(groups) != 2 {
		t.Errorf("expected 2 groups, got %d", len(groups))
	}
}

func TestNormalizeForMatching(t *testing.T) {
	cases := []struct {
		input    string
		expected string
	}{
		{"The Ornata", "ornata"},
		{"A Dragon", "dragon"},
		{"An Ancient One", "ancient one"},
		{"  GOLD LATTICE  ", "gold lattice"},
	}

	for _, tc := range cases {
		result := normalizeForMatching(tc.input)
		if result != tc.expected {
			t.Errorf("normalizeForMatching(%q) = %q, want %q", tc.input, result, tc.expected)
		}
	}
}

func TestGenerateRunID(t *testing.T) {
	id1 := GenerateRunID()
	id2 := GenerateRunID()

	if id1 == "" {
		t.Error("expected non-empty run ID")
	}

	// IDs should generally be different
	if id1 == id2 {
		t.Log("warning: generated IDs were identical (possible but unlikely)")
	}

	// Should contain timestamp format
	if len(id1) < 20 {
		t.Errorf("expected run ID longer than 20 chars, got %d", len(id1))
	}
}

func TestExtendedStats(t *testing.T) {
	entities := []phase4.ResolvedEntity{
		{EntityID: "e001", CanonicalName: "ornata", Type: "group"},
		{EntityID: "e002", CanonicalName: "beshat", Type: "group"},
		{EntityID: "e003", CanonicalName: "leyline", Type: "concept"},
	}

	claims := []models.Claim{
		{ClaimID: "c001", ClaimText: "The Ornata exist", NounNameHint: "Ornata"},
	}

	cfg := DefaultConfig()
	kg, _, _ := RunPhase5(entities, claims, nil, cfg)

	stats := kg.ExtendedStats

	if stats.TotalEntities != 3 {
		t.Errorf("expected 3 total entities, got %d", stats.TotalEntities)
	}

	if stats.EntityTypes["group"] != 2 {
		t.Errorf("expected 2 groups, got %d", stats.EntityTypes["group"])
	}

	if stats.EntityTypes["concept"] != 1 {
		t.Errorf("expected 1 concept, got %d", stats.EntityTypes["concept"])
	}
}

func TestDefaultConfig(t *testing.T) {
	cfg := DefaultConfig()

	if !cfg.DeduplicationEnabled {
		t.Error("expected deduplication enabled by default")
	}
	if !cfg.ConflictDetectionEnabled {
		t.Error("expected conflict detection enabled by default")
	}
	if cfg.ClaimSimilarityThreshold != 0.92 {
		t.Errorf("expected threshold 0.92, got %f", cfg.ClaimSimilarityThreshold)
	}
	if len(cfg.ExportFormats) != 4 {
		t.Errorf("expected 4 default export formats, got %d", len(cfg.ExportFormats))
	}
}
