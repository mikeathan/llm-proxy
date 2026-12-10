---
status: active
date: 2026-12-10
last_reviewed: 2026-12-10
related_specs: [SPEC-003, SPEC-013]
related_plans: [service-review-backlog]
---

# Improvements of 2026-12-10: vulnerability scans in CI, a quieter Newsroom on a phone, and what comes next

**Status:** active. The owner asked on 2026-12-10, after #406 merged and deployed, for three things: the next improvement tasks;
a grype scan in CI, plus anything that goes well with it; and phone views that are less noisy and line up, naming the Newsroom
feed, the briefs and a story's row of action buttons. Phases 1 and 2 are built on `main`'s working tree and not committed (git
belongs to the owner). The owner then approved the dependency bump and Dependabot, and after that the `mcp-go` v1 upgrade
(2026-12-10: "yes", twice): phase 1b. Phase 3 is what comes next, in order.

## Phase 1: vulnerability scans (built, ADR-0131)

| Change | Check |
|--------|-------|
| `.github/workflows/security.yml`: **grype 0.122.1** over every lockfile (pinned and checked against its sha256, database cached by day; table in the job summary; JSON and CycloneDX as artifacts) and **govulncheck v1.10.0** over each of the 8 Go modules (`GOWORK=off`, the toolchain from each `go.mod`). Runs on PRs, Mondays 05:17 UTC and on demand. `.grype.yaml` holds the excludes and the ignore list (each entry with a reason). | Run locally against a clean `git archive` of e60785a3: report-only exits 0, `--fail-on high` exits 2, all three outputs written, an ignore rule removes its matches. YAML parses. The workflow itself has **not** run on GitHub yet. |
| One switch per scan: `ENFORCE_GRYPE` and `ENFORCE_GOVULNCHECK`. Both started report-only, because the baseline was red (below). | — |
| grype and its database are installed under `$RUNNER_TEMP`, not in the checkout. | In the scanned folder, grype reported 3 findings in its own binary (one high). The job's own `run:` scripts were run locally with a stand-in `RUNNER_TEMP` and `GITHUB_ENV`: 35 matches, 0 from a grype binary. |

**Baseline (2026-12-10, e60785a3).** Reports what was found; nothing was changed.

- **grype:** 35 matches, every one with a fix (8 critical, 15 high). All but five are `golang.org/x/crypto v0.29.0` (backend, a
  direct dependency; fixed by v0.56.0). The rest are `golang.org/x/mod v0.33.0` (backend, radio, reminders; 0.40.0) and
  `github.com/buger/jsonparser v1.1.1` (backend, agents; 1.1.2, through `mcp-go` → `invopop/jsonschema`). There are no npm findings.
- **govulncheck, backend:** reaches 37: **28 in the Go 1.26.2 standard library** (fixed by 1.26.11; the first report said 1.26.9,
  a string-sort mistake, see phase 1b), 8 in `x/crypto`
  (through `internal/platform/routerssh`: `ssh.NewClientConn`, `Session.Run`), and 1 in `mark3labs/mcp-go` (fixed only in a
  pseudo-version so far, `v1.5.1-0.20261109144041-2f5b9637ea84`).
- **govulncheck, stacks:** standard library only, except agents: sdk 8, reminders 8, example 8, radio 8, newsroom 10, network 16, and
  agents 21 (one of them in a module).

## Phase 1b: the bump and Dependabot (built, owner-approved 2026-12-10)

