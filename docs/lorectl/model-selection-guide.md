# LoreCTL Model Selection Guide

This document provides guidance on selecting LLM models for the lorectl extraction pipeline, based on extensive testing with various model configurations.

## Executive Summary

The lorectl pipeline has different requirements at each phase. Our testing found that **no single model excels at all phases** - a mixed-model approach produces the best results:

| Phase | Recommended Model | Rationale |
|-------|-------------------|-----------|
| Phase 0 (Eligibility) | qwen3:8b | Good at identifying extractable content |
| Phase 1 (Claims) | qwen3:8b | Generous extraction, works with fuzzy matching |
| Phase 2 (Relations) | mistral-small3.1 | Excellent format adherence |
| Phases 3-5 (Entities) | llama3:8b | Reliable classification |

## Phase Requirements

### Phase 0: Eligibility Check

**Task:** Determine if a chunk contains extractable factual content.

**Output format:** Exactly 3 lines with `eligible_for_extraction`, `reason`, and `confidence`.

**Model characteristics needed:**
- Strict format adherence (exactly 3 lines)
- Good at distinguishing factual content from metadata/boilerplate

**Testing results:**

| Model | Format Adherence | False Negatives | Notes |
|-------|------------------|-----------------|-------|
| llama3:8b | Poor | Low | Often outputs 4+ lines |
| mistral-small3.1 | Excellent | High | Marked valid docs as ineligible |
| qwen3:8b | Good | Low | Best balance |

**Recommendation:** `qwen3:8b` - correctly identifies eligible content without false negatives.

---

### Phase 1: Claim Extraction

**Task:** Extract factual claims with verbatim evidence from the source text.

**Output format:** Bullet list with `claim | evidence | full_sentence`.

**Model characteristics needed:**
- Thorough extraction (finds many claims)
- Evidence accuracy (copies text exactly)

**Critical finding:** Most models paraphrase evidence despite "verbatim" instructions. This required implementing **fuzzy evidence matching** (70% word overlap threshold) to handle:
- Verb tense changes ("supplying" → "supply")
- Minor word order changes
- Punctuation differences

**Testing results:**

| Model | Claims Extracted | Evidence Accuracy | Notes |
|-------|------------------|-------------------|-------|
| mistral-nemo:12b | 2 | Exact | Too conservative |
| mistral-small3.1 | 2-4 | Near-exact | Too conservative |
| llama3:8b | 4-6 | Paraphrased | Fails strict matching |
| qwen3:8b | 6-19 | Paraphrased | Best with fuzzy matching |
| qwen3:30b | 8-20 | Paraphrased | Similar to 8b, slower |

**Recommendation:** `qwen3:8b` with fuzzy matching enabled - extracts the most claims while fuzzy matching handles paraphrasing.

---

### Phase 2: Relation Extraction

**Task:** Extract subject-verb-object triples from claims with supporting evidence.

**Output format:** `subject | verb | object || "evidence"` (exact format required).

**Model characteristics needed:**
- Strict format adherence (pipe separators, exact structure)
- Accurate triple extraction

**Testing results:**

| Model | Format Adherence | Relation Quality | Notes |
|-------|------------------|------------------|-------|
| qwen3:8b | Poor | Good | Missing RELATIONS: section |
| llama3:8b | Poor | Moderate | Wrong separator format |
| mistral-small3.1 | Excellent | Good | Best format compliance |

**Recommendation:** `mistral-small3.1` - consistently outputs correct format.

---

### Phases 3-5: Entity Classification & Graph Assembly

**Task:** Classify entities by type, resolve duplicates, assemble knowledge graph.

**Model characteristics needed:**
- Reliable entity type classification
- Consistent output format

**Testing results:**

| Model | Classification Accuracy | Empty Responses | Notes |
|-------|------------------------|-----------------|-------|
| qwen3:8b | Good | Frequent | Returns empty on large batches |
| llama3:8b | Good | Rare | Most reliable |
| mistral-small3.1 | Good | Rare | Also reliable |

**Recommendation:** `llama3:8b` - reliable with no empty responses.

---

## Experimental Results

### Test Corpus

| Document | Content Type | Expected Claims |
|----------|--------------|-----------------|
| 00-beshat-lore-forward.md | Faction lore | 15-25 |
| 00-ornata-lore-forward.md | Species lore with "Facts:" sections | 50+ |

### Configuration Comparison

**Configuration A: Single Model (mistral-nemo:12b)**
```
Beshat: 2 claims, 3 entities
Ornata: Failed (Phase 2 parse errors)
```

**Configuration B: Single Model (qwen3:8b)**
```
Beshat: Failed (evidence matching)
Ornata: Failed (evidence matching)
```

