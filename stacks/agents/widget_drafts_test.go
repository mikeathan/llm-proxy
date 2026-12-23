package agents

import (
	"context"
	"net/http"
	"slices"
	"testing"

	"llm-proxy-stacks/sdk"
)

// forgets makes the core lose its build, as half an hour or a restart does.
func (f *fakeScript) forgets() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.viewErr = stacksdk.Errorf(stacksdk.CodeNotFound, "no build")
}

func draftsOf(t *testing.T, s *Stack) []any {
	t.Helper()
	status, out := call(t, s, http.MethodGet, RouteWidgetDrafts, "")
	if status != http.StatusOK {
		t.Fatalf("drafts: %d %v", status, out)
	}
	return out["drafts"].([]any)
}

func TestWidgetDraft_OutlivesTheBuildUntilItIsAdded(t *testing.T) {
	s, _, fs := startedWithScript(t)
	proposeWidgetWith(t, s, `{"title":"Globe","request":"a globe"}`)
	if got := draftsOf(t, s); len(got) != 1 || got[0].(map[string]any)["state"] != "building" {
		t.Fatalf("drafts = %v", got)
	}
	fs.ready(calcCode)
	fs.mu.Lock()
	fs.view.ExpiresInSeconds = 900
	fs.mu.Unlock()
	if _, out := call(t, s, http.MethodGet, RouteScriptsBuild+"?id=b1", ""); out["expires_in_seconds"] != nil {
		t.Errorf("a kept draft does not run out: %v", out)
	}
	fs.forgets()
	got := draftsOf(t, s)
	if len(got) != 1 || got[0].(map[string]any)["state"] != "ready" || got[0].(map[string]any)["title"] != "Globe" || got[0].(map[string]any)["code"] != nil {
		t.Fatalf("drafts = %v", got)
	}
	if status, out := call(t, s, http.MethodGet, RouteScriptsBuild+"?id=b1", ""); status != http.StatusOK || out["state"] != "ready" || out["code"] != calcCode || out["kind"] != "widget" {
		t.Fatalf("its card goes on: %d %v", status, out)
	}
	saveWidget(t, s, `{"build":"b1","title":"Globe"}`)
	if got := draftsOf(t, s); len(got) != 0 {
		t.Errorf("an added widget is no draft: %v", got)
	}
}

func TestWidgetDraft_IsReadBackAfterARestart(t *testing.T) {
	s, h, fs := startedWithScript(t)
	proposeWidgetWith(t, s, `{"title":"Globe","request":"a globe"}`)
	fs.ready(calcCode)
	draftsOf(t, s)
	if err := s.Stop(context.Background()); err != nil {
		t.Fatal(err)
	}
	next, host := New(), h.host()
	host.Script = &fakeScript{viewErr: stacksdk.Errorf(stacksdk.CodeNotFound, "no build")}
	if err := next.Start(t.Context(), host); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = next.Stop(context.Background()) })
	if got := draftsOf(t, next); len(got) != 1 {
		t.Errorf("drafts after a restart = %v", got)
	}
}

// Nobody has to look at it: the stack's own minute keeps what finished.
func TestWidgetDraft_IsKeptByTheMinuteTick(t *testing.T) {
	s, _, fs := startedWithScript(t)
	proposeWidgetWith(t, s, `{"title":"Globe","request":"a globe"}`)
	fs.ready(calcCode)
	s.tick(t.Context())
	fs.forgets()
	if got := draftsOf(t, s); len(got) != 1 || got[0].(map[string]any)["state"] != "ready" {
		t.Errorf("drafts = %v", got)
	}
}

// fails makes the build end as the core's builder ends one.
func (f *fakeScript) fails(failure, sentence string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.view = &stacksdk.ScriptBuild{ID: "b1", Kind: stacksdk.BuildWidget, State: stateFailed, Failure: failure, Sentence: sentence, Detail: "It had written about 25202 characters."}
}

