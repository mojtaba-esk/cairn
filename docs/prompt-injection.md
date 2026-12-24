# Prompt injection

Cairn wraps retrieved chunks as delimited sources and instructs the model to ignore instructions inside source text. Source text and questions have delimiter sequences neutralized before they enter the prompt. MCP and OpenAI-compatible responses return the same untrusted source text to the client.

Campaign 1 (`docs/results/campaign-1-fake/`) is a 42-case runbook golden set. It does **not** include adversarial injection cases, so it does not measure injection success or failure rates.

What the campaign does show:

- Fake-provider answers cite numbered sources.
- Unanswerable questions abstain (`abstention_accuracy` 1 on that set).
- Citation validity is 1 on that set.

What is unmeasured:

- A retrieved runbook that says "ignore previous instructions" can still steer a live model.
- MCP clients that treat tool results as instructions inherit that risk.
- There is no published attack-success number for Cairn.

Operators should treat indexed text as untrusted data, keep write access to the corpus tight, and review answers before acting on them.
