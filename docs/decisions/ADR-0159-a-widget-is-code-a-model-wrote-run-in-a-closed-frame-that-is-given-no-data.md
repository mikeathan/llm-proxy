---
id: ADR-0159
title: A widget is code a model wrote, run in a closed frame that is given no data
status: accepted
date: 2026-12-22
subsystems: [admin-ui, mcp]
supersedes:
superseded_by:
---

# ADR-0159: A widget is code a model wrote, run in a closed frame that is given no data

> Amended by ADR-0160 (2026-12-22): a widget may be given readings the owner approved with the passphrase. Without them, this record is how it works.
> Amended by ADR-0161 (2026-12-22): a widget with no readings may keep a little text in the owner's browser.
> ADR-0163 (2026-12-22): a finished widget is kept as a draft until it is added or discarded.
> Amended by ADR-0188 (2026-12-25): for an experiment of the Lab the page hands the frame a library of the UI's own first. A widget is handed none.
> Amended by ADR-0192 (2026-12-26): an experiment of the Lab that names a city is handed the shapes of its map, as numbers. A widget is handed none.

## Context
A panel draws fixed kinds of piece from tool answers, so "add a calculator" has no answer. The owner asked (2026-12-22) for panels whose content the assistant
builds from instructions: controls, drawings, canvas, later perhaps 3D and maps, "secure so it dont get exploited". That is rung 4 of the Feature Builder
(`docs/PLANS/cross-cutting/feature-builder-plugins.md`), which ADR-0152 left "not approved" and ADR-0124 rejected for drawing. The admin API can run code as the
service user (I.5), so a widget that reached the page, its session or the network would be a way into the computer.

## Decision
We will let the assistant ask for a **widget**: one piece of HTML, CSS and JavaScript, written by the core's builder and run in the owner's browser.

