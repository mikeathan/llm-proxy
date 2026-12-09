---
subsystem: platform
tags: [stability, security, performance, ux, features, plan-hygiene]
result: reference
status: reference
date: 2026-12-09
last_reviewed: 2026-12-09
---

# General Service Review — stability, security, performance, UX, features (2026-12-09)

A read-only review of the whole service after v0.195.0 (#403) was merged and deployed. Nothing in the code was changed.
Every finding has a label: **verified** means the file and line were read during this review, **tracked** means an
open plan already covers it (named), and **assumption** means it was inferred and not checked.

## 1. Baseline: every check passes

| Check | Command | Result |
|-------|---------|--------|
| Backend build + vet | `cd backend && go build ./... && go vet ./...` | clean |
| Backend tests | `go test ./...` | 130 packages ok, 0 fail |
| Complexity | `go run ./tools/check-complexity/` | OK, 49 known-debt functions, no new ones |
| Frontend unit | `npm test` | 468 files, 4292 tests pass (30 s) |
| Frontend build | `npm run build` | ok; 2 Tailwind "ambiguous class" warnings; chunk-size warning |
| Visual | `npx playwright test --trace off` | 568 passed, 26 skipped (2.3 min) |
| Dependencies | `npm audit --omit=dev` | 2 low: `katex` prototype pollution (GHSA-238p-pmpm-9mq7), pulled in through `mermaid` |
| Live service (vertex) | `GET /admin/api/metrics/footprint` | 103 MB RSS, 39 MB heap, 87 goroutines, 29 open files, 10 min after deploy |

The code is in good shape. Timers and listeners are cleaned up. Rate-limit maps evict old entries. Writes are atomic
(`storage.WriteAtomic`). SQLite runs with WAL, `busy_timeout` and one connection. Model text goes through an escaping
markdown renderer. Server timeouts are set. HTTP response bodies are closed on every path. Most of what follows is
gaps at the edges, not rot in the core.

## 2. Findings, ranked

Severity: **H** = can lose data or leak data now · **M** = real defect or risk with a narrow trigger · **L** = hardening or cleanup.

**Being fixed separately:** one PR fixes S1 (Restart skipped the clean shutdown), X1 (model answers could load images
from other servers), X2 (no request body limits), P1 (three.js in the first page load) and S3 (provider error bodies read
without a limit). A second batch in the same PR fixes S2 (webhook contexts), S5 (a health route; admin-only, see below),
U1 (focus traps), U3 (restart waits for the backend), M3, M4 and the merged-handoff half of D1. That work is tracked in
[`service-review-fixes`](../PLANS/cross-cutting/service-review-fixes.md), and those findings are left out of the tables
below. The rest of this document is the backlog.

**Corrections found while fixing:** U1 said no dialog trapped focus, but `CapabilitySheet.vue` already had a trap that
the search missed. The trap is now shared by it and the other eight aria-modal dialogs. U3 said the restart button has no
confirm dialog, but it already had one, and the button is secondary, not primary. What was missing was a reload that
waits for the backend to come back, and that is now in place. A **public** `/healthz` for systemd is still open: adding a route to the
public list is a security decision for the owner. The health route that was added, `/admin/api/health`, needs
sign-in.

### Stability and bugs

| # | Sev | Finding | Evidence | Fix | Effort |
|---|-----|---------|----------|-----|--------|
| S4 | L | The run report and meta files are written in place, so a crash mid-write leaves a truncated file. Everything else uses `WriteAtomic`. | verified: `platform/rundir/rundir.go:85,93` | Use `storage.WriteAtomic`. Note that it tightens the run folder from 0755 to 0700 (`atomic.go:32-36`), so decide that on purpose. | XS |
| S5b | L | No **unauthenticated** health route for systemd or an outside monitor. `/admin/api/health` (DB ping) exists now but needs sign-in. | verified: `routes.go` | Owner decision: add `/healthz` to the public routes (no data in the body), optionally with a dispatcher-tick check and systemd `WatchdogSec`. | S |

### Security

| # | Sev | Finding | Evidence | Fix | Effort |
|---|-----|---------|----------|-----|--------|
| X3 | L | `katex` has a prototype-pollution advisory (through `mermaid`). It only applies if diagrams render math from model output. | verified: `npm audit` | Watch for a `mermaid` release that bumps `katex`. Do not run `audit fix --force`, which downgrades `mermaid` to 10.8. | — |

### Performance

| # | Sev | Finding | Evidence | Fix | Effort |
|---|-----|---------|----------|-----|--------|
| P2 | L | `/v1/chat/completions` read and copied the whole body three times (`peekModelName`, `setRequestModel`, `setSessionHeader`) and parses it as JSON twice. For a long chat that is several MB of copying on every call. | verified: `proxy_handlers.go:178-238` | Read once into a request-scoped struct and pass it to the three steps. Measure first (**tracked**: Backend Hot Paths and Leaks, Phase 0). | S |
| P3 | L | The `mermaid` dependency tree adds 4.4 MB of lazy chunks (cynefin 688 KB, core 665 KB, cytoscape 450 KB, katex 261 KB). They are lazy, so first paint is not affected, but the first diagram on a phone is slow. | verified: build output | Consider `@mermaid-js/tiny` or registering only the diagram types used. | M |

### Maintainability

| # | Sev | Finding | Evidence | Fix |
|---|-----|---------|----------|-----|
| M1 | M | The complexity debt sits in the riskiest code: `proxy.doRequest` (37), **`tools.validateFilePath` (30, the path-traversal guard)**, `playback_bridge.Stream` (29), `buildGPUProvider` (29), `enrichMetadataFromProviders` (27). By package: `core/assistant` 14, `transport/http` 7, `core/llm` 5, `core/proxy` 4, `core/tools` 4. | verified: `cx.txt` from `check-complexity` | Start with `validateFilePath`: split it into small pure predicates, each with its own table test, because a security guard should be easy to read. Then `doRequest`. |
| M2 | L | The three agent-loop files are 1.4–1.6k lines each (`assistant/session.go` 1616, `tool_exec.go` 1460, `stream.go` 1420), and `core/assistant` changed in 144 files over the last 150 commits. | verified: `wc -l`, `git log` | **tracked**: Assistant Liveness §4.3/§4.4 package extractions, Agent Improvements Phase 7. |

### Plan tracker drift (process)

| # | Sev | Finding | Evidence | Fix |
|---|-----|---------|----------|-----|
| D1b | M | `docs/PLANS/README.md` lists **116 open plans** (69 partial, 27 proposed, 14 active, 6 approved). The 11 handoffs whose work was merged now say so at the top and in their tracker rows (fixed in `service-review-fixes`). They were not deleted, because each one still lists follow-ups. | verified: `git log` | Harvest the listed follow-ups into their parent plans, then delete those handoffs (`documentation-stewardship`). Go through the 27 "proposed" plans from October and close the ones that will not happen. |

## 3. UX and UI

**Scope.** The deployed UI could not be seen signed in: the admin token authenticates API calls, but the
route guard sends a bearer-only browser to `/login`, and a passphrase sign-in was out of scope. The UX evidence is
the 22 committed screenshot baselines (`frontend/e2e/__screenshots__`), the visual suite (568 pass), and patterns in
the code.

| # | Finding | Evidence | Suggestion |
|---|---------|----------|------------|
| U2 | **Settings has two levels of tabs that overflow on a phone.** The top row clips mid-word ("Appe…") with no scroll hint, and a second row of pill tabs sits below it. Some controls apply immediately ("no save needed") while others wait for **Save settings** at the bottom of the same page. | verified: `e2e/__screenshots__/mobile/settings-storage.png` | Use a list → detail layout on phones (Settings as a menu, each section as its own page), and pick one save model per page, ideally save-on-change with a small "Saved" toast. |
| U4 | **Three "Add model" buttons on one Models screen**, with two wordings ("Add model" in the page header, "Add a model" on the provider and on each key). | verified: `e2e/__screenshots__/desktop/models-provider.png` | Keep the button in context (provider/key), drop the global one on provider views, and use one wording. |
| U5 | **Storage rows mix plain labels with raw file names** (`briefs-pool.json`, `watches.json`, `radio.db`) in the same list. | verified: `mobile/settings-storage.png` | Have each stack declare a human title for its files (the storage row already has `title`/`described`), and show the file name as secondary text. |
| U6 | **Visual baselines cover few pages.** 6 of 54 visual specs use screenshots, and the 22 baselines are mostly the design page, Models and Settings. There are none for the Dashboard, Assistant chat, Automations or Activity, which are the pages used most on a phone. | verified: `find e2e/__screenshots__`, `rg toHaveScreenshot` | Add one phone and one desktop baseline each for Dashboard, Assistant (with a streaming answer and a tool card), Automations list and Activity. |
| U7 | No skeleton while the first chat loads on a phone. P1 (three.js) is being fixed separately; the rest of the first load is about 700 KB. | **assumption**: entry size minus three.js core | Add a skeleton for the first chat paint, and measure the entry chunk after P1 lands. |

## 4. New features worth considering (none found in plans or ADRs)

1. ~~`/healthz` and a restart that waits for it~~: done in `service-review-fixes`, using the signed-in `/admin/api/health`.
   A public route is S5b.
2. **Backup and export of the data folder.** No backup or export route exists, and `storage/reset.go` only makes a backup for a wipe. A "Download backup" button (a tar of `meta/`, settings, memory DB and reminders, with secrets left out) and a matching restore would make wipes and moves between machines safe.
3. **Operations view of the service itself.** The footprint endpoint already exists. A small history of heap, goroutines and open files, plus a warning when goroutines grow steadily, would catch leaks before they cause outages. This fits **Backend Hot Paths and Leaks Phase 0 (gauges)**, so it belongs in that plan's Phase 0.
4. **Remote-image policy toggle**: "Show images from the web in answers: ask / never". This would build on the X1 fix (remote images shown as links) and make it a visible choice for the user.

Ideas that are already planned (see `docs/PLANS/README.md`, do not re-propose): Cost and Savings Ledger, Auto Model Router,
Attention Policy, Cloud Privacy Firewall, Memory Consolidation, Event-Driven Triggers, Chat → Automation.

## 5. Coverage by subsystem

| Subsystem | Depth this review | Notes |
|-----------|-------------------|-------|
| Platform (HTTP, storage, DB, shutdown) | code inspected | S4, S5b (S1, X2 and S5 are being fixed separately) |
| Inference / proxy / providers | code inspected | P2, M1 (`doRequest`, `registrar.Build`); S3 is being fixed separately |
| Communication connectors | code inspected (webhook path) | S2 is being fixed separately |
| Admin UI | code + baselines + build | U2, U4–U7 (X1, P1, U1, U3, M3 and M4 are being fixed separately) |
| Guardrails / tools | complexity only | M1 `validateFilePath` |
| Agent loop | size and churn only | M2; 6 open plans |
| Memory, automation, autonomy, MCP, network audit, newsroom, radio | tracked items only | Not inspected beyond tests passing. Their hubs list 4, 4, 7, 0, 1+ open plans. |

## 6. Suggested order

S1, X1, X2, P1, S3, S2, S5, U1, U3, M3, M4 and part of D1 are being fixed in one PR
([`service-review-fixes`](../PLANS/cross-cutting/service-review-fixes.md)). For the rest:

1. **S4** atomic run files (first decide whether run folders should be 0700, since `storage.WriteAtomic` would tighten
   them).
2. **D1b** harvest the merged handoffs and close stale proposed plans (docs only).
3. **U2** Settings on phones, **U4/U5** copy fixes (U4 changes the Models visual baselines).
4. **S5b** public health route (owner decision), then **feature 2** backup/export.
5. **M1** refactor `validateFilePath` behind table tests, then `doRequest`.
6. **P2** read the `/v1` body once into a request struct (measure first). The body is now read once and limited, but
   it is still parsed twice. **P3** smaller mermaid.
