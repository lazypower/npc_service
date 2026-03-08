package graph

import (
	"encoding/json"
	"strings"
	"testing"

	"npc_service/internal/lorectl/models"
)

func TestNewGraph(t *testing.T) {
	g := NewGraph("doc1")

	if g.DocID != "doc1" {
		t.Errorf("DocID = %q, want %q", g.DocID, "doc1")
	}
	if g.Claims == nil {
		t.Error("Claims should not be nil")
	}
	if g.Relations == nil {
		t.Error("Relations should not be nil")
	}
}

func TestGraph_AddClaim(t *testing.T) {
	g := NewGraph("doc1")

	claim := models.Claim{
		ClaimID:   "claim1",
		ClaimText: "Test claim",
		Evidence:  "Test evidence",
	}

	g.AddClaim(claim)

	if len(g.Claims) != 1 {
		t.Errorf("Claims count = %d, want 1", len(g.Claims))
	}

	node := g.Claims["claim1"]
	if node == nil {
		t.Fatal("Claim not found in graph")
	}
	if node.ClaimText != "Test claim" {
		t.Errorf("ClaimText = %q, want %q", node.ClaimText, "Test claim")
	}
}

func TestGraph_AddRelation(t *testing.T) {
	g := NewGraph("doc1")

	// Add claims first
	g.AddClaim(models.Claim{ClaimID: "claim1", ClaimText: "Claim 1"})
	g.AddClaim(models.Claim{ClaimID: "claim2", ClaimText: "Claim 2"})

	rel := models.Relation{
		RelationID: "rel1",
		Verb:       "causes",
	}

	g.AddRelation(rel, "claim1", "claim2", "->")

	if len(g.Relations) != 1 {
		t.Errorf("Relations count = %d, want 1", len(g.Relations))
	}

	edge := g.Relations["rel1"]
	if edge == nil {
		t.Fatal("Relation not found in graph")
	}
	if edge.SourceClaimID != "claim1" {
		t.Errorf("SourceClaimID = %q, want %q", edge.SourceClaimID, "claim1")
	}
	if edge.TargetClaimID != "claim2" {
		t.Errorf("TargetClaimID = %q, want %q", edge.TargetClaimID, "claim2")
	}

	// Check adjacency
	source := g.Claims["claim1"]
	if len(source.OutgoingRelations) != 1 {
		t.Errorf("OutgoingRelations count = %d, want 1", len(source.OutgoingRelations))
	}

	target := g.Claims["claim2"]
	if len(target.IncomingRelations) != 1 {
		t.Errorf("IncomingRelations count = %d, want 1", len(target.IncomingRelations))
	}
}

func TestGraph_ComputeStats(t *testing.T) {
	g := NewGraph("doc1")

	// Add connected claims
	g.AddClaim(models.Claim{ClaimID: "c1"})
	g.AddClaim(models.Claim{ClaimID: "c2"})
	g.AddClaim(models.Claim{ClaimID: "c3"}) // orphan

	g.AddRelation(models.Relation{RelationID: "r1"}, "c1", "c2", "->")

	g.ComputeStats()

	if g.Stats.TotalClaims != 3 {
		t.Errorf("TotalClaims = %d, want 3", g.Stats.TotalClaims)
	}
	if g.Stats.TotalRelations != 1 {
		t.Errorf("TotalRelations = %d, want 1", g.Stats.TotalRelations)
	}
	if g.Stats.OrphanClaims != 1 {
		t.Errorf("OrphanClaims = %d, want 1", g.Stats.OrphanClaims)
	}
	if g.Stats.ConnectedComponents != 2 {
		t.Errorf("ConnectedComponents = %d, want 2", g.Stats.ConnectedComponents)
	}
}

func TestDeduplicateClaims(t *testing.T) {
	claims := []models.Claim{
		{ClaimID: "c1", ClaimText: "The quick brown fox jumps over the lazy dog", Evidence: "Evidence about the fox"},
		{ClaimID: "c2", ClaimText: "The quick brown fox jumps over lazy dog", Evidence: "Evidence about the fox"}, // similar
		{ClaimID: "c3", ClaimText: "Completely different claim about cats", Evidence: "Cat evidence"},
	}

	cfg := DefaultAssemblyConfig()
	deduped, duplicateMap := DeduplicateClaims(claims, cfg)

	if len(deduped) != 2 {
		t.Errorf("Deduped count = %d, want 2", len(deduped))
	}

	if len(duplicateMap) != 1 {
		t.Errorf("DuplicateMap count = %d, want 1", len(duplicateMap))
	}

	// c2 should be a duplicate of c1
	if canonical, ok := duplicateMap["c2"]; !ok || canonical != "c1" {
		t.Errorf("c2 should be duplicate of c1, got %v", duplicateMap)
	}
}

