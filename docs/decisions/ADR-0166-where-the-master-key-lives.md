---
id: ADR-0166
title: The master key may be handed over by the system instead of lying beside the file it opens
status: accepted
date: 2026-12-23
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

The owner accepted this on 2026-12-23; Constitution III.6 names the second place.

## Decision
On Linux with systemd, the unit hands the key over as an encrypted credential (`LoadCredentialEncrypted=`), which systemd
opens with a key of this computer (its TPM when it has one). A new `LLM_MASTER_KEY_FILE` names the file to read.
`sudo ./setup.sh key` makes the move, shows the key so a copy can be kept, and deletes `master.key` only after the service has
started with the new way and the owner has typed the end of the copy. It also puts the key back and takes a kept copy. An
unattended run never moves the key. `master.key` in the data folder stays the default, and the only place without systemd
(macOS, a container, `launch.sh`), where `LLM_MASTER_KEY_FILE` can name another file. The key itself does not change.

With a TPM the key is encrypted to the chip and a key of the system, but **not** to the firmware's state (`--tpm2-pcrs=`):
systemd's default would lose the key at a firmware update.

## Consequences
- A copy of the data folder no longer opens the saved keys. With a TPM, neither does a copy of the disk; without one, the disk
  also holds the key systemd uses.
- It does not protect against root on this computer, nor against the service's own account while it runs: the opened key lies
  in a folder in memory that this account can read. Agents' tools refuse its name, as before, and children are not told the place.
- Moving to another computer needs the copy of the key the owner kept. Losing both means entering every key again.
- Uninstalling with the data kept also keeps the encrypted key in `/etc/llm-proxy`; installing again uses it.

## Alternatives considered
- **A passphrase at every start** — protects best, but the service would not come back by itself after a power cut.
- **The desktop keyring** — the service runs as its own user with no desktop session.
- **Changing the key regularly** — needs every sealed value of the stacks to be written again; worth its own plan, and of
  little use while the key lies beside the file.
- **Leave it as it is** — reasonable on an encrypted disk that nobody else uses.

## Links
- [ADR-0165](ADR-0165-saved-keys-that-cannot-be-read-are-never-overwritten.md), `CONSTITUTION.md` III.6
