---
id: ADR-0142
title: Telegram channels would be read from their public page, and a 2D scene is a top-down view, not a second renderer
status: accepted
date: 2026-12-12
subsystems: [autonomy, admin-ui]
supersedes:
superseded_by:
---

# ADR-0142: Telegram channels would be read from their public page, and a 2D scene is a top-down view, not a second renderer

## Context
Two items on the 2026-12-12 list had no recorded design: Telegram channels as brief sources (parked by the owner, `docs/PLANS/autonomy/newsroom-handoff-2026-11-25.md` item 2) and a 2D scene mode (`docs/PLANS/assistant-ui/scene-topics-on-demand.md`: "no 2D mode"). The owner asked to finish every item and to use the advisor for decisions.

## Decision
- **Telegram channels:** if built, a channel is read from its public page (`https://t.me/s/<channel>`) through the guarded fetch, as a feed source of its own type. The bot-as-channel-admin route works only for channels the owner administers, and a feed is mostly other people's channels. Channel text is untrusted: it crosses the stack boundary through a typed `stacksdk` port as plain text with a length cap, never as markup. **Not built in this change:** the page's markup cannot be pinned without a recorded real page (none is in the repo, and a parser written against a guess would pass its own tests and fail on the first real channel). First step when asked: record one real channel page as a fixture.
- **2D scene:** not a second renderer. A scene already carries the direction its camera looks from (`placeCamera`), so a top-down picture is a scene whose camera direction is straight above. If a one-tap "Top" view is wanted, it is a view preset on the existing camera and `OrbitControls` (the way `reset` already returns to the home direction), not an orthographic path through the rig, the controls and the bloom pass.

## Rejected
- **The bot as channel admin for feeds:** only the owner's own channels.
- **An orthographic second camera path:** every piece that takes a `PerspectiveCamera` (framing, zoom limits, the effects rig) would need a twin.

## Consequences
- **Built 2026-12-12:** `LiveScene.top()` (a view a hair off straight down, because a camera looking exactly along its up vector degenerates `lookAt` and the orbit controls) and a Top button beside Reset, shown with the zoom buttons. The Telegram feed source is not built; its first step needs no further decision.
