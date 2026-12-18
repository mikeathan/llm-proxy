---
subsystem: automation
last_updated: 2026-10-26
---

# Learnings — Automation dispatcher and heartbeat (SPEC-007)

What was tried and what happened. Read before proposing an approach in this area; add a line when a run,
eval, audit or merged phase teaches something (newest last within each section). Format and rules:
[`README.md`](README.md).

## Dead ends — do not retry without new evidence

- **Tried:** Model-written memory as the heartbeat's "seen" ledger → **rejected**. **Lesson:** non-deterministic; the model cannot know delivery succeeded. Evidence: [heartbeat-seen-ledger.md](../PLANS/automation/heartbeat-seen-ledger.md).
- **Tried:** Injecting the whole 60-day seen ledger into every prompt → **rejected**. **Lesson:** unbounded prompt growth; filter by link in code. Evidence: [heartbeat-seen-ledger.md](../PLANS/automation/heartbeat-seen-ledger.md).

## Root causes and fixes that held

- **Tried:** Heartbeat `alert` recorded even when nothing was sent → **found 2026-10-15**. **Lesson:** record delivery honestly (tracked). Evidence: [2026-10-15-next-work-analysis.md](../audits/2026-10-15-next-work-analysis.md), [heartbeat-seen-ledger.md](../PLANS/automation/heartbeat-seen-ledger.md).
- **Tried:** Reading `is_running` right after a manual trigger (2026-10-28) → **"Run now" came back enabled for a few seconds before turning into "Stop", so the click looked lost.** The trigger endpoint answers as soon as the run is admitted to its lane (`status: started`), but `AgentState.ActiveAutomation`, which `is_running` reads, is set later in `prepareRun`, after the workspace lock and the pre-flight (for a network audit, the readiness check); and the page's next refresh was up to 10 s away (`REFRESH_INTERVAL_MS` in `AutomationsView.vue`). **Lesson:** an admitted run is not yet a running run; the runner now holds a `starting` state (button "Starting…", disabled) and polls once a second until the server shows it running or queued, a new run appears in the history (it failed to start), or a minute passes. `useDispatcher.triggerAutomation` returns the result so `queued`/`skipped` do not wait. The server still has the gap; marking the run at admission was not done because the flag is persisted state. Evidence: `useAutomationRunner.test.ts` ("starting"), `Automations.component.test.ts`.


- 2026-12-12 (event triggers, ADR-0139, SPEC-007 1.30): **A one-off run's `AutomationEntry` has a nil `Trigger`** (`RunOneOff` builds it by hand), so anything the run path does with `entry.Trigger`
  (the inbox hint, `skipIfBusy`) must check for nil first; the first version of `withInboxHint` panicked every follow-up and the whole package test run hung on `TestOneOffPreempted…`
  rather than failing. **Files and pages are looked at on a timer, not subscribed to**: a directory read every 5 s through the workspace `os.Root`, a file counting once its size and time
  held between two looks; the plan's second `fsnotify` watcher was not built. **A `file` run claims the complete files present at its start and files them away at its end**; the claim is
  what stops a file that lands mid-run from being moved unprocessed. **A test that asserts "nothing else ran" needs a short sleep after the last wait**, because the thing that would
  wrongly run is asynchronous (`TestFileTrigger_ARunFilesAwayWhatItClaimed`). In zsh an unquoted `--include=*.vue` in a `grep` fails the whole command ("no matches found"); quote it.
- 2026-12-12 Chat to Automation (SPEC-007 1.31). **A stored tool result is JSON, and "failed" is a JSON object with an `error` key** (or a JSON string starting `TOOL UNAVAILABLE: ` / `Not executed:`); a first cut that called any result starting with "error" a failure would have dropped a tool whose successful output said "error: none found" (`ToolCallNotExecutedPrefix` was added so the skip marker is not retyped). **The advisor caught that a field the hand-off type does not carry is silently lost**: the draft's `network_grant` and warnings reached `DraftReadyPayload` but not the form until `applyDraft` read them; test the form, not just the mapper. A draft's name is a slug capped at 48 characters (a name may have 64). Injected nudges are skipped with `assistant.IsAgentControlMessage`, passed in so `core/automation` does not import the assistant.
- 2026-12-13 Make this a goal (SPEC-007 1.32, SPEC-011 1.13). **A goal made from a chat cannot carry the chat's tool list**: the goal runs with the workspace's unattended grants (`goalGrants`), so a "least-privilege" promise like the automation draft's would have been false; the draft carries only the owner's first words and the workspace, and the success check is left blank because only the owner can write it. A form pre-fill is a hand-off that must be tested through the form (the 2026-12-12 lesson): `GoalsPanel.component.test.ts` and `e2e/assistant-goal-handoff.visual.spec.ts` check the box really holds the words. The keyword heuristic for "this reads like a goal" was left out: two buttons the owner chooses between beat a guess. A docs slip fixed on the way: discovery-panel.md had a 2.127 entry under front matter 2.126.
- 2026-12-18 Feature Builder rung 1 (disk_usage). **Adding any tool to the system category can push the 8192-token first request over its limit** (`TestFirstChatRequest_FitsAnEightKWindow`): add it to `droppedOnSmallWindow` (`toolpolicy/small_window.go`) when it is not an everyday-core job. **A new catalog tool must also be placed in `capabilities/panel.go`** (a line, and `toolArea`), or `TestPanel_EveryCatalogToolIsOnALineOrLeftOutOnPurpose` fails. A gauge already existed (`meterFraction`, `frontend/src/domain/panels.ts`), so rung 1 needed no new panel kind.
- 2026-12-18 Feature Builder rung 1: **a threshold feature already existed** (value watches, ADR-0110, `stacks/agents/valuewatch`) and the first search missed it because it grepped `backend/internal` only. Search `stacks/` as well before planning any compare, alert or watch. A watch reads only an HTTP source read; core reads are a closed list (`stacks/agents/corereads.go`, weather only) and grow by an ADR line, a port and a test.
