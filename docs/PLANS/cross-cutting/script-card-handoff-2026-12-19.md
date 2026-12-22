---
status: partial
date: 2026-12-19
last_reviewed: 2026-12-22
related_specs: [SPEC-008]
related_plans: []
evidence: Branch claude/script-card-kept-with-chat; checks listed below were run 2026-12-19. Live findings are in docs/learnings/platform.md (2026-12-19 entries).
---

# Script build card: handoff

**Status: partial.** Branch `claude/script-card-kept-with-chat`, on top of `main` (`db43ebd5`). Pushed with the pull request; merge order does not matter.

## Built

- A card a tool offers is kept on the session (`AssistantSession.Cards`, newest 20) and shown again when the conversation is loaded
  (`keepToolCard`, `loadSession`): a tab that missed the live event no longer loses it.
- A removed script goes on a shelf (`removed_scripts`, newest 12) and the card's "Add again" puts it back with its code
  (`POST /admin/api/scripts/restore`); the card says "Removed from your scripts" when an added script is gone.
- `propose_script_source` refuses a missing or wrong read with the source's read names.

- **Second pass the same day** (owner's two failed builds, learnings 2026-12-19): the builder prompt tolerates missing and null keys; a crash is
  repaired once (error name and line only) and the card says why it failed; the card shows a stage, a characters-so-far count and a stuck warning;
  the capability menu's script examples come from the owner's reads; `propose_script_source` says a script sees one answer only.

- **Third pass** (owner: "it keeps failing on fields", learnings 2026-12-19 mcp.md): the cause was data and read choice, not extraction.
  `playcounts` on vertex had no `userId`, so Jellyfin sent no `UserData`; the owner's read was changed on vertex (`&userId=` of the owner's
  user; backup of the old read in `/tmp/w/jellyfin-backup.json`, not kept in the repo) and a live build then gave the right top 5.
  Code: `propose_script_source` refuses at once when a read's named field is empty in the answer (`Reading.Dry`); the menu offers only what a read's
  fields hold and drops fields the last answer left empty (`ServicePart.Fields`, `ReadState.Dry`); the refusal lists each read's description; the
  builder's **user** text now carries the read's description and where it picks values (`ScriptBuildRequest.Hint`, `BuildPromptFor`; system text
  unchanged, so the D0 numbers still describe it); an empty result is written again once (the `sizes` build had printed `[]` and shown ready); the card shows "Step n of 4", no character counts.

