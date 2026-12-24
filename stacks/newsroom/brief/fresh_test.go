package brief

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"llm-proxy-stacks/newsroom/sources"
	"llm-proxy-stacks/sdk"
)

// Many outlets two days ago count less than a few this morning, and more outlets still win among stories of one age.
func TestCandidates_AreRankedByOutletsAndAge(t *testing.T) {
	old := poolStory(1, "Old summit ends without a deal", "", 5, 7, 44*time.Hour)
	fresh := poolStory(2, "Fresh storm closes the harbour", "", 2, 7, time.Hour)
	big := poolStory(3, "Large refinery halts all output", "", 4, 7, time.Hour)
	st := Compose(context.Background(), oneSection(old, fresh, big)).Sections[0].Stories
	if len(st) != 3 || st[0].PoolID != 3 || st[1].PoolID != 2 || st[2].PoolID != 1 {
		t.Fatalf("order = %+v", st)
	}
}

// A model that fills the section with bare headlines gives way for stories that say something, but its first choice stays.
func TestCompose_AboutHalfOfTheStoriesHaveText(t *testing.T) {
	pool := []PoolItem{
		poolStory(1, "Alpha wire item", "", 6, 7, time.Hour), poolStory(2, "Bravo wire item", "", 6, 7, 2*time.Hour), poolStory(3, "Charlie wire item", "", 6, 7, 3*time.Hour),
		poolStory(4, "Delta feed item", "Delta happened. More later.", 1, 7, time.Hour), poolStory(5, "Echo feed item", "Echo happened.", 1, 7, 2*time.Hour),
	}
	in := oneSection(pool...)
	in.Edition.StoriesPerSection = 4
	in.Model = &fakeModel{answers: []string{`{"stories":[{"item":1},{"item":2},{"item":3}]}`}}
	st := Compose(context.Background(), in).Sections[0].Stories
	if len(st) != 3 || !st[0].HeadlineOnly || st[1].HeadlineOnly || st[2].HeadlineOnly || st[2].Summary != "Delta happened. More later." {
		t.Fatalf("stories = %+v", st)
	}
}

func TestOpening_EndsAtASentence(t *testing.T) {
	long := strings.Repeat("Words go on here. ", 30)
	if got := opening(long); !strings.HasSuffix(got, "here.") || len([]rune(got)) > MaxSummaryRune {
		t.Errorf("got %q", got)
	}
	if got := opening(strings.Repeat("word ", 100)); !strings.HasSuffix(got, "…") {
		t.Errorf("a text with no sentence end is cut with a mark: %q", got)
	}
}

// An updated story says what the reader was told before; a story keeps how each outlet reported it, the first first.
func TestStoryOf_CarriesWhatWasSaidBeforeAndTheReports(t *testing.T) {
	p := poolStory(1, "Port strike spreads", "text", 1, 7, time.Hour)
	p.Reports = nil
	for i := range maxStoryReports + 2 {
		p.Reports = append(p.Reports, Report{Source: "s", Publisher: fmt.Sprintf("Outlet %d", i), Title: fmt.Sprintf("Title %d", i), Link: "https://e.example", At: composeNow.Add(-time.Duration(i) * time.Hour)})
	}
	p.Reports[1].At = time.Time{}
	in := oneSection(p)
	in.Shown = []Shown{{Key: p.Key, At: composeNow.Add(-10 * time.Hour), Outlets: 1, Headline: "Port strike begins"}}
	s := Compose(context.Background(), in).Sections[0].Stories[0]
	if !s.Update || s.Before == nil || s.Before.Headline != "Port strike begins" {
		t.Errorf("before = %+v", s.Before)
	}
	if len(s.Reports) != maxStoryReports || s.Reports[0].Title != "Title 6" || len(s.Outlets) != maxStoryReports+2 {
		t.Errorf("reports = %+v, outlets = %v", s.Reports, s.Outlets)
	}
}