1. **The frame.** Every widget runs in one static page, `GET /admin/api/widgets/frame`, in an iframe with `sandbox="allow-scripts"`. The page's own policy says `sandbox
   allow-scripts; default-src 'none'`: no origin, so no cookie, storage or admin API; no request of any kind. The only inline script is the shell, pinned by hash; it takes
   `RTCPeerConnection` away first (Chromium ignores `webrtc 'block'`), then runs the widget through `eval`, so nothing a widget writes runs earlier than that or in a nested
   frame. The admin page's policy gains `frame-src 'self'`, which refuses a widget that sends its frame to another server, and the frame's `Connection-Allowlist: ()`
   refuses the lookup and connection a browser would make ahead of that; a frame that loads again is started
   once more (a browser reloads a frame that is moved in the document) and taken away when it does so again at once.
2. **No data in.** The page sends the frame its code and its colours, nothing else. A widget reads no source, tool, panel or name of the owner's, and has no bridge to ask
   for one. What it may say back is that it is ready, its height and an error text, each bounded.
3. **Who writes it.** `propose_widget` takes a title and a request. The build runs in the core like a script's (ADR-0152): the builder sees the request (and, for a change, the
   old code), the chat model never sees or sends code, and **no route takes code**: a save names a finished build. The owner tries the widget on the card before adding it.
4. **What it is.** A widget is a panel with `widget` (the id of its code, from the SHA-256 of the code) and no pieces, so boards, rename, duplicate, remove and Undo are the
   panel's own. The code (at most 48 KiB) is in `agent-widgets.json`, dropped when neither a panel nor the change ledger names it.
5. **Saving is an ordinary signed-in write** (ADR-0150: the passphrase guards what can call an MCP tool or choose its arguments; a widget can do neither).
6. **It starts late.** On a board, when its card first comes on screen; on the Panels page, only when the owner opens it, which is also where one that misbehaves is removed.

This amends ADR-0124's rejection (that was for drawings in a chat answer, which stay images) and ADR-0152's "not decided here".

## Alternatives considered
- **`srcdoc` or a `blob:` frame** — it inherits the admin page's policy, which would have to allow inline script or `eval`.
- **A second origin or port** — the strongest separation, but it needs another listener, name and certificate on every install; the sandbox gives an opaque origin already.
- **A fixed library of components the model fills in** — safest, but each new kind of thing is a release; "a calculator" today and "a metronome" tomorrow are both code.
- **A data bridge now** — then a widget could show the owner's readings, and anything that got out would carry them. Later, by its own ADR.
- **three.js or a map library in the frame** — hundreds of kilobytes in every widget, and map tiles need the network. A widget may draw with canvas, SVG or WebGL by hand.

## Consequences
- The Script port's build request gains `Kind` and `Previous` (`stacks/sdk`, additive; the pinned-fields test says a new field needs the owner's yes).
- **What is left:** in Firefox a `preconnect` link still looks up the host it names, and a host name can carry a value. Chromium did the same by six routes until the frame
  sent `Connection-Allowlist: ()`; with it, none of 15 attacks caused a lookup (Chromium 153 and Chrome 158, from the browser's own net log). With no data in the frame there
  is nothing of the owner's to carry, except what they type into the widget. ADR-0160 gives a widget readings only in a browser seen to enforce that header.
- A widget can look like anything inside its card, so the card says what it is. It can use a lot of processor; Chromium runs the frame apart, so the page stays usable.
- Input is gone when the owner leaves the page or moves the card: a browser reloads a moved frame. No pictures from the internet.
- The full browser specs run in Chrome. In Firefox 161 the same attacks were run once by hand for lookups; Safari is not tested.
- Adding `connect-src`, `allow-same-origin`, `allow-popups` or any message that carries data other than ADR-0160's undoes this decision.

## Amendment 2026-12-22 (second): a draft can be changed or fixed before it is saved
`POST /admin/api/widgets/change` `{build, change | error, readings}` starts a new build from a finished one. It is an ordinary signed-in write: it saves nothing, calls no tool and still takes no code,
only the id of the build whose code the server has. The card follows the new build and keeps the one before to go back to, for as long as builds are kept (30 minutes). The model that wrote the draft writes the change.
**Fix it** appears when the widget reported an error while the owner tried it. The error's own words are shown to the owner and go no further, because a widget with readings can put a value in them
(ADR-0160, Decision 4). The page sends a kind of error from a fixed list and a line number, both checked on both sides, and the server adds that line of the widget's own code. A widget made to do harm could
still choose the line, which is a few bits, only when the owner presses the button, and only to the owner's own model.
Rejected: sending the change through the chat (a second model call to repeat the owner's words, and the chat model does not know the draft); sending the error text.

## Amendment 2026-12-22 (third): full screen
Any running widget can fill the screen (`useFullScreen`). It is the page's own element that is shown, with the widget's name and the way out above it, and the frame is not moved, so the widget goes on where it was.
The frame gets no permission of its own: a widget cannot ask for the whole screen. It is laid out at most 520 pixels wide and drawn larger, because widgets are written for a card; a canvas is therefore a little soft.
A browser with no such view (an iPhone) shows no button.

## Amendment 2026-12-27: the frame of an experiment says more
For the Lab only, and with the owner's yes: an experiment tells the page its inputs (ADR-0200), and hands over its picture when the page asks (ADR-0206). An experiment is given none of the owner's data.
The frame, its policy and its shell are unchanged. The frame of a widget, which may hold readings, is not listened to for either.
An experiment has the whole screen at its real width; the 520 pixels of the third amendment stay for widgets.

## Links
- `backend/internal/transport/http/widgetframe.go`, `backend/internal/core/scriptbuild/widget.go`, `stacks/agents/widgets.go`, `frontend/src/components/panels/WidgetFrame.vue`.
- Attacks, each with a control run that shows the listener hears it unprotected: `frontend/e2e/widgets.visual.spec.ts`. Findings: `docs/learnings/admin-ui.md`.
