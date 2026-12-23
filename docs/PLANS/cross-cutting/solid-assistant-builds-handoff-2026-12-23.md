---
status: partial
date: 2026-12-23
last_reviewed: 2026-12-23
related_specs: [SPEC-001, SPEC-003, SPEC-008]
constitution_references: [II.3, II.13, II.15, I.5]
related_plans: [solid-assistant-builds, widget-builds-any-model-handoff-2026-12-23]
evidence: Owner, 2026-12-23 - "create pr and a handover to do the work. models to test are lfm and qwen 3.6 and deepseek cloud provider opencode". ADR-0172; learnings mcp.md of the same day.
---

# Solid assistant builds (handoff)

**Status:** partial. Panels and boards are built (ADR-0172); scripts, call repair and widgets are not started. Why each step: the design,
[`solid-assistant-builds.md`](solid-assistant-builds.md). This file replaces the "dashboard grid and tool audit" handoff.

## State
- Branch `assistant-builds-by-tool-name`, one pull request, no merge order. It holds the panel and board drafts by tool name, the narrower message box, *Add tab* in the edit bar, and these plans.
- Run on it: `go test ./...` in `stacks/agents` and `backend`, `go build`, complexity, `npm test`, `npm run build`, the full browser suite, the harness.
- Model results: LFM2.5 12 of 12 (weather, machine, source, board, 3 each). One fix came after that run (invented arguments of `machine`; unit test only). DeepSeek 1 of 1 (weather, second draft, 14 s). **Qwen3.6 not run.** Nothing tried in the deployed service.

## Models
Ids of `GET /v1/models` on the service: `LFM2.5-24B-A2B`, `Qwen3.6 35B A3B`, `deepseek-v4.1-flash` (cloud, provider OpenCode).

```bash
cd stacks/agents
PANEL_EVAL_URL=http://localhost:4001 PANEL_EVAL_MODEL='deepseek-v4.1-flash' PANEL_EVAL_TOKEN="$LLM_PROXY_TOKEN" \
  PANEL_EVAL_RUNS=5 go test . -count=1 -run TestPanelEval -v -timeout 60m > <file>; grep ^EVAL <file>
```
Checked with DeepSeek. The two local ids go the same way but were not tried through the service. One at a time: they share the graphics card, and asking for one unloads the other. Not near :36 past the hour, when the newsroom
job swaps the model. `PANEL_EVAL_REQUEST` adds a recorded chat's system prompt and tools, which is closer to the real thing: local models only, it holds the owner's text.
The script and widget evals also go to a cloud model, so they use made-up data only.

## After the merge: check panels first
1. Owner deploys. `/usr/local/bin/llm-proxy --version` must name the merged commit.
2. `TestPanelEval`, 5 runs a case, on each of the three models. Read the drafts, not just the count. Write the table into `docs/learnings/mcp.md`.
3. Owner, in the app, on LFM2.5: "Make a dashboard panel with today's weather", then "Make a dashboard board with today's weather and this computer's CPU and memory". Preview, add, reload the dashboard.
4. Owner, on a phone: the message box, the line above it, Edit then *Add tab*.
**Go on when** each case has at least 4 of 5 on each model. If not, fix what the drafts show first.

## Work, in order
Each step: baseline, failing test, code, the evals on the three models, docs. One pull request a step.

### Step 1: the script baseline
- Add `TestScriptEval` beside `panel_eval_test.go` (share the chat loop). A fake script host records what `StartBuild` is given; no code is written. Cases, with made-up answers whose right result is known:

| Case | Request | Right when |
|---|---|---|
| top | "Rank the 5 most played films" (list of 30, one without a play count) | the five, in order |
| total | "Total size of my library in GB" | the sum, right unit |
| values | "Rain sensor, garden temperature and weather alert" (3 MCP calls, nested answers) | the three values |
| join | "Free space of each folder as a share of its disk" (two answers) | needs a script; both inputs reach the builder |
| no data | "How much did it change since yesterday" | says it cannot; no card |

- Run on the three models before any change. Save as the "before" column.

