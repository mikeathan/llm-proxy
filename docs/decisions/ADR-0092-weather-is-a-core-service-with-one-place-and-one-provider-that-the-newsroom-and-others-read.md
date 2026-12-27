---
id: ADR-0092
title: Weather is a core service with one place and one provider, read through a port by the Newsroom and anything else
status: accepted
date: 2026-11-28
subsystems: [autonomy, admin-ui, platform]
supersedes:
superseded_by:
---

# ADR-0092: Weather is a core service with one place and one provider, read through a port by the Newsroom and anything else

## Context
`backend/internal/core/weather` (built 2026-11-27, not wired) turns a forecast service's answer into plain values. The owner asked whether weather is
only for the Newsroom brief, or something the whole app may use, and where it should live and be configured. Evidence read on 2026-11-28: the package
knows nothing of the brief (`weather.go`); the app has no "home place" setting (the only zone is the assistant's `Timezone`, `models/assistant.go:13`,
and the city-table coordinates in `models/host_traffic.go:117` say where a *city* is, never where the owner is); search providers are the nearest
precedent for a keyless-first provider list with a setting (`components/settings/SearchSettings.vue`); stacks reach the core only through read-only
ports (`stacks/sdk`: `Home`, `Day`).

## Decision
The owner asked for it on 2026-11-28: "do the weather work under connectors add support for whats available and see if we can do same as nodeherder. user can provide tokens etc.." This ADR is accepted on that request and built on branch `storage-redesign-quiet-ui`.

1. **It is a platform service, not a Newsroom feature.** One core service owns the provider, the place and a small cache keyed by the place rounded to
   0.1 degree, with a time limit. Every reader asks that service: the Newsroom (it saves the slots it shows into each edition, so an old edition never
   shows today's weather), a dashboard card, a read-only assistant tool, and later automation conditions. No reader fetches on its own.
2. **Stacks read it through a port** (`stacks/sdk`, read-only, like `Home` and `Day`). A stack never holds a network address of its own for it.
3. **One place, one provider, set in one section of Settings** (a Connectors section, next to Search, with a "Not set up" state). The owner types a
   town or postcode and picks a result; the saved place is the app's, not the Newsroom's. Nothing else asks for "where am I" again.
4. **Network.** The forecast call sends only coordinates rounded to 0.1 degree. The town search is different: it sends what the owner typed to the
   provider's geocoder, and the screen says so. Both go through the guarded client (CONSTITUTION I.2); the hosts are new outbound destinations and are
   listed here when the ADR is accepted. A failure shows "Weather unavailable" with the time of the last good forecast; it never falls back to a web search.
5. **Services: the three Nodeherder ships.** Open-Meteo (no key), WeatherAPI.com (a key, sent only in the address) and the Met Office DataHub (a key in the
   `apikey` header; UK only; separate hourly and daily calls). Their field names, units and condition-code tables are taken from Nodeherder's definitions and
   checked against the services' own code lists, not written from memory. **Not added:** MET Norway and the US National Weather Service, because their terms
   require contact details in the User-Agent of every request and this app sends none about the owner; a keyed service Nodeherder has no definition for (OpenWeather,
   Pirate Weather, Tomorrow.io) waits for a verified definition.
6. **The owner supplies the key** (Settings → Connectors → Weather), stored encrypted as the tool secret `weather:<service>`, shown only as a mask, never returned.
   A key is kept out of every log line and error (the address is logged without it), and a request that carries one does not follow a redirect.
7. **Outbound hosts** (all HTTPS, through `NetworkTools` and so under the network guardrails and the blocked-domain list; there is no allow-list of hosts to
   amend, the guard is by address class and blocked domains): `api.open-meteo.com` (forecast), `geocoding-api.open-meteo.com` (place search), `api.weatherapi.com`,
   `data.hub.api.metoffice.gov.uk`. The first two are keyless; the others receive the key.
8. **Built:** the service, the three providers, the settings and routes, the Settings → Connectors → Weather screen with a Test button, and the read-only
   `Weather` port in the stack SDK. **Not built (next):** the Newsroom's edition layout and Telegram weather line (the ADR-0083 amendment: one line when there is weather,
   none when there is not), a dashboard card, and an assistant tool.

## Consequences
Easier: one cache and one setting however many places read the weather; the Newsroom brief, a card and the assistant agree. Harder: a config field, a
port and an egress entry to maintain; the brief now depends on a service that can be down (handled: the block is left out). Must stay true: the
service returns "unknown", never a measured zero, for a value the provider did not give.

## Amendment 2026-11-29: the brief's weather is on by default
The owner merged the opt-in flag, ran a new brief and saw no weather: nothing said why. The block is now on unless the edition turns it off (`no_weather`, so an edition stored before has no value and reads as on), and it is made only while weather is set up. Not set up makes no block (the owner has not asked for weather anywhere, so the brief is silent); set up but unreadable makes a gentle note with links to Settings → Weather and the brief settings. A missing key for a keyed service counts as not set up (the owner has not finished setting it up); a refused key is unreadable.

## Alternatives considered
- **A Newsroom setting that holds the place and fetches inside the stack** — a second "where am I", and every future reader would copy it.
- **Weather through web search** — a model reading search text is wrong more often and spends tokens; a forecast call returns numbers and costs none.
- **A keyed provider first** — a key to set up before anything works; Open-Meteo is keyless, a keyed one can join the same provider table.

## Links
- Service: `backend/internal/core/weather`; routes `GET /admin/api/weather/search`, `POST /admin/api/weather/test`; port `stacks/sdk` `Weather`, `backend/internal/core/stackport/weather.go`
- Nodeherder's definitions this was checked against: `~/dev/nodeherder/backend/configs/integrations/weather/`
- [`docs/PLANS/autonomy/read-today-and-weather-handoff-2026-11-27.md`](../PLANS/autonomy/read-today-and-weather-handoff-2026-11-27.md), [`day-log-and-edition-art.md`](../PLANS/autonomy/day-log-and-edition-art.md)
- quiet-ui handoff (harvested 2026-12-09; open items in [`docs/PLANS/README.md`](../PLANS/README.md#follow-ups-left-by-archived-plans))

## Amendment 2026-12-07: the art knows the dark
Each hour carries `night`, taken from the service's own day/night word (never computed from sunrise and sunset, which the Met Office answer does not carry and the owner uses), so the moon appears only when a service said so. Port contract: one optional `night` field on `WeatherHour` (SPEC-013 1.44).

## Amendment 2026-12-27: the screens take the dark from the sun times
This replaces "never computed from sunrise and sunset" in the amendment above, for the drawing only. The Met Office says night only in its codes for clear and partly cloudy hours, so a shower or cloud after dark was drawn as day. The days now carry sunrise and sunset for every service (worked out for the place where the service gives none, `sun.go`), so the screens call an hour dark when its middle falls outside them, and use the service's `night` word only where no day is near (`darkAt` in `frontend/src/utils/weather/outlook.ts`). Done in the screens so that briefs already written are drawn right too. The port and the `night` field are unchanged.

