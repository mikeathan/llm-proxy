---
status: partial
date: 2026-12-24
last_reviewed: 2026-12-24
related_specs: [SPEC-006, SPEC-001]
related_plans: [sandbox-lessons-from-srt]
---

# Sandbox: signal block and leftover programs (handoff)

**State:** built in the worktree `llm-proxy-sandbox-signal-scope`, branch `sandbox-signal-scope`, based on `e2deea38`. Uncommitted, not pushed. The owner said no pull request until the change has been tried and its use is clear.

## Built
- A jailed command cannot signal a program outside its own jail (SPEC-006 1.16, II.7 item 7).
- Closing a shell stops the background programs it started (`process.StopGroup`, `ShellSession.Cleanup`).
- Settings, Safety, Sandboxing says "Blocked" or "Not blocked" for each surface, with a new row "Stopping other programs".

## Tried
A test copy with its own data and a local model: results in `docs/learnings/guardrails.md` (2026-12-24).

## Checks (2026-12-24, in the worktree)
- Passed: `go build ./...`, `go test ./...`, `go run ./tools/check-complexity/` (no new), `go test -race` on `internal/shell` and `internal/platform/...`, `go vet` for darwin on the changed packages, `npm test` (5434), `npm run build`, visual tests (969 passed, 101 skipped, 0 failed), `./scripts/check-agent-harness.sh`.
- **Not run:** on the installed service, `sudo scripts/check-sandbox-under-unit.sh` (needs root), on a kernel older than 6.12, after bringing the branch up to `main`.

## Left, in order
1. The owner decides whether it goes in. If yes: bring the branch up to the current `main` (overlap: `frontend_dist/index.html`, `frontend/src/types/admin.ts`), rebuild the frontend, run all checks again, then the pull request.
2. Older gaps, each the owner's choice. Go and C builds: a setting, no code. Grant the workspace `/usr/local/go` and `/usr/include` for reading (the grant rules accept both; the build was tried with the same read paths in the shell, not through the grant page). Serving pages with Python: one line of code, `/etc/mime.types` in `linuxSupportPaths` (a file cannot be granted). Node: needs `MemoryDenyWriteExecute` lifted in the service unit, a security trade.
3. The other steps of [the plan](sandbox-lessons-from-srt.md).

## Traps
- Closing a shell holds the pool's lock. A program that ignores SIGTERM makes other shells wait up to 2 seconds.
- A program that made its own session (`setsid`) is not stopped with its shell.
- Not tried on a real installed service: replacing the binary is the owner's step.

## Open first
`backend/internal/shell/leftovers_test.go`, then `git status` in the worktree.
