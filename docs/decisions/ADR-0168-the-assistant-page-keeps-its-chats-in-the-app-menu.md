---
id: ADR-0168
title: The Assistant page keeps its chats in the app's menu, and everything but writing and sending behind one button
status: accepted
date: 2026-12-23
subsystems: [admin-ui]
supersedes:
superseded_by:
---

# ADR-0168: The Assistant page keeps its chats in the app's menu, and everything but writing and sending behind one button

## Context
The owner found the Assistant page "ugly" on a desktop and a phone: above all the chat history and the message box. It had a menu column, a second column for the chats that had to be opened, two bars above the
conversation, a box with a row of five tools under it, and typewriter type throughout. On a phone the menu, the chats and the tab bar were three separate ways around. The owner asked for something streamlined
that matches the assistants people already know, and chose the second of three samples. Two more things were asked for: a capability list that is easier to find and to move around in, and that deleting every
chat also clears the one that is open.

## Decision
1. **One column on a wide screen.** On the Assistant page the app's sidebar holds New chat, the everyday destinations, *More* (the rest, folded, remembered) and the chats, which scroll on their own. The workspace
   switch and Settings sit at its foot. Every other page shows the whole menu and no chats. No destination is lost.
2. **One menu on a phone.** The chat's bar has a menu button, the title and New chat. The menu holds the pages, the chats, the workspace and Settings, so the tab bar and the top strip step aside on this page. A tablet
   keeps both and opens the chats in a drawer; so does the ask panel.
3. **One bar.** On a wide screen the chat's title and state sit in the app's header strip. The section links and the host's load do not show there: the menu leads to the workspace's pages.
4. **One message box.** It holds the text, a **+** menu (what I can do here, commands, memory, automation, goal), what the message runs with, and send. It starts one line tall on every screen. On a phone what the
   message runs with is in the **+** menu.
5. **One reading column**, 46rem, for the conversation, its cards and the box. The Assistant page uses the app's sans type; code stays in the typewriter face.
6. **A new chat** has the heading, the box and six ideas in the middle of the page; a phone has four ideas above the box. The ideas are small buttons. This reverses "no chips or pills" (ADR-0101, 2026-12-03)
   for the new chat only: the owner chose the sample that has them. *See everything I can do* is always under them.
7. **The capability list** (ADR-0101) keeps all it holds and changes its shape: a window in the middle of the screen with the search and the sections down its side; on a phone a sheet with two tabs, *Ideas* and
   *Everything*, where Everything lists the sections and opens one at a time with a way back. This replaces the panel at the right edge and the strip that scrolled sideways.
8. **Deleting a chat ends it everywhere.** The server stops its run first, or the run would write the chat back; the page drops what that run still sends; and the open chat, when it was deleted, becomes a new one.

**Amended 2026-12-23, after the owner used it (SPEC-003 2.152).** (3) The host's load is back on this page: in the header strip on a wide screen, in the chat's own bar on a phone; it opens the same panel as elsewhere.
(5) The conversation takes up to 80rem (a new chat's box stays at 46rem), because a 46rem column left half of a wide screen empty and squeezed tables; prose keeps a line of 62rem at most, tables and code use it all.
*Amended again the same day (SPEC-003 2.153):* that width is the conversation's only. The message box stays at 46rem in every chat, centred under it: at 80rem the owner found it too wide to write in.
*Delete all chats* is a button beside the search, not an item of a menu; it still asks first.

## How it is built
The chat still owns its list and its buttons; the sidebar only offers places for them (`composables/ui/useSidebarChats.ts`, the same idea as `useHeaderSections`), and the chat teleports them there. So there is
still one `AssistantChat` with one live connection.

## Consequences
- The sidebar is 264px wide on the Assistant page and 216px elsewhere.
- The preference that kept the chats' column open is gone: on a wide screen the chats always show, unless the sidebar is collapsed.
- A wide table in an answer scrolls inside the reading column instead of using the width of the page.

## Alternatives considered
- **A: keep the two columns and restyle them.** Least change, but still two columns of navigation beside every chat.
- **C: no list; the chats behind a search dialog.** The calmest page, and the hardest to move between chats in.
