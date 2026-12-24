---
status: complete
date: 2026-12-24
last_reviewed: 2026-12-24
related_specs: [SPEC-013, SPEC-003]
constitution_references: [IV.6, V.2]
related_plans: [../../autonomy/newsroom-handoff-2026-11-25.md, ../../autonomy/day-log-and-edition-art.md, ../../autonomy/weather-in-the-brief-handoff-2026-11-29.md]
evidence: Code read; throwaway Go tests on a copy of stacks/ outside the repo; GETs on vertex (30 stored briefs, 9 to 24 Dec) and its journal (496 watch checks, 5 to 24 Dec); 72 feed addresses fetched once and parsed with sources.ParseFeed on 2026-12-24 about 16:45 UTC.
---

# Newsroom review: brief, feed and sources (2026-12-24)

**Status:** built on 2026-12-24 as one change (SPEC-013 1.47, ADR-0183, ADR-0184), except `Retry-After` with a back-off per source. Those and the second measurement are in `docs/PLANS/autonomy/newsroom-handoff-2026-11-25.md`. The text below is the review as written before the work. "Measured" is from vertex, "tested" from a throwaway test, "read" from the code only.

## 1. Why the brief feels behind (measured, 30 briefs, 300 stories)

- 30% of stories were over 24 h old when the brief was written; the top 10% over 39 h. Ranking is outlets first, then time, inside a 48 h window.
- 48 stories in 19 of 30 briefs were shown before and not marked as an update; 32 of them exactly one day later.
- Sections were last collected 79 min before writing (median), 117 min at most.
- 268 of 300 stories were headline only, so had no summary. Top stories had 2 entries, not the 4 set, in 23 of 30 briefs.
- A news search without a time limit gave 31 of 50 items from the last day; the same search with `when:1d` gave 50 of 50.

## 2. Bugs, in the order to fix

| # | Bug | Evidence | Fix |
|---|---|---|---|
| 1 | The default repeat window (24 h) equals the gap between two daily briefs, so a few seconds of timer drift shows yesterday's story again | Tested (20 s late repeats it), measured above | Longer default, at least 48 h, for editions on the old default too; keep the "more outlets" update rule |
| 2 | One wrongly typed or cut-off field discards the watch's whole answer (`parseAnalysis`) | Tested (6 shapes). 30 of 277 checks since 13 Dec failed after the model had answered; which shape is not known, the reason is not logged | Decode each part on its own, keep usable verdicts, log the reason (never the text) |
| 3 | Stopping the service while a brief is written stores a brief without the model, for good | Tested | Return on `ctx.Err()` before `SaveIssue` |
| 4 | A watch that cannot send (`no_channel`, `send_failed`) judges the same items on every check, brings back cleared entries and puts "Not for me" entries back in the feed | Tested | Record the items as seen, keep delivery as its own pending state |
| 5 | Feeds that fail or lose data: RSS 1.0, ISO-8859-1, HTML entities; `media:title` replaces the title, `atom:link` empties the link; six date forms are read as undated, `EST` as UTC | Tested. In our own catalog Deutsche Welle and Nature cannot be read; Investing.com and WHO are wholly undated | One tolerant decode with namespaces, a charset reader and more date layouts; check the catalog with recorded samples |
| 6 | Undated stories come back as new after the pool forgets them (3 days) | Tested (back on day 6) | Remember the key, not only the pool row |
| 7 | Skip, keyword and ignore words match inside words: "art" drops "Startup", "ad" drops "Broadcom" | Tested | Match whole words; keep phrases |
| 8 | "Recently reported" shown to the model includes items the owner never saw, so a new item can be folded as a repeat of a hidden one | Tested (the list); the lost item is read | Build it from feed entries only |
| 9 | The Met Office daily list starts with yesterday; the assistant's weather tool reads the same days | Measured: first day 23 Dec in the brief of 24 Dec | Drop days before today at the place |
| 10 | A watch checked more often than a Telegram source allows is run every minute with nothing read | Tested | Remember the next possible read |

## 3. Speed and robustness

- Writing a section compares every headline pair: 0.3 s for 300 stories, 2.6 s for 1,000, 18.5 s for 3,000 (the pool's cap; made-up unique headlines). Compute the word sets once and compare only stories that share a word.
- Sources are read one after another, up to 30 s each. Read about four at once, one per host.
- No conditional GET: 39 of the 64 addresses that answered sent an ETag or Last-Modified. Keep both and send them back; honour `Retry-After` and back off per source.
- News searches failed now and then ("did not answer with HTTP 200" in stored briefs): retry once after a short wait and keep the last good read.
- Collect again just before writing. When the model is down, retry inside the 20-minute lead before writing without it.
- "Check now" holds the request while the model works; make it a job like "Write a new one".
- A failed poll replaces a feed already on screen with an error (read). Keep the list and add a line.

## 4. Sources

Checked live, fresh and with text: The Decoder, TechCrunch AI, Techmeme, Tom's Hardware (over the 1 MB read limit, so raise it for feeds), Independent World, Guardian Greece, in.gr, Naftemporiki, Proto Thema.
First-hand sources for the model watch: OpenAI news, DeepMind and Google AI blogs, Hugging Face blog (headlines only), GitHub release feeds (`github.com/<owner>/<repo>/releases.atom`). They post rarely but first.
No feed at the addresses tried: Anthropic, Kathimerini (both sites), Politico Europe; Reddit answered 404 and CoinDesk 429.
On vertex: "Tech headlines" repeats three feeds that "AI and chips" already reads, so it adds nothing; and the searches "UK", "World" and "War" are too wide.

## 5. Features worth adding (small, no new noise)

1. **What changed:** a story shown before returns only when it moved on, with "Yesterday: ..." under it.
2. **In one minute:** three lines at the top, made from the brief itself.
3. **How it was reported:** a story opens to its outlets, times and own headlines. The pool already has them; no model call.
4. **Follow this story:** a short-lived follow that ends by itself after 7 quiet days.
5. **Source health:** one line per source (last read, newest item, items used), shown only when something is wrong.
6. **Summaries for headline-only stories:** take the text from a feed that ran the same story. Reading the article page is a separate decision (ADR).

## 6. Layout and weather

- On a phone the side column (attention, feed, home, model use) stands between the top stories and the sections, over a screen tall. Keep "Needs attention" there and move the rest to the end.
- Give stories with a summary the room; put headline-only stories in a compact "Also" list.
- Weather: one drawn sky across the next 12 hours (night, dawn, day, dusk, cloud, rain, fog) over a temperature line and rain bars, in place of six equal icons; one sentence in words, made by rules, not a model.
- Already in our data but not drawn: wind and the coming days (after bug 9). To add: feels-like, sunrise and sunset in the port, and the Met Office regional warnings feed (a feed, checked live; attribution needed).

## 7. Order

- **P1 correct and fresh:** bugs 1 to 4, `when:1d` on searches, collect just before writing, fill top stories to the number set.
- **P2 sources:** bugs 5 to 8, conditional GET, parallel reads, headline comparison, catalog.
- **P3 reading:** section 6 and features 1 to 3, bug 9.
- **P4:** features 4 to 6, the rest of section 3, bug 10.

Measure P1 and P2 the same way as section 1: share over 24 h, unmarked repeats, headline-only share, failed checks.
