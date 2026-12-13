---
status: proposed
date: 2026-12-05
last_reviewed: 2026-12-05
related_specs: [SPEC-003, SPEC-006, SPEC-008]
constitution_references: [I.1, I.2, I.3, II.2, II.14, III.6, IV.1, IV.6, V.1, V.2]
related_plans: [sources-and-panels.md, household-signals-layer-handoff-2026-12-05.md, ../ARCHIVE/autonomy/event-driven-triggers.md]
evidence: Read 2026-12-05 - nodeherder specs/034, specs/035 (spec, provider-research, adr-002), backend/internal/integrations (11,378 non-test lines), backend/configs/integrations/*/*.yaml; llm-proxy core/weather (registry.go, service.go, 1,076 non-test lines), stackport/weather.go, stackport/fetch.go (1 MiB body cap), models/config.go WeatherConfig, constants/settings.ts, ADR-0035/0069/0092/0098. Live: whenisbins.com home, terms and privacy pages (2026-12-05). Also read: CONSTITUTION.md sections I to V, docs/learnings/mcp.md and platform.md (weather, nodeherder), the archived connector-system plan (outbound notification connectors, unrelated), event-driven-triggers.md (proposed, nothing built). Not verified: Fuel Finder query shape, Met Office Warnings subscription terms, any keyless UK warnings feed, nodeherder service-token access to /api/integrations/*.
---

# Household signals: bins, warnings, fuel and what comes after, without adding "one more connector" each time

**Status:** proposed. Design only; no code. The owner decides D1 to D7 below first. Decision record: [ADR-0119](../../decisions/ADR-0119-household-signals-are-typed-capabilities-with-small-go-providers-one-place-one-refresh-loop-and-one-reading-for-every-consumer.md).

## 1. What is already there (evidence, so nothing is built twice)

- **nodeherder already ships these five signals** (`~/dev/nodeherder`, spec 034/035): `waste_schedule/v1`, `weather_forecast/v1`, `weather_alerts/v1`, `fuel_prices/v1`, `air_quality/v1`. It does it with a declarative YAML provider engine (`nodeherder.integration/v1`): 11,378 non-test lines (definitions compiler, request runner, OAuth, Atom discovery, pagination, search-select setup flows, a refresh scheduler). Its design is good; its size is the cost of generality.
- **llm-proxy already did one signal the other way.** ADR-0092 made weather a core service: one place (`models.WeatherConfig`), one provider table (`core/weather/registry.go`, a `Spec` row plus one constructor file of 167 to 238 lines each), a 30-minute read-through cache, one read-only stack port, Settings → Connectors → Weather. Total 1,076 non-test lines for three providers, the geocoder and the service. It copied nodeherder's field maps and code tables rather than its engine.
- **Two other mechanisms already cover the long tail:** HTTP sources with named reads (ADR-0098) and the general MCP client (ADR-0069). nodeherder's own MCP is live on the LAN but offers one tool (`query_device`) and one resource, so nothing of this reaches llm-proxy through it today.
- **Nothing here is rejected or planned** in llm-proxy: a search of docs/PLANS, docs/decisions and docs/learnings for bins, waste, fuel, warnings and air quality found only incidental words. Read and relevant: the archived `connector-system.md` is the *outbound notification* connector plan (Telegram and others), a different thing; `learnings/mcp.md` (2026-12-05) records that a panel refused the built-in `weather` tool, that a small window drops `weather` (`toolpolicy/small_window.go`), that an always-available read must not gate a tool that costs bytes on every request, and that a scheduled run reaches only MCP servers set to Allow; `event-driven-triggers.md` is the proposed (unbuilt) home for "a signal changed" starts.
- **Zero-code path that exists today:** WhenIsBins serves its own MCP server (`whenisbins.com/mcp`), so ADR-0069's client can add it now and the assistant can answer "when are my bins?" in chat with no new code. The layer is justified only by what a chat answer cannot do: a card, a reminder and a quiet warning. If the owner wants only chat answers, stop at that path (D1).

## 2. The design in one paragraph

Add one layer, `backend/internal/core/signals`, that owns *typed household signals*. A **capability** is a small Go contract (what a reading looks like, how fresh it is, what its attribution is). A **provider** is one Go file that turns one service's answer into that contract, registered by one table row (the shape ADR-0092 already uses). Everything that is not a reading the app must understand stays where it is: opaque owner data is an HTTP source, interactive tools are MCP. The layer has **one place, one guarded fetch, one background refresh loop with persisted snapshots, one Settings list, one read-only port, one assistant tool and one dashboard card family**. Weather moves onto it as the first capability (a refactor, not a parallel copy). Adding a provider is one file and one row. Adding a capability is five fixed things, and a test fails if one is missing.

## 3. Which mechanism owns what (the rule that stops sprawl)

| Need | Owner | Why |
|---|---|---|
| A value the app must understand, rank, notify on or show on a card for every household (weather, bin dates, warnings, fuel, air quality) | **signals capability** | typed contract, freshness, one card, one tool |
| One owner's own service, any shape (Jellyfin, Pi-hole, a printer) | **HTTP source** (ADR-0098) | opaque, owner-named reads |
| Interactive or parameterised tools (a search term, an action) | **MCP** (ADR-0069) | the model chooses inputs under Ask or Allow |
| Reach the owner (bins tonight, a red warning) | **existing Reminders / notify port** | no new notifier |

**Admission checklist for a new signal** (all five, else it is a source): (1) several households need the same meaning; (2) at least one admissible provider (key rules and terms read, not remembered); (3) it has a consumer today (a card, the brief or a reminder); (4) bounded size (under the 1 MiB cap the core weather reader applies, or filtered by the provider); (5) its data and the place or address it sends are disclosed on screen.

## 4. YAML engine or Go adapters (decided with numbers)

| | nodeherder engine | llm-proxy Go adapters |
|---|---|---|
| Code | 11,378 non-test lines, written once | about 170 to 240 lines per provider, plus about 400 for the shared layer |
| Admissible providers per capability (below) | 1 or 2 | 1 or 2 |
| Cost to add the 6th provider | one YAML | one Go file |
| Fit to a hard case | Atom discovery and pagination each needed a new engine feature (nodeherder ADR-002) | a normal function |
| Review and test surface | a grammar plus compiler to keep safe | plain Go and fixtures |

With one or two admissible providers per capability the engine costs more than it saves. **Recommendation (D3): Go adapters, nodeherder's YAML read as a reference for field maps and code tables, as ADR-0092 did.** Revisit when at least three capabilities have three or more providers each.

## 5. Providers, with the admission rules applied

| Signal | Provider | Verdict | Owner must supply | Notes and traps |
|---|---|---|---|---|
| Weather | Open-Meteo, WeatherAPI, Met Office | built (ADR-0092) | optional keys | moves onto the layer, behaviour unchanged |
| Air quality and pollen | Open-Meteo air-quality | **admit**, keyless | nothing | separate host `air-quality-api.open-meteo.com`; non-commercial, attribution; pollen is Europe only and in season, so unknown not zero |
| Bin days | **WhenIsBins** (Public Digital; API plus MCP; covers over 340 councils) | **admit** | postcode and address (personal data); a free token by email, **required**: the terms say software that makes regular or repeated requests must use the API with a token, and a scheduled refresh is regular use | terms: look an address up **once**, then read the saved schedule; keep the council link and the provisional label; a provisional nearby-property answer must **not** drive reminders; a postcode with an address is personal data. Lookup is async (submit, poll), so setup is the one multi-step flow. Store the returned property token, never the address |
| Warnings UK | Met Office NSWWS | **admit, gated** | a DataHub **Warnings** subscription and key (a different product from the Site Specific weather key) | no stable URL: fetch the Atom feed, follow one same-origin `rel="related"` link, then the GeoJSON (nodeherder ADR-002). Bounded to one hop, https only, no redirects. National snapshot, so filter by the saved place. Research a keyless UK warnings feed first (R1) |
| Warnings US | NWS | **reject** | n/a | needs a contact User-Agent on every request; this app sends none about the owner (the same rule that rejected MET Norway in ADR-0092) |
| Fuel UK | Fuel Finder (government) | **admit, gated, last** | OAuth client credentials via GOV.UK One Login | query shape only partly documented (R2); nodeherder's YAML host (`www.`) and its research note (`developer.`) differ. **Perf trap:** the whole UK is 40 pages x 500 rows for prices plus 40 for stations at a 2.1 s delay, at least 168 s per refresh, and a page may exceed the 1 MiB answer cap the core reader applies (`core/weather/openmeteo.go` `maxResponseBytes`); the token exchange and the bins lookup are POSTs, which `NetworkTools.OpenWith` does not do: reuse the guarded POST path of ADR-0115 sources rather than add a third client |

Other candidates worth a research pass, **not** claims: flood warnings, bank holidays (they move bin days), grid carbon intensity, pollen already above. Each must pass section 3 before any code.

## 6. Architecture

```
Settings > Connectors > Home data   (one list: Weather, Bin days, Warnings, Fuel, Air quality)
        |  setup writes: HomePlace (shared), per-capability choice, sealed keys
        v
core/signals
  Capability  = contract + Normalize + Params + cadence (default, min)
  Provider    = one Go file + one table row   (Fetch(ctx, Params) -> Reading)
  Store       = one small JSON snapshot per capability + params hash (persisted, atomic)
  Coordinator = ONE loop started in bootstrap; refreshes due capabilities, jitter, backoff,
                singleflight, one guarded client; emits a Changed event
  Read(cap)   = returns the snapshot only. Never contacts a provider.
        |
        +--> dashboard card per capability (empty state links to its Settings row)
        +--> ONE assistant tool  home_signals{capability}  (enum of what is set up, capped output)
        +--> stack port  Signals  (generalises Weather; read-only, fixed sentences)
        +--> brief line, panel read (ADR-0118 generalised)
        +--> eventbus Changed -> Reminders / automation event triggers (no new notifier)
```

- **One place.** `WeatherConfig.Place` becomes the app's `HomePlace` (ADR-0092 already says it is the app's). Coordinates stay rounded to 0.1 degree. The bin address is separate and is stored only as the provider's property token, with its own disclosure.
- **Reads never fetch (nodeherder's rule, adopted).** Today's weather read-through cache does a fetch on a cold or expired read; the coordinator replaces that, so a card, a tool call and a brief are all O(1) file or memory reads and start-up serves the saved snapshot. The Test button is the one on-demand fetch.
- **Cadence is data per capability** with a default and a minimum: weather 30 min, warnings 15 min, air quality 1 h, fuel 6 h (stations list 24 h), bins 24 h (the address lookup is not repeated; only the saved schedule is refreshed). Only set-up capabilities are scheduled.
- **Fuel is filtered at the source side of the layer.** The provider pages in the background, keeps only stations within the owner's radius and the cheapest per fuel, and persists that small snapshot. The tool returns at most five rows.
- **One tool, not one per signal.** The small-window work (`agent-loop/small-window-tools-handoff-2026-11-26.md`) pays for every tool schema in every chat; one `home_signals` tool with an enum of the capabilities that are actually set up costs one schema, and is absent when nothing is set up (the 2026-12-05 learning: do not gate a per-request cost on an always-available read). It must be in the small-window core set, or a small model loses weather as it did on 2026-12-05.
- **Notifications are events, quiet by default.** The coordinator emits "bins tomorrow", "new warning at or above amber". Reminders turns an event into a message only for rules the owner turned on; a provisional bin answer never triggers one.
- **Centralised.** The coordinator and the registry are created once in bootstrap (AGENTS.md centralisation rule); no provider starts its own goroutine.

## 7. UX

- **One list under Connectors, "Home data"**, one row per capability: state word (Not set up, Ready, Needs a key, Problem, Showing saved data from 09:10) with the fix as a button, never a bare error. Simple shows only the state and Set up; Advanced adds provider, cadence, last refresh and Test.
- **Each setup is the shortest honest path:** weather and air quality ask only for the place; bins: postcode, pick the address, wait for the lookup, done (says plainly where the postcode goes); warnings: the place, plus the key only when a keyed provider is chosen; fuel: radius and fuel type, plus credentials.
- **Cards that stay quiet.** Warnings shows "No warnings" in one calm line and only grows when there is one. Bins shows the next collection per bin with colour. Fuel shows the three cheapest nearby with age. Every card shows its age and source link; stale data says so (ADR-0113's last-good rule).
- **No hidden knowledge:** an unset capability's card says what it needs and links to the row; the owner never has to know a tool name. Phone first: the list is a single column, the setup is a sheet.

## 8. Phases (each independently shippable; acceptance in brackets)

1. **Layer and weather move.** `core/signals` contract, store, coordinator, HomePlace, weather re-hosted. [Existing weather card, tool, brief and panel read unchanged; no read contacts a provider; coverage and complexity gates pass; ADR-0118 port still works.]
2. **Home data list** in Settings and the generic card shell. [A not-set-up capability shows its fix; phone visual spec.]
3. **Bins** (WhenIsBins), the one multi-step setup, reminders hook. [Lookup runs once; the saved schedule is refreshed; a provisional answer never fires a reminder.]
4. **Warnings UK.** [Quiet by default; discovery bounded and tested for zero, two, foreign-origin and oversize.]
5. **Air quality.** Cheap; can swap places with 4. 
6. **Fuel**, after R2 is answered. [Refresh stays in the background, persisted snapshot under 100 KB, tool returns five rows.]

## Decisions for the owner

- **D1 Where does it live? Owner direction 2026-12-05: explore nodeherder-over-MCP first, build here only if it falls short.** Step 1: nodeherder exposes its integration readings as a small MCP tool (a change in the nodeherder repo, to be agreed before editing it); llm-proxy reads it through the existing MCP client and panels, with no new code here. Step 2, only if cards, reminders or households without nodeherder need more: this layer, with weather moved onto it. Weather is untouched until step 2. Every signal is opt-in either way: nothing is fetched, shown or offered until it is set up. The options in full: (a) port into llm-proxy, as ADR-0092 did for weather and ADR-0069 did for MCP (recommended: no runtime dependency on a second product, one place, one set of cards); (b) read nodeherder's resources at runtime, which needs nodeherder to expose them (its MCP offers only `query_device` today, and whether the llm-proxy service token is accepted on `/api/integrations/*` is unverified), and brings its cadence and place with it; (c) both, nodeherder as one more provider behind a capability. Say which.
- **D2 Order.** Recommended: layer plus weather, list, bins, warnings, air quality, fuel last.
- **D3 Go adapters, not the YAML engine.** Recommended; section 4.
- **D4 One `home_signals` tool**, not one per signal. Recommended. **Also decide:** does it replace the built-in `weather` tool and the `Weather` port (ADR-0116, ADR-0118, accepted 2026-12-05), or sit beside them? Recommended: keep `weather` and the port as they are until phase 1 has proved the layer, then fold them in a follow-up ADR.
- **D5 Keys and accounts you would have to get:** WhenIsBins token (email; required for a scheduled refresh), Met Office DataHub Warnings subscription, Fuel Finder credentials (GOV.UK One Login). Say which you will really use; unused ones are not built.
- **D7 Two things the Constitution does not already authorize, so they are yours to approve (AGENTS.md: ask first).** (a) An always-on loop that calls third-party hosts on a schedule with no reader waiting; today weather fetches only when something reads it (ADR-0092 decision 1, `service.go`). I.1 to I.3 guard *how* a call is made, not *whether* a schedule may make it. (b) Sending a postcode and an address to a third party (bins) and the owner's rounded place to others. CONSTITUTION.md has no personal-data clause I could find. Recommended: accept ADR-0119 with a short Constitution note listing the hosts and the one on-screen disclosure per signal.
- **D6 Notifications:** which events may ever message you (bins the evening before; warnings at amber or red). Quiet by default.

## Remaining Work

- Owner answers D1 to D7; then accept or amend ADR-0119.
- Research R1 (keyless UK warnings feed), R2 (Fuel Finder query shape and the real host), R3 (does nodeherder accept the service token on its integration routes), R4 (WhenIsBins API guide at `/v1/guide`, allowances and error codes).
- Phase 1 onward after D1.
