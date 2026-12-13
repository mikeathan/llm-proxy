---
id: ADR-0143
title: A standing goal is a follow-up that reschedules itself, reports through one tool, and is applied by the service, never the model
status: accepted
date: 2026-12-13
subsystems: [autonomy, admin-ui]
supersedes:
superseded_by:
---

# ADR-0143: A standing goal is a follow-up that reschedules itself, reports through one tool, and is applied by the service, never the model

## Context
The owner approved standing goals on 2026-12-13 (`docs/PLANS/autonomy/standing-goals.md`, drafted 2026-10-04 when its dependencies did not exist). They exist now: follow-ups (ADR-0117), the attention policy (ADR-0137) and the run lane. The plan proposed SQLite and a JSON tick report parsed from the model's final text.

## Decision
- **Reuse, no parallel engine.** A goal is a record in `goals.json` (atomic, like follow-ups; ADR-0138 already refused a new SQLite store). Its timer lives in the Reminders stack under a `goal-<id>` ref, which `followUpPort.Fire` routes to the goal service by prefix, so the stack needs no change. Each check is one `RunOneOff` run, no wider than the chat or workspace that made the goal.
- **The tick report is a tool**, `report_goal_progress`, offered only to a goal's own run (unattended, named `goal-<id>` by the dispatcher). A run that does not call it, or fails, counts as no progress with its final text as the summary. Parsing JSON out of free text was rejected: small local models get it wrong.
- **The service applies the report.** It clamps the next check to 1 hour to 7 days and to the deadline, counts checks without progress (three block the goal), caps runs at four a day, pauses at the deadline, and tells the owner only for a finding, a question or a change of state, through the attention policy. "Nothing new" is never a notice.
- **The assistant proposes, the owner starts.** `propose_goal` saves a `proposed` row that the owner approves on the Reminders page. A goal run cannot make goals or follow-ups.
- **Journal text is data.** Bounded (40 entries of 600 characters, 8 shown to a check), framed as notes inside their own tags after the owner's brief, wording only in `prompts/templates.go`. The owner's own steering lines are marked `OWNER`.
- **Defaults** (the owner may change them): 5 live goals per workspace, 4 checks a day, interval 1 hour to 7 days, deadline 30 days (at most 90), stuck after 3.

## Consequences
- Goals survive restarts: a goal left running becomes active again and `Run` sets any lost timer again every ten minutes.
- A done candidate waits for the owner's confirmation; the evaluator verification tick is deferred.
- The screen is a section of the Reminders page; no new route.

## Alternatives considered
- **SQLite tables and a markdown mirror** — a second store for a small set; the mirror is deferred.
- **A new timer or scheduler in the core** — the stack already holds one durable timer per ref.
- **A JSON block in the final answer** — fragile on small models.

## Links
- `docs/PLANS/autonomy/standing-goals.md`, SPEC-011 §2.12, `backend/internal/core/goals/`