func TestDeduplicateClaims_Disabled(t *testing.T) {
	claims := []models.Claim{
		{ClaimID: "c1", ClaimText: "Same text", Evidence: "Same evidence"},
		{ClaimID: "c2", ClaimText: "Same text", Evidence: "Same evidence"},
	}

	cfg := DefaultAssemblyConfig()
	cfg.DeduplicationEnabled = false

	deduped, duplicateMap := DeduplicateClaims(claims, cfg)

	if len(deduped) != 2 {
		t.Errorf("Should not dedupe when disabled, got %d", len(deduped))
	}
	if len(duplicateMap) != 0 {
		t.Errorf("DuplicateMap should be empty when disabled")
	}
}

func TestDetectConflicts(t *testing.T) {
	claims := []models.Claim{
		{ClaimID: "c1", ClaimText: "The sky is blue", NounNameHint: "sky"},
		{ClaimID: "c2", ClaimText: "The sky is not blue", NounNameHint: "sky"}, // conflict
		{ClaimID: "c3", ClaimText: "The grass is green", NounNameHint: "grass"},
	}

	cfg := DefaultAssemblyConfig()
	conflicts := DetectConflicts(claims, cfg)

	if len(conflicts) != 1 {
		t.Errorf("Conflicts count = %d, want 1", len(conflicts))
	}

	if len(conflicts) > 0 {
		if len(conflicts[0].ClaimIDs) != 2 {
			t.Errorf("Conflict should have 2 claims, got %d", len(conflicts[0].ClaimIDs))
		}
	}
}

func TestDetectConflicts_NoConflicts(t *testing.T) {
	claims := []models.Claim{
		{ClaimID: "c1", ClaimText: "The sky is blue", NounNameHint: "sky"},
		{ClaimID: "c2", ClaimText: "The grass is green", NounNameHint: "grass"},
	}

	cfg := DefaultAssemblyConfig()
	conflicts := DetectConflicts(claims, cfg)

	if len(conflicts) != 0 {
		t.Errorf("Expected no conflicts, got %d", len(conflicts))
	}
}

func TestAssembler_Assemble(t *testing.T) {
	claims := []models.Claim{
		{ClaimID: "c1", ClaimText: "Ornata possess humanoid bodies", Evidence: "ornata possess humanoid bodies"},
		{ClaimID: "c2", ClaimText: "Humanoid bodies channel arcane energy", Evidence: "humanoid bodies channel arcane energy"},
	}

	relations := []models.Relation{
		{RelationID: "r1", ClaimID: "c1", Subject: "ornata", Verb: "possess", Object: "humanoid bodies"},
	}

	cfg := DefaultAssemblyConfig()
	cfg.RecomputeIDs = false
	cfg.DeduplicationEnabled = false
	cfg.ConflictDetectionEnabled = false

	assembler := NewAssembler(cfg)
	g := assembler.Assemble("doc1", claims, relations)

	if g.DocID != "doc1" {
		t.Errorf("DocID = %q, want %q", g.DocID, "doc1")
	}

	if len(g.Claims) != 2 {
		t.Errorf("Claims count = %d, want 2", len(g.Claims))
	}

	// "humanoid bodies" appears in c2's text, so r1 should link c1 → c2
	if len(g.Relations) != 1 {
		t.Errorf("Relations count = %d, want 1", len(g.Relations))
	}
}

