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
| **Code** | `stacks/agents/mcpclient/` (guide: `guide.go`), `stacks/agents/sources/`, `stacks/agents/panels/`, `stacks/agents/pick/`, `stacks/agents/tools.go`, `stacks/agents/panel_actions.go`, `stacks/agents/services.go`, `stacks/agents/sources/discover.go`, `backend/internal/core/toolregistry/dynamic.go`, `backend/internal/core/capabilities/services.go` |
| **Architecture** | [map](../architecture/map.md) · [contracts](../architecture/contracts.md) · [checklists](../architecture/checklists.md) · [pitfalls](../architecture/pitfalls.md) — search pitfalls for: MCP |
| **Decisions (why)** | [ADR-0107](../decisions/ADR-0107-the-capabilities-tool-answers-by-area-and-tool-schemas-stay-eager.md) The capabilities tool answers by area, and tool schemas stay eager (proposed)<br>[ADR-0108](../decisions/ADR-0108-a-source-field-can-divide-and-a-failing-panel-offers-fix-in-its-settings.md) A source field can divide, and a failing panel card offers Fix in its settings (proposed)<br>[ADR-0106](../decisions/ADR-0106-a-fix-the-assistant-can-see-is-drafted-at-once-as-a-card-for-the-owner.md) A fix the assistant can see is drafted at once as a card for the owner to review (proposed)<br>[ADR-0105](../decisions/ADR-0105-one-check-tool-shows-the-assistant-what-the-owner-has-saved-and-how-it-stands.md) One check tool shows the assistant what the owner has saved and how it stands (proposed)<br>[ADR-0104](../decisions/ADR-0104-the-terminal-does-not-name-the-owners-saved-services.md) The terminal does not name the owner's saved services (proposed)<br>[ADR-0102](../decisions/ADR-0102-a-stack-tool-fits-its-answer-to-what-the-chat-keeps.md) A stack tool fits its answer to what the chat keeps (proposed)<br>[ADR-0069](../decisions/ADR-0069-mcp-is-a-general-client-in-the-agents-stack-with-dynamic-tools-and-per-server-trust.md) MCP is a general client in the Agents stack (proposed)<br>[ADR-0097](../decisions/ADR-0097-http-sources-and-dashboard-panels-are-read-only-tools-of-the-agents-stack.md) HTTP sources and dashboard panels; the MCP guide (proposed)<br>[ADR-0098](../decisions/ADR-0098-an-http-source-is-a-service-with-named-reads.md) An HTTP source is a service with named reads (proposed)<br>[ADR-0099](../decisions/ADR-0099-panel-buttons-act-only-on-a-step-up-press-and-services-are-listed-on-the-capability-panel.md) Panel buttons on a step-up press, reads from an API description, services on the capability panel (accepted 2026-12-03; amended v0.161.0)<br>[ADR-0100](../decisions/ADR-0100-next-steps-follow-the-owners-services-and-a-source-draft-adds-reads.md) Next steps after the owner's services, source drafts add reads, panel card widths (proposed) |
| **Open plans (next)** | [`cross-cutting/check-setup-handoff-2026-12-03.md`](../PLANS/cross-cutting/check-setup-handoff-2026-12-03.md) (partial 2026-12-03: v0.163.0; merge, the owner's two edits, vertex checks)<br>[`cross-cutting/feature-builder-discoverability.md`](../PLANS/cross-cutting/feature-builder-discoverability.md) (typed button values, YAML descriptions, the Build area and find box) · [`cross-cutting/panel-actions-and-service-discovery.md`](../PLANS/cross-cutting/panel-actions-and-service-discovery.md) (partial 2026-12-03: built in #359, v0.159.0; owner checks in the handoff)<br>[`cross-cutting/services-and-panel-fixes.md`](../PLANS/cross-cutting/services-and-panel-fixes.md) (partial 2026-12-03: v0.158.0 merged #358; owner vertex checks in the [Feature Builder handoff](../PLANS/cross-cutting/feature-builder-tier-a-handoff-2026-12-02.md))<br>[`cross-cutting/sources-and-panels.md`](../PLANS/cross-cutting/sources-and-panels.md)<br>[`cross-cutting/mcp-in-agents-stack-handoff-2026-11-19.md`](../PLANS/cross-cutting/mcp-in-agents-stack-handoff-2026-11-19.md) (partial: start here)<br>[`cross-cutting/mcp-in-agents-stack.md`](../PLANS/cross-cutting/mcp-in-agents-stack.md) (active 2026-11-19: the rewrite into `stacks/agents`) |
| **Learnings (tried before)** | [`learnings/mcp.md`](../learnings/mcp.md) — read before proposing an approach |
| **Evidence (audits, evals)** | _none yet_ |
| **Skills** | — |
| **Guides** | — |
| **Archived plans** | others by topic in [`ARCHIVE/README.md`](../PLANS/ARCHIVE/README.md) |
