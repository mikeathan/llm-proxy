---
id: SPEC-004
title: Memory System
version: "3.15"
status: stable
last_updated: 2026-12-12
constitution_references: [II.12]
related_specs: [SPEC-001, SPEC-006]
supersedes:
---

# SPEC: Memory System

## Changelog

- **3.15 (2026-12-12)** — **Repeated facts** (ADR-0141). `GET …/duplicates` and `POST …/archive-duplicates` propose and archive the copies of a fact said more than once; the archive and its undo are the stale sweep's. No model is asked; the kept fact is never moved.
- **3.14 (2026-12-11)** — §4 Hot Memory Injection: the `<memory>` block is frozen **per conversation**, not per run (ADR-0135). The first run hands its snapshot back (`Agent.MemorySnapshot()`); the chat service keeps it on the session (`models.AssistantSession.Memory`, JSON key `memory`: block, `taken_at`, the facts shown with their stamps). Later runs carry the block unchanged and the run's user message ends with a "Memory changes since this chat began" note for facts saved, edited or removed since; a fresh snapshot replaces it past six changes, 900 characters, or the run's cap. Before, any save or use count between turns changed the head system message and the next request was a full re-read.
- **3.13 (2026-12-06)** — §4.1 Query and §4.2 credit: recall no longer returns a fact on one chance word. `RecallQuery` drops one- and two-digit numbers ("12" matched "2026-12-05") and the words `time`/`times` (stemmed to `time`, in every `time_scope` fact); `recallFacts` searches 30 candidates and `Store.RecallOverlap` keeps the facts within one shared query word of the best match (the best always stays: an absolute two-word floor lost 5 of the eval's 9 recallable targets). Index credit's evidence now includes the system prompt and the descriptions of every tool of the run, whose words ("dashboard", "panel") the model uses without memory.
- **3.12 (2026-12-06)** — §4.1 Query: recall searches **what the user typed**. The run's user message carries model-only notes (the local-time note, the helpers note, each opening with `prompts.ContextNotePrefix`); `recallFacts` cuts the message at the first one (`prompts.StripContextNotes`) before building the query. Before, the time note's words ("Saturday", "Dec", "2026", "days", "dates") matched facts, so every chat turn recalled three unrelated facts and counted them as used. `recallAnchor` stays the full message: `injectRecall` finds the request copy by it, and index credit treats the notes as evidence the model saw.
- **3.11 (2026-12-06)** — §4.1 Query: a term that the index **stems into a stop word** is dropped too (`Store.RecallQueryFor`; "one" is stemmed to "on", which is in every fact saying "on screen"); `memory_search` drops them from the model's query the same way (`searchTerms`; a query made only of such words is kept as written). Before, a generic question such as "What is a wiki, in one sentence?" recalled two unrelated facts and counted them as used.
- **3.10 (2026-12-06)** — §9 completed: **Keep** (`POST /keep`, `reviewed_at`: a fact is left out of the sweep for 30 days, and a restore stamps the same, neither is an edit), the sweep flushes pending usage first, and a fact whose **index line the answer used counts as used** (`creditIndexAnswer`, §4.2; two distinctive words of the line as the model saw it, none supplied by the question, recall or a tool result). The memory panel's "Unused" filter is now **Clean up** (review, archive, keep, restore, undo a run). A scheduled run is not built (ADR-0121).
- **3.9 (2026-12-06)** — **Archive and stale sweep** (§9): the operator can retire facts that were never used without deleting them. A deterministic sweep proposes, the operator approves, the facts move to `memories_archive` (out of every search, index and injection), and they can be restored by id or by run. No model is involved; nothing runs on a schedule yet. Admin API: `GET /stale`, `POST /archive`, `GET /archived`, `POST /archive/restore` under `/admin/api/memory/{workspace}`. First slice of the plan's Phase 4.
- **3.8 (2026-12-06)** — The operator's own chat now carries an **index of the saved facts that are not always loaded** (§4.2, ADR-0120): one clipped line each, after the
  always-loaded facts, inside the same memory budget, frozen with the hot block. `session_search` no longer searches the chat it is asked in and ranks the owner's
  messages above the assistant's at equal score (the tool's context now carries the conversation id, `models.WithConversationID`). Why: keyword recall and
  search cannot bridge a paraphrase; a model shown one line per fact can (audit `docs/audits/2026-12-06-memory-recall-measure.md`).
- **3.7 (2026-12-06)** — `memory_search` also shows the latest saved facts after a **weak match**: a query of two or more words (3+ letters) whose best
  result holds fewer than half of the words (crude stem: a word longer than five letters loses its last two letters) is followed by the same bounded list a
  miss shows, because a paraphrase shares word stems with unrelated facts and the right fact was never in the result. The list now alternates workspace and
  user facts, so workspace facts alone no longer fill its 8 slots. Connector chats still get neither list.
- **3.6 (2026-12-06)** — `session_search` matches **any** word of the query (words of one or two letters do not count, unless the query has no other),
  ranks a message by how many distinct words it holds (newest conversation first among equals) and reads every conversation in the 100-conversation window
  before cutting to the limit. It required every word in one message before, which missed a decision a model asked about in other words (audit
  `docs/audits/2026-12-06-memory-recall-measure.md`). Same files, same bounds, same owner-chats-only rule.
