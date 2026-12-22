---
id: ADR-0166
title: The master key may be handed over by the system instead of lying beside the file it opens
status: proposed
date: 2026-12-22
subsystems: [platform]
supersedes:
superseded_by:
---

# ADR-0166: The master key may be handed over by the system instead of lying beside the file it opens

## Context
`master.key` and `secrets.json` are in the same folder with the same owner (Constitution III.6 fixes this "for operator
convenience"). The encryption therefore protects a copy of `secrets.json` alone, for example in a backup, but not a copy of
the folder or the disk. `LLM_MASTER_KEY` already moves the key into the environment, where every process of the same user can
read it. The key cannot be changed either: sealed Radio data derives from it (`core/stackport/vault.go`).

**Not built. It changes the Constitution, so the owner decides.**

## Decision (recommended)
On Linux with systemd, the unit hands the key over as an encrypted credential (`LoadCredentialEncrypted=`), which systemd
opens with a key of this computer (its TPM when it has one). A new `LLM_MASTER_KEY_FILE` names the file to read.
The installer offers the move, shows the key once so a copy can be kept, and leaves `master.key` in place until the new way
has started successfully. `master.key` in the data folder stays the default elsewhere.

## Consequences
- A copy of the data folder or of the disk no longer opens the saved keys.
- Moving to another computer needs the copy of the key the owner kept. Losing both means entering every key again.
- Constitution III.6 has to name the second place.

## Alternatives considered
- **A passphrase at every start** — protects best, but the service would not come back by itself after a power cut.
- **The desktop keyring** — the service runs as its own user with no desktop session.
- **Changing the key regularly** — needs every sealed value of the stacks to be written again; worth its own plan, and of
  little use while the key lies beside the file.
- **Leave it as it is** — reasonable on an encrypted disk that nobody else uses.

## Links
- [ADR-0165](ADR-0165-saved-keys-that-cannot-be-read-are-never-overwritten.md), `CONSTITUTION.md` III.6
