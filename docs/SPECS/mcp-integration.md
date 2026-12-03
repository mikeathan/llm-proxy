---
id: SPEC-008
title: MCP Integration
version: "2.4"
status: stable
last_updated: 2026-12-03
constitution_references: []
related_specs: [SPEC-001, SPEC-006]
supersedes:
---

# SPEC: MCP Integration

## Changelog

- **2.4 (2026-12-03, v0.160.0)** — ADR-0100: a source's tool says the sign-in is sent and that a missing read is drafted, never fetched another way (II.10); `propose_source` for a saved source at the same host adds its reads and keeps the sign-in (II.10); `propose_panel` and `propose_source` are named in the SDK; the core reads the stack's services for next steps (II.14).
- **2.3 (2026-12-03, v0.159.0)** — ADR-0099: panel buttons that run one MCP tool on a step-up press (II.11); `panel_tools` lets panels read chosen tools of an Ask server (II.6, II.11); `POST /admin/api/sources/discover` lists reads from a service's OpenAPI description (II.10); the stack reports its services to the capability panel (II.14).
- **2.2 (2026-12-02, v0.158.0)** — ADR-0098: an HTTP source is a service with named reads, and its tool takes `read` (II.10). `propose_source` drafts one for the owner to set up. `propose_panel` runs a draft once and can replace a saved panel. A piece may name its reading's time. A panel may refresh only when shown (II.11).
- **2.1 (2026-12-02, v0.157.0)** — ADR-0097: the client reads a server's text resources as its guide (II.9); HTTP sources (II.10) and dashboard panels (II.11) join MCP in the Agents stack's tools; lock down refuses the stack's dial (II.12); a stack tool can ask the chat for a card (II.13).
- **2.0 (2026-11-19)** — Rewritten for ADR-0069: MCP is a general client in the Agents stack (Tools layer). v1.1 described `resource_mirror.go`, SSE only, `registry.json` servers and `NodeHerder`; none of those exist now.

## I. Intent

Agents may use the tools of MCP servers the owner lists, over the MCP specification's Streamable HTTP transport, with nothing contacted until a server is added and switched on.

## II. Functional Requirements

1. **Transport.** Streamable HTTP; a server that answers the first POST with 400, 404 or 405 is tried once as the old HTTP+SSE transport. Not supported: stdio, OAuth sign-in, resource subscriptions and non-text resources, prompts, sampling, elicitation, roots (client declares no capability for them).
2. **Sign-in.** None, a bearer token, or one named header. The value is sealed by the vault, never returned, logged or put in a prompt; a stored value is never sent to a different address (the edit is refused until it is typed again).
3. **Network.** Every connection goes through the guard (`httpclient` port): no environment proxy, same-host redirects only, optional per-server CA file.
4. **Tools.** Listed with pagination, cached, refreshed on `tools/list_changed` and every five minutes; named `mcp__<server>__<tool>` (at most 64 characters). The core cuts descriptions (1,024 bytes) and schemas (16 KiB), allows 128 tools, and orders arguments required-first. Listing never waits on a server and is empty while the module is off.
5. **Calls.** 60 s deadline; a session the server ended is started again and the call retried once; results are text (images and audio as a sentence with their size), cut at 256 KiB; a tool error is the tool's own words.
6. **Trust.** Each server is Ask (default: every call is an approvable refusal, exact call, this workspace; unattended runs cannot use it) or Allow. A name no server offers any more but that looks like one asks. Lock down refuses every such tool. An Ask server may name `panel_tools` (at most its tool bound, each a valid tool name): those tools may feed a panel without asking, while a chat still asks (ADR-0099).
7. **Module.** Agents stack, Tools layer, module `mcp_servers` (off flag `mcp_off`, step-up). Routes: `GET/POST/PUT/DELETE /admin/api/mcp/servers`, `POST /admin/api/mcp/test`; writes need the passphrase.
8. **Status.** Per server: connecting, ready, stopped (a problem id with fixed words), off.
9. **Guide.** When a server declares resources, its text resources (no type, `text/*`, or a type naming JSON, YAML or Markdown; at most 8 and 32 KB in all, 4 list pages) are read at connect and on `resources/list_changed`, and offered as `mcp_guide__<server>` (no arguments, never asks, headed as the server's own text and not the owner's instructions). Each of the server's tools says to read it first. A failed re-read keeps the guide already held. Disabling the tool `guide` on the server drops it.
10. **HTTP sources** (ADR-0098).
    - *Module.* `http_sources` (off flag `sources_off`, step-up; settings `http_sources`).
    - *Entry, a service.* A name (`^[a-z][a-z0-9-]{0,23}$`) and an about line. A base http(s) address with no user info, query or fragment. A sign-in as in II.2, sealed under the vault purpose `sources` and kept on an edit or a test only for the same host, kind and header.
    - *Reads.* 1-16 reads, each with a name (same pattern, unique), a path that starts with one `/` (query allowed; no `//` start, whitespace, `#` or secret-like query name such as `key`, `token` or `apikey`), an about line, and up to 16 value paths (`a.b`, `[n]`, `[*]`; a value path that starts with `/` is refused). A read's address is the base and the path joined as text, then parsed again; its scheme and host must equal the base's.
    - *Tool.* `source__<name>` with one argument `read` (an enum of the saved names, checked again on the server; with one read it may be empty). It never asks. One guarded GET, 15 s, 1 MiB, one shared read per source and read for 30 s. Its description names the base address (scheme and host) and says, before the list of reads, that the owner's sign-in is sent with every read, and that when no read answers the model names the missing read and offers `propose_source`, never reaching the address another way such as `fetch_url` (ADR-0100).
    - *Errors.* Fixed phrases that never contain the address. An HTML answer, by Content-Type or a body starting `<!doctype html` or `<html`, is the error "a web page, not data".
    - *Tool `propose_source`.* It checks a drafted entry, drops any sign-in value, reads nothing and returns a `source_draft` card with the host in full and whether it changes a saved source. A draft that names a saved source at the same scheme and host adds its reads to the saved ones (a read of the same name is replaced in its place) and keeps the saved words, switch and sign-in kind and header; the sealed key is never in a draft. A draft for another scheme or host is taken as it is, with no sign-in, and its answer says the saved reads and sign-in are not kept. Reads that would take a saved source past 16 are refused with what to do (ADR-0100).
    - *Routes.* `GET/POST/PUT/DELETE /admin/api/sources`, and `POST /admin/api/sources/test` with `read` naming the read (the first when empty). The test answer has `warning` when every value is missing and `answer` (the decoded JSON, at most 64 KB) to pick values from. Writes and test need the passphrase.
    - *Reads from an API description* (ADR-0099). `POST /admin/api/sources/discover` (step-up) takes the form's body and an optional `spec_path`. Otherwise it tries `/openapi.json`, `/swagger.json`, `/api-docs/openapi.json`, `/api/openapi.json`, `/v3/api-docs`, `/swagger/v1/swagger.json` in order. One guarded GET a try, 8 MiB, 20 s; a 401 or 403 stops. JSON only (OpenAPI 3 or Swagger 2). The route answers `found`: the title, the version, and up to 300 GET operations with no `{}` path part and no required query value (each joined to `servers[0]` on the same host or `basePath`, and checked by the read rule), plus `need_values` and `more` counts. Nothing is saved, and no model sees it.
