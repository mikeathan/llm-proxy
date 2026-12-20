---
id: ADR-0154
title: A script reads an MCP tool through the same gate a panel uses, with the call fixed when it is saved
status: accepted
date: 2026-12-20
subsystems: [automation, guardrails, platform]
supersedes:
superseded_by:
---

# ADR-0154: A script reads an MCP tool through the same gate a panel uses, with the call fixed when it is saved

Accepted 2026-12-20 by the owner ("I accept what the advisor found"), as amended by the same-day review below. Nothing is built. **Depends on ADR-0152, itself still proposed: accept it first or together.** Open item 5 of
[`script-card-handoff-2026-12-19.md`](../PLANS/cross-cutting/script-card-handoff-2026-12-19.md); builds on ADR-0152.

## Context
A script is HTTP-only on purpose (ADR-0152): `propose_script_source` refuses an MCP server's name and the capability menu offers script examples for
HTTP sources only. An HTTP read has a fixed path and a known answer shape, so a dry run on every build and refresh is safe. An MCP tool call takes
arguments, its answer has no declared shape, and it may have side effects.

Checked 2026-12-20 (repository, not assumption):
- **The gate already exists.** A panel piece names an MCP tool with arguments fixed at save, and the tool must be on a server set to **Allow**
  ("a panel never asks before a call", `proposePanelSchema` in `stacks/agents/panels_routes.go`; ADR-0099). Saving a panel is step-up, and ADR-0150
  keeps it so because a panel "chooses the arguments of an MCP tool that a plain GET then runs": saving is the owner's approval of those exact calls.
  A script over the same call adds only a build-time dry run and a transform; it adds no new way to call a tool.
- **Answer normalisation exists.** `mcpclient.Result` (`stacks/agents/mcpclient/result.go`) joins the text blocks and falls back to
  `StructuredContent` as JSON, cuts at `stacksdk.MaxDynamicResult` and strips control characters.
- **Annotations are not read by our client**: no `readOnlyHint`, `destructiveHint` or `outputSchema` is read anywhere in `backend` or `stacks`. A server's
  "read-only" claim is prose in a description (nodeherder's `list_integrations`), which a server can write for any tool.
- HTTP readings are cached (`sources.Reader`, `cacheKey`, `stacks/agents/sources/sources.go`), keyed by anything that shapes the request.

## Decision
We will let a script read an MCP tool through the **panel gate, unchanged**, and add no second trust concept.
1. **Eligible call:** one tool on an **Allow** server with arguments fixed when the owner saves it, saved as an MCP read on the MCP server entry in the
   same `reads` shape as an HTTP read (name, about, fields, unit), through the existing `PUT /admin/api/mcp/servers`, which is step-up
   (`stacks/agents/agents.go`, ADR-0150: it chooses a tool's arguments). No new route. A saved script then records its source's kind (zero value HTTP,
   so today's saved scripts load unchanged). A server set to
   Ask or Deny gives no eligible call. The model never supplies an argument at build or run time.
2. **One reading interface.** The builder, the dry run and the runner take a reading from a single interface with two implementations, HTTP read and
   MCP read, so redaction of values for the builder's shape, `Reading.Dry`, `ServicePart.Fields`, units and the refusal list in
   `propose_script_source` apply unchanged.
3. **Answer to JSON, raw (never `mcpclient.Result`, which joins blocks, cuts and strips: a cut JSON parses wrong).** An `isError` result fails the run; else the
   structured content; else exactly one text block that parses as JSON; else the save is refused with the reason. An answer over the HTTP reader's body
   cap is refused, not cut. Tool annotations are **display only**: they neither grant nor refuse. Live check 2026-12-20: nodeherder (protocol
   2025-11-25) sends the protocol defaults (`readOnlyHint` false, `destructiveHint` true) on every tool, `list_integrations` included, and no
   `outputSchema` or `structuredContent`; its answer is one text block holding JSON. A rule refusing `destructiveHint: true` would refuse the whole server.
4. **The build calls the saved read live**, as an HTTP build does (`scriptShape`): an owner-saved, fixed-argument call on an Allow server is the same
   approved call a panel refresh makes. No kept sample. The builder sees the shape with values replaced, as for HTTP reads; it never chooses a call.
5. **Run:** the dry run and each refresh call the saved read once, with a per-call timeout and the existing session; one call in flight per (server, tool,
   arguments), so a refresh cannot stampede. No new cache (AGENTS.md: no unmeasured caching; the slow part is the 4–6 minute build); add a TTL only after a
   measurement. If the server is no longer enabled and on Allow, its scripts leave `scriptTools` and the capabilities menu, as a disabled HTTP source's do.
6. `propose_script_source` accepts an MCP server's name only when it holds at least one such read, and lists them in its refusal.

## Consequences
- A nodeherder query can feed a script without a new rule: the owner's existing Allow and step-up decisions are the approval.
- An Allow server's tool whose description lies about side effects is already a risk for panels; this adds no new exposure, but one more repeat
  caller, so the shared call matters.
- Harder: one more reader implementation behind an interface; a tool whose answer changes shape needs its sample kept again.
- Must stay true: no script run calls a tool the owner has not saved; no argument comes from the model at run time; an annotation neither grants nor refuses.

## Alternatives considered
- **A new owner "read mark" per tool** (this ADR's first draft) — a second trust model beside Allow and panel step-up, with no extra safety.
- **Trust the server's read-only claim** — a description is untrusted text.
- **Let the builder call the tool to learn the shape** — a model-chosen call during a build that no review sees.
- **Keep scripts HTTP-only** — safe and already built; leaves MCP-only data (nodeherder) to direct panel pieces, which cannot transform it.

## Links
- ADR-0152, ADR-0150, ADR-0099; handoff item 5; `stacks/agents/scripts.go` (`proposeScript`), `stacks/agents/panels_routes.go`,
  `stacks/agents/mcpclient/result.go`.
