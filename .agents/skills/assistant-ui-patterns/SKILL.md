---
name: assistant-ui-patterns
description: "AgentIde UI shell patterns: chat shell composition, sidebar/drawer states, mobile breakpoints, the shared chat renderer, and UI gotchas. Use when working on AgentIde layout/components."
metadata:
  last_reviewed: "2026-12-23"
---

# Assistant UI Chat Patterns

**Skip:** message and segment rendering or SSE timing (`assistant-ui-chat`).

**Source docs:** SPEC-003, `docs/PLANS/assistant-ui/`, `.agents/skills/event-streaming-patterns/SKILL.md`

---

## Architecture Overview

```
AssistantChat.vue
  ├── useResponsiveLayout()              → below lg: drawer; 'base': the phone layout
  ├── useAssistant (singleton composable) → messages, sessions, currentSessionId
  ├── ChatSessionList.vue                 → in the app sidebar, or in a drawer (see Where the chats are)
  ├── ChatDrawer.vue                      → the phone's one menu: pages, chats, workspace, Settings
  ├── ChatMessages.vue                    → rendered messages + tool blocks (mode: 'chat' | 'automation')
  ├── ChatInput.vue                      → one box: text, + menu, RunSettings (slot), send/stop
  ├── HomeIdeas.vue / AssistantHome.vue   → a new chat
  └── CapabilitySheet.vue                 → "What I can do here" (window; tabs on a phone)

AutomationDetails.vue
  └── useLiveConsole → useMessageBuilder → ChatMessages (mode="automation")

SSE: useAssistantSSE → EventSource → /admin/api/dispatcher/workspaces/{ws}/live?channel=assistant
SSE: useLiveConsole  → EventSource → /admin/api/dispatcher/workspaces/{ws}/live?channel=automation&automation={name}  (that automation's events only)
```

**Critical invariant:** `useAssistant.ts` keeps `messages`, `sessions` and `currentSessionId` as shared module state, but every `useAssistant()` call opens its own SSE connection and message builder. Two live callers feed the same messages twice, so only one chat may be mounted (see the one-chat rule below).

**Renderer unification:** assistant chat and automation runs share ONE renderer — `ChatMessages.vue` — and ONE event→message consumer, `useMessageBuilder` (`utils/message/messageBuilder.ts`). `useLiveConsole` feeds the builder directly; do not add a second event→message bridge or a terminal-style renderer beside them (concatenating cumulative re-emits produces a cascade). In `automation` mode `ChatMessages` hides the welcome card and `UserMessage` bubble and passes a static `phase`. New automation event types are handled in the builder, not in a forked mapping.

---

## Where the chats are (ADR-0168)

`AssistantChat` decides, and always owns the list and its handlers:

| Where | Chats | Header |
|-------|-------|--------|
| Assistant page, `lg` and up | in the app sidebar: teleported to the places `useSidebarChats` offers (`newChat`, `chats`); always shown, New chat alone when the sidebar is a rail | title and state teleported to the app's header strip (`useHeaderSections`) |
| Assistant page, tablet | a drawer over the chat (`fixed`) | own bar: menu, title, New chat |
| Assistant page, phone (`base`) | `ChatDrawer`, which is also the page's only menu (no tab bar, no top strip) | the same bar; its menu button has a dot when something waits |
| Ask panel (`variant="panel"`) | a drawer inside the panel (`absolute`) | the same bar, with Close |

`AppSidebar` sets the places only on the Assistant route, and draws `SidebarNav` with `brief` there: everyday destinations, the rest under More. Do not mount a second list or a second chat for a new placement: teleport. The drawer is opened manually only.

**Do NOT add mouseenter/mouseleave auto-expand.** The user explicitly requested manual-only toggle.

## The ask panel and the one-chat rule

`AssistantChat variant="panel"` is the chat in the shell's ask panel (`components/layout/AskPanel.vue`) beside any page. Only **one** `AssistantChat` may be mounted: the panel never opens on the Assistant route, and the Workspaces view closes its chat when deactivated (kept-alive otherwise). Details and the test that guards it: `docs/architecture/pitfalls.md` #49. The panel resumes `openConversationId` (a read-only export of `useAssistant.ts` that creates no connection).

### List contents

`ChatSessionList` groups via `utils/assistant/sessionSections.ts` (pure): Pinned · Today · Yesterday · This week · Older, then webhook conversations in a foldable folder. Search is client-side over titles, behind an icon. Pins are per workspace in `composables/assistant/usePinnedSessions.ts` (a `usePersistedState` singleton); the chat calls `forget()` on delete. A row's actions are one ⋯ menu named after the conversation (`OverflowMenu floating`, because the list scrolls), shown on hover, focus, the open chat, and always on touch. Destructive actions go through `ConfirmDialog`, never `window.confirm`, and through `useAssistant` (never the service directly), which also closes the open chat. The chat's state is derived from real state (approval › model busy › reconnecting › working › ready), never a fixed "online" label.