func TestSaveIssue_OnlyTheNewestKeepTheReportsAndAReaderIsNotDisturbed(t *testing.T) {
	s, _ := newStore(t)
	story := Story{PoolID: 1, Key: "k", Headline: "h", Reports: []StoryReport{{Outlet: "a"}, {Outlet: "b"}}}
	var first Issue
	for i := range ReportIssues + 1 {
		is, err := s.SaveIssue(Issue{EditionID: 1, MadeAt: t0, Top: []Story{story}, Sections: []IssueSection{{Stories: []Story{story}}}}, t0)
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			first, _ = s.Issue(is.ID)
		}
	}
	for i, is := range s.Issues(0) {
		want := 2
		if i == ReportIssues {
			want = 0
		}
		if len(is.Top[0].Reports) != want || len(is.Sections[0].Stories[0].Reports) != want {
			t.Errorf("issue %d from the newest has %d reports, want %d", i, len(is.Top[0].Reports), want)
		}
	}
	if len(first.Top[0].Reports) != 2 || len(first.Sections[0].Stories[0].Reports) != 2 {
		t.Error("an issue already handed out must not change")
	}
}

// The default of one day was stored with every edition; it is raised once, and a day the owner chooses afterwards stays.
func TestNewStore_RaisesTheOldRepeatDefaultOnce(t *testing.T) {
	s, dir := newStore(t)
	topic, _ := s.CreateTopic(Topic{Name: "T", Queries: []string{"x"}}, t0)
	e, err := s.CreateEdition(Edition{Name: "M", ReadyBy: "07:00", Enabled: true, RepeatAfter: 24 * time.Hour, Sections: []Section{{Kind: SectionNews, TopicID: topic.ID}}}, t0)
	if err != nil {
		t.Fatal(err)
	}
	again, _ := NewStore(dir)
	if got, _ := again.Edition(e.ID); got.RepeatAfter != 24*time.Hour {
		t.Errorf("a day the owner chose became %s", got.RepeatAfter)
	}
	raw, _ := dir.Read(FileName)
	var doc map[string]any
	_ = json.Unmarshal(raw, &doc)
	delete(doc, "defaults")
	raw, _ = json.Marshal(doc)
	_ = dir.Write(FileName, raw)
	old, _ := NewStore(dir)
	if got, _ := old.Edition(e.ID); got.RepeatAfter != ShownWindow {
		t.Errorf("an old file's default became %s, want %s", got.RepeatAfter, ShownWindow)
	}
}

// An item with no time stays while its source lists it, so it does not come back as new every three days.
func TestMerge_AnUndatedStoryStaysWhileItIsListed(t *testing.T) {
	it := []sources.Item{item("Page", "", "A page with no date", "https://e.example/1", time.Time{})}
	pool, next, _ := merge(nil, 1, Topic{ID: 1}, it, t0)
	pool, next, _ = merge(pool, next, Topic{ID: 1}, it, t0.Add(2*24*time.Hour))
	pool, next, added := merge(pool, next, Topic{ID: 1}, it, t0.Add(4*24*time.Hour))
	if added != 0 || len(pool) != 1 || !pool[0].FirstSeen.Equal(t0) {
		t.Fatalf("added %d, pool %+v", added, pool)
	}
	if pool, _, _ = merge(pool, next, Topic{ID: 1}, nil, t0.Add(8*24*time.Hour)); len(pool) != 0 {
		t.Errorf("no longer listed, it goes: %+v", pool)
	}
}

func TestCollector_KeepsHowEachSourceDid(t *testing.T) {
	r := newRig(t, nil)
	ctx := context.Background()
	if _, err := r.col.CollectNow(ctx, r.topic.ID); err != nil {
		t.Fatal(err)
	}
	r.fetch.bodies = nil
	first := r.now.Add(time.Hour)
	for i := range 2 {
		r.now = first.Add(time.Duration(i) * time.Hour)
		_, _ = r.col.CollectNow(ctx, r.topic.ID)
	}
	got, _ := r.store.Topic(r.topic.ID)
	if len(got.Health) == 0 {
		t.Fatal("no record of the sources")
	}
	for _, h := range got.Health {
		if h.Problem == "" || !h.FailingSince.Equal(first) || !h.ReadAt.Equal(r.now) {
			t.Errorf("health = %+v, want failing since %s", h, first)
		}
	}
}

// badSchedule refuses one ready time, as a damaged edition would, and reads the others.
type badSchedule struct{ cronSchedule }

