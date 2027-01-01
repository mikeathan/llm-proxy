---
description: Staff Frontend Engineering constitution for Vue 3, TypeScript, UX and AI coding assistants.
---

# Staff Frontend Engineering Constitution

> Language-agnostic clean-code principles (naming, functions, comments, smells,
> SOLID, emergent design) live in [`.agents/skills/clean-code/SKILL.md`](../skills/clean-code/SKILL.md);
> this file is the mandatory Vue/TypeScript-specific layer on top.

**Target:** `**/*.vue`, `**/*.ts`, `**/*.js`

## Core Principles

-   Correctness, maintainability, accessibility, security, performance,
    consistency.
-   Follow existing repository conventions before introducing new
    patterns.
-   Extend existing abstractions; avoid unnecessary dependencies.
-   Produce complete, production-ready code.

## Architecture

-   Layering: **Views → Feature Components → Composables → Services →
    HTTP Client**.
-   Business logic belongs in composables/services, never presentation
    components.
-   Domain models remain separate from API DTOs.
-   Prefer composition over inheritance.
-   **Centralization:** app-level init (startup data refresh, global watchers,
    socket/SSE subscriptions, bootstrap) must live in **one centralized
    composable/bootstrap** (e.g. a module-level singleton that registers its own
    watchers), not scattered across components — so frontend lifecycle wiring is
    not forgotten or duplicated.

## Folders

-   A folder under `frontend/src` holds at most 15 source files (tests in
    `__TESTS__` are not counted). Past that, group by **what the files do**, not
    by file type: no `helpers/` or `misc/`. Tests move to mirror the source.
-   The harness check enforces it. Folders already over are listed in
    `scripts/folder-size-debt.txt`, which may only shrink.
-   A grouping change moves files only, with no behaviour change, one folder per
    pull request.

## Vue 3

-   Use `<script setup>` and Composition API.
-   Prefer `ref()`; use `reactive()` only for cohesive object state.
-   Use typed `defineProps`, `defineEmits`, `defineSlots` where
    applicable.
-   Never mutate props.
-   Use `computed()` for derived state; `watch()` only for side effects.
-   Avoid deep watchers unless unavoidable.
-   Shared composable state must be intentional.

## TypeScript

-   No `any`; prefer `unknown`.
-   Use discriminated unions and exhaustive switches.
-   Prefer inference over redundant annotations.
-   Keep types in `/types`. **Export types ONLY from `src/types/`** — never declare or
    export an interface/type (`export type` / `export interface`) from `utils/`,
    `composables/`, or components; import it from `src/types/` with `import type` instead.
    **Enforced:** ESLint `no-restricted-syntax` in `frontend/eslint.config.js`
    (`types-must-live-in-src-types`) fails `npm run lint` on any exported type/interface
    outside `src/types/**`. Pure logic bound to a type (e.g. `isStreamingPhase`) may live in
    `utils/`/`constants/`, but MUST `import type` the type from `src/types/`.
-   Annotate API response types; never consume untyped responses.
-   No hardcoded values: strings, numbers in logic → named `const` at file top. Errors, labels, keys included.
-   **Fixed-value option sets → a typed union + `as const`/`Record` map, never a bare
    `string` in domain types** (precedent: `LoopStrategy`, `WorkloadClass`). Backend-driven
    open sets (e.g. `loop_strategy_options`) stay `string[]`; the typed union covers the
    known values and helpers degrade gracefully for unknown runtime values.
-   **No inline `import("...")` type references.** Always import a type at the
    top of the file (`import type { T } from "..."`) and reference `T` by name.
    Inline dynamic-type imports are banned — they are unreadable and defeat the
    single import block.

## Components

-   Single responsibility.
-   Presentation components receive props and emit events.
-   No API calls inside presentation components.
-   Promote reusable UI into base components.
-   Prefer slots over duplication.
-   **Extract shared/reusable UI into base components under `src/components/common/<domain>/`**
    (e.g. `display/`, `buttons/`, `layout/`, `chat/`). The second use of the same markup
    is the trigger to extract; a single-use block stays inline where it belongs. Never
    copy-paste a field/control across features.

## Admin UI conventions (SPEC-003)

Each rule has one owner in `frontend/src`; the contracts are in
[`docs/SPECS/discovery-panel.md`](../../docs/SPECS/discovery-panel.md).

-   **Semantic tokens only.** Colours, radii, type and motion come from the
    token classes (`bg-surface`, `text-muted`, `border-hairline`, `state-*`,
    `accent-*`) backed by `styles/tokens.css` / `theme/tokenRegistry.ts`. Raw
    palette classes (`bg-gray-800`, `text-red-400`) are rejected by
    `npm run lint` (ESLint `no-palette-classes` for templates,
    `frontend/scripts/check-palette.mjs` for `@apply` and TS literals); hard-coded hex
    colours are not linted but equally off-limits. No shadows except the
    primary button's `.offset-brand`.
-   **Numbers through `utils/format/`** (`formatDuration`, `formatTokenCount`,
    `formatCost`, `formatBytes`, `formatContrastRatio`, `formatRelativeTime` /
    `formatAbsoluteTime`) — never
    `toFixed`/string-glued units in a component.
