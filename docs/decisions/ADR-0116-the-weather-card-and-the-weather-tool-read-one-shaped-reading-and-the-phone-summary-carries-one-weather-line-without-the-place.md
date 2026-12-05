---
id: ADR-0116
title: The weather card and the weather tool read one shaped reading, and the phone summary carries one weather line without the place
status: accepted
date: 2026-12-05
subsystems: [autonomy, admin-ui, tool-registry]
supersedes:
superseded_by:
---

# ADR-0116: The weather card and the weather tool read one shaped reading, and the phone summary carries one weather line without the place

## Context
ADR-0092 made weather one core service and listed its readers: the Newsroom (built), a dashboard card, a read-only assistant tool, and a Telegram line
(owner call: ADR-0083 said the summary carries no weather). The owner asked on 2026-12-05 to do all the work left on the weather track.

## Decision
1. **One shaped reading.** `weather.Read` (`core/weather/reading.go`) turns the service's answer into the three states (`not_set_up`, a key problem,
   `unavailable`), the bounded next hours (default 6) and days (at most 5), and whether it is the last good reading and how old. The card route
   (`GET /admin/api/weather`, from the service's cache, never a forced fetch) and the tool both call it, so they cannot disagree. A failure has fixed
   words and never carries the service's own text.
2. **The assistant tool `weather`** (system category, read-only, in every chat, dropped on a small window) answers with the reading **without the
   place's name or coordinates**: they are the owner's location and the model may be a cloud one. It says "saved place". A stale reading says so.
3. **A `Weather` dashboard card** (source host, 4 columns) shows the next hour with its scene, the hours, the days; not set up and unreadable are told apart in
   words with one link each. A value the service did not give is left out; a measured zero is shown.
4. **The phone summary carries one line**, "Weather: Showers, 7°C, 60% rain", under the brief's name: the first coming hour of the issue's own stored forecast,
   typed (`BriefNoticeWeather`), worded again by the core from its table (a condition it has no words for drops the line). **No place name** (owner call,
   default "leave it out"). Not set up, unreadable, no hours or a last-good forecast send no line. Weather alone is not a brief: with no story and no home
   fact nothing is sent. The edition's Weather toggle controls it.

## Consequences
- The ADR-0083 rule "the summary carries no weather" is amended by item 4; its rule that the core words everything a stack found still holds.
- A model asked "what's the weather" sees conditions and numbers only; the place name never leaves the machine except to the owner's own screen.
- Adding the place to the phone line later is a one-field change and the owner's call.
- **Guardrail owner check:** the `weather` tool has no `Reach` and so no `Gate`; a network scope that hides the web tools does not hide it. Its only argument is `hours`; on a cache miss it asks the owner's chosen weather provider for the saved place, so it can cause one outbound read, but never to an address the model or the owner typed in the chat. Accepted 2026-12-05 (owner asked for it to be settled): no `Reach`, no `Gate`. If the owner wants it hidden with the web tools, give it `Reach` and a `Gate` (the catalog test requires both together).

## Alternatives
- *Name the place in the phone line*: the owner knows where they are; a forwarded or screenshot message would show it. Left out until asked.
- *Let the tool carry the place*: the answer goes to a model; not needed to answer "will it rain".
- *A card per concern (now, hours, days)*: three cards for one fact; one card that shrinks with its size is simpler.

## Links
ADR-0092, ADR-0083, `docs/SPECS/newsroom.md` 1.43, `docs/PLANS/cross-cutting/calm-agenda-weather-handoff-2026-12-05.md`.
