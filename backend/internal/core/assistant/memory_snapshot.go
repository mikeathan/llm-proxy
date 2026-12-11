// memory_snapshot.go — the memory a chat showed its model when it began, kept for every later run of the chat.
//
// ADR-0120 froze the <memory> block per run, so a fact saved (or used: the index is ordered by use counts) between two turns
// of one chat changed the head of the next request, and a model server reads again everything after the first byte that
// differs (pitfall 92). The block is now frozen per chat: the first run's block rides on the session, and what changed since
// reaches the model at the end of the user's message, where the recalled facts already ride.
package assistant

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"time"

	"llm-proxy/internal/core/assistant/prompts"
	"llm-proxy/internal/platform/memory"
	"llm-proxy/models"
)

const (
	// maxMemoryChanges and maxMemoryChangeChars bound the note. Past either, the chat takes a fresh snapshot: one read of the
	// prompt, instead of a note that grows on every later turn.
	maxMemoryChanges     = 6
	maxMemoryChangeChars = 900

	// The note opens like every model-only note (prompts.ContextNotePrefix), so what searches the user's message cuts it off and
	// the model does not read a fact's words as the user's.
	memoryChangesHeader = prompts.ContextNotePrefix + " Memory changes since this chat began; the memory section at the top is as it was then.]"
)

// MemorySnapshot is the memory this run showed the model (a new snapshot, or the chat's earlier one), for the caller to keep
// on the session. Nil when the run has no memory store.
func (a *Agent) MemorySnapshot() *models.MemorySnapshot { return a.memorySnap }

// newMemorySnapshot records the block and the facts it shows. Hot facts keep their id, title and stamp; index facts also keep
// the text their one line was cut from, so a later run can still tell which of them an answer drew on.
func newMemorySnapshot(block string, hot, index []memory.MemoryEntry, now time.Time, model string, notes memory.OperatorNotes) *models.MemorySnapshot {
	snap := &models.MemorySnapshot{Block: block, TakenAt: now.UTC(), Model: model, NotesHash: notesHash(notes)}
	for _, e := range hot {
		snap.Facts = append(snap.Facts, models.MemorySnapshotFact{ID: e.ID, WorkspaceID: e.WorkspaceID, UpdatedAt: e.UpdatedAt, Title: e.Title})
	}
	for _, e := range index {
		content := []rune(e.Content)
		if len(content) > hotIndexClip {
			content = content[:hotIndexClip]
		}
		snap.Facts = append(snap.Facts, models.MemorySnapshotFact{ID: e.ID, WorkspaceID: e.WorkspaceID, UpdatedAt: e.UpdatedAt, Index: true, Title: e.Title, Content: string(content)})
	}
	return snap
}

// notesHash fingerprints the operator's notes, which are part of the block.
func notesHash(notes memory.OperatorNotes) string {
	sum := sha256.Sum256([]byte(notes.Text()))
	return hex.EncodeToString(sum[:8])
}

// restoreMemorySnapshot makes the run carry the chat's earlier block. It reports false when the run should take a fresh
// snapshot instead: it is not the operator's own chat (a connector chat has no note to say what changed), the model is another
// one, the operator's notes were edited, the block no longer fits the run's cap, or too much has changed.
func (a *Agent) restoreMemorySnapshot(ctx context.Context, snap *models.MemorySnapshot) bool {
	if !a.operatorMemoryChat() || snap.Model != a.config.ModelName {
		return false
	}
	// A notes file that cannot be read is no reason to start over: the chat keeps its block.
	if notes, err := a.deps.MemoryStore.OperatorNotes(ctx, a.config.WorkspaceID); err == nil && notesHash(notes) != snap.NotesHash {
		return false
	}
	if limit := a.runS.prompt.memoryCap; limit > 0 && len(snap.Block) > limit {
		return false
	}
	note, ok := a.memoryChangeNote(ctx, snap)
	if !ok {
		return false
	}
	a.runS.prompt.memoryBlock = snap.Block
	a.runS.prompt.memoryChanges = note
	a.runS.prompt.hotIDs = map[int64]bool{}
	a.runS.prompt.indexShown = nil
	var sent []memory.MemoryEntry
	for _, f := range snap.Facts {
		entry := memory.MemoryEntry{ID: f.ID, WorkspaceID: f.WorkspaceID, Title: f.Title, Content: f.Content}
		if f.Index {
			a.runS.prompt.indexShown = append(a.runS.prompt.indexShown, entry)
			continue
		}
		a.runS.prompt.hotIDs[f.ID] = true
		sent = append(sent, entry)
	}
	// Every run counts the facts it sent, as before the block was kept per chat (ADR-0120); the usage key is workspace and id.
	a.deps.MemoryStore.RecordInjected(sent)
	a.memorySnap = snap
	return true
}

