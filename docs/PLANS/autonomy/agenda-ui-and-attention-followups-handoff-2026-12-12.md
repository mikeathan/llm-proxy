---
status: partial
date: 2026-12-12
last_reviewed: 2026-12-12
related_specs: [SPEC-003, SPEC-007, SPEC-009, SPEC-011]
related_plans: [agenda-reminders-and-followups, attention-policy, autonomy-ux-design, cost-and-savings-ledger, cross-channel-conversations-and-remote-approvals]
evidence: Code and plans re-read 2026-12-12; ADR-0064, ADR-0089, ADR-0117, ADR-0137; backend work merged and deployed (#443); the UI slice below is uncommitted on main.
---

# Agenda UI and the rest of the autonomy follow-ups: handoff

**Status: partial.** The backend of the Agenda and the attention policy is merged and deployed (#443). Slice E was done on 2026-12-12 in a smaller form than the plan asked, because most of it already existed. What is left needs owner decisions, a read endpoint, or other plans.

## Branch and commit state

**Uncommitted on `main`** (git stays read-only; the owner commits). Also built the same day, after the advisor's review: **`GET /admin/api/attention/held`** (`attention.Service.Status()`, `handlers/attention_handlers.go`, SPEC-009 1.21, `api-reference.md`) and the read-only **Waiting for the digest** list in Settings -> Attention (`components/settings/AttentionHeld.vue`), plus visual specs for the reminders card with a follow-up and for that list. Files: `frontend/src/{types/agenda.ts, utils/reminders/agenda.ts, utils/runs/runReason.ts, constants/runs.ts, components/reminders/{RemindersPanel,FollowUpRow}.vue, components/AgentIde/automation/HistoricalRunDetails.vue}` with their tests, the three plan docs, the learnings line, and `backend/internal/transport/http/frontend_dist/index.html` (rewritten by `npm run build`; the assets are untracked).

## Slice E (done 2026-12-12)

No Agenda page and no "Next up" card: `/reminders` already is the Agenda (ADR-0089) and a card must only show and link (ADR-0064). Built instead: the `reminders` dashboard card lists waiting and running follow-ups with the reminders, soonest first, read-only (`utils/reminders/agenda.ts`, `FollowUpRow readonly`); run details show **Why it ran** from `RunReason` (`utils/runs/runReason.ts`). Phase 0 of `autonomy-ux-design.md` is written there. Checks: see the final message of 2026-12-12 (all pass). **Not run:** a look at the card on vertex with a real follow-up (vertex has none open).

## Built (do not rebuild)

- **Snooze** for reminders and follow-ups (SPEC-011 1.8, 1.9; `stacks/reminders`, `core/followup`).
- **`RunReason`** recorded on the run history entry, never in a prompt (`models/workspace.go`); **lane kind `followup`**, preempted like an automation through `runlane.Kind.Preemptible()` (SPEC-007 1.28). A preempted follow-up is no longer reported finished early (`automation/oneoff.go`).
- **Attention policy**, off by default (ADR-0137, SPEC-009 1.20): `core/attention` (engine, held store, digest loop that sends outside its lock), `attention:` in settings.yml, a Settings -> Attention panel, gates on `notify_user` from unattended runs, automation failure notices and follow-up answers. Reminders, automation reports, netaudit alerts and attended chat turns are not routed.
- Checks run: `go build`, `go test ./...`, `-race` on `attention`, `automation`, `toolregistry`, `app`, `check-complexity`, `npm test`, `npm run build`, `npm run test:visual`, the harness check. **Not run:** a live check on vertex (below).

## Left, in order

1. **Live check of the attention policy.** With the owner's yes, the policy was switched **on** in vertex's settings on 2026-12-12 (PUT `attention: {enabled: true, defaults}`, 204). Until the fix in this branch is deployed, Settings shows it off (the GET omitted the block); the policy itself is on. Left: after deploy, confirm Settings shows it on; wait for a quiet-hours `notify_user` or failure notice to be held; read the held list and `attention.json`; wait for the digest. Turn off by PUT `attention: {enabled: false}`. The owner also confirms follow-up answers go through the policy (the agent chose it; flip in `followUpSender.Send`, `backend/internal/app/followups.go`). A follow-up run's `notify_user` was once blocked by a guardrail ("manual approval required"); its answer goes out through `followUpSender`. The `fu-test3-*` chat was deleted with the owner's yes; the other test chats on vertex (`ctl-*`, `live-check-*`, `idxcheck*`) were not part of that yes and are still there.
2. **Phases 1 to 3 of `autonomy-ux-design.md`** only for screens with no backend yet (goals, channels, consolidation). U1 is decided: the Agenda is `/reminders`, no Today page, no calendar strip.
3. **Attention Phase 4, rest:** `/mute` and `/snooze` commands, which need `cross-channel-conversations-and-remote-approvals.md` Phase 1 (linked channels; the sender is decided in one place, `fromOwner` in `webhook_handlers.go`). The held list and the run "why" view are done; a dashboard card for the held list is deferred.
4. **Spend cap (attention D3):** needs the cost ledger (`cost-and-savings-ledger.md`, status `proposed`, Phase 0 "measure provider usage reporting" first). Owner decides the default (the plan suggests off, then $1 a day on first enable). Without the ledger there is nothing to compare against.
5. **Presence routing** ("the channel you used last"): rule 6 of the attention design, **not decided**. A held message keeps the connector its sender named today. Needs an owner decision, then a small change in `attention.Service` (digest route) and the senders.
6. **A producer of urgent messages:** the engine passes urgent messages through quiet hours up to a night cap, but nothing marks one urgent. The approvals flow sends through its own path (`core/remoteapprovals`, `SendWithActions`). Routing it through the policy is an owner call (Constitution I.10 style rules do not cover it, but a held approval would break the flow).
7. **Smaller:** `RunReason` rendered into a prompt only when a second producer (a goal tick or an event trigger) needs it.

## Traps found

- A grep of `backend/` misses `stacks/` at the repo root (snooze looked unbuilt because of it).
- Two connector addressings exist: `NotifyAll` takes a connector **type**, an automation's notice a configured **name** (`connectorNotifier`). `attention.Notice.ByName` carries which; a held message must keep it or its digest widens to every connector.
- `notify_user`'s manifest is unchanged on purpose (a schema edit costs tokens on every turn). An attended chat turn must bypass the policy (`models.IsUnattendedRun`).
- Failure notices run inside a lane job: nothing in the policy may hold a lock across a network send.
- `npm run build` rewrites `backend/internal/transport/http/frontend_dist/index.html` (new asset hashes; the assets are untracked); past PRs commit it.
- The `ls` command in this shell is aliased to a decorated listing; do not capture its output into a path.

## First command

`git status --short`, then ask the owner to review and commit this change; no code work is queued that needs no decision.

## Rules from the owner

Break nothing and make nothing slower to fix something else. Git stays read-only except what the owner asks for. Never ask for a GPU window. Use the advisor before substantive work and before declaring done.