| Change | Check |
|--------|-------|
| **Go 1.26.12** in all 8 `go.mod` files (AGENTS.md and the README badge too). The owner approved 1.26.9, but that rested on my wrong claim: the rescan at 1.26.9 still showed GO-2026-6809 (`crypto/x509`, fixed in 1.26.10) and GO-2026-6859 (`net/http`, 1.26.11). 1.26.12 is the newest 1.26 patch, the same kind of change. | govulncheck after: example, network, newsroom, radio, reminders and sdk clean |
| `golang.org/x/crypto` v0.29.0 → **v0.56.0** (backend); `golang.org/x/mod` → v0.40.0 (backend, radio, reminders); `buger/jsonparser` → v1.1.2 (backend, agents); `go mod tidy` pulled `x/sync` v0.22.0 and `x/tools` v0.49.0 forward. | backend `go build`, `go vet`, `go test ./...` (133 packages ok), complexity gate OK; `routerssh` and `auth` also with `-race`; every stack module `go build`, `go vet`, `go test` with `GOWORK=off` |
| **`ENFORCE_GRYPE: "true"`**: grype is down from 35 matches to 4, none high or critical, and passes `--fail-on high`. Every run fails on a new high or critical advisory, including the weekly one (which settles the old item 3 for lockfiles). | grype over an export of the working tree: exit 0 |
| **`mark3labs/mcp-go` v0.43.2 → v1.8.0** (backend, agents), fixing **GO-2026-6911** (SSRF and credential leak through unchecked redirects and the SSE endpoint origin). New indirect deps: `google/jsonschema-go`, `santhosh-tekuri/jsonschema/v6`, `golang.org/x/text`; agents pinned to `x/text` v0.41.0, because v1.8.0 alone picks v0.14.0 (two high advisories). v1's typed errors broke two `mcpclient` behaviours (a 401 read as unreachable; the old-transport fallback never tried): `statusOf` and `legacyCandidate` read the types now. `server.NewTestServer` moved to `server/servertest`. | Red first: `TestClassify_ReadsTheV1TransportErrors`, then new `TestPool_AForbiddenSignInIsSaidAsForbiddenAfterTheOldTransportIsTried`; the two pool tests that failed after the upgrade pass. Agents `go test -race ./...`, backend `go test ./...` (133 ok), complexity OK, `internal/app` MCP tests with `-race`. |
| **`ENFORCE_GOVULNCHECK: "true"`**: govulncheck finds nothing in any of the 8 modules; grype is down to 2 matches (`katex` low, an `x/crypto` advisory without a severity) and passes `--fail-on high`. | both scans in enforcing mode over an export of the working tree |
| **`.github/dependabot.yml`**: weekly (Monday 05:47 UTC) for `gomod` (8 directories), `npm` (frontend), `github-actions`; minor and patch grouped per ecosystem, majors on their own. | not run on GitHub yet |

## Phase 1c: frontend `npm audit` (built 2026-12-10, after #407 merged; uncommitted)

The owner asked for the frontend packages to be updated with `npm audit` once #407 was deployed. Before: 10 findings (2 low,
8 moderate), none high, so grype had passed them. After: 5 moderate, all unreachable. Reasons and drop conditions are in
`learnings/admin-ui.md` (2026-12-10).

