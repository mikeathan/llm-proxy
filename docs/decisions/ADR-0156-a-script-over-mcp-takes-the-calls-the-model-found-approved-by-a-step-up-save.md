---
id: ADR-0156
title: A script over MCP takes the calls the model found, approved by a step-up save
status: proposed
date: 2026-12-21
subsystems: [mcp]
supersedes:
superseded_by:
---

# ADR-0156: A script over MCP takes the calls the model found, approved by a step-up save

## Context
ADR-0154 let a script read an MCP tool only through a saved read, so a tool with required arguments needed the owner to save a read first.
The owner's expectation: "I don't need to add reads anymore and it would be discovered automatically" (plan
`docs/PLANS/cross-cutting/mcp-script-builds-and-tool-room.md`, design companion §4.2).

## Decision
The owner confirmed on 2026-12-21: they cannot add a read by hand because it needs the tool's parameter names, so the model finds the arguments.

We will let `propose_script_source` take `calls`: one to four named MCP calls (`name`, `server`, `tool`, `args`, `fields`) on Allow servers.
Each is made once at propose time through the panel gate; a call whose answer lacks a named field, or that the server refuses, is
refused before any build with the server's own words. The script's input is one JSON object joined by call name. The calls are held in
the stack, per build id, and the client never sends them; the ordinary save route refuses a build that has calls. Saving goes through
`POST /admin/api/scripts/with-calls`, which is step-up (ADR-0150: whatever chooses an MCP tool's arguments needs the passphrase again).
Source kind `mcp-calls`. Restoring a removed script with calls is refused on the ordinary route.

## Consequences
- Existing scripts and `propose_mcp_read` are unchanged; an Allow MCP server with no read now offers the script tool.
- A script may join at most four answers; a run calls them again and fails when a server leaves Allow.
- Saving a script with calls costs a passphrase; restore of one needs a fresh propose.

## Alternatives considered
- **Keep saved reads as the only path** — the owner's flow is discovery.
- **Let the client send the calls on save** — the client could then choose arguments without the model's check or the step-up.

## Links
- `docs/PLANS/cross-cutting/mcp-script-builds-and-tool-room-design.md` §4.2; ADR-0150, ADR-0154.
