package chunk

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"regexp"
	"strings"

	"npc_service/internal/lorectl/metadata"
	"npc_service/internal/lorectl/models"
	"npc_service/internal/lorectl/normalize"
)

var chunkIDRegex = regexp.MustCompile(`^[0-9a-f]{16}$`)

// ChunkDocument splits a document into chunks with deterministic IDs
// Spec reference: Section 1.1, 1.2
func ChunkDocument(path string, maxTokens int) ([]models.Chunk, error) {
	// Read file
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read file: %w", err)
	}

	// Split into chunks (paragraph-based for now)
	sanitized := normalize.NormalizeForChunking(string(content))
	chunks := splitByParagraphs(sanitized, maxTokens)

	// Assign deterministic IDs
	result := make([]models.Chunk, len(chunks))
	byteOffset := 0
	tokenOffset := 0

	for i, chunkContent := range chunks {
		chunkID := ComputeChunkID(chunkContent)

		// Validate chunk ID format (Invariant 1)
		if !chunkIDRegex.MatchString(chunkID) {
			return nil, fmt.Errorf("invalid chunk ID format: %s", chunkID)
		}

		tokenCount := estimateTokens(chunkContent)

		result[i] = models.Chunk{
			ChunkID:      chunkID,
			Content:      chunkContent,
			OffsetBytes:  byteOffset,
			OffsetTokens: tokenOffset,
			LengthTokens: tokenCount,
		}

		byteOffset += len(chunkContent)
		tokenOffset += tokenCount
	}

	return result, nil
}

// ChunkDocumentDualPass performs dual-pass loading with metadata binding
// Pass A: Extract raw metadata
// Pass B: Sanitize, chunk, and bind metadata
func ChunkDocumentDualPass(path string, maxTokens int) ([]models.Chunk, *metadata.RawMetadata, error) {
	// Pass A: Raw metadata extraction
	rawMeta, err := metadata.ExtractRawMetadata(path)
	if err != nil {
		return nil, nil, fmt.Errorf("extract raw metadata: %w", err)
	}

	// Pass B: Sanitized chunking (existing logic)
	sanitized := normalize.NormalizeForChunking(rawMeta.RawText)
	chunks := splitByParagraphs(sanitized, maxTokens)

	// Compute sanitized hash
	sanitizedHash := sha256.Sum256([]byte(sanitized))
	sanitizedHashStr := hex.EncodeToString(sanitizedHash[:])
	_ = sanitizedHashStr // Will be used in metadata binding

	// Assign deterministic IDs and bind metadata
	result := make([]models.Chunk, len(chunks))
	byteOffset := 0
	tokenOffset := 0

	for i, chunkContent := range chunks {
		chunkID := ComputeChunkID(chunkContent)

		if !chunkIDRegex.MatchString(chunkID) {
			return nil, nil, fmt.Errorf("invalid chunk ID format: %s", chunkID)
		}

		tokenCount := estimateTokens(chunkContent)

		result[i] = models.Chunk{
			ChunkID:      chunkID,
			Content:      chunkContent,
			OffsetBytes:  byteOffset,
			OffsetTokens: tokenOffset,
			LengthTokens: tokenCount,
		}

		byteOffset += len(chunkContent)
		tokenOffset += tokenCount
	}

	return result, rawMeta, nil
}

// ComputeChunkID generates deterministic 64-bit ID
// Spec reference: Section 1.2
// Invariant: sha256(chunk_content)[0:8] → 16 hex chars
func ComputeChunkID(content string) string {
	sanitized := normalize.NormalizeForChunking(content)
	hash := sha256.Sum256([]byte(sanitized))
	return hex.EncodeToString(hash[:8])
}

// ValidateChunkID checks if a chunk ID matches the expected format
func ValidateChunkID(chunkID string) error {
	if !chunkIDRegex.MatchString(chunkID) {
		return fmt.Errorf("invalid chunk ID format: %s (expected 16 hex chars)", chunkID)
	}
	return nil
}

// splitByParagraphs implements paragraph-based chunking
// Spec reference: Section 18.1
func splitByParagraphs(content string, maxTokens int) []string {
	// Simple implementation: split on double newlines, respect maxTokens
	paragraphs := strings.Split(content, "\n\n")

	var chunks []string
	var currentChunk strings.Builder
	currentTokens := 0

	for _, paragraph := range paragraphs {
		paragraph = strings.TrimSpace(paragraph)
		if paragraph == "" {
			continue
		}

		paragraphTokens := estimateTokens(paragraph)

		// If this paragraph alone exceeds maxTokens, split it further
		if paragraphTokens > maxTokens {
			// If we have content in current chunk, finalize it
			if currentChunk.Len() > 0 {
				chunks = append(chunks, currentChunk.String())
				currentChunk.Reset()
				currentTokens = 0
			}

			// Split large paragraph by sentences
			sentences := strings.Split(paragraph, ". ")
			for i, sentence := range sentences {
				if i < len(sentences)-1 {
					sentence += "."
				}
				sentence = strings.TrimSpace(sentence)
				if sentence == "" {
					continue
				}

				sentenceTokens := estimateTokens(sentence)
				if currentTokens+sentenceTokens > maxTokens && currentChunk.Len() > 0 {
					chunks = append(chunks, currentChunk.String())
					currentChunk.Reset()
					currentTokens = 0
				}

				if currentChunk.Len() > 0 {
					currentChunk.WriteString(" ")
				}
				currentChunk.WriteString(sentence)
				currentTokens += sentenceTokens
			}
		} else {
			// Check if adding this paragraph would exceed limit
			if currentTokens+paragraphTokens > maxTokens && currentChunk.Len() > 0 {
				chunks = append(chunks, currentChunk.String())
				currentChunk.Reset()
				currentTokens = 0
			}

			if currentChunk.Len() > 0 {
				currentChunk.WriteString("\n\n")
			}
			currentChunk.WriteString(paragraph)
			currentTokens += paragraphTokens
		}
	}

	// Add final chunk if it has content
	if currentChunk.Len() > 0 {
		chunks = append(chunks, currentChunk.String())
	}

	// If no chunks were created, return the entire content as one chunk
	if len(chunks) == 0 {
		chunks = []string{content}
	}

	return chunks
}

// estimateTokens provides rough token count
// Note: This is tokenizer-agnostic per Section 18.1
func estimateTokens(content string) int {
	// Rough estimate: 1 token ≈ 4 characters
	// This is a conservative estimate that works across different tokenizers
	return len(content) / 4
}
