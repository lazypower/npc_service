# Chunking Strategy

lorectl splits documents into token-limited chunks to keep extraction stable and reproducible.

Key points:
- Chunk IDs are deterministic and derived from the chunk content.
- Chunk manifests store offsets and lengths (no raw content).
- Each chunk is processed independently for Phase 0, 1, and 2.
- Phase 10.1 uses dual-pass loading: raw text is preserved for metadata and context windows, while sanitized text is used for LLM extraction.

Chunk size defaults to `models.DefaultChunkSize` and can be adjusted in code if needed.