### One reading column

`.chat-area` sets `--chat-gutter`; the messages and the cards above the box (`.chat-column`) use it as side padding. The message box and the lines that belong to it use `.composer-column` (`--composer-gutter`): narrower, same middle. Give anything new one of the two classes, not a width of its own.

### CSS Transitions

```css
/* Mobile drawer */
.drawer-enter-active  { transition: transform 250ms cubic-bezier(0.4, 0, 0.2, 1); }
.drawer-leave-active  { transition: transform 200ms cubic-bezier(0.4, 0, 0.2, 1); }
.drawer-enter-from,
.drawer-leave-to      { transform: translateX(-100%); }

.fade-enter-active,
.fade-leave-active    { transition: opacity 200ms ease; }
.fade-enter-from,
.fade-leave-to        { opacity: 0; }
```

---

## SSE wiring (UI side)

The event plumbing (observer → EventBus → `/live` SSE → dedup), the event-type/phase tables, and the guardrail flow are owned by [`event-streaming-patterns`](../event-streaming-patterns/SKILL.md); session phases by [`lifecycle-events`](../lifecycle-events/SKILL.md). Only the UI-side wiring belongs here:

**Key files:** `composables/assistant/useAssistant.ts` (singleton state), `useAssistantSSE.ts` (EventSource lifecycle), `backend/internal/core/eventbus/` (bus).

**UI integration rules:**
- Connect SSE **before** the `POST /admin/api/conversation/message`; otherwise the agent runs to completion with no streamed events.
- Never mutate `messages` directly — call the composable's methods; the singleton ref is overwritten on the next update.
- A chat that unmounts must disconnect (`useAssistant` does this on scope dispose): a leftover connection doubles every step. The run lives on the server, and the next `connect()` replays it.

**Chat + automation share ONE event→message consumer** — `useMessageBuilder`. Chat uses `finalizeOn: 'explicit'`; automation passes `finalizeOn: 'lifecycle'` + a synthetic run-header message. Customize automation chrome via the `ChatMessages` `mode` prop + `#run-header` slot, never a forked mapping.

## Tool message rendering

Tool/reasoning segments render inside `ChatBubble.vue` via `ToolCallSegment.vue` (`components/AgentIde/assistant/`); guardrail approval is `components/common/chat/GuardrailBanner.vue`. The event-type → rendering map is in [`event-streaming-patterns`](../event-streaming-patterns/SKILL.md).

---

## Mobile Breakpoints

| Breakpoint | Used By | Behavior |
|-----------|---------|----------|
| `< 640px` (`base`) | AssistantChat.vue | One menu (`ChatDrawer`), a one-row message box with its settings in the + menu, a full-screen editor for a long draft, the capability list as a sheet |
| `< 1024px` (below `lg`) | App shell, `views/WorkspacesView.vue`, `views/AutomationsView.vue` | Sidebar is replaced by the bottom tab bar (`BottomTabs.vue`); one pane at a time; on a tablet the assistant fills the screen between the top strip and the bar, on a phone the whole screen |

Breakpoints are named (`sm | md | lg | xl | 2xl`) and come from `src/theme/breakpoints.ts`, which also feeds Tailwind's `screens` — never hardcode a pixel width. The chats move out of the sidebar below `lg`; the phone layout of the box and the sheet starts below `sm`.

---

## Common Gotchas

1. **`useResponsiveLayout` registers `onMounted`/`onUnmounted`** — It listens to one `matchMedia` query per breakpoint, scoped to the calling component and removed when it unmounts. Safe to use in multiple components simultaneously (each gets its own `breakpoint` / `isMobile` refs).

2. **Resizing past `lg`** closes the drawer: the chats are in the sidebar from there on.

3. **`Transition` requires `v-if`** — The drawer uses `v-if="drawerOpen"`. Using `v-show` with `Transition` will not animate. Always use `v-if` with `Transition`.

4. **Backdrop z-index** — Backdrop should be `z-30`, drawer `z-40`. This keeps the drawer above the backdrop.

5. **`Icon` component icons exist as SVGs in `src/assets/svg/`** — Add a new SVG file there, then reference it via `<Icon name="filename" size="..." />`. No manual registration needed for simple SVGs — the dynamic import system auto-discovers files in that directory.

6. **Never mutate `useAssistant` state directly** — Always call methods like `sendMessage()`, `loadSession()`, `newSession()`. Direct mutation of `messages` ref will be overwritten by the composable on the next state update.
