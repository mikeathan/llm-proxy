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
| **Decisions (why)** | [ADR-0069](../decisions/ADR-0069-mcp-is-a-general-client-in-the-agents-stack-with-dynamic-tools-and-per-server-trust.md) MCP is a general client in the Agents stack (proposed)<br>[ADR-0097](../decisions/ADR-0097-http-sources-and-dashboard-panels-are-read-only-tools-of-the-agents-stack.md) HTTP sources and dashboard panels; the MCP guide (proposed) |
| **Open plans (next)** | [`cross-cutting/sources-and-panels-handoff-2026-12-02.md`](../PLANS/cross-cutting/sources-and-panels-handoff-2026-12-02.md) (partial 2026-12-02: v0.157.0 sources, panels, MCP guide; owner checks on vertex left)<br>[`cross-cutting/sources-and-panels.md`](../PLANS/cross-cutting/sources-and-panels.md)<br>[`cross-cutting/mcp-in-agents-stack-handoff-2026-11-19.md`](../PLANS/cross-cutting/mcp-in-agents-stack-handoff-2026-11-19.md) (partial: start here)<br>[`cross-cutting/mcp-in-agents-stack.md`](../PLANS/cross-cutting/mcp-in-agents-stack.md) (active 2026-11-19: the rewrite into `stacks/agents`) |
| **Learnings (tried before)** | [`learnings/mcp.md`](../learnings/mcp.md) — read before proposing an approach |
| **Evidence (audits, evals)** | _none yet_ |
| **Skills** | — |
| **Guides** | — |
| **Archived plans** | others by topic in [`ARCHIVE/README.md`](../PLANS/ARCHIVE/README.md) |
