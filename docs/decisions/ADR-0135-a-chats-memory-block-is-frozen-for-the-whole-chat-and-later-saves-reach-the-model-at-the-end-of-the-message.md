---
id: ADR-0135
title: A chat's memory block is frozen for the whole chat, and later saves reach the model at the end of the message
status: accepted
date: 2026-12-11
subsystems: [memory, agent-loop]
supersedes:
superseded_by:
---

# ADR-0135: A chat's memory block is frozen for the whole chat, and later saves reach the model at the end of the message

## Context
A model server reuses its prompt cache only up to the first byte two requests differ, and a hybrid model (Qwen3.6 35B A3B) restores state only at saved checkpoints (pitfall 92). ADR-0120 froze the `<memory>` block **per run**, so every turn of a chat rebuilt it. The block sits in the head system message, so anything that changed it between two turns made the next request a full re-read:

- a fact saved, edited or removed between turns (seen once in 22 follow-ups of the 2026-12-05 sample, and in the scripted test: system message diverges at byte 1084 of 2286);
- a use count: the index is ordered by `injected_count + searched_count` (`listIndexSQL`), and recall and index credit raise those counts after a run, so a run that recalled a fact can reorder, or re-cut, the next run's index with nothing saved.

Measured on recorded requests of two local chats (2026-12-11, `core-refinement-roadmap-2026-12-11.md`): the break that remained after this decision sat at the previous turn's user message, which loses its model-only notes (time note with calendar about 1,060 characters, save reminder 466, recall block), and then at the first older tool result that the request-time sieve or request-size shrinker cuts (`sieve.go`, `request_size.go`; the stored session keeps results whole, pitfall 63).

## Decision
We will freeze the block for the whole conversation.

1. The first run of the operator's own conversation takes the snapshot as before and hands it back (`Agent.MemorySnapshot()`); the chat service keeps it on the session (`models.AssistantSession.Memory`: the block, when it was taken, the model, a hash of the operator's notes, and each fact it shows with its stamp). A connector chat keeps per-run memory: it takes no note on its user message, so a frozen block could never be told stale. Every later run carries that block unchanged (`restoreMemorySnapshot`, `assistant/memory_snapshot.go`), so a restart or a reload does not rebuild it from current memory, and the order of the index is frozen with its content.
2. What changed since reaches the model at the end of the run's user message, where the recall block already rides: a short note, "Memory changes since this chat began", with one line for each fact saved or edited since and each fact removed. It is computed from the store on every turn, so it is the same bytes until something changes again.
3. A run takes a **fresh snapshot** (one re-read of the prompt) instead when more than six facts changed, the note would pass 900 characters, the stored block no longer fits the run's cap, the run is on another model (another window, and no cache to keep), or the operator's notes were edited (they are in the block).
4. Same path for local and cloud: nothing is switched on by workload class. Every provider caches by byte prefix.
5. This amends ADR-0120 item 2 ("taken once per run"; "facts saved during a run show from the next run"): the index is taken once per chat, and a fact saved mid-chat shows as a note at once, in the index of the next chat. Every run still counts the hot facts it sent (`RecordInjected`), as before. The note opens with `prompts.ContextNotePrefix` and counts as evidence for index credit.

## Consequences
- A save, an edit, a removal or a use count no longer moves the head: the scripted test's turn 3 diverges at message 5 instead of message 0, and `TestPromptPrefixStable_AcrossChatTurns` asserts the system message is the same on every turn.
- The model sees a saved fact in a note, not in its index, until the next chat. A recall eval of facts saved mid-chat is owed (see `docs/audits/2026-12-06-memory-recall-measure.md`); until then this is not proven to answer as well.
- A conversation file now holds the block (up to the memory cap, 6,000 characters) and a line per fact shown in the index. The session GET and rename responses leave it out; the file on disk has it.
- New chats still pay one re-read per memory change across chats. That is accepted.

## Alternatives considered
- **Keep each past user message's notes on the stored message (as sent).** Measured on two local chats: restoring the notes moves the first break only from message 1 to message 3 (the first truncated tool result), a gain that looks like about 300 tokens (a bound read off the recorded requests; the replay on a server was **not run**), and every later request would carry about 1,500 characters more per past turn on a window the sieve already trims. Not built. **Revisit once step 3b is settled:** the gain is small only because an older tool result, cut at request time, breaks the prefix first.
- **Move all notes to one trailing message.** A request in a tool loop would then diverge from the one before at the note, on every step, instead of once per turn.
- **Freeze per run (ADR-0120).** What this replaces.

## Links
- Plan: `docs/PLANS/cross-cutting/core-refinement-roadmap-2026-12-11.md` (steps 1 to 3); pitfall 92; ADR-0120.
- Code: `backend/internal/core/assistant/memory_snapshot.go`, `hot_memory.go` (`snapshotHotMemory`), `chat/conversation_service.go`.
- SPEC: `docs/SPECS/memory.md` §4 (3.14).
