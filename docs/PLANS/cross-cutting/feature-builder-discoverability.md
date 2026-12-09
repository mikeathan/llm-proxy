---
status: partial
date: 2026-12-03
last_reviewed: 2026-12-03
related_specs: [SPEC-003, SPEC-008, SPEC-006]
constitution_references: [I.5, V.2, V.3]
related_plans: [panel-actions-and-service-discovery.md, feature-builder-tier-a-design.md, feature-builder-tier-a-handoff-2026-12-02.md]
evidence: Owner request 2026-12-03 after #360 merged and deployed ("all that left out work to be done in a new PR", "b2 yes", "01 use your recommendations", "improve the discoverability of the feature builder ... that panel we have with suggestions can be more interactive and expanding", "without making the service slower"). Read 2026-12-03 - backend/internal/core/capabilities (panel.go, services.go), backend/internal/app/capability_panel.go, frontend CapabilitySheet.vue, CapabilityItems.vue, AssistantHome.vue, useCapabilityPanel.ts, stacks/agents/sources/discover.go, stacks/agents/panel_actions.go, panels/panels.go, panels_routes.go, PanelActions.vue.
---

# Feature Builder: discoverability, typed button values and YAML API descriptions

**Merged (checked 2026-12-09):** PR #361 (`2c9a83b7`). The "built, not merged" status below is history. Item 1 is done; the owner's checks 19 to 22 and G3 are still open.

**Status:** built, not merged: PR #361, branch `feature-builder-discoverability`, off `origin/main` at `dac6de44` (#360). The owner's live checks 1 to 18 in the
[handoff](feature-builder-tier-a-handoff-2026-12-02.md) are left for later, as the owner asked.

## Owner decisions (2026-12-03)

- **B2 accepted.** A panel button may call a tool of an MCP server set to Ask, because the press is step-up (ADR-0099).
- **O1: the agent's recommendation, accepted unread.** A description may be YAML as well as JSON, and the common paths include the two YAML ones.
  The tries stay bounded (8, inside the same 20 s).
- **The leftover builds go in this PR:** YAML descriptions and button values typed at press time.
- **G3:** the agent suggests scripts in the PR reply. None are added: each needs the owner's pick and the same review as the first 15.

## Decisions (agent's choices, flagged)

| # | Question | Choice |
|---|---|---|
| Y1 | How YAML is read | `gopkg.in/yaml.v3`, already a direct dependency of `backend/` and an indirect one of `stacks/agents`. It is promoted to direct in `stacks/agents`, with no new download. JSON is still tried first. The `spec` structs carry `yaml` tags (yaml.v3 does not read `json` tags) |
| Y2 | Bounds for YAML | A YAML description is held to 2 MiB rather than 8, because yaml.v3 builds a whole node tree. A benchmark measures it |
| I1 | Typed values | A button may name up to 2 inputs (`inputs`: name, label, `text` or `number`). The model drafts the inputs but never their values. A text value is one line of at most 200 characters |
| I2 | Checks on typed values | At save and at press, each input must be a property of the tool's input schema, its kind must match the schema's type, and it may not also be a fixed argument. At press every input needs a value, and no other value is taken. The confirm shows the final call with the typed values before the passphrase. The 5 s floor and the 300-character answer stay |
| I3 | Records | The agent record keeps the tool and the panel, never the values (as today) |
| D1 | A Build area on the capability panel | "Build with the assistant": draft an automation (`draft_setup`), a dashboard panel (`propose_panel`) and a source (`propose_source`). Each line is ready only when the chat is shown its tool. Fixed sentences in code. It comes first, so the Feature Builder is the first thing the owner sees |
| D2 | A more interactive sheet | A find box that filters every line across the areas and opens the matching areas. Each line with more to show (more sentences, detail) expands on a press, and the lines start folded so the sheet stays calm. The folded content is not in the page, so Tab never reaches it |
| D3 | Home on a roomy screen | Unchanged layout. The Build area is one more card in the grid, and the 1280x720 fit is checked by the visual spec |
| P1 | Speed | No new background work, polling or model call. The panel is still read only while shown. A sheet opened while the home screen's read is in flight shares that read rather than starting another. The capability panel never enters a prompt (only `/can`'s reply). One prompt does grow: `propose_panel`'s schema went from 1979 to 2311 bytes and its description by about 48, roughly 100 tokens, only in chats where panels are offered. Find reads on a YAML description is the heaviest new path (2 MiB: 319 ms, 58 MB on an M4) and runs only on the owner's press |

