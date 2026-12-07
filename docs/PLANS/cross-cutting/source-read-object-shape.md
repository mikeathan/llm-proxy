---
status: active
date: 2026-12-07
related_specs: [SPEC-008]
constitution_references: [II.4]
related_plans: [../agent-loop/large-result-storage.md, sources-and-panels.md]
evidence: Read 2026-12-07 - stacks/agents/sources/fit.go (Fit, longestList, shape, pickExamples), pick/pick.go, learnings/mcp.md (v0.163.2-v0.164.1), vertex recording conv_20261204194905 (source__hollyar), journal counts in learnings/agent-loop.md
---

# Source reads: an answer that is an object keeps its shape, not only its keys

**Status:** active. Built and tested 2026-12-07, uncommitted; left: the owner commits and merges, then the live check (step 6).

Found while measuring `fetch_url` cuts for [Large Result Storage](../agent-loop/large-result-storage.md), which stays parked: no answer was hurt by a
`fetch_url` cut. The one failure seen was a source read, not a page.

## 1. The gap (verified)

`source__hollyar` "New & Popular", vertex 2026-12-04 19:52 (recording `conv_20261204194905`): the answer was an object with the keys `building, hero, more,
page, rail, rows, services_set, type`. The model got only those eight names and the note "no list to shorten", said so, and offered a trimmed read, but had
no path to name, so the offer could not be a good draft.

