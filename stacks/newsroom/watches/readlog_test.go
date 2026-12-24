package watches

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"llm-proxy-stacks/newsroom/sources"
)

func reasons(es []ReadEntry) map[string]ReadReason {
	out := map[string]ReadReason{}
	for _, e := range es {
		out[e.Title] = e.Reason
	}
	return out
}

func TestReadLogNamesWhatEachRunDidWithEveryItem(t *testing.T) {
	w := feedWatch()
	w.Skip = []string{"sponsored"}
	h := newHarness(t, w)
	one, ad, two := [2]string{"One", "https://e.example/1"}, [2]string{"Sponsored deals", "https://e.example/ad"}, [2]string{"Two", "https://e.example/2"}

	h.fetch.bodies[feedURL] = rss(one)
	h.tick(t, 0) // baseline
	h.fetch.bodies[feedURL] = rss(one, ad, two)
	h.tick(t, time.Hour)

	got := reasons(h.store.ReadLog(0, t0))
	want := map[string]ReadReason{"One": ReasonFirstLook, "Sponsored deals": ReasonSkipped, "Two": ReasonSent}
	if len(got) != len(want) {
		t.Fatalf("read log = %v, want %v", got, want)
	}
	for title, r := range want {
		if got[title] != r {
			t.Errorf("%q: reason %q, want %q (all: %v)", title, got[title], r, got)
		}
	}
}

// verdicts is an analyzer that returns one fixed set of verdicts.
type verdicts struct{ a Analysis }

func (v verdicts) Analyze(context.Context, Input) (Analysis, error) { return v.a, nil }

func TestReadLogRecordsWhatTheModelLeftOutAndCalledARepeat(t *testing.T) {
	w := feedWatch()
	w.LookFor = "new language models"
	h := newHarness(t, w)
	one := [2]string{"Qwen4 released", "https://q.example/qwen4"}
	h.fetch.bodies[feedURL] = rss(one)
	h.tick(t, 0) // baseline: "Qwen4 released" is now in the recent titles
	h.run.Analyzer = verdicts{Analysis{Judged: true, Repeats: map[int]int{1: 1}, Rejects: map[int]string{2: "not about models"}, Matches: map[int]string{3: "a new model"}}}
	h.fetch.bodies[feedURL] = rss(one, [2]string{"Qwen4 is out", "https://r.example/qwen4"}, [2]string{"Cooking tips", "https://c.example/1"}, [2]string{"Gemma 4", "https://g.example/gemma4"})
	h.tick(t, time.Hour)
	got := reasons(h.store.ReadLog(0, t0.Add(time.Minute)))
	want := map[string]ReadReason{"Qwen4 is out": ReasonRepeat, "Cooking tips": ReasonLeftOut, "Gemma 4": ReasonSent}
	if len(got) != len(want) {
		t.Fatalf("read log = %v, want %v", got, want)
	}
	for title, r := range want {
		if got[title] != r {
			t.Errorf("%q: reason %q, want %q (all: %v)", title, got[title], r, got)
		}
	}
}

func TestReadLogCallsAnItemWithNoChannelInTheFeedNotSent(t *testing.T) {
	w := feedWatch()
	w.Channel = ""
	h := newHarness(t, w)
	h.fetch.bodies[feedURL] = rss([2]string{"One", "https://e.example/1"})
	h.tick(t, 0)
	h.fetch.bodies[feedURL] = rss([2]string{"One", "https://e.example/1"}, [2]string{"Two", "https://e.example/2"})
	h.tick(t, time.Hour)
	if got := reasons(h.store.ReadLog(0, t0))["Two"]; got != ReasonInFeed {
		t.Fatalf("reason = %q, want %q", got, ReasonInFeed)
	}
}

func TestReadLogDoesNotClaimSentWhenTheSendFailed(t *testing.T) {
	h := newHarness(t, feedWatch())
	h.fetch.bodies[feedURL] = rss([2]string{"One", "https://e.example/1"})
	h.tick(t, 0)
	h.fetch.bodies[feedURL] = rss([2]string{"One", "https://e.example/1"}, [2]string{"Two", "https://e.example/2"})
	h.fail = errors.New("connector down")
	h.tick(t, time.Hour)
	if r := reasons(h.store.ReadLog(0, t0))["Two"]; r != ReasonInFeed {
		t.Fatalf("a failed send is in the feed, not sent: got %q", r)
	}
}

func TestReadLogHasItsOwnBoundsAndNeverPushesOutTheSeenLedger(t *testing.T) {
	h := newHarness(t, feedWatch())
	now := t0.Add(48 * time.Hour)
	items := make([]sources.Item, MaxReadLog+25)
	for i := range items {
		items[i] = sources.Item{Title: fmt.Sprintf("item %d", i), Link: fmt.Sprintf("https://e.example/%d", i), Source: "Example"}
	}
	seenBefore := h.store.SeenCount(h.id)
	if err := h.store.RecordRead(h.id, now, ReadGroup{Reason: ReasonSkipped, Items: items}); err != nil {
		t.Fatal(err)
	}
	if got := len(h.store.ReadLog(h.id, time.Time{})); got != MaxReadLog {
		t.Fatalf("kept %d, want the newest %d", got, MaxReadLog)
	}
	if h.store.SeenCount(h.id) != seenBefore {
		t.Fatalf("the read log must not touch the dedup ledger: %d -> %d", seenBefore, h.store.SeenCount(h.id))
	}
	later := now.Add(ReadLogRetention + time.Hour)
	if err := h.store.RecordRead(h.id, later, ReadGroup{Reason: ReasonSent, Items: items[:1]}); err != nil {
		t.Fatal(err)
	}
	if got := len(h.store.ReadLog(h.id, time.Time{})); got != 1 {
		t.Fatalf("entries past the retention must go: %d left", got)
	}
}