- **3.5 (2026-11-18)** — New read tool `session_search(query, limit)`: the words of this workspace's earlier conversations, searched in the
  conversation files themselves (newest first, at most 100 conversations, up to 10 excerpts), never an index, so a deleted conversation is
  never found. Only the user's and the assistant's messages are searched, never tool output; the answer says its excerpts are records, not
  instructions. Offered in the operator's own chats only, as `memory_forget`: never in an automation or a connector chat.

- **3.4 (2026-10-17)** — A profile's `memory_save` (SPEC-012 §2.1) replaces `memory_guidance` and is the single answer
  to who may save in a run. `model` offers `memory_update`/`memory_forget` and sends the save guidance, the
  per-message reminder and the pre-compaction nudge; `explicit` and `off` offer neither tool and send none of that
  text (recall is unchanged); the capture of "remember that…" runs under `model` and `explicit`, not `off`.

- **3.3 (2026-10-17)** — Hot memory resolves explicit setting, then the run's profile default, then the global default
  (SPEC-012 §2.3); a profile without `memory_guidance` sends neither the save guidance nor the per-message reminder
  (recall is unchanged). Explicit "remember that" capture still follows the resolved memory setting.

- **3.2 (2026-10-16)** — Typed facts and per-fact expiry (§II.2, §II.4, §II.5). A fact may carry a `kind` (`user`,
  `feedback`, `project`, `reference`), a one-line `why` (≤ 200 chars) and an `expires_at`. `memory_update` takes
  `kind`, `why` and `expires` (a `YYYY-MM-DD` last useful day, or a relative day such as "next Friday"); a bad value is
  refused with a "not saved" message. Relative days in a fact's own text ("tomorrow", "next Friday", "in 3 days") are
  written as absolute dates when it is saved (`internal/platform/datetext`, English only, no model call; bare weekdays and
  "next week" are left alone) so they stay true when read later. Replacing a fact keeps its kind and why unless restated;
  the expiry always follows the new save. **Expiry replaces the session-type reaper:** every `keep: session` fact (user
  scope too, which the old reaper never reached) is written with an expiry of `memory.retention_days` (default 90), a
  dated fact expires at the end of its day, and `memory.ExpiryReaper` deletes by `expires_at` for any scope or type.
  Startup gives existing workspace session facts an expiry from their creation date. Operator edits keep the typing unless
  the body names it; the add form, markdown export/import (`kind=`, `expires=`, `why=` last) and the list/detail views carry
  it. Breaking: the `memory.SessionReaper` and `Store.DeleteOlderThan` are gone. Not done: the hot block's rendering is
  unchanged, `memory_type` stays as the storage class, and user-scope session facts saved before this version cannot be told
  apart from permanent ones and stay.

- **3.x (2026-12-09)** — **The memory cap is elastic on a small local window (ADR-0126).** A run's cap on the `<memory>` block and recall together is the share's cap (8% of the context budget, 400 to 6000 characters) cut so the fixed parts of the request and 4% of the limit for the conversation still fit; large windows and cloud runs keep the share's cap. The size is decided once per run from the head system message and the tools, never from the conversation, so the block stays byte-identical and a long chat does not lose memory. On an 8k window before the model's token ratio is learned, memory is about 1,070 characters instead of 1,747; at the observed ratio it is unchanged. Tests: `TestElasticMemoryChars`, `TestSnapshotHotMemory_CapIsElasticOnASmallLocalWindowAndIgnoresTheConversation`, `TestFirstChatRequest_FitsAnEightKWindow`.
- **3.1 (2026-10-16)** — Operator notes share the memory cap with the saved facts (§II.4; Constitution II.12 amended). The
  block used to charge the notes first and never clip them, so two long notes files (6,000 chars each) made a block twice the
  cap or more and pushed every saved fact out; measured on the recorded request of a real run, both hot facts, including a
  stated preference, were absent. Now the block never exceeds the cap: the facts reserve the room they need up to a quarter
  of it, the notes take the rest, and notes that do not fit are cut at a line boundary (each file keeps a fair share) with a
  hint naming the missing characters. The preview replaces `over_budget` (now meaningless) with `notes_cut_chars`. The open
  question of tokens versus characters is settled: `ContextBudget` is characters (SPEC-005 §II.3). Same recorded request
  after: block 5,957 of 6,000 chars, both facts present, 5,956 of 11,602 note chars cut and reported.

- **3.0 (2026-10-16)** — Recall finds word forms, and a miss shows candidates (§II.3, §II.4.1). The FTS5 index now
  stems (`tokenize='porter unicode61'`), so "editors" finds "editor" and "reviewed" finds "reviews"; no word list or
  synonym table is used. When `memory_search` matches nothing it no longer just says so: it lists the latest saved
  facts (both scopes, at most 8, one clipped line each; never in a connector chat, as with recall) and says to check them by meaning, because a model cannot always
  guess the words a fact used but can recognise a fact when shown candidates. Measured on a held-out recall set (new
  domains): word-form questions 0 of 3 → 3 of 3 at the mechanism level; the local model's related-meaning questions
  0 of 4 → 3 of 4 after the miss recovery; unrelated questions still recall nothing and cause no memory calls. A tool
  description wording asking the model to retry with other words had no effect and was not kept. Evidence and method:
  `docs/PLANS/memory/memory-gaps-plan.md`.