func (b badSchedule) Next(expr string, after time.Time) (time.Time, error) {
	if strings.HasPrefix(expr, "13 3 ") {
		return time.Time{}, stacksdk.Errorf(stacksdk.CodeInvalid, "bad")
	}
	return b.cronSchedule.Next(expr, after)
}

func TestTick_OneBadScheduleDoesNotStopTheOtherEditions(t *testing.T) {
	r, p, _ := publishRig(t, nil)
	good := r.store.Editions()[0]
	if _, err := r.store.UpdateEdition(good.ID, Edition{Name: "Broken", ReadyBy: "03:13", Enabled: true, Sections: good.Sections}); err != nil {
		t.Fatal(err)
	}
	good.CollectEvery = time.Hour
	if _, err := r.store.CreateEdition(good, t0); err != nil {
		t.Fatal(err)
	}
	r.col.Schedule, p.Schedule = badSchedule{}, badSchedule{}
	r.at(6, 50)
	if out, err := r.col.Tick(context.Background()); err == nil || len(out) != 1 {
		t.Errorf("collected %+v, err %v", out, err)
	}
	if made, err := p.Tick(context.Background()); err == nil || len(made) != 1 {
		t.Errorf("made %+v, err %v", made, err)
	}
}

// Before the ready time an edition no model could write is put off and tried again; at the ready time it is written as it is.
func TestPublisher_WaitsForAModelThatIsDownUntilTheReadyTime(t *testing.T) {
	r, p, m := publishRig(t, nil)
	down := stacksdk.Errorf(stacksdk.CodeUnavailable, "no model could answer")
	m.errs = []error{down, down, down, down}
	refreshed := 0
	p.Refresh = func(context.Context, int64) { refreshed++ }
	r.at(6, 45)
	if got := tick(t, p); len(got) != 0 || len(r.store.Issues(0)) != 0 {
		t.Fatalf("stored without a model while there was time: %+v", got)
	}
	r.at(6, 47)
	if tick(t, p); len(m.prompts) != 1 || refreshed != 1 {
		t.Fatalf("asked again too soon: %d calls", len(m.prompts))
	}
	r.at(6, 50)
	if tick(t, p); len(m.prompts) != 2 {
		t.Fatalf("not asked again after the wait: %d calls", len(m.prompts))
	}
	r.at(7, 0)
	if got := tick(t, p); len(got) != 1 {
		t.Fatalf("at the ready time the edition is written anyway: %+v", got)
	}
}

func TestPublisher_AStopWhileWritingStoresNothing(t *testing.T) {
	r, p, _ := publishRig(t, nil)
	ctx, stop := context.WithCancel(context.Background())
	p.Refresh = func(context.Context, int64) { stop() }
	r.at(6, 50)
	if _, err := p.Tick(ctx); err == nil || len(r.store.Issues(0)) != 0 {
		t.Fatalf("err = %v, issues = %d", err, len(r.store.Issues(0)))
	}
}

// The index must answer as a comparison of every pair would, and quickly enough for a full pool.
func TestSimilarIndex_FindsWhatAPairwiseComparisonFinds(t *testing.T) {
	var keys []string
	for i := range 400 {
		keys = append(keys, TitleKey(fmt.Sprintf("%s %s %s %s %s", natoWord(i%7), natoWord(i%5), natoWord(i%3), natoWord(i%11), natoWord(i%2))))
	}
	pair := func(a, b string) bool {
		wa, wb := headlineWords(a), map[string]bool{}
		for _, w := range headlineWords(b) {
			wb[w] = true
		}
		shared := 0
		for _, w := range wa {
			if wb[w] {
				shared++
			}
		}
		return shared >= minSharedWords && float64(shared)/float64(len(wa)+len(wb)-shared) >= similarShare
	}
	var ix similarIndex
	for i, k := range keys {
		var want []int
		for j := range i {
			if pair(keys[j], k) {
				want = append(want, j)
			}
		}
		if got := ix.find(k); fmt.Sprint(got) != fmt.Sprint(want) {
			t.Fatalf("key %d: got %v, want %v", i, got, want)
		}
		ix.add(k)
	}
}
