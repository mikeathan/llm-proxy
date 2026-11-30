---
id: ADR-0094
title: The assistant may touch the workspace and the folders the owner grants, and nothing else
status: accepted
date: 2026-11-30
subsystems: [guardrails, platform]
supersedes:
superseded_by:
---

# ADR-0094: The assistant may touch the workspace and the folders the owner grants, and nothing else

## Context
CONSTITUTION III.3 says file access for agents is "strictly jailed to the assigned workspace directory". The code already allows more: `FileSystem.AllowedPaths` (file tools, `toolregistry/registry.go:392-402`) and `Terminal.AllowedExternalPaths` (terminal, `tools/terminal.go:207,468`) are **two separate lists**, so the two tools can disagree about a folder. "Allow and remember" adds any path the model asked for to `AllowedPaths` (`guardrails/remember.go:156`) with no passphrase and no check that the path is sane: `IsSecurePath` accepts any root it is given, even `/` (`tools/security.go:80`). `ReadOnly` is one flag for the whole file tool, not per folder. The law and the code disagree, and the owner wants to see and grant folders from the assistant screen (Feature Builder Tier A, decisions G1 and G2).

The macOS probe of 2026-11-30 (`feature-builder-tier-a-design.md`, A1 (d)) shows what a list can promise. With the shipped defaults, the terminal validator refuses a literal path outside the allowed roots but **not a path built at run time** (`cat $(cat p.txt)`, `python3 -c`, a script file): those read a file outside the workspace. Linux confines the shells with Landlock; macOS has no file jail (`sandbox-and-egress-residuals.md` S10a). Removing `bash`, `sh` and `python3` would not close this, and the owner chose to keep them and say so plainly.

## Decision
We will amend III.3 to: **the workspace, plus folders the owner has granted; never the system root, the home folder itself, the service's own data, settings and secrets, or the places that hold keys.** Concretely:

1. **One list.** A workspace's granted folders are one list, `[{path, mode}]` with `mode` `read` or `write`, read by the file tools and the terminal alike. `FileSystem.AllowedPaths` and `Terminal.AllowedExternalPaths` stop being separate sources (no compatibility shim; existing entries move once, at load, see Open questions). The workspace itself is always granted and is not listed.
2. **Read-only by default.** A new grant is `read` unless the owner chooses `write`. The global `ReadOnly` flag stays as a ceiling.
3. **Fixed exclusions, in code, not config.** A grant is refused, and a path under an excluded place is refused even inside a granted folder, for: the filesystem root and the home folder itself; the service's data, settings and secrets folders (`LLM_PROXY_HOME`, the XDG paths, `master.key`, `secrets.json`); `~/.ssh`, `~/.gnupg`, `~/.aws`, the macOS Keychains folder and the platform's equivalents; and everything the shared `blocked_filenames` list names (ADR-0008). The check canonicalises symlinks first (`resolveCanonical`), so a link into an excluded place does not pass.
4. **Only the owner widens, by a button the model cannot press.** Adding a folder, changing `read` to `write` or granting a larger folder is a signed-in UI action with a preview of exactly what changes, and it needs the passphrase step-up (G2). "Allow and remember" for a path goes through the same plan and the same step-up and the same exclusions; it no longer saves a bare path. Narrowing (removing a folder, `write` to `read`) may be done from chat and needs no step-up. A test proves that no tool call can add, widen or re-mode a grant.
5. **Say what is enforced.** The can/cannot page and the grant preview state, per platform, what the list is. **Corrected 2026-11-30 (code read):** the Landlock profile is built from the workspace, the toolchain and support paths only (`platform/sandbox/profile.go`); `AllowedExternalPaths` never reaches it. So today a granted folder is read by the parser and the file tools, and a shell child on Linux is still kept out of it by the kernel. Built the same day: a `read` grant is a read-only Landlock rule and a `write` grant a read-write rule (`WorkspaceView.ReadPaths`/`WritePaths`), and a pooled shell is replaced when a grant changes (checked by compiling and vetting for Linux, not yet run on a Linux kernel). The intended text: on Linux the same list is the Landlock wall for the shells; on macOS it is a rule the parser applies to **literal paths** and a command that builds a path at run time is not stopped. We will not describe a macOS grant as a jail. `bash`, `sh` and `python3` stay in the default allow-list (G5, decided 2026-11-30); a macOS file sandbox is a separate piece of work and, if it is built, a new ADR.

## Consequences
- The file tools and the terminal agree on every path (tested on one table of paths).
- III.3's "strictly jailed" becomes true for what the code can enforce and honest about what it cannot; the amendment text is in `CONSTITUTION.md` and is in force only when the owner merges the pull request that carries it.
- A grant on macOS is weaker than it looks: a prompt-injected run with terminal access can still read outside the list. The exclusions list and `blocked_filenames` catch only literal names. This is accepted and stated, not hidden.
- "Allow and remember" for a path becomes a step-up action, which is slower for the owner. That is the price of closing today's passphrase-free widening.
- A grant of a very large folder (a home subfolder with projects and keys) is possible; the preview shows the folder and the mode and the exclusions still apply.

## Alternatives considered
- **Leave two lists and document them** — keeps the disagreement and the passphrase-free widening.
- **Remove `bash`, `sh`, `python3` for chats with grants (G5)** — does not close the macOS escape (`cat $(...)` still works) and breaks the smoke-test and conformance playbooks; it would only make the list look safer than it is.
- **A macOS file sandbox now (seatbelt)** — the only real fix on macOS, but large and untested here; deferred to its own decision.
- **Keep III.3 as written and forbid grants** — fails the owner's need to point the assistant at a project folder.

## Owner's answers (2026-11-30: "do your recommendations")
1. **Existing entries** in `FileSystem.AllowedPaths` and `Terminal.AllowedExternalPaths` move once, at load, into the new list: `read` for a workspace whose file tools were read-only, `write` otherwise. The owner sees one notice listing them and may change each. An entry that is now excluded (for example `/` or the home folder) is dropped and named in the notice.
2. **The home folder itself is always excluded**, with no override. A subfolder of it may be granted.

## Links
- [`PLANS/cross-cutting/feature-builder-tier-a-design.md`](../PLANS/cross-cutting/feature-builder-tier-a-design.md) (A1 (d) probe table, A4, G1, G2, G5)
- ADR-0008 (the shared blocked list), `SPECS/guardrails.md`, `CONSTITUTION.md` III.3