- **2.9 (2026-10-16)** — The model can correct and delete its own memory (§II.5, §II.6; Constitution II.12 amended).
  A fact similar to a stored one is no longer concatenated onto it: `memory_update` writes nothing and returns the similar
  fact so the model replaces it (`old_text`) or keeps both (`separate: true`); capture and review replace in place.
  `old_text` finds the fact in either scope (workspace or user) and moves it. New tool `memory_forget(text)`: exactly one
  match required, operator's own chat only, echoes the deleted text; the save guidance tells the model when to use it and
  to forget only what the user named. Measured: both models forget on request, leave memory alone for look-alikes
  ("I always forget my keys"), and keep project facts when asked to forget things about the user.

- **2.8 (2026-10-16)** — Save reminder and a code-level secret screen (§II.8). A 16K local model followed the save
  guidance for a bare statement but **never** saved a fact stated in a message that also asked a question (0 of 24 runs).
  `prompts.MemorySaveReminder` is now appended beside the run's user message, in the request copy only, in the same
  operator-chat-only cases as recall (`Agent.injectRecall`); the wording names categories (lasting things about the user,
  about their project or environment; never task content or credentials), not examples, and was confirmed on a held-out
  set: the local model saves personal facts and bare statements but not a project fact stated with a question, cloud
  saves and scopes them all. Widening the reminder once
  made the model save a password, so **every save now passes one screen in code**: `memory_update` and `SaveFact` refuse
  a secret-shaped string or a statement of a credential's value such as "the password is …" (`tools.ErrSecretContent`,
  `tools.ContainsCredentialAssignment`). It is narrower than capture's sensitive-word list on purpose: the agent saves
  project facts, which mention tokens and keys constantly ("the context window is 16K tokens" still saves). Evidence and method:
  `docs/PLANS/memory/memory-gaps-plan.md`.

- **2.7 (2026-10-15)** — `memory_update` defaults each omitted routing field on its own (§2): a model that said
  `scope: user, mode: always` but left `keep` out used to have all three reset to workspace / on_demand / default keep,
  so a personal preference never became global or hot. A combination that is invalid once defaults apply (an unattended
  run asking for `always` without `keep`, which would default to `session`) is refused with the parameter error, not
  silently demoted. Wording corrected: §5 `memory_update` has no `topic` parameter (it takes `content`, the routing
  triple and `old_text`); `user` scope with `keep: session` is stored as `user_profile`, which the session reaper does not
  clear; hot facts are ordered by operator priority, then newest (§4).

- **2.6 (2026-10-08)** — Per-turn recall in the operator's own chat (§4.1). Measured on a deployed build: in chat the
  model never called `memory_search`, so `on_demand` facts were never used. Each chat turn now searches memory with the
  user's message (FTS5, no model call) and appends up to three matching facts to that message in the request only.
  Connector chats and automations are unchanged.

- **2.5 (2026-10-08)** — Corrected §5: there is no `memory_delete` tool (only `memory_search` and `memory_update`);
  entries are removed through the operator UI/API. An automation whose memory is active is now told, in its task
  prompt, to call `memory_search` for the task's topics before acting (`prompts.AutomationMemoryBlock`; an
  instruction, not enforcement).

- **2.4 (2026-10-06)** — Alignment with local-model work (SPEC-001 1.3, SPEC-005 1.3). The generic pre-sieve
  "save anything important" nudge is skipped in the operator's own chat (which has the narrower save guidance and
  may be running a playbook that governs saving) and once the run has called `memory_update`. The per-chat review
  turns thinking off for a local model and treats an empty reply as a failed review (502). A model behind an
  OpenAI-style URL that is identified as llama.cpp is a local workload, so its hot-memory share is the local 8% of
  its serving-derived `context_budget` (not the cloud 5% of an override).
- **2.3 (2026-10-05)** — Save guidance for the model (§II.8) in the operator's own assistant chats, and run safety for
  repeated saves: identical repeated `memory_update` calls nudge instead of ending the run.
- **2.2 (2026-10-05)** — Saving from chats (§II.8). An explicit "remember …" / "from now on …" in the operator's own
  chat message is saved by code before the run (no model call), and shown on the turn; a per-chat "review for memories"
  action asks the chat's model once for proposals that the operator approves. New package `memorycapture`. Pasted
  documents are never scanned, and bare "always/never" imperatives are not captured (a pasted playbook once saved
  "Never reuse items … from memory" as an always-on fact).
- **2.1 (2026-10-04)** — Hot-memory defaults and overrides (§II.3). Two global defaults,
  `memory.assistant_hot` (on) and `memory.automation_hot` (off), with a per-surface override
  `MemoryMode` (`""` inherit | `on` | `off`) on each automation (`memory_mode`) and each workspace's
  assistant (`assistant_memory`). **Breaking, deliberately without migration**: the old `memory_mode: hot`
  is rejected (use `on`); the unread `memory.enabled` setting is removed. Assistant chats can now be
  switched off per workspace or globally (previously always on).


