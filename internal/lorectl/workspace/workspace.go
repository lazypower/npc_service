package workspace

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"npc_service/internal/lorectl/models"
)

var (
	WorkspaceDir = "workspace"
	ChunksDir    = "workspace/chunks"
)

// InitWorkspace creates workspace directory structure
func InitWorkspace() error {
	if err := os.MkdirAll(ChunksDir, 0755); err != nil {
		return fmt.Errorf("create workspace: %w", err)
	}
	return nil
}

// WriteChunkMetadata writes Phase 0 output (<chunk_id>.json)
// Spec reference: Section 14.1, 13.1
func WriteChunkMetadata(meta *models.ChunkMetadata) error {
	// Ensure schema_version is set
	if meta.SchemaVersion != models.SchemaVersion {
		return fmt.Errorf("invalid schema version: %s (expected %s)", meta.SchemaVersion, models.SchemaVersion)
	}

	path := filepath.Join(ChunksDir, meta.ChunkID+".json")
	return writeJSON(path, meta)
}

// WriteClaims writes Phase 1 output (<chunk_id>_claims.json)
// Spec reference: Section 10.2, 13.1
// NOTE: Wraps claims in ClaimsArray with schema_version
func WriteClaims(chunkID string, claims []models.Claim) error {
	wrapper := models.ClaimsArray{
		SchemaVersion: models.SchemaVersion,
		Claims:        claims,
	}

	path := filepath.Join(ChunksDir, chunkID+"_claims.json")
	return writeJSON(path, wrapper)
}

// WriteRelations writes Phase 2 output (<chunk_id>_relations.json)
// Spec reference: Section 10.3, 13.1
// NOTE: Wraps relations in RelationsArray with schema_version
func WriteRelations(chunkID string, relations []models.Relation) error {
	wrapper := models.RelationsArray{
		SchemaVersion: models.SchemaVersion,
		Relations:     relations,
	}

	path := filepath.Join(ChunksDir, chunkID+"_relations.json")
	return writeJSON(path, wrapper)
}

// WriteDocumentClaims writes merged claims manifest (file.claims.json)
// Spec reference: Section 13.1
// NOTE: This is a MANIFEST (index), not a content store
func WriteDocumentClaims(doc *models.DocumentClaims) error {
	if doc.SchemaVersion != models.SchemaVersion {
		return fmt.Errorf("invalid schema version: %s (expected %s)", doc.SchemaVersion, models.SchemaVersion)
	}

	path := filepath.Join(WorkspaceDir, "file.claims.json")
	return writeJSON(path, doc)
}

// WriteDocumentRelations writes merged relations manifest (file.relations.json)
// Spec reference: Section 13.1
// NOTE: This is a MANIFEST (index), not a content store
func WriteDocumentRelations(doc *models.DocumentRelations) error {
	if doc.SchemaVersion != models.SchemaVersion {
		return fmt.Errorf("invalid schema version: %s (expected %s)", doc.SchemaVersion, models.SchemaVersion)
	}

	path := filepath.Join(WorkspaceDir, "file.relations.json")
	return writeJSON(path, doc)
}

// WriteDocumentChunks writes chunks manifest (file.chunks.json)
// Spec reference: Section 13.1
// NOTE: This is a MANIFEST (index), not a content store
func WriteDocumentChunks(doc *models.DocumentChunks) error {
	if doc.SchemaVersion != models.SchemaVersion {
		return fmt.Errorf("invalid schema version: %s (expected %s)", doc.SchemaVersion, models.SchemaVersion)
	}

	path := filepath.Join(WorkspaceDir, "file.chunks.json")
	return writeJSON(path, doc)
}

// ReadChunkMetadata reads Phase 0 output
func ReadChunkMetadata(chunkID string) (*models.ChunkMetadata, error) {
	path := filepath.Join(ChunksDir, chunkID+".json")
	var meta models.ChunkMetadata
	if err := readJSON(path, &meta); err != nil {
		return nil, err
	}

	// Validate schema version
	if meta.SchemaVersion != models.SchemaVersion {
		return nil, fmt.Errorf("invalid schema version: %s (expected %s)", meta.SchemaVersion, models.SchemaVersion)
	}

	return &meta, nil
}

// ReadClaims reads Phase 1 output
func ReadClaims(chunkID string) ([]models.Claim, error) {
	path := filepath.Join(ChunksDir, chunkID+"_claims.json")
	var wrapper models.ClaimsArray
	if err := readJSON(path, &wrapper); err != nil {
		return nil, err
	}

	// Validate schema version
	if wrapper.SchemaVersion != models.SchemaVersion {
		return nil, fmt.Errorf("invalid schema version: %s (expected %s)", wrapper.SchemaVersion, models.SchemaVersion)
	}

	return wrapper.Claims, nil
}

