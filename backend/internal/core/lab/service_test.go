package lab

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"llm-proxy/internal/core/scriptbuild"
	"llm-proxy/internal/core/widgetsource"
	"llm-proxy/models"
)

// memStore is a Store in memory; what it is asked to fail at is set by a test.
type memStore struct {
	mu       sync.Mutex
	saved    map[string]Experiment
	code     map[string]string
	pictures map[string][]byte
	failSave error
	failCode error
}

func newStore() *memStore {
	return &memStore{saved: map[string]Experiment{}, code: map[string]string{}, pictures: map[string][]byte{}}
}
func key(id string, n int) string { return fmt.Sprintf("%s/%d", id, n) }

func (m *memStore) Load() ([]Experiment, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Experiment
	for _, e := range m.saved {
		out = append(out, clone(&e))
	}
	return out, nil
}
func (m *memStore) Save(e Experiment) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.failSave == nil {
		m.saved[e.ID] = clone(&e)
	}
	return m.failSave
}
func (m *memStore) Code(id string, n int) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.code[key(id, n)], nil
}
func (m *memStore) SaveCode(id string, n int, code string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.failCode == nil {
		m.code[key(id, n)] = code
	}
	return m.failCode
}
func (m *memStore) DeleteCode(id string, n int) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.code, key(id, n))
	delete(m.pictures, key(id, n))
	return nil
}
func (m *memStore) Picture(id string, n int) ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.pictures[key(id, n)], nil
}
func (m *memStore) SavePicture(id string, n int, picture []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.pictures[key(id, n)] = picture
	return nil
}
func (m *memStore) Delete(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.saved, id)
	for k := range m.code {
		if strings.HasPrefix(k, id+"/") {
			delete(m.code, k)
		}
	}
	return nil
}
func (m *memStore) count() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.saved)
}

const page = "<p>page</p>"

// lab is a Service over the real build service, whose model answers with the next text of answers, or waits when there is none until its call ends.
type labBench struct {
	*Service
	store   *memStore
	builds  *scriptbuild.Service
	answers chan string
	mu      sync.Mutex
	asked   []string
	told    []string
	// look, when set, is told of the picture of each question.
	look func(picture []byte)
}