// memoryChangeNote says what was saved, edited or removed since snap was taken. ok is false when that is more than a note
// should carry. A store that cannot be read gives no note: the chat keeps its block.
func (a *Agent) memoryChangeNote(ctx context.Context, snap *models.MemorySnapshot) (note string, ok bool) {
	hot, err := a.deps.MemoryStore.SearchHot(ctx, a.config.WorkspaceID)
	if err != nil {
		return "", true
	}
	current := append(hot, a.indexForRun(ctx)...)
	lines := append(changedFactLines(snap, current), a.removedFactLines(ctx, snap, current)...)
	if len(lines) == 0 {
		return "", true
	}
	note = memoryChangesHeader + "\n" + strings.Join(lines, "\n")
	if len(lines) > maxMemoryChanges || len(note) > maxMemoryChangeChars {
		return "", false
	}
	return note, true
}

// changedFactLines lists the current facts that are new since snap (saved at or after it was taken) or whose stamp is not the
// one snap holds. A fact that merely moved into the lists because use counts reordered them is older than the snapshot: not new.
func changedFactLines(snap *models.MemorySnapshot, current []memory.MemoryEntry) []string {
	stamp := make(map[int64]string, len(snap.Facts))
	for _, f := range snap.Facts {
		stamp[f.ID] = f.UpdatedAt
	}
	since := snap.TakenAt.UTC().Truncate(time.Second)
	var lines []string
	for _, e := range current {
		was, inSnap := stamp[e.ID]
		if (inSnap && e.UpdatedAt != was) || (!inSnap && storedAtOrAfter(e.UpdatedAt, since)) {
			lines = append(lines, "- saved or changed: "+clipIndexLine(factText(e)))
		}
	}
	return lines
}

// removedFactLines names the snapshot's facts that no longer exist. Absent from the current lists is not gone (the index is cut
// by use count and the budget), so each is looked up: only a fact the store cannot find is removed.
func (a *Agent) removedFactLines(ctx context.Context, snap *models.MemorySnapshot, current []memory.MemoryEntry) []string {
	present := make(map[int64]bool, len(current))
	for _, e := range current {
		present[e.ID] = true
	}
	var lines []string
	for _, f := range snap.Facts {
		if present[f.ID] {
			continue
		}
		if e, err := a.deps.MemoryStore.Get(ctx, f.WorkspaceID, f.ID); err == nil && e == nil {
			lines = append(lines, "- removed: "+clipIndexLine(f.Title))
		}
	}
	return lines
}

// storedAtOrAfter reports whether a store timestamp is at or after t; one that cannot be read counts as not. The driver hands
// back RFC 3339 for a DATETIME column; the plain SQLite layout is accepted too, for a row read another way.
func storedAtOrAfter(stored string, t time.Time) bool {
	for _, layout := range []string{time.RFC3339, "2006-01-02 15:04:05"} {
		if at, err := time.ParseInLocation(layout, stored, time.UTC); err == nil {
			return !at.Before(t)
		}
	}
	return false
}
