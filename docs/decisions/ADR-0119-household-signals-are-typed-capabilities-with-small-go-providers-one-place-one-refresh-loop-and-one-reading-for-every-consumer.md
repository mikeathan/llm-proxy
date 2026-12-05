---
id: ADR-0119
title: Household signals are typed capabilities with small Go providers, one place, one refresh loop and one reading for every consumer
status: proposed
date: 2026-12-05
subsystems: [platform]
supersedes:       # none: this amends ADR-0092 decision 1 and, in a later ADR, the weather tool and port of ADR-0116 and ADR-0118
superseded_by:
---

# ADR-0119: Household signals are typed capabilities with small Go providers, one place, one refresh loop and one reading for every consumer

Proposed: in force when the owner accepts it. Amends, and does not supersede, [ADR-0092](ADR-0092-weather-is-a-core-service-with-one-place-and-one-provider-that-the-newsroom-and-others-read.md) from weather to every household signal.

## Context
Owner direction 2026-12-05: try nodeherder exposing these over MCP first (plan D1); this ADR records the design to adopt if that falls short, and stays proposed until then.

The owner wants bin collection, weather warnings, fuel prices and similar signals as connectors, without a new bespoke connector each time. nodeherder already ships five such signals through a declarative engine of 11,378 non-test lines; llm-proxy's weather (ADR-0092) is 1,076 non-test lines for three providers. Read 2026-12-05: most capabilities have one or two admissible providers, and the hard cases (Atom discovery, 80-page fuel pulls, an async address lookup) each needed engine features in nodeherder. Plan: [household-signals-layer.md](../PLANS/cross-cutting/household-signals-layer.md).

## Amends
- **ADR-0092 decision 1 and `core/weather/service.go` ("reads on demand, never runs a loop of its own"):** a coordinator refreshes on a schedule and reads return the snapshot. ADR-0092's place, providers, key, port and host decisions stand. On acceptance a one-line pointer is added to ADR-0092 as its own amendments were.
- **Not changed here:** the built-in `weather` tool and the `Weather` port (ADR-0116, ADR-0118). Whether `home_signals` replaces them is owner decision D4 and a later ADR.
- **Needs the owner (AGENTS.md ask-first):** a scheduled, readerless outbound loop, and sending a postcode and address to a third party. CONSTITUTION.md I.1 to I.3 govern how a call is made, not whether a schedule may make it, and has no personal-data clause. Plan decision D7.

## Decision
1. **A signal is a capability**: a Go contract (typed reading, unknown is nil never zero, freshness, attribution) in `core/signals`. A provider is one Go file and one table row. Weather becomes the first capability, as a refactor.
2. **Reads never contact a provider.** One coordinator, started once in bootstrap, refreshes the capabilities that are set up on a per-capability cadence, persists a bounded snapshot, and emits a changed event. Cards, the assistant tool, the stack port and the brief read the snapshot.
3. **One place** for the app (the weather place generalised) at 0.1 degree. A bin address is stored only as the provider's token and disclosed separately.
4. **One assistant tool**, `home_signals`, with an enum of what is set up; no tool per signal.
5. **One Settings list** under Connectors (Home data), one dashboard card family, one read-only stack port.
6. **Reaching the owner uses the existing Reminders and notify path**, quiet by default; a provisional answer never triggers a message.
7. **Not a YAML engine.** Revisit when three capabilities each have three or more providers.
8. **Admission checklist** (plan section 3) decides whether a new signal is a capability, an HTTP source (ADR-0098) or an MCP server (ADR-0069).

## Consequences
Easier: a provider is about 200 lines and a row; every consumer sees one reading; weather, bins and warnings share one cache, place and list. Harder: weather is refactored (its read-through cache is replaced by the coordinator); a persisted snapshot per capability to maintain. Must stay true: no read fetches; unknown stays unknown; each outbound host is listed here when this is accepted.

## Alternatives considered
- **Port nodeherder's YAML engine** — 11k lines for one or two providers per capability.
- **Read nodeherder at runtime** — its MCP exposes one device tool today and the service token on its integration routes is unverified; a second product becomes a dependency of the brief. Owner decision D1.
- **One HTTP source per signal** — works for opaque data, but gives no shared contract, card, freshness or reminder hook, and cannot do an address lookup or paged pull.
- **One assistant tool per signal** — every tool schema is paid for in every chat.

## Links
- Plan [household-signals-layer.md](../PLANS/cross-cutting/household-signals-layer.md) · nodeherder specs 034 and 035 · ADR-0092, ADR-0098, ADR-0069, ADR-0113.
