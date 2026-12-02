---
subsystem: mcp
last_updated: 2026-12-02
---

# Learnings — MCP integration (SPEC-008)

What was tried and what happened. Read before proposing an approach in this area; add a line when a run,
eval, audit or merged phase teaches something (newest last within each section). Format and rules:
[`README.md`](README.md).

## Dead ends — do not retry without new evidence

_None recorded yet._

## Root causes and fixes that held

- 2026-12-02 — Nodeherder's MCP server (`http://192.168.50.241/api/mcp`) offers one query tool whose arguments are device and metric names
  listed only in a text resource (`nodeherder://system-prompt`, about 6 KB). The model could not guess them. Fix: the client reads text
  resources as a guide tool (`mcp_guide__<server>`, `stacks/agents/mcpclient/guide.go`), checked live: the guide named "TV power socket".
  Look for resources before assuming a server's tools are self-describing. (ADR-0097)
- 2026-12-02 — MCP, source and panel tools are "general" tools, so `toolpolicy.KeptOnSmallWindow` drops them for a local model on a window
  under 16k tokens: a small-window chat cannot use them. Known limit, not changed (`backend/internal/core/assistant/toolpolicy/small_window.go`).
