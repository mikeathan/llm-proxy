---
id: ADR-0130
title: A backup leaves out keys and sign-in, and a restore is staged, then applied at the next start
status: accepted
date: 2026-12-09
subsystems: [platform, admin-ui]
supersedes:
superseded_by:
---

# ADR-0130: A backup leaves out keys and sign-in, and a restore is staged, then applied at the next start

## Context
The 2026-12-09 service review (`docs/audits/2026-12-09-service-review.md`, feature 2) found no way to back up or move the data
folder: a factory reset or a wipe is final, and moving to another computer means copying a folder by hand. The owner asked for
a backup with download and restore (2026-12-09). Three questions decided the shape:

1. **Keys.** `secrets.json` is useless without `master.key`, and a file that holds both is every API key in the clear for anyone
   who gets the file. A backup is a file that travels (a laptop, a cloud drive).
2. **Live databases.** `orchestrator.db` and the stacks' databases run in WAL mode and are open while the service runs. A copied
   `.db` can miss what the WAL holds or be caught mid-write; a restored `.db` beside a stale `-wal` is read against the wrong log.
3. **Swapping data under a running service.** Every store holds its files open or cached; replacing them in place would need every
   store to reload, and a failure half-way leaves a mix.

## Decision
We will make a backup a gzip tar of the data folder's top-level entries, minus a policy list owned by `internal/app/backup.go`:
the keys and the sign-in (`secrets.json`, `master.key*`, `auth.json`), the running server's markers (`server.json`,
`lockdown.json`), and what the service makes again (logs, run history, downloaded tables, legacy files, a workspaces folder inside
the data folder). A name starting with a dot is never included. Everything else, the stacks' files included, is in it, so a new
store is backed up without a code change. Each SQLite file is copied with `VACUUM INTO` from a read-only connection: a consistent
snapshot that includes the WAL; `-wal`, `-shm` and `-journal` files are never copied.

We will restore in two steps. The upload is unpacked into `.restore-pending/` and refused whole (nothing staged) when it is not a
backup, is from a newer format, holds a name the policy leaves out or one outside the manifest, a link, an absolute or climbing
path, a database that fails `quick_check`, or more than the caps (2 GiB upload, 4 GiB a file, 8 GiB in all, 200,000 entries). A
ready mark completes it. The backend then restarts, and `boot.Startup` applies it before anything opens the data folder: each
top-level entry the backup holds replaces the one of the same name (a database with its side files), what it replaces goes to
`.restore-previous/` until the next restore, and a failure puts everything back. Entries the backup does not hold, including the
keys and sign-in, stay as they are.

Downloading and restoring both need the passphrase again (step-up, Constitution I.4), so a script token can do neither.

## Consequences
- A backup can be kept anywhere without exposing a key. After a restore on another computer the owner adds the keys again on
  Models; on the same computer nothing changes about them. The UI says this in one line, and in full behind the (i).
- Workspace folders are not in the backup; the (i) says to copy them separately.
- A restore costs a restart, the same restart Settings already offers, and the page waits for the backend to come back.
- The data replaced by the last restore takes disk space until the next restore or until the owner deletes it (Storage lists it).
- A model catalogue that names a key the new computer does not have stays until the key cascade or the owner removes it.

## Alternatives considered
- **Include the encrypted secrets and the key** — a restore would bring the keys back, but the file would be a plain copy of every
  key; rejected.
- **Include the encrypted secrets without the key** — useless on another computer (cannot be decrypted) and pointless on the same
  one; rejected.
- **Swap the files in place without a restart** — needs every store, the stacks' included, to reload, and leaves a mix on a
  failure half-way; rejected for the staged swap at start, which reuses the restart the UI already has.
- **Copy `.db` files as they are** — can miss the WAL or catch a write; rejected for `VACUUM INTO`.
- **A GET download** — the step-up applies only to writes (`needsStepUp`), and a backup should need the passphrase again, so the
  download is a POST.

## Links
- Plan: `docs/PLANS/cross-cutting/service-review-backlog.md` (phase 10).
- Code: `backend/internal/platform/backup/`, `backend/internal/app/backup.go`, `backend/internal/boot/boot.go` (`applyPendingRestore`).
- SPEC-003 2.123; Constitution I.4 (the step-up list).
