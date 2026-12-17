---
id: ADR-0150
title: HTTP sources are ordinary signed-in writes, and a confirmed passphrase holds for 15 minutes
status: proposed
date: 2026-12-17
subsystems: [mcp, admin-ui]
supersedes:
superseded_by:
---

# ADR-0150: HTTP sources are ordinary signed-in writes, and a confirmed passphrase holds for 15 minutes

## Context
Every non-GET route of the Agents stack was step-up (`stacks/agents/agents.go` manifest; Constitution I.5 named "HTTP sources and dashboard
panels (saving, testing or previewing one, listing a source's reads)"), and the window after a confirmation was 5 minutes
(`platform/auth/service.go` `DefaultConfig`). Building a source means many small writes and tests, so the owner was asked for the passphrase
over and over. On 2026-12-17 the owner asked to stop asking "when editing sources or testing a source and stuff like that", to make a single
confirmation last longer, and asked why it was added and whether relaxing it is a risk.

The step-up guards against a stolen or left-open signed-in browser. What such a session could do with each route, without the passphrase:
- **A source.** It cannot redirect a stored key: `keptOrNewSecret` (`stacks/agents/sources_routes.go`) keeps a stored key only when the host,
  the sign-in kind, header, token path, scheme and step targets are unchanged; any change needs the key typed again, server-side. It can add a
  source (or take one off panels-only), which becomes a tool the agents call without asking; its answers are untrusted text that reaches the
  model, and the server sends the source's declared reads (GET, or POST with a fixed JSON body, ADR-0113) to any address the guardrails allow.
- **A panel.** A piece calls a tool, an MCP server's tool included, with arguments fixed when the panel is saved
  (`stacks/agents/panels/panels.go`), and `GET /admin/api/panels/data`, an ordinary read, then runs it. Saving or previewing a panel without the
  passphrase could choose the arguments of an Ask server's tool, which ADR-0099 put behind the owner's confirmation.
- **Undo.** The ledger holds sources and panels (`ledger.go` `kindOf`); undoing can bring a panel back, with its arguments.

## Decision
We will keep step-up on what can call an MCP tool or choose its arguments: MCP server writes and test, saving (POST, PUT) or previewing a
panel, a panel button press, and Undo. Saving, testing, removing or finding the reads of a source, removing a panel, value watches and Keep
become ordinary signed-in writes. The elevation window becomes 15 minutes. Constitution I.5 is amended in the same change (proposed; in force
when the owner merges it).

## Consequences
- Building or editing a source no longer asks for the passphrase. A panel save, an MCP server change or Undo asks at most once per 15 minutes.
- Undo of a source edit still asks (the route cannot tell a source from a panel without an SDK change).
- Residual risk accepted: a hijacked session can add or change sources, which the agents then read without asking. Stored keys stay where
  they were given; the guardrails, Host and Fetch-Metadata/Origin checks still apply.
- A confirmed passphrase is good for 15 minutes instead of 5: a longer window for a confirmed session that is then left open.
- The tests that pinned "every Agents write is step-up" now pin this split (`stacks/agents/agents_test.go` `stepUpWrite`,
  `tools_test.go` `TestPanels_OnlyWhatChoosesAToolCallIsStepUp`, `internal/app/stackhost_agents_test.go`).

## Alternatives considered
- **Panels relaxed too.** Rejected: a saved panel chooses the arguments of an MCP tool that a plain GET then runs (above).
- **Step-up only for a widening change** (new host, new read, a panel that names an MCP tool, an undo of a panel). Rejected for now: a stack
  handler cannot see the step-up state (`stacks/sdk` has no hook), so it needs an SDK contract change or split routes.
- **A longer window alone.** Rejected: the owner asked for no prompt on source edits and tests at all.
- **A configurable window.** Not needed yet; it is one constant.

## Links
- Constitution I.5 ("Destructive actions ask again"); SPEC-008 2.26; ADR-0099 (panel buttons, Ask-server tools in panels); ADR-0110 (undo,
  keep); ADR-0148 (find reads).
