---
status: partial
date: 2026-12-17
last_reviewed: 2026-12-17
related_specs: [SPEC-006, SPEC-008, SPEC-003]
constitution_references: [I.5, II.3, III.6, V.2]
related_plans: [feature-builder-plugins.md, feature-builder-examples.md, ../automation/chat-to-automation.md]
evidence: Read 2026-12-17 and 2026-12-18 (stacks/agents/valuewatch/valuewatch.go, stacks/agents/values.go, corereads.go, ADR-0110 lines 35-57, ADR-0118; nothing run) and - frontend/src/domain/panels.ts (meterFraction, line 183), backend/models/workspace.go (Journal, line 164), backend/internal/platform/hostwatch/disk.go (VolumeSpace), platform/metrics (no disk reading), ADR-0097 amendment 2026-12-05, feature-builder-examples.md #22 #23 #29.
---

# Rung 1 task plan: threshold alerts through the value watch that already exists

Owner decision R4 (2026-12-17): rungs 1 and 2 may start, each with its own task plan first. This is rung 1's.

## Deviations from the investigation (stated first)

1. **A gauge already exists.** A percent reading is drawn as a thin meter under the number (`frontend/src/domain/panels.ts:183`, ADR-0097 amendment 2026-12-05). No new panel kind, no `propose_panel` change, no ADR-0097 amendment.
2. **A compare step already exists: value watches (ADR-0110).** `stacks/agents/valuewatch` judges one number from an HTTP source read against a line (above, below, changes), alerts once on a crossing and not again until it crosses back, keeps its state in `agent-values.json`, says once when a read goes blind, and delivers through a connector. The first version of this plan (a new compare step and last-reading store in `core/automation`, with a field next to `Journal`) would have duplicated it and is **dropped**. The first search missed it because it grepped `backend/internal` only: search `stacks/` too.
3. **Examples #22, #23 and #29 are the gaps that remain** (what a watch cannot do today):

| Gap | Why | Smallest fix |
|---|---|---|
| "Moves more than 5 %" (#23) | `changes` fires on **any** change; `Value` is ignored for it (`valuewatch.go` `Judge`) | A fourth line, "moves by more than N % since the last look", in `valuewatch` (fixed code, TDD), the watch form and the SPEC |
| "Disk over 80 %" (#29) | A watch reads **only an HTTP source read**; core reads are a closed list (`corereads.go`: weather only) | A disk read as a **core read** through a new SDK port: the closed list grows by an ADR line, a port and a test (ADR-0118); **proposed, comes into force when the owner merges** |
| Asking for a watch in chat | ADR-0110: "Not built: asking for a watch in chat"; a watch starts only from "Watch this" on a number card | `propose_watch`, shaped like `propose_panel` (checks, writes nothing, shows a chat card) |
| "Report BTC at 8 pm with the change" (#22) | A report, not a crossing | Stays a DRAFT (the examples file); not built |

## What is built

R1a (2026-12-18): the `disk_usage` tool (`platform/metrics/disk.go`, `core/tools/disktool`), attended chat only like `top_processes`, dropped on an 8192-token window, with its capability row. It is the model-facing half; a watch reads the disk in fixed code.

## Remaining work, in order

R1b. **(built 2026-12-18)** **Percent-move line** in `valuewatch` (`OpMovesPercent`; `Value` > 0 required, first look only notes the value, a last value of 0 never fires, state moves are saved like `changes`), the watch form (`PieceWatch.vue`, `WATCH_OP_WORDS`, `WatchOp`, `watchPhrase`) and the SPEC. *Accept:* table tests for each line; frontend `npm test`, `npm run build`, `npm run test:visual`. *Result:* Go tests in `stacks/agents` (GOWORK=off), `npm test` (4771 passed) and `npm run build` pass; `npm run test:visual` has **one failure, `activity.visual.spec.ts` on mobile**, a page this change does not touch; its cause is not confirmed (no run on `main` was made), so the snapshot was not updated.
R1c. **(built 2026-12-18, owner chose option A)** **A `Machine` port, not a disk-only one.** `stacksdk.Machine` (CPU %, memory %, the system disk and the home as `used_percent`, `free_gb`, `total_gb`, no path or name, an unread value absent and never 0), the core adapter `core/stackport/machine.go` over the cached host reading, the `machine` core read and watches on a core read (`source` `@core`; **no saved format changed**, which corrects the earlier note that R1c widens the persisted watch schema), and an **ADR-0118 amendment written as proposed**. Swap was dropped (the cached host reading does not hold it). *Accept:* `go test ./...` in `backend`, `stacks/sdk` and `stacks/agents` (GOWORK=off), the complexity gate, `npm test` and `npm run build` pass. *Not run:* the port against the live service (a real disk watch firing a message), and `npm run test:visual` after this change.
R1d. **(built 2026-12-18)** **`propose_watch` and its chat card**, plus **"Watching this computer"** on the Sources page (a watch on `@core` has no source to be listed on, so it would be orphaned when its panel is deleted or it was started from chat) and the capability line "Watch a number". Checks the watch, reads the number once, writes nothing; the owner starts it with the signed-in save (ADR-0150: no passphrase). About 1.06 KB per request (measured as description 610 + schema 448 bytes), against `propose_panel`'s 3.25 KB. ADR-0110 amendment written as **proposed**. *Not run:* the tool with the local model on a 16k window or more, and in a live chat.
R1e. **Docs.** SPEC row, hub, examples #22/#23/#29 updated, learnings.

## UI/UX (clean and professional; no new visual language)

- The chat card says the watch in one plain sentence ("Tell me when disk / is over 80 %, checked every 5 minutes"), then the source, read and field, with one primary button, "Start watching". Problems show inline and the button is disabled while the check fails.
- No new form. "Watch this" on a number card stays the other way in; the percent line is one more choice in that form, in the same words style (`watchPhrase`).
- Existing tokens only; `npm run test:visual` when the frontend changes.

## Not in scope

Writes, any network from a watch, new panel kinds, scripts (rung 3), boards (rung 2), a second compare step in automations.

## Handoff (2026-12-18)

Branch `docs/r1-scripted-source-direction`, committed, **not pushed**; merge order: this branch alone (plan text only mentions the constitution-digest branch's SPEC-015, not yet on `main`). Built and checked: R1a (`go build ./...`, `go test ./...`, complexity gate, harness check all passed on 2026-12-18). **Not run:** the disk tool against real mounts in the live service; any frontend build. Next, in order: R1b (first file `stacks/agents/valuewatch/valuewatch.go`), then R1c, which needs the owner to merge the ADR-0118 amendment text, then R1d, R1e. Trap: the Agents stack is its own Go module (`stacks/agents`), run `go test ./...` there as well as in `backend/`.
