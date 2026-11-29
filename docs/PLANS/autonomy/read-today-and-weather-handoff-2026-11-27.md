---
status: partial
last_updated: 2026-11-27
specs: [SPEC-013, SPEC-003]
---

# Handoff: "Read today" and the weather provider (back end first slices)

**Branch:** `system-footprint-and-visual-fix` (the owner chose to work in this tree). **Nothing is committed or pushed.** The tree also holds the
uncommitted footprint work; split by file at commit time. The built `backend/internal/transport/http/frontend_dist/index.html` is rebuilt and
belongs in the commit. Plan: [day-log-and-edition-art.md](day-log-and-edition-art.md).

## Built
- **Read log** (`stacks/newsroom/watches/readlog.go`, `runner.go`, `store.go`): every run records each item it read with a reason (sent, in feed, left out, repeat, skipped, too old, first look) in its own list inside `watches.json`: 3 days, newest 300 a watch, removed with its watch and by `Erase`. A send that failed logs nothing as sent. Separate from the seen ledger so clearing it never re-sends. Tests: `watches/readlog_test.go`.
- **Routes** (`newsroom/readtoday.go`): `GET /admin/api/newsroom/feed/read-today?days=1..3&watch=&zone=` (counts per reason, `capped` when a watch hit its 300 so the counts are "at least", and up to 500 rows, newest first) and `POST .../read-today/clear`. Test: `newsroom/readtoday_test.go`. `Handle` was split (`handleFeedActions`) to stay under complexity 12.
- **Storage card:** the Newsroom row (`stack:newsroom:watches.json`) has two buttons, "Clear the read list" and "Clear the feed" (each asks once, reloads the sizes; the feed clear is `scope: all`, so left-out items age out on their own). This departs from the card's earlier "it only reads" rule at the owner's request, and its comment says so: `StorageReportCard.vue`, `NewsroomService.clearReadToday`, `constants/storage.ts`. Test in `StorageReportCard.component.test.ts`.
- **Weather package** (`backend/internal/core/weather`): `Provider` interface, `OpenMeteo` (forecast and town search, injected client, 1 MiB bound, rounded coordinates, nulls and impossible values stay unknown, misaligned columns refused), `Forecast.NextHours`. Tests: `openmeteo_test.go`.

## Checks run (2026-11-27)
`go test ./...` (backend) pass; `stacks/newsroom` `go vet` + `go test ./...` (GOWORK=off) pass; `go run ./tools/check-complexity/` no new failures; `npm test` 402 files pass; `npm run build` ok. `npm run test:visual` 470 passed, 0 failed (run before the last one-line import fix, which `npm run build` and `npm test` cover); `./scripts/check-agent-harness.sh` pass. **Not run:** anything on vertex, a live GET on an isolated backend (the routes are exact-path patterns and the manifest id is `newsroom`, read in code), `-race`.

## Left, in order
1. **Weather is wired as a service (2026-11-28, ADR-0092 accepted):** Settings → Connectors → Weather, three services (Open-Meteo, WeatherAPI.com, Met Office), the owner's key, a Test button, the cached service and the read-only `Weather` port in the stack SDK. **Built 2026-11-29 (the rest is in [weather-in-the-brief-handoff-2026-11-29.md](weather-in-the-brief-handoff-2026-11-29.md)):** the manifest requires `PortWeather`, the host gives `stackport.Weather{Source: s.weather}` (`wireWeather` now runs before `wireNetaudit`, which builds the Newsroom host), the edition has a `weather` flag and the issue a stored block, and the Brief side column draws it (`NewsroomEditionWeather.vue`). **Still to do:** the Telegram line (the ADR-0083 amendment), the band beside the masthead with line art. A dashboard card and an assistant tool are follow-ups. See [quiet-ui-handoff-2026-11-28.md](../cross-cutting/quiet-ui-handoff-2026-11-28.md).
2. **"Read today" screen**: the summary line under the feed and its View (drawer on phones), reasons as chips, "Should have matched" and add-skip-word actions on rows. Names above. Then `npm run test:visual` against the known baseline (four specs fail on main).
3. **Edition layout**: A's masthead with B's band, next 4 to 6 hours, ears replaced, the "not set up" line, the missing scenes (fog, snow, drizzle, night rain).
4. Settings for the weather place and provider with a small "Not set up" state; a Storage row for the saved forecast if it is kept outside the edition.
5. Measure on vertex: real read-log size and the first live forecast.

## Traps found
- Open-Meteo's daily time is local midnight written as UTC: add `utc_offset_seconds` back to get the date (fixed, with a test); hourly times, sunrise and sunset are real instants.
- The read log holds 300 a watch for 3 days, about 100 items a day: a busy watch reaches the cap on day 3, which is what `capped` reports.
- The owner asked for "weather not available" when it is not set up; the plan words it "Weather · not set up · Set up →" (shorter, with the way to fix it). Offer their wording if they prefer.
- The 2000 cap in `core/automation/digest.go` is the automation digest's; the Newsroom has its own (`watches.MaxSeen`). Both are 2000 and 60 days; do not mix them up.
- The stack modules are not in `go.work`: run their tests with `GOWORK=off` from `stacks/newsroom`.
- The Storage report names a stack file `stack:<id>:<file>`; the card's clear button keys on that id.

**First file to open:** `stacks/newsroom/watches/readlog.go`.