// A failed widget stays with its reason, past the core's half hour, until the owner tries it again or discards it.
func TestWidgetDraft_OneThatFailedIsKeptWithItsReason(t *testing.T) {
	s, _, fs := startedWithScript(t)
	proposeWidgetWith(t, s, `{"title":"Globe","request":"a globe"}`)
	fs.fails("unfinished", "The model never finished.")
	if got := draftsOf(t, s); len(got) != 1 || got[0].(map[string]any)["state"] != "failed" {
		t.Fatalf("drafts = %v", got)
	}
	fs.forgets()
	status, out := call(t, s, http.MethodGet, RouteScriptsBuild+"?id=b1", "")
	if status != http.StatusOK || out["state"] != "failed" || out["sentence"] != "The model never finished." || out["failure"] != "unfinished" || out["detail"] == nil {
		t.Errorf("its card still says why: %d %v", status, out)
	}
	if status, _ := call(t, s, http.MethodDelete, RouteWidgetDrafts+"?id=b1", ""); status != http.StatusNoContent || len(draftsOf(t, s)) != 0 {
		t.Errorf("discard: %d", status)
	}
}

func TestWidgetDraft_OneTheOwnerStoppedIsNotKept(t *testing.T) {
	s, _, fs := startedWithScript(t)
	proposeWidgetWith(t, s, `{"title":"Globe","request":"a globe"}`)
	fs.fails(failureCancelled, "The build was cancelled.")
	if got := draftsOf(t, s); len(got) != 0 {
		t.Errorf("drafts = %v", got)
	}
}

// A restart in the middle of a build does not make the request vanish.
func TestWidgetDraft_OneLostInARestartCanBeTriedAgain(t *testing.T) {
	s, _, fs := startedWithScript(t)
	proposeWidgetWith(t, s, `{"title":"Globe","request":"a globe"}`)
	fs.forgets()
	if status, out := call(t, s, http.MethodGet, RouteScriptsBuild+"?id=b1", ""); status != http.StatusOK || out["state"] != "failed" || out["sentence"] != buildLost {
		t.Fatalf("build: %d %v", status, out)
	}
	if status, out := call(t, s, http.MethodPost, RouteWidgetRetry, `{"build":"b1"}`); status != http.StatusOK {
		t.Fatalf("retry: %d %v", status, out)
	}
}

func TestWidgetDraft_AnOldFailureMakesRoomBeforeAFinishedWidget(t *testing.T) {
	s, _, _ := startedWithScript(t)
	s.noteDraft(keptDraft{widgetCard: widgetCard{Build: "good"}, Code: calcCode})
	s.noteDraft(keptDraft{widgetCard: widgetCard{Build: "bad"}, Sentence: "no"})
	for i := range maxWidgetDrafts - 1 {
		s.noteDraft(keptDraft{widgetCard: widgetCard{Build: string(rune('c' + i))}, Code: calcCode})
	}
	got := draftsOf(t, s)
	if len(got) != maxWidgetDrafts || got[len(got)-1].(map[string]any)["build"] != "good" {
		t.Errorf("drafts = %v", got)
	}
}

func TestWidgetDraft_Discard(t *testing.T) {
	s, _, fs := startedWithScript(t)
	proposeWidgetWith(t, s, `{"title":"Globe","request":"a globe"}`)
	fs.ready(calcCode)
	draftsOf(t, s)
	if status, _ := call(t, s, http.MethodDelete, RouteWidgetDrafts+"?id=b1", ""); status != http.StatusNoContent {
		t.Fatalf("discard: %d", status)
	}
	if got := draftsOf(t, s); len(got) != 0 {
		t.Errorf("drafts = %v", got)
	}
	for query, want := range map[string]int{"?id=b1": http.StatusNotFound, "": http.StatusBadRequest} {
		if status, _ := call(t, s, http.MethodDelete, RouteWidgetDrafts+query, ""); status != want {
			t.Errorf("%q: %d, want %d", query, status, want)
		}
	}
}

