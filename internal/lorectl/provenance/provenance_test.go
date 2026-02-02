package provenance

import (
	"strings"
	"testing"
	"time"
)

func TestNewTracker(t *testing.T) {
	tracker := NewTracker()

	if tracker.RunID() == "" {
		t.Error("RunID should not be empty")
	}

	// RunID format: YYYYMMDD-HHMMSS-random
	parts := strings.Split(tracker.RunID(), "-")
	if len(parts) != 3 {
		t.Errorf("RunID format should be date-time-random, got %s", tracker.RunID())
	}
}

func TestNewTrackerWithRunID(t *testing.T) {
	customID := "custom-run-id"
	tracker := NewTrackerWithRunID(customID)

	if tracker.RunID() != customID {
		t.Errorf("RunID = %q, want %q", tracker.RunID(), customID)
	}
}

func TestTracker_SetVersions(t *testing.T) {
	tracker := NewTracker()
	tracker.SetVersions("v2.2.0", "v1.0.0", "v2.2.0")

	record := tracker.BaseRecord("doc1")

	if record.NormalizerVersion != "v2.2.0" {
		t.Errorf("NormalizerVersion = %q, want %q", record.NormalizerVersion, "v2.2.0")
	}
	if record.ChunkerVersion != "v1.0.0" {
		t.Errorf("ChunkerVersion = %q, want %q", record.ChunkerVersion, "v1.0.0")
	}
	if record.CanonicalizerVersion != "v2.2.0" {
		t.Errorf("CanonicalizerVersion = %q, want %q", record.CanonicalizerVersion, "v2.2.0")
	}
}

func TestTracker_SetModels(t *testing.T) {
	tracker := NewTracker()
	tracker.SetClaimModel("gpt-4")
	tracker.SetRelationModel("claude-3")

	claimRecord := tracker.ForClaim("doc1", "chunk1", "clean", "exact", 1.0, false)
	if claimRecord.ClaimModel != "gpt-4" {
		t.Errorf("ClaimModel = %q, want %q", claimRecord.ClaimModel, "gpt-4")
	}

	relationRecord := tracker.ForRelation("doc1", false)
	if relationRecord.RelationModel != "claude-3" {
		t.Errorf("RelationModel = %q, want %q", relationRecord.RelationModel, "claude-3")
	}
}

func TestTracker_SetEmbeddingInfo(t *testing.T) {
	tracker := NewTracker()
	tracker.SetEmbeddingInfo("nomic-embed-text", "fp123")

	record := tracker.ForClaim("doc1", "chunk1", "clean", "exact", 1.0, false)

	if record.EmbeddingModel != "nomic-embed-text" {
		t.Errorf("EmbeddingModel = %q, want %q", record.EmbeddingModel, "nomic-embed-text")
	}
	if record.EmbeddingFingerprint != "fp123" {
		t.Errorf("EmbeddingFingerprint = %q, want %q", record.EmbeddingFingerprint, "fp123")
	}
}

func TestTracker_ForClaim(t *testing.T) {
	tracker := NewTracker()
	tracker.SetVersions("v2.2.0", "v1.0.0", "v2.2.0")
	tracker.SetClaimModel("gpt-4")

	record := tracker.ForClaim("doc1", "chunk1", "partial", "fuzzy", 0.85, true)

	if record.RunID != tracker.RunID() {
		t.Errorf("RunID mismatch")
	}
	if record.DocID != "doc1" {
		t.Errorf("DocID = %q, want %q", record.DocID, "doc1")
	}
	if record.ChunkID != "chunk1" {
		t.Errorf("ChunkID = %q, want %q", record.ChunkID, "chunk1")
	}
	if record.ParseQuality != "partial" {
		t.Errorf("ParseQuality = %q, want %q", record.ParseQuality, "partial")
	}
	if record.MatchStatus != "fuzzy" {
		t.Errorf("MatchStatus = %q, want %q", record.MatchStatus, "fuzzy")
	}
	if record.MatchScore != 0.85 {
		t.Errorf("MatchScore = %f, want %f", record.MatchScore, 0.85)
	}
	if !record.CacheHit {
		t.Error("CacheHit should be true")
	}
	if record.ClaimPromptVersion != ClaimPromptVersion {
		t.Errorf("ClaimPromptVersion = %q, want %q", record.ClaimPromptVersion, ClaimPromptVersion)
	}
	if record.Timestamp.IsZero() {
		t.Error("Timestamp should be set")
	}
}

