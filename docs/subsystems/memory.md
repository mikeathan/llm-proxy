---
subsystem: memory
specs: [SPEC-004]
---

# Memory

Facts the assistant keeps about the user and workspaces: storage tiers, hot-memory injection, search, capture and review.

Start here, then open only what the task needs.

| | |
|---|---|
| **Contract (current behavior)** | [SPEC-004](../SPECS/memory.md) |
| **Code** | `backend/internal/platform/memory/`, `backend/internal/core/memorycapture/`, `backend/internal/core/tools/memory_tools.go`, `backend/internal/core/assistant/hot_memory.go` |
| **Architecture** | [map](../architecture/map.md) · [contracts](../architecture/contracts.md) · [checklists](../architecture/checklists.md) · [pitfalls](../architecture/pitfalls.md) — search pitfalls for: memory, MemoryStore, FTS5, inject |
| **Decisions (why)** | [ADR-0141](../decisions/ADR-0141-memory-consolidation-reaches-the-owner-as-repeated-facts-in-clean-up-not-as-a-proposal-store-or-a-model-pass.md) Repeated facts in Clean-up; [ADR-0135](../decisions/ADR-0135-a-chats-memory-block-is-frozen-for-the-whole-chat-and-later-saves-reach-the-model-at-the-end-of-the-message.md) The memory block is frozen for the whole chat; [ADR-0126](../decisions/ADR-0126-the-memory-block-gives-way-on-a-small-local-window-so-the-fixed-parts-of-a-request-are-the-only-hard-limit.md) Memory gives way on a small local window; [ADR-0005](../decisions/ADR-0005-no-llm-rewrite-on-the-run-path.md) No extra LLM call on the run path to apply memory; [ADR-0121](../decisions/ADR-0121-stale-facts-are-archived-only-on-the-owners-approval-and-no-scheduled-sweep-is-built-until-the-proposals-have-run-for-a-month.md) Stale facts are archived only on the owner's approval, no scheduled sweep yet; [ADR-0120](../decisions/ADR-0120-memory-reaches-the-model-through-a-budgeted-frozen-index-and-the-same-path-serves-local-and-cloud-models.md) Memory reaches the model through a budgeted frozen index |
| **Open plans (next)** | [`memory/memory-gaps-plan.md`](../PLANS/memory/memory-gaps-plan.md)<br>[`memory/assistant-memory-capture.md`](../PLANS/memory/assistant-memory-capture.md)<br>[`memory/memory-consolidation.md`](../PLANS/memory/memory-consolidation.md)<br>[`memory/memory-recall-handoff-2026-12-06.md`](../PLANS/memory/memory-recall-handoff-2026-12-06.md)<br>[`memory/memory-improvements-implementation-plan.md`](../PLANS/memory/memory-improvements-implementation-plan.md)<br>[`memory/memory-recall-and-dream-plan.md`](../PLANS/memory/memory-recall-and-dream-plan.md) |
| **Learnings (tried before)** | [`learnings/memory.md`](../learnings/memory.md) — read before proposing an approach |
| **Evidence (audits, evals)** | [`2026-10-15-next-work-analysis.md`](../audits/2026-10-15-next-work-analysis.md)<br>[`memory-injection-investigation.md`](../audits/memory-injection-investigation.md)<br>[`remove-memory-rewriter.md`](../audits/remove-memory-rewriter.md) |
| **Skills** | [`memory-system`](../../.agents/skills/memory-system/SKILL.md) |
| **Guides** | [`guides/memory-testing.md`](../guides/memory-testing.md) |
| **Archived plans** | [`ARCHIVE/memory/`](../PLANS/ARCHIVE/memory/); others by topic in [`ARCHIVE/README.md`](../PLANS/ARCHIVE/README.md) |