// ReadRelations reads Phase 2 output
func ReadRelations(chunkID string) ([]models.Relation, error) {
	path := filepath.Join(ChunksDir, chunkID+"_relations.json")
	var wrapper models.RelationsArray
	if err := readJSON(path, &wrapper); err != nil {
		return nil, err
	}

	// Validate schema version
	if wrapper.SchemaVersion != models.SchemaVersion {
		return nil, fmt.Errorf("invalid schema version: %s (expected %s)", wrapper.SchemaVersion, models.SchemaVersion)
	}

	return wrapper.Relations, nil
}

// ChunkExists checks if chunk metadata exists
func ChunkExists(chunkID string) bool {
	path := filepath.Join(ChunksDir, chunkID+".json")
	_, err := os.Stat(path)
	return err == nil
}

// ClaimsExist checks if claims file exists
func ClaimsExist(chunkID string) bool {
	path := filepath.Join(ChunksDir, chunkID+"_claims.json")
	_, err := os.Stat(path)
	return err == nil
}

// RelationsExist checks if relations file exists
func RelationsExist(chunkID string) bool {
	path := filepath.Join(ChunksDir, chunkID+"_relations.json")
	_, err := os.Stat(path)
	return err == nil
}

// WriteWorkspaceMetadata writes workspace metadata (workspace.metadata.json)
func WriteWorkspaceMetadata(configHash string) error {
	now := time.Now().UTC().Format(time.RFC3339)

	// Check if metadata already exists to preserve created_at
	existing, err := ReadWorkspaceMetadata()
	createdAt := now
	if err == nil && existing.CreatedAt != "" {
		createdAt = existing.CreatedAt
	}

	metadata := &models.WorkspaceMetadata{
		SchemaVersion: models.SchemaVersion,
		ConfigHash:    configHash,
		CreatedAt:     createdAt,
		UpdatedAt:     now,
	}

	path := filepath.Join(WorkspaceDir, "workspace.metadata.json")
	return writeJSON(path, metadata)
}

// ReadWorkspaceMetadata reads workspace metadata
func ReadWorkspaceMetadata() (*models.WorkspaceMetadata, error) {
	path := filepath.Join(WorkspaceDir, "workspace.metadata.json")
	var metadata models.WorkspaceMetadata
	if err := readJSON(path, &metadata); err != nil {
		return nil, err
	}

	// Validate schema version
	if metadata.SchemaVersion != models.SchemaVersion {
		return nil, fmt.Errorf("invalid schema version: %s (expected %s)", metadata.SchemaVersion, models.SchemaVersion)
	}

	return &metadata, nil
}

// WorkspaceMetadataExists checks if workspace metadata exists
func WorkspaceMetadataExists() bool {
	path := filepath.Join(WorkspaceDir, "workspace.metadata.json")
	_, err := os.Stat(path)
	return err == nil
}

// CheckConfigChange checks if the configuration has changed since last run
func CheckConfigChange(currentConfigHash string) (bool, error) {
	if !WorkspaceMetadataExists() {
		// No metadata exists, this is a new workspace
		return false, nil
	}

	metadata, err := ReadWorkspaceMetadata()
	if err != nil {
		return false, fmt.Errorf("read workspace metadata: %w", err)
	}

	// Compare hashes
	return metadata.ConfigHash != currentConfigHash, nil
}

// writeJSON atomically writes JSON to file
func writeJSON(path string, v interface{}) error {
	// Write to temp file first
	tmpPath := path + ".tmp"
	f, err := os.Create(tmpPath)
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}

	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		f.Close()
		os.Remove(tmpPath)
		return fmt.Errorf("encode json: %w", err)
	}

	if err := f.Close(); err != nil {
		os.Remove(tmpPath)
		return fmt.Errorf("close temp file: %w", err)
	}

	// Atomic rename
	if err := os.Rename(tmpPath, path); err != nil {
		os.Remove(tmpPath)
		return fmt.Errorf("rename temp file: %w", err)
	}

	return nil
}

// readJSON reads and parses JSON file
func readJSON(path string, v interface{}) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read file: %w", err)
	}

	if err := json.Unmarshal(data, v); err != nil {
		return fmt.Errorf("parse json: %w", err)
	}

	return nil
}

// Phase 10.1: RYR metadata functions

// WriteRYRMetadata writes RYR metadata (<chunk_id>_ryr.json)
func WriteRYRMetadata(ryrMeta *models.RYRMetadata) error {
	path := filepath.Join(ChunksDir, ryrMeta.ChunkID+"_ryr.json")
	return writeJSON(path, ryrMeta)
}

// ReadRYRMetadata reads RYR metadata
func ReadRYRMetadata(chunkID string) (*models.RYRMetadata, error) {
	path := filepath.Join(ChunksDir, chunkID+"_ryr.json")
	var meta models.RYRMetadata
	if err := readJSON(path, &meta); err != nil {
		return nil, err
	}
	return &meta, nil
}