## I. Intent

The memory system provides long-term fact persistence across agent sessions. It uses a SQLite-backed
FTS5 store for full-text search and follows a passive Hermes-style injection model: memories are
provided as context for the model to read, not as instructions for step-skipping or task overriding.

## II. Functional Requirements

### 1. Storage Backend

- SQLite with FTS5 full-text index (`memories_fts`) using `modernc.org/sqlite` driver.
- The store lives in `orchestrator.db` alongside the ledger.
- Memory types used: `long_term` (persistent project facts), `session` (per-conversation),
  `user_profile` (cross-workspace user preferences).
- The `daily` type is deprecated — use `scope: "workspace", mode: "on_demand", keep: "session"`.

### 2. Three-Tier Parameters

Every `memory_update` call uses three parameters to determine storage:

- **`scope`**: `"user"` (applies across all projects, stored as `workspace_id = 'global'`) or
  `"workspace"` (project-specific, stored as `workspace_id = active_ws`).
- **`mode`**: `"always"` (sets `tags: ["hot"]` — injected every session) or `"on_demand"`
  (no hot tag — searchable but not injected).
- **`keep`**: `"permanent"` (stored as `long_term`) or `"session"` (stored as `session` for workspace scope; user scope
  has no session type, so `user` + `session` is stored as `user_profile`; it is still given an expiry like any session
  fact, so the reaper removes it).
- **Defaults**: each omitted field defaults independently — scope `workspace`, mode `on_demand`, keep `permanent`
  (`session` for an unattended run). What the model did state is kept. A combination that is invalid after defaulting
  is an error.

Only `mode: "always"` entries are injected. The `resolveParams()` strategy map in
`memory_tools.go` translates the triple to store primitives.

### 3. Search

- FTS5 MATCH queries with BM25 ranking.
- `sanitiseFTSQuery()` in `internal/platform/memory/fts.go` splits terms, removes stopwords
  (step, task, run, use, check, the, a, an, etc.), and joins remaining terms with OR.
