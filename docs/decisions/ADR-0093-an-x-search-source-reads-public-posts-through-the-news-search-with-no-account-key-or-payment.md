---
id: ADR-0093
title: An X search source reads public posts through the news search, with no account, key or payment
status: accepted
date: 2026-11-29
subsystems: [autonomy]
supersedes:
superseded_by:
---

# ADR-0093: An X search source reads public posts through the news search, with no account, key or payment

## Context
- The owner asked to bring the idea of `research-sources` (a tool that lets an agent read X and Reddit) into the Newsroom's sources, and then narrowed it: **X only, no paid API, and no risk to their accounts**.
- That tool searches X as the owner's own signed-in account (a stored cookie pair, or a driven browser) and says in its README that such an account can be limited. Its only keyless search route (FxTwitter) has been unavailable since 2026-11-19.
- A source here is one guarded GET with no header, cookie or login (SPEC-013, Constitution I.1-I.3; ADR-0074 refused Telegram search on that ground).
- Probed 2026-11-29 (GET only). From the dev Mac, Google News' keyless RSS search answered `site:x.com "<two words>" when:1d` with 100 items, all X posts, 91 unique, the newest an hour old, and `when:2d` with 100 items up to 48 hours old. From **vertex**, through its guarded fetch (the stack's own look-up route, `newssearch`), the same kind of query answered with X posts (a three-item preview: 13, 36 and 36 hours old); the count and the lag over time were not measured there. FxTwitter search 503; its account timeline 404 (twice); Nitter 410; X's syndication timeline 429.

## Decision
1. **A new source kind, `xsearch`.** The owner types plain words; the source reads `site:x.com <words> when:2d` through the existing news reader (`sources/news.go`) and the existing Google News address. Posts go through the same watch pipeline as every source: the feed, keywords and skip words, the look-for judgement and the learning examples.
2. **No account, key or payment, and no new network host** (`news.google.com` is already read by `newssearch`). No stored cookie, no Constitution change, no new port.
3. **The words are the owner's, the operators are ours.** Words that carry `site:` or `when:` are refused (a second operator would change what is read), and the words are bounded so the whole query stays inside the news query limit. The region is fixed to the default edition: there is no region field.
4. **The form says what it is**: read from Google's index of public X posts, so it may miss posts and runs some hours late; the post text is cut at about 200 characters, with no author, counts or replies; unofficial and can change.
5. **It follows the watch's own interval** (5 minutes at the least, 1 hour by default). It adds no minimum and no politeness slot of its own, as `newssearch` has none. A Google block or consent page is a failing source, never "nothing new", as for every other kind.
6. **Watches only.** Brief topics do not accept it (`topicKinds` is unchanged); the owner has not asked for X in the brief and a topic of raw posts needs the learning filter more than news does.

## Consequences
- Easier: follow a topic on X with no account, key or cost; one new kind, no new route (look-up and the assistant's follow tool take it by name).
- Harder: results are a sample of what X holds and lag by hours, so a watch cannot be relied on to see every post; Google can change or refuse the feed; a profile page can appear as a "post" whose text is only a name.
- The link of an item is a Google page that sends the reader on to the post, as for a news item; it is the item's identity.

## Not done
- **Following one account** (`site:x.com/handle` finds few posts, days late). An "X account" kind on FxTwitter's timeline would be better, but it returned 404 on every probe; build it only when it answers from vertex.
- **Reddit.** Direct reads answered 403 from the dev Mac; PullPush and Redlib 429; Arctic Shift lists one community about two hours late but its word search times out; Google News finds no Reddit items. Not built.
- **The owner's own session or an official API.** A session (what `research-sources` does) risks the account and needs a Constitution amendment; the official APIs are paid. The owner declined both.

## Alternatives rejected
- **Run the `rsrc` tool as a program.** It needs the owner's session or a browser, is tested on macOS only, and a guarded program may not be shaped like that (Constitution II.3).
- **A separate X reader over FxTwitter's search.** It is unavailable.
- **A core service and port for X** (the weather shape, ADR-0092). Nothing here needs a key or a header, so a stack source over the existing guarded fetch is enough.

## Links
- `stacks/newsroom/sources/x.go`, `validate.go` (`CheckXWords`), `lookup.go`; `frontend/src/utils/newsroom/sourceCheck.ts`; SPEC-013 1.40; `docs/learnings/autonomy.md`.
- Studied: <https://github.com/SamuelZ12/research-sources> (MIT). No code was taken from it.
