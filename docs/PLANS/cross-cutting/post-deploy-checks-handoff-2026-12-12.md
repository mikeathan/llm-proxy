---
status: partial
date: 2026-12-12
last_reviewed: 2026-12-12
related_specs: [SPEC-001, SPEC-005, SPEC-013]
related_plans: [core-refinement-roadmap-2026-12-11]
evidence: Production journal and admin API read on vertex 2026-12-12 after v0.208.4 (commit d52104f9, #442) deployed; numbers in docs/learnings/orchestrator.md and docs/audits/2026-12-12-cloud-baseline-deepseek.md.
---

# Post-deploy checks and small-window close-out: handoff

**Status: partial.** The checks, findings and decisions are done; one watch is open and the branch is unpushed.

## Branch and commit state

Branch `post-deploy-journal-checks-2026-12-12`, merged to `main` with #443 on 2026-12-12 (the owner deployed it). Content: docs, the service template, and one comment fix in `backend/internal/core/assistant/tool_exec.go` (the stale "~8KB" cap comment). No behavior changed. Merge after #442 (deployed as v0.208.4).

## Agenda follow-ups slice (2026-12-12, committed as e68cff09 on this branch)

The owner asked for the Agenda plan's remaining slices except the large one (the Agenda/Today UI). Re-read against the code: snooze was already built; "`action: run` beyond one-off" is not wanted (D2, ADR-0117); the attention policy is skipped by the owner's choice until decisions D1, D2, D4 are made. Built and committed: `models.RunReason` recorded on the run history entry (never in a prompt), carried by `OneOff.Reason`, set by the follow-up runner (`internal/app/followups.go`); run-lane kind `followup` with `Kind.Preemptible()` (`runlane/types.go`) used by both preemption checks in `lane.go`; frontend `LaneKind`, label, link and `AutomationRun.reason` type. A preempted follow-up used to be reported finished and lose its task file while the lane re-queued it; fixed in `oneoff.go` (found by the advisor, pinned by `TestOneOffPreemptedByAChatRunsAgainAndReportsOnce`). Tests: `oneoff_test.go`, `executor_test.go` (`TestRecordRun_RecordsTheReason`), `scheduler_test.go` (follow-up preempted and re-queued), `runTarget.test.ts`. Docs: SPEC-007 1.28, `api-reference.md`, the plan, ADR-0117, the autonomy ledger. `npm run build` also rewrote `backend/internal/transport/http/frontend_dist/index.html` (new asset hashes; the assets are untracked).

## Attention policy slice (2026-12-12, committed after e68cff09)

Slice D of the Agenda plan, decided by the owner the same day (ADR-0137): off until switched on, urgent for the system and approvals only, failure notices as normal, reminders always deliver. Built: `core/attention` (engine and service with held store, digest loop), `models.AttentionConfig` (`attention:` in settings.yml; zone is `reminders.timezone`), gates on `notify_user` from unattended runs only (`toolregistry.AttentionGate`; a chat turn with the owner is never held), automation failure notices (`automation.WithFailureGate`) and follow-up answers, `app/attention.go` (file `attention.json`, factory reset, lifecycle start `StartAttention`), and a Settings -> Attention panel in the same section as Reminders. The digest sends outside the service lock (a slow connector must not hold up a lane slot). Not routed on purpose: reminders and the other stack notices, automation reports, netaudit alerts. Not built: spend cap (ledger plan), held view and `/mute`, presence routing, any producer of urgent messages. Checks run: `go build`, `go test ./...`, `-race` on attention/automation/toolregistry/app, check-complexity, `npm test` (4403), `npm run build`, `npm run test:visual` (603 passed, 37 skipped), harness check. **Not run:** a live check on vertex (turn the policy on in Settings -> Attention, send a `notify_user` in quiet hours, read `attention.json`, wait for the digest).

## Built and checked

- Journal checks of #442 on v0.208.4: DeepSeek `cached_tokens` is read (10,752 to 12,928 on follow-ups, 87 to 97% reused); first-byte median 1,225 ms, p90 2,260 ms over 12 calls (provisional); second new local chat reused 90% (cold first chat 0%, restart artifact).
- Production head attributed from a recorded request (LFM2.5 tokenizer): about 10.1k tokens, tools 7.7k, system 2.0k (memory block 700); production state adds about 2.1k over a scratch install.
- Local use: 20 of 114 turns in 8 days; 15 of those 20 used tools, many non-core. Edition call read: shares the watch's JSON and zero-thinking adapter (`stacks/newsroom/newsroom.go:221`). Duplicate "my name is Mike" is two stored facts (workspace id 33, global id 34).
- `docs/services/llm-proxy.service`: `StartLimitIntervalSec` and `StartLimitBurst` moved to `[Unit]` (the owner copied it to `/etc` and reloaded 2026-12-12). Five starts in 300 s now stop the unit; `sudo systemctl reset-failed llm-proxy` clears it.
- Run-efficiency findings recorded (monitor count 3 in a month, `parallel_tool_calls` not needed, result sizes).
- Checks run: `go build ./...`, `go test ./...` (all pass), `go run ./tools/check-complexity/` (no new violation), `npm run test:visual` (603 passed, 37 skipped), `./scripts/check-agent-harness.sh` (pass).

## Decided, not built (do not reopen without new evidence)

Decided at the owner's request by the advisor review; the General-profile eval is **declined by the owner ("don't ask again": never ask for a GPU window; a scratch model would evict production's, 15.1 of 17.2 GB VRAM)**:

- Shorter tool schemas (a) or saved state out of their descriptions (b); core-tools-only for 16k (ruled out on usage); 3,072 reserve; long-chain reasoning and 16-turn sieve cases; fixed-size tool-result cut; the "verify results before proceeding" rule change.
- Structural monitor stop, per-item caps for hit lists, `parallel_tool_calls`, persisted token ratio: not worth it on the evidence.
- Reasons and numbers: `docs/PLANS/ARCHIVE/cross-cutting/small-local-window-room-handoff-2026-12-11.md` (Closed section) and the 2026-12-12 entries in `docs/learnings/orchestrator.md`.

## Left, in order

0. **Attention policy, after deploy (merged in #443):** (a) the live check on vertex, **not run**: Settings -> Attention on, a `notify_user` from an automation in quiet hours, read `attention.json`, wait for the digest; (b) the owner to confirm follow-up answers go through the policy (chosen by the agent, not asked: flip by removing the gate in `followUpSender.Send`, `internal/app/followups.go`).

1. **Newsroom hourly watch timeouts (roadmap step 11).** Intermittent: failed at 07:50 and 08:50, clean at 09:49 to 14:50+. Read the journal after each hourly run: `journalctl -u llm-proxy --since "<time>" | grep "stack model call"`. A failure now carries `content_chars` and `reasoning_chars`: reasoning above 0 means the model thinks despite the zero budget; a large content count means an endless answer. Needs: a failure to occur.
2. ~~Push and PR~~ done: merged and deployed as #443.
3. **Next work: ask the owner (see below).** Nothing else is queued that needs no decision.

## Traps found

- Tool calls of a turn sit on the assistant messages after the opening user message that carries the `run` record; counting on the closing message gives zero.
- `/tokenize` on port 8086 is LFM2.5, not Qwen3.6: counts differ by about 3%. Do not load Qwen3.6 to measure; it evicts production's model.
- `smallWindowBudget` equals the 16k window's budget (49,152) and the test is `<`: 16k keeps every tool only because equality fails.
- `pkill -f "<pattern>"` in a shell command kills the command's own shell; use the PID.
- The scratch-backend recipe is in the roadmap's "How to repeat the measurements", not the orchestrator ledger.

## First command

`git log --oneline main..HEAD`, then `journalctl -u llm-proxy --since "$(date -d '2 hours ago' '+%F %T')" | grep -E "stack model call|content_chars"`.

## Branch `reminders-closeout-and-next` (2026-12-12): local commits, not pushed, not deployed

Commits on top of `main` (46329323, #444): reminders plan archived and its leftovers moved; a failed follow-up keeps its error in `Record.Note`, tells the owner why, sends with a deadline and is refused for a missing workspace (SPEC-011 1.11); the failure note is two lines on the Reminders page; the guardrail engine's storage narrowed and a nil-storage executor panic fixed (the WorkspaceManager plan closed and archived). Checks run for the last slice: `go build`, full `go test ./...`, `-race` on `core/followup` and `app`, `check-complexity`, `npm test` (4423), `npm run build`, `npm run test:visual` (609 passed, 37 skipped). Open: the latent typed-nil sites in `app/bootstrap.go` netaudit wiring (see `docs/learnings/autonomy.md`, 2026-12-12 hardening). Checks run: `go build`, `go test ./...`, `check-complexity`, the harness check; no frontend change. **Owed after the owner deploys:** (1) make a follow-up on vertex with "use your schedule_followup tool for yourself, do not message me" (a plain "check again in 15 minutes" made a reminder), wait for it, then read `GET /admin/api/followups` for the kept cause of the failure seen as `fu-68b9370d841dc6f5`, and look at the reminders card and Why it ran view; (2) the attention live check in `docs/PLANS/autonomy/attention-policy.md` Remaining Work. Test chat `closeout-followup-1212` is still on vertex (delete only with the owner's yes). Push and the PR wait for the owner: they want one PR for this branch plus the next unplanned work.

## Instruction for the next session: ask for more work first

Before picking anything, **ask the owner to list the next work to do**, in their own words, and do not propose a GPU window or the General-profile eval. Then:

1. Read `CONSTITUTION.md`, `AGENTS.md`, this handoff, and the open rows of `docs/PLANS/README.md` (use `docs/INDEX.md`, no recursive scan).
2. Offer candidates only from open plans with no model-run gate: for example Memory Gaps P5 typed facts (`docs/PLANS/memory/memory-gaps-plan.md`), Admin / API authentication (`docs/PLANS/cross-cutting/admin-api-authentication.md`). Check each one's Remaining Work before naming it.
3. Use the advisor before substantive work and before declaring done. Rule from the owner: **break nothing, make nothing slower to fix something else.** Git stays read-only except commits the owner asks for; never push without being told.
4. When a task ends with work left, replace this handoff rather than adding a second one; delete it when its work is done.

## Next session (2026-12-12, evening): attention slices

Built, uncommitted on `main` (no branch made: AGENTS.md asks first): `/mute [hours|90m]` and `/unmute` (SPEC-009 1.22; `core/attention` `Mute`/`Unmute`, `core/commands/mute.go`, wired in `internal/app/commands.go`). Checks run: `go build ./...`, `go test ./...`, `go run ./tools/check-complexity/` (no new violation), `./scripts/check-agent-harness.sh` (pass). Not run: no live `/mute` on vertex (needs the deploy first).

Left, in order: (1) re-read `GET /admin/api/attention/held` on vertex after the 08:00 digest (a quiet-hours notice must have been held for the check to mean anything); (2) the owner decides on the cost ledger plan (the spend cap's only blocker; nothing of it is built); (3) the owner decides presence routing ("the channel you used last"); (4) Autonomy UX Design phases 1 to 3 (the Today/Agenda screens, and the held-list card) need the owner's look at wireframes. First file to open: `docs/PLANS/autonomy/attention-policy.md` -> Remaining Work.
