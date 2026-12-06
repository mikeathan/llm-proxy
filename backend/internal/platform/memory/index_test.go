package memory

import (
	"context"
	"testing"
)

// ListIndex is what the model is shown about the facts it must search for: the workspace's and the user's facts that are
// not always loaded, the most used first and then the newest.
func TestListIndex_OnDemandFactsOfTheWorkspaceAndTheUser(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	add := func(ws, content string, tags []string) int64 {
		id, err := store.Insert(ctx, NewEntry{WorkspaceID: ws, MemoryType: LongTerm, Title: content, Content: content, Tags: tags, Source: "agent"})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	add("ws-1", "workspace fact", nil)
	add("global", "user fact", nil)
	add("ws-1", "always fact", []string{HotTag})
	add("global", "always user fact", []string{HotTag})
	add("ws-2", "another workspace fact", nil)

	got, err := store.ListIndex(ctx, "ws-1", 50)
	if err != nil {
		t.Fatal(err)
	}
	var contents []string
	for _, e := range got {
		contents = append(contents, e.Content)
	}
	want := map[string]bool{"workspace fact": true, "user fact": true}
	if len(got) != len(want) {
		t.Fatalf("index = %v, want only the on-demand facts of ws-1 and the user", contents)
	}
	for _, c := range contents {
		if !want[c] {
			t.Errorf("unexpected fact in the index: %q (always-loaded and other workspaces' facts stay out)", c)
		}
	}
}

// A fact written by an unattended run (it may have read a web page) is searchable and recallable but is never put in the head of
// every chat as an index line.
func TestListIndex_LeavesOutFactsWrittenByUnattendedRuns(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	for _, f := range []struct{ source, content string }{{"agent", "typed by the owner's chat"}, {"run:abc123", "written by an automation"}, {"capture", "saved from a chat review"}} {
		if _, err := store.Insert(ctx, NewEntry{WorkspaceID: "ws-1", MemoryType: LongTerm, Title: f.content, Content: f.content, Source: f.source}); err != nil {
			t.Fatal(err)
		}
	}
	got, err := store.ListIndex(ctx, "ws-1", 50)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range got {
		if e.Content == "written by an automation" {
			t.Errorf("an unattended run's fact must stay out of the index")
		}
	}
	if len(got) != 2 {
		t.Errorf("index has %d facts, want the 2 written in chats", len(got))
	}
}

// Facts about the person are few, stable and relevant to any question, so when the budget cuts the index they are the last to go.
func TestListIndex_TheUsersFactsComeFirst(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	for _, f := range []struct{ ws, content string }{{"ws-1", "workspace one"}, {"global", "user one"}, {"ws-1", "workspace two"}} {
		if _, err := store.Insert(ctx, NewEntry{WorkspaceID: f.ws, MemoryType: LongTerm, Title: f.content, Content: f.content, Source: "agent"}); err != nil {
			t.Fatal(err)
		}
	}
	got, err := store.ListIndex(ctx, "ws-1", 50)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || got[0].Content != "user one" {
		t.Errorf("the user's fact must lead the index, got %+v", got)
	}
}

func TestListIndex_MostUsedFirstThenNewestAndBounded(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	var ids []int64
	for _, c := range []string{"first", "second", "third", "fourth"} {
		id, err := store.Insert(ctx, NewEntry{WorkspaceID: "ws-1", MemoryType: LongTerm, Title: c, Content: c, Source: "agent"})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	// "second" was searched twice and "first" once: they lead, in that order of use.
	store.RecordSearched([]MemoryEntry{{ID: ids[1], WorkspaceID: "ws-1"}})
	store.RecordSearched([]MemoryEntry{{ID: ids[1], WorkspaceID: "ws-1"}, {ID: ids[0], WorkspaceID: "ws-1"}})
	if err := store.FlushUsage(ctx); err != nil {
		t.Fatal(err)
	}
	got, err := store.ListIndex(ctx, "ws-1", 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || got[0].Content != "second" || got[1].Content != "first" {
		var cs []string
		for _, e := range got {
			cs = append(cs, e.Content)
		}
		t.Fatalf("index = %v, want second, first, then the newest, at most 3", cs)
	}
}
