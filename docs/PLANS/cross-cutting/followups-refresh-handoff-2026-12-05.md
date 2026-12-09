---
status: partial
date: 2026-12-05
last_reviewed: 2026-12-05
related_specs: [SPEC-011, SPEC-003]
constitution_references: [I.1, II.2]
related_plans: [calm-agenda-weather-handoff-2026-12-05.md]
evidence: Owner, 2026-12-05 - do ADR-0116 and ADR-0117, measure fetch_url on vertex, triage the visual suite, more panel refresh periods. Tests in core/followup, core/automation/oneoff_test.go, stacks/reminders/timers_test.go, app/followups_test.go, frontend FollowUpRow, useFollowUps, followUpService, panels domain and PanelCard.
---

# Follow-ups, refresh periods, visual triage (handoff, v0.175.0)

**Merged (checked 2026-12-09):** in #379 (`b467e118`, v0.175.0). "PR open" and "owner to merge" below are history; the checks listed are still open.

**Branch:** `dashboard-followups-visual-fb-batch`. One PR; not merged. Merge order: none (single PR).

## Built
- **ADR-0117 accepted and built**: core `followup` service, `schedule_followup` tool, one-off run (`Dispatcher.RunOneOff`), Reminders-stack timers and `followup` port, three routes, Follow-ups section on the Reminders page. Limits and choices are in the ADR's "As built".
- **ADR-0116 accepted**; its wording corrected (a cache miss does fetch, from the owner's chosen provider).
- **Panel refresh**: presets When I open it / 1 min / 5 / 15 / 30 min / 1 hour / 6 hours / Once a day; a period saved some other way (the assistant) is shown in words and kept on Save. Server range unchanged (30 to 86400 s). No free-text custom value: one list stays calm.
- **Feature Builder "7 features"**: already merged in #374 (v0.171.0); the stale handoff was deleted.
- **Visual triage** (see learnings/admin-ui.md): on a pristine main 5 specs failed, not 21; one was a test bug (fixed); 4 mobile specs (settings-storage x2, settings-weather x2) are 11-12 px narrower than baseline - cause not proven (suspect the OS scrollbar), left failing.

## Not done / needs the owner
1. **Large Result Storage:** vertex's logs (app-logs, processlogs) show no `tool result cut` line for `fetch_url`; the two fetches seen were not cut. The line already exists (`network.go reportCut`), so no code was added. Measured 2026-12-07 from the journal and recordings: no answer was hurt, so Phase 1 stays parked. Nothing owed.
2. **Vertex checks:** ask the assistant to "check again in 20 minutes" in a chat; see it in Reminders > Follow-ups; confirm the answer arrives. A restart while one is running marks it failed.
3. ADR-0113 to 0115 are still `proposed`; owner call.
4. ~~The 4 mobile visual failures~~: regenerated 2026-12-07 on a Linux machine with Chrome (learnings/admin-ui.md); the full mobile suite passes.

## Vertex check 2026-12-07 (v0.183.0)
- Follow-ups: `schedule_followup` failed on every call ("this chat's tools could not be read"); fixed in v0.183.1 (ledger `orchestrator.md` 2026-12-07). Still owed after that deploy: "check again in 2 minutes", see it under Reminders > Follow-ups, answer arrives.
- Weather: `GET /admin/api/weather` answers with the saved place and a Met Office attribution; the assistant drafted a Weather panel card (8 pieces, 30 min refresh) with real values. Adding the card and a restart are the owner's clicks.
- The 4 mobile visual specs were not re-run: vertex has no Chrome (`/opt/google/chrome/chrome`; the config uses the `chrome` channel), and the baselines come from another machine.

## Vertex check 2026-12-07 (v0.183.1, fix in v0.183.2)
- `schedule_followup` works in real chats. A 20-minute request in `workspace-1` was listed `open` under `GET /admin/api/followups`, fired at its due time, ran, and ended `done` with its answer kept. The run's `notify_user` was blocked by the manual-approval guardrail (an unattended run cannot message the owner), so the answer is in the follow-up record, not a message: owner's call whether that is wanted.
- **Bug found and fixed (v0.183.2):** a request for exactly the 15-minute minimum was refused ("at least 15 minutes from now") because the tool's clock is read before the service's. `check` now allows one minute of grace (ledger `orchestrator.md` 2026-12-07). **After the v0.183.2 deploy, still owed:** one request for exactly 15 minutes ("check again in 15 minutes") must be listed `open`.
- The earlier owed check said "2 minutes"; it can never pass, the minimum is 15.
- **Trap:** the vertex workspace id is `workspace-1`. A test chat sent with workspace `1` ran, but its follow-up failed when due ("The workspace it belonged to is gone."). Test chats `fu-test-*` / `fu-test2-*` / `fu-test3-*` are left on vertex; delete them from the UI if unwanted.

## First file to open
`backend/internal/core/followup/service.go`.
