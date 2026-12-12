package memory

import (
	"context"
	"testing"
	"time"
)

func seedFact(t *testing.T, s *Store, ws, content string, tags []string) int64 {
	t.Helper()
	id, err := s.Insert(context.Background(), NewEntry{WorkspaceID: ws, MemoryType: LongTerm, Title: content, Content: content, Tags: tags, Source: "agent"})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestDuplicateGroups_SameTextOnceKeepsTheUsedOneAndOffersTheCopies(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	first := seedFact(t, s, "ws", "We deploy through the vertex host.", nil)
	second := seedFact(t, s, "ws", "we  deploy through the VERTEX host", nil)
	_ = seedFact(t, s, "ws", "A different fact about the staging database port", nil)
	if _, err := s.db.Exec(`UPDATE memories SET injected_count = 3 WHERE id = ?`, second); err != nil {
		t.Fatal(err)
	}
	groups, err := s.DuplicateGroups(ctx, "ws")
	if err != nil {
		t.Fatal(err)
	}
	if len(groups) != 1 || groups[0].Keep.ID != second || len(groups[0].Copies) != 1 || groups[0].Copies[0].ID != first {
		t.Fatalf("groups = %+v; the used fact stays, the unused copy is offered", groups)
	}
}

func TestDuplicateGroups_NearTextIsGroupedButDifferentFactsAreNot(t *testing.T) {
	s := newTestStore(t)
	a := seedFact(t, s, "ws", "The staging database runs on port 5433 behind the vertex host", nil)
	b := seedFact(t, s, "ws", "The staging database runs on port 5433 behind the vertex host today", nil)
	c := seedFact(t, s, "ws", "The staging database runs on port 5434 behind the other host", nil)
	groups, err := s.DuplicateGroups(context.Background(), "ws")
	if err != nil {
		t.Fatal(err)
	}
	if len(groups) != 1 {
		t.Fatalf("groups = %+v", groups)
	}
	ids := map[int64]bool{groups[0].Keep.ID: true}
	for _, c := range groups[0].Copies {
		ids[c.ID] = true
	}
	if !ids[a] || !ids[b] || ids[c] {
		t.Fatalf("a and b are one fact said twice, c is a different one (ports differ): %v", ids)
	}
}

func TestDuplicateGroups_PinnedAndAlwaysLoadedStayAndOtherWorkspacesAreNotMixed(t *testing.T) {
	s := newTestStore(t)
	plain := seedFact(t, s, "ws", "Answer in short sentences please", nil)
	hot := seedFact(t, s, "ws", "Answer in short sentences please.", []string{HotTag})
	_ = seedFact(t, s, "other", "Answer in short sentences please", nil)
	groups, err := s.DuplicateGroups(context.Background(), "ws")
	if err != nil {
		t.Fatal(err)
	}
	if len(groups) != 1 || groups[0].Keep.ID != hot || groups[0].Copies[0].ID != plain {
		t.Fatalf("an always-loaded fact is the one kept: %+v", groups)
	}
}

func TestArchiveDuplicates_ArchivesOnlyCopiesAndSkipsTheKeeper(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	keep := seedFact(t, s, "ws", "Backups run at 03:00 every night", nil)
	copyID := seedFact(t, s, "ws", "backups run at 03:00 every night.", nil)
	if _, err := s.db.Exec(`UPDATE memories SET injected_count = 1 WHERE id = ?`, keep); err != nil {
		t.Fatal(err)
	}
	run, res, err := s.ArchiveDuplicates(ctx, "ws", []int64{copyID, keep}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if run == "" || len(res.Archived) != 1 || res.Archived[0] != copyID || len(res.Skipped) != 1 || res.Skipped[0] != keep {
		t.Fatalf("run %q, result %+v: the copy goes, the keeper is skipped", run, res)
	}
	if got, _ := s.Get(ctx, "ws", keep); got == nil {
		t.Fatal("the keeper must stay")
	}
	if _, _, err := s.RestoreArchived(ctx, "ws", nil, run); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Get(ctx, "ws", copyID); got == nil {
		t.Fatal("the run can be undone")
	}
}
