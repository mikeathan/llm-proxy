---
status: active
date: 2026-12-09
last_reviewed: 2026-12-09
related_specs: [SPEC-003, SPEC-005]
related_plans: [service-review-fixes, backend-hot-paths-and-leak-hardening]
---

# Service review backlog: the items that need no owner decision

**Status:** active. These are the backlog items from the [2026-12-09 service review](../../audits/2026-12-09-service-review.md)
that the owner asked to have done without further decisions (2026-12-09: "do all the ones that don't need my decision").
Items that need a decision stay in the audit: S4 (0700 run folders), U2 (save model), the
backup feature, the remote-image toggle, and closing proposed plans (D1b second half).

## Scope

| Phase | Review id | Change | Test first |
|-------|-----------|--------|------------|
| 1 | M1 | **`validateFilePath` split into small predicates.** The path-traversal guard is read as a list of named checks, each with a table test. Behaviour and error text are unchanged. Then `proxy.doRequest` (done: `upstreamRetry`), after its two untested invariants were pinned. | Characterization table test of the current guard, written and green before the split |
| 2 | P2 | **`/v1` body read once.** Measured first: 27 ms and 21.6 MB per call for a 1.6 MB chat. The body is passed as bytes (`bodyModel`, `withModel`, `setSessionHeader`), a body that already names the provider's id is untouched, and the rewrite keeps the raw values (`composeObject`): 20 ms and 9.9 MB. | `BenchmarkInferenceBodySteps`, `TestWithModel` |
| 3 | U4 | **One Add a model, in the page head on every pane, starting from the provider on screen** (and its only key); the pane's header button removed; per-key buttons only with two keys or more. A first version only hid the head button on provider panes: that left two buttons there and made the head button come and go, so it was redone after the owner questioned it. | `Models.component.test.ts` (one button, stable on every pane, disabled with no key, per-key with two keys) |
| 4 | U5 | **Storage rows show a readable title**, the file name second. | Storage row test |
| 5 | U7 | **Skeleton while the first chat loads.** | e2e: `assistant.visual.spec.ts` holds `/state` back and expects the placeholder |
| 7 | S5b | **systemd watchdog instead of a public health route** (owner's choice, 2026-12-09). `platform/sdnotify` sends READY once the service answers, a ping every third of `WatchdogSec` while the database answers and `GET /admin/` is served in process, STOPPING at shutdown; `boot.startWatchdog` in `Serve`; the unit sets `Type=notify`, `NotifyAccess=main`, `WatchdogSec=60`. | `sdnotify_test.go`, `watchdog_test.go`; the real binary under a fake socket and under a systemd user unit, frozen with SIGSTOP: killed on `Watchdog timeout` and restarted |
| 6 | U6 | **Visual baselines for Dashboard, Assistant, Automations and Activity** (desktop and phone), added last so they are generated once. | The baselines themselves (`activity.visual.spec.ts` is new) |

**Not built, reported instead:** P3 (smaller mermaid) would swap `mermaid` 11 for `@mermaid-js/tiny` 12, a dependency
change that needs the owner (AGENTS.md: heavy dependencies are ask-first).

## Remaining Work

- [x] Phases 1–6 built. Checks run: backend `go vet ./...`, `go test ./...` (131 packages), `-race` on `core/proxy`, `check-complexity` (47 baseline, 2 removed); stacks `go test` in sdk, newsroom, agents, reminders, network, radio; frontend `npm test` (4318), `npm run build`, `npm run test:visual` twice (573 passed; one load flake, see learnings/admin-ui.md); harness check.
- [ ] Owner: review, then branch, commit and PR (git is the owner's; the work is uncommitted on `main`).
- [ ] Not done, needs no decision: D1b first half (copy the follow-ups of the 11 merged handoffs into their parent plans, then delete the handoffs, `documentation-stewardship`). Left for its own docs-only change.
- [ ] Owner, after deploy on vertex: re-run the installer (or copy `docs/services/llm-proxy.service` and `sudo systemctl daemon-reload`), restart, and check `systemctl show llm-proxy -p WatchdogUSec -p Type` reads `60s` / `notify` and the service is `active (running)`.
- [ ] Owner decision, still in the audit: P3 (swap `mermaid` for `@mermaid-js/tiny` 12), S4, U2, the backup feature, the remote-image setting, closing proposed plans.
