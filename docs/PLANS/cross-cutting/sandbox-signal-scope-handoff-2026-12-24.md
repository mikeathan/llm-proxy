---
status: partial
date: 2026-12-24
last_reviewed: 2026-12-24
related_specs: [SPEC-006, SPEC-001]
related_plans: [sandbox-lessons-from-srt]
---

# Sandbox: signal block, leftover programs and the macOS jail (handoff)

**State:** worktree `llm-proxy-sandbox-signal-scope`, branch `sandbox-signal-scope`, main merged up to `12d6f7ad`. Pushed up to `e5ac2b7a`; everything after it is **uncommitted**. No pull request. The owner said to commit only what is known to work, so a test push to run it on a Mac waits for their yes.

## Built
- A jailed command cannot signal a program outside its own jail (SPEC-006 II.7 item 7); closing a shell stops what it left running.
- macOS: every child runs under Seatbelt (item 8, ADR-0186). The host measures at start-up whether a child can read other programs' environments.
- Linux: `/etc/mime.types`, `/usr/include` and `/usr/local/go` are readable in the jail.
- Settings, Safety has rows for stopping other programs and reading their keys. The folder page says what this computer enforces, not what its system usually does.
- CI: the macOS job runs on macos-15 and macos-26 and also tests the agents' shell.

## Checks
- Uncommitted version, Linux: backend, frontend unit, visual, build, complexity, harness: pass.
- An earlier version on macos-15: all but three checks passed (`docs/learnings/guardrails.md`). **The fixes for those three have not run on a Mac.**

## Left, in order
1. The owner's yes to push test versions. Then run the CI workflow on the branch, read the log of both macOS jobs for `FAIL` and `SKIP`, and correct what the documents claim.
2. If a macOS version still lets a child read other programs' environments: the owner decides whether it goes in with the gap shown.
3. All of CI green on the final commit, then the pull request. It must name the CI change and the one word taken out of the Constitution (III.3, "macOS").
4. Open and older than this work: `process.InheritedEnv` drops only the master key names, so a model server inherits other keys of the service's environment. It matters where point 2 stays open.

## Traps
- Closing a shell holds the pool's lock. A program that ignores SIGTERM makes other shells wait up to 2 seconds.
- A program that made its own session (`setsid`) is not stopped with its shell.
- Do not test the macOS profile with reader and target in one process group: the rules do not hold there.

## Open first
`backend/internal/platform/sandbox/seatbelt.go`, then `git status` in the worktree.