func bench(t *testing.T, store *memStore) *labBench {
	t.Helper()
	b := &labBench{store: store, answers: make(chan string, 100)}
	b.builds = scriptbuild.New(scriptbuild.Config{Ask: func(ctx context.Context, system, user string) (string, error) {
		b.mu.Lock()
		b.asked, b.told = append(b.asked, user), append(b.told, system)
		if b.look != nil {
			b.look(scriptbuild.CallFrom(ctx).Picture)
		}
		b.mu.Unlock()
		select {
		case a := <-b.answers:
			return a, nil
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}})
	var clockMu sync.Mutex
	at := time.Unix(1000, 0)
	b.Service = New(Config{Store: store, Builds: b.builds, Now: func() time.Time {
		clockMu.Lock()
		defer clockMu.Unlock()
		at = at.Add(time.Second)
		return at
	}})
	t.Cleanup(func() { b.Close(); b.builds.Close() })
	return b
}

func (b *labBench) says(code string) { b.answers <- "```html\n" + code + "\n```" }

func (b *labBench) settled(t *testing.T, id string) Experiment {
	t.Helper()
	for range 500 {
		if e, _, err := b.Get(id); err != nil {
			t.Fatal(err)
		} else if e.State() != StateBuilding {
			return e
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatal("the build did not settle")
	return Experiment{}
}

func (b *labBench) made(t *testing.T, request string) Experiment {
	t.Helper()
	b.says(page)
	e, err := b.Create(request, "", "")
	if err != nil {
		t.Fatal(err)
	}
	return b.settled(t, e.ID)
}

func TestCreate_IsKeptFromTheStartAndFinishesByItself(t *testing.T) {
	b := bench(t, newStore())
	e, err := b.Create("  a globe\nthat turns ", "m", "")
	if err != nil || e.Title != "a globe that turns" || e.State() != StateBuilding || b.store.count() != 1 {
		t.Fatalf("%+v, %v, %d saved", e, err, b.store.count())
	}
	if _, live, _ := b.Get(e.ID); live == nil || live.Code != "" {
		t.Errorf("live = %+v", live)
	}
	b.says(page)
	e = b.settled(t, e.ID)
	if code, err := b.Code(e.ID, 1); err != nil || strings.TrimSpace(code) != page || e.State() != StateReady || e.Model != "m" || last(&e).Build != "" {
		t.Errorf("%q, %v, %+v", code, err, e)
	}
}

func TestWritten_IsOfTheExperimentsOwnBuild(t *testing.T) {
	b := bench(t, newStore())
	if _, err := b.Written("none", 0, 0); !errors.Is(err, ErrNotFound) {
		t.Errorf("an experiment that is not there: %v", err)
	}
	e := b.made(t, "a cube")
	if w, err := b.Written(e.ID, 0, 0); err != nil || w != (scriptbuild.Written{}) {
		t.Errorf("none runs: %+v, %v", w, err)
	}
}

func TestCreate_ARefusedBuildKeepsNothing(t *testing.T) {
	b := bench(t, newStore())
	if _, err := b.Create("  ", "", ""); !errors.Is(err, ErrInvalid) {
		t.Errorf("empty: %v", err)
	}
	if _, err := b.Create("one", "", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Create("two", "", ""); !errors.Is(err, ErrBusy) || b.store.count() != 1 || len(b.List()) != 1 {
		t.Errorf("busy: %v, %d saved", err, b.store.count())
	}
}

func TestCreate_WhatCannotBeSavedIsNotBuilt(t *testing.T) {
	store := newStore()
	store.failSave = errors.New("disk full")
	b := bench(t, store)
	if _, err := b.Create("one", "", ""); err == nil || len(b.List()) != 0 {
		t.Fatalf("%v, %d listed", err, len(b.List()))
	}
	store.mu.Lock()
	store.failSave = nil
	store.mu.Unlock()
	for range 500 { // the build was stopped, so the next one may start
		if _, err := b.Create("two", "", ""); err == nil {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Error("the first build still runs")
}

func TestChange_StartsFromTheVersionItNames(t *testing.T) {
	b := bench(t, newStore())
	e := b.made(t, "a cube")
	b.says("<p>red</p>")
	if _, err := b.Change(e.ID, 1, "make it red", nil); err != nil {
		t.Fatal(err)
	}
	e = b.settled(t, e.ID)
	if v := *last(&e); v.N != 2 || v.From != 1 || v.Request != "make it red" || e.Title != "a cube" {
		t.Errorf("%+v", v)
	}
	if asked := b.asked[1]; !strings.Contains(asked, page) || !strings.Contains(asked, "Change it: make it red") {
		t.Errorf("asked %q", asked)
	}
	if _, err := b.Change(e.ID, 9, "x", nil); !errors.Is(err, ErrVersion) {
		t.Errorf("a version that is not there: %v", err)
	}
	if _, err := b.Change("none", 1, "x", nil); !errors.Is(err, ErrNotFound) {
		t.Errorf("an experiment that is not there: %v", err)
	}
}

func TestFix_TellsTheKindOfErrorAndNothingElse(t *testing.T) {
	b := bench(t, newStore())
	b.says("<script>\ndocument.here()\n</script>")
	made, _ := b.Create("a cube", "", "")
	b.settled(t, made.ID)
	b.says(page)
	if _, err := b.Fix(made.ID, 1, Fault{Name: "TypeError", Line: 2}); err != nil {
		t.Fatal(err)
	}
	e := b.settled(t, made.ID)
	if v := *last(&e); v.Request != "" || v.Fix == nil || !strings.Contains(b.asked[1], "a TypeError at this line of its script: document.here()") {
		t.Errorf("%+v, asked %q", v, b.asked[1])
	}
	if _, err := b.Fix(made.ID, 2, Fault{Name: "the owner's data"}); !errors.Is(err, ErrInvalid) {
		t.Errorf("free words: %v", err)
	}
}

func TestRetry_AsksForTheSameAgain(t *testing.T) {
	b := bench(t, newStore())
	b.answers <- "CANNOT: it needs the internet"
	made, _ := b.Create("the weather", "", "")
	e := b.settled(t, made.ID)
	if v := *last(&e); v.State != StateFailed || v.Sentence == "" || !strings.Contains(v.Reason, "internet") {
		t.Fatalf("%+v", v)
	}
	b.says(page)
	if _, err := b.Retry(e.ID); err != nil {
		t.Fatal(err)
	}
	if e = b.settled(t, e.ID); last(&e).Request != "the weather" || e.State() != StateReady || len(e.Versions) != 2 {
		t.Errorf("%+v", e)
	}
	if _, err := b.Retry(e.ID); !errors.Is(err, ErrKept) {
		t.Errorf("one that did not fail: %v", err)
	}
}

func TestStop_LeavesTheExperiment(t *testing.T) {
	b := bench(t, newStore())
	made, _ := b.Create("a globe", "", "")
	if err := b.Stop(made.ID); err != nil {
		t.Fatal(err)
	}
	if e := b.settled(t, made.ID); e.State() != StateFailed || !strings.Contains(last(&e).Sentence, "cancelled") {
		t.Errorf("%+v", e)
	}
}

// A build that ends after its experiment was deleted must not bring it back.
func TestDelete_StopsTheBuildAndNothingComesBack(t *testing.T) {
	b := bench(t, newStore())
	made, _ := b.Create("a globe", "", "")
	b.says(page)
	if err := b.Delete(made.ID); err != nil {
		t.Fatal(err)
	}
	b.Close() // waits for the follower
	if b.store.count() != 0 || len(b.store.code) != 0 || len(b.List()) != 0 {
		t.Errorf("%d saved, %d pages", b.store.count(), len(b.store.code))
	}
	if err := b.Delete(made.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("twice: %v", err)
	}
}

func TestDeleteAll(t *testing.T) {
	b := bench(t, newStore())
	b.made(t, "one")
	b.made(t, "two")
	if err := b.DeleteAll(); err != nil || b.store.count() != 0 || len(b.store.code) != 0 {
		t.Errorf("%v, %d saved", err, b.store.count())
	}
}

func TestRestart_KeepsEverythingAndSettlesWhatWasInterrupted(t *testing.T) {
	store := newStore()
	first := bench(t, store)
	done := first.made(t, "done")
	running, _ := first.Create("running", "", "")
	first.Close()
	first.builds.Close()

	second := bench(t, store)
	if e, _, err := second.Get(done.ID); err != nil || e.State() != StateReady {
		t.Errorf("%+v, %v", e, err)
	}
	e, live, err := second.Get(running.ID)
	if err != nil || live != nil || e.State() != StateFailed || last(&e).Sentence != interrupted || last(&e).Build != "" {
		t.Errorf("%+v, %v, %v", e, live, err)
	}
	second.says(page)
	if _, err := second.Retry(running.ID); err != nil {
		t.Error(err)
	}
	second.settled(t, running.ID)
}

func TestUpdate_RenamesAndPinsWithoutMovingIt(t *testing.T) {
	b := bench(t, newStore())
	old := b.made(t, "one")
	b.made(t, "two")
	title, pinned, long := " A  new\tname ", true, strings.Repeat("a", MaxTitleRunes+1)
	e, err := b.Update(old.ID, Edit{Title: &title, Pinned: &pinned})
	if err != nil || e.Title != "A new name" || !e.Pinned || !e.UpdatedAt.Equal(old.UpdatedAt) || b.List()[1].ID != old.ID {
		t.Errorf("%+v, %v", e, err)
	}
	if _, err := b.Update(old.ID, Edit{Title: &long}); !errors.Is(err, ErrTitle) {
		t.Errorf("too long: %v", err)
	}
}

func TestAPageThatCannotBeSavedIsAFailedVersion(t *testing.T) {
	store := newStore()
	store.failCode = errors.New("disk full")
	b := bench(t, store)
	if e := b.made(t, "one"); e.State() != StateFailed || !strings.Contains(last(&e).Sentence, "could not be saved") {
		t.Errorf("%+v", e)
	}
}

func TestVersions_TheOldestGoAndTheNewestFinishedStays(t *testing.T) {
	e := &Experiment{}
	begin(e, Version{})
	settle(e, 1, time.Time{}, func(v *Version) { v.State = StateReady })
	var gone []int
	for range MaxVersions + 1 {
		gone = append(gone, begin(e, Version{})...)
		settle(e, last(e).N, time.Time{}, func(v *Version) { v.State = StateFailed })
	}
	if len(e.Versions) != MaxVersions || newestReady(e) != 1 || fmt.Sprint(gone) != "[2 3]" {
		t.Errorf("%d kept, newest finished %d, gone %v", len(e.Versions), newestReady(e), gone)
	}
}

func TestTitleOf_CutsBetweenWords(t *testing.T) {
	if got := titleOf(strings.Repeat("word ", 40)); !strings.HasSuffix(got, "word…") || len([]rune(got)) > MaxTitleRunes {
		t.Errorf("%q", got)
	}
}

// Without it, the first change to an explanation would make a scene of it.
func TestPurpose_StaysWithTheExperimentUntilTheOwnerChangesIt(t *testing.T) {
	b := bench(t, newStore())
	b.says(page)
	e, err := b.Create("waves in a house", "", models.LabExplain)
	if err != nil || e.Purpose != models.LabExplain {
		t.Fatalf("%+v, %v", e, err)
	}
	b.settled(t, e.ID)
	step := func(run func() (Experiment, error)) {
		t.Helper()
		b.says(page)
		if _, err := run(); err != nil {
			t.Fatal(err)
		}
		b.settled(t, e.ID)
	}
	step(func() (Experiment, error) { return b.Change(e.ID, 1, "slower", nil) })
	step(func() (Experiment, error) { return b.Fix(e.ID, 1, Fault{Name: "TypeError"}) })
	scene, wrong := models.LabScene, models.LabPurpose("poem")
	if _, err := b.Update(e.ID, Edit{Purpose: &wrong}); !errors.Is(err, ErrPurpose) {
		t.Errorf("a purpose that is none: %v", err)
	}
	if e, err := b.Update(e.ID, Edit{Purpose: &scene}); err != nil || e.Purpose != scene || b.store.saved[e.ID].Purpose != scene {
		t.Errorf("%+v, %v", e, err)
	}
	step(func() (Experiment, error) { return b.Change(e.ID, 1, "richer", nil) })
	for i, want := range []models.LabPurpose{models.LabExplain, models.LabExplain, models.LabExplain, models.LabScene} {
		if b.told[i] != widgetsource.ExperimentPrompt(want) {
			t.Errorf("build %d was not told of %q", i+1, want)
		}
	}
	if _, err := b.Create("x", "", wrong); !errors.Is(err, ErrPurpose) {
		t.Errorf("made with a purpose that is none: %v", err)
	}
}

// What each version took is kept with it, and summed for each model over the experiments that are kept.
func TestLab_KeepsWhatEachVersionTookAndSumsItByModel(t *testing.T) {
	b := bench(t, newStore())
	b.says(page)
	e, err := b.Create("a globe", "m1", models.LabAuto)
	if err != nil {
		t.Fatal(err)
	}
	e = b.settled(t, e.ID)
	if use := e.Versions[0].Use; use == nil || !use.Estimated || use.PromptTokens == 0 {
		t.Fatalf("use = %+v", use)
	}
	if saved := b.store.saved[e.ID]; saved.Versions[0].Use == nil {
		t.Error("it was not saved")
	}
}

func TestModelTotals(t *testing.T) {
	use := func(model string, in, out int, guessed bool) *models.BuildUse {
		return &models.BuildUse{Model: model, PromptTokens: in, CompletionTokens: out, Estimated: guessed}
	}
	got := ModelTotals([]Experiment{
		{Model: "old", Versions: []Version{{State: StateReady}, {State: StateFailed, Use: use("a", 10, 5, true)}, {State: StateBuilding}}},
		{Versions: []Version{{State: StateReady, Use: use("b", 100, 900, false)}, {State: StateReady, Use: use("a", 10, 5, false)}, {State: StateFailed}}},
	})
	want := []ModelTotal{
		{Model: "b", Builds: 1, PromptTokens: 100, CompletionTokens: 900},
		{Model: "a", Builds: 2, Failed: 1, PromptTokens: 20, CompletionTokens: 10, Estimated: true},
		{Model: "", Builds: 1, Failed: 1, Uncounted: 1},
		{Model: "old", Builds: 1, Uncounted: 1},
	}
	if !slices.Equal(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
	if none := ModelTotals(nil); none == nil || len(none) != 0 {
		t.Errorf("none = %#v", none)
	}
}
