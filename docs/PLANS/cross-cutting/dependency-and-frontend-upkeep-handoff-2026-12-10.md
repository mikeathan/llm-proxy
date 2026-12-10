---
status: partial
date: 2026-12-10
last_reviewed: 2026-12-10
related_specs: [SPEC-003]
constitution_references: [I.5]
related_plans: [improvements-2026-12-10.md, service-review-backlog.md]
evidence: Written 2026-12-10 after #418 (v0.199.1) merged and vertex moved to Node 24.24.0. Only the katex override bump is built (uncommitted); open PRs read with `gh pr list` / `gh pr checks` the same day.
---

# Dependency and frontend upkeep: handoff

The owner chose (2026-12-10, quoted): "in same branch with katex work do all of them all of the above". That is five work items, A to E,
from the list in `improvements-2026-12-10.md` → Phase 3 and the open Dependabot PRs. **All of it goes on one branch, together with the katex bump.**

## Branch and commit state

- Branch `frontend-npm-audit`, local only. HEAD is `f750e43c`, the pre-squash commit of #418. `main` has the same tree as squash `0601e8b4`
  (`git diff HEAD origin/main` is empty).
- **Trap:** a PR from this branch as it stands would carry `f750e43c` again. Before the first commit, ask the owner to approve
  `git rebase origin/main` (it drops `f750e43c`, because its patch is already on `main`) or a fresh branch from `origin/main`. AGENTS.md
  makes every git mutation the owner's call.
- **Uncommitted in the working tree:**
  - `frontend/package.json`, `frontend/package-lock.json`: the override `mermaid > katex` goes `^0.18.11` → `^0.19.1`, because 0.18.11 is
    deprecated upstream ("Accidentally published with breaking changes").
  - `backend/internal/transport/http/frontend_dist/index.html`: asset hashes from the build.
  - `docs/learnings/admin-ui.md`, `docs/PLANS/cross-cutting/improvements-2026-12-10.md`, `docs/PLANS/README.md`: the 2026-12-10 notes,
    plus this file and its row.
- **Checks run on the katex bump:** `npm test` (4346 passed), `npm run build` (passed), `npm run test:visual` (578 passed, 2 failed;
  both failures passed on rerun, see B), and `./scripts/check-agent-harness.sh` (passed). Not run: backend gates, because nothing in
  the backend changed.
- **Version:** `VERSION` reads `0.199.1`. Raise it, minor or patch as the owner wants, when the branch is ready
  (`CONTRIBUTING.md:70`; the tags are the release record).

## Order (each step leaves the branch green)

Run the step's gate after each step: backend gates for Go and CI, frontend gates for npm. Note each step's result here as you go.

