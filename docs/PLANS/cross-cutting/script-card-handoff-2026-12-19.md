---
status: partial
date: 2026-12-19
last_reviewed: 2026-12-20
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

- **Fourth pass** (owner, 2026-12-19: build `63a8faf3…` failed with the input's shape as the "script"; a removed script left its panel card on the dashboard). **Uncommitted on `main`, nothing pushed.** Reply parsing is line by line and `ParseReply` rejects a block that opens like JSON; a reply with no script is asked for again once (first try only); `Config.Trace` logs each reply and dry run (ADR-0152 amendment); removing a script removes the panels that read only it (`stacks/agents/scripts.go`), and the Dashboard drops cards of panels that are gone (`DashboardView.vue`). Cause of the `63a8faf3…` failure is **inferred**: the reply was never kept.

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

## Traps

- The build is forgotten once saved and after 30 minutes; only the shelf keeps a removed script's code.
- `tool_card` is not in `eventbus.criticalEvents`: a slow subscriber still drops the live event; the kept card is what makes that safe.

## First file to open

`stacks/agents/scripts.go` (`scriptsRestore`, `proposeScript`), then `frontend/src/components/AgentIde/assistant/ScriptDraftCard.vue`.
