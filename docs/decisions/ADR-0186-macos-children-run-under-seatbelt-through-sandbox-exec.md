---
id: ADR-0186
title: macOS children run under Seatbelt, through sandbox-exec
status: proposed
date: 2026-12-24
subsystems: [guardrails, platform]
supersedes:
superseded_by:
---

# ADR-0186: macOS children run under Seatbelt, through sandbox-exec

## Context
On macOS a command an agent ran had no jail: it could read the owner's files, stop any program and use the network when it was told not to. Plan D4 (`PLANS/ARCHIVE/cross-cutting/agent-os-sandboxing.md`) relied on a separate user for the service and ruled out `sandbox-exec` as deprecated; ADR-0094 deferred a macOS file sandbox to its own decision. On 2026-12-24 the owner asked for the sandbox on macOS and Linux, "not needing any special setup and configuration".

## Decision
We will run every child on macOS under a Seatbelt profile that refuses by default, applied by `/usr/bin/sandbox-exec`. The existing runner caps the file size and becomes `sandbox-exec`, so the process id, the process group and failing closed stay as on Linux. It is on by default, with the same switch. What the host enforces is measured at start-up, not read from the macOS version.

## Consequences
- One conformance suite checks both systems; the macOS job in CI runs it on two macOS versions.
- Apple may remove `sandbox-exec` or change what a rule covers. The self-test then reports no jail, and guarded programs do not start: visible, never silent.
- Programs that make a sandbox of their own do not start inside it, nor do setuid programs such as `ps`; testssl.sh gets a small replacement for it.
- With only Xcode installed, `git`, `cc` and `python3` from `/usr/bin` print a line about a cache file they may not write. Letting a child write it would let it choose the tools the owner's own shell runs.
- macOS sets no memory cap, so scripted sources stay unavailable there.

## Alternatives considered
- **The C call `sandbox_init`**: deprecated in the same way, and it needs cgo.
- **A separate macOS user only**: stronger against other programs of the owner, but it needs an install as administrator. It stays the advice for a server.
- **A container or virtual machine**: an install, and slow on the owner's folders.
- **A profile that allows by default**: a list of refusals misses what nobody thought of; one such sandbox was escaped through a mounted folder and Launch Services in 2026.

## Links
- SPEC-006 II.7 item 8; `backend/internal/platform/sandbox/seatbelt.go`; `docs/learnings/guardrails.md` (2026-12-24)
