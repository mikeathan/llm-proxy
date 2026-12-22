---
status: partial
date: 2026-12-22
last_reviewed: 2026-12-22
related_specs: [SPEC-003, SPEC-005]
related_plans: []
evidence: Branch feat/find-models-hugging-face; the decision and what was tried are in ADR-0164 and docs/learnings/orchestrator.md (2026-12-22 entries).
---

# Hugging Face models and the installer: handoff

**Status: partial.** Built on branch `feat/find-models-hugging-face`, one pull request on top of `main` (`fc8cf527`). What is left waits on the owner.

## Built

- Search, model details, downloads (pause, resume, cancel, all at once, clear, delete the file, continue after a restart), an account for models with terms, and adding the finished file as a model.
- `setup.sh update`, a progress line for the build, and the saved choice that lets the service write into the model folder.

## Tried on a throwaway instance

Search, details, a wrong token, a model with terms without an account, pause all, resume all, a killed service that went on by itself after the restart, and the SHA-256 check, all against the real site.

## Not tried

- **A valid access token.** None was available: connecting, a model whose terms are accepted, and one whose terms are not are covered by tests with a stand-in for the hub only.
- **The installer as root on a real systemd service.** The ACLs, the drop-in's text and the update flow's parsing are tested on a scratch folder; `systemd-analyze verify` accepts the drop-in.

## Left, in order

1. Owner: merge, then on the server `sudo ./setup.sh update`.
2. Owner: `sudo ./setup.sh access`, answer yes to saving models and to the restart. Until then Find models searches but cannot download, and says so.
3. Owner: connect an account on Find models if a model with terms is wanted; report what the page says for one whose terms are not accepted.
4. Accept or refuse ADR-0164, then delete this file.

## First file to open

`backend/internal/core/modelhub/downloads.go`.
