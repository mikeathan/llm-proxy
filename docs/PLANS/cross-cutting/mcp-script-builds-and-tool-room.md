---
status: partial
date: 2026-12-21
last_reviewed: 2026-12-21
related_specs: [SPEC-001, SPEC-005, SPEC-008]
related_plans: [tool-schema-deferral-handoff-2026-12-20, script-card-handoff-2026-12-19]
evidence: conv_20261221080653 (history, recording 20261221T080711Z_9fe25bc5088f182e), journal of llm-proxy.service 2026-12-21 07:19-08:10, live GET /admin/api/mcp/servers; all read 2026-12-21. Details and numbers in the design companion.
---

# Script builds over MCP tools, and room in the window: plan

**Status: partial: Phases 0 (logging), 1 (local), 2 and 3 are merged (#501, #502, #503) and deployed (binary 9c10c016, 2026-12-21 16:43); the cloud guard is built (not deployed); Phase 4 (vertex runs) remains. The "waits on D1 to D3" and "not committed" wording below is stale.**  See the handoff for the 2026-12-21 evening additions (refusal excerpt, repeat nag, three owner decisions). Written 2026-12-21 after two live failures of "Build a script over the list read of nodeherder that contains garden
temperature, attic room leak sensor and weather alert integration" (Qwen3.6 35B A3B, local, 16,384-token window). The full
evidence, code map, designs, test lists and ADR drafts are in the companion:
[`mcp-script-builds-and-tool-room-design.md`](mcp-script-builds-and-tool-room-design.md). **Read it before starting any phase.**

Related: ADR-0099 (panel gate), ADR-0107 (tool schemas stay eager, "reopen when a run on vertex hits the context limit": it has),
ADR-0150 (what is step-up), ADR-0152 (scripted sources), ADR-0153 (tool hint), ADR-0154 (scripts over a saved MCP read), ADR-0155 (stubs).
Constitution: II.3 (scripts run jailed), II.6 (budget and sieve), II.10 (guardrail decisions), II.13 (prompts only in `templates.go`),
II.15 (tool output is data), I.5 (step-up for what chooses an MCP tool's arguments).

## The owner's requirements (quoted)

- "the solution cannot be a hack or for local or cloud providers it needs to be agnostic"
- "for 1 I thought that I don't need to add reads anymore and it would be discovered automatically"

## What went wrong (summary; evidence in the companion, section 1)

1. **The request could never produce its values.** `list` is the only saved read on nodeherder and calls `list_integrations` (integration
   metadata). Garden temperature and the attic sensor come from `query_device`, weather warnings from `query_integration`. A script reads exactly
   one saved call (ADR-0154). The 07:19 run built a script over the integration list; its dry run "passed" with nulls, so the panel had nothing to
   draw ("no outputs"). There is also no device named "attic room leak" (nearest: "Attic Room Rain Sensor", "Attic alarm").
   **The owner's expectation is not built:** today a script over MCP needs a *saved* read, drafted by `propose_mcp_read` and saved by the owner
   on a card. Panels already work the way the owner expected: a panel piece names the MCP tool and its arguments itself, and Save approves them.
2. **Every chat carries the whole catalogue.** 46 tools, 46,789 characters of schema plus a 7,032-character system head = 14,033 prompt tokens
   on turn 1, against 16,384 − 4,096 output reserve = 12,288. The run was over its limit before it started. It finished at 07:19 only because the
   replies were short; at 08:07 the fifth request had about 820 tokens of window left and was cut by the window (`finish_reason length`), and
   #499's `fixedPartFillsLimit` ended the run ("does not even finish").
3. **The ADR-0155 stubs never engaged in production.** Zero "tool schemas do not fit the window" lines since deploy; the recording shows all 46
   schemas whole. The same request replayed in a unit test (agent and chat service, streaming and not) stubs 24 tools (46.8k → 19k characters).
   The deployed binary calls `deferToolSchemas` (checked with `go tool objdump`). Cause not found; ruled-out list in the companion.
4. **Correction to the first report:** llama-server *does* enforce the thinking budget (1,365 asked; the 6,046-character turn is about 1,400
   tokens). The warning "server may not be enforcing" is a false positive of `ReasoningBudgetExceeded` (4 characters per token assumed). The real
   fault is that a turn is started with less room than its output reserve.

## Decisions the owner takes before building (companion section 3 has the options)

- **D1 (Phase 2).** Scripts over MCP take their calls inline, discovered by the model like panel pieces; **saving such a script becomes step-up**,
  because saving it chooses an MCP tool's arguments (the ADR-0150 rule). Saved reads stay valid but are no longer needed. Recommended: yes.
- **D2 (Phase 3).** A run's tool list is chosen by the job, for every provider: the job's tools whole, the rest as stubs (callable, validated
  against the full schema). Recommended: yes, with the eval gate. Alternative: job tools only (smaller, but a tool outside the job is unreachable).
- **D3 (Phase 3).** How a typed message (no menu pick) finds its job: a one-shot router call, a lexical matcher, or no job (full list). Recommended:
  menu pick first; router call second, measured.

## Phases

Order: 0 → 1 → 2 → 3 → 4 → 5. Phases 0 and 1 are small and independent; 2 and 3 need D1/D2/D3 and an ADR each. Every phase is TDD
(`.agents/skills/tdd-guide/SKILL.md`) and ends with the gate in AGENTS.md → Workflow.

### Phase 0: find why the stubs never engage (backend, agent loop)
Add one Debug/Info line per early exit of `fitSchemasToWindow` / `deferToolSchemas` (`tool_defer.go`) naming the reason (not local, channel,
small window, not native, no budget, list error, no run, `over <= 0` with `limit`, `fixed`, `room`). Write a composition-level test that builds the
chat run the way `internal/app` does (real `run.ResolveOptions`, real provider wrappers, an `Orchestrator` with ratios, hot memory on) over the
recorded tools (fixture from the recording, section 1.4 of the companion) and asserts stubs on the wire. Owner deploys; one retry on vertex.
**Accept:** the journal shows either the deferral line or the named early exit for a chat on the 16k Qwen; the cause is written in
`docs/learnings/agent-loop.md` and fixed with a regression test.

### Phase 1: never start a turn without room for its answer (backend, agent loop; provider-agnostic)
1. Before every request: if the prepared request's estimate plus the turn's minimum output does not fit the window (local: serving context; cloud:
   the model's context length from metadata, when known), shrink what can be shrunk; if the fixed part alone does not fit, end the run **at turn 1**
   with the actionable message (today this happens only after a length cut, minutes in).
2. When the room left is below `MaxTokens`, send this turn's `max_tokens` and think budget lowered to the room (reuse `lowerThinkBudgetToOutputCap`),
   so the turn ends cleanly instead of being cut by the window.
3. Fix the false "server may not be enforcing" warning: compare against the learned characters-per-token ratio with a margin, not 4.
**Accept:** unit tests for each; the recorded 08:07 run replayed shows turn 5 sent with a lowered cap, or the run refused at turn 1 when nothing can fit.

### Phase 2: scripts discover their MCP calls; no saved read needed (stacks/agents, backend scriptbuild, frontend card) — needs D1 + ADR-0156
1. `propose_script_source` takes `calls`: 1 to 4 named MCP calls `{name, server, tool, args}` on Allow servers, found by the model from the server's
   guide and its own trial calls (as `propose_panel` does). Each call is made once at propose time; a refused call returns the server's words so the
   model corrects it (same as `propose_mcp_read`). The script's input becomes one JSON object `{"<name>": <answer>, ...}`.
2. Before any model minutes: each call names the `fields` (label + path) the request needs, picked by the model from the trial answer, and the
   answer must hold every one (`sources.ReadingOf(...).Dry`, the check `propose_mcp_read` and `mcpScriptShape` already use). A call whose answer
   lacks them (a server's "which device did you mean" list, an empty result) is refused before the build, with the answer's own keys so the model
   corrects the arguments. No server-specific rule. The builder's "cannot" path (`FailureCannot`) stays the second check.
3. The saved script stores its calls (`Inputs`); a run calls them, joins the answers and runs the code. The save route becomes **step-up** when the
   script has calls (route table in `stacks/agents/agents.go`); the card asks for the passphrase like the panel card.
4. Value-picking without computation is routed to panels: `propose_script_source` refuses a request that only picks values and names
   `propose_panel` (prompt text in the tool description; the builder's own "no script needed" is a reason, not a failure).
5. Saved reads keep working (existing scripts load unchanged; `SourceKind` zero value stays HTTP). `propose_mcp_read` stays for owners who want a
   named reusable read.
**Accept:** the owner's original sentence, on vertex, ends in either a panel with three pieces (garden temperature, attic rain sensor, alerts) or a
script card over three discovered calls, with no read saved first; tests listed in the companion section 4.2.

### Phase 3: the job decides which schemas travel whole (backend, agent loop + toolpolicy) — needs D2, D3 + ADR-0157
1. A **job** is chosen once when the run is built: from the menu's tool hint (ADR-0153) deterministically; for a typed message per D3.
2. `toolpolicy.ForJob(job)` keeps the core (the small-window categories), the job's family (build: `propose_*`, `check_setup`, `capabilities`, the
   named MCP server's tools and guide, HTTP source tools) whole, and sends every other tool as a stub (`stubTool`, ADR-0155). Validation keeps the
   full schemas. Same for local and cloud; fixed for the whole run (no mid-run change, so ADR-0107's cache objection does not apply).
3. With no job, behaviour is today's (ADR-0155 measured stubs stay as the safety net).
**Accept:** first request of a build job on the recorded workspace ≤ 9k tokens (estimate, companion 4.3); the eval gate (`window-eval.py`,
General-profile `prompt-eval.py`) shows no drop in right-first-tool; a cloud chat's request shrinks by the stubbed characters.

### Phase 4: vertex end-to-end and the docs pass
Retry the owner's sentence (away from :36 past the hour, when Qwen is swapped out), a menu-picked script line, and a cloud model chat. Harvest into
SPEC-001 (agent loop: room guard, job tool sets), SPEC-008 (scripts over MCP calls), ADR statuses, `docs/learnings/{agent-loop,mcp}.md`.
**Accept:** the three runs finish; harness check passes; this plan is harvested and archived.

## Built 2026-12-21 (since merged and deployed, see the status line; checks run: `go build ./...`, `go test ./...`, `go run ./tools/check-complexity/`: all clean)
- **Phase 0, logging half:** `tool_defer.go` names every exit of the schema decision (`tool schema fit`, `decision` field; section 4.4 of the companion).
  Not built: the composition-level test over the app's real `run.ResolveOptions` (the unit replay already stubs 24 tools, so the gap is in what the app
  wires), and the cause itself: the owner deploys and retries one chat on vertex, then reads the line from the journal and writes the cause into
  `docs/learnings/agent-loop.md`.
- **Phase 1, items 1 to 3 for local runs:** `turn_room.go` (refusal under 1,024 tokens of room, lowered `max_tokens` and think budget otherwise),
  `TokenRatios.Observed`, the corrected `ReasoningBudgetExceeded`. Tests: `turn_room_test.go`, `tool_defer_test.go`, `token_ratios_test.go`.
  Cloud guard: built 2026-12-21 evening (`AgentOptions.WindowTokens`, ADR-0155 amendment). Not built: replay of the recorded 08:07 run.

- **Phase 2 (D1 option (a) confirmed by the owner 2026-12-21: the model finds the arguments; the owner never types parameter names):** `stacks/agents/script_calls.go`, `scripts.go`, route `POST /admin/api/scripts/with-calls` (step-up), `models.ScriptCallSetting`, capabilities `scriptable`, card in `ScriptDraftCard.vue`. ADR-0156 filed as proposed.
- **Phase 3 (D2 by job, D3 slash command or menu pick, no router):** `toolpolicy/job.go`, `Agent.SetJob`/`jobDeferred`, `Request.Job`, `commands/jobs.go` (`/script`, `/panel`, `/create`, `/exit`), frontend job indicator, Exit button and a deterministic suggestion hint. ADR-0157 filed as proposed.
- Checks run: backend build, test, complexity; stacks tests; `vue-tsc`; `npm test`; `npm run build`; `npm run test:visual` (one Activity-page mobile snapshot fails, relative times; no code of this work is on that page, not proven pre-existing).

## Remaining Work
Phase 4: deploy, then run the owner's sentence, a menu-picked script line and a cloud chat on vertex. Phase 0 cause (read the `tool schema fit` line), Phase 1 cloud guard, composition-level test. See [the handoff](mcp-script-builds-and-tool-room-handoff-2026-12-21.md). (older notes follow)

Phase 0 cause (after deploy), the Phase 1 cloud guard, then Phases 2 to 4. Read the companion first; ask the owner D1 to D3 before Phase 2. The earlier handoff
[`tool-schema-deferral-handoff-2026-12-20.md`](tool-schema-deferral-handoff-2026-12-20.md) is superseded by Phase 0 and Phase 3 for what it left.
