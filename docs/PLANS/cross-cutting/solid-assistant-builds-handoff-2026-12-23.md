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

**Status:** partial. Steps 1 to 4 and the question card are built on one branch; the local-model numbers are still being taken, step 5 is not started. Why each step: the design,
[`solid-assistant-builds.md`](solid-assistant-builds.md).

## State
- PR #525 (panels and boards by tool name) is merged and deployed. PR #526 is merged (2026-12-23), one pull request for: step 4 (ADR-0173), step 1 (`TestScriptEval`), step 2 (ADR-0174), step 3 (ADR-0175), then the
  ranking repairs, then paths in other notations, the plain panel after a second refusal and the "not found" check (ADR-0174 and ADR-0156 amended, SPEC-008 2.54), then the question card (ADR-0176).
- **Not in #526:** the fixes of a second review of all of it (what the plain panel dropped, repeated tries of a board, a path beside the tool; ADR-0174). They were finished after the merge and are one commit on branch `panel-sort-top-total`, restarted from the merged `main`; they need a pull request of their own.
- Run on the last one: `go test ./...` in `backend`, `-race` in `stacks/agents` and on the script builder, complexity, harness, `npm test`, `npm run build`, the browser suite. All pass.
- DeepSeek, 5 runs a case, on the last commit: top, total, join, values, which one 5 of 5; vague (asked with choices) 5 of 5; no data 3 of 5 by the count, and all 5 said that the change cannot be shown. The run just before the last fix gave vague 4 of 5 (it guessed once) and no data 0 of 5, so these two move from run to run. Real script builds, before the review: join and values 5 of 5.
- LFM2.5, `top`: 0 of 4 before step 2, 6 of 10 after it, 5 of 6 with the ranking repairs; the sixth failed on a path that is read now. **Its other cases and all of Qwen3.6 are not measured, and the plain panel and the "not found" check have not met a
  live model that needs them.**

## Left, in order
1. **When the owner says so** (3 to 4 hours, not scheduled): the eval of steps 2 and 3 on LFM2.5 and Qwen3.6 (`TestScriptEval`, `TestPanelEval`, and `TestScriptBuildEval` in `backend/internal/app`), with `PANEL_EVAL_THINKING=1365`: without a thinking budget the local models are cut off, which
  the service does not do. Write the table into `docs/learnings/mcp.md`; read the refused drafts, not only the counts.
2. Owner: merge the review fixes and deploy, then ask for something vague ("Make me a dashboard panel") and press a choice.
3. Step 5 below, then the checks in the app under "After the merge" that were not done.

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

## After the merge: the owner's checks
1. On LFM2.5: "Make a dashboard panel with today's weather", then "Make a dashboard board with today's weather and this computer's CPU and memory". Preview, add, reload the dashboard.
2. "Make a dashboard panel that ranks my 5 most played films": no script, five rows, the card says what it left out.
3. On a phone: the message box, the line above it, Edit then *Add tab*.

## Work left
### Step 5: one widget from a ready layout
- Try one layout (steps with arrows, the usual failure). The model fills typed slots, our code writes the HTML inside the closed frame (ADR-0159); every slot is escaped.
- Compare with free code on the same requests: `TestWidgetEval` in `backend/internal/app`, then the browser half (commands in `widget-builds-any-model-handoff-2026-12-23.md`). Look at the pictures.
- Tests: slots with markup, quotes, very long and empty text; both screen sizes; the frame's own check names no fault.
- **Accept:** clearly better than free code on LFM2.5 and no worse on the others. If not, stop and write it down as a dead end.

## Also open
- See the note on a real card in the app: a layout refused twice, then the line under the title. Component tests cover it; no screenshot was taken.
- A chat can draft a new board with sections as tabs, but cannot add a panel to an existing tab. Owner to decide.
- `readOnlyHint: true` on nodeherder's reading tools, in its own repository (ADR-0171).

## Traps
- A replayed chat shows one fault is gone, not that the model succeeds. "Card" is not "right" either: compare values.
- The evals and the browser suite slow each other, and one canvas test fails while a model uses the processor.
- A new argument or a longer first sentence of a tool can push a 16k chat over its room. `TestToolRoomEval` in `backend` is the guard, do not raise its numbers: free the room first.
- After `UPDATE_GOLDEN=1` run the backend's tests with `-count=1`: they read a file of another module, and the cache does not see it change.

## First command
`git log --oneline -15 main`, then "Left, in order", item 1.
