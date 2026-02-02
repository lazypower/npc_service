# Lorectl Exit Codes

Exit codes match `internal/lorectl/exitcodes`.

- `1` Usage error (invalid CLI arguments)
- `2` Filesystem error (workspace read/write failures or corrupted artifacts)
- `3` Chunking failure
- `4` Phase 0 output error
- `5` Phase 1 output error
- `6` Phase 2 output error
- `7` LLM error
