---
subsystem: agent-harness
last_updated: 2026-12-22
---

# Learnings — Docs and the coding-agent harness

What was tried and what happened. Read before proposing an approach in this area; add a line when a run,
eval, audit or merged phase teaches something (newest last within each section). Format and rules:
[`README.md`](README.md).

## Dead ends — do not retry without new evidence

_None recorded yet._

## Root causes and fixes that held

- **Tried:** Adding a vendor-specific instruction file beside `AGENTS.md` → **that harness stopped loading `AGENTS.md` (verified 2026-10-09)**. **Lesson:** the vendor file must import `AGENTS.md`; keep it a pointer. Evidence: [ADR-0001-harness-neutral-agent-instructions.md](../decisions/ADR-0001-harness-neutral-agent-instructions.md).
- **Tried:** Listing finished plans in the live tracker → **30 KB tracker, 31 finished plans shown as active**. **Lesson:** archive on completion; one row per open plan. Evidence: [ADR-0002-docs-split-by-lifecycle.md](../decisions/ADR-0002-docs-split-by-lifecycle.md).
- **Tried:** Nested `AGENTS.md` for path-scoped rules → **loads only when the session starts inside that folder**. **Lesson:** keep the root "Before coding" step as the primary way rules load. Evidence: [ADR-0001-harness-neutral-agent-instructions.md](../decisions/ADR-0001-harness-neutral-agent-instructions.md).
- **Tried:** Repo bookkeeping keys at the top level of skill frontmatter → **outside the Agent Skills spec; some harnesses ignore or reject them**. **Lesson:** put them under `metadata`. Evidence: [ADR-0001-harness-neutral-agent-instructions.md](../decisions/ADR-0001-harness-neutral-agent-instructions.md).
- **Tried:** Reading the repo's agent instructions against a five-layer checklist (prompt shape, shared context, skills, autonomy, owned files) → **17 of 19 skills had no "Skip" line saying when they do not apply; the gate commands were written out in three places (`AGENTS.md`, `tdd-guide`, `task-planning`)**. **Lesson:** every skill states its boundary (the harness now fails a skill without a `Skip:` line) and the gate commands live in `AGENTS.md` → Workflow only. Not done: no skill has been run with and without to show it changes an outcome; that comparison is still open.
- 2026-12-07 **Tried:** picking next work from the plans' "left" lines. **Four of the five picks were already built** (Telegram weather line, dashboard card, assistant weather tool, masthead band with line art), plus a UsageTracker (`core/assistant/usage`, which I first wrote up as unbuilt after a grep that matched only a comment), a repeated-message bug fixed in #389 and a tool-dedup phase in `core/toolregistry/tool_provider.go:38`; the handoffs were written when the work was open and never edited when it merged. **Lesson:** before proposing a "left" item, grep the code for its symbol and `git log --grep` for its topic (AGENTS.md → "Before proposing... search for it first" already says so; the agent skipped it). Fix belongs in the habit, not a new rule; when a PR merges, the handoff's left list is edited in that same PR.
- 2026-12-22 **Tried:** relying on the harness check to keep skills true → **it passed while skills described a removed UI indicator, wrong run-folder order, a double-encoding call pattern and functions that no longer exist**; it validates paths and links, not symbols or behaviour. **Lesson:** when you rename or remove a symbol or change a behaviour, grep `.agents/` for it in the same change. Evidence: [check-agent-harness.sh](../../scripts/check-agent-harness.sh).