11. **Panels.**
    - *Module.* `panels` (layer `panels`, off flag `panels_off`, step-up; settings `panels`). At most 24 panels.
    - *Panel.* An id (≤34; the card id is `panel-<id>`), a title, and a refresh of 30 s to a day (default 60 s). `manual` means it is read when shown and on `fresh=1`.
    - *Pieces.* 1-8 pieces of kind number, status, text, list, table or chart. Each piece reads one offered tool that never asks: an HTTP source, or a tool of an MCP server set to Allow. Never a guide. An Ask tool is refused with the way to allow it, unless it is in that server's `panel_tools` (ADR-0099: tools of an Ask server that panels may read; a chat still asks). Each piece has fixed arguments, paths, and an optional `time` path shown as the reading's `at`.
    - *Views.* Plain strings and numbers. Calls are shared per tool and arguments within a panel. A view is reused for its refresh time; a `fresh=1` read is never sooner than 30 s.
    - *Tool `propose_panel`.* It checks a panel and runs it once (`panels.Check`). A piece that shows nothing goes back to the model with a 600-character excerpt of its answer, labelled as the tool's own text; an empty list is not a failure. `replaces` (a saved id) keeps that id, and the card data carries `replaces` and `replaces_title`. The description lists the saved panels within the 1024-byte bound. It returns a `panel_draft` card without saving.
    - *Routes.* `GET/POST/PUT/DELETE /admin/api/panels`, `GET /admin/api/panels/data?id=[&fresh=1]`, and `POST /admin/api/panels/preview`. Writes and preview need the passphrase; data is an ordinary read.
    - *Buttons* (ADR-0099). A panel may carry `actions`, at most 4: a label (≤30 characters), a tool of an MCP server offered now (an Ask server's tool too), and fixed arguments. `POST /admin/api/panels/action` with `{id, action}` is step-up. It answers 404 for no such button, 409 when the tool is not offered now, 429 when that button was pressed less than 5 s ago, and 503 when panels are off. It records `panel_action` in the agent watch (unless activity is off), runs the call once with a 30 s timeout, and answers `{ok, text}` with at most 300 characters. The panel's kept view is dropped. `propose_panel` may draft buttons; the card lists each one's exact call.
12. **Lock down.** The Agents stack's dial is refused while lock down is on, so no MCP connection, source read, panel refresh or preview reaches anything.
13. **Cards.** `ToolResult.Card {kind, data}` (SDK) reaches the core as `models.ToolCardResult`; the agent sends it as a `tool_card` event to an attended web chat only, and the model reads only the text with a note that the owner has the card.
14. **Services on the capability panel** (ADR-0099). The stack implements `stacksdk.ServiceSource`. For each MCP server and HTTP source it reports the kind, name, status (ready, failing, off), the problem, Ask, whether it has a guide, whether a panel can read it, its tool name and its parts (tools or reads). The core keeps at most 48 services and 24 parts each, drops a part with a bad tool name, and makes text one line. It shows them as the capability panel's area "Your services" with suggestions built from the owner's names. The core also reads them for next steps (ADR-0100): the ready services, as saved names, offered tools, a source's read names and whether a panel can read it (`AppServices.StepServices`).

## III. Where

`stacks/agents/mcpclient/` (guide: `guide.go`), `stacks/agents/mcp.go`, `stacks/agents/tools.go`, `stacks/agents/sources/`, `stacks/agents/panels/`, `stacks/agents/pick/`, `stacks/agents/sources_routes.go`, `stacks/agents/panels_routes.go`, `backend/internal/core/toolregistry/dynamic.go`, `backend/internal/core/assistant/guardrails/` (`ErrAsksFirst`). Decisions: ADR-0069, ADR-0097, ADR-0098. Settings: the `agents` document (`mcp_servers`, `mcp_off`, `http_sources`, `sources_off`, `panels`, `panels_off`).
