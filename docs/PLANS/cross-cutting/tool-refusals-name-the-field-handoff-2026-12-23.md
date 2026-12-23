---
status: partial
date: 2026-12-23
last_reviewed: 2026-12-23
related_specs: [SPEC-008, SPEC-001, SPEC-003]
constitution_references: [V.2]
related_plans: [widget-builds-any-model-handoff-2026-12-23]
evidence: Owner, 2026-12-23 - a weather panel failed in vertex chat conv_20261223134018 ("is it the model or our code; I keep discovering a lot of these"). Journal, conversation and a replay of its six calls.
---

# Tool refusals name the field (handoff), with the dashboard grid waiting for its merge

**Status:** partial. The dashboard and Assistant changes are built; the tool-refusal fix is diagnosed and waits on the owner's go-ahead.

## State
- Branch: `main`, working tree only. Nothing is committed or pushed.
- Built: the dashboard grid with tabs (ADR-0169, SPEC-003 2.152), and the Assistant page's width, host stats and Delete all button (ADR-0168 amended). No code of the finding below is changed.

## The finding
Evidence and `file` pointers: `docs/learnings/mcp.md`, the last entry of 2026-12-23. In short: the model sent `label` as a list; the tool's answer did not say so; three blind retries spent the run's failure limit, which
then refused the weather read that would have helped.

## Remaining Work
1. **Name the field.** One helper beside `stacksdk.ToolResult` that turns a decode error into words a model can act on ("`pieces[].label` must be text, not a list"), used by the ten answers listed in the learnings entry.
   Red test first: the calls of `conv_20261223134018`.
2. **Accept a list of one where one text is wanted**, for drafts only. Owner's decision: it is lenient, and it would have saved this run its first error.
3. **Let the limit fall on the tool that fails.** Three failures of one drafting tool should end that tool, not every tool (as `noteCorrective` does for refusals with guidance). This changes SPEC-001 behaviour, so the
   owner decides.
4. **Show the shape first.** A panel draft of a tool not yet read in the run could be answered with the start of that tool's answer. Measure after 1 to 3, with the eval on the local models.
5. Merge and deploy the dashboard change; try it on a real phone, which no check here did.

## First step
Open `stacks/agents/panels_routes.go`, `proposePanel`.