- **Fourth pass** (owner, 2026-12-19: build `63a8faf3…` failed with the input's shape as the "script"; a removed script left its panel card on the dashboard). **Merged as #485.** Reply parsing is line by line and `ParseReply` rejects a block that opens like JSON; a reply with no script is asked for again once (first try only); `Config.Trace` logs each reply and dry run (ADR-0152 amendment); removing a script removes the panels that read only it (`stacks/agents/scripts.go`), and the Dashboard drops cards of panels that are gone (`DashboardView.vue`). Cause of the `63a8faf3…` failure is **inferred**: the reply was never kept.

- **Fifth pass** (owner, 2026-12-20, branch `claude/script-card-units-and-steps`): the session list says **Building** while a script build runs
  (`utils/assistant/buildingSessions.ts`, marked by the card; the turn's own "Running" ends when the build starts, and a mark expires after 11 minutes, so
  it shows only once the card has loaded); steps are numbered in the order reached with no "of 4" (a model that does not think has no step 2);
  the builder's user text says to print sizes as plain bytes under `*_bytes` and durations as seconds under `*_seconds` (`unitRule`, system text unchanged)
  and `scriptPanel` gives those columns and number pieces the matching unit, so `units.Format` draws them (an already-saved panel keeps its old columns until
  the script is rebuilt); the capability menu's limit line (`scriptLimit`) is one short sentence.

## Checks run

Backend `go build`, `go test ./...`, `check-complexity`; stacks `go test ./...`; frontend `npm test`, `npm run build`;
`scripts/check-agent-harness.sh`. **Not run:** `npm run test:visual`, a real phone run on the deployed build, the page-outage retry.

## Left, in order

0. **Done 2026-12-20 (trace read; see learnings platform.md, same date): no re-ask, two empty first tries repaired on try 2, builds take 4–6 min. Still to check by hand: panel removal on a board.** Original step: deploy the fourth pass and read the trace. Run the hollyar "5 largest by size in the storage read" request about 5 times; for each build read the app log lines `script build reply` and `script build dry run` (`blocks=` says which fences the reply held). Then remove a script that has a panel on a board and confirm the card goes. Eval: `backend/tools/scripted-source-eval` was run once 2026-12-19 (see learnings); D0 30 of 30, hollyar-shaped case 9 of 10 (`testdata/scripted-source-eval-live/`, run with `-cases`); it uses the product parser but not the product's call settings (no streaming, no thinking switch), so it cannot reproduce the original failure. A whole eval run takes about 76 minutes of the model: chats wait. Per-call medians reach 186 s, so a build with a first try, a re-ask, a repair and a model load can reach the 10-minute `TotalTimeout`; no re-ask was needed in 49 replies, so nothing changed.
1. **Done 2026-12-19 (deployed, works per the owner): "Show it in a panel" on the added card.** `POST /admin/api/scripts/panel` runs the saved script once and drafts the piece from the shape of what it printed (`stacks/agents/scripts_panel.go`: list of records → table, plain list → list, number, text, record → one piece per plain key); the card hands the draft to the chat as the usual panel draft card, and the owner previews and adds it there (that save stays step-up). A dismissed draft of identical content is not offered again (`usePanelDrafts.offer`).
2. **Deploy this branch** (nothing of the third pass is on vertex yet; the live `playcounts` build ran on a6c7d3c2 with only the data fixed) and
   run the "5 largest" request once to see the hint reach the builder. The `movies` read's units look swapped (Runtime on `GB`, Total on `ticks`).
3. **The builder model** is the owner's assistant model (`SelectModels`), so a chat on another model swaps models twice. The owner asked for
   "what the model is set to" and is open to a cloud model (it sees the request and the shape, never values): nothing to change unless they want it said on the card.
4. **The unreachable page** (phone, and ssh, while a run is going). Not reproduced from the box: a 0.2 s ping to the router across both model
   swaps showed no gap. Retry from the phone and note whether ssh and the page drop together and when.

5. **Scripts over MCP sources (ADR-0154 proposed 2026-12-20, owner to accept or change; not built).** A script is HTTP-only on purpose (ADR-0152; `propose_script_source` refuses an MCP server's name, and
   `scriptSayings` offers examples for HTTP sources only). An MCP tool call has no saved read and no known answer shape, takes arguments and may have side
   effects, so a dry run on every build and refresh is a risk. Before building it, an ADR must choose which MCP tools count as safe reads and how the builder
   learns the shape. Start only with a concrete read in mind (for example a nodeherder query). A panel can already read an MCP tool directly.
6. **After deploy:** rebuild the hollyar "5 largest" script and check the size column shows e.g. `903.3 MB`, not `884528.00 B`; check a build with thinking
   off numbers its steps 1, 2, 3; leave the chat while a build runs and see the Building tag on its conversation.

## Added 2026-12-20: off / rename / Undo for scripts, and the widgets question (merged as #490)

- **Built:** `POST /admin/api/scripts/update` (switch a script off or on, rename; the id never changes), `savedScript.Off` and the core's
  `ScriptSetting.Off` (round-trip test updated), script entries in the change ledger (`ledgerScripts`, kind `script`; save, remove, restore, switch, rename) with Undo
  (`undoScript`; an undone save goes on the shelf), `SavedScripts.vue` (Switch off/on, Rename, Recently removed). A panel on an off script shows "this script is switched off".
  Checks run: stacks `go test ./...`, backend `go build`, `go test ./...`, `check-complexity`, frontend `npm test`, `npm run build`, harness check. **Not run:** `npm run test:visual`, a live run.
- **Replace in place (built the same day, also in #490):** `scriptsReplace` (`stacks/agents/scripts.go`), the card's "What to do with it" choice
  (`ScriptDraftCard.vue`), "Change it" on the Scripts page (stages a message and the build tool with `stageDraft`, preselects with `utils/assistant/scriptChange.ts`),
  ADR-0152 amendment. Tests: stacks `scripts_test.go` (`TestScriptsReplace_*`), `ScriptDraftCard`/`SavedScripts` component tests. **Not run live.** `npm run test:visual`:
  678 passed, 1 failed (`activity.visual.spec.ts` mobile), the one this file already lists as failing on a clean `main`; not re-checked on a clean tree here. New spec
  `frontend/e2e/scripts-change.visual.spec.ts` (layout asserts, no baseline images; run with `SCREENSHOTS=1` to get the pictures). The Scripts row keeps three buttons and a ⋯ menu
  (Switch off/on, Rename, Remove). "Change it" stages its message through `stageDraft` (the workspace view is kept alive, so the chat watches it); the card takes the
  preselection only if it was offered after the choice, and only the first such card.
- **(4) Widgets: the owner asked for (b) on 2026-12-22 and it is built, with no data in the frame (ADR-0159).** (a), typed inputs for a script's panel, was built later that day as lists to pick from, with no typed value (ADR-0162). The plan as it was: The owner asked (2026-12-20) for a script's result to sit in a card "with inputs or any
  components for rendering depending on the request". Rung 4 is "not approved" in `feature-builder-plugins.md` until the owner picks.
  - **(a) Typed inputs and components, no model-written browser code (recommended).**
    1. ADR-0097 amendment: new piece kinds (gauge, progress, bar/line, key-value grid, badge) and an `inputs` list on a panel (select, number, toggle, text, date range) that a
       piece reads by name. Ask first: it changes the `propose_panel` contract and schema size. First file: `frontend/src/domain/panels.ts`, then `stacks/agents/panels/panels.go`.
    2. Parameters reach a script one of two ways, owner to choose: a new `ScriptRequest` field (changes the port, needs the ADR-0152 amendment; a test pins it to three fields on
       purpose) or the values folded into `Input` under a reserved key (no port change). The builder gets parameter names and types as shape only, never values.
    3. Runs on submit, never per keystroke: the runner allows 2 scripts at once and refuses a third.
    4. The build card and the panel draft say which inputs the script takes; the generic renderer draws them (no new visual language, `npm run test:visual`).
    5. Acceptance: a panel with a select over a script re-runs it with the chosen value; a bad value is refused by the server with the core's sentence; D0-style eval case for a
       script that takes a parameter.
  - **(b) Rung 4, model-written HTML/JS in a sandboxed frame.** Only if the owner wants arbitrary layouts. A separate route with `sandbox allow-scripts`, no same-origin, data by
    `postMessage` only (the admin CSP's `script-src 'self'` blocks a `srcdoc` frame), an I.5 review and its own ADR. Riskiest; hold until (a) has run for a while.
  - **Also open, smaller:** "Recently removed" shows a script's id, not its title; the movies read's units look swapped; deploy and the root sandbox checks (items 0 to 2 above).

## Added 2026-12-22: the Scripts tab, widgets and the capability panel (branch `feature/scripts-page-and-widgets`, merged as #509 and deployed 2026-12-22)

- **Built:** scripts newest first with select, select all, remove several and one Undo; widgets (ADR-0159). Unit, `-race` (`stacks/agents`, `scriptbuild`, `stackport`, `transport/http`), complexity, harness and browser specs were run.
  The frame was also run once from the real binary, signed in, on a throwaway data folder, with a widget put there by hand.
  Also built: widgets with readings (ADR-0160), the owner's choice to allow one widget its readings in Firefox (`WidgetAllow.vue`, `POST /admin/api/widgets/allow`), and the capability panel that opens on examples
  (ADR-0101 amendment, `capabilities/ideas.go`, `CapabilitySheet.vue`). The full visual suite has one failure, `activity.visual.spec.ts` on mobile, which also fails on a clean `main`.
- **Not run:** a widget built by a real model (how good the code is on the local models is unmeasured); Safari; 3D (WebGL) in Firefox; the browser specs in Firefox (there the real binary was run by script: the check, allowing a widget, its readings, Stop, and presses on links); `scripts/check-sandbox-under-unit.sh` (needs root; the script runner itself did not change).
- **Left, in order:**
  1. Done: #509 is merged and deployed. ADR-0159 and ADR-0160 were accepted on 2026-12-22.
  2. After a deploy, "Build a widget: a calculator" and "a rotating 3D globe" with the usual model; write what came out in `docs/learnings/admin-ui.md`. First file if the code is weak: `backend/internal/core/widgetsource/widgetsource.go`.
  3. Widgets with readings are built (ADR-0160, same branch). After the deploy, try the "Live gauge" idea (this computer's memory and CPU use) with the usual model; in Firefox press
     *Allow my readings in this browser* on its card once it is saved. This computer's reading has no temperature: that needs a connected source. Weak
     code: `readingsText` in `backend/internal/core/widgetsource/widgetsource.go`. Wrong calls: `propose_widget`'s `readings` in `stacks/agents/widgets.go`.
  4. Not planned: buttons inside a widget; maps (pictures would have to come from the server).

## Added 2026-12-22, later: drafts that can be changed, lists, and model swaps (branch `feature/widget-drafts-inputs-and-model-swaps`, one pull request)

- **Built, one commit each:** a widget run told how to read live values, with its own command `/widget` (ADR-0157 amendment); background model calls that stand back while the owner uses a local model (ADR-0071 amendment); a widget too large
  for the window refused at once; a draft changed or fixed from its card; sample values; full screen; a widget that remembers (ADR-0161); lists to pick from on panels and on scripts over MCP
  calls (ADR-0162), which is item (4)(a) above in a bounded form: options approved at the save, no typed value.
- **Checks run on the branch, 2026-12-22:** backend `go build`, `go test ./...`, `check-complexity`; `go test ./...` of all seven stack modules; `-race` on `internal/app`, `chat`, `scriptbuild`,
  `stackport`, `agents`, `newsroom` and `sdk`; frontend `npm test` and `npm run build`; harness check: all pass. `npm run test:visual`: 774 passed, 42 skipped, 2 failed:
  `activity.visual.spec.ts` on mobile, which fails on a clean `main` too, and the finger drag in `dashboard-sections.visual.spec.ts`, once, while the race tests ran beside it (16 of 16 alone).
- **Known limit:** every option of a draft is tried within 45 seconds, a script's one after another, so a slow server allows fewer options; the refusal says so and blames no option.
- **Not run:** a real model against any of the new wording (`widgetsource`, `propose_panel`, `propose_script_source`); Safari; `sudo scripts/check-sandbox-under-unit.sh` (needs root; the runner did not change).
- **Left, in order:**
  1. Owner: review and merge; accept or refuse ADR-0161 and ADR-0162. ADR-0152, 0153 and 0155 to 0158 are still `proposed` too.
  2. After a deploy, with the usual model: "a live gauge of this computer's memory"; change that draft once; "humidity with a list to pick the room". Write what came out in `docs/learnings/`.
  3. A widget over about 20 KB cannot be changed on a 16k window: it is refused in words. Changing part of a widget would need the model to answer with edits, which is not designed.
  4. While a background Newsroom call waits for its turn, *check now* queues behind it (`stacks/newsroom`, `withOwnerWaiting`).

## Added 2026-12-22, evening: drafts that are kept, and the Scripts and Panels pages (branch `claude/builder-management-ui`, one pull request)

- **Built:** the widget check reads no comments; widget drafts (ADR-0163); a script changed from its own code; delete for good; the Scripts and Panels pages as compact rows; one build tracker with a notice in the
  bell; a search and *Build a widget* in *Add card*. As built: SPEC-003 2.146, SPEC-008 2.44. Checks run are in the pull request.
- **Not run:** a real model against `ChangePromptFor` (`backend/internal/core/scriptsource/prompt.go`) or the quoted line of a refused widget; the examples of `/widget` one by one; Safari.
- **Left, in order:**
  1. Owner: review and merge; accept or refuse ADR-0152, 0153, 0155 to 0158, 0161 and 0162. ADR-0163 was accepted on 2026-12-22, on condition that kept widgets can be managed and deleted (they can, on the Panels page).
  2. After a deploy, with the usual model: change a saved script from its row, and one draft widget from the Panels page. Write what came out in `docs/learnings/mcp.md`.

## Traps

- The build is forgotten once saved and after 30 minutes; only the shelf keeps a removed script's code.
- `tool_card` is not in `eventbus.criticalEvents`: a slow subscriber still drops the live event; the kept card is what makes that safe.

## First file to open

`stacks/agents/scripts.go` (`scriptsRestore`, `proposeScript`), then `frontend/src/components/AgentIde/assistant/ScriptDraftCard.vue`.
