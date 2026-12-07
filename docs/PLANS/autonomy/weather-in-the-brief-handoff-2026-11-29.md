---
status: partial
last_updated: 2026-11-29
specs: [SPEC-013, SPEC-003]
---

# Handoff: weather in the brief, what is built and what comes next

**Branch:** `newsroom-weather-block` (from `origin/main` fe858c68, which holds the weather core service, #325). The PR carries the built part below. Merge it first; every item
under "Left" builds on it. Governing decision: [ADR-0092](../../decisions/ADR-0092-weather-is-a-core-service-with-one-place-and-one-provider-that-the-newsroom-and-others-read.md).

## Built (the PR)
- **The Newsroom takes the Weather port:** `stacks/newsroom/newsroom.go` requires `PortWeather`; `app/stacks.go` gives the host `stackport.Weather{Source: s.weather}`.
  `wireWeather` now runs **before** `wireNetaudit` in `app/bootstrap.go` (the Newsroom host is built inside `wireNetaudit` and would have got a nil service).
- **Edition flag and issue block:** `Edition.NoWeather` (on by default; `brief/types.go`) and `Issue.Weather` (`brief/weather.go`: `WeatherBlock` = a `View` or `Unavailable`; not set up makes no block;
  `WeatherHours` = 6). Read in `Publisher.MakeNow` after `Compose`, so no model call sees it. A weather-only edition is valid (`hasBlock`).
- **Screen:** `NewsroomEditionWeather.vue` in the Brief's side column (above Your day); a Weather toggle in `NewsroomBriefEditionEditor.vue`; `editionEdit`/`editionJoining` carry the flag.
  Not set up links to Settings → Weather; unreadable is said in words; an unknown value is left out, never zero.
- Tests: `brief/weather_test.go`, `NewsroomEditionWeather.component.test.ts`, `briefForm.test.ts`, the host-ports test. SPEC-013 changelog 1.37.

## Checks run (2026-11-29)
Frontend `npm test` (407 files, 3763 tests) and `npm run build`; backend `go test ./...`; `stacks/newsroom` `go vet` and `go test` (`GOWORK=off`); `go run ./tools/check-complexity/` (no new);
`./scripts/check-agent-harness.sh`. **Not run:** `npm run test:visual`, `-race`, anything on vertex, a good key on WeatherAPI or the Met Office (the owner tested the connector by hand and it works).

## Left, in order (each needs the owner's eye where marked)
1. ~~**Telegram weather line (the ADR-0083 amendment).**~~ Built (ADR-0116 item 4; `brief/send.go` `summaryWeather`, `core/stackport/notice.go` `briefWeatherLine`, no place sent). Original note: Write the amendment first: one line when there is weather, none when there is not; a failure or "not set up" sends no line, never a
   guess. `stacksdk.BriefNoticeRequest` (`stacks/sdk/ports.go`) is the typed summary the core words, so add a typed field (a condition word, a temperature, a rain chance and the place's
   name only if the owner agrees it may be sent: **owner call**, the place is the owner's location). `brief.Summary` (`brief/send.go`) fills it from `Issue.Weather`; the core re-words it from
   its own table like the home facts, and drops a condition it has no words for. Test that nothing from the service's text crosses. Add the new type to `PortTypes()`.
2. ~~**The band beside the masthead, with line art.**~~ Built (#326–#329); the night scenes (moon) are built 2026-12-07 (SPEC-013 1.44). Original note: The plan [day-log-and-edition-art.md](day-log-and-edition-art.md) has the owner's layout (A's masthead with B's band, next 4 to 6 hours).
   Replace the side-column card as the main place for weather, or keep a compact card on phones. Line art for each `weather.Condition` (`core/weather/weather.go`): clear, partly_cloudy, cloudy,
   fog, drizzle, rain, showers, snow, thunderstorm, plus the **missing scenes** (fog, snow, drizzle, night rain; night needs sunrise/sunset, which `Forecast` holds). Look at it with the owner.
3. ~~**A dashboard card.**~~ Built: the `weather` card is in `cardRegistry.ts`. Original note: `components/dashboard/cardRegistry.ts` lists the cards (`newsroom-today` is the nearest). A Weather card needs the forecast outside an issue: add a read-only route on the
   core (the service has a 30-minute cache, `Forecast(ctx, false)`), not a new fetch. It must show not set up / unavailable in words and link to Settings → Weather. Add it to the registry and its test.
4. ~~**An assistant weather tool.**~~ Built: `backend/internal/app/weathertool.go`. Original note: Tools of the Newsroom live in `backend/internal/app/newsroom_tools.go`; a core tool (not a stack tool) is the better home because weather is a core service.
   Read-only, `NextHours` shaped, same "not set up"/"unavailable" words, no key or coordinates in the answer. Add to the tool registry docs and the capability list the way the other tools do.
5. ~~Default for new editions~~ **Decided 2026-11-29 (owner): on by default while weather is set up** (SPEC-013 1.38, ADR-0092 amendment). A weather-only edition is no longer valid.
6. **Measure on vertex:** a real brief with the block, and the first live forecast through each service the owner uses.

## Traps found
- The Newsroom host is built inside `wireNetaudit`; anything it needs from the core must be wired before it (the weather service was not, until this PR).
- `editionJoining` rebuilds an edit field by field: a new edition flag not copied there is silently switched off when a topic is added (this PR copies `weather`).
- A `stacksdk.Weather` error with the message `WeatherNotSetUp` is "not set up" (the brief makes **no block**); any other CodeUnavailable is "unavailable" (a gentle note with links). Keep them apart in the Telegram line, the card and the tool.
- An opt-out field is the only shape that reads an edition stored before the flag as "on"; a field-by-field rebuild of an edition (`editionJoining`) that leaves `no_weather` out turns weather back on.
- The stack modules are not in `go.work`: run their tests with `GOWORK=off` from `stacks/newsroom`.

**First file to open:** `stacks/newsroom/brief/send.go` (item 1), then `docs/decisions/ADR-0083-*.md`.