Why (`stacks/agents/sources/fit.go`): `Fit` tries the whole answer, then `longestList` (a list that is the answer, or a **top-level key's** list), then
`fitList`, then text, then `shape`, which prints top-level key names only (`maxShapeKeys` 40). `shape` is reached by **two different causes**, and both give
the same note ("has no list to shorten"):

- **A. No top-level list at all:** the lists are one level down (inside an object), so nothing is sampled and `pickExamples` (paths like `rows[*].title`) is never built.
- **B. A top-level list exists but `fitList` fails:** `whole()` keeps every sibling key at full size, so when the siblings alone exceed the limit even zero items do
  not fit. The Hollyar names (`rows`, `rail`, `more`) look like top-level lists, so B is as likely as A.

**The recording cannot say which.** The 12-04 tool result in `conv_20261204194905` is the already-cut output (the eight key names), and the `check_setup` data
there shows only that the `new` read (`/api/v1/explore/new`) is `needs_picks`. Step 6 (live) or an uncut response shape from the owner settles it; the fix below
is written to cover both. The sample of five rows and `pick_examples` that fixed Jellyfin (v0.163.2-v0.164.1) cover only an answer whose list is at the top and
whose siblings are small.

## 2. Decision (the contract change, to confirm with the owner before step 3)

When an answer is too large and no list can be sampled, `shape` stops listing bare names. It adds, in the same JSON answer and within the same limit:

- `parts`: one short entry per top-level key that is worth one: a list as `list of N` (and which lists each item holds), an object as its own keys (one level, at most 8, each
  name shown only if it passes `nameShown`: dropped and counted, never cut), an empty object as `empty object`, a text over 100 characters as `text, N chars`. A short plain value has none: its key is enough.
- `pick_examples`: real paths built, as `pickExamples` does today, from the first item of every list that is a top-level key **or** sits directly inside a top-level
  object (`rows[*].title`, `page.items[*].title`). Both causes A and B are covered, and no sample of items is shown in this path (a sample is the
  `fitList` path, which stays as it is).

Added to the same change (owner, 2026-12-07): a list inside each item of a list (`rows[*].items[*].name`), from the first item; `pick` reads that path (`walk` recurses through
`[*]`, verified 2026-12-07). Still out: a list inside an object inside a list, and any third level. No new tool, no new switch; it changes only what an over-limit answer shows (ADR-0102
amendment; SPEC-008 gets the as-built line).

Rejected here: saving the full answer to a file for the model to read in pieces (the parked Large Result Storage work). A source read is picked and shaped by the
owner's draft; a bigger window into one answer does not make a card.

## 3. Phases (each ends in a check)

1. **Verify, read-only. Done 2026-12-07:** `pick.Parse` accepts `[*]` and `walk` recurses through it, so a path through a list inside an object works;
   baseline `GOWORK=off go test ./...` in `stacks/agents` is green; `tools/check-complexity` scans `stacks/` (`main.go:114`). The recording holds no uncut shape (§1).
2. **Red.** Tests in `sources/fit_shape_test.go` (a synthetic, labelled fixture; no recorded data): (a) cause B: a top-level list with siblings larger than the
   limit gives `pick_examples` with `rows[*].title` and `parts.rows` "list of N"; (b) cause A: a list inside a top-level object gives `page.items[*].title`; (c) the
   existing top-level cases stay byte-for-byte unchanged (`fit_test.go` untouched and green, including the wide scalar object); (d) at a small limit (1,500; the note alone is ~630 characters, so `minFit` 512 is exceeded by it today, an existing contract) the answer is whole JSON within the limit; (e) a key with a dot or bracket is left out of the paths.
3. **Green.** `describeShape` and a path builder in `fit.go` (bounded entries, cut by halving as `shape` does today); `pickExamples` takes a prefix and an item list
   instead of a `listSlot`. Update `shapeCutNote` to say what `parts` and `pick_examples` mean. Keep each function under complexity 12.
4. **Checks.** `cd stacks/agents && GOWORK=off go test ./...`; `cd backend && go build ./... && go test ./...` and `go run ./tools/check-complexity/`;
   `TestFirstChatRequest_FitsAnEightKWindow` stays green (the note text is not in the first request, but check).
5. **Docs.** SPEC-008 (as-built line for the over-limit answer), the ADR-0102 amendment, a line in `docs/learnings/mcp.md`, then
   `./scripts/check-agent-harness.sh`.
6. **Live (vertex, after deploy; owner merges).** Ask for the Hollyar "New & Popular" read again (Qwen3.6 and deepseek-v4.1-flash). Acceptance: the model
   names a real nested path in its `propose_source` draft, shows only the sample as a sample, and writes nothing from memory. Regression bar: "list all films on
   jellyfin" still gives "5 of 99 items" and an immediate draft.

## 4. Traps to expect

- `toolregistry.cleanParts` and the frontend `readsOf` rebuild fields; a new field on a part needs a line in each (learnings/mcp.md, 2026-12-04).
- `propose_source`'s description is held at 1,024 bytes by test; do not grow it. Put the wording in the cut note, not the tool description.
- The note and the entries cost the chat's window: a describing entry must stay short (the point is a small answer, not a second large one).

## 5. Constitution item (owner asked 2026-12-07 to carry it in this change)

II.15 "Tool Output Is Data" in `CONSTITUTION.md`, with ADR-0122 (proposed). It is in force only when the owner merges the pull request that carries it; merging this PR is the owner's approval of the wording. The audit behind it, and what it does not build, are in the ADR.

## Remaining Work

**Steps 3 and 4 done 2026-12-07 (uncommitted, on main):** `fit.go` (`shape`, `setShape`, `itemPicks`), tests green (`stacks/agents` `GOWORK=off go test ./...`, backend `go build` and `go test ./...`, `check-complexity` no new violation); step 5 docs written (SPEC-008 2.19, ADR-0102 amendment, learnings/mcp.md); a trap fixed: `pick.Parse` accepts a key with a dot, so `itemPicks` refuses `.`/`[`/`]`. The nested-in-each-item slice is built too (`innerLists`, `eachHolds`, `TestShape_AListInsideEachItem`). The fixed next-step chip (`nextsteps/cutreads.go`) reads only the read's `Cut` flag, so it is unaffected (checked 2026-12-07). Left: owner commits and merges, then step 6 live. Earlier: steps 1 and 2 done 2026-12-07 (working tree, uncommitted, on main; no branch): `stacks/agents/sources/fit_shape_test.go` has three tests. Red confirmed: causes A and B both reproduce the real symptom (bare key names); the small-limit test already passes (a guard for step 3, not a red test). Left, in order: owner confirms §2 (it changes what a tool answer contains), then step 3 (green), 4 (checks), 5 (docs), 6 (live, owner merges). First file to open: `stacks/agents/sources/fit.go` `shape`.
