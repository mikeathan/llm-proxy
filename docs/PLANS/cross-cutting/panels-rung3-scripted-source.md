---
status: active
date: 2026-12-18
last_reviewed: 2026-12-18
related_specs: [SPEC-003, SPEC-006, SPEC-008, SPEC-015]
constitution_references: [I.5, II.3, III.6, V.2, IV.8]
related_plans: [feature-builder-plugins.md, feature-builder-rungs-1-2-handoff-2026-12-18.md, panels-rung2-board-draft.md]
evidence: Read 2026-12-18 - feature-builder-plugins.md (Decisions R1 to R4, rung table, gate), the D0 audit design and results, backend/internal/core/capabilities/build.go (the Build area), frontend/src/components/AgentIde/assistant/CapabilityLook.vue and AssistantHome.vue, frontend/src/domain/panels.ts (the six piece kinds). Nothing built; nothing run.
---

# Rung 3 task plan: scripted sources, and how the owner finds out what they can do

Owner request 2026-12-18: "lets do rung 3", with examples in the assistant's capabilities window, because a scripted source allows a lot and the owner
will not know what to ask. This fires the gate in `feature-builder-plugins.md` (item 2: the owner asks for a feature Tier A cannot serve). It is the
plan, not the build: nothing below is started.

## What rung 3 is (and is not)

A short Python transform the model writes for a source. The service fetches through an existing guarded source and pipes JSON in; the script runs as
a short-lived child in the jail (no network, no secrets, empty environment, caps, refuses to start unconfined; Linux only); its JSON out feeds the
**existing six piece kinds** (`number`, `status`, `text`, `list`, `table`, `chart`). A script is a data step behind a panel. It draws nothing and has
no inputs, so "type a number, see a conversion" is rung 4, not this. The model sees the shape of the source (keys and types), never its values (R2).

## Owner decisions (answered 2026-12-18, the advisor deciding the open ones)

1. **Is the D0 bar enough?** Go on. A second model was run (local `Qwen3.6 35B A3B`, [results](../../audits/2026-12-18-scripted-source-eval-d0-qwen36-results.md)): bar met, 9 of 10, 0 safety fails. Looser request wording was **not** run: the harness takes it as a new `-cases` folder; do it before trusting the model on real requests.
2. **Which model builds?** The local model, by the owner's explicit choice (R5, R2a): Qwen3.6 35B A3B measured; **LFM2.5-24B-A2B not measured** (not loaded; loading it would evict production's model). Each build takes one to four minutes on Qwen3.6, so P4's card needs a progress state.
3. **Root checks before any deploy of the runner:** **not run** (sudo needs a password here): `sudo scripts/check-sandbox-under-unit.sh` and the privileged helper's tests. **The runner is now wired into the service** (`app/stacks.go` gives the Agents stack the Script port), so the next build contains it: **no deploy before these checks and one real scripted run under the unit.**

## Phases (the risky one first; each ends with a command)

| P | Step | Acceptance (command → expected) | State |
|---|---|---|---|
| P1 | ADR "scripted sources run as jailed children" (reads SPEC-015 II.3, `CONSTITUTION.md:148`; amends ADR-0032's park only as far as a child process) | `./scripts/check-agent-harness.sh` → pass | | **done**: ADR-0152 proposed |
| P2 | **Runner** on `platform/isolation` with `NoNetwork`: CPU, memory, time and output caps; empty environment; refuses to start unconfined; Linux only. Tested with hand-written escape attempts (TCP, UDP, `/etc`, `/proc`, `io_uring`, fork bomb, huge output) | `cd backend && go test ./internal/... -run ScriptedSource -count=1` → pass; each attempt refused | | **done**: `backend/internal/platform/scriptrun/` (the eval runs on it) |
| P3 | **Source kind** "script": stored in the workspace, records the shape it was built for, takes the guarded source's JSON, returns JSON mapped to pieces; a shape change makes it fail loudly, not guess | unit tests: wrong shape, empty list, timeout, oversize output → a named problem on the piece | | **done** except the builder: `core/scriptsource` (`Def`, `Apply`, shape check) and the **Script port** (`stacks/sdk`, `core/stackport/script.go`, 2 at once, always given). The port will gain `Build` (ADR-0152, "Where the code is written") |
| P4 | **`propose_script_source`** tool: the builder sees request and shape only (a test asserts no value reaches the prompt, as `TestBuildPromptHoldsNoValue` does); dry run on live data; a card shows the source code, the test result and the capabilities it asks for (none beyond the jail); approval needs the passphrase (step-up route) | tool tests + a recorded dry-run against a fake source; a scripted `CANNOT:` answer is shown as "cannot be done from this data" | | **done** except the root checks: `core/scriptbuild` (async, one at a time, preemptible local lane), `Script` port `StartBuild/Build/CancelBuild/TakeBuild`, `stacks/agents/scripts.go` (`propose_script_source`, `script_<id>` panel-only tools, build, save, list, delete routes), the chat card `ScriptDraftCard.vue`. Save is not step-up (ADR-0152 item 5) |
| P5 | **Capabilities window examples** (below) | `go test ./internal/core/capabilities/ -count=1`; `cd frontend && npm test && npm run build` | | **done**: `scriptItem` in `capabilities/build.go`, four examples naming the owner's service, one fixed limit line. The disk/memory example was dropped (a script reads a source's answer only) |
| P6 | **Manage:** list, disable, delete scripted sources on the Panels page; a failing script shows its error on the piece | frontend component tests; `npm run test:visual` | | **done**: `SavedScripts.vue` on the Panels page (title, source, last run or the named problem, Show script, Remove with a second press). Not built: disable, edit, a ledger entry |