## Phase 2: the panel from the catalog and the owner's data (ADR-0101)

Owner request 2026-12-03: "for the network, file, computer, reminders etc.. somehow to show or see what user can do rather than having some
hardcoded static selections". Then, on the mocks: the first was "way too noisy", wanted one that "starts minimal and clean and can be expanded
as needed"; "i dont like pill shapes"; "badly positioned in desktop"; then "ok do it".

| # | Question | Choice |
|---|---|---|
| C1 | Where areas come from | The tool catalog's category, with a per-tool override (`host_check` and `agent_secrets_check` → This computer, `fetch_url` → The web). Every catalog tool is on a line or in `notOnPanel` with a reason, and a test holds it. New areas: Memory, Newsroom, The web, Messages, Terminal |
| C2 | Empty areas | An area whose lines are all off with nowhere to fix them is left out |
| C3 | Data suggestions | `more` becomes `{say, note}`. `say` uses addresses, counts and granted folder paths; `note` (a device name, a time) is shown only. Sources: new devices (`netaudit.NewDeviceIsNews`, the new-device finding's own test, 3 at most), the latest audit's new findings, granted folders (3 at most) |
| C4 | "Worth a look" | Up to 3 items: failed latest runs in the last 7 days (link to Automations), new findings, new devices |
| C5 | Cost | Read on the panel's request only: one `state.json` (≤30 runs), the inventory file, the latest findings view. No model call, no polling. A failed read drops its suggestions |
| C6 | Connector `/can` | Brief mode drops look items and data suggestions |
| C7 | Layout | Roomy home: a centred 720px column, heading, one quiet "N things worth a look · Show" line, one row of plain area names (no outlines, open one underlined), one area open at a time beneath. The message box is unchanged (it serves every chat). Sheet: areas start closed, each with a count. Phone: heading, the quiet line and the one button |

## Slices

1. Docs for B2 and O1 (ADR-0099 amended).
2. YAML descriptions (Y1, Y2): `sources.ParseSpec` with a benchmark.
3. Typed button values (I1 to I3): `panels.Input`, press values, a schema check, the `propose_panel` schema, then PanelActions and the draft card.
4. Build area (D1), back end and the icon.
5. Sheet find box and expanding lines (D2), plus the shared in-flight read (P1).
6. Docs: SPEC-003, SPEC-008, ADR-0099 amendment, learnings, hub rows, VERSION 0.161.0.
7. Phase 2 (C1 to C7, ADR-0101): catalog areas and data facts in `capabilities`, the facts read in `app`, then the home, the sheet and the lines.

## Remaining Work

All seven slices are built on this branch (v0.161.0); phase 2 (slice 7, ADR-0101) follows the owner's approved mock of 2026-12-03. Checks run: `go test ./...` (backend),
`GOWORK=off go test ./...` (stacks/agents, stacks/sdk), the complexity check, `npm test`, `npm run build`, the visual specs
`assistant-capabilities`, `sources-panels` and `agents-tools`, `./scripts/check-agent-harness.sh`. Not run: anything on vertex, a live MCP
server or a real YAML description from a named service. Left, all on the owner:
1. Review I1 to D3 and C1 to C7 above, then merge PR #361.
2. Checks 19 to 22 in the [handoff](feature-builder-tier-a-handoff-2026-12-02.md), with the earlier checks.
3. G3: pick scripts from the suggestions in the PR, if any; each then gets the same review as the first 15.
