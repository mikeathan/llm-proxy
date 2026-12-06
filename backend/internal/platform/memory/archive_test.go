package memory

import (
	"context"
	"testing"
	"time"
)

// seedAged inserts a long-term fact and backdates it, so the sweep's age rule can be tested.
func seedAged(t *testing.T, s *Store, ws, content string, tags []string, days int) int64 {
	t.Helper()
	id, err := s.Insert(context.Background(), NewEntry{WorkspaceID: ws, MemoryType: LongTerm, Title: content, Content: content, Tags: tags, Source: "agent"})
	if err != nil {
		t.Fatal(err)
	}
	old := time.Now().UTC().AddDate(0, 0, -days).Format(sqliteDateTimeFormat)
	if _, err := s.db.Exec(`UPDATE memories SET created_at = ?, updated_at = ? WHERE id = ?`, old, old, id); err != nil {
		t.Fatal(err)
	}
	return id
}

func proposedIDs(t *testing.T, s *Store, ws string) map[int64]bool {
	t.Helper()
	ps, err := s.StaleProposals(context.Background(), ws, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	out := map[int64]bool{}
	for _, p := range ps {
		out[p.ID] = true
	}
	return out
}

func TestStaleProposals_OnlyUnusedOldFactsAreProposed(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	stale := seedAged(t, s, "ws", "old and never used", nil, StaleAfterDays+1)
	young := seedAged(t, s, "ws", "recent", nil, 3)
	used := seedAged(t, s, "ws", "old but searched", nil, 90)
	if _, err := s.db.Exec(`UPDATE memories SET searched_count = 1 WHERE id = ?`, used); err != nil {
		t.Fatal(err)
	}
	injected := seedAged(t, s, "ws", "old but injected", nil, 90)
	if _, err := s.db.Exec(`UPDATE memories SET injected_count = 2, last_used_at = datetime('now') WHERE id = ?`, injected); err != nil {
		t.Fatal(err)
	}
	edited := seedAged(t, s, "ws", "old, edited yesterday", nil, 90)
	if _, err := s.db.Exec(`UPDATE memories SET updated_at = datetime('now', '-1 day') WHERE id = ?`, edited); err != nil {
		t.Fatal(err)
	}
	other := seedAged(t, s, "other-ws", "another workspace", nil, 90)

	got := proposedIDs(t, s, "ws")
	if !got[stale] || len(got) != 1 {
		t.Fatalf("want only fact %d proposed, got %v (young %d used %d injected %d edited %d other %d)", stale, got, young, used, injected, edited, other)
	}
	ps, _ := s.StaleProposals(ctx, "ws", time.Now())
	if ps[0].Reason == "" {
		t.Error("a proposal must say why it is proposed")
	}
}

func TestStaleProposals_ExemptionsAreNeverProposed(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	hot := seedAged(t, s, "ws", "always loaded", []string{HotTag}, 90)
	pinned := seedAged(t, s, "ws", "pinned by priority", nil, 90)
	if err := s.SetPriority(ctx, "ws", pinned, PriorityHigh); err != nil {
		t.Fatal(err)
	}
	about := seedAged(t, s, "ws", "about the person", nil, 90)
	if _, err := s.db.Exec(`UPDATE memories SET kind = 'user' WHERE id = ?`, about); err != nil {
		t.Fatal(err)
	}
	expiring := seedAged(t, s, "ws", "expires on its own", nil, 90)
	if _, err := s.db.Exec(`UPDATE memories SET expires_at = datetime('now', '+5 days') WHERE id = ?`, expiring); err != nil {
		t.Fatal(err)
	}
	session := seedAged(t, s, "ws", "session fact", nil, 90)
	if _, err := s.db.Exec(`UPDATE memories SET memory_type = 'session' WHERE id = ?`, session); err != nil {
		t.Fatal(err)
	}
	if got := proposedIDs(t, s, "ws"); len(got) != 0 {
		t.Fatalf("hot %d, pinned %d, user-kind %d, expiring %d and session %d facts must be exempt, got %v", hot, pinned, about, expiring, session, got)
	}
}

func TestArchive_MovesFactsOutOfEverySearchAndRestoreBringsThemBack(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	id := seedAged(t, s, "ws", "the harbor gateway address", nil, 90)
	keep := seedAged(t, s, "ws", "the harbor ferry timetable", nil, 90)
	if _, err := s.db.Exec(`UPDATE memories SET searched_count = 1 WHERE id = ?`, keep); err != nil {
		t.Fatal(err)
	}

	run, res, err := s.ArchiveStale(ctx, "ws", []int64{id, keep}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if run == "" || len(res.Archived) != 1 || res.Archived[0] != id || len(res.Skipped) != 1 || res.Skipped[0] != keep {
		t.Fatalf("only the stale fact may be archived; the other is skipped: run=%q res=%+v", run, res)
	}
	if e, _ := s.Get(ctx, "ws", id); e != nil {
		t.Fatal("an archived fact must leave the live table")
	}
	hits, err := s.Search(ctx, "ws", "harbor", 10)
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range hits {
		if h.ID == id {
			t.Fatal("an archived fact must not be found by search")
		}
	}
	listed, err := s.ListArchived(ctx, "ws")
	if err != nil || len(listed) != 1 || listed[0].ID != id || listed[0].Run != run || listed[0].ArchivedAt == "" {
		t.Fatalf("archive list: %+v err=%v", listed, err)
	}

	n, skipped, err := s.RestoreArchived(ctx, "ws", []int64{id}, "")
	if err != nil || n != 1 || len(skipped) != 0 {
		t.Fatalf("restore: n=%d skipped=%v err=%v", n, skipped, err)
	}
	back, _ := s.Get(ctx, "ws", id)
	if back == nil || back.Content != "the harbor gateway address" {
		t.Fatalf("restored fact: %+v", back)
	}
	if got := proposedIDs(t, s, "ws"); got[id] {
		t.Fatal("a restored fact must not be proposed again at once: restoring counts as attention")
	}
	if left, _ := s.ListArchived(ctx, "ws"); len(left) != 0 {
		t.Fatalf("a restored fact leaves the archive: %+v", left)
	}
}

func TestArchive_RollbackRestoresAWholeRun(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	a := seedAged(t, s, "ws", "first stale fact", nil, 90)
	b := seedAged(t, s, "ws", "second stale fact", nil, 90)
	run, _, err := s.ArchiveStale(ctx, "ws", []int64{a, b}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	n, _, err := s.RestoreArchived(ctx, "ws", nil, run)
	if err != nil || n != 2 {
		t.Fatalf("rollback of run %s: n=%d err=%v", run, n, err)
	}
}

func TestArchive_RestoreSkipsAFactThatWasSavedAgain(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	id := seedAged(t, s, "ws", "the wifi password lives in the vault", nil, 90)
	if _, _, err := s.ArchiveStale(ctx, "ws", []int64{id}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Insert(ctx, NewEntry{WorkspaceID: "ws", MemoryType: LongTerm, Content: "the wifi password lives in the vault", Source: "agent"}); err != nil {
		t.Fatal(err)
	}
	n, skipped, err := s.RestoreArchived(ctx, "ws", []int64{id}, "")
	if err != nil || n != 0 || len(skipped) != 1 {
		t.Fatalf("a duplicate must not be restored twice: n=%d skipped=%v err=%v", n, skipped, err)
	}
}

func TestArchive_IsScopedToTheWorkspaceAndClearedWithIt(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	id := seedAged(t, s, "ws", "belongs to ws", nil, 90)
	if _, res, _ := s.ArchiveStale(ctx, "other-ws", []int64{id}, time.Now()); len(res.Archived) != 0 {
		t.Fatal("a workspace cannot archive another workspace's fact")
	}
	if _, _, err := s.ArchiveStale(ctx, "ws", []int64{id}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if n, _, _ := s.RestoreArchived(ctx, "other-ws", []int64{id}, ""); n != 0 {
		t.Fatal("a workspace cannot restore another workspace's fact")
	}
	if _, err := s.DeleteAllByWorkspace(ctx, "ws", ""); err != nil {
		t.Fatal(err)
	}
	if left, _ := s.ListArchived(ctx, "ws"); len(left) != 0 {
		t.Fatalf("clearing a workspace must clear its archive too: %+v", left)
	}
}

// A use recorded in memory but not yet flushed must count: archiving the fact would drop the row the flush then updates.
func TestArchive_PendingUsageProtectsAFact(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	id := seedAged(t, s, "ws", "used a minute ago", nil, 90)
	e, _ := s.Get(ctx, "ws", id)
	s.RecordSearched([]MemoryEntry{*e}) // not flushed
	if got := proposedIDs(t, s, "ws"); got[id] {
		t.Fatal("a fact with a pending use must not be proposed")
	}
	if _, res, _ := s.ArchiveStale(ctx, "ws", []int64{id}, time.Now()); len(res.Archived) != 0 {
		t.Fatal("a fact with a pending use must not be archived")
	}
}

func TestKeep_HidesFactsFromTheSweepForAWindowWithoutEditingThem(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	id := seedAged(t, s, "ws", "keep me", nil, 90)
	before, _ := s.Get(ctx, "ws", id)
	n, err := s.KeepFacts(ctx, "ws", []int64{id}, time.Now())
	if err != nil || n != 1 {
		t.Fatalf("keep: n=%d err=%v", n, err)
	}
	if got := proposedIDs(t, s, "ws"); got[id] {
		t.Fatal("a kept fact must not be proposed")
	}
	after, _ := s.Get(ctx, "ws", id)
	if after.UpdatedAt != before.UpdatedAt {
		t.Fatalf("keeping is not an edit: updated_at %q -> %q", before.UpdatedAt, after.UpdatedAt)
	}
	// Past the window it may be proposed again.
	later, _ := s.StaleProposals(ctx, "ws", time.Now().AddDate(0, 0, StaleAfterDays+1))
	if len(later) != 1 {
		t.Fatalf("a kept fact is proposed again after the window: %v", later)
	}
	if n, _ := s.KeepFacts(ctx, "other-ws", []int64{id}, time.Now()); n != 0 {
		t.Fatal("a workspace cannot keep another workspace's fact")
	}
}

func TestRestore_DoesNotFakeAnEdit(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	id := seedAged(t, s, "ws", "restored fact", nil, 90)
	before, _ := s.Get(ctx, "ws", id)
	if _, _, err := s.ArchiveStale(ctx, "ws", []int64{id}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.RestoreArchived(ctx, "ws", []int64{id}, ""); err != nil {
		t.Fatal(err)
	}
	after, _ := s.Get(ctx, "ws", id)
	if after.UpdatedAt != before.UpdatedAt {
		t.Fatalf("restore must keep updated_at (it orders the index): %q -> %q", before.UpdatedAt, after.UpdatedAt)
	}
}

func TestArchive_NothingMovedGivesNoRun(t *testing.T) {
	s := newTestStore(t)
	run, res, err := s.ArchiveStale(context.Background(), "ws", []int64{999}, time.Now())
	if err != nil || run != "" || len(res.Archived) != 0 || len(res.Skipped) != 1 {
		t.Fatalf("run=%q res=%+v err=%v", run, res, err)
	}
}

func TestArchiveAndRestore_ARepeatedIDIsNotReportedAsSkipped(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	id := seedAged(t, s, "ws", "listed twice", nil, 90)
	run, res, err := s.ArchiveStale(ctx, "ws", []int64{id, id}, time.Now())
	if err != nil || len(res.Archived) != 1 || len(res.Skipped) != 0 {
		t.Fatalf("run=%q res=%+v err=%v", run, res, err)
	}
	n, skipped, err := s.RestoreArchived(ctx, "ws", []int64{id, id}, run)
	if err != nil || n != 1 || len(skipped) != 0 {
		t.Fatalf("restore: n=%d skipped=%v err=%v", n, skipped, err)
	}
}
