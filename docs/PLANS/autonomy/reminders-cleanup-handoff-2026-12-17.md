---
status: partial
date: 2026-12-17
last_reviewed: 2026-12-17
related_specs: [SPEC-011, SPEC-003]
related_plans: [reminders-stack, standing-goals]
evidence: Branch claude/align-lists-reminders-cleanup; checks listed below were run 2026-12-17.
---

# Reminders clean-up: handoff

**Status: partial.** Branch `claude/align-lists-reminders-cleanup`, on top of `main` (`fe5c54cf`). Committed, **not pushed**, no PR.
Commits: `e4d6aabd` (Panels list rows line up; the "List rows line up" rule), `ac913636` (reminders clean-up, SPEC-011 1.14) and a
follow-up commit (goal runs lose `notify_user` too; the routes test on the real router; confirm dialogs quote only a note's start).

## Built

What SPEC-011 1.14 lists: delete a finished follow-up, Clear finished, Clear history, `notify_user` left out of follow-up and goal
runs, the redesigned follow-ups section, one shared follow-up poller, the `event_at` index.

Checks run 2026-12-17: `cd backend && go build ./... && go test ./...` (pass), `go run ./tools/check-complexity/` (no new violations;
it scans `stacks/` too), `cd stacks/reminders && go test ./...` (pass), `cd frontend && npm test` (pass) and `npm run build` (pass),
`npx playwright test e2e/reminders.visual.spec.ts e2e/reminders-goals.visual.spec.ts e2e/dashboard.visual.spec.ts e2e/sources-panels.visual.spec.ts`
(pass), `./scripts/check-agent-harness.sh` (pass). **Not run:** the whole visual suite, and the change on the deployed service.

## Left, in order

1. **Owner:** push the branch and open the PR (or ask for it); after the deploy, open Reminders and use Clear finished on the old follow-ups.
2. **Open follow-ups of a deleted workspace** still wait until their time and then fail with "The workspace it belonged to is gone."
   There is no workspace-deleted hook to cancel them from (`WorkspaceManager.DeleteWorkspace`, `backend/internal/platform/persistence/workspace.go:438`,
   tells no one). Adding one is lifecycle wiring that belongs in the one init layer (AGENTS → Centralization); the owner can now delete
   such a row by hand. Needs: a decision whether a workspace delete should notify services at all.
3. **Reminder-shaped follow-ups** ("nudge me in 20 minutes"): the `schedule_followup` description already says never for a plain reminder
   (`backend/internal/core/tools/manifests/reminders.json`); the rows seen on 7 Dec look older than it. Watch for new ones; no change made.
4. The Upcoming rows have different action sets (one-off vs repeating), so their status tags end at different places; the actions' right
   edges line up. Reserving empty action slots would line the tags up too, if wanted.

## Traps

- Playwright counts rows inside a closed `<details>`: count `:visible` rows.
- A two-column row grid squeezes the text to a word per line on a phone: use `grid-cols-1 sm:grid-cols-[…]`.
- `stacks/reminders` is its own Go module: `cd backend && go test ./...` does not run its tests.

## Start here

`frontend/src/views/RemindersView.vue` and `backend/internal/core/followup/service.go`.