### Step 2: sort, top and total without a script
- `Piece` gets `sort` (a key of the rows, `-` for largest first), `top` (1 to 50) and `total` (`sum`, `avg`, `min`, `max`, `count`): `stacks/agents/panels/panels.go`, applied in `drawTable`, `drawList`, `drawChart`, `drawNumber` after the path is read.
- The simple form takes the same three and finds the key by name (`panels/compose.go`, `keepShown` and `squashedEqual`): `propose_simple.go`, `simpleProperties` in `panels_routes.go`, the board's schema in `board_propose.go`.
- `frontend/src/types/panels.ts` `PanelPiece`, and check that the panel builder keeps the three when it saves a panel it did not make.
- `propose_script_source` says in its description that ranking and totals are a panel's.
- Tests: rows with a missing, null or text value (sorted last, left out of a total, and said so); numbers as text; ties keep their order; `top` over the length; a `sort` key no row has is refused with the keys there are; an empty list; a saved panel without the fields reads as before; the prompt golden (`testdata/prompt-tools.json`) and the 8k and 16k size tests still pass.
- **Accept:** `top` and `total` at least 9 of 10 on each model, with no script started.

### Step 3: a script names its tools, never paths
- `fields` becomes optional in `scriptCall` (`stacks/agents/script_calls.go`). Without it, code lists the answer's values and their places (the walk of `panels.Compose`) and gives them to the builder through `callsHint`; a source's read works alike. A bounded list: say what was left out. `name` may be left out too, made from the tool.
- `callsFields` feeds the check that an answer depends on its fields (ADR-0156, amended). Without declared fields that check has nothing to test: decide in the ADR whether the builder names the values it used, or the check is skipped. Do not declare every value: a script rightly ignores most.
- The owner still approves fixed calls with the passphrase; the client still never sends them.
- Tests: no `fields` starts a build; given `fields` behave as today; a refused call and an empty answer are still refused before the build; a "which device did you mean" answer is refused; the hint stays within its limit; saving still needs step-up.
- **Accept:** `values` and `join` at least 9 of 10 on each model, `no data` never ends in a card. Then real builds of `values` and `join` (`script_build_call_test.go` in `backend/internal/app` shows the wiring), 3 a model, results compared with the known ones.

### Step 4: repair a call only when it can mean one thing
- `stacksdk.DecodeArgs` already reads a number, yes/no, list or object sent as text, for the stacks' tools. Missing: one item where a list is wanted, a list of one where a text is wanted, null for an optional value; and the same for built-in tools (`validateToolArgs`, `backend/internal/core/assistant/tool_exec.go`).
- **Security:** the guardrails and the tool must read the same repaired call, and the order of repeated names must hold (`proxy.DecodeToolArgs`, `stacks/sdk/args_test.go`; learnings `agent-loop.md`, 2026-12-23). Never repair a path, a command or a tool name.
- It changes an earlier rule of the owner ("no guesses"). The owner said yes to a message that asked this among other things: confirm the wording in the ADR before building.
- Tests: each repair; each near miss that has two readings stays refused by name; a guardrail blocks the repaired form of a blocked call; refused calls are logged with their shape (names and kinds, never values).
- **Accept:** the panel and script evals do not drop on any model, and fewer drafts are needed.

### Step 5: one widget from a ready layout
- Try one layout (steps with arrows, the usual failure). The model fills typed slots, our code writes the HTML inside the closed frame (ADR-0159); every slot is escaped.
- Compare with free code on the same requests: `TestWidgetEval` in `backend/internal/app`, then the browser half (commands in `widget-builds-any-model-handoff-2026-12-23.md`). Look at the pictures.
- Tests: slots with markup, quotes, very long and empty text; both screen sizes; the frame's own check names no fault.
- **Accept:** clearly better than free code on LFM2.5 and no worse on the others. If not, stop and write it down as a dead end.

## Also open
- A chat can draft a new board with sections as tabs, but cannot add a panel to an existing tab. Owner to decide.
- `readOnlyHint: true` on nodeherder's reading tools, in its own repository (ADR-0171).
- The card shows the request beside the result (design, point 5): with step 3.

## Traps
- A replayed chat shows one fault is gone, not that the model succeeds. "Card" is not "right" either: compare values.
- The evals and the browser suite slow each other, and one canvas test fails while a model uses the processor.
- A new argument or a longer first sentence of a tool pushes a 16k chat over its room; about 8 characters are left. `TestToolRoomEval` in `backend` is the guard, do not raise its numbers. Steps 2 and 3 add arguments: free the room first.
- After `UPDATE_GOLDEN=1` run the backend's tests with `-count=1`: they read a file of another module, and the cache does not see it change.

## First command
`git log --oneline -3 && /usr/local/bin/llm-proxy --version`, then "After the merge", item 2.
