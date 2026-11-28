---
status: partial
date: 2026-11-27
last_reviewed: 2026-11-27
related_specs: [SPEC-013, SPEC-003]
constitution_references: [I.2, IV.6, V.2]
related_plans: [newsroom-handoff-2026-11-25.md, read-today-and-weather-handoff-2026-11-27.md, ../cross-cutting/email-connector.md]
evidence: Code read on 2026-11-27 (stacks/newsroom/watches/store.go, runner.go, journal.go; backend/internal/core/tools/searchproviders; nodeherder's weather capability for the condition vocabulary and freshness idea). Mocks use invented data. Nothing measured on vertex.
---

# Newsroom: "Read today", and the brief as a newspaper with weather

**Status:** partial. The owner chose in the 2026-11-27 session; the back end of both halves has a first slice (see the handoff). The screens are not built.

## 1. "Read today": what the watches read, to tune them

Mocks: [`day-log-mocks/index.html`](day-log-mocks/index.html). **Chosen:** A's place with a different weight.

- **Name:** "Read today" (the watches read feeds; they do not search). Reasons: Sent · In the feed · Left out by the model · Repeat · Skipped by your words · Too old · First look.
- **Not the focus.** The feed stays the page. Under it sits one muted line, "Read today · 143 — 6 sent, 118 left out, 19 repeats · View". **View** opens the list in its own view (a drawer on a phone). No inline expander: opening 100+ rows in the page turns the page into the list, and the repo's `<details>` look is what the owner finds unclean. "Left out by the model" (ADR-0087) is one reason of the list and keeps its own tab for the Should-have-matched action.
- **Its own bounded log, not the seen ledger.** Reading the code corrected the earlier plan: the seen ledger (`SeenEntry`, `MaxSeen` 2000, 60 days) is the *dedup memory*, and the day's findings would share its cap and could push out entries that stop repeats. `watches/readlog.go` keeps a separate list in the same `watches.json`: 3 days, newest 300 per watch. Clearing it never makes an item come back.
- **Size (estimate, not measured on vertex):** about 300 bytes an entry (title cut to 100 characters, link up to 300 bytes, source, reason, time, JSON). At the cap, 300 entries is about 90 KB per watch and about 0.9 MB for ten watches. Removal: by age at every write (3 days), by count (300 a watch), with its watch when the watch is deleted, at a factory reset, and by hand from Settings → Storage ("Clear the read list").
- **Clear from Settings → Storage.** The Newsroom row of the Storage card has "Clear the read list" (asks once). It empties only that list. The alerts and the dedup memory stay.

## 2. The brief as a newspaper, with weather

Mocks: [`paper-edition-mocks/index.html`](paper-edition-mocks/index.html). **Chosen:** A (broadsheet masthead and double rules) with B's weather band, showing **the next 4 to 6 hours** from when the edition is built.

- **A's left ear was the weather.** With B's band it becomes the date and edition line (on a phone, ears are dropped).
- **Hours.** Plain rule for both editions: the next hours after the build time. The "tonight and tomorrow" evening variant is not confirmed and is not built.
- **Saved with the edition.** The slots shown are stored in the edition when it is built; an old edition never shows today's live weather.
- **Art.** Six scenes exist for ten conditions by day and night. Fog, snow, drizzle and night rain have none yet: draw them or fall back (a cloud with the condition's word).
- **Telegram:** one weather line when there is weather; **left out entirely** when there is none (no "not available" text). Amends ADR-0083.

### Where the weather comes from

- **A weather provider**, set up like a search provider: an interface, a table row per provider, Open-Meteo first (keyless). Built: `backend/internal/core/weather` (provider interface, Open-Meteo forecast and town search, the ten-condition vocabulary, bounds, "unknown is never zero"). It is **not wired** to anything yet.
- **No web search, ever.** A model reading search text is wrong more often and spends search tokens; a forecast call returns numbers and costs none.
- **Place:** the owner types a town or postcode and picks a result (Open-Meteo's geocoder). Only coordinates rounded to 0.1° (about 10 km) are sent; the name is never sent.
- **When it fails** (down, rate limited, no network): the edition goes out without the block. The page says "Weather unavailable" with the time of the last good forecast if it is still inside its hours; an expired forecast is dropped.
- **Not set up:** one muted line with no art and no reserved height, "Weather · not set up · Set up →". Separate from "couldn't fetch".
- **Network rule (CONSTITUTION I.2):** the call must use the guarded client the stacks' fetches already use, and three hosts are new outbound calls (the forecast API, its geocoder, and later a keyed provider's host); the ADR lists them. Whether a list of allowed outbound hosts needs an amendment is open.
- **Ownership:** the weather is a core integration; the Newsroom reads it through a port (as the brief reads Home and Day), so the stack has no network address of its own.

## Remaining Work

See [read-today-and-weather-handoff-2026-11-27.md](read-today-and-weather-handoff-2026-11-27.md).
