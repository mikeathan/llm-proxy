---
id: ADR-0165
title: Saved keys that cannot be read are never overwritten
status: proposed
date: 2026-12-22
subsystems: [platform]
supersedes:
superseded_by:
---

# ADR-0165: Saved keys that cannot be read are never overwritten

## Context
`secrets.json` is opened with `master.key`. When the two did not belong together (a restored folder, a lost key, a damaged
file) the store looked empty, and the next saved key replaced everything in it. The old keys were gone for good, although
the right `master.key` would still have opened them. The only sign was a line in the log.

## Decision
The store refuses every write while it cannot read what is there, or when a newer version of the program wrote it, and
says so: in the refused request (409), in a banner on every page, and on Settings → Security → Saved keys. The ways out are
putting the right key back, or **Start again**, which first copies the file to `secrets.json.unreadable-<time>` and only then
starts an empty store. Start again is refused for a store that works. A missing `master.key` whose `master.key.hash` is
still there stops the start with instructions, instead of a new key being made.

## Consequences
- Nothing the owner saved can be lost by saving something else. Saving is blocked until the owner acts.
- A set-aside file is a secret like `secrets.json`: 0600, left out of backups, refused to agents by name, deleted by a
  factory reset. It is only deleted by that, a wipeout, or by hand.
- A later file format can be added safely from this version on: an older program that reads a newer file will not write it.

## Alternatives considered
- **Keep going with an empty store and a warning** (what it did) — the loss happens before anyone reads the warning.
- **Refuse to start the service** — the models on this computer need no key, and the way out is a page in the UI.
- **Set the file aside automatically** — the owner may only need to put the right key back; a silent move hides that.

## Links
- `backend/internal/platform/storage/{secrets_store,secrets_status}.go`, `backend/internal/platform/paths/paths.go`
- [ADR-0166](ADR-0166-where-the-master-key-lives.md)
