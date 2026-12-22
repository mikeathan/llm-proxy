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

**Superseded 2026-12-21 (see the amendment below):** a run's consent-gated tools are no longer never stubbed, and the job's set is no longer one flat list the window pass may not touch.

## Consequences
- Smaller requests on cloud too; a run with no job is unchanged.
- The job lasts until `/exit`, a new chat or another conversation; it can change between messages.
- The suggestion is a deterministic, English-only UI hint.

## Alternatives considered
- **Mid-run loading** — ADR-0107: cache and round trips.
- **Job tools only** — unreachable tools.
- **Local-only measurement** — not agnostic; its cause is still unexplained.
- **A `/build` command** — means "agent mode" in CLI agents.

## Amendment 2026-12-21: tiers, sized against the room (conv_20261221124521)
A `/script` run on the 16,384-token window sent 23 tools whole (28.5k characters) because the window pass skipped the job's whole set, so the history target
was ~0 and every tool result was cut to 256 characters (`docs/PLANS/cross-cutting/job-run-tool-room-fit.md`). The job's set is now three tiers
(`toolpolicy.Job.TierOf`): **tier 0, never stubbed**: the job's focus tool, `check_setup`, `read_file`, `list_directory`, the MCP server's tools and guide and
the source the message names, and the tool the owner picked from the capabilities menu; **tier 1, whole while the window has room, stubbed largest saving first
when it has not**: the drafting tools the job usually follows with (script: `propose_panel`, `propose_mcp_read`; panel: `propose_script_source`,
`propose_mcp_read`; create: the family), `capabilities`, and every MCP server's tools when none is named; **tier 2, stubs**: everything else, including the
consent-gated tools and a source nobody named. A stub of a consent-gated tool keeps the sentences of its description that say when it may be used and what to
say when it fails (`toolpolicy.ConsentNote`, read from the tool's own description; a description whose rule is not found keeps the tool whole). The
window pass exempts tier 0 only. Owner approval 2026-12-21: stub consent-gated tools with their rule kept (D2).

## Amendment 2026-12-21: a server or source is named with one letter wrong too
`NamedServers` and `NamedSources` accept a word one edit from a name of six letters or more ("nodeherde"). A wrong match only sends a few tools whole; a
missed one took the argument shapes from the server the run was about.

## Amendment 2026-12-22: a `widget` job
`propose_widget` followed the `panel` job, where it was a stub, and a run about live numbers lost the sentences on `readings`. It now has its own job, `widget` (`/widget`, or the menu pick), with `propose_widget`
as the focus tool and `propose_panel` as the tool that usually follows.

## Links
- `docs/PLANS/cross-cutting/mcp-script-builds-and-tool-room-design.md` §4.3; ADR-0107, ADR-0153, ADR-0155.