func TestTracker_ForRelation(t *testing.T) {
	tracker := NewTracker()
	tracker.SetVersions("v2.2.0", "v1.0.0", "v2.2.0")
	tracker.SetRelationModel("claude-3")

	record := tracker.ForRelation("doc1", false)

	if record.RunID != tracker.RunID() {
		t.Errorf("RunID mismatch")
	}
	if record.DocID != "doc1" {
		t.Errorf("DocID = %q, want %q", record.DocID, "doc1")
	}
	if record.RelationModel != "claude-3" {
		t.Errorf("RelationModel = %q, want %q", record.RelationModel, "claude-3")
	}
	if record.RelationPromptVersion != RelationPromptVersion {
		t.Errorf("RelationPromptVersion = %q, want %q", record.RelationPromptVersion, RelationPromptVersion)
	}
	if record.CacheHit {
		t.Error("CacheHit should be false")
	}
}

func TestTracker_BaseRecord(t *testing.T) {
	tracker := NewTracker()
	tracker.SetVersions("v2.2.0", "v1.0.0", "v2.2.0")

	record := tracker.BaseRecord("doc1")

	if record.RunID != tracker.RunID() {
		t.Errorf("RunID mismatch")
	}
	if record.DocID != "doc1" {
		t.Errorf("DocID = %q, want %q", record.DocID, "doc1")
	}
	if record.NormalizerVersion != "v2.2.0" {
		t.Errorf("NormalizerVersion = %q, want %q", record.NormalizerVersion, "v2.2.0")
	}
	// Model fields should be empty for base record
	if record.ClaimModel != "" {
		t.Errorf("ClaimModel should be empty for base record")
	}
}

func TestAggregator_AddClaimRecord(t *testing.T) {
	tracker := NewTracker()
	tracker.SetVersions("v2.2.0", "v1.0.0", "v2.2.0")
	tracker.SetClaimModel("gpt-4")

	agg := NewAggregator(tracker)

	// Add various claim records
	agg.AddClaimRecord(tracker.ForClaim("doc1", "chunk1", "clean", "exact", 1.0, true))
	agg.AddClaimRecord(tracker.ForClaim("doc1", "chunk2", "partial", "fuzzy", 0.8, false))
	agg.AddClaimRecord(tracker.ForClaim("doc1", "chunk3", "dirty", "none", 0.0, false))

	summary := agg.Summary()

	if summary.TotalClaims != 3 {
		t.Errorf("TotalClaims = %d, want 3", summary.TotalClaims)
	}
	if summary.ClaimCacheHits != 1 {
		t.Errorf("ClaimCacheHits = %d, want 1", summary.ClaimCacheHits)
	}
	if summary.ClaimCacheMisses != 2 {
		t.Errorf("ClaimCacheMisses = %d, want 2", summary.ClaimCacheMisses)
	}
	if summary.CleanParses != 1 {
		t.Errorf("CleanParses = %d, want 1", summary.CleanParses)
	}
	if summary.PartialParses != 1 {
		t.Errorf("PartialParses = %d, want 1", summary.PartialParses)
	}
	if summary.DirtyParses != 1 {
		t.Errorf("DirtyParses = %d, want 1", summary.DirtyParses)
	}
	if summary.ExactMatches != 1 {
		t.Errorf("ExactMatches = %d, want 1", summary.ExactMatches)
	}
	if summary.FuzzyMatches != 1 {
		t.Errorf("FuzzyMatches = %d, want 1", summary.FuzzyMatches)
	}
	if summary.NoMatches != 1 {
		t.Errorf("NoMatches = %d, want 1", summary.NoMatches)
	}
}

func TestAggregator_AddRelationRecord(t *testing.T) {
	tracker := NewTracker()
	tracker.SetVersions("v2.2.0", "v1.0.0", "v2.2.0")
	tracker.SetRelationModel("claude-3")

	agg := NewAggregator(tracker)

	// Add relation records
	agg.AddRelationRecord(tracker.ForRelation("doc1", true))
	agg.AddRelationRecord(tracker.ForRelation("doc1", false))
	agg.AddRelationRecord(tracker.ForRelation("doc1", true))

	summary := agg.Summary()

	if summary.TotalRelations != 3 {
		t.Errorf("TotalRelations = %d, want 3", summary.TotalRelations)
	}
	if summary.RelationCacheHits != 2 {
		t.Errorf("RelationCacheHits = %d, want 2", summary.RelationCacheHits)
	}
	if summary.RelationCacheMisses != 1 {
		t.Errorf("RelationCacheMisses = %d, want 1", summary.RelationCacheMisses)
	}
}