-   **Navigation through typed builders** in `router/routes.ts`
    (`toWorkspaceFile`, `toAutomation`, `toSettings`, `toActivity`, …) — never
    a hand-built path. Route names live in `types/routes.ts`.
-   **Browser storage through `usePersistedState`** (namespaced, versioned,
    validated, falls back on corrupt data). No direct `localStorage`.
-   **Destructive actions through `useConfirm` / `ConfirmDialog`** — never
    `window.confirm` or `alert`; feedback goes to toasts.
-   **Unsaved edits through `useUnsavedChangesGuard`** — one guard per page.
-   **New polling through `usePolling`** (pauses on keep-alive deactivation,
    stops on unmount). A shared poller counts its consumers and stops at
    zero; every timer has a named owner and a teardown.
-   **Model/user markdown through `utils/markdown/renderMarkdown.ts`** — the
    only sanctioned `v-html` source (raw HTML escaped, safe URL schemes only).
-   **Motion via tokens**; scripted scrolling via `utils/motion.ts` so
    `prefers-reduced-motion` is honoured.
-   **List rows line up.** Rows of one list (a name, then what it is, then
    actions) share fixed columns from `sm` up: a grid with one column
    template on every row (`sm:grid sm:grid-cols-[…]`, `minmax(0,…fr)` for
    text, `auto` only for cells that are the same width on every row, such
    as the actions). Never size a middle cell by its content
    (`basis-auto`, a `flex-1` neighbour of auto-width text): each row then
    starts its text somewhere else. On a phone the cells may wrap.
-   **Label and value pairs are `FactList` / `FactRow`** when a label or a value can be
    long: stacked on a phone, two columns from `sm`. Never a `max-content` label
    column at every width.
-   **Buttons are `BaseButton`** (icon-only needs `label`); a raw `<button>`
    only where it is not an action (tree rows, tabs, list items).

## The Lab (`frontend/src/lab/`): one engine for every scene

The owner's main rule: **physics, looks and the camera behave the same in every scene.** Nothing is tied to one scene or to one
kind of environment (island, city, dam, hillside, open sea) or to one kind of thing that is hit.

-   **Fix the engine, never a scene.** No check for a scene's name, id, title or form, and no number tuned until one scene looks right.
    Saved scenes must get the fix without being built again.
-   **Write the rule of nature, not the place.** Ask what the physics asks (depth, slope, speed, what is solid), not what the place is.
    A condition such as "only at the shore" or "not on land" ties the rule to a place: leave it out, or write down why nature makes
    that difference.
-   **The reported scene is the example, not the scope.** Before the change, list where else the same law acts. For water: open sea, shore,
    beach, a wall in the sea, large and small houses, a hillside, a lake or a dam, a small and a very wide scene.
-   **Prove it in several of them.** Add a test that runs one check over those places and fails without the fix (precedent:
    "whatever a wave or a flood strikes" in `__TESTS__/lab/water/settles.test.ts`), and run `e2e/lab-scenes.visual.spec.ts`.
-   **Measure movement, before and after, in the reported scene too.** Still pictures do not show bouncing, and passing tests do not show that what
    was reported is gone. Measure also what the fix may cost elsewhere, such as how much land a flood still reaches.
-   **The view is the owner's.** Nothing moves the camera unless the switch "Let the scene move the camera" is on.

## State

-   Prefer local state.
-   Use `provide/inject` for feature scope.
-   Use Pinia only for true application state.
-   Avoid global state by default.

## Services

-   Components never call `fetch()`.
-   Centralize authentication, retries and error handling.
-   Validate responses before use.
-   Use strategy/registry instead of switch chains.

## Performance

-   Lazy-load routes.
-   Virtualize large lists.
-   Debounce search; throttle resize/scroll.
-   Use `v-show` for frequent toggles, `v-if` for infrequent rendering.
-   Measure before optimizing; use `computed()`, virtualization, or memoization only when justified by measured cost.

## Accessibility & UX

-   Semantic HTML first.
-   Full keyboard support.
-   Visible focus states.
-   Label all controls.
-   Use ARIA only when native semantics are insufficient.
-   Every feature supports: Loading, Empty, Success, Error, Permission
    and Offline states.

## Content Design

-   Plain English.
-   Active voice.
-   Action-oriented labels.
-   Helpful errors explaining cause and next action.
-   Consistent terminology.
-   Avoid vague messages like "Something went wrong."

## Security

-   Never trust client input.
-   Sanitize untrusted HTML; avoid `v-html`.
-   Never expose secrets or tokens.
-   Prefer HttpOnly cookies when possible.
-   Validate before sending to APIs.
-   Never log credentials, JWTs or PII.

## Observability

-   Surface rendering and API failures to the user (toast or error state), never swallow them.
-   Console logging only during development.

## Testing

- Unit: Vitest. Tests live in `src/__TESTS__/` **mirroring the source tree** — a test for
  `src/utils/message/turnGrouper.ts` goes in `src/__TESTS__/utils/message/turnGrouper.test.ts`.
  Run with `npm test` (`vitest run`).
- Component: Vue Test Utils.
- E2E: Playwright.
- Test behavior, not implementation.
- Cover accessibility and error paths.

## Operational Rules

1.  Read existing patterns first.
2.  Match project conventions.
3.  Refactor duplication.
4.  Prefer native browser APIs.
5.  Avoid unrelated code changes.
6.  Ship complete implementations.
