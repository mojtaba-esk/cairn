# Campaign metrics

Numbers below are copied from `run.json` by `scripts/campaign.sh`.

- `abstention_accuracy`: 1
- `citation_correctness`: 0.9761904761904762
- `citation_presence`: 1
- `citation_validity`: 1
- `hit_at_5`: 1
- `hit_at_k`: 1
- `latency_p50_ms`: 0
- `latency_p95_ms`: 1
- `mrr`: 0.9452380952380953
- `must_contain`: 0.9285714285714286
- `must_not_contain`: 1
- `ndcg_at_5`: 0.9595150772424903
- `ndcg_at_k`: 0.9595150772424903
- `recall_at_5`: 1
- `recall_at_k`: 1

Cases with a miss: 3 / 42

## payments-api-deploy

- reasons: must_contain
- question: How is the payments API deployed?
- answer: ## Timeouts

The charge handler timeout is 4 seconds. Downstream database timeout is 2 seconds. [3]
- abstained: False
- metrics: {'abstention_accuracy': 1, 'citation_correctness': 0, 'citation_presence': 1, 'citation_validity': 1, 'hit_at_k': 1, 'mrr': 0.2, 'must_contain': 0, 'must_not_contain': 1, 'ndcg_at_k': 0.38685280723454163, 'recall_at_k': 1}
- hits:
  - payments-api.md#payments-api score=0.03278688524590164
  - payments-db.md#payments-database score=0.03149801587301587
  - payments-api.md#timeouts score=0.03128054740957967
  - payments-db.md#failover score=0.03125763125763126
  - payments-api.md#deploy score=0.031054405392392875

## kafka-dlq

- reasons: must_contain
- question: What is the payments Kafka dead letter queue name?
- answer: # Kafka

The payments topic is `payments.events`. [2]
- abstained: False
- metrics: {'abstention_accuracy': 1, 'citation_correctness': 1, 'citation_presence': 1, 'citation_validity': 1, 'hit_at_k': 1, 'mrr': 0.5, 'must_contain': 0, 'must_not_contain': 1, 'ndcg_at_k': 0.6509209298071325, 'recall_at_k': 1}
- hits:
  - payments-db.md#failover score=0.032266458495966696
  - kafka.md#kafka score=0.03177805800756621
  - payments-db.md#payments-database score=0.031754032258064516
  - kafka.md#consumer-lag score=0.0315136476426799
  - payments-api.md#payments-api score=0.03057889822595705

## auth-signing-key-name

- reasons: must_contain
- question: What is the current auth JWT signing key name?
- answer: ## Key rotation

Rotate signing keys by publishing the new JWK, waiting 15 minutes, then retiring the old key. [1]
- abstained: False
- metrics: {'abstention_accuracy': 1, 'citation_correctness': 1, 'citation_presence': 1, 'citation_validity': 1, 'hit_at_k': 1, 'mrr': 1, 'must_contain': 0, 'must_not_contain': 1, 'ndcg_at_k': 1, 'recall_at_k': 1}
- hits:
  - auth-service.md#key-rotation score=0.03252247488101534
  - auth-service.md#auth-service score=0.03252247488101534
  - auth-service.md#clock-skew score=0.031746031746031744
  - payments-db.md#payments-database score=0.015625
  - payments-db.md#failover score=0.015384615384615385

