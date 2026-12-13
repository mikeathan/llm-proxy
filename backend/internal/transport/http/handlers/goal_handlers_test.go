package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"llm-proxy/internal/core/goals"
)

type fakeGoals struct {
	list   []goals.Goal
	got    goals.Request
	action goals.Action
	err    error
}

func (f *fakeGoals) ListAll(context.Context) ([]goals.Goal, error) { return f.list, f.err }
func (f *fakeGoals) Get(_ context.Context, id string) (goals.Goal, error) {
	return goals.Goal{ID: id, Title: "t", Journal: []goals.Entry{{Summary: "a"}, {Summary: "b", Progress: goals.ProgressSome}}}, f.err
}
func (f *fakeGoals) Create(_ context.Context, q goals.Request) (goals.Goal, error) {
	f.got = q
	return goals.Goal{ID: "g1", Title: q.Title, Status: goals.StatusActive}, f.err
}
func (f *fakeGoals) Do(_ context.Context, id string, a goals.Action) (goals.Goal, error) {
	f.action = a
	return goals.Goal{ID: id, Status: goals.StatusPaused}, f.err
}
func (f *fakeGoals) Steer(_ context.Context, id, text string) (goals.Goal, error) {
	return goals.Goal{ID: id, Title: text}, f.err
}

func goalReq(h http.HandlerFunc, method, body, id string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "/admin/api/goals", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.SetPathValue("id", id)
	w := httptest.NewRecorder()
	h(w, r)
	return w
}

func newGoalHandlers(f *fakeGoals) *GoalHandlers {
	return NewGoalHandlers(func() GoalControl { return f }, func(context.Context, string) ([]string, error) { return []string{"read_file"}, nil })
}

func TestGoalHandlers_ListSendsLastLineAndNoJournal(t *testing.T) {
	f := &fakeGoals{list: []goals.Goal{{ID: "a", Journal: []goals.Entry{{Summary: "one"}, {Summary: "two", At: time.Now()}}}}}
	w := goalReq(newGoalHandlers(f).List, http.MethodGet, "", "")
	var out struct{ Items []goalView }
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil || len(out.Items) != 1 {
		t.Fatalf("%v %s", err, w.Body)
	}
	if it := out.Items[0]; it.Last == nil || it.Last.Summary != "two" || len(it.Journal) != 0 {
		t.Errorf("%+v", it)
	}
}

func TestGoalHandlers_GetSendsTheJournal(t *testing.T) {
	var v goalView
	_ = json.Unmarshal(goalReq(newGoalHandlers(&fakeGoals{}).Get, http.MethodGet, "", "x").Body.Bytes(), &v)
	if len(v.Journal) != 2 {
		t.Errorf("%+v", v)
	}
}

func TestGoalHandlers_CreateTakesTheOwnersWordsAndTheWorkspacesGrants(t *testing.T) {
	f := &fakeGoals{}
	w := goalReq(newGoalHandlers(f).Create, http.MethodPost, `{"workspace":"ws","title":"T","outcome":"O","check_every_hours":6,"days":10,"tools":["rm_rf"]}`, "")
	if w.Code != http.StatusCreated || w.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("%d %v", w.Code, w.Header())
	}
	if f.got.Every != 6*time.Hour || f.got.Days != 10 || len(f.got.Tools) != 1 || f.got.Tools[0] != "read_file" {
		t.Errorf("the screen cannot choose tools: %+v", f.got)
	}
}

func TestGoalHandlers_ActionsAndRefusals(t *testing.T) {
	f := &fakeGoals{}
	h := newGoalHandlers(f)
	if w := goalReq(h.Act(goals.ActionPause), http.MethodPost, "", "g"); w.Code != http.StatusOK || f.action != goals.ActionPause {
		t.Errorf("%d %s", w.Code, f.action)
	}
	for err, want := range map[error]int{goals.ErrNotFound: 404, goals.ErrNotNow: 409, goals.ErrInvalid: 400, errors.New("x"): 500} {
		f.err = err
		if w := goalReq(h.Act(goals.ActionPause), http.MethodPost, "", "g"); w.Code != want {
			t.Errorf("%v: %d want %d", err, w.Code, want)
		}
	}
	var nilH *GoalHandlers
	if w := goalReq(nilH.List, http.MethodGet, "", ""); w.Code != http.StatusServiceUnavailable {
		t.Errorf("no service: %d", w.Code)
	}
}