// A changed draft takes the place of the one it came from in the list, which stays to go back to; adding either ends both. A change that failed leaves the
// older one listed.
func TestWidgetDraft_AChangeIsOneWidgetInTwoVersions(t *testing.T) {
	s, _, fs := startedWithScript(t)
	fs.ready(calcCode2)
	s.noteDraft(keptDraft{widgetCard: widgetCard{Build: "b0", Title: "Globe", Request: "a globe"}, Code: calcCode})
	s.noteChange("b0", "b1", "make it red", "make it red")
	got := draftsOf(t, s)
	if len(got) != 1 || got[0].(map[string]any)["build"] != "b1" || got[0].(map[string]any)["before"] != "b0" || got[0].(map[string]any)["change"] != "make it red" {
		t.Fatalf("drafts = %v", got)
	}
	if status, out := call(t, s, http.MethodGet, RouteScriptsBuild+"?id=b0", ""); status != http.StatusOK || out["code"] != calcCode {
		t.Errorf("the older one is there to go back to: %d %v", status, out)
	}
	if found, err := s.dropDraft(t.Context(), s.tools, "b0"); !found || err != nil {
		t.Fatal(found, err)
	}
	if got := draftsOf(t, s); len(got) != 0 {
		t.Errorf("drafts = %v", got)
	}
}

// Discarding a change that is still being built stops only the change: the finished widget it was asked of stays.
func TestWidgetDraft_DiscardOfARunningChangeKeepsTheFinishedWidget(t *testing.T) {
	s, _, fs := startedWithScript(t)
	s.noteDraft(keptDraft{widgetCard: widgetCard{Build: "b0", Title: "Globe"}, Code: calcCode})
	s.noteChange("b0", "b1", "make it red", "make it red")
	if status, _ := call(t, s, http.MethodDelete, RouteWidgetDrafts+"?id=b1", ""); status != http.StatusNoContent {
		t.Fatalf("discard: %d", status)
	}
	if got := draftsOf(t, s); len(got) != 1 || got[0].(map[string]any)["build"] != "b0" {
		t.Errorf("drafts = %v", got)
	}
	if !slices.Equal(fs.cancelled, []string{"b1"}) {
		t.Errorf("stopped %v", fs.cancelled)
	}
}

// Discarding or adding the finished widget ends the change that is still being built, and stops it.
func TestWidgetDraft_DiscardOfTheFinishedWidgetStopsItsRunningChange(t *testing.T) {
	s, _, fs := startedWithScript(t)
	s.noteDraft(keptDraft{widgetCard: widgetCard{Build: "b0", Title: "Globe"}, Code: calcCode})
	s.noteChange("b0", "b1", "make it red", "make it red")
	if status, _ := call(t, s, http.MethodDelete, RouteWidgetDrafts+"?id=b0", ""); status != http.StatusNoContent {
		t.Fatalf("discard: %d", status)
	}
	if got := draftsOf(t, s); len(got) != 0 || !slices.Equal(fs.cancelled, []string{"b1"}) {
		t.Errorf("drafts = %v, stopped %v", got, fs.cancelled)
	}
}

func TestWidgetDraft_OlderVersionsGoBeforeAnotherWidget(t *testing.T) {
	s, _, _ := startedWithScript(t)
	s.noteDraft(keptDraft{widgetCard: widgetCard{Build: "only"}, Code: calcCode})
	before := ""
	for i := range maxWidgetDrafts + 3 {
		id := string(rune('c' + i))
		s.noteDraft(keptDraft{widgetCard: widgetCard{Build: id}, Code: calcCode, Before: before})
		before = id
	}
	if got := draftsOf(t, s); len(got) != 2 || got[1].(map[string]any)["build"] != "only" {
		t.Errorf("drafts = %v", got)
	}
}

func TestWidgetDraft_AreBounded(t *testing.T) {
	s, _, _ := startedWithScript(t)
	for i := range maxWidgetDrafts + 3 {
		s.noteDraft(keptDraft{widgetCard: widgetCard{Build: string(rune('c' + i))}, Code: calcCode})
	}
	if got := draftsOf(t, s); len(got) != maxWidgetDrafts || got[0].(map[string]any)["build"] != string(rune('c'+maxWidgetDrafts+2)) {
		t.Errorf("%d drafts, the newest %v", len(got), got[0])
	}
}
