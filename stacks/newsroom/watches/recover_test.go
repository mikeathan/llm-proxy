package watches

import (
	"strings"
	"testing"
	"time"

	"llm-proxy-stacks/newsroom/sources"
)

func TestOneBadEntryDoesNotCostTheWholeAnswer(t *testing.T) {
	const good = `{"item":1,"why":"x","relevant":true}`
	for name, answer := range map[string]string{
		"numbers as text":      `{"verdicts":[{"item":"1","why":"x","relevant":"true"}]}`,
		"one digest, no list":  `{"verdicts":[` + good + `],"digests":{"item":1,"headline":"h"}}`,
		"a note as an object":  `{"verdicts":[` + good + `],"state":{"a":"b"}}`,
		"a broken entry":       `{"verdicts":["oops",` + good + `,{"item":[2]}]}`,
		"changes as a string":  `{"verdicts":[` + good + `],"changes":"none"}`,
		"repeats of no number": `{"verdicts":[` + good + `],"repeats":[{"item":1,"of":"none"}]}`,
	} {
		got, err := parseAnalysis(answer, shown{Items: 2, Recent: 1, Asked: true})
		if err != nil || got.Matches[1] != "x" || len(got.Repeats) != 0 {
			t.Errorf("%s: %+v, %v", name, got, err)
		}
	}
	for _, bad := range []string{`{"verdicts":[` + good, `{"digests":[]}`, `{"verdicts":null}`, "no"} {
		if _, err := parseAnalysis(bad, shown{Items: 2, Asked: true}); err == nil {
			t.Errorf("%q has no verdicts to use", bad)
		}
	}
}

func TestACutOffAnswerIsAskedAgainForHalfTheItems(t *testing.T) {
	m := &scriptedModel{answers: []string{`{}`, `{"verdicts":[{"item":1`, `{"verdicts":[{"item":1,"why":"x","relevant":true}]}`}}
	h := relevanceHarness(t, "models", m)
	h.fetch.bodies[feedURL] = itemsRSS("seed")
	h.tick(t, 0)
	h.fetch.bodies[feedURL] = itemsRSS("seed", "One", "Two")
	if o := h.tick(t, time.Hour); o[0].Status != StatusInFeed || o[0].New != 1 {
		t.Fatalf("%+v", o[0])
	}
	m.answers = []string{`{"verdicts":[{"item":1,"why":"x","relevant":true}]}`}
	if o := h.tick(t, time.Hour); o[0].New != 1 || !strings.Contains(m.prompts[len(m.prompts)-1], "Two") {
		t.Errorf("the other half is taken by the next run: %+v", o[0])
	}
}

func TestWhatTheOwnerTookOutOfTheFeedIsNotSentAndDoesNotComeBack(t *testing.T) {
	h := newHarness(t, feedWatch())
	h.fetch.bodies[feedURL] = itemsRSS("seed")
	h.tick(t, 0)
	h.forgetFirstFindings()
	h.fail = ErrNoChannel
	h.fetch.bodies[feedURL] = itemsRSS("seed", "One", "Two")
	h.tick(t, time.Hour)
	feed := h.store.Entries(Filter{})
	if len(feed) != 2 {
		t.Fatalf("%+v", feed)
	}
	if err := h.store.Teach([]int64{feed[0].ID}, false); err != nil {
		t.Fatal(err)
	}
	if _, err := h.store.DeleteEntries([]int64{feed[1].ID}); err != nil {
		t.Fatal(err)
	}
	h.fail = nil
	h.tick(t, time.Hour)
	if n := len(h.store.Entries(Filter{})); n != 0 || len(h.sent) != 0 {
		t.Errorf("%d back in the feed, sent %v", n, h.sent)
	}
}

func TestAnOldFindingIsNoLongerSent(t *testing.T) {
	h := newHarness(t, feedWatch())
	h.fetch.bodies[feedURL] = itemsRSS("seed")
	h.tick(t, 0)
	h.fail = ErrNoChannel
	h.fetch.bodies[feedURL] = itemsRSS("seed", "One")
	h.tick(t, time.Hour)
	h.fail = nil
	if h.tick(t, SendWithin+time.Hour); len(h.sent) != 0 {
		t.Errorf("yesterday's news was sent as new: %v", h.sent)
	}
}

func TestTheModelIsToldOnlyOfWhatTheOwnerSaw(t *testing.T) {
	h := newHarness(t, lookForWatch("", nil, []string{"sponsored"}))
	h.fetch.bodies[feedURL] = itemsRSS("seed")
	h.tick(t, 0)
	h.fetch.bodies[feedURL] = itemsRSS("seed", "Sponsored phone", "One")
	h.tick(t, time.Hour)
	if got := strings.Join(h.store.Recent(h.id, 10), ","); got != "One,seed" {
		t.Errorf("recent = %q", got)
	}
}

// A file written before the ledger knew what was reported still tells the model what is in the feed.
func TestAnOlderFileKeepsWhatWasReported(t *testing.T) {
	h := newHarness(t, feedWatch())
	h.fetch.bodies[feedURL] = itemsRSS("seed")
	h.tick(t, 0)
	for k, e := range h.store.doc.Seen[h.id] {
		e.Reported = false
		h.store.doc.Seen[h.id][k] = e
	}
	if err := h.store.MarkRead([]int64{1}, true); err != nil {
		t.Fatal(err)
	}
	back, err := NewStore(h.store.dir)
	if err != nil || len(back.Recent(h.id, 10)) != 1 {
		t.Errorf("%v, %v", back.Recent(h.id, 10), err)
	}
}

func TestAWatchWaitingForItsSourcesIsNotAskedEveryMinute(t *testing.T) {
	w := feedWatch()
	w.Sources = []sources.Spec{{Kind: sources.KindTelegram, Target: "example_channel"}}
	h := newHarness(t, w)
	h.fetch.bodies["https://t.me/s/example_channel"] = "<html></html>"
	runs := 0
	h.tick(t, 0)
	_ = h.store.SetRun(h.id, h.now.Add(-24*time.Hour), StatusFailing, "", 0, false)
	for range 9 {
		runs += len(h.tick(t, time.Minute))
	}
	if runs > 2 {
		t.Errorf("run %d times in 9 minutes with nothing to read", runs)
	}
}

func TestAWatchStopsByItselfAfterItsQuietTime(t *testing.T) {
	w := feedWatch()
	w.QuietEnd = 48 * time.Hour
	h := newHarness(t, w)
	h.fetch.bodies[feedURL] = itemsRSS("seed")
	h.tick(t, 0)
	h.tick(t, 30*time.Hour)
	h.fetch.bodies[feedURL] = itemsRSS("seed", "One")
	h.tick(t, time.Hour)
	h.tick(t, 40*time.Hour)
	if got, _ := h.store.Get(h.id); !got.Enabled {
		t.Fatal("it found something 40 hours ago")
	}
	h.tick(t, 10*time.Hour)
	got, _ := h.store.Get(h.id)
	if got.Enabled || got.Ended.IsZero() {
		t.Fatalf("quiet for 50 hours: %+v", got)
	}
	got.Enabled = true
	if got, _ = h.store.Update(h.id, got, h.now); !got.Ended.IsZero() {
		t.Error("switched on again")
	}
	if h.tick(t, time.Hour); len(h.sent) != 1 {
		t.Errorf("%v", h.sent)
	}
	if got, _ = h.store.Get(h.id); !got.Enabled {
		t.Error("the quiet time starts over when it is switched on")
	}
}