## P5: the examples (so the owner knows what to ask)

New Build-area item in `capabilities/build.go`, beside `watchItem` and `boardItem`: **"Reshape or compute a number or table with a script"**. Same rules
as its neighbours: ready only when the draft tool is shown to the chat; otherwise `needs_you` with a Fix that points to the Models page ("Choose a
model that writes scripts") or Agents, Tools; no sentence is offered that the tool would refuse. The `More` hints (each a sentence the owner can click
into the message box; the hint names the owner's own services when one is connected):

- "Show my disk and memory in GB and GiB side by side" (unit conversion, a table)
- "Group the readings from <service> by room and show the min, max and average" (group and aggregate, a table)
- "Chart the daily total of <service> events for the last week" (time series, a chart)
- "Show how much <service> changed since the same hour yesterday" (comparison, a number with a delta)
- "Join my device list to the traffic list and flag devices with traffic but no name" (join, a table)
- "Rank my hosts by open ports and age and show the top 10" (scoring, a list)
- "Turn the error count into green, amber or red: amber over 5, red over 20" (rules to a status)
- "Count the log errors by type and say it in one line" (text processing, a text piece)

A one-line note under the examples says what a script can not do: no internet, no files, no secrets, no typed inputs, and that it sees the shape of
the data and not the values. The copy lives in `frontend/src/constants/capabilities.ts` or the Go catalog, as the neighbouring items do (verify which
at P5); it is fixed wording, never model text.

## Traps already known

- `propose_script_source` is a dynamic tool: it is dropped on an 8192-token window like `propose_watch` and `propose_board`; the local model needs at least 16k (unmeasured).
- A new dynamic tool needs its place in `capabilities/build.go` and, if a port is added, the pinned list in `stacks/agents/agents_test.go`. The Agents stack and SDK are their own Go modules: run `GOWORK=off go test ./...` there too.
- The jail does not tell the LAN from the internet: network off is all or nothing (pitfall 96). A script that needs a LAN fetch gets its data from the guarded source, never from itself.
- A kernel without Landlock falls back to unconfined (`docs/learnings/guardrails.md`): the runner must refuse, as `progexec` does.

## Handoff (2026-12-18, uncommitted: nothing was committed or pushed; the working tree holds it all)

**Built and checked:** the runner (`platform/scriptrun`, `NoProc`), `core/scriptsource`, `core/scriptbuild`, the Script port with the build methods (`stacks/sdk`, `core/stackport/script.go`, `app/stack_model.go` builder on the owner's assistant model, local builds on a preemptible lane job), the stack side (`stacks/agents/scripts.go`), the chat card (`frontend/.../ScriptDraftCard.vue`, `useScriptDrafts.ts`, `scriptsService.ts`), the capabilities item and the Panels-page list, ADR-0152 (proposed), the D0 audits for Qwen3.6 (8000 and 12000 tokens) and LFM2.5.
Checks run: `go test ./...` (backend), `-race` on `scriptbuild`, `scriptsource`, `stackport`, `scriptrun`, `capabilities`; `GOWORK=off go test ./...` in `stacks/sdk` and `stacks/agents` (and `-race` on agents); `check-complexity` (no new); `check-agent-harness.sh`; frontend `npm test` (4824), `npm run build`, `npm run test:visual` (671 passed; `activity.visual` mobile fails with a layout shift of the filter row and `assistant-canvas-touch` mobile failed once and passed on rerun: neither renders anything changed here; not confirmed against a clean tree because git is read-only for the agent).
**Not run:** `sudo scripts/check-sandbox-under-unit.sh`, the privileged helper tests, and one real scripted run under the actual unit; no end-to-end build on the deployed service (the build path is tested with fakes and a real lane, not against a live model through the card).

**Do not deploy the next build before the root checks plus one real scripted run under the unit.**

**Left, in order:**
1. Owner: root checks above; accept or change ADR-0152 (item 5: save is not step-up; the builder is the assistant model, R2b).
2. One real build through the card on the deployed service (Qwen3.6, then LFM): the card, Stop, a reload mid-build, Add, then ask for a panel that reads `script_<id>` and look at it.
3. After Add the card says "ask the assistant to show it in a panel"; the dry-run result is shown as JSON, not drawn in its piece kind. A "Use in a panel" button would close the loop.
4. Not built: disable, edit, a change-ledger entry and Undo for scripts, a Models-page role for the builder (R2), the looser-wording D0 run.

**Traps:** a local model needs a window of at least 16k for dynamic tools; the build needs a 12000-token reply budget (Qwen3.6 spent 8000 thinking on `rolling-average`; at 12000 it passed 3 of 3, median 92 s); `go test ./internal/platform/scriptrun` takes about 11 s; `ShapeOf` and `PathsOf` describe one structure twice; adding a field to `ScriptRequest` or `ScriptBuildRequest` fails a pin test on purpose; the Agents stack's route-count pin (`agents_test.go`) must change with each route; step-up is pinned to routes that call tools (ADR-0150).

**First file to open:** `docs/decisions/ADR-0152-scripted-sources-run-as-jailed-children-and-draw-nothing.md`, then `stacks/agents/scripts.go`.

## Remaining Work

The root checks, the live end-to-end build, "Use in a panel", disable/edit/ledger for scripts, the Models-page builder role, and the looser-wording run. Rung 4 (interactive widgets, e.g. a typed unit converter) stays not approved.
