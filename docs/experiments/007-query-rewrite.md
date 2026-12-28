# Experiment 007: query rewrite

Date registered: 2026-12-20  
Status: registered; not adopted

## Hypothesis

Rewriting short questions with an LLM could improve retrieval of paraphrases.

## Why it was not run on the published fake campaign

The CI gate uses fake chat. A rewrite step would either no-op or invent tokens that the fake embedder hashes, which would not measure the production claim. Live Ollama rewrite was deferred so the gate stays deterministic.

## Verdict

Rejected for default-on. `retrieve.rewrite` is implemented and stays off for the fake CI gate. A live-model campaign can turn it on and must report latency and token cost.
