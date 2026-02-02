package phase4

import (
	"testing"

	"npc_service/internal/lorectl/phase3"
)

func TestTokenJaccard(t *testing.T) {
	cases := []struct {
		a, b     string
		expected float64
		delta    float64
	}{
		{"the ornata", "ornata", 0.5, 0.01},
		{"gold lattice", "gold lattice structures", 0.666, 0.01},
		{"ornata", "ornata", 1.0, 0.01},
		{"completely different", "nothing similar", 0.0, 0.01},
		{"", "", 1.0, 0.01},
		{"word", "", 0.0, 0.01},
	}

	for _, tc := range cases {
		result := TokenJaccard(tc.a, tc.b)
		if result < tc.expected-tc.delta || result > tc.expected+tc.delta {
			t.Errorf("TokenJaccard(%q, %q) = %.3f, want %.3f", tc.a, tc.b, result, tc.expected)
		}
	}
}

func TestTrigramJaccard(t *testing.T) {
	cases := []struct {
		a, b  string
		minSim float64
	}{
		{"ornata", "ornata", 0.99},
		{"ornata", "ornate", 0.5}, // Similar spelling
		{"abc", "xyz", 0.0},
	}

	for _, tc := range cases {
		result := TrigramJaccard(tc.a, tc.b)
		if result < tc.minSim {
			t.Errorf("TrigramJaccard(%q, %q) = %.3f, want >= %.3f", tc.a, tc.b, result, tc.minSim)
		}
	}
}

func TestUnionFind(t *testing.T) {
	uf := NewUnionFind(5)

	// Initially all separate
	if uf.NumClusters() != 5 {
		t.Errorf("expected 5 clusters, got %d", uf.NumClusters())
	}

	// Union 0 and 1
	uf.Union(0, 1)
	if !uf.Connected(0, 1) {
		t.Error("expected 0 and 1 to be connected")
	}
	if uf.NumClusters() != 4 {
		t.Errorf("expected 4 clusters, got %d", uf.NumClusters())
	}

	// Union 2 and 3
	uf.Union(2, 3)
	if uf.NumClusters() != 3 {
		t.Errorf("expected 3 clusters, got %d", uf.NumClusters())
	}

	// Union 0 and 2 (merges two clusters)
	uf.Union(0, 2)
	if !uf.Connected(0, 3) {
		t.Error("expected 0 and 3 to be connected via transitivity")
	}
	if uf.NumClusters() != 2 {
		t.Errorf("expected 2 clusters, got %d", uf.NumClusters())
	}
}

func TestGetClusters(t *testing.T) {
	uf := NewUnionFind(4)
	uf.Union(0, 1)
	uf.Union(2, 3)

	clusters := uf.GetClusters()
	if len(clusters) != 2 {
		t.Fatalf("expected 2 clusters, got %d", len(clusters))
	}

	// Each cluster should have 2 elements
	for _, c := range clusters {
		if len(c) != 2 {
			t.Errorf("expected cluster size 2, got %d", len(c))
		}
	}
}

func TestClusterEntitiesBySimilarity(t *testing.T) {
	// Create entities with similar names
	entities := []phase3.Entity{
		{CanonicalName: "ornata"},
		{CanonicalName: "the ornata"},
		{CanonicalName: "leyline drought"},
		{CanonicalName: "gold lattice"},
	}

	similarityFunc := func(i, j int) float64 {
		return CombinedSimilarity(entities[i].CanonicalName, entities[j].CanonicalName, 0.6)
	}

	uf := ClusterEntitiesBySimilarity(len(entities), similarityFunc, 0.5)

	// "ornata" and "the ornata" should be clustered
	if !uf.Connected(0, 1) {
		t.Error("expected 'ornata' and 'the ornata' to be clustered")
	}

	// "leyline drought" should be separate
	if uf.Connected(0, 2) {
		t.Error("expected 'leyline drought' to be separate from ornata")
	}
}

func TestResolveWithoutEmbeddings(t *testing.T) {
	entities := []phase3.Entity{
		{
			EntityID:      "id_001",
			CanonicalName: "ornata",
			DisplayName:   "Ornata",
			Type:          phase3.EntityTypeGroup,
			Mentions: []phase3.EntityMention{
				{ChunkID: "chunk_001"},
				{ChunkID: "chunk_002"},
			},
		},
		{
			EntityID:      "id_002",
			CanonicalName: "the ornata",
			DisplayName:   "The Ornata",
			Type:          phase3.EntityTypeGroup,
			Mentions: []phase3.EntityMention{
				{ChunkID: "chunk_003"},
			},
		},
		{
			EntityID:      "id_003",
			CanonicalName: "leyline drought",
			DisplayName:   "Leyline Drought",
			Type:          phase3.EntityTypeEvent,
			Mentions: []phase3.EntityMention{
				{ChunkID: "chunk_001"},
			},
		},
	}

	cfg := DefaultConfig()
	cfg.WithinDocThreshold = 0.5 // Lower threshold to merge ornata variants

	resolved, stats := ResolveWithoutEmbeddings(entities, cfg)

	// Should merge ornata and the ornata
	if stats.ClustersMerged != 1 {
		t.Errorf("expected 1 cluster merged, got %d", stats.ClustersMerged)
	}

	// Should have 2 resolved entities
	if len(resolved) != 2 {
		t.Errorf("expected 2 resolved entities, got %d", len(resolved))
	}

	// Find the merged ornata entity
	var ornataResolved *ResolvedEntity
	for i := range resolved {
		if resolved[i].CanonicalName == "ornata" || resolved[i].CanonicalName == "the ornata" {
			ornataResolved = &resolved[i]
			break
		}
	}

	if ornataResolved == nil {
		t.Fatal("expected to find resolved ornata entity")
	}

	// Should have 3 total mentions (2 + 1)
	if ornataResolved.TotalMentions != 3 {
		t.Errorf("expected 3 total mentions, got %d", ornataResolved.TotalMentions)
	}

	// Should have one alias
	if len(ornataResolved.Aliases) != 1 {
		t.Errorf("expected 1 alias, got %d", len(ornataResolved.Aliases))
	}
}

