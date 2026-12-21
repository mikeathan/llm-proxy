---
id: ADR-0157
title: The job of a run decides which tool schemas travel whole, for every provider
status: proposed
date: 2026-12-21
subsystems: [agent-loop, mcp]
supersedes:
superseded_by:
---

# ADR-0157: The job of a run decides which tool schemas travel whole, for every provider

## Context
ADR-0155 fits schemas to a measured local window, but the stubs did not engage in production and the approach is local-only. The owner
required a solution that is "not a hack" and agnostic to local or cloud providers. ADR-0107 objected to mid-run tool loading
(cache, round trips).

## Decision
We will give a run an optional **job** (`script`, `panel`, `create`), fixed for the whole run. The job's tools travel whole (`read_file` and `list_directory`, the
build family, `source__` tools, and the MCP server the message names; the rest of the everyday core is a stub for a job run, 2026-12-21); every other tool is sent as a stub (names, types, enums, required
list) that stays callable and is validated against the full schema. This applies to local and cloud alike, assistant channel and native
tools only. The job comes from a slash command (`/script`, `/panel`, `/create`, ended by `/exit`) or a capabilities-menu pick of a drafting
tool; there is no router call. For a typed message the UI only suggests the slash. The window measurement of ADR-0155 runs afterwards over
what is still whole.

**Never stubbed, on any run:** the consent-gated tools (`notify_user`, `schedule_followup`, `propose_goal`, `schedule_reminder`), whose description
carries the rule that the owner asked or agreed; a stub keeps one sentence. The window pass also leaves the job's own tools whole.

## Consequences
- Smaller requests on cloud too; a run with no job is unchanged.
- The job lasts until `/exit`, a new chat or another conversation; it can change between messages.
- The suggestion is a deterministic, English-only UI hint.

## Alternatives considered
- **Mid-run loading** — ADR-0107: cache and round trips.
- **Job tools only** — unreachable tools.
- **Local-only measurement** — not agnostic; its cause is still unexplained.
- **A `/build` command** — means "agent mode" in CLI agents.

## Links
- `docs/PLANS/cross-cutting/mcp-script-builds-and-tool-room-design.md` §4.3; ADR-0107, ADR-0153, ADR-0155.