func TestAssembler_EntityResolution(t *testing.T) {
	claims := []models.Claim{
		{ClaimID: "c1", ClaimText: "Greybrim Station is a caravan waystation", Evidence: "greybrim station is a caravan waystation"},
		{ClaimID: "c2", ClaimText: "Greybrim Station lies south of the Goldwound Mountains", Evidence: "greybrim station lies south of the goldwound mountains"},
		{ClaimID: "c3", ClaimText: "The Goldwound Mountains are rich in ore", Evidence: "the goldwound mountains are rich in ore"},
	}

	relations := []models.Relation{
		{RelationID: "r1", ClaimID: "c1", Subject: "greybrim station", Verb: "is", Object: "a caravan waystation"},
		{RelationID: "r2", ClaimID: "c2", Subject: "greybrim station", Verb: "lies south of", Object: "the goldwound mountains"},
	}

	cfg := DefaultAssemblyConfig()
	cfg.RecomputeIDs = false // keep original IDs for test clarity
	cfg.DeduplicationEnabled = false
	cfg.ConflictDetectionEnabled = false

	assembler := NewAssembler(cfg)
	g := assembler.Assemble("doc1", claims, relations)

	// r1: Object "a caravan waystation" doesn't match c2/c3 directly, but Subject
	//     "greybrim station" is shared with r2's source (c2), so r1 links c1→c2.
	// r2: Object "the goldwound mountains" substring-matches c3.
	if len(g.Relations) != 2 {
		t.Fatalf("expected 2 relations, got %d", len(g.Relations))
	}

	var r2 *RelationEdge
	for _, edge := range g.Relations {
		if edge.Verb == "lies south of" {
			r2 = edge
		}
	}
	if r2 == nil {
		t.Fatal("relation r2 not found in graph")
	}
	if r2.SourceClaimID != "c2" {
		t.Errorf("r2 source = %q, want c2", r2.SourceClaimID)
	}
	if r2.TargetClaimID != "c3" {
		t.Errorf("r2 target = %q, want c3 (goldwound mountains claim)", r2.TargetClaimID)
	}
}

func TestAssembler_NoRecomputeIDs(t *testing.T) {
	claims := []models.Claim{
		{ClaimID: "original-id", ClaimText: "Test claim", Evidence: "Test evidence"},
	}

	cfg := DefaultAssemblyConfig()
	cfg.RecomputeIDs = false

	assembler := NewAssembler(cfg)
	g := assembler.Assemble("doc1", claims, nil)

	// Should keep original ID
	if _, ok := g.Claims["original-id"]; !ok {
		t.Error("Should keep original ID when RecomputeIDs is false")
	}
}

func TestQueryEngine_GetClaim(t *testing.T) {
	g := NewGraph("doc1")
	g.AddClaim(models.Claim{ClaimID: "c1", ClaimText: "Test"})

	q := NewQueryEngine(g)

	claim := q.GetClaim("c1")
	if claim == nil {
		t.Error("Claim should be found")
	}

	missing := q.GetClaim("nonexistent")
	if missing != nil {
		t.Error("Should return nil for missing claim")
	}
}

func TestQueryEngine_GetClaimsByEntity(t *testing.T) {
	g := NewGraph("doc1")
	g.AddClaim(models.Claim{ClaimID: "c1", ClaimText: "John went to the store", NounNameHint: "John"})
	g.AddClaim(models.Claim{ClaimID: "c2", ClaimText: "Mary stayed home", NounNameHint: "Mary"})
	g.AddClaim(models.Claim{ClaimID: "c3", ClaimText: "John and Mary met", NounNameHint: "John, Mary"})

	q := NewQueryEngine(g)

	johnClaims := q.GetClaimsByEntity("john")
	if len(johnClaims) != 2 {
		t.Errorf("Expected 2 claims with John, got %d", len(johnClaims))
	}
}

func TestQueryEngine_GetRelatedClaims(t *testing.T) {
	g := NewGraph("doc1")
	g.AddClaim(models.Claim{ClaimID: "c1"})
	g.AddClaim(models.Claim{ClaimID: "c2"})
	g.AddClaim(models.Claim{ClaimID: "c3"})

	g.AddRelation(models.Relation{RelationID: "r1"}, "c1", "c2", "->")
	g.AddRelation(models.Relation{RelationID: "r2"}, "c3", "c1", "->")

	q := NewQueryEngine(g)

	related := q.GetRelatedClaims("c1")
	if len(related) != 2 {
		t.Errorf("Expected 2 related claims, got %d", len(related))
	}
}

func TestQueryEngine_SearchClaims(t *testing.T) {
	g := NewGraph("doc1")
	g.AddClaim(models.Claim{ClaimID: "c1", ClaimText: "The quick brown fox"})
	g.AddClaim(models.Claim{ClaimID: "c2", ClaimText: "The lazy dog"})
	g.AddClaim(models.Claim{ClaimID: "c3", ClaimText: "A brown bear"})

	q := NewQueryEngine(g)

	results := q.SearchClaims("brown")
	if len(results) != 2 {
		t.Errorf("Expected 2 search results, got %d", len(results))
	}
}