- Search scope: `title` + `content` columns. The tokenizer stems words (`porter unicode61`), so inflections match.
- A search that matches nothing returns the latest saved facts (both scopes, at most 8) to check by meaning, not an
  empty answer (`missMessage`; the owner's own chats only, never a connector chat); an empty memory still says nothing matched.
- Results filtered by `workspace_id` and optional `memory_type`.
- Optional `scope` filter on `memory_search`: `"user"` limits to global entries, `"workspace"`
  limits to the active workspace, omitted searches both.

### 4. Hot Memory Injection (Reading)

- Once per conversation (the first run; a later run carries the session's snapshot, ADR-0135) `snapshotHotMemory()` (`assistant/hot_memory.go`) fetches all entries
  tagged `["hot"]` via `SearchHot()` with the run's context — no FTS5 query — and renders one
  `<memory>` block, frozen in `runSession.prompt.memoryBlock`.
- `injectActiveMemory()` appends that block to the **head system message** of every request in the
  run (a system message is created if the history has none). The prefix is therefore byte-identical
  turn to turn, which keeps the llama.cpp KV cache valid. Facts saved mid-chat reach the model as a note at the end of the user's message (`memory_snapshot.go`) and the next chat's block.
- Each fact renders as `- Title: content`, except that an auto-derived title (empty, or the first characters of the
  content itself — what a fact saved without a title gets) is omitted: `- content`. Printing both repeated every short
  fact twice, found in a real run (`hotFactLine`).
- Size cap = share of the model's resolved `ContextBudget` (SPEC-005 §II.3, derived from the probed
  serving window for local models): local 8%, cloud 5%, clamped to 400–6000 chars; 2000 when the
  budget is unresolved (`hotMemoryCharBudget`). Ordered by operator priority (high first), then newest; cut on entry boundaries; the newest
  fact is always kept (clipped if it alone exceeds the cap).
- **Operator notes (MEMORY.md)** — `memory.Store.OperatorNotes/SetOperatorNotes` (`platform/memory/notes.go`):
  `<config root>/MEMORY.md` (all workspaces) and `<metadata>/<workspace>/MEMORY.md`, outside the agent's
  workspace jail (asserted by `TestAppContext_OperatorNotesLiveOutsideTheWorkspaceJail`). Written atomically
  (`storage.WriteAtomic`, ClassData), ≤ 6000 chars per file (`ErrNotesTooLong`), blank content removes the file,
  workspace ids that could leave their folder are refused. The block becomes
  `<memory>` + operator header + notes + (`Saved facts:` + agent facts) + `</memory>`; no notes = no extra sections.
  The block never exceeds the cap. The facts reserve the room they need (their lines and the `Saved facts:` header) up to
  a quarter of the block (`factsReserve`); the notes take the rest and, when they do not fit, are cut at a line boundary
  with each file keeping a fair share (a short file whole, two long ones half each) and a hint
  (`prompts.HotMemoryNotesCutHint`) naming the missing characters (`fitNotes`); the facts fill what the notes leave, and
  with < 80 chars left only the overflow hint is shown. `renderHotMemory` is shared with the preview, which reports
  `operator_chars` (all the notes) and `notes_cut_chars` (what did not fit).
- **Priority** (`memories.priority`, 0 low / 1 normal / 2 high, default 1; additive idempotent `ALTER TABLE`
  migration, existing rows become normal): `SearchHot` orders `priority DESC, updated_at DESC`, and the budget cuts
  from the tail, so a high-priority fact is the last to go. Only the operator sets it (`PUT`/`POST` `priority`,
  `Store.SetPriority`, which does not touch the text, tags or timestamp); the agent's `memory_update` cannot.
  It is protection, not a guarantee: if the high-priority facts alone exceed the budget some are still cut and
  the preview warns.
- **Usage counters** (`platform/memory/usage.go`; additive columns `injected_count`, `searched_count`,
  `last_used_at`): recorded in memory by `snapshotHotMemory` (only the entries actually in the block, once per run)
  and by `memory_search` (only entries returned); written by `UsageFlusher` every 30 s in one transaction, on
  shutdown, and synchronously in `App.Shutdown`. A failed flush restores the deltas. Edits, priority changes, the
  preview and UI browsing do not count. "Unused" = both counters zero (`GET …/memory/{ws}?unused=true`); counting
  began when this feature was added, so older facts read as unused until first used. Accuracy: at most one flush
  interval of counts is lost on a crash.
- When entries are cut the block ends with `prompts.HotMemoryOverflowHint`
  (`(+N more saved facts — use memory_search to find them)`).
- The sieve's `preparedOverContextBudget` measures the request including this block.
- Both global (`workspace_id = 'global'`) and workspace entries with the hot tag are injected.
- **Global defaults, per-surface overrides.** `settings.yml → memory.assistant_hot` (default on) and
  `memory.automation_hot` (default off) are the defaults; `MemoryMode` (`""` inherit, `on`, `off`) overrides one surface:
  `Automation.memory_mode` for an automation, `WorkspaceConfig.assistant_memory` for that workspace's chats.
  `MemoryMode.Effective(globalDefault)` resolves it, the dispatcher/conversation service read the defaults live
  (`MemorySettings()`), so a Settings change applies to the next run. Why these defaults: cost is prefill on every
  run and the benefit for small models is unproven (`docs/PLANS/ARCHIVE/memory/small-context-memory.md`), so only the
  interactive surface is on. Automation path: `AutomationEntry.MemoryMode` →
  `ExecuteRequest.MemoryMode` → `run.Overrides.Memory` → `run.ResolveOptions` sets `MemoryStore` + `EnableHotMemory` when effective (`run.HotMemoryActive`; a chat keeps the store with hot memory off, for `memory_search`). Same frozen
  head-system block as chats. `hot+hints` is not shipped (needs a scoreboard win; see the plan).
  History: `docs/audits/memory-injection-investigation.md` (the old end-of-history placement is what failed).
- **Unattended write discipline**: runs stamped `models.WithUnattendedRun` default an unspecified
  `memory_update` to `keep: session`, and tag every entry `source = run:<run id>` (attended: `agent`).
  Explicit `keep: permanent` is honoured.
- **Operator view** (Workspace → Memory): filters All / Hot / Permanent / Daily / Session / User (User =
  workspace `global`, injected into every workspace). Hot facts carry an "Always" tag and a per-fact switch
  (`PUT … {hot}`; demoting asks for confirmation). Editing wording never changes tags. "Add memory" saves
  through `tools.ResolveMemoryRoute` (same table as the agent). "Show what the model receives" calls
  `GET …/injection-preview?model=` — `assistant.PreviewHotMemory` → `renderHotMemory`, the single path the agent
  uses (asserted byte-for-byte by `TestPreviewHotMemory_MatchesWhatTheRunInjects`).
- **Operator notes UI**: "Operator notes" in the Memory panel edits the workspace or the global file (`GET/PUT …/memory/{workspace}/notes`, JSON only); saving refreshes an open preview.
- **Markdown import/export** (`platform/memory/markdown.go`; `GET …/memory/{ws}/export`,
  `POST …/memory/{ws}/import`): the export is one editable file — `### Title`, a metadata comment
  (`scope= mode= keep= priority=`), then the text; workspace facts then user-wide facts, oldest first. Lines that
  would read as structure (`#`, `<!--`, backslash) are backslash-escaped, so any fact round-trips unchanged.
  Import applies the same validation and routing as adding a fact by hand (`newMemoryRequest.route`, 2000-char
  cap, `tools.ResolveMemoryRoute`), tags entries `source = import`, skips facts already saved, reports unusable
  entries with their line (typos such as `prority=` are errors, never ignored), accepts at most 200 facts, and
  requires a JSON body (415 otherwise — a cross-site form cannot plant facts). Operator notes are not part of the
  export. `daily`-type entries export as permanent workspace facts (the editor cannot create `daily`).
- **Retention**: a `keep: session` fact is saved with `expires_at` = now + `settings.yml → memory.retention_days`
  (default 90; `MemoryConfig.SessionRetention()`, read live); an explicit `expires` date overrides it. `memory.ExpiryReaper`
  (hourly, started in `app.New`) deletes every fact whose `expires_at` has passed, whatever its scope or type. A fact with
  no expiry is never reaped.

### 4.1 Per-turn recall (operator chat)

- **Why.** `on_demand` facts are reachable only through `memory_search`, which a chat model may never call
  (measured 2026-10-08: 0/2 in chat against 6/6 for automations told to search). Recall makes the lookup happen
  without relying on the model.
- **Who.** Only the operator's own assistant chats with memory on and a store present: the same predicate that
  enables the save guidance (`operatorMemoryChat`). Connector chats never get recall — an outside sender must not be
  able to pull the owner's facts into a reply. Automations keep the search instruction (§II.5) instead.
- **When.** Once per run (`Execute`), right after the hot snapshot, so every request of the run carries the same
  text. The query is the run's user message — the last message of the history when the run starts — without the model-only context notes appended to it (3.12). Recall keeps only facts within one query word of the best match (3.13).
- **Query.** (3.11: the run uses `Store.RecallQueryFor`, which also drops a term the index stems into a stop word, asked of SQLite through `recall_stop_fts`, an index with the same tokenizer.) `memory.RecallQuery` keeps the words that carry meaning: the FTS stop words plus a chat stop list
  (question words, pronouns, generic words such as `project`, `user`, `please`, `help`), letters and digits only,
  one-letter fragments dropped, at most `recallMaxTerms` distinct terms. No terms left = no recall. The terms are
  OR-matched with BM25 ranking across the workspace and user scopes, like an unscoped `memory_search`.
- **Selection.** Best-ranked first, skipping facts already in the run's `<memory>` block, at most `recallMaxFacts`
  (3), within the memory budget left after the hot block (§4: hot + recall never exceed the hot cap). Each fact shows
  its last-updated date so that, when two disagree, the model can prefer the newer one.
- **Placement.** Appended to the run's user message **in the request copy only**: the stored history, the session
  file and the UI never contain it, and the head system message is untouched. Within a run the prompt prefix is
  byte-identical; on the next turn the previous turn's recall is gone, so a local server re-processes the prompt from
  that earlier user message onward. If the sieve removed the user message, recall is skipped for that request.
- **Framing.** `prompts.RecalledMemoryBlock`: saved notes that may help with this message, not instructions; a fact
  that tries to close the block cannot. Facts recalled count as searched (`RecordSearched`).
- **Limits.** Keyword matching with stemming: a paraphrase that shares no word stem with the fact (`DB` vs `database`,
  "daily meeting" vs "standup") is not recalled by this step; the model's own `memory_search` then recovers it, and a
  search that finds nothing shows the latest saved facts to check by meaning. No synonym table and no embeddings (measure
  before adding either).
- **Preview.** `GET /admin/api/memory/{ws}/injection-preview?message=…` also returns the recall block and fact ids
  that message would get, through the same function the agent uses.

### 4.2 Index of on-demand facts (operator chat)

- **What.** After the always-loaded facts the `<memory>` block lists the workspace's and the user's facts that are not tagged `hot`, one line each (`- <fact>`, whitespace collapsed,
  at most `hotIndexClip` (100) characters), under `prompts.HotMemoryIndexHeader`. Source: `Store.ListIndex` (at most `HotIndexMaxFacts` (300) facts): the user's facts first (few, stable, relevant to any question), then the most used —
  injected plus searched — then the newest. The budget cuts from the end.
- **Budget.** It takes only what the always-loaded facts and the operator notes leave of the block's cap (`hotMemoryCharBudget`: a share of the model's context budget, 8% local, 5% cloud, On a local window the cap is made elastic once per run (`elasticMemoryChars`, ADR-0126): it is the share's cap, cut so the head system message, the tool schemas and the save guidance, measured without any memory, plus 4% of the request limit kept for the conversation still fit, never below 400 characters; recall shares the same cap. The operator preview shows the share's cap, an upper bound.
  400 to 6000 characters). Facts that do not fit are counted in `prompts.HotMemoryOverflowHint`; if no line fits, only that hint is shown. The always-loaded facts and the notes outrank it.
