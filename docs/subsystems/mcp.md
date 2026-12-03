---
subsystem: mcp
specs: [SPEC-008]
---

# MCP integration

Model Context Protocol servers as tool sources.

Start here, then open only what the task needs.

| | |
|---|---|
| **Contract (current behavior)** | [SPEC-008](../SPECS/mcp-integration.md) |
| **Code** | `stacks/agents/mcpclient/` (guide: `guide.go`), `stacks/agents/sources/`, `stacks/agents/panels/`, `stacks/agents/pick/`, `stacks/agents/tools.go`, `backend/internal/core/toolregistry/dynamic.go` |
| **Architecture** | [map](../architecture/map.md) · [contracts](../architecture/contracts.md) · [checklists](../architecture/checklists.md) · [pitfalls](../architecture/pitfalls.md) — search pitfalls for: MCP |
| **Decisions (why)** | [ADR-0069](../decisions/ADR-0069-mcp-is-a-general-client-in-the-agents-stack-with-dynamic-tools-and-per-server-trust.md) MCP is a general client in the Agents stack (proposed)<br>[ADR-0097](../decisions/ADR-0097-http-sources-and-dashboard-panels-are-read-only-tools-of-the-agents-stack.md) HTTP sources and dashboard panels; the MCP guide (proposed)<br>[ADR-0098](../decisions/ADR-0098-an-http-source-is-a-service-with-named-reads.md) An HTTP source is a service with named reads (proposed) |
| **Open plans (next)** | [`cross-cutting/panel-actions-and-service-discovery.md`](../PLANS/cross-cutting/panel-actions-and-service-discovery.md) (active 2026-12-03: panel buttons, OpenAPI reads, panel_tools, services on the capability panel)<br>[`cross-cutting/services-and-panel-fixes.md`](../PLANS/cross-cutting/services-and-panel-fixes.md) (partial 2026-12-03: v0.158.0 merged #358; owner vertex checks in the [Feature Builder handoff](../PLANS/cross-cutting/feature-builder-tier-a-handoff-2026-12-02.md))<br>[`cross-cutting/sources-and-panels.md`](../PLANS/cross-cutting/sources-and-panels.md)<br>[`cross-cutting/mcp-in-agents-stack-handoff-2026-11-19.md`](../PLANS/cross-cutting/mcp-in-agents-stack-handoff-2026-11-19.md) (partial: start here)<br>[`cross-cutting/mcp-in-agents-stack.md`](../PLANS/cross-cutting/mcp-in-agents-stack.md) (active 2026-11-19: the rewrite into `stacks/agents`) |
| **Learnings (tried before)** | [`learnings/mcp.md`](../learnings/mcp.md) — read before proposing an approach |
| **Evidence (audits, evals)** | _none yet_ |
| **Skills** | — |
| **Guides** | — |
| **Archived plans** | others by topic in [`ARCHIVE/README.md`](../PLANS/ARCHIVE/README.md) |