func TestQueryEngine_GetOrphanClaims(t *testing.T) {
	g := NewGraph("doc1")
	g.AddClaim(models.Claim{ClaimID: "c1"})
	g.AddClaim(models.Claim{ClaimID: "c2"})
	g.AddClaim(models.Claim{ClaimID: "c3"})

	g.AddRelation(models.Relation{RelationID: "r1"}, "c1", "c2", "->")

	q := NewQueryEngine(g)

	orphans := q.GetOrphanClaims()
	if len(orphans) != 1 {
		t.Errorf("Expected 1 orphan, got %d", len(orphans))
	}
	if orphans[0].ClaimID != "c3" {
		t.Errorf("Orphan should be c3, got %s", orphans[0].ClaimID)
	}
}

func TestQueryEngine_TraversePath(t *testing.T) {
	g := NewGraph("doc1")
	g.AddClaim(models.Claim{ClaimID: "c1"})
	g.AddClaim(models.Claim{ClaimID: "c2"})
	g.AddClaim(models.Claim{ClaimID: "c3"})

	g.AddRelation(models.Relation{RelationID: "r1"}, "c1", "c2", "->")
	g.AddRelation(models.Relation{RelationID: "r2"}, "c2", "c3", "->")

	q := NewQueryEngine(g)

	path := q.TraversePath("c1", "c3", 10)
	if len(path) != 3 {
		t.Errorf("Expected path of length 3, got %d", len(path))
	}
	if path[0] != "c1" || path[2] != "c3" {
		t.Errorf("Invalid path: %v", path)
	}
}

func TestGraph_ToJSON(t *testing.T) {
	g := NewGraph("doc1")
	g.AddClaim(models.Claim{ClaimID: "c1", ClaimText: "Test"})
	g.ComputeStats()

	jsonBytes, err := g.ToJSON()
	if err != nil {
		t.Fatalf("ToJSON failed: %v", err)
	}

	// Verify it's valid JSON
	var parsed map[string]interface{}
	if err := json.Unmarshal(jsonBytes, &parsed); err != nil {
		t.Errorf("Invalid JSON output: %v", err)
	}

	if parsed["doc_id"] != "doc1" {
		t.Errorf("doc_id not in JSON output")
	}
}

func TestGraph_ToDOT(t *testing.T) {
	g := NewGraph("doc1")
	g.AddClaim(models.Claim{ClaimID: "c1", ClaimText: "Claim one"})
	g.AddClaim(models.Claim{ClaimID: "c2", ClaimText: "Claim two"})
	g.AddRelation(models.Relation{RelationID: "r1", Verb: "causes"}, "c1", "c2", "->")

	dot := g.ToDOT()

	if !strings.Contains(dot, "digraph LoreGraph") {
		t.Error("DOT output should contain digraph declaration")
	}
	if !strings.Contains(dot, "c1") {
		t.Error("DOT output should contain claim c1")
	}
	if !strings.Contains(dot, "causes") {
		t.Error("DOT output should contain relation label")
	}
}

func TestGraph_ToCSV(t *testing.T) {
	g := NewGraph("doc1")
	g.AddClaim(models.Claim{ClaimID: "c1", ClaimText: "Test claim", ChunkID: "chunk1"})
	g.AddClaim(models.Claim{ClaimID: "c2", ClaimText: "Another claim", ChunkID: "chunk2"})
	g.AddRelation(models.Relation{RelationID: "r1", Verb: "relates"}, "c1", "c2", "->")

	nodes, edges, err := g.ToCSV()
	if err != nil {
		t.Fatalf("ToCSV failed: %v", err)
	}

	if !strings.Contains(string(nodes), "claim_id") {
		t.Error("Nodes CSV should contain header")
	}
	if !strings.Contains(string(nodes), "c1") {
		t.Error("Nodes CSV should contain claim ID")
	}

	if !strings.Contains(string(edges), "relation_id") {
		t.Error("Edges CSV should contain header")
	}
	if !strings.Contains(string(edges), "r1") {
		t.Error("Edges CSV should contain relation ID")
	}
}

func TestGraph_ToMermaid(t *testing.T) {
	g := NewGraph("doc1")
	g.AddClaim(models.Claim{ClaimID: "c1", ClaimText: "Claim one"})
	g.AddClaim(models.Claim{ClaimID: "c2", ClaimText: "Claim two"})
	g.AddRelation(models.Relation{RelationID: "r1", Verb: "causes"}, "c1", "c2", "->")

	mermaid := g.ToMermaid()

	if !strings.Contains(mermaid, "graph LR") {
		t.Error("Mermaid output should contain graph declaration")
	}
	if !strings.Contains(mermaid, "-->") {
		t.Error("Mermaid output should contain edge syntax")
	}
}