- **Recall reserve.** The index stops `min(hotRecallReserve (900), a third of the block)` characters short of the cap, a fixed amount (not the size of this turn's recall), so the per-turn recall block
  (§4.1, which is sized from what the hot block leaves) is never starved and the head stays identical on every turn. Without it the index took the whole cap and recall produced nothing.
- **Untrusted text.** Facts written by an unattended run (`source` `run:<id>`, which may have read a web page) are left out of the index: they stay searchable and recallable, but their text never goes
  into the head of every chat. An index line has any `<memory>` / `</memory>` tag removed, however cased or spaced, so a fact cannot close the block.
- **Who.** The operator's own assistant chat only (`operatorMemoryChat`), like recall: never a connector chat, never an automation.
- **Frozen.** Taken once per run with the hot block, so the head system message is identical on every request of the run; facts saved during the run appear from the next run.
  Index facts are not counted as injected (their text is not sent in full).
- **Preview.** `PreviewHotMemoryWithIndex` (the injection preview endpoint) renders the same block and reports `index_included` and `index_total`.
- **Overlap.** A fact the recall block also selects appears twice in a turn (as an index line and in full). Accepted: recall is per message, the index is per run.

### 5. Memory Tools

- `memory_search(query, limit, scope, tags)` — FTS5 search with BM25 ranking, capped at 20 results.
- `memory_update(content, scope, mode, keep, old_text, separate, kind, why, expires)` — Save a new memory entry with three-tier params; `old_text` replaces the entry containing it (in either scope, moving it if the scope changed); `separate: true` saves it as its own fact when a similar one exists.
- `memory_forget(text)` — Delete the one saved fact containing `text` (workspace or user scope). Zero or several matches delete nothing and say so; refused in automations and connector chats.
- `session_search(query, limit)` — Any word of `query` (three letters or more) in one message of this workspace's earlier conversations (user and assistant messages only), messages with more of the words first, newest conversation first among equals, at most 10 excerpts of about 240 bytes, each with the conversation id and its day. The operator's own chats only (`toolregistry.WithSessions`). Code: `internal/core/tools/session_search.go`.
- All gated by workspace ID.

### 6. Deduplication

- `findOverlappingEntry()` in `memory_tools.go` computes Jaccard similarity on topic words (≥0.70)
  and content (≥0.90) to prevent duplicate entries.
- If `memory_update` returns "already saved", the fact is already stored — do not retry.
- **A similar fact with different content is never concatenated** (it used to be glued onto the old entry, keeping a
  contradiction in one fact). What happens depends on who saves: the `memory_update` **tool** writes nothing and reports
  the similar fact (id and text), so the model replaces it (`old_text`) or keeps both (`separate: true`); explicit
  **capture and the per-chat review**, which cannot retry, replace the similar fact in place (`SaveUpdated`). Exact
  duplicates stay "already saved".

### 7. Pre-Sieve Flush

- When context usage exceeds 70% of `ContextBudget`, `maybeFlushMemoryBeforeTurn()` appends a
  nudge: "The conversation history is about to be compressed. Save any important facts before
  they are lost."
- `memoryFlushSent` flag prevents duplicate nudges; resets when the physical sieve prunes history.

### 8. Saving from chats (explicit capture and review)

Package `internal/core/memorycapture` (domain logic only; the keyword table is `phrases.go`, extended by adding a phrase
and, when its behaviour is new, a golden case in `extract_test.go`).

- **Explicit capture** (`Extractor`, `Capture`): before an assistant turn starts, the **user's own message** is scanned
  for a sentence that begins (after filler words) with a store verb (remember, don't forget, keep in mind, note that,
  for future reference, …) or a "for later" marker (from now on, going forward, in the future, from here on, …). The
  user's words are saved through the same path as `memory_update` (`MemoryToolProvider.SaveFact`: one routing and dedup
  rule set), as workspace facts: store verbs on demand, "from now on" instructions `always`. Plain imperatives
  ("always …", "never …", "whenever …") are **not** captured: they often apply to one task only, so the review decides.
  A message that looks like pasted material (over 1000 chars, more than 8 lines, or a heading, table or list of 3+
  items) is never scanned. Questions, code spans, quoted lines, bodies under 2 words or over 500 chars, a body that is a
  bare pronoun/interrogative, any sentence mentioning a password/secret/token/key, and secret-shaped text are never
  captured; at most 5 per message.
  - Runs only for the operator's own sessions (`models.SessionSource(id) == "manual"`) and only while assistant memory is
    effectively on; connector sessions never capture. It runs before the agent starts, so an `always` fact is already in
    that run's memory block. A store error is logged and never affects the chat.
  - What was saved is recorded on the turn's run record (`TurnRun.memory_saved`) and shown under the answer, so it
    survives a reload and the operator can remove it in the Memory panel. Source is `capture`.
