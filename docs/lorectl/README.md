# Lorectl Documentation

Welcome to the lorectl CLI documentation. Use these guides based on what you need:

- Tutorials: step-by-step walkthroughs to get started quickly.
- How-to guides: focused recipes for common tasks.
- Reference: command and file format details.
- Explanations: background and rationale for how lorectl works.

## Directory Inputs (Phase 10.3)
lorectl commands accept a file path or a directory path. When you pass a directory, lorectl walks it recursively, processes only `.md` and `.txt` files, skips hidden paths, and processes files in lexicographic order for deterministic runs.

## Tutorials
- [Quickstart](tutorials/quickstart.md)

## How-to Guides
- [Resume a run](how-to/resume-run.md)
- [Use a custom LLM endpoint](how-to/custom-llm.md)
- [Debug relation quality and context windows](how-to/debug-relation-quality-and-context.md)

## Reference
- [CLI reference](reference/cli.md)
- [Workspace schema](reference/workspace-schema.md)
- [Exit codes](reference/exit-codes.md)

## Explanations
- [Determinism](explanations/determinism.md)
- [Chunking strategy](explanations/chunking-strategy.md)
