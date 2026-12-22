---
status: partial
date: 2026-12-22
last_reviewed: 2026-12-22
related_specs: [SPEC-003, SPEC-005]
related_plans: []
evidence: Branch feat/find-models-hugging-face; the decision and what was tried are in ADR-0164 and ADR-0165, and in docs/learnings/orchestrator.md and platform.md (2026-12-22 entries).
---

# Hugging Face models, local model settings and the installer: handoff

**Status: partial.** Built on branch `feat/find-models-hugging-face` (pull request 515, pushed, on top of `main` `fc8cf527`). What is left waits on the owner.

## Built

- Search, model details and downloads, with an account only for models with terms; a filter for models that need none (ADR-0164, accepted).
- A local model's arguments and the engine's default ones as fields that know the installed `llama-server`.
- Saved keys that cannot be read are never overwritten (ADR-0165).
- `setup.sh update` that checks first, waits until the service answers and puts the previous version back when it does not.
- CI: a Go build cache saved from `main`, the race job in two parts, the installer run for real on a virtual machine.

## Not tried

- **A valid access token.** None was available: connecting, a model whose terms are accepted, and one whose terms are not are covered by tests with a stand-in for the hub only.
- **The folder access step (`setup.sh access`) as root.** The ACLs and the drop-in are tested on a scratch folder; CI's real install does not include it.
- **The shared build cache across pull requests.** It exists only after the first run on `main`.

## Left, in order

1. Owner: merge, then on the server get the new `main` and run `sudo ./setup.sh update`.
2. Owner: `sudo ./setup.sh access`, answer yes to saving models and to the restart. Until then Find models searches but cannot download, and says so.
3. Owner: open the saved local models once. Those with `--mlock`, `--no-mmap` or quoted values are marked, each with a button that replaces what the installed `llama-server` refuses.
4. Owner: decide ADR-0166 (where the master key lives). It changes Constitution III.6 and is not built.
5. Look at the first `Go build cache` run on `main` and at the next pull request's CI time, then delete this file.

## First file to open

`docs/decisions/ADR-0166-where-the-master-key-lives.md`.