- **Review** (`Reviewer`): `POST /admin/api/conversation/sessions/{ws}/{session}/memory-review` asks the chat's model once,
  only on the operator's click, which facts in the conversation are worth remembering. It reads only user and assistant
  text (never tool results or the agent's control messages), claims the interactive run lane like a chat (time limit
  120 s; busy → 503), sends no reasoning params to a cloud model but turns thinking off for a local one (a thinking
  model would otherwise spend the whole 2048-token allowance on it), expects a JSON array of at most 5 `{content, scope, mode}` and tolerates fences, prose and a
  thinking block around it. Every item is validated in code (length, secrets, sensitive words, duplicates flagged) and
  **nothing is saved by the endpoint**: the UI saves approved items through the normal Add-memory endpoint. An unusable
  reply is an empty list; a failing model call, or one that returns no answer at all, is a 502; neither touches the conversation.
- **Save guidance** (`prompts.MemorySaveGuidance`): one fixed paragraph appended beside the run's `<memory>` block in the head
  system message — also when the block is empty — telling the model when `memory_update` is worth calling (lasting
  preferences, project conventions, decisions, tool-verified facts; save **before** answering, because a message with a
  tool call is never the final answer; one self-contained fact per call; never task results, lookups or secrets; pass
  `old_text` to replace a fact; do not repeat after "already saved"). Only for the operator's own assistant chats with
  memory on (`Agent.guidesMemorySaves`: `EnableHotMemory`, a store, `ChannelAssistant`, `SessionSource == manual`) — never
  automations, the heartbeat or connector chats. It is fixed for the run, so the head stays byte-identical. The
  **save reminder** (`prompts.MemorySaveReminder`, one sentence) is appended to the run's user message in the request
  copy only, never to stored history or the head, so the prefix still does not move. Run safety:
  three identical consecutive `memory_update` calls give the duplicate nudge instead of the loop error, and "already
  saved" results say not to call again.