func TestNormalizedEditDistance(t *testing.T) {
	cases := []struct {
		a, b     string
		maxDist  float64
	}{
		{"ornata", "ornata", 0.01},
		{"ornata", "ornate", 0.2},
		{"abc", "xyz", 1.0},
		{"", "", 0.01},
	}

	for _, tc := range cases {
		result := NormalizedEditDistance(tc.a, tc.b)
		if result > tc.maxDist {
			t.Errorf("NormalizedEditDistance(%q, %q) = %.3f, want <= %.3f", tc.a, tc.b, result, tc.maxDist)
		}
	}
}

func TestGetResolvedEntityByName(t *testing.T) {
	entities := []ResolvedEntity{
		{EntityID: "id_001", CanonicalName: "ornata"},
		{EntityID: "id_002", CanonicalName: "leyline drought"},
	}

	result := GetResolvedEntityByName(entities, "Ornata")
	if result == nil || result.EntityID != "id_001" {
		t.Error("expected to find ornata entity")
	}

	result = GetResolvedEntityByName(entities, "not found")
	if result != nil {
		t.Error("expected nil for not found entity")
	}
}

func TestGetResolvedEntitiesByType(t *testing.T) {
	entities := []ResolvedEntity{
		{EntityID: "id_001", Type: "group"},
		{EntityID: "id_002", Type: "event"},
		{EntityID: "id_003", Type: "group"},
	}

	groups := GetResolvedEntitiesByType(entities, "group")
	if len(groups) != 2 {
		t.Errorf("expected 2 groups, got %d", len(groups))
	}

	events := GetResolvedEntitiesByType(entities, "event")
	if len(events) != 1 {
		t.Errorf("expected 1 event, got %d", len(events))
	}
}

func TestFindMergedInto(t *testing.T) {
	entities := []ResolvedEntity{
		{
			EntityID:   "id_001",
			MergedFrom: []string{"id_002", "id_003"},
		},
		{
			EntityID:   "id_004",
			MergedFrom: nil,
		},
	}

	// Find by original ID
	result := FindMergedInto(entities, "id_002")
	if result == nil || result.EntityID != "id_001" {
		t.Error("expected to find entity that merged id_002")
	}

	// Find by canonical ID
	result = FindMergedInto(entities, "id_001")
	if result == nil || result.EntityID != "id_001" {
		t.Error("expected to find entity by its own ID")
	}

	// Not found
	result = FindMergedInto(entities, "id_999")
	if result != nil {
		t.Error("expected nil for not found")
	}
}

func TestComputeSummary(t *testing.T) {
	entities := []ResolvedEntity{
		{
			EntityID:   "id_001",
			Type:       "group",
			Aliases:    []string{"alias1", "alias2"},
			MergedFrom: []string{"id_002"},
		},
		{
			EntityID: "id_003",
			Type:     "event",
			Aliases:  nil,
		},
		{
			EntityID: "id_004",
			Type:     "group",
			Aliases:  []string{"alias3"},
		},
	}

	summary := ComputeSummary(entities)

	if summary.TotalResolved != 3 {
		t.Errorf("expected TotalResolved=3, got %d", summary.TotalResolved)
	}

	if summary.TotalMerged != 1 {
		t.Errorf("expected TotalMerged=1, got %d", summary.TotalMerged)
	}

	if summary.TypeDistribution["group"] != 2 {
		t.Errorf("expected 2 groups, got %d", summary.TypeDistribution["group"])
	}

	if summary.LargestCluster != 2 {
		t.Errorf("expected LargestCluster=2, got %d", summary.LargestCluster)
	}

	expectedAvgAliases := 3.0 / 3.0
	if summary.AverageAliases != expectedAvgAliases {
		t.Errorf("expected AverageAliases=%.2f, got %.2f", expectedAvgAliases, summary.AverageAliases)
	}
}

func TestGenerateRunID(t *testing.T) {
	id1 := GenerateRunID()
	id2 := GenerateRunID()

	if id1 == "" {
		t.Error("expected non-empty run ID")
	}

	// IDs should be different (though there's a tiny chance of collision)
	if id1 == id2 {
		t.Log("warning: generated IDs were identical (possible but unlikely)")
	}

	// Should contain timestamp format
	if len(id1) < 20 {
		t.Errorf("expected run ID longer than 20 chars, got %d", len(id1))
	}
}
