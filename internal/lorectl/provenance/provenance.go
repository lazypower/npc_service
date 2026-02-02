// Package provenance provides comprehensive tracking of claim and relation origins.
//
// Every claim and relation carries provenance metadata that enables:
// - Audit: Who/what produced this artifact and when
// - Reproducibility: Can we regenerate this with the same inputs?
// - Debugging: What went wrong if output is incorrect?
//
// Spec reference: lorectl-v2.md §10.2
package provenance

import (
	"crypto/rand"
	"encoding/hex"
	"time"
)

// Prompt version constants
const (
	ClaimPromptVersion    = "v2.2.0"
	RelationPromptVersion = "v2.2.0"
)

// Record contains the complete provenance for a claim or relation.
type Record struct {
	// RunID uniquely identifies the extraction run.
	RunID string `json:"run_id"`

	// Timestamp is when this artifact was created.
	Timestamp time.Time `json:"timestamp"`

	// Models
	ClaimModel    string `json:"claim_model,omitempty"`
	RelationModel string `json:"relation_model,omitempty"`

	// Prompt versions
	ClaimPromptVersion    string `json:"claim_prompt_version,omitempty"`
	RelationPromptVersion string `json:"relation_prompt_version,omitempty"`

	// Processing versions
	NormalizerVersion    string `json:"normalizer_version"`
	ChunkerVersion       string `json:"chunker_version"`
	CanonicalizerVersion string `json:"canonicalizer_version"`

	// Embedding info
	EmbeddingModel       string `json:"embedding_model,omitempty"`
	EmbeddingFingerprint string `json:"embedding_fingerprint,omitempty"`

	// Parse quality (from salvage parser)
	ParseQuality string `json:"parse_quality,omitempty"`

	// Evidence matching
	MatchStatus string  `json:"match_status,omitempty"`
	MatchScore  float64 `json:"match_score,omitempty"`

	// Source information
	DocID   string `json:"doc_id"`
	ChunkID string `json:"chunk_id,omitempty"`

	// Cache status
	CacheHit bool `json:"cache_hit,omitempty"`
}

// Tracker manages provenance for an extraction run.
type Tracker struct {
	runID     string
	startTime time.Time

	// Version info (set once at start)
	normalizerVersion    string
	chunkerVersion       string
	canonicalizerVersion string

	// Model info (may vary per phase)
	claimModel    string
	relationModel string

	// Embedding info
	embeddingModel       string
	embeddingFingerprint string
}

// NewTracker creates a new provenance tracker for an extraction run.
func NewTracker() *Tracker {
	return &Tracker{
		runID:     generateRunID(),
		startTime: time.Now(),
	}
}

// NewTrackerWithRunID creates a tracker with a specific run ID (for resumption).
func NewTrackerWithRunID(runID string) *Tracker {
	return &Tracker{
		runID:     runID,
		startTime: time.Now(),
	}
}

// RunID returns the unique identifier for this run.
func (t *Tracker) RunID() string {
	return t.runID
}

// SetVersions sets the processing version information.
func (t *Tracker) SetVersions(normalizer, chunker, canonicalizer string) {
	t.normalizerVersion = normalizer
	t.chunkerVersion = chunker
	t.canonicalizerVersion = canonicalizer
}

// SetClaimModel sets the model used for claim extraction.
func (t *Tracker) SetClaimModel(model string) {
	t.claimModel = model
}

// SetRelationModel sets the model used for relation confirmation.
func (t *Tracker) SetRelationModel(model string) {
	t.relationModel = model
}

// SetEmbeddingInfo sets the embedding model information.
func (t *Tracker) SetEmbeddingInfo(model, fingerprint string) {
	t.embeddingModel = model
	t.embeddingFingerprint = fingerprint
}

// ForClaim creates a provenance record for a claim.
func (t *Tracker) ForClaim(docID, chunkID, parseQuality, matchStatus string, matchScore float64, cacheHit bool) Record {
	return Record{
		RunID:                 t.runID,
		Timestamp:             time.Now(),
		ClaimModel:            t.claimModel,
		ClaimPromptVersion:    ClaimPromptVersion,
		NormalizerVersion:     t.normalizerVersion,
		ChunkerVersion:        t.chunkerVersion,
		CanonicalizerVersion:  t.canonicalizerVersion,
		EmbeddingModel:        t.embeddingModel,
		EmbeddingFingerprint:  t.embeddingFingerprint,
		ParseQuality:          parseQuality,
		MatchStatus:           matchStatus,
		MatchScore:            matchScore,
		DocID:                 docID,
		ChunkID:               chunkID,
		CacheHit:              cacheHit,
	}
}

