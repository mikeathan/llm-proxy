---
status: partial
date: 2026-12-05
last_reviewed: 2026-12-05
related_specs: [SPEC-003]
constitution_references: [I.5, V.2]
related_plans: [feature-builder-discoverability.md, feature-builder-examples.md]
evidence: Owner request 2026-12-05 ("harden existing issues, more suggestions from existing capabilities, anything more interactive, use hermes-agent for ideas"). Baselines run on a fresh main (f5d7339e) 2026-12-05 - go build and go test ./..., the complexity check, npm test (448 files) and npm run build all passed; -race passed on capabilities, nextsteps, processtool and metrics. top_processes timed on a Mac (1.0 s, 317 processes, 196 unreadable). hermes-agent was read at /Users/mikeathan/dev/hermes-agent/skills (five skills) and tools/clarify_tool.py only; nothing of it was run.
---

# Feature Builder hardening: program totals, more ways to ask, one next step

## What was built (v0.176.0)

1. **Program totals in top_processes.** `most_memory_by_program` adds the processes that share a name (`metrics.ByProgram`), so "which program uses the most RAM" is answered even when a browser's many helpers each sit below the top ten. The header says it is by name, that different programs with one name are added, and that shared memory is counted more than once. The JSON is compact now, so three lists fit the 3000-character cap at 9 rows each (ten before). Context cost, measured: the manifest description is unchanged (505 characters); the result's header grew by about 150 characters to say what the program list is; the result stays inside the same 3000-character cap.
2. **More ways to ask** on read-only lines (`capabilities/hints.go`): processes (RAM, slow, swap), weather (this week, a jacket, a reminder when the reminder tool is shown), host check, radio, and a weekly review sentence on the reminders line that names only the sources the chat is shown. Fixed wording in code; a sentence that names a second tool is offered only while that tool is shown. The find box already matched `more` text, so "RAM" and "slow" find the processes line.
3. **A next step after a process list**: "Is this normal for my computer?" (`processes_normal`), a fixed sentence with no process name. No "check again later": a follow-up or scheduled run is unattended and `top_processes` is hidden there.
4. **The fold toggle** ("3 more to try") sits beside the label on the quiet home, not under it: with three lines in This computer the home was 10 px past the 1280x720 chat area.

## Panels that adapt to their data (second round, v0.176.0)

Owner asked 2026-12-05 for panels that are less static and fit different data, driven without making the model's context bigger. Decision: **the model designs nothing**, and **no runtime skill is needed**. Adaptation is fixed code over the reading's shape and unit, inside the six piece kinds (ADR-0097: a card draws typed pieces as text only). A draft's `propose_panel` schema is unchanged, and the server already formats sizes and durations (`units.Format`), so the card only adds what the server cannot know about layout. Built in `domain/panels.ts` (pure, tested first) and `PanelPieces.vue`: grouped numbers; a meter for a percent; bars for a ranking list; right-aligned number columns; a framed chart (top and bottom value with the unit, first and last time, the last value dotted; owner: a bare line "is artistic with no meaning"), a lone point shown as a number; ISO text as relative time; long text folded. Not built: a new kind (gauge) or a `propose_panel` field, which would change the P4 contract and the schema size; ask first. The repo has no runtime skill mechanism for the product assistant (the Agent Skills in `.agents/skills` are for coding agents), so a skill would only add context.

## Hermes ideas: built, parked, reported

| Idea (hermes-agent) | Decision | Why |
|---|---|---|
| weekly-review-planning | Built as one gated sentence | Needs calendar and mail in hermes; here only reminders, the last audit and the weather are named, each only when shown |
| document-to-action-items | **Not built** | The file tools do not fence what they return (no `FenceData` in `core/tools` or `toolregistry`), so a file's text could steer a chat that also has write tools. Needs the file results fenced first |
| grounded-citations | **Not built** | Its value is a ledger that keeps made-up URLs out; a sentence asking for citations without it invites invented links |
| product-price-monitor, competitor-news-monitor | **Not built** | The first needs the fixed compare step already listed as a BUILD gap (feature-builder-examples #22/#23); the second duplicates Newsroom "Follow news about a topic" (one path per job) |
| clarify_tool (choice questions) | **Proposal only** | A new tool, a new SSE control message and a new card; the next-step chips already cover half. Mock it for the owner first |

## Findings that need the owner

- Running `top_processes` from a follow-up, an automation or an alert: **not built, fails the context test.** An automation with no `AllowedTools` list is offered every tool that works unattended, so an unattended names-free reading would add a tool description to every such automation. It could be made opt-in (offered only when an automation lists it), which is a new mechanism; threshold alerts also need the fixed compare step (example #29).
- A machine-only reading (memory, swap, disk percent, no names): same finding, same answer.
- Next steps after a weather chat: **not built.** One more model pick call for every weather chat.
- On a Mac 196 of 317 processes were unreadable (other users' processes). Check on vertex (Linux) before treating it as a fault.
- Weather appears under The web and under Your services (`services.go`, the built-in panel line): confirm against ADR-0118 that both are wanted.
- Not measured: the home screen's request count on load; the capability handler's time. `index-*.js` is 661 kB (222 kB gzipped), over Vite's 500 kB warning.

## Remaining Work

1. Owner: review the three built items and the parked table above; say which parked ideas to take.
2. Owner: check on vertex that "Which program uses the most memory?" now names a program total, and that the unreadable count is low on Linux.
3. Panel cards: the fixture panel `panel-card-adaptive` (`sources-panels.visual.spec.ts`) was reviewed on desktop and phone by eye; a real service's data (Jellyfin counts, Pi-hole percent) is owner check 26.
4. Not run: `npm run test:visual` over the whole suite (only `assistant-capabilities` and `e2e/assistant`, 58 passed); `-race` on the panels and follow-up packages (not touched).
