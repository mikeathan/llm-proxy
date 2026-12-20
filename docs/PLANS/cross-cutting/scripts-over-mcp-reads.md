---
status: active
date: 2026-12-20
last_reviewed: 2026-12-20
related_specs: [SPEC-008]
constitution_references: [I.5, II.3]
related_plans: [script-card-handoff-2026-12-19.md, panels-rung3-scripted-source.md]
evidence: Read 2026-12-20 - ADR-0154, ADR-0150, stacks/agents/scripts.go, stacks/agents/agents.go (routes 104-112), stacks/agents/mcpclient/result.go, backend/internal/core/capabilities/build.go (scriptSayings, scriptItem), CapabilityItems.vue (fold). Live probe of nodeherder (tools/list, one list_integrations call). Nothing built.
---

# Scripts over saved MCP reads, and the menu lines they give

Owner request 2026-12-20: a script may read an MCP tool; the "Build a script" capability line suggests MCP scripts, generated from what exists, kept short, with a show-more. Decision: [ADR-0154](../../decisions/ADR-0154-a-script-reads-an-mcp-tool-through-the-panel-gate-with-the-call-fixed-when-saved.md) (accepted). ADR-0152 is still proposed: ask the owner to accept it with this work.

## Design in one place
- A **saved MCP read** lives on the MCP server entry (same `reads` shape as an HTTP read), saved through the existing step-up `PUT /admin/api/mcp/servers`; it needs an enabled, Allow server, an existing tool, object arguments, a unique name. No new route (the route-count test stays).
- `savedScript` gets a source kind (zero value HTTP: today's stored scripts load unchanged; test with a stored fixture).
- Script input from an MCP read is **raw**, never `mcpclient.Result`: `isError` fails; else structured content; else exactly one text block that parses as JSON; else refuse; over the HTTP body cap is refused, not cut.
- The build and each refresh call the saved read live, one call in flight per (server, tool, arguments), a per-call timeout, the existing session. No cache until measured.
- Allow to Ask/Deny or disabled: its scripts leave `scriptTools` and the menu.
- **One eligibility check** feeds both `propose_script_source` and the capabilities `Facts.Services[].Reads` (only saved, eligible MCP reads; never raw tools), so a menu line cannot lead to a refusal (the 2026-12-19 bug).
- Annotations are display only (nodeherder marks every tool `destructiveHint: true`).

## Slices (each test-first; `GOWORK=off go test ./...` in `stacks/agents`, `go run ./tools/check-complexity/`, harness)
1. Saved MCP read and its validation. Open: `stacks/agents/mcp.go`, `sources/` read type.
2. Script source kind and the raw input path.
3. `propose_script_source`, `scriptable`, `scriptTools` (trust-downgrade test), the refusal list.
4. Capabilities: `scriptSayings` takes MCP reads beside `ServiceHTTP` with the same `scriptIdeas`; an eligible MCP read gets at least one visible slot.
5. Frontend: "Save as a read" on an MCP tool with fixed arguments and a Test button showing the parsed shape; the line shows the first 3–4 ideas and a "Show N more" inside `CapabilityItems.vue` (check first what the owner sees today). `npm test`, `npm run build` (with `frontend_dist/index.html`), `npm run test:visual`.

## Done
- **Slice 1 (2026-12-20, uncommitted; amended after review):** reads on a server not set to Allow are *inert, not invalid* (an invalid entry gets no connection and would take the server's chat tools down; the Allow check lives in `readableConn` and `mcpReadNamed`, so Allow to Ask is allowed and the scripts drop out). `mcpclient.SavedRead`/`ReadField` and `Server.Reads` (`mcpclient/saved_read.go`; needs Allow, bounded, unique names, object args); `PUT /admin/api/mcp/servers` takes `reads` (omitted keeps the stored ones, `[]` removes them; a tool the ready server lacks is refused; Allow to Ask while reads remain is refused); the list view shows `reads`. Tests: `mcpclient/saved_read_test.go`, `mcp_reads_test.go`. `GOWORK=off go test ./...` in `stacks/agents` and `check-complexity` pass.
- **Slice 2 (2026-12-20, uncommitted):** `mcpclient.RawJSON` and `MaxReadBytes` (`mcpclient/raw.go`: error fails; structured content; else exactly one text block that is a JSON object or list; over 1 MiB refused, not cut), `Pool.CallRead` (`pool.go`: server listed, on, Allow, ready, tool not switched off; one call, the client's per-call timeout), `savedScript.SourceKind` (`"mcp"`; empty is HTTP, so stored scripts load unchanged), `mcpReadInput`/`mcpReadNamed`/`scriptSourceOn` (`scripts.go`): a script over an MCP read runs on the raw answer and `scriptTools` drops it when its server is off, off Allow, or its read is gone. Tests: `mcpclient/raw_test.go`, `scripts_mcp_test.go`. Not done: the in-flight de-duplication per (server, tool, arguments) from the ADR; it belongs with slice 3's build path.
- **Slice 3 (2026-12-20, uncommitted):** `proposeTarget` (`scripts.go`): the saved HTTP source of that name wins an ambiguous name, else an Allow server's saved reads (`mcpScriptServers`, `mcpScriptReads` turn a saved read into an ordinary `sources.Read`); the shape and `Dry` go through the new `sources.ReadingOf` (the code `Fetch` uses), `mcpScriptShape`; `scriptCard`/`scriptView` carry `source_kind`; `checkScriptSave` finds the kind from the settings, never from the request (so the frontend needed no change); restore keeps its kind; `scriptsList` `gone` and `scriptTools` use `scriptSourceOn` (HTTP sources off no longer hide an MCP script); `scriptable`/`scriptableNames` count MCP reads; the refusal names both kinds; `mcpclient.flight` keeps one call in flight per (server, tool, canonical arguments), no cache. Tests: `scripts_mcp_test.go`, `mcpclient/raw_test.go`, `sources/reading_of_test.go`; `-race` on `mcpclient`, `sources`, `agents` passes.

- **Slice 4 (2026-12-20, uncommitted):** `stacksdk.Service.ScriptReads` (additive SDK field), reported by `Stack.Services` (`serverFact`, HTTP reads when panels can read the source), cleaned in `toolregistry.cleanReads`, carried by `serviceFact` into `capabilities.Service.ScriptReads`; `scriptSayings` and `scriptItem`'s fallback name key on `scriptable(sv)` (ready, panel, has ScriptReads), so an MCP server with a saved read gives a line and one without gives none. SPEC `mcp-integration.md` 2.11. Tests: `scripts_mcp_test.go` (Services), `capabilities/build_test.go`, `toolregistry/dynamic_test.go`, `app/capability_panel_test.go`. `go test ./...` in `backend`, `stacks/sdk`, `stacks/agents`, and the complexity check pass.

## Live check (owner, after deploy; not done)
Save a read on nodeherder (tool `list_integrations`, no arguments) under Agents, Tools; ask for a script over it; look at the shape the card shows. Nothing here has run against the real server beyond the 2026-12-20 probe of its answer.

## Remaining Work (order set 2026-12-20 after the advisor's review)
The owner asked to "display available sources in a nice way": the sources a script can be built over, in the capabilities sheet (auto-generated from real reads, short, with a show-more). nodeherder has no saved read on vertex and no screen saves one, so the order is:
1. **Slice 4, backend facts (done 2026-12-20, see Done).** Find how `Facts.Services` is filled (grep `ServiceHTTP`, `ServicePart`, `ReadState` in `backend/internal` and `stacks/sdk`). The stack reports, per service, a scriptable flag and its eligible reads (`mcpScriptReads` for MCP, the current rule for HTTP); `scriptSayings` and `scriptItem`'s fallback name key on that flag, not on `Kind == ServiceHTTP`, so the menu cannot offer what `propose_script_source` refuses. This adds a field to the SDK contract (a public interface: say so in the report). Gathering facts calls no MCP tool and runs no `Dry` for MCP reads. Tests: an Allow server with a read gets a visible line; the same on Ask or with no reads gets none; the fallback name may be an MCP server.
2. **Slice 5a, "Save as a read"** on the MCP server card: pick a tool, fixed JSON arguments, a Test button showing `RawJSON`'s result or its refusal phrase. Without it nothing can be checked live.
3. **Slice 5b, the display.** Load `.agents/rules/frontend-vue-engineer.md` and the `assistant-ui-patterns` skill; screenshot the capabilities sheet now (desktop and phone, local dev with a fixture). In "Build a script", a compact row of source names with an HTTP/MCP tag, 3-4 suggestions, "Show N more" inside the existing fold in `CapabilityItems.vue` (no new component); a tap only fills the message box. Keep the empty-state Fix link. Show the kind in `SavedScripts.vue` ("nodeherder · integrations (MCP)").
Gate: `npm test`, `npm run build` (with `frontend_dist/index.html`), `npm run test:visual` (the handoff records `activity.visual` mobile and `assistant-canvas-touch` failing before this work: compare, do not chase), then the Go checks in `stacks/agents` and `backend` again.
Open for the owner: ADR-0152 is still proposed and ADR-0154 depends on it; slices 1-3, the ADRs and the docs are one large uncommitted diff on `main` (branch or commit it before the frontend slice).
