# ADR 0009: Token counting

- **Status:** Accepted
- **Date:** 2026-12-20

## Context

Chunking and context packing need a token budget. The brief asks for a pluggable counter, a documented approximation by default, and an exact tokenizer only if a maintained Go library exists.

Checked on 2026-12-20: `pkoukk/tiktoken-go` is effectively unmaintained. Forks exist (`localit-io/tiktoken-go`, Weaviate’s fork) with small user bases. Exact counts also vary by model family (OpenAI vs Ollama vs Anthropic).

## Decision

Ship a **pluggable `TokenCounter`**. Default implementation is a documented approximation: Unicode rune count divided by 4, minimum 1 for non-empty text. No tokenizer dependency in v0.1. An exact counter can be added later behind the same interface.

## Consequences

- Budgets are slightly wrong versus any specific model. Docs state that.
- Chunk size and packing tests use the same approximation, so they stay deterministic.
- Cost estimates that depend on tokens are labeled estimates.