func TestClearReadLogLeavesWhatWasAlreadySentSoNothingComesBack(t *testing.T) {
	h := newHarness(t, feedWatch())
	a, b := [2]string{"One", "https://e.example/1"}, [2]string{"Two", "https://e.example/2"}
	h.fetch.bodies[feedURL] = rss(a)
	h.tick(t, 0)
	h.fetch.bodies[feedURL] = rss(a, b)
	h.tick(t, time.Hour)
	seen := h.store.SeenCount(h.id)

	n, err := h.store.ClearReadLog()
	if err != nil || n != 2 {
		t.Fatalf("ClearReadLog = %d, %v, want 2 entries removed", n, err)
	}
	if len(h.store.ReadLog(0, time.Time{})) != 0 || h.store.ReadLogCount() != 0 {
		t.Fatal("the log must be empty after clearing")
	}
	if h.store.SeenCount(h.id) != seen {
		t.Fatalf("clearing the log must keep the dedup ledger: %d -> %d", seen, h.store.SeenCount(h.id))
	}
	if o := h.tick(t, time.Hour); o[0].Status != StatusNothingNew || len(h.sent) != 1 {
		t.Fatalf("after clearing, nothing already sent may be sent again: %+v, sent %d", o, len(h.sent))
	}
}

func TestReadLogGoesWithItsWatchAndWithAFactoryReset(t *testing.T) {
	h := newHarness(t, feedWatch())
	it := []sources.Item{{Title: "x", Link: "https://e.example/x"}}
	if err := h.store.RecordRead(h.id, t0, ReadGroup{Reason: ReasonSent, Items: it}); err != nil {
		t.Fatal(err)
	}
	if err := h.store.Delete(h.id); err != nil {
		t.Fatal(err)
	}
	if h.store.ReadLogCount() != 0 {
		t.Fatal("deleting a watch must remove its log")
	}
	h2 := newHarness(t, feedWatch())
	_ = h2.store.RecordRead(h2.id, t0, ReadGroup{Reason: ReasonSent, Items: it})
	if err := h2.store.Erase(); err != nil || h2.store.ReadLogCount() != 0 {
		t.Fatalf("Erase must empty the log: %v, %d", err, h2.store.ReadLogCount())
	}
}

func TestReadLogSurvivesAReload(t *testing.T) {
	dir := newMemDir()
	s, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	w, _ := s.Create(feedWatch(), t0)
	_ = s.RecordRead(w.ID, t0, ReadGroup{Reason: ReasonLeftOut, Items: []sources.Item{{Title: "x", Link: "https://e.example/x", Source: "Example"}}})
	again, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	got := again.ReadLog(0, time.Time{})
	if len(got) != 1 || got[0].Reason != ReasonLeftOut || got[0].Source != "Example" || got[0].Link != "https://e.example/x" {
		t.Fatalf("reloaded log = %+v", got)
	}
}

// A post with no words (a profile or a repost the news search indexed) is not shown to the model and does not take a place in a batch: it is recorded
// as seen, named in the read log, and counted, so the owner can tell it was dropped and why.
func TestRunDropsPostsWithNoTextAndCountsThem(t *testing.T) {
	h := newHarness(t, feedWatch())
	real, profile := [2]string{"A real post about a new model", "https://e.example/1"}, [2]string{"Alex Kaplan (@alexkaplan0) on X", "https://e.example/2"}
	h.fetch.bodies[feedURL] = rss(real, profile)
	h.tick(t, 0)
	if got := reasons(h.store.ReadLog(0, t0))[profile[0]]; got != ReasonNoText {
		t.Errorf("profile reason = %q, want %q", got, ReasonNoText)
	}
	w, _ := h.store.Get(h.id)
	if w.LastCoverage.NoText != 1 || w.LastCoverage.Sources != 1 || w.LastCoverage.Read != 1 || w.LastCoverage.Held != 0 {
		t.Errorf("coverage = %+v, want 1 source read, 1 without text, none held", w.LastCoverage)
	}
}

// A batch is the first MaxAnalysed items; the rest wait for the next check, and the watch says how many.
func TestRunCountsWhatTheBatchHeldOver(t *testing.T) {
	h := newHarness(t, feedWatch())
	h.fetch.bodies[feedURL] = rss([2]string{"first", "https://e.example/0"})
	h.tick(t, 0) // baseline
	var more [][2]string
	for i := 1; i <= MaxAnalysed+4; i++ {
		more = append(more, [2]string{fmt.Sprintf("post %d about models", i), fmt.Sprintf("https://e.example/%d", i)})
	}
	h.fetch.bodies[feedURL] = rss(more...)
	h.tick(t, time.Hour)
	w, _ := h.store.Get(h.id)
	if w.LastCoverage.Held != 4 {
		t.Errorf("held = %d, want 4 (coverage %+v)", w.LastCoverage.Held, w.LastCoverage)
	}
}