| Change | Check |
|--------|-------|
| `npm audit fix` plus `npm update` within the existing ranges: vue 3.5.47, vue-router 4.6.5, marked 18.4.1, cronstrue 3.67.0, vite 7.3.8, @vitejs/plugin-vue 6.1.1, @vue/test-utils 2.6.0, vue-tsc 3.4.1, vite-svg-loader 5.1.3, autoprefixer, postcss, typescript-eslint, @types/node. This is Dependabot #413 without `@playwright/test` 1.65 (a new Chromium can move all visual baselines; it gets a change of its own) and without `@vue/tsconfig` 0.9 (outside `^0.8`). | `npm test` 4346 passed (same as the baseline); `npm run build` passed; `npm run test:visual` 580 passed, 28 skipped |
| `overrides`: `mermaid > katex ^0.18.11` (reachable from a sequence diagram's `$$…$$`) and `svgo > css-select ^7, css-what ^8.1` (build-time icons only). | new visual test "a diagram with a math label draws through KaTeX" (desktop + mobile); `npm ls --all` exits 0; katex chunk 261.31 → 261.85 KB |
| Left: glob, minimatch, editorconfig under `@vue/test-utils > js-beautify`. test-utils bundles the code it uses, and those load only from the js-beautify CLI. Overriding them left an `invalid` tree. | grype 0.122.1 over `frontend/`: no vulnerabilities |

Side effect: the main chunk grew 702.17 → 726.43 KB (gzip 236.27 → 244.00), mostly marked, cronstrue and Vue. This bears on item 5 below.
`js-beautify` 2 pulls `abbrev` 5, which wants Node ≥22. That is only an `EBADENGINE` warning on a Node 20 machine; CI uses Node 24.

## Phase 2: the Newsroom on a phone (built)

Measured first at 390 px with invented data shaped like the server's (Playwright, full-page screenshots), then fixed. Each change
applies on a phone only (`max-sm:` / `sm:hidden`) unless noted.

| Change | Test first |
|--------|-----------|
| **`OverflowMenu`** (`components/common/buttons/`): one ⋯ button with a list of items. It is a popover from `sm` up and a bottom sheet on a phone, with 44 px targets, and draws nothing when no item applies. `NewsroomBriefMenu` now uses it (its second use). | `OverflowMenu.component.test.ts`; the existing `NewsroomBriefMenu` test unchanged and green |
| **Feed toolbar:** Mark all read, Select, Clear read and Clear all sit behind one ⋯ beside the period, and the unread switch has its own line. Before, a row of four words wrapped onto a third line. | `Newsroom.component.test.ts` (menu items and what each does); visual: ⋯ on the period's line, 44 px target |
| **Watch chips** are one line that scrolls sideways inside itself, where three watches used to make two rows of 44 px boxes. | the feed visual test (no sideways page scroll) |
| **"Not for me"** lines up with the headline at every width (`-ml-2.5`, the button's own padding). It stays in words on every alert (ADR-0088; `learnings/autonomy.md` 2026-11-25). | visual: the word starts within 2 px of the headline |
| **A brief story's three actions** (More like this, Less like this, Follow this story) are one ⋯ at the end of its "Reported by" line. That line is not a link, so a tap cannot open the headline. Before, the actions were a 44 px row of words under every story. | `NewsroomEdition.component.test.ts`; visual: tap area, menu → tune and follow |
| **Following → Feed watches:** New watch shows only its + on a phone (its words stay its accessible name), so "Open the feed →" stays on the same line. | visual: the switch and the link share a line |
| **Automations header:** Monitor shows only its icon on a phone, and both actions are 44 px, so the title and actions fit on one line. | `automations-phone.png` baseline updated (the only snapshot changed) |
| **Fixed: phone sheets slid under the bottom tabs.** `PopoverPanel` was z-30, the same layer as the tabs and earlier in the DOM, so the last items of a sheet opened from the page could not be tapped. This includes the brief's ⋯, which shipped this way. The sheet and its scrim are now z-40, the layer of the app's other bottom sheets. | found by the visual test of the story menu (the tabs took the tap); green after |

## Phase 3: what comes next (in order)

1. **Live check on vertex after deploy:** each configured MCP server still connects (Agents → Tools). v1 now refuses a redirect
   or SSE endpoint on another origin; a server that relied on one shows "can't reach the server" and needs its real address.
2. **Watch the first Security run on GitHub**: check the job time (expect under 2 minutes for grype once the database is
   cached), that the summary reads well, the artifacts, and the first Dependabot PRs.
3. **Phone views not yet checked with real data.** The audit used empty answers for Models, Workspaces, Reminders, Network,
   Radio, Agents, Settings and Activity, so "looks fine" there is not evidence. Next: render each with a fixture such as
   `e2e/support/automationFixtures.ts` and repeat the 390 px pass.
   **Partly done (upkeep branch, uncommitted):** Reminders and Workspaces rendered with fixture data (icon buttons were 26 px, now 44 px on a phone), a nine-page
   default-data sweep added; Models, Network, Radio, Agents, Settings and Activity not re-rendered with richer data. See the handoff.
4. **Smaller phone noise seen but left alone** (each a small change, but the owner may like it as it is):
   - Following → Feed watches: each watch row has three bordered buttons (Check now, Edit, red Delete). Delete could move behind a ⋯. **Done (uncommitted).**
   - Following → In your brief: "New section" and "Add an edition" are the page's loudest (primary) buttons, inside panel headers. **Already primary; unchanged (owner to say whether "louder" was the complaint).**
   - The topic row's "Add a topic to News, such as Greece" placeholder is cut off at 390 px. **Done (uncommitted).**
   - Every alert spends a 44 px line on "Not for me". It stays by ADR-0088; whether that cost is still right is the owner's call.
5. **The main bundle is 702 KB minified (236 KB gzip)**, over Vite's 500 KB warning on every build. Measure what the first load
   fetches before splitting, as for mermaid (`learnings/admin-ui.md`, P3 in `service-review-backlog`).

## Handoff

- **Branch and commit state:** everything is on `main`'s working tree, uncommitted and unpushed. The frontend build also rewrote
  `backend/internal/transport/http/frontend_dist/index.html` (asset hashes, as in every PR). One visual baseline changed on
  purpose: `frontend/e2e/__screenshots__/mobile/automations-phone.png`.
- **Checks run (2026-12-10):** `npm test` (4346 passed), `npm run build` (lint, palette and contrast, vue-tsc, vite), and
  `npm run test:visual` (578 passed; the baseline before the change was 564/564). The newsroom spec was rerun after the last edit
  (22 passed). `./scripts/check-agent-harness.sh` passed. grype was run locally, and so were the workflow's own scripts.
- **Checks run after the bump:** see phase 1b (Go build, vet, tests and complexity for the backend, the 7 stack modules on their own).
- **Checks not run:** the Security workflow and Dependabot on GitHub (neither has run); actionlint (an unpinned download was declined
  in-session); `-race` over the whole backend (only `routerssh` and `auth`, the packages on `x/crypto`); a live check on vertex. Its
  build fetches Go 1.26.12 by itself (GOTOOLCHAIN auto, as it already did for 1.26.2), so it needs network once.
- **Traps found:** see `learnings/admin-ui.md` and `learnings/platform.md` (2026-12-10): phone sheets under the bottom tabs;
  shared `.header-link` heights reaching other pages; grype scanning its own binary; an empty `GRYPE_DB_CACHE_DIR` reads as a
  gate failure; Go versions compared as strings (`v1.26.9` > `v1.26.11`).
- **First thing to open:** `.github/workflows/security.yml` (the two `ENFORCE_*` lines), then `stacks/agents/mcpclient/conn.go`
  (`statusOf`, `legacyCandidate`) for the mcp-go v1 change.

## Remaining Work

- [x] Phases 1, 1b and 2 merged in #407 (v0.199.0) and deployed, as the owner reported on 2026-12-10.
- [x] Phase 1c merged in #418 (v0.199.1) and deployed; vertex moved to Node 24 on 2026-12-10. Dependabot #419 now carries the
  leftover `@playwright/test` 1.65 and `@vue/tsconfig` 0.9.
- [x] katex override `^0.19.1` merged in #420 (v0.199.2) with the Go, Actions, ESLint 10, vitest 5 and Playwright 1.65 updates, the visual-suite fixes, and the first-load cut 244 → 197.5 KB gzip (`learnings/admin-ui.md`, `learnings/platform.md`).
- [x] ADR-0131 `accepted` (2026-12-10).
- [x] The bump and Dependabot, approved 2026-12-10 (phase 1b); grype enforces.
- [x] The `mcp-go` v1 upgrade, approved 2026-12-10; both scans enforce.
- [ ] Owner, after deploy: the MCP live check (item 1).
- [x] After the merge: read the first Security runs and the first Dependabot PRs (item 2, 2026-12-10). Dependabot opened #408–#417.
  grype took 1m36s on a PR run. Every scan passed except on **#412** (the Go group). Its backend build fails with
  `go: updates to go.mod needed; go mod tidy`, so govulncheck exits 1, which means the scan failed, not that it found anything.
  Dependabot did not tidy across this multi-module layout, and this may recur on every weekly Go group PR.
- [ ] Next (owner's call, each its own change): the #412 bumps done locally with `go mod tidy` and the backend gates; #408 and #410
  together (upload and download artifact majors must match); `@playwright/test` 1.65 with a baseline review. **Close #417 (mermaid 12)**
  for the P3 measurement (`learnings/admin-ui.md`: 197 → 658 KB gzip at first draw), and add a Dependabot `ignore` for mermaid
  majors (a CI config change, so ask first). The majors #414–#416 (eslint 10, Tailwind 4, coverage-v8 5) are the owner's call.
- [ ] Left from the upkeep work (owner's call): **Tailwind 4 (#415)** is a token rework, not a dependency step (`learnings/admin-ui.md`): its own PR, or a Dependabot `ignore` for majors like mermaid's; the richer-data phone pass for Models, Network, Radio, Agents, Settings and Activity (item 3, optional).
- [x] Items 4 and 5 built in #420; item 3 done for Reminders and Workspaces.
- [x] Dependabot: #408, #410, #412, #417, #421, #423 and #422 are merged or closed. **#415 (Tailwind 4) closed 2026-12-10** (its Frontend job fails: the PostCSS plugin moved to
  `@tailwindcss/postcss`, then the per-property colour maps of `theme/tailwindTokens.ts` go; `docs/learnings/admin-ui.md`), and `dependabot.yml` ignores `tailwindcss` majors like mermaid's.
  Tailwind 4 stays a token rework on its own branch, if the owner wants it.
- [x] v0.200.1 (branch `claude/agents-desktop-rail-*`, PR open): Settings → Agents and Agents → Tools → HTTP sources open one item beside the rail on a desktop (SPEC-003 2.124);
  a light phone pass over Models, Radio, Network and the Settings and Activity specs found nothing to change (item 3 above: those pages with *richer fixture data* still not re-rendered one by one).
- [ ] Owner: "Not for me" on every alert stays (ADR-0088, no new evidence); the Workspaces files page keeps its empty editor message (a file tree beside an editor is the usual shape).
- [ ] Owner, on vertex: the sender-check log line, MCP servers connect, a backup restore, `WatchdogUSec`, and the Reminders old-table check.
- [x] Dependabot noise (#430): the first run opened 11 PRs at once, and a config change reran it and opened #426 to #429 (majors: actions/cache, vite 8, vue-router 5, @types/node 26). `dependabot.yml` now ignores
  majors of vite, vue-router and @types/node (with mermaid and tailwindcss), and groups every GitHub Actions update, major ones too, into one PR. Close #426 to #429; #426 also failed CI.
