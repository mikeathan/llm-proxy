---
status: partial
date: 2026-12-02
last_reviewed: 2026-12-03
related_specs: [SPEC-008, SPEC-003, SPEC-006]
constitution_references: [I.5, V.2, V.3]
related_plans: [sources-and-panels.md]
evidence: Vertex checks 2026-12-02 on v0.157.0 (#357). A, the guide is read first, passed. B, a panel was drafted, but its power piece read `time_scope: last_hour` and got `values: []` because the socket reports only on change (last reading 17:01, 116 W; `last_24_hours` answers). Changing it added a second panel instead of replacing the first. C, Jellyfin 12.4.0 at 192.168.50.10:8096 with the source address at the server root returned the web page, which Test called "It answered". The owner then typed endpoint paths into "Values to pick out"; with the address set to /Items/Counts, the source answers.
---

# Services and panel fixes: one sign-in for many reads, drafts that replace, panels you can set

**Status:** partial: merged (#358, `a1e44421`) and deployed; the owner checks are left. Owner, 2026-12-02: "go on, continue with all the work planned", and they asked for refresh settings on each card.
Branch `sources-services-and-panel-fixes` from origin/main 35fbef2a.

## Decisions

| # | Decision | Answer |
|---|---|---|
| S1 | May a panel use an MCP server set to Ask? | **No** (settled; built that way in v0.157.0). The owner sets a read-only server to Allow. A per-tool "panels may use" switch only if a mixed server ever needs it |
| S2 | What a source is | A **service**: one base address, one sign-in, and up to 16 named **reads**. Each read is a path, optionally with a query, under the base, plus the values to pick out. Its tool is `source__<name>`, with argument `read` (one of the saved names). The model picks a read; it never types a path |
| S3 | Existing v0.157.0 sources | **No conversion code** (the no-legacy rule). A source with no reads fails Validate and is not offered; the owner edits it and adds its reads. The sealed key is kept while the host and the sign-in are unchanged |
| S4 | A drafted service (`propose_source`) | It carries no key. The card shows the full host. The owner opens the form already filled in, types the key there, and must press Test before Save, which asks for the passphrase. A tampered guide could steer the model to propose an attacker's host, so the host is shown in full and the key is never part of a draft |
| S5 | Changing a panel's refresh | A PUT of the panel, so it asks for the passphrase like every panel save (I.5). Choices: only when opened, 1 min, 5 min, 15 min, 1 h. "Only when opened" is `every: 0` |

## Slices, riskiest first (one PR)

1. **Service shape.** `sources.Source` keeps URL as the base, then `Reads []Read{Name, Path, About, Fields}`. The core mirror
   `models.HTTPSourceSetting` changes in the same step, and the round-trip test (`backend/internal/app/agents_settings_roundtrip_test.go`) covers it.
   Checks:
   - The base has no query.
   - A read path starts with `/` and does not start with `//`. It holds no secret query name and no fragment.
   - The URL is the base and the path joined as strings, then parsed again; its host must equal the base host.
   - Read names are unique, using the same pattern as source names.
   - The reader's cache and locks are keyed by source and read.
   - `callSource` reads `read` from the arguments and checks it on the server.
   Verify: `cd stacks/agents && GOWORK=off go test ./...`, and `cd backend && go test ./internal/app/ -run AgentsSettings`.
2. **Honest answers.**
   - An HTML answer (by its Content-Type, or a body that starts with `<!doctype html` or `<html`) is marked as a web page. Test then reports a problem, and the tool answers with an error telling the model to stop and ask the owner to fix the read.
   - When every picked value is missing, Test shows a warning, not a success.
   - A value path that starts with `/` is refused with "this looks like an address; put it in the read's path".
   - Test returns the decoded answer, bounded, so the form can show a tree to pick from.
3. **Panel dry run.** `propose_panel` resolves the draft once before the card. If a piece finds nothing at its path, its problem goes back to the model as a tool error, with a bounded excerpt of the answer marked as untrusted. An empty list is fine.
4. **Replace.** `propose_panel` gains `replaces` (a saved id). The draft keeps that id, and the card's data carries `replaces`. The description lists the saved panels (id and title, bounded). On the card, Add becomes Replace, which is a step-up PUT. `usePanelDrafts` keys a card by its content revision, so a redraft after Add shows a new card.
5. **Piece time.** A piece may name `time`, a path to the reading's time in the answer. The card then shows "as of 17:01".
6. **Panel card settings.** The card footer reads "Updated hh:mm · every N · Refresh · Settings". Settings holds the refresh choice (S5) and Delete panel. Delete removes the definition and the card from every board, because `reconcile` keeps orphan `panel-*` cards on purpose. Refresh asks the data route for a fresh read (`fresh=1`), bounded to once per 30 s on the server. With `every: 0` the card reads once when shown, and again on Refresh.
7. **Source form.** The form edits a service:
   - base address and sign-in
   - a list of reads, each with a name, path, Test, and values picked by clicking a JSON tree of the answer
8. **Drafted service.** The `propose_source` tool makes a `source_draft` card with the name, the host in full and the reads. Its "Set it up" button opens Agents · Tools with the form filled in. Nothing is saved by the tool.
9. **Docs.** ADR-0098 (services, S2 to S4). ADR-0097 records S1 as settled. Also SPEC-008, SPEC-003, learnings/mcp.md (the vertex findings) and the hub. Version v0.158.0. Delete the v0.157.0 handoff.

## Remaining Work

Slices 1-9 are built and merged (#358, v0.158.0, `a1e44421`), and the owner reports them deployed. Items 2 to 5 below are the owner's; they are also items 6 to 9 of [the Feature Builder handoff](feature-builder-tier-a-handoff-2026-12-02.md), which is the list to work from.

1. ~~Review, commit and merge, then deploy to vertex.~~ Done 2026-12-02.
2. **Jellyfin.** Edit the `jellyfin` source:
   - set the address to the base `http://192.168.50.10:8096`;
   - add the reads `counts` → `/Items/Counts`, `playing` → `/Sessions` and `info` → `/System/Info`;
   - test each read and pick its values from the tree.
   The sealed key is kept, because the host is unchanged. Each test should show values, and a root-address read should say "a web page, not data".
3. **TV panel.** Ask the chat to change it. Expect one draft that says "Replaces your panel" and uses `last_24_hours` with `time`. Press Replace; the card keeps its place and shows "as of".
4. **Card settings.** On the dashboard, set the TV panel to "When I open it" and check that it reads only on Refresh. Delete a test panel from its card.
5. **Draft a source.** Ask the chat to "set up a source for my Jellyfin". Expect the card to show the host in full. "Set it up" should open the form filled in, with no key.
