---
status: active
date: 2026-12-09
last_reviewed: 2026-12-09
related_specs: [SPEC-003, SPEC-005, SPEC-006]
related_plans: []
---

# Service review fixes: clean restart, no image leaks, lighter first load, request caps

**Status:** active — the fixes for the most important findings of the
[2026-12-09 service review](../../audits/2026-12-09-service-review.md), built in one PR (branch `service-review-fixes`).
The review's remaining findings stay in that audit as the backlog. This plan covers only what this PR fixes.

## Scope (one PR)

| Phase | Review id | Change | Test first |
|-------|-----------|--------|------------|
| 1 | S1 | **Restart runs the normal shutdown.** The Restart handler asks the app to stop with exit code 75 instead of calling `os.Exit` after a sleep. The request cancels the app's context, `boot.Serve` returns, and `App.Shutdown` runs (dispatcher stop, memory-usage flush, run-lane drain, model servers stopped, DB closed). `main` exits with the code once its defers have run. **Wipe out keeps its immediate exit on purpose:** the data folder is gone, and a graceful shutdown would flush model counts, network records and memory use back into it. | `lifecycle` unit tests (first request wins, the code is kept, the context is cancelled); handler test that Restart asks for 75; app test that a signed-in Restart ends `App.Done()` with code 75 |
| 2 | X1 | **Model answers cannot load outside images.** The markdown renderer shows a remote image as a link with its text and host. Same-origin, relative and `data:` images still render. The admin CSP gains `img-src 'self' data: blob:` as a second layer. | `renderMarkdown` tests: a remote `![x](https://h/?q=s)` becomes a link and no `<img>`; a relative image still renders. `guard` test for the header |
| 3 | P1 | **three.js leaves the entry chunk.** `canvasExport.ts` loads `sceneWorld` only when a scene is exported. | `config/entryBundle.test.ts` walks the static import graph from `main.ts` and fails if it reaches `three`; the build's entry chunk no longer holds `WebGLRenderer` |
| 4 | X2 | **Request bodies have a limit.** The 5 dispatcher JSON handlers read at most 8 MiB (`decodeDispatcherJSON`) and answer 413 above that. `/v1/chat/completions` reads its body once, at most 32 MiB, and answers 413 before any model starts. | Handler tests: an over-limit body is refused |
| 5 | S3 | **Provider error bodies have a limit.** They are read up to 64 KiB (`providers.ReadErrorBody`) in the proxy client, the OpenAI-compatible probe and the Gemini listing. | `ReadErrorBody` unit tests |

## Decisions

- **Restart goes through the context, not a signal.** `lifecycle.Exit` is a cancel function plus an exit code, owned
  by `app.New` (the one lifecycle place) and handed to the system handlers as a function. Sending SIGTERM to its own
  process would also work, but it would lose the exit code that systemd needs to relaunch the service
  (`Restart=on-failure`).
- **Remote markdown images become links, they are not blocked silently.** The user can still open one on purpose. A
  setting to "show images from the web" is a possible follow-up (review, feature 4), not part of this PR.
- **S4 (atomic run files) was dropped from this PR.** `storage.WriteAtomic` would also tighten every run folder from
  0755 to 0700, which is a permissions change outside this PR's scope. It stays in the review's backlog.
- **The dispatcher keeps its own 8 MiB limit instead of the shared `DecodeJSON`.** `DecodeJSON` also requires an exact
  `Content-Type: application/json`, and the UI's dispatcher calls were never checked against that.

## Remaining Work

- [x] Phases 1–5 built and checked (backend test/vet/race/complexity, frontend test/build/visual, harness); PR opened from `service-review-fixes`. Owner: review and merge.
- [ ] Owner: press **Restart backend** on vertex once after deploy. Check that `journalctl -u llm-proxy` shows
  "Shutting down application..." before the relaunch, and that no orphaned `llama-server` is left (`pgrep -a llama-server`).
