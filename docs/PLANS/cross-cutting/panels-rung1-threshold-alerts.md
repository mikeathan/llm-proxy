---
status: approved
date: 2026-12-17
last_reviewed: 2026-12-17
related_specs: [SPEC-006, SPEC-008, SPEC-003]
constitution_references: [I.5, II.3, III.6, V.2]
related_plans: [feature-builder-plugins.md, feature-builder-examples.md, ../automation/chat-to-automation.md]
evidence: Read 2026-12-17 (nothing built or run) - frontend/src/domain/panels.ts (meterFraction, line 183), backend/models/workspace.go (Journal, line 164), backend/internal/platform/hostwatch/disk.go (VolumeSpace), platform/metrics (no disk reading), ADR-0097 amendment 2026-12-05, feature-builder-examples.md #22 #23 #29.
---

# Rung 1 task plan: a fixed threshold step for automations (not a new panel kind)

Owner decision R4 (2026-12-17): rungs 1 and 2 may start, each with its own task plan first. This is rung 1's.

## Deviation from the investigation (stated first)

The investigation named rung 1 as "new piece kinds (gauge) and a fixed compute step". Reading the code corrects it:

- **A gauge already exists.** A percent reading is drawn as a thin meter under the number (`frontend/src/domain/panels.ts:183`, ADR-0097 amendment 2026-12-05). A new piece kind is **not needed**, so **no `propose_panel` change and no ADR-0097 amendment** is required.
- **Examples #22, #23 and #29 are alerts in automations** ("tell me if BTC moves more than 5%", "alert me when the disk is over 80%"). Panels cannot notify (owner decision P1), so no panel piece closes them. Rung 1 is therefore the **compare step and a disk tool**, both in fixed code.

## Scope

1. **Threshold step (fixed code, in the automation run).** Reads one value through the path a panel piece already uses: one call of a never-ask tool or source, fixed arguments, a value path. No second way to call tools. Rules: above N, below N, or changed by more than N % since the last reading. Nothing else.
2. **Last-reading store.** Fixed code keeps the previous reading per automation and rule, bounded (one number and its time), not the model's journal prose.
3. **Typed verdict.** `{ok | alert | no-reading, value, previous, rule}`. The model only words the message; it never decides whether the rule fired.
4. **Delivery.** Through the existing automation notify path (connector, dedup, send-empty). Works in unattended runs.
5. **Disk tool.** Read-only, per mount, a bounded list, Linux and macOS, reusing `hostwatch.VolumeSpace`; shaped like `top_processes` (ADR-0103). It must be usable unattended, a deliberate difference from `top_processes`. Capability row in the same change.

## Not in scope

Writes, any network from the step, new panel kinds, scripts (rung 3), boards (rung 2).

## UI/UX (clean and professional; no new visual language)

- The automation draft card gains one plain line for the rule ("Alert when disk / is over 80 %"), shown in the existing draft form; no new component.
- Run and journal views show the verdict as one sentence with the numbers ("Disk / is 84 % full, over the 80 % limit; last reading 79 %").
- Existing tokens only; `npm run test:visual` when the frontend changes.

## Phases (TDD; each ends with its own check)

R1a. **Disk tool** (built 2026-12-18): `disk_usage` over `platform/metrics/disk.go` and `core/tools/disktool`, tests first (mounts, unreadable, zero-size, bound with the count left out, failed list is an error, unattended allowed, connector chat hidden); capability row; dropped on an 8192-token window like `top_processes`. *Accept:* `go build ./...` and `go test ./...` pass; complexity gate clean. *Not run:* the tool against the real mounts through the live service.
R1b. **Compare and last-reading store**: pure functions plus a small bounded store; table tests for each rule, first reading (no previous), missing value, non-number. *Accept:* tests pass; complexity ≤ 12.
R1c. **Wire into the automation run and draft**: verdict in the run record; draft carries the rule; notify through the existing path. *Accept:* an automation over a fake tool alerts once, dedups the repeat, stays quiet under the limit.
R1d. **UI line and run view**; **docs** (SPEC row, hub, learnings, examples #22/#23/#29 updated).

## Checks and open points

- Search first: the hub `docs/subsystems/automation.md` and the capability list for an existing threshold or disk check (a code grep found none on 2026-12-17).
- Open: where the rule lives in `models/workspace.go` (a field next to `Journal`, `config-persistence` skill) is settled in R1c, with a SPEC-006 note.
- Not run: nothing is built yet.
