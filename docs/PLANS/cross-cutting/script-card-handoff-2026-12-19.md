---
status: partial
date: 2026-12-19
last_reviewed: 2026-12-19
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

## Checks run

Backend `go build`, `go test ./...`, `check-complexity`; stacks `go test ./...`; frontend `npm test`, `npm run build`;
`scripts/check-agent-harness.sh`. **Not run:** `npm run test:visual`, a real phone run on the deployed build, the page-outage retry.

## Left, in order

1. **Done 2026-12-19 (not yet deployed or tried live): "Show it in a panel" on the added card.** `POST /admin/api/scripts/panel` runs the saved script once and drafts the piece from the shape of what it printed (`stacks/agents/scripts_panel.go`: list of records → table, plain list → list, number, text, record → one piece per plain key); the card hands the draft to the chat as the usual panel draft card, and the owner previews and adds it there (that save stays step-up). Left: try it on vertex with the playcounts script; a dismissed draft of identical content is not offered again (`usePanelDrafts.offer`).
2. **Deploy this branch** (nothing of the third pass is on vertex yet; the live `playcounts` build ran on a6c7d3c2 with only the data fixed) and
   run the "5 largest" request once to see the hint reach the builder. The `movies` read's units look swapped (Runtime on `GB`, Total on `ticks`).
3. **The builder model** is the owner's assistant model (`SelectModels`), so a chat on another model swaps models twice. The owner asked for
   "what the model is set to" and is open to a cloud model (it sees the request and the shape, never values): nothing to change unless they want it said on the card.
4. **The unreachable page** (phone, and ssh, while a run is going). Not reproduced from the box: a 0.2 s ping to the router across both model
   swaps showed no gap. Retry from the phone and note whether ssh and the page drop together and when.

## Traps

- The build is forgotten once saved and after 30 minutes; only the shelf keeps a removed script's code.
- `tool_card` is not in `eventbus.criticalEvents`: a slow subscriber still drops the live event; the kept card is what makes that safe.

## First file to open

`stacks/agents/scripts.go` (`scriptsRestore`, `proposeScript`), then `frontend/src/components/AgentIde/assistant/ScriptDraftCard.vue`.