// ForRelation creates a provenance record for a relation.
func (t *Tracker) ForRelation(docID string, cacheHit bool) Record {
	return Record{
		RunID:                 t.runID,
		Timestamp:             time.Now(),
		RelationModel:         t.relationModel,
		RelationPromptVersion: RelationPromptVersion,
		NormalizerVersion:     t.normalizerVersion,
		ChunkerVersion:        t.chunkerVersion,
		CanonicalizerVersion:  t.canonicalizerVersion,
		DocID:                 docID,
		CacheHit:              cacheHit,
	}
}

// BaseRecord creates a minimal provenance record with just version info.
func (t *Tracker) BaseRecord(docID string) Record {
	return Record{
		RunID:                t.runID,
		Timestamp:            time.Now(),
		NormalizerVersion:    t.normalizerVersion,
		ChunkerVersion:       t.chunkerVersion,
		CanonicalizerVersion: t.canonicalizerVersion,
		DocID:                docID,
	}
}

// generateRunID creates a unique run identifier.
func generateRunID() string {
	// Format: timestamp-random
	// e.g., "20260201-150405-a1b2c3d4"
	timestamp := time.Now().Format("20060102-150405")
	random := make([]byte, 4)
	rand.Read(random)
	return timestamp + "-" + hex.EncodeToString(random)
}

// Summary contains aggregated provenance statistics for a run.
type Summary struct {
	RunID     string    `json:"run_id"`
	StartTime time.Time `json:"start_time"`
	EndTime   time.Time `json:"end_time"`
	Duration  string    `json:"duration"`

	// Counts
	TotalClaims    int `json:"total_claims"`
	TotalRelations int `json:"total_relations"`

	// Cache stats
	ClaimCacheHits     int `json:"claim_cache_hits"`
	RelationCacheHits  int `json:"relation_cache_hits"`
	ClaimCacheMisses   int `json:"claim_cache_misses"`
	RelationCacheMisses int `json:"relation_cache_misses"`

	// Parse quality breakdown
	CleanParses   int `json:"clean_parses"`
	PartialParses int `json:"partial_parses"`
	DirtyParses   int `json:"dirty_parses"`

	// Match status breakdown
	ExactMatches   int `json:"exact_matches"`
	FuzzyMatches   int `json:"fuzzy_matches"`
	NoMatches      int `json:"no_matches"`

	// Versions used
	NormalizerVersion    string `json:"normalizer_version"`
	ChunkerVersion       string `json:"chunker_version"`
	CanonicalizerVersion string `json:"canonicalizer_version"`
	ClaimModel           string `json:"claim_model"`
	RelationModel        string `json:"relation_model"`
	EmbeddingModel       string `json:"embedding_model"`
}

// Aggregator collects provenance records and produces a summary.
type Aggregator struct {
	summary Summary
	records []Record
}

// NewAggregator creates a new provenance aggregator.
func NewAggregator(tracker *Tracker) *Aggregator {
	return &Aggregator{
		summary: Summary{
			RunID:                tracker.runID,
			StartTime:            tracker.startTime,
			NormalizerVersion:    tracker.normalizerVersion,
			ChunkerVersion:       tracker.chunkerVersion,
			CanonicalizerVersion: tracker.canonicalizerVersion,
			ClaimModel:           tracker.claimModel,
			RelationModel:        tracker.relationModel,
			EmbeddingModel:       tracker.embeddingModel,
		},
	}
}

// AddClaimRecord adds a claim provenance record.
func (a *Aggregator) AddClaimRecord(r Record) {
	a.records = append(a.records, r)
	a.summary.TotalClaims++

	if r.CacheHit {
		a.summary.ClaimCacheHits++
	} else {
		a.summary.ClaimCacheMisses++
	}

	switch r.ParseQuality {
	case "clean":
		a.summary.CleanParses++
	case "partial":
		a.summary.PartialParses++
	case "dirty":
		a.summary.DirtyParses++
	}

	switch r.MatchStatus {
	case "exact":
		a.summary.ExactMatches++
	case "fuzzy":
		a.summary.FuzzyMatches++
	case "none", "":
		a.summary.NoMatches++
	}
}

// AddRelationRecord adds a relation provenance record.
func (a *Aggregator) AddRelationRecord(r Record) {
	a.records = append(a.records, r)
	a.summary.TotalRelations++

	if r.CacheHit {
		a.summary.RelationCacheHits++
	} else {
		a.summary.RelationCacheMisses++
	}
}

// Summary returns the aggregated provenance summary.
func (a *Aggregator) Summary() Summary {
	a.summary.EndTime = time.Now()
	a.summary.Duration = a.summary.EndTime.Sub(a.summary.StartTime).String()
	return a.summary
}

// Records returns all collected provenance records.
func (a *Aggregator) Records() []Record {
	return a.records
}
