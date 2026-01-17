# Determinism in lorectl

lorectl is designed to be deterministic for identical inputs and configuration. The following rules preserve determinism:

- Phase 0 outputs are parsed into strict, validated fields.
- Claim IDs are computed from `claim_text` plus byte offsets.
- Relation IDs are ordinal (`<chunk_id>_<index>`) and generated in order.
- Evidence offsets are computed from the original chunk text, not LLM output.

If the underlying text changes, IDs and offsets can change, which is expected.