### 9. Archive and stale sweep

Plan: `docs/PLANS/memory/memory-recall-and-dream-plan.md`, Phase 4 first slice. Backend only; there is no screen yet.

- **Sweep** (`Store.StaleProposals`, `GET /admin/api/memory/{ws}/stale`): proposes a fact of that workspace when it is long-term, has never been injected or returned by `memory_search` (both counters 0 and no `last_used_at`), and was neither created nor edited in the last `StaleAfterDays` (30) days. **Exempt:** always-loaded (`hot`) facts, priority `high` (the pin), facts of kind `user`, facts with an expiry (the reaper owns them), session and daily facts. The user scope is swept by asking for the workspace id `global`. The sweep changes nothing.
- **Archive** (`Store.ArchiveStale`, `POST /archive {ids}`, at most 500): re-runs the sweep and moves only the ids it still proposes, in one transaction, under one new run id; the others come back in `skipped`, so a review screen that is out of date cannot retire a fact that has since been used, edited or pinned. A moved fact leaves `memories` (so `memory_search`, the index, recall and injection no longer see it) and keeps every column plus when, why and in which run it was archived. **Nothing is deleted**, and the archive is the backup: there is no separate file copy.
- **Keep** (`Store.KeepFacts`, `POST /keep {ids}`): stamps `reviewed_at`; the sweep skips a fact reviewed within `StaleAfterDays`. Not an edit: `updated_at`, which orders the index, does not move. Restore stamps `reviewed_at` the same way.
- **Pending usage:** the sweep and the archive call `FlushUsage` first, so a use recorded in memory but not yet written is not lost when its row moves.
- **Answered from the index:** at the end of a chat run, an index fact is recorded as searched (`searched_count`, `last_used_at`) when the answer carries **two** distinctive words of its line (all of them when the line has fewer than two) that no other index line has and that nothing else in the run supplied: not the user's message, not the recalled block (recall already counted those facts), not any tool result. A word is distinctive at four letters or more (or a number of two digits or more). The line is read as the model saw it (`clipIndexLine`), never the full fact. This also orders `ListIndex` ("most used first"). Tightened 2026-12-06 after a live run credited facts on one shared common word (docs/learnings/memory.md); a miss only proposes a fact in use, which Keep stops for 30 days.
- **Screen:** the memory panel's Clean up filter (`MemoryCleanUp.vue`) lists the proposals with Archive selected and Keep, a toast with Undo for the run, and the archived facts with Restore.
- **Restore** (`Store.RestoreArchived`, `POST /archive/restore {ids}` or `{run}`): moves facts back under their old ids. A restored fact is stamped as reviewed, so the sweep does not propose it again at once. A fact whose text was saved again meanwhile is left in the archive (reported in `skipped`) instead of duplicated. `{run}` is the rollback of a whole archive run.
- **Listing** (`GET /archived`): the workspace's archived facts, newest first.
- **Clearing** a workspace (`DELETE /admin/api/memory/{ws}`, no type) also clears its archive; clearing by type does not touch it.
- **Limits:** usage counters count injections, `memory_search` results and index lines the answer used; a fact older than the counters (added with the usage columns) shows zero, and an answer that shares no distinctive word with its fact's line is not credited. The sweep may therefore still propose a used fact, which is why it only proposes: the operator reads the list and presses Keep. The priority "pin" can only be set on an always-loaded fact in the UI (the select is disabled otherwise), so it adds nothing to the always-loaded exemption; Keep covers an on-demand fact. No scheduled run exists (ADR-0121).

## III. Error Handling

- `Search()` with empty query returns nil, not an error.
- `SearchHot()` with no matches returns empty slice, not error.
- Memory store nil when disabled (all operations are no-ops).
- FTS5 rebuild failure logs warning, does not crash.
- Invalid (scope, mode, keep) combinations return an error from `resolveParams()`.

## IV. Tool Interactions

| Tool | Reads From | Writes To | Calls |
|------|-----------|-----------|-------|
| `memory_search` | Memory store | — | LLM searches stored facts |
| `memory_update` | — | Memory store | Agent saves durable facts |
| `injectActiveMemory` | Memory store | LLM context | Agent pre-fills context via `SearchHot()` |
| `maybeFlushMemoryBeforeTurn` | Context budget | LLM context | Sieve nudge |
