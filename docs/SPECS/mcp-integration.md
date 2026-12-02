---
id: SPEC-008
title: MCP Integration
version: "2.2"
status: stable
last_updated: 2026-12-02
constitution_references: []
related_specs: [SPEC-001, SPEC-006]
supersedes:
---

# SPEC: MCP Integration

## Changelog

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
6. **Trust.** Each server is Ask (default: every call is an approvable refusal, exact call, this workspace; unattended runs cannot use it) or Allow. A name no server offers any more but that looks like one asks. Lock down refuses every such tool.
7. **Module.** Agents stack, Tools layer, module `mcp_servers` (off flag `mcp_off`, step-up). Routes: `GET/POST/PUT/DELETE /admin/api/mcp/servers`, `POST /admin/api/mcp/test`; writes need the passphrase.
8. **Status.** Per server: connecting, ready, stopped (a problem id with fixed words), off.
9. **Guide.** When a server declares resources, its text resources (no type, `text/*`, or a type naming JSON, YAML or Markdown; at most 8 and 32 KB in all, 4 list pages) are read at connect and on `resources/list_changed`, and offered as `mcp_guide__<server>` (no arguments, never asks, headed as the server's own text and not the owner's instructions). Each of the server's tools says to read it first. A failed re-read keeps the guide already held. Disabling the tool `guide` on the server drops it.
10. **HTTP sources** (ADR-0098).
    - *Module.* `http_sources` (off flag `sources_off`, step-up; settings `http_sources`).
    - *Entry, a service.* A name (`^[a-z][a-z0-9-]{0,23}$`) and an about line. A base http(s) address with no user info, query or fragment. A sign-in as in II.2, sealed under the vault purpose `sources` and kept on an edit or a test only for the same host, kind and header.
    - *Reads.* 1-16 reads, each with a name (same pattern, unique), a path that starts with one `/` (query allowed; no `//` start, whitespace, `#` or secret-like query name such as `key`, `token` or `apikey`), an about line, and up to 16 value paths (`a.b`, `[n]`, `[*]`; a value path that starts with `/` is refused). A read's address is the base and the path joined as text, then parsed again; its scheme and host must equal the base's.
    - *Tool.* `source__<name>` with one argument `read` (an enum of the saved names, checked again on the server; with one read it may be empty). It never asks. One guarded GET, 15 s, 1 MiB, one shared read per source and read for 30 s.
    - *Errors.* Fixed phrases that never contain the address. An HTML answer, by Content-Type or a body starting `<!doctype html` or `<html`, is the error "a web page, not data".
    - *Tool `propose_source`.* It checks a drafted entry, drops any sign-in value, reads nothing and returns a `source_draft` card with the host in full and whether it changes a saved source.
    - *Routes.* `GET/POST/PUT/DELETE /admin/api/sources`, and `POST /admin/api/sources/test` with `read` naming the read (the first when empty). The test answer has `warning` when every value is missing and `answer` (the decoded JSON, at most 64 KB) to pick values from. Writes and test need the passphrase.
11. **Panels.**
    - *Module.* `panels` (layer `panels`, off flag `panels_off`, step-up; settings `panels`). At most 24 panels.
    - *Panel.* An id (≤34; the card id is `panel-<id>`), a title, and a refresh of 30 s to a day (default 60 s). `manual` means it is read when shown and on `fresh=1`.
    - *Pieces.* 1-8 pieces of kind number, status, text, list, table or chart. Each piece reads one offered tool that never asks: an HTTP source, or a tool of an MCP server set to Allow. Never a guide. An Ask tool is refused with the way to allow it (ADR-0097; recommended, owner confirmation pending). Each piece has fixed arguments, paths, and an optional `time` path shown as the reading's `at`.
    - *Views.* Plain strings and numbers. Calls are shared per tool and arguments within a panel. A view is reused for its refresh time; a `fresh=1` read is never sooner than 30 s.
    - *Tool `propose_panel`.* It checks a panel and runs it once (`panels.Check`). A piece that shows nothing goes back to the model with a 600-character excerpt of its answer, labelled as the tool's own text; an empty list is not a failure. `replaces` (a saved id) keeps that id, and the card data carries `replaces` and `replaces_title`. The description lists the saved panels within the 1024-byte bound. It returns a `panel_draft` card without saving.
    - *Routes.* `GET/POST/PUT/DELETE /admin/api/panels`, `GET /admin/api/panels/data?id=[&fresh=1]`, and `POST /admin/api/panels/preview`. Writes and preview need the passphrase; data is an ordinary read.
12. **Lock down.** The Agents stack's dial is refused while lock down is on, so no MCP connection, source read, panel refresh or preview reaches anything.
13. **Cards.** `ToolResult.Card {kind, data}` (SDK) reaches the core as `models.ToolCardResult`; the agent sends it as a `tool_card` event to an attended web chat only, and the model reads only the text with a note that the owner has the card.

## III. Where

`stacks/agents/mcpclient/` (guide: `guide.go`), `stacks/agents/mcp.go`, `stacks/agents/tools.go`, `stacks/agents/sources/`, `stacks/agents/panels/`, `stacks/agents/pick/`, `stacks/agents/sources_routes.go`, `stacks/agents/panels_routes.go`, `backend/internal/core/toolregistry/dynamic.go`, `backend/internal/core/assistant/guardrails/` (`ErrAsksFirst`). Decisions: ADR-0069, ADR-0097, ADR-0098. Settings: the `agents` document (`mcp_servers`, `mcp_off`, `http_sources`, `sources_off`, `panels`, `panels_off`).
