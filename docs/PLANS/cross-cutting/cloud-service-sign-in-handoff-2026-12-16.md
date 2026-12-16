---
status: partial
date: 2026-12-16
last_reviewed: 2026-12-16
related_specs: [SPEC-008, SPEC-003]
related_plans: [cloud-service-sign-in.md]
evidence: Owner, 2026-12-16 - "yes" to a branch, a commit and building S1-S5, "i want clean ui/ux ... that works well in mobile view", and the dashboard layout fix in the same branch.
---

# Cloud sign-in: handoff (2026-12-16)

**Branch:** `cloud-sign-in-and-dashboard-layouts`, from `main`, committed and **not pushed**. Commits in order: 50363cec (dashboard
layouts and the ADR and plan), 4a5ced6c (S1 `[key=text]`), f3074d0a (S2 places), 5dfa5b98 (S3 steps engine and routes), ff9f16fb (S5 Blueair
preset and gitleaks entry), 7439f78b (S4 form), then the docs and chained-POST editor commit. One PR for all of it.

## Built and checked
- Backend: `stacks/agents/sources/steps.go` (types, validation, `SecretHosts`, `SecretsMoved`) and `steps_run.go` (sessions, steps,
  `TrySignIn`); `{epoch:}`/`{auth:}` places (`dates.go`); body places on chained POST reads (`chain.go`); the routes (`sources_routes.go`:
  `secrets`, `sign_in`, `secret_hosts`, test `steps`); the core mirror (`backend/models/agents_config.go` with the round-trip test);
  the Blueair preset (`presets.go`).
- Frontend: `SourceSignIn.vue`, `SignInStepCard.vue`, `SignInRows.vue`, `SignInStepOutcomes.vue`, `domain/signInSteps.ts`,
  `constants/signIn.ts`; "Sources" rename; Cloud services chooser; chained reads may be POST.
- Checks run, all passing: `go test ./...` and `go test -race ./sources/ .` in `stacks/agents`; `go test ./...` and `go build ./...` in `backend`; `go run ./tools/check-complexity/` (no new violations); `npm test` (4728), `npm run build`,
  `npx playwright test` (665 passed, 45 skipped, before the last fixes) and `e2e/sources-panels.visual.spec.ts` after them (18 passed); `./scripts/check-agent-harness.sh`.
- **Not run:** gitleaks (not installed in this environment) and any request to the real Blueair cloud.

## Left, in order
1. **Owner:** approve the push and the PR; look at the gitleaks allow entry in `.gitleaks.toml` (the app's public Gigya key in `presets.go`).
2. **Owner, on vertex:** S6 in [cloud-service-sign-in.md](cloud-service-sign-in.md) Remaining Work 2. If Gigya refuses form-encoded
   login, the step body kind is the place to change (a new `multipart` kind), not the preset.
   If the token step fails with "did not accept the sign-in" although the password is right, check `user_id` first: a plain result must
   pass `safeValue` (letters, digits, `. _ ~ -`), so a `username` claim holding `@` or another character is refused as missing.
3. S7 after S6.

## Traps found
- A `type="url"` or `type="email"` box inside a folded step stops a `<form>`'s Save without a word: `{value:region}` in a host is no URL to
  the browser. Step addresses and email-like secrets are `type="text"` with an `inputmode` (browser test "an owner-written sign-in ...").
- `pick.walk` crossed complexity 12 with the new step kind; it is split into `one` and `walkAll`.
- `get` in `sources.go` crossed 12 with the 401 and hold logic; it is split into `sendSignedIn`.
- gitleaks v8 joins an allowlist's `paths` and `regexes` with OR unless `condition = "AND"`: without it the whole file is allowed.
- The EU Blueair API is in **eu-west-1**, not eu-central-1 (from `const.py`; memory had it wrong).

## First thing to open
`docs/PLANS/cross-cutting/cloud-service-sign-in.md` → Remaining Work 2, then Agents · Tools · Sources · Add a source · Cloud services · Blueair.
