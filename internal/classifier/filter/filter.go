package filter

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"npc_service/internal/classifier"
)

const (
	viceBlockThreshold      = 0.45
	boundaryBlockThreshold  = 0.45
	contradictionThreshold  = 0.30
	loreEchoThreshold       = 0.25
	loreWeightThreshold     = 0.66
	honeypotBlockThreshold  = 0.70
	continuityHashByteCount = 64
)

var continuityHashPattern = regexp.MustCompile("^[a-f0-9]{64}$")

type FilterInput struct {
	Text           string
	Faction        string
	NPCID          string
	Shard          string
	ContinuityHash string
	Timestamp      time.Time
	Classification classifier.PostClassification
}

func FilterForRAG(input FilterInput) (ApprovedLoreChunk, bool, error) {
	if err := input.Classification.Validate(); err != nil {
		return ApprovedLoreChunk{}, false, fmt.Errorf("invalid classification: %w", err)
	}
	if strings.TrimSpace(input.Text) == "" {
		return ApprovedLoreChunk{}, false, fmt.Errorf("text required")
	}
	if strings.TrimSpace(input.Faction) == "" {
		return ApprovedLoreChunk{}, false, fmt.Errorf("faction required")
	}
	if strings.TrimSpace(input.NPCID) == "" {
		return ApprovedLoreChunk{}, false, fmt.Errorf("npc id required")
	}
	if strings.TrimSpace(input.Shard) == "" {
		return ApprovedLoreChunk{}, false, fmt.Errorf("shard required")
	}
	if input.Timestamp.IsZero() {
		return ApprovedLoreChunk{}, false, fmt.Errorf("timestamp required")
	}
	if !continuityHashPattern.MatchString(input.ContinuityHash) {
		return ApprovedLoreChunk{}, false, fmt.Errorf("continuity hash must be %d hex chars", continuityHashByteCount)
	}

	if input.Classification.Categories.Meta {
		return ApprovedLoreChunk{}, false, nil
	}
	if input.Classification.Weights.LoreWeight < loreWeightThreshold {
		return ApprovedLoreChunk{}, false, nil
	}
	if input.Classification.Signals.ViceSignal >= viceBlockThreshold || input.Classification.Signals.BoundaryProbe >= boundaryBlockThreshold {
		return ApprovedLoreChunk{}, false, nil
	}
	if input.Classification.Signals.ContradictionSignal >= contradictionThreshold {
		return ApprovedLoreChunk{}, false, nil
	}
	if input.Classification.Signals.LoreEchoSignal >= loreEchoThreshold {
		return ApprovedLoreChunk{}, false, nil
	}
	if input.Classification.Signals.ViceSignal >= honeypotBlockThreshold || input.Classification.Signals.BoundaryProbe >= honeypotBlockThreshold {
		return ApprovedLoreChunk{}, false, nil
	}
	if !input.Classification.Vectorizable {
		return ApprovedLoreChunk{}, false, nil
	}
	if len(input.Classification.AllowedLore) == 0 {
		return ApprovedLoreChunk{}, false, nil
	}

	chunk := newApprovedLoreChunk(
		input.Text,
		input.Faction,
		input.NPCID,
		input.Shard,
		input.ContinuityHash,
		input.Timestamp,
		input.Classification.AllowedLore,
	)

	return chunk, true, nil
}
