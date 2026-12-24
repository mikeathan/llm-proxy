---
subsystem: orchestrator
specs: [SPEC-005]
---

# Inference, budgets, providers and performance

Choosing and running models: token budgets, providers and failover, local llama.cpp, run lanes and model residency, inference performance.

Start here, then open only what the task needs.

| | |
|---|---|
| **Contract (current behavior)** | [SPEC-005](../SPECS/orchestrator.md) |
| **Code** | `backend/internal/core/orchestrator/`, `backend/internal/core/llm/`, `backend/internal/core/runlane/`, `backend/internal/core/modelhub/` (Hugging Face search and downloads), `backend/internal/core/modeltune/` (values in force, the quick and full tune) |
| **Architecture** | [map](../architecture/map.md) · [contracts](../architecture/contracts.md) · [checklists](../architecture/checklists.md) · [pitfalls](../architecture/pitfalls.md) — search pitfalls for: budget, max_tokens, provider, lane, residency |
| **Decisions (why)** | [ADR-0179](../decisions/ADR-0179-a-tune-of-a-local-model-is-an-idle-hold-and-not-a-job.md) A tune of a local model is an idle hold, not a job in the lane · [ADR-0167](../decisions/ADR-0167-a-build-is-held-to-what-the-model-writes-not-to-one-models-pace.md) A build is held to what the model writes, not to one model's pace and habits · [ADR-0164](../decisions/ADR-0164-models-are-found-on-hugging-face-and-downloaded-by-the-service-into-the-owners-model-folder.md) Models are found on Hugging Face and downloaded by the service into the owner's model folder<br>[ADR-0004](../decisions/ADR-0004-explicit-primary-and-fallback-model.md) No model auto-bootstrap; explicit primary and fallback<br>[ADR-0138](../decisions/ADR-0138-the-usage-ledger-extends-the-model-call-counts-instead-of-adding-a-sqlite-store.md) The usage ledger extends the model call counts instead of adding a SQLite store |
| **Open plans (next)** | [`orchestrator/tune-this-model-handoff-2026-12-24.md`](../PLANS/orchestrator/tune-this-model-handoff-2026-12-24.md)<br>[`orchestrator/hugging-face-models-handoff-2026-12-22.md`](../PLANS/orchestrator/hugging-face-models-handoff-2026-12-22.md)<br>[`orchestrator/local-and-cloud-inference-performance.md`](../PLANS/orchestrator/local-and-cloud-inference-performance.md)<br>[`orchestrator/auto-model-router.md`](../PLANS/orchestrator/auto-model-router.md)<br>[`orchestrator/cost-and-savings-ledger.md`](../PLANS/orchestrator/cost-and-savings-ledger.md)<br>[`orchestrator/cloud-safety-threshold-decoupling.md`](../PLANS/orchestrator/cloud-safety-threshold-decoupling.md) · [tune this model](../PLANS/orchestrator/tune-this-model.md) (proposed) |
| **Learnings (tried before)** | [`learnings/orchestrator.md`](../learnings/orchestrator.md) — read before proposing an approach |
| **Evidence (audits, evals)** | [`2026-10-09-local-prompt-cache.md`](../audits/2026-10-09-local-prompt-cache.md)<br>[`known-performance-findings.md`](../audits/known-performance-findings.md)<br>[`2026-11-26-assistant-automations-service-review.md`](../audits/2026-11-26-assistant-automations-service-review.md) (B1–B5: model start/stop races, a log-level change restarts the model, opencode header) |
| **Skills** | [`provider-integration`](../../.agents/skills/provider-integration/SKILL.md), [`llamacpp-setup`](../../.agents/skills/llamacpp-setup/SKILL.md) |
| **Guides** | — |
| **Archived plans** | [`ARCHIVE/orchestrator/`](../PLANS/ARCHIVE/orchestrator/); others by topic in [`ARCHIVE/README.md`](../PLANS/ARCHIVE/README.md) |