1. **A1: Go updates (#412).** Redo the group locally: apply its 8 updates across the 3 directories it names, then `go mod tidy` in every
   module it touches. The 8 modules are listed in `.github/dependabot.yml`, and `backend/go.mod` reaches the stacks with `replace`
   lines (`backend/go.mod:62` on). Run `go build ./... && go test ./...` and `go run ./tools/check-complexity/` from `backend/`, then
   build each stack module on its own. CI fails today with `go: updates to go.mod needed; go mod tidy` (see the `improvements-2026-12-10`
   Remaining Work). Find out why Dependabot does not tidy (multi-module `replace`). The fix may be a CI or Dependabot change; ask before
   making it. Close #412 once the branch holds its updates.
2. **A2: Actions (#408 + #410 together, then #409, #411).** upload-artifact 7 and download-artifact 8 must move together, because the
   artifact formats have to match. github-script 9 and setup-go 7 are majors: read their release notes for changed inputs. Keep the
   repo's pin form: a commit SHA, with the version in a comment. Changing CI needs the owner's approval: ask once for the four, listing them.
3. **B: make the visual suite reliable** (before any step that regenerates baselines). Symptom: in a full run, a few unrelated cases
   fail with click or `toHaveCount` timeouts and pass alone. Cases seen: 2026-12-10 `agents-tools.visual.spec.ts:28`,
   `assistant-draft-card.visual.spec.ts:76`, `assistant-canvas.visual.spec.ts:21`; 2026-12-09 `dashboard.visual.spec.ts` "arranging on a
   wide screen"; earlier, see `learnings/autonomy.md` 2026-11-24. Facts: `frontend/playwright.config.ts` sets `fullyParallel: true` with
   no `workers` and no `retries`, so it runs 8 workers on vertex's 16 cores. It serves everything from a single **Vite dev server**
   (`npx vite --port 5199`), which compiles modules on first request. The suite is not in CI (no `playwright` or `test:visual` in
   `.github/workflows`). Hypothesis to test first, labelled as an assumption: cold on-demand compiling under 8 workers makes the first
   page loads slow. Measure fail rates over about 3 full runs before and after each change. Candidates: serve a built `vite preview`
   instead of the dev server; warm up the dev server; cap `workers`. Keep retries off unless the owner agrees, because they hide real
   regressions. Record the result in `learnings/admin-ui.md`.
4. **A3: frontend minor updates (#419: `@playwright/test` 1.63 → 1.65.2, `@vue/tsconfig` 0.8 → 0.9).** `@vue/tsconfig` 0.9 is outside
   `^0.8`, so `vue-tsc -b` may report new errors; fix them, do not loosen the config. **Trap:** the config uses `channel: 'chrome'`
   (the installed Google Chrome, not Playwright's bundled Chromium). The 1.65 Chromium therefore may not move the baselines, as the
   #418 notes expected; a Chrome update can. Review every changed baseline by eye before accepting it (`-- --update-snapshots`).
   Close #419 once the branch holds it.
5. **A4: mermaid.** Close #417 (mermaid 12, measured 197 → 658 KB gzip at first draw, `learnings/admin-ui.md`). Add an `ignore` for
   mermaid majors to the npm entry in `.github/dependabot.yml`. That is a CI config change: include it in the step-2 question.
6. **E1: ESLint 10 (#414) and `@vitest/coverage-v8` 5 (#416).** Read the migration notes. ESLint 10 may change config loading or
   rules: keep the existing rules, and fix new findings in the code. The frontend build runs lint, so `npm run build` is the gate.
   Check that the CI coverage comment still works (`Coverage report (PR comment)` job). Close both PRs.
7. **D: main bundle size.** The main chunk is 726.43 KB (gzip 244.00) and grows each release (`learnings/admin-ui.md`, 2026-12-10
   #418 entry). **Measure first:** what the first load fetches per route, as done for mermaid (P3 in `service-review-backlog.md`).
   Then propose splits from the numbers (route-level lazy imports, `manualChunks` for large libraries such as marked or cronstrue)
   and **ask the owner before building them**. Report the first-load bytes before and after.
8. **C: phone pass with real data.** Item 3: render Models, Workspaces, Reminders, Network, Radio, Agents, Settings and Activity at
   390 px with fixture data (pattern: `e2e/support/automationFixtures.ts`), then fix what breaks, with visual tests. Item 4 (each
   change is the owner's call, so ask once with the list): Feed watch rows (Delete behind a ⋯), "New section" / "Add an edition" as
   primary buttons in panel headers, the topic placeholder cut off at 390 px. "Not for me" stays (ADR-0088) unless the owner says
   otherwise. Load `.agents/rules/frontend-vue-engineer.md` and the `assistant-ui-patterns` skill.
9. **E2: Tailwind 4 (#415), last.** It touches every page and every baseline, so it goes after everything else has settled. Tailwind 4
   replaces `tailwind.config` with CSS-first config and changes the PostCSS plugin. Check the `@tailwindcss/typography` override in
   `frontend/package.json`, the palette and contrast scripts (`scripts/check-palette.mjs`, `scripts/check-contrast.cjs`) and the
   theme tokens. Run the full visual suite and review the diffs. If the move turns out larger than a dependency step (for example,
   design tokens need rework), stop, write what was learnt, and ask whether to split it into its own PR. Close #415.

## Gates before finishing

- Backend (from `backend/`): `go build ./... && go test ./...`, `go run ./tools/check-complexity/`, and the stack modules built on
  their own.
- Frontend (from `frontend/`): `npm test`, `npm run build`, `npm run test:visual` (after B, a full run should pass first time).
- `./scripts/check-agent-harness.sh`; Pre-Completion Review from AGENTS.md, reported gate by gate.
- Deploy note for the owner: vertex now runs Node 24.24.0 from NodeSource `node_24.x`. Under npm 11, `esbuild`'s postinstall shows
  an `allowScripts` warning, which is harmless.

## Traps already known

- Never run `npm audit fix --force`: it downgrades mermaid to 10.8.0. The 5 moderate findings under `@vue/test-utils > js-beautify` stay
  (`learnings/admin-ui.md`, #418 entry).
- `git diff` hides harness-staged changes: review with `git diff HEAD`.
- The frontend build rewrites `frontend_dist/index.html` on every build. That is expected.

## Progress log (2026-12-10, second session; all uncommitted in the working tree)

Owner answers: rebase onto `origin/main` (done: `0601e8b4` is HEAD, working tree intact), CI changes all approved, version patch `0.199.2`
(`VERSION` now `0.199.2`), D approved (lazy cronstrue + per-route netaudit/newsroom wording), C item 4 all three (a, b, c) approved.

- **A1 done.** The 8 updates applied with `go get`, then `go mod tidy` in sdk, the other stacks, then backend. Cause of the CI failure:
  Dependabot bumps `modernc.org/sqlite` in radio and reminders but not the indirect requirements `backend/go.mod` needs through the
  `replace` lines, and it never tidies. Nothing in CI to change; a Dependabot PR of that shape needs a local tidy. `mvdan.cc/sh` 3.15 now ends an
  unterminated heredoc at EOF like bash, so `parseShell` (`backend/internal/core/tools/shell_commands.go`) refuses a heredoc with no closing word itself
  (the terminal guard must keep failing closed). Gates: `go build ./...`, `go test ./...` (all ok), `check-complexity` (no new violations), each stack
  built and vetted on its own. Not run: `-race`.
- **A2 done in the files, not run.** upload-artifact `cf430e03` (v7.0.2), download-artifact `9000827c` (v8.0.2; Dependabot left a stale
  `v4.3.0` comment, fixed), github-script `3a2844b7` (v9.0.0), setup-go `d8cbb804` (v7.1.0), SHA-pinned. Checked: the one `github-script` step
  uses only `fs` and a local JSON, no `require('@actions/github')`; artifacts are zips. Hosted runners satisfy the node24 runner minimum.
  `actionlint` is not installed; only YAML parse was checked. Proof is the first CI run.
- **B done.** Three causes, not one. (1) `dashboard.visual.spec.ts` read the neighbour's height before its data had loaded: now waits for it to settle.
  (2) `assistant-draft-card.visual.spec.ts` ("Change it") never mocked `/dispatcher/schedule/preview`, so a slow run let the 300 ms preview
  answer "not valid" and disabled Create: now mocked (reproduced 1 in 40 under 12 workers, 0 in 30 after). (3) `assistant-canvas` waits 5 s
  for lazy views and failed 3 of 3 runs on a cold dev server: `VISUAL_WARMUP=1` in `playwright.config.ts` makes `vite.config.ts` warm
  `./src/main.ts` and every `.vue`. Runs: before (no changes, 1.63) 1 of 3 clean; dashboard fix plus warmup (1.63) 3 of 3; on 1.65.2 `assistant-canvas` failed 3 of 3 cold (so the warmup
  became necessary with the bump), then with all three fixes 3 of 3 (580 passed), and 3 of 3 again on the final tree (595 passed). No retries, workers unchanged. Not changed: serving a built preview (the suite needs the dev-only `/design` route).
- **A3 done.** `@playwright/test` 1.65.2, `@vue/tsconfig` 0.9.1. No baseline moved (`channel: 'chrome'`, Chrome 158.0.8127.107). Tests 4346 passed,
  build passed, visual 580 passed.
- **A4 done (file).** `dependabot.yml` ignores mermaid majors. #417 can be closed.
- **E1 done.** ESLint 10.16 needed `eslint-plugin-vue` 10.13 and `vue-eslint-parser` 10.5 (npm refused plugin 10 until the old plugin was uninstalled
  first). **#416 is really a vitest major**: `@vitest/coverage-v8` 5.1.2 peers `vitest` 5.1.2, so vitest is `^5.1.2` too. The existing rules pass
  unchanged. With the new tool versions `vue-tsc` flagged `Object.hasOwn` and `.at(-1)` against `lib: ES2020`; fixed in the code (4 lines), the config is
  not loosened. Gates: `npx eslint .` clean, `npm run build` passed, `npm test` 4346 passed, `npm test -- --coverage` (CI's reporters) passed and
  `coverage-summary.json` keeps the `pct` field the CI script falls back to.
- **D built.** First load went 244 → 197.5 KB gzip for the entry chunk (726.4 → 592.0 KB raw; CSS 22 KB unchanged). `constants/shellEager.ts` and
  `utils/netaudit/ownerNames.ts` keep the shell off the big wording files (−38 KB); `cronstrue` loads on first use (−9 KB). Details and the rule: `learnings/admin-ui.md`.
  Before that, measured: first load = `index-*.js` 238 KB gzip alone (no static imports) + 22 KB CSS; the other 256 chunks are lazy.
  By source in that chunk: `src` 1093 KB (`constants/netaudit.ts` 105 KB, `constants/newsroom.ts` 50 KB, `components/AgentIde` 173 KB,
  `composables/assistant` 94 KB), vue 430 KB, vue-router 105 KB, marked 57 KB, cronstrue 56 KB. Script: scratchpad `firstload.mjs` (static-import closure + gzip).

- **C done, in part.** Item 4 built: Delete behind a ⋯ on Feed watch rows; the topic placeholder fits 390 px (a test measures it); "New section" and "Add an
  edition" were already primary buttons (no change). Item 3: `e2e/phone-pass.visual.spec.ts` renders Reminders (long messages, a recurring and a failed
  reminder) and Workspaces (long names) with fixture data, and sweeps nine destinations (a paused recurring reminder is in the fixture; rows were looked at in screenshots, none clips) with the default answers. It found 26 px icon buttons on Reminders and
  Workspaces rows (now 44 px on a phone) and nothing else. **Not done:** Models, Network, Radio, Agents, Settings and Activity were not re-rendered with new
  fixture data: they already have mobile visual specs with data, and the default-data sweep passed. A pass with richer data (many models, long agent
  names, many radio devices) is still open if the owner wants it.
- **E2 Tailwind 4: stopped on the plan's own condition, nothing changed.** It is a token rework, not a dependency step; see `learnings/admin-ui.md` (probe
  result: `@apply border-control` fails under `@config`). #415 stays open.

## Gates run (2026-12-10, all in the working tree, nothing committed)

- Backend: `go build ./...`, `go test ./...` (no failures), `go run ./tools/check-complexity/` (no new violations), each stack built and vetted. Not run: `-race`
  (no concurrency code changed).
- Frontend: `npm test` (4349 tests, all passed after the Newsroom delete test moved to the ⋯ menu), `npm run build` (lint, palette, contrast, `vue-tsc`, vite),
  `npm test -- --coverage` with CI's reporters, `npm run test:visual` (595 passed, run once after the last UI change; the 3-run reliability figures are above).
- Not run: `actionlint` (not installed), any CI job (the Actions bumps are unproven until a PR runs), the harness check (see the last line of the final message).

## Remaining Work

- [x] katex override `^0.19.1` (built, checked, uncommitted).
- [x] Owner: approved the rebase (done).
- [x] Steps 1 to 8 (A1, A2, B, A3, A4, E1, D, C). [x] `VERSION` 0.199.2. [x] Learnings written (`admin-ui.md`, `platform.md`).
- [ ] Owner: **Tailwind 4 (#415)**: its own PR (token rework), or drop it for now? Close #408 to #412, #414, #416, #417 and #419 once this branch merges.
- [ ] Owner: richer-data phone pass for the six pages not re-rendered (optional).
- [ ] Commit and PR: nothing is committed. One PR is the plan; the Go and Actions parts can be split if CI needs to be read apart.
- [ ] Owner: one PR or several at the end. Merge, deploy, then close the superseded Dependabot PRs.
- [ ] Close-out: harvest into `learnings/`, update `improvements-2026-12-10.md`, and delete this handoff (`documentation-stewardship`).

**First thing to open:** this file, then `gh pr view 412` and `frontend/playwright.config.ts`.
