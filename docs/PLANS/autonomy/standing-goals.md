---
status: partial
date: 2026-10-04
last_reviewed: 2026-12-13
related_specs: [SPEC-001, SPEC-010, SPEC-007, SPEC-006, SPEC-004, SPEC-003]
constitution_references: [II.7, II.10, II.13, III.2, III.3, V.2, V.3]
related_plans: [autonomy-roadmap.md, ../ARCHIVE/autonomy/agenda-reminders-and-followups.md, attention-policy.md, cross-channel-conversations-and-remote-approvals.md, ../ARCHIVE/autonomy/event-driven-triggers.md, ../unattended-run-safety-hardening.md, ../automation/chat-to-automation.md]
---

# Standing Goals — Give It an Outcome, It Decides What and When (milestone M4)

**Status:** active (2026-12-13, owner approved). The M1–M3 dependencies are built: follow-ups (`core/followup`, ADR-0117), the attention policy
(`core/attention`, ADR-0137) and remote approvals (`core/remoteapprovals`). The slices below replace the original phases 0–6.

## Why this plan exists

Automations repeat a **fixed task** on a **fixed schedule** that you wrote. Many real wants are
**outcomes** instead: "find me a flat under €1 200 in district X", "get my reading list summarised every
week until it's empty", "keep an eye on this bug until it's fixed upstream and tell me". For these you
don't know the steps or the right timing in advance — the assistant should work them out, act, check
back, and stop when it's done.

| User benefit | Service benefit |
|---|---|
| State the outcome once; the assistant plans, acts, and decides when to check again. | Reuses every existing piece — agenda for timing, run lane for execution, guardrails for safety, attention policy for messages — no parallel engine. |
| It stops by itself when the goal is reached (and asks you to confirm), or tells you when it is stuck. | Every goal has explicit limits and a readable journal → unattended work is auditable. |
| You can steer it from the phone: "focus on 2-room flats", "pause until Monday". | Goals produce the highest-value proactive messages, which justify the attention policy's budget. |

## Ground truth (re-verified 2026-12-13)

| Fact | Source |
|---|---|
| A goal is a follow-up that reschedules itself: the Reminders stack holds one timer per ref, the core fires it by id and runs one unattended run | `core/followup/service.go`, `app/followups.go` (`followUpPort.Fire`, `followUpRunner`) |
| The stack accepts any plain ref (`validRef`: letters, digits, `-`, `_`), so a `goal-` ref needs no stack change; `followUpPort.Fire` routes by prefix | `stacks/reminders/timers.go:26` |
| A run is `dispatcher.RunOneOff` with the chat's grants; its run context carries the automation name (`models.GetTaskName`) = `goal-<id>` and `IsUnattendedRun` | `core/automation/oneoff.go`, `executor.go:376` |
| A notice goes through `attention.Submit` after a secret check | `app/followups.go` (`followUpSender`, `safeFollowUpText`) |
| Records live in one atomic JSON file (ADR-0117 precedent; ADR-0138 rejected a new SQLite store) | `app/followups.go` (`followUpStore`) |
| Unattended tools a workspace offers | `app/grantedfolders.go` (`unattendedOffers`) |
| The Reminders page lists follow-ups with Cancel and Snooze | `views/RemindersView.vue`, `components/reminders/` |

## Decisions (defaults, owner may change them; D1–D4 of the original plan adopted)

| # | Decision | Value |
|---|---|---|
| D1 | Limits of a new goal | 4 ticks a day, interval 1 hour to 7 days, 30-day deadline, 5 live goals per workspace |
| D2 | Stuck | 3 ticks in a row with no progress: `blocked`, one notice |
| D3 | The assistant may *propose* a goal in chat (`propose_goal`); it is a `proposed` row the owner confirms or dismisses; never created silently |
| D4 | One goal tick per workspace at a time | The run lane already serialises a workspace |
| D5 | Storage | `goals.json`, atomic, like follow-ups; the journal keeps the newest 40 entries of at most 600 characters |
| D6 | The tick report | A tool, `report_goal_progress` (offered only to a goal's own run). A run that never calls it counts as `progress: none` with its final text as the summary. The service clamps `next_check`, never the model |
| D7 | A goal run cannot make goals or follow-ups (depth 1) |
| D8 | Journal text is model text fed to the next tick: framed as data, bounded, wording only in `prompts/templates.go` |

## Slices (one commit each, gates green at each)

1. **Timer routing:** `followUpPort.Fire` sends a `goal-` ref to the goal service. Acceptance: test.
2. **Goal service and store:** states `proposed | active | running | paused | waiting_for_you | blocked | achieved | abandoned | dismissed`; transitions as typed errors; clamping, stuck, deadline, tick-per-day cap, restart recovery. Acceptance: table tests; complexity ≤ 12.
3. **Runner, report tool, propose tool, prompts, notices, wiring** (`app/goals.go`), tool catalog and capability line. Acceptance: a mock-runner 3-tick test: journal grows, next tick within limits, a finding makes one notice, nothing new makes none.
4. **HTTP:** `GET/POST /admin/api/goals`, `GET /admin/api/goals/{id}`, `POST /admin/api/goals/{id}/{action}`.
5. **UI** on the Reminders page (no new route): Goals section, new-goal form, detail with journal, proposals; mobile first, every state, token classes only; Playwright phone screenshot and visual baseline.
6. **Docs:** SPEC-011 section, ADR, learnings, capability list, this plan's Remaining Work, dist `index.html`.

## Built (2026-12-13, branch `capability-needs-you-says-which-switch`)
Slices 1 to 6: `core/goals` (service, transitions, tick), `goaltool`, the `goal-` timer routing, the admin API, the Goals section of the Reminders page, SPEC-011 1.12, ADR-0143. Checks: see the PR; the visual run is `e2e/reminders-goals.visual.spec.ts`.

## Remaining Work (deferred on purpose)
- Verification tick against `SuccessCheck` (evaluator-optimizer): for now a `done_candidate` goes to `waiting_for_you` and the owner confirms in the UI.
- Telegram buttons to confirm or pause; steering a goal from chat (`update_goal`).
- Event-driven waits (`watch` sources) instead of polling ticks.
- Workspace markdown mirror of the journal (`goals/<id>.md`).
- Today view block. (Built 2026-12-13: "make this a goal" from a chat, SPEC-007 1.32 / SPEC-011 1.13.)