func TestAggregator_Summary(t *testing.T) {
	tracker := NewTracker()
	tracker.SetVersions("v2.2.0", "v1.0.0", "v2.2.0")
	tracker.SetClaimModel("gpt-4")
	tracker.SetRelationModel("claude-3")
	tracker.SetEmbeddingInfo("nomic-embed-text", "fp123")

	agg := NewAggregator(tracker)

	// Small delay to ensure duration is measurable
	time.Sleep(10 * time.Millisecond)

	summary := agg.Summary()

	if summary.RunID != tracker.RunID() {
		t.Errorf("RunID mismatch")
	}
	if summary.NormalizerVersion != "v2.2.0" {
		t.Errorf("NormalizerVersion = %q, want %q", summary.NormalizerVersion, "v2.2.0")
	}
	if summary.ClaimModel != "gpt-4" {
		t.Errorf("ClaimModel = %q, want %q", summary.ClaimModel, "gpt-4")
	}
	if summary.RelationModel != "claude-3" {
		t.Errorf("RelationModel = %q, want %q", summary.RelationModel, "claude-3")
	}
	if summary.EmbeddingModel != "nomic-embed-text" {
		t.Errorf("EmbeddingModel = %q, want %q", summary.EmbeddingModel, "nomic-embed-text")
	}
	if summary.Duration == "" {
		t.Error("Duration should be set")
	}
	if summary.EndTime.IsZero() {
		t.Error("EndTime should be set")
	}
}

func TestAggregator_Records(t *testing.T) {
	tracker := NewTracker()
	agg := NewAggregator(tracker)

	agg.AddClaimRecord(tracker.ForClaim("doc1", "chunk1", "clean", "exact", 1.0, false))
	agg.AddRelationRecord(tracker.ForRelation("doc1", false))

	records := agg.Records()
	if len(records) != 2 {
		t.Errorf("len(Records) = %d, want 2", len(records))
	}
}

func TestPromptVersionConstants(t *testing.T) {
	// Verify constants are set
	if ClaimPromptVersion == "" {
		t.Error("ClaimPromptVersion should not be empty")
	}
	if RelationPromptVersion == "" {
		t.Error("RelationPromptVersion should not be empty")
	}

	// Should be v2.2.0 per spec
	if ClaimPromptVersion != "v2.2.0" {
		t.Errorf("ClaimPromptVersion = %q, want v2.2.0", ClaimPromptVersion)
	}
	if RelationPromptVersion != "v2.2.0" {
		t.Errorf("RelationPromptVersion = %q, want v2.2.0", RelationPromptVersion)
	}
}

func TestRunIDUniqueness(t *testing.T) {
	seen := make(map[string]bool)

	for i := 0; i < 100; i++ {
		tracker := NewTracker()
		if seen[tracker.RunID()] {
			t.Errorf("duplicate RunID: %s", tracker.RunID())
		}
		seen[tracker.RunID()] = true
	}
}

func TestRecord_AllFieldsPopulated(t *testing.T) {
	tracker := NewTracker()
	tracker.SetVersions("v2.2.0", "v1.0.0", "v2.2.0")
	tracker.SetClaimModel("gpt-4")
	tracker.SetEmbeddingInfo("nomic-embed-text", "fp123")

	record := tracker.ForClaim("doc1", "chunk1", "clean", "exact", 0.95, true)

	// All expected fields should be populated
	if record.RunID == "" {
		t.Error("RunID should be set")
	}
	if record.Timestamp.IsZero() {
		t.Error("Timestamp should be set")
	}
	if record.ClaimModel == "" {
		t.Error("ClaimModel should be set")
	}
	if record.ClaimPromptVersion == "" {
		t.Error("ClaimPromptVersion should be set")
	}
	if record.NormalizerVersion == "" {
		t.Error("NormalizerVersion should be set")
	}
	if record.ChunkerVersion == "" {
		t.Error("ChunkerVersion should be set")
	}
	if record.CanonicalizerVersion == "" {
		t.Error("CanonicalizerVersion should be set")
	}
	if record.EmbeddingModel == "" {
		t.Error("EmbeddingModel should be set")
	}
	if record.EmbeddingFingerprint == "" {
		t.Error("EmbeddingFingerprint should be set")
	}
	if record.ParseQuality == "" {
		t.Error("ParseQuality should be set")
	}
	if record.MatchStatus == "" {
		t.Error("MatchStatus should be set")
	}
	if record.MatchScore == 0 {
		t.Error("MatchScore should be set")
	}
	if record.DocID == "" {
		t.Error("DocID should be set")
	}
	if record.ChunkID == "" {
		t.Error("ChunkID should be set")
	}
	if !record.CacheHit {
		t.Error("CacheHit should be true")
	}
}