// RYRMetadataExists checks if RYR metadata exists
func RYRMetadataExists(chunkID string) bool {
	path := filepath.Join(ChunksDir, chunkID+"_ryr.json")
	_, err := os.Stat(path)
	return err == nil
}

// Failed claims queue functions

// ReadFailedClaims reads the failed claims queue
func ReadFailedClaims() (*models.FailedClaimsQueue, error) {
	path := filepath.Join(WorkspaceDir, "failed_claims.json")
	var queue models.FailedClaimsQueue
	if err := readJSON(path, &queue); err != nil {
		// Use errors.Is to handle wrapped errors from readJSON
		if errors.Is(err, os.ErrNotExist) {
			// Return empty queue if file doesn't exist
			return &models.FailedClaimsQueue{
				SchemaVersion: models.SchemaVersion,
				UpdatedAt:     time.Now().UTC().Format(time.RFC3339),
				Failed:        []models.FailedClaim{},
			}, nil
		}
		return nil, err
	}
	return &queue, nil
}

// WriteFailedClaims writes the failed claims queue
func WriteFailedClaims(queue *models.FailedClaimsQueue) error {
	queue.SchemaVersion = models.SchemaVersion
	queue.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	path := filepath.Join(WorkspaceDir, "failed_claims.json")
	return writeJSON(path, queue)
}

// AppendFailedClaims adds new failures to the existing queue
func AppendFailedClaims(failures []models.FailedClaim) error {
	queue, err := ReadFailedClaims()
	if err != nil {
		return fmt.Errorf("read existing queue: %w", err)
	}

	queue.Failed = append(queue.Failed, failures...)
	return WriteFailedClaims(queue)
}

// FailedClaimsExist checks if failed claims queue exists
func FailedClaimsExist() bool {
	path := filepath.Join(WorkspaceDir, "failed_claims.json")
	_, err := os.Stat(path)
	return err == nil
}

// Failed relations queue functions

// ReadFailedRelations reads the failed relations queue
func ReadFailedRelations() (*models.FailedRelationsQueue, error) {
	path := filepath.Join(WorkspaceDir, "failed_relations.json")
	var queue models.FailedRelationsQueue
	if err := readJSON(path, &queue); err != nil {
		// Use errors.Is to handle wrapped errors from readJSON
		if errors.Is(err, os.ErrNotExist) {
			// Return empty queue if file doesn't exist
			return &models.FailedRelationsQueue{
				SchemaVersion: models.SchemaVersion,
				UpdatedAt:     time.Now().UTC().Format(time.RFC3339),
				Failed:        []models.FailedRelation{},
			}, nil
		}
		return nil, err
	}
	return &queue, nil
}

// WriteFailedRelations writes the failed relations queue
func WriteFailedRelations(queue *models.FailedRelationsQueue) error {
	queue.SchemaVersion = models.SchemaVersion
	queue.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	path := filepath.Join(WorkspaceDir, "failed_relations.json")
	return writeJSON(path, queue)
}

// AppendFailedRelations adds new failures to the existing queue
func AppendFailedRelations(failures []models.FailedRelation) error {
	queue, err := ReadFailedRelations()
	if err != nil {
		return fmt.Errorf("read existing queue: %w", err)
	}

	queue.Failed = append(queue.Failed, failures...)
	return WriteFailedRelations(queue)
}

// FailedRelationsExist checks if failed relations queue exists
func FailedRelationsExist() bool {
	path := filepath.Join(WorkspaceDir, "failed_relations.json")
	_, err := os.Stat(path)
	return err == nil
}

// ClearFailedRelations removes all failed relations from the queue
func ClearFailedRelations() error {
	queue := &models.FailedRelationsQueue{
		SchemaVersion: models.SchemaVersion,
		UpdatedAt:     time.Now().UTC().Format(time.RFC3339),
		Failed:        []models.FailedRelation{},
	}
	return WriteFailedRelations(queue)
}

// GetFailedRelationsForChunk returns failed relations for a specific chunk
func GetFailedRelationsForChunk(chunkID string) ([]models.FailedRelation, error) {
	queue, err := ReadFailedRelations()
	if err != nil {
		return nil, err
	}

	var result []models.FailedRelation
	for _, f := range queue.Failed {
		if f.ChunkID == chunkID {
			result = append(result, f)
		}
	}
	return result, nil
}

// MarkFailedRelationAbandoned marks a specific failed relation as abandoned
func MarkFailedRelationAbandoned(chunkID, rawLine string) error {
	queue, err := ReadFailedRelations()
	if err != nil {
		return err
	}

	for i := range queue.Failed {
		if queue.Failed[i].ChunkID == chunkID && queue.Failed[i].RawLine == rawLine {
			queue.Failed[i].Abandoned = true
		}
	}

	return WriteFailedRelations(queue)
}
