---
status: partial
date: 2026-12-23
last_reviewed: 2026-12-24
related_specs: [SPEC-001, SPEC-003, SPEC-008, SPEC-017]
constitution_references: [I.1, II.13, II.15, IV.6]
related_plans: [solid-assistant-builds-handoff-2026-12-23, widget-builds-any-model-handoff-2026-12-23]
evidence: Owner, 2026-12-23 - the weather panel that was "created" and was not there (conv_20261223201436), and a new "around me" with a map. ADR-0177, ADR-0178.
---

# Weather panel fix and Around me (handoff)

**Status:** partial. Both are built and checked on a scratch copy of the service; both are merged (#528). A second version of *Around me* (ADR-0180) is committed on the branch `claude/around-me-map-views`, not pushed. Nothing is deployed.

## State
Two tasks on one branch from `main` (`62a6d627`), in one pull request (the owner's choice). The plan [Tune this model](../orchestrator/tune-this-model.md) is on it too, with nothing built.

**1. A drafted panel makes a card (ADR-0177).** `backend/models/schema_properties.go`, `schema_order_test.go`; `backend/internal/core/toolregistry/dynamic.go`, `agent_tools_order_test.go`; `backend/internal/core/assistant/` (`draft_outcome.go`, `draft_finish.go`, `panel_request.go` and their tests, `owner_question.go`, `agent.go`, `agent_events.go`, `session.go`,
`session_finalize.go`, `tool_exec.go`, `toolpolicy/job.go`, `prompts/templates.go`); all of `stacks/agents/` (new: `propose_settle.go`, `propose_owner.go`, `propose_combined.go`, `propose_misplaced.go`, `propose_undated.go`, `propose_titles.go`, `panels/compose_newest.go`); `stacks/sdk/ports.go`; SPEC-001 1.32, SPEC-008 2.55, pitfall 101, `docs/learnings/mcp.md`.
With it go the widget looks (ADR-0167 point 9): `backend/internal/transport/http/widgetframe/shell.js`, `backend/internal/core/widgetsource/`, `backend/internal/app/widget_eval_test.go`, `stacks/agents/widgets_change.go`; in `frontend/`: `constants/widgets.ts`, `types/widgets.ts`, `domain/widgets.test.ts`, `e2e/widgets.visual.spec.ts`, `e2e/assistant.visual.spec.ts` (a check that could fail on a busy computer),
`e2e/fixtures/widget-frame.json`; and the list numbers in `MarkdownViewer.vue`.

**2. Around me (ADR-0178, SPEC-017).** `stacks/places/`; `backend/go.mod`; the `places` files and lines in `backend/models/`, `backend/internal/app/`, `core/stack/registry.go`, `core/capabilities/panel.go`, `platform/storage/`, `assistant/profile/`, `prompts/profiles/general.md`, `core/tools/manifests/places.json`;
`core/stackport/fetch.go` and `core/tools/network.go` (a larger file for one stack, and no map address in the log); the comment in `transport/http/guard.go`; the rest of `frontend/`, with the rebuilt `frontend_dist/index.html`; the `places` docs.

**3. Around me, second version (ADR-0180, SPEC-017 1.1), branch `claude/around-me-map-views`.** `stacks/places/`; `backend/models/` (`places_config.go`, `tools.go`, `tool_catalog.go`); `backend/internal/app/` (`places_tools.go`, `stacks.go`, `stacks_about.go`, `backup.go`); `core/capabilities/panel.go`, `core/tools/manifests/places.json`; the `places` files of `frontend/` with `e2e/places.visual.spec.ts`; the `places` docs.
The model tuner is a separate task, still uncommitted in the working tree: run `npm run build` before it is committed, because `frontend_dist/index.html` belongs to both.

Shared by both: `docs/decisions/README.md`, `docs/PLANS/README.md`, `docs/subsystems/tool-registry.md`, this file.

## Left, in order
1. Owner: push the branch, review, merge and deploy.
2. Owner: Stacks › Places › Modules, switch *Around me* on. Then set a start point there, or open the board over HTTPS and press *Use my location*: a browser gives no location to a plain http address.
3. Then ask "Make a dashboard panel with today's weather" and "What's interesting around me?" on the live service.

## Not solved
- LFM2.5 left to itself still writes wrong drafts for a combined question (share, several readings). The service then finishes from what the chat read, or asks; it does not make the model right.
- **Asked for something that no source has, LFM2.5 is still slow, and its card may be about something near it.** With the time limit (three minutes of the model's own turns after the first, `maxDraftingTime`): "garden temperature, rain sensor, weather alert" 110 s and 271 s, "total size of my music library" 134 s and 341 s, the last with the library's counts under that title.
  The limit is checked between turns, and one turn takes up to a minute. The card now says what it reads and what was left out; whether films are what the owner meant is theirs to see.
- "Write a script that ..." makes a file in the workspace, not a saved script; a request for a panel, or one that names the tool, starts a build.
- LFM2.5 still writes "is now on your dashboard" above our own line that says it is not until the button is pressed. Where the code makes the card (the weather request) the text is ours.
- LFM2.5 cannot repair how a widget looks (0 of 3); Qwen3.6 can.
- The frame measures faults, not meaning: half a globe or an arrow that points down is for the owner's eye.
- Four checks in `netaudit-timeline.visual.spec.ts` ("activity, busy") fail for anyone who runs them between 00:00 and 01:00: the made-up "1 hour ago" is then yesterday. Older than this work, not touched.

## Checks
Run on the final code, 2026-12-24: `go build`, `go vet` and `go test ./...` in `backend`, all 8 stacks with `GOWORK=off`, `-race` on `stacks/agents`, `stacks/places`, `core/assistant`, `core/stackport`, `core/toolregistry`, complexity, `npm test` (5254), `npm run build`, the browser suite (910 passed, 98 skipped), the harness check.
The last round (weather default, true titles, time limit, sort from the title) changed `stacks/agents` and `core/assistant` only: backend, stack, race, complexity and harness checks were run again, the frontend ones were not.
Real chats on LFM2.5 with a stand-in for a media server and a second weather: plain weather 2-4 s and always the saved place's, a saved script 2 s, biggest films 90 s, TV socket 62 s, "film storage total" a card of the wrong read (the counts) in one of two.
Around me 1.1, 2026-12-24, on the tree that also holds the tuner: `go build`, `go vet`, `go test ./...`, complexity, all 8 stacks with `GOWORK=off`, `-race` on `stacks/places`, `npm test` (5302), `npm run build`, the harness check, and the browser suite: 929 passed, 98 skipped, 1 failed (`dashboard-sections.visual.spec.ts:189`, a finger drag; 8 of 8 passed when repeated alone).
Also by hand on a scratch copy with the real map services, at desktop and phone width. **Not run for it:** a real model using `places_nearby` with `needs`, or `place_details`.
**Not run:** anything on the live service; browser location over HTTPS; Qwen3.6 on the widget request that failed, with the new check; *Fix how it looks* with the final wording (the runs had a longer one).

## Traps
- Nominatim's policy is one request a second for the whole service: do not loop over places in a test against the real one.
- `stacks/places` has a live test against the two public services; it runs only when asked for (`live_test.go`) and uses public landmarks.
- A map in a chat is kept for a day and not over a restart; the card says so and asks for the question again.
- An eval that builds its own tool list measures something else than a chat: pitfall 101.

## First command
`git status --short`, then this file's two lists.
