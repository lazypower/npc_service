// Package embedding provides vector embedding generation for claims.
//
// The embedding system supports multiple providers (Ollama, OpenAI) with
// a unified interface. Embeddings are cached to reduce API calls and costs.
//
// Spec reference: lorectl-v2.md §6 (Embedding & Candidate Generation)
package embedding

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
)

// Provider defines the interface for embedding providers.
type Provider interface {
	// Embed generates an embedding vector for a single text.
	Embed(ctx context.Context, text string) ([]float32, error)

	// EmbedBatch generates embedding vectors for multiple texts.
	// Returns embeddings in the same order as input texts.
	EmbedBatch(ctx context.Context, texts []string) ([][]float32, error)

	// ModelID returns the model identifier used for embeddings.
	ModelID() string

	// Dimensions returns the dimensionality of the embedding vectors.
	Dimensions() int

	// Fingerprint returns a unique identifier for this provider configuration.
	// Used for cache invalidation when provider settings change.
	Fingerprint() string
}

// Config holds configuration for embedding providers.
type Config struct {
	// Provider type: "ollama" or "openai"
	Provider string `yaml:"provider"`

	// Model identifier (e.g., "nomic-embed-text", "text-embedding-3-small")
	ModelID string `yaml:"model_id"`

	// Base URL for the API (e.g., "http://localhost:11434" for Ollama)
	BaseURL string `yaml:"base_url"`

	// API key (required for OpenAI, optional for Ollama)
	APIKey string `yaml:"api_key"`

	// Expected embedding dimensions (for validation)
	Dimensions int `yaml:"dimensions"`

	// Batch size for batch embedding requests
	BatchSize int `yaml:"batch_size"`

	// Whether to enable caching
	CacheEnabled bool `yaml:"cache_enabled"`

	// Cache directory (defaults to workspace/embeddings/)
	CacheDir string `yaml:"cache_dir"`

	// Request timeout in seconds
	TimeoutSeconds int `yaml:"timeout_seconds"`
}

// DefaultConfig returns a default embedding configuration for Ollama.
func DefaultConfig() Config {
	return Config{
		Provider:       "ollama",
		ModelID:        "nomic-embed-text",
		BaseURL:        "http://localhost:11434",
		Dimensions:     768,
		BatchSize:      32,
		CacheEnabled:   true,
		CacheDir:       "./workspace/embeddings",
		TimeoutSeconds: 30,
	}
}

// Fingerprint computes a unique fingerprint for this configuration.
func (c Config) Fingerprint() string {
	data := fmt.Sprintf("%s:%s:%s:%d", c.Provider, c.ModelID, c.BaseURL, c.Dimensions)
	hash := sha256.Sum256([]byte(data))
	return hex.EncodeToString(hash[:8])
}

// NewProvider creates an embedding provider based on configuration.
func NewProvider(cfg Config) (Provider, error) {
	switch cfg.Provider {
	case "ollama":
		return NewOllamaProvider(cfg)
	case "openai":
		return NewOpenAIProvider(cfg)
	default:
		return nil, fmt.Errorf("unknown embedding provider: %s", cfg.Provider)
	}
}

// CosineSimilarity computes the cosine similarity between two vectors.
// Returns a value between -1 and 1, where 1 means identical.
func CosineSimilarity(a, b []float32) float32 {
	if len(a) != len(b) {
		return 0
	}

	var dotProduct, normA, normB float32
	for i := range a {
		dotProduct += a[i] * b[i]
		normA += a[i] * a[i]
		normB += b[i] * b[i]
	}

	if normA == 0 || normB == 0 {
		return 0
	}

	return dotProduct / (sqrt(normA) * sqrt(normB))
}

// sqrt is a simple square root for float32.
func sqrt(x float32) float32 {
	if x <= 0 {
		return 0
	}
	// Newton's method
	z := x / 2
	for i := 0; i < 10; i++ {
		z = z - (z*z-x)/(2*z)
	}
	return z
}

// EmbeddingResult holds an embedding with its metadata.
type EmbeddingResult struct {
	Text        string    `json:"text"`
	Embedding   []float32 `json:"embedding"`
	Fingerprint string    `json:"fingerprint"`
	FromCache   bool      `json:"-"`
}
