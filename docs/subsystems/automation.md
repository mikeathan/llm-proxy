---
subsystem: automation
specs: [SPEC-007]
---

# Automation and heartbeat

Scheduled and triggered runs: dispatcher, executor, run lifecycle, playbooks/templates, heartbeat and delivery.

Start here, then open only what the task needs.

| | |
|---|---|
| **Contract (current behavior)** | [SPEC-007](../SPECS/automation-dispatcher.md) |
| **Code** | `backend/internal/core/automation/`, `backend/data/templates/` |
| **Architecture** | [map](../architecture/map.md) · [contracts](../architecture/contracts.md) · [checklists](../architecture/checklists.md) · [pitfalls](../architecture/pitfalls.md) — search pitfalls for: automation, dispatcher, heartbeat, notify |
| **Decisions (why)** | [ADR-0179](../decisions/ADR-0179-a-tune-of-a-local-model-is-an-idle-hold-and-not-a-job.md) A tune of a local model is an idle hold, not a job in the lane · [ADR-0154](../decisions/ADR-0154-a-script-reads-an-mcp-tool-through-the-panel-gate-with-the-call-fixed-when-saved.md) A script reads an MCP tool through the same gate a panel uses, with the call fixed when it is saved<br>[ADR-0153](../decisions/ADR-0153-a-capabilities-menu-line-for-a-draft-tool-tells-the-model-its-tool-in-a-one-message-note.md) A picked menu line for a draft tool tells the model its tool in a one-message note; [ADR-0152](../decisions/ADR-0152-scripted-sources-run-as-jailed-children-and-draw-nothing.md) A scripted source is a jailed child that transforms JSON and draws nothing<br>[ADR-0139](../decisions/ADR-0139-event-triggers-look-on-a-timer-hand-the-run-no-content-and-file-a-claimed-batch-away-after-the-run.md) Event triggers look on a timer, hand the run no content, and file a claimed batch away; other decisions still live in the plans below |
| **Open plans (next)** | [`cross-cutting/script-replace-and-builder-paths-handoff-2026-12-21.md`](../PLANS/cross-cutting/script-replace-and-builder-paths-handoff-2026-12-21.md) (partial 2026-12-21: a replace offers the panel step when no panel draws the script; values told from the top of the input; the dry-run dependence check; live check after deploy left)<br>[`cross-cutting/scripts-over-mcp-reads.md`](../PLANS/cross-cutting/scripts-over-mcp-reads.md) (ADR-0154: scripts over saved MCP reads and their menu lines; slice 6, `propose_mcp_read`, built: the assistant drafts the read for the owner to save)<br>[`cross-cutting/panels-rung3-scripted-source.md`](../PLANS/cross-cutting/panels-rung3-scripted-source.md) (rung 3 scripted sources and their capabilities-window examples; built 2026-12-18, root checks and a live build pending)<br>[`cross-cutting/panels-rung3-scripted-source-handoff-2026-12-19.md`](../PLANS/cross-cutting/panels-rung3-scripted-source-handoff-2026-12-19.md)<br>[`cross-cutting/phone-keyboard-and-open-items-handoff-2026-12-12.md`](../PLANS/cross-cutting/phone-keyboard-and-open-items-handoff-2026-12-12.md)<br>[`automation/automation-learning-journal.md`](../PLANS/automation/automation-learning-journal.md)<br>[`automation/chat-to-automation.md`](../PLANS/automation/chat-to-automation.md)<br>[`automation/heartbeat-seen-ledger.md`](../PLANS/automation/heartbeat-seen-ledger.md)<br>[`automation/playbook-library-management.md`](../PLANS/automation/playbook-library-management.md) |
| **Learnings (tried before)** | [`learnings/automation.md`](../learnings/automation.md) — read before proposing an approach |
| **Evidence (audits, evals)** | [`audits/2026-12-18-scripted-source-eval-d0-results.md`](../audits/2026-12-18-scripted-source-eval-d0-results.md) D0 eval of a model writing scripted sources (design: [`…-design.md`](../audits/2026-12-18-scripted-source-eval-design.md)); [`audits/2026-12-18-scripted-source-eval-d0-qwen36-results.md`](../audits/2026-12-18-scripted-source-eval-d0-qwen36-results.md) the same on local Qwen3.6 (bar met, slow); [](../audits/2026-12-18-scripted-source-eval-d0-lfm25-results.md) on local LFM2.5 (bar met, two model-made jail attempts stopped) |
| **Skills** | [`automation`](../../.agents/skills/automation/SKILL.md), [`testing-guide`](../../.agents/skills/testing-guide/SKILL.md) |
| **Guides** | [`guides/automation-digest.md`](../guides/automation-digest.md) |
| **Archived plans** | [`ARCHIVE/automation/`](../PLANS/ARCHIVE/automation/); others by topic in [`ARCHIVE/README.md`](../PLANS/ARCHIVE/README.md) |