func TestGraph_Summary(t *testing.T) {
	g := NewGraph("doc1")
	g.AddClaim(models.Claim{ClaimID: "c1"})
	g.AddClaim(models.Claim{ClaimID: "c2"})
	g.AddRelation(models.Relation{RelationID: "r1"}, "c1", "c2", "->")
	g.ComputeStats()

	summary := g.Summary()

	if !strings.Contains(summary, "Claims: 2") {
		t.Error("Summary should show claim count")
	}
	if !strings.Contains(summary, "Relations: 1") {
		t.Error("Summary should show relation count")
	}
}

func TestQuickAssemble(t *testing.T) {
	claims := []models.Claim{
		{ClaimID: "c1", ClaimText: "Test claim", Evidence: "Test evidence"},
	}

	g := QuickAssemble("doc1", claims, nil)

	if len(g.Claims) != 1 {
		t.Errorf("Expected 1 claim, got %d", len(g.Claims))
	}
}

func TestDefaultAssemblyConfig(t *testing.T) {
	cfg := DefaultAssemblyConfig()

	if !cfg.DeduplicationEnabled {
		t.Error("Deduplication should be enabled by default")
	}
	if !cfg.ConflictDetectionEnabled {
		t.Error("Conflict detection should be enabled by default")
	}
	if cfg.ClaimSimilarityThreshold != 0.92 {
		t.Errorf("ClaimSimilarityThreshold = %f, want 0.92", cfg.ClaimSimilarityThreshold)
	}
}

func TestParseClaimStatus(t *testing.T) {
	tests := []struct {
		text   string
		status ClaimStatus
	}{
		{"The sky is blue", StatusAsserted},
		{"The sky is not blue", StatusNegated},
		{"The sky cannot be red", StatusNegated},
		{"The sky might be blue", StatusUncertain},
		{"The sky is allegedly blue", StatusUncertain},
	}

	for _, tt := range tests {
		claim := models.Claim{ClaimText: tt.text}
		status := parseClaimStatus(claim)
		if status != tt.status {
			t.Errorf("parseClaimStatus(%q) = %v, want %v", tt.text, status, tt.status)
		}
	}
}

func TestGenerateConflictReport(t *testing.T) {
	g := NewGraph("doc1")
	g.AddClaim(models.Claim{ClaimID: "c1", ClaimText: "Claim one"})
	g.AddClaim(models.Claim{ClaimID: "c2", ClaimText: "Claim two"})

	g.AddConflict(ConflictGroup{
		GroupID:  "conflict1",
		ClaimIDs: []string{"c1", "c2"},
		Reason:   "Test conflict",
	})

	report := GenerateConflictReport(g)

	if report.TotalConflicts != 1 {
		t.Errorf("TotalConflicts = %d, want 1", report.TotalConflicts)
	}
	if report.TotalClaims != 2 {
		t.Errorf("TotalClaims = %d, want 2", report.TotalClaims)
	}
}

func TestGraph_Export(t *testing.T) {
	g := NewGraph("doc1")
	g.AddClaim(models.Claim{ClaimID: "c1", ClaimText: "Test"})
	g.ComputeStats()

	formats := []ExportFormat{FormatJSON, FormatDOT, FormatMermaid, FormatSummary, FormatCSV}

	for _, format := range formats {
		data, err := g.Export(format)
		if err != nil {
			t.Errorf("Export(%s) failed: %v", format, err)
		}
		if len(data) == 0 {
			t.Errorf("Export(%s) returned empty data", format)
		}
	}

	// Test invalid format
	_, err := g.Export("invalid")
	if err == nil {
		t.Error("Expected error for invalid format")
	}
}

func TestFindDuplicatePairs(t *testing.T) {
	claims := []models.Claim{
		{ClaimID: "c1", ClaimText: "The quick brown fox jumps", Evidence: "Fox evidence"},
		{ClaimID: "c2", ClaimText: "The quick brown fox jumps", Evidence: "Fox evidence"},
		{ClaimID: "c3", ClaimText: "Something completely different", Evidence: "Other evidence"},
	}

	cfg := DefaultAssemblyConfig()
	pairs := FindDuplicatePairs(claims, cfg)

	if len(pairs) != 1 {
		t.Errorf("Expected 1 duplicate pair, got %d", len(pairs))
	}

	if len(pairs) > 0 {
		if pairs[0].ClaimSimilarity < 0.92 {
			t.Errorf("Claim similarity should be >= 0.92, got %f", pairs[0].ClaimSimilarity)
		}
	}
}
