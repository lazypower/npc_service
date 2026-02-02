package resume

import (
	"fmt"
	"log"

	"npc_service/internal/lorectl/models"
	"npc_service/internal/lorectl/workspace"
)

// ChunkStatus represents the processing status of a chunk.
type ChunkStatus struct {
	ChunkID           string
	Phase0Complete    bool
	Phase1Complete    bool
	Phase2Complete    bool
	EligibleForPhase1 bool
	HasClaims         bool
}

// CheckChunkStatus determines what phases need to be run for a chunk.
// Implements Invariant 8: Resume File-Checking Sequence.
func CheckChunkStatus(chunkID string) (*ChunkStatus, error) {
	status := &ChunkStatus{ChunkID: chunkID}

	if workspace.ChunkExists(chunkID) {
		meta, err := workspace.ReadChunkMetadata(chunkID)
		if err != nil {
			return nil, fmt.Errorf("phase 0 file exists but is corrupted: %w", err)
		}

		status.Phase0Complete = true
		status.EligibleForPhase1 = meta.EligibleForExtraction

		if !meta.EligibleForExtraction {
			log.Printf("Chunk %s not eligible for extraction (Phase 0 complete)", chunkID)
			return status, nil
		}
	} else {
		return status, nil
	}

	if workspace.ClaimsExist(chunkID) {
		claims, err := workspace.ReadClaims(chunkID)
		if err != nil {
			return nil, fmt.Errorf("phase 1 file exists but is corrupted: %w", err)
		}

		status.Phase1Complete = true
		status.HasClaims = len(claims) > 0

		if len(claims) == 0 {
			log.Printf("Chunk %s has zero claims (Phase 1 complete)", chunkID)
			return status, nil
		}
	} else {
		return status, nil
	}

	if workspace.RelationsExist(chunkID) {
		_, err := workspace.ReadRelations(chunkID)
		if err != nil {
			return nil, fmt.Errorf("phase 2 file exists but is corrupted: %w", err)
		}

		status.Phase2Complete = true
		return status, nil
	}

	return status, nil
}

// ShouldRunPhase0 determines if Phase 0 should be executed.
func (c *ChunkStatus) ShouldRunPhase0() bool {
	return !c.Phase0Complete
}

// ShouldRunPhase1 determines if Phase 1 should be executed.
func (c *ChunkStatus) ShouldRunPhase1() bool {
	return c.Phase0Complete && c.EligibleForPhase1 && !c.Phase1Complete
}

// ShouldRunPhase2 determines if Phase 2 should be executed.
func (c *ChunkStatus) ShouldRunPhase2() bool {
	return c.Phase1Complete && c.HasClaims && !c.Phase2Complete
}

// ClaimsManifestEntry builds a claims manifest entry from a claim.
func ClaimsManifestEntry(claim models.Claim) models.ClaimManifestEntry {
	return models.ClaimManifestEntry{
		ClaimID: claim.ClaimID,
		ChunkID: claim.ChunkID,
	}
}

// RelationsManifestEntry builds a relations manifest entry from a relation.
func RelationsManifestEntry(relation models.Relation) models.RelationManifestEntry {
	return models.RelationManifestEntry{
		RelationID: relation.RelationID,
		ClaimID:    relation.ClaimID,
		ChunkID:    relation.ChunkID,
	}
}