**Configuration C: Mixed Models (Optimal)**
```yaml
phase0: qwen3:8b
phase1: qwen3:8b
phase2: mistral-small3.1
base: llama3:8b
```
```
Beshat: 6 claims, 10 relations, 13 entities
Ornata: 19 claims, 19 relations, 31 entities
```

### Consistency Test (Seed=42)

| Run | Claims | Relations | Entities |
|-----|--------|-----------|----------|
| 1 | 6 | 10 | 13 |
| 2 | 6 | 10 | 13 |

**Result:** 100% reproducible with fixed seed.

---

## Model Characteristics Summary

### qwen3:8b
- **Strengths:** Generous extraction, good at finding claims
- **Weaknesses:** Has "thinking mode" that adds variance, poor format adherence
- **Best for:** Phase 0 (eligibility), Phase 1 (claims)
- **Avoid for:** Phase 2 (relations), Phase 3 (classification)

### mistral-small3.1
- **Strengths:** Excellent instruction following, precise format adherence
- **Weaknesses:** Conservative extraction (misses valid claims)
- **Best for:** Phase 2 (relations)
- **Avoid for:** Phase 1 (too conservative)

### llama3:8b
- **Strengths:** Reliable, consistent, no empty responses
- **Weaknesses:** Sometimes outputs extra lines in Phase 0
- **Best for:** Phases 3-5 (entity work)
- **Avoid for:** Phase 0 (format issues)

### mistral-nemo:12b
- **Strengths:** Exact evidence matching (no paraphrasing)
- **Weaknesses:** Very conservative (extracts few claims)
- **Best for:** High-precision scenarios where fewer claims is acceptable
- **Avoid for:** General use (too conservative)

---

## Configuration Recommendations

### Standard Configuration (Recommended)

```yaml
llm:
  base_url: "http://localhost:11434/api"
  model: "llama3:8b"
  seed: 42
  timeout: "300s"
  temperature: 0

phases:
  phase0:
    model: "qwen3:8b"
    timeout: "120s"
    seed: 42
    temperature: 0
  phase1:
    model: "qwen3:8b"
    timeout: "300s"
    seed: 42
    temperature: 0
  phase2:
    model: "mistral-small3.1"
    timeout: "300s"
    seed: 42
    temperature: 0
```

**Required models:**
```bash
ollama pull qwen3:8b
ollama pull mistral-small3.1
ollama pull llama3:8b
```

### High-Precision Configuration

For scenarios requiring exact evidence matching (no fuzzy matching):

```yaml
phases:
  phase1:
    model: "mistral-nemo:12b"  # Exact evidence, fewer claims
```

### Resource-Constrained Configuration

For systems with limited VRAM:

```yaml
llm:
  model: "llama3:8b"  # Use for all phases

phases:
  phase0:
    model: "llama3:8b"
  phase1:
    model: "llama3:8b"
  phase2:
    model: "llama3:8b"
```

**Trade-off:** Lower claim extraction, some Phase 0 format issues.

---

## Troubleshooting

### "Evidence not found in chunk"

**Cause:** Model paraphrased instead of copying verbatim.

**Solutions:**
1. Ensure fuzzy matching is enabled (default in v2.3+)
2. Try a model with better verbatim compliance (mistral-nemo)
3. Lower fuzzy threshold if too strict (default: 70%)

### "Expected 3 lines, got 4" (Phase 0)

**Cause:** Model added extra output lines.

**Solutions:**
1. Switch to qwen3:8b for Phase 0
2. Increase retries (model may succeed on retry)

### "RELATIONS: section not found" (Phase 2)

**Cause:** Model didn't follow output format.

**Solutions:**
1. Switch to mistral-small3.1 for Phase 2
2. Check if model supports structured output

### Empty LLM responses (Phase 3)

**Cause:** Some models return empty on large entity batches.

**Solutions:**
1. Use llama3:8b for base model
2. Reduce batch size in entity classification

---

## Appendix: Full Test Matrix

| Config | Phase 0 | Phase 1 | Phase 2 | Base | Beshat Claims | Ornata Claims | Status |
|--------|---------|---------|---------|------|---------------|---------------|--------|
| A | llama3 | mistral-nemo | mistral-nemo | mistral-nemo | 2 | - | Partial |
| B | llama3 | qwen3 | qwen3 | qwen3 | Fail | Fail | Failed |
| C | llama3 | llama3 | llama3 | llama3 | Fail | Fail | Failed |
| D | llama3 | mistral-small | mistral-small | llama3 | Fail | - | Failed |
| E | qwen3 | qwen3 | mistral-small | llama3 | 6 | 19 | **Success** |
| F | mistral-small | qwen3 | mistral-small | llama3 | - | Fail | Failed |

**Legend:**
- Fail = Phase failed after retries
- `-` = Not tested (earlier phase failed)
- Number = Claims extracted successfully
