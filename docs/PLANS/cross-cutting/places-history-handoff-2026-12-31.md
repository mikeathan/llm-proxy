---
status: partial
date: 2026-12-31
---

# Places history from a phone (handoff)

**Status:** partial — the documents of the first phase are drafted and wait for the owner; no code.

Related: ADR-0216, SPEC-017 2.7, SPEC-014 I.5. The app's side is agreed in the `onestack-android` repository (`specs/sending.md`).

## State
- Branch `places-history`, in a pull request. **Not merged**: merging it is the owner's approval of the rule change.
- Written: ADR-0216, the I.5 addition with its security review, SPEC-017 2.7.
- Run: `./scripts/check-agent-harness.sh`. Not run: builds and tests (no code changed).

## Remaining Work
1. **Owner:** accept or change ADR-0216, the I.5 addition and SPEC-017 2.7.
2. **Owner:** do backups hold the history? Recommended: yes. Losing the disk would otherwise lose the trends. The price: a deleted record stays in older backup files, and restoring one brings it back. A backup carries no key, so its history opens only with a separately kept copy of the master key: say yes only with that copy.
3. **Owner:** how long are raw positions kept (stays are kept until deleted)? Proposed: 30 days, the same as the app keeps after sending; a choice, not a measurement.
4. **Owner:** agree the limits in I.5 (256 KiB, 60 requests an hour). They are estimates, not measurements.
5. **Owner, before building:** a Cloudflare service token and an Access application for the one path.
6. Build, with tests first: the route and its test class, the token and pairing, the store, deletion, reset, the data page. Then the sections.

## Traps
- `api.AuthenticateWith` passes every path outside `/v1` and `/admin/api/` straight through, and `route_classes_test.go` fails on a new one: add both together.
- A stack route cannot be public (`stacks/sdk/manifest.go`, `Access`), so the core owns the path.
- The public name of a webhook may not be an admin name (`exposure_proxy.go`); the phone's name needs the same care.

## Start here
`backend/internal/transport/http/authenticate.go`, then `backend/internal/app/route_classes_test.go`.
