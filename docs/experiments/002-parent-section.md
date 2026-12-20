# Experiment 002: parent-section expansion

Date registered: 2026-12-20  
Status: opt-in only; default unchanged

## Hypothesis

Small heading chunks hide sibling facts in the same document. Expanding each retrieved hit to the rest of its document, capped by the token budget, should let generation see `10% canary`, `payments.events.dlq`, and `auth-signing-2026`.

## Measurement

Artifact: `eval/runs/exp-002-parent.json`.

| Metric | Baseline | Parent section |
|---|---|---|
| `must_contain` | 0.9285714285714286 | 1 |
| `mrr` | 0.9452380952380953 | 0.9452380952380953 |
| `hit_at_5` | 1 | 1 |
| `abstention_accuracy` | 1 | 1 |
| `citation_validity` | 1 | 1 |
| `citation_correctness` | 0.9761904761904762 | 0.9285714285714286 |

The three baseline `must_contain` misses disappeared. Citation correctness fell because fake-chat cited the document-title chunk after every hit from that file contained the same expanded text.

## Verdict

Not adopted as a default. `retrieve.parent_section` stays off. The flag remains available for corpora where answer completeness matters more than heading-level citation correctness. A later campaign can revisit this with a generator that cites the section containing the quoted fact.
