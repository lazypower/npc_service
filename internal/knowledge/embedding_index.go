package knowledge

import (
	"fmt"
	"log"

	"npc_service/internal/lorectl/export/loreengine/embindex"
)

// EmbeddingIndex provides runtime access to pre-computed fact embeddings.
type EmbeddingIndex struct {
	embeddings map[string][]float32 // graphClaimID → vector
	header     embindex.IndexHeader
	enabled    bool
}

// LoadEmbeddingIndex loads an embedding index from the specified path.
// Returns a disabled index (with enabled=false) if the file doesn't exist.
func LoadEmbeddingIndex(path string) (*EmbeddingIndex, error) {
	if path == "" {
		return &EmbeddingIndex{enabled: false}, nil
	}

	reader, err := embindex.OpenIndex(path)
	if err != nil {
		return nil, fmt.Errorf("load embedding index: %w", err)
	}
	defer reader.Close()

	idx := &EmbeddingIndex{
		embeddings: reader.All(),
		header:     reader.Header(),
		enabled:    true,
	}

	log.Printf("Loaded embedding index: %d entries, model=%s, dimensions=%d",
		len(idx.embeddings), idx.header.ModelName, idx.header.Dimensions)

	return idx, nil
}

// GetFactEmbedding returns the embedding for a fact by its GraphClaimID.
func (idx *EmbeddingIndex) GetFactEmbedding(graphClaimID string) ([]float32, bool) {
	if !idx.enabled || idx.embeddings == nil {
		return nil, false
	}
	emb, ok := idx.embeddings[graphClaimID]
	return emb, ok
}

// Enabled returns true if the embedding index is loaded and usable.
func (idx *EmbeddingIndex) Enabled() bool {
	return idx.enabled
}

// Dimensions returns the dimensionality of the embedding vectors.
func (idx *EmbeddingIndex) Dimensions() int {
	if !idx.enabled {
		return 0
	}
	return int(idx.header.Dimensions)
}

// ModelName returns the embedding model name.
func (idx *EmbeddingIndex) ModelName() string {
	if !idx.enabled {
		return ""
	}
	return idx.header.ModelName
}

// Fingerprint returns the embedding model fingerprint.
func (idx *EmbeddingIndex) Fingerprint() string {
	if !idx.enabled {
		return ""
	}
	return idx.header.Fingerprint
}

// NumEntries returns the number of fact embeddings in the index.
func (idx *EmbeddingIndex) NumEntries() int {
	if !idx.enabled {
		return 0
	}
	return len(idx.embeddings)
}

// ValidateAgainstProvider checks if the index is compatible with a given provider.
// Returns an error describing the mismatch, or nil if compatible.
func (idx *EmbeddingIndex) ValidateAgainstProvider(fingerprint string, modelID string, dimensions int) error {
	if !idx.enabled {
		return fmt.Errorf("embedding index not loaded")
	}

	// Check fingerprint match
	if idx.header.Fingerprint != fingerprint {
		return fmt.Errorf("fingerprint mismatch: index=%s, provider=%s (model: index=%s, provider=%s)",
			idx.header.Fingerprint, fingerprint, idx.header.ModelName, modelID)
	}

	// Check dimensions match
	if int(idx.header.Dimensions) != dimensions {
		return fmt.Errorf("dimension mismatch: index=%d, provider=%d",
			idx.header.Dimensions, dimensions)
	}

	return nil
}

// AllEmbeddings returns all fact embeddings as a map (for bulk operations).
func (idx *EmbeddingIndex) AllEmbeddings() map[string][]float32 {
	if !idx.enabled || idx.embeddings == nil {
		return nil
	}
	// Return a copy to prevent modification
	result := make(map[string][]float32, len(idx.embeddings))
	for k, v := range idx.embeddings {
		result[k] = v
	}
	return result
}
