package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"llm-proxy/internal/core/goals"
	"llm-proxy/models"
)

// GoalControl is the goal service as the handlers use it: *goals.Service.
type GoalControl interface {
	ListAll(ctx context.Context) ([]goals.Goal, error)
	Get(ctx context.Context, id string) (goals.Goal, error)
	Create(ctx context.Context, q goals.Request) (goals.Goal, error)
	Do(ctx context.Context, id string, a goals.Action) (goals.Goal, error)
	Steer(ctx context.Context, id, text string) (goals.Goal, error)
}

// GoalGrants says which tools a goal made on the screen may use in a workspace: what an unattended run of it is offered.
type GoalGrants func(ctx context.Context, workspace string) ([]string, error)

// GoalHandlers serve the owner's standing goals: the list on the Reminders page, a goal's journal, and what the owner does to it (make, pause, resume,
// abandon, confirm, reopen, approve or dismiss a proposal, steer). The assistant only ever proposes one, in a chat.
type GoalHandlers struct {
	svc    func() GoalControl
	grants GoalGrants
}

// NewGoalHandlers returns the handlers. svc is read on each request, so the routes work whichever service started first; nil answers 503.
func NewGoalHandlers(svc func() GoalControl, grants GoalGrants) *GoalHandlers {
	return &GoalHandlers{svc: svc, grants: grants}
}

// goalLastView is a goal's newest journal line, for the list.
type goalLastView struct {
	At       time.Time      `json:"at"`
	Progress goals.Progress `json:"progress,omitempty"`
	Summary  string         `json:"summary"`
}

// goalView is one goal as the page shows it. The journal is sent with a single goal only.
type goalView struct {
	ID           string        `json:"id"`
	Workspace    string        `json:"workspace"`
	Title        string        `json:"title"`
	Outcome      string        `json:"outcome"`
	SuccessCheck string        `json:"success_check,omitempty"`
	Constraints  string        `json:"constraints,omitempty"`
	Status       goals.Status  `json:"status"`
	EveryMinutes int           `json:"every_minutes"`
	Deadline     time.Time     `json:"deadline"`
	CreatedAt    time.Time     `json:"created_at"`
	NextTickAt   *time.Time    `json:"next_tick_at,omitempty"`
	Question     string        `json:"question,omitempty"`
	Note         string        `json:"note,omitempty"`
	Last         *goalLastView `json:"last,omitempty"`
	Journal      []goals.Entry `json:"journal,omitempty"`
}

func goalViewOf(g goals.Goal, withJournal bool) goalView {
	v := goalView{ID: g.ID, Workspace: g.Workspace, Title: g.Title, Outcome: g.Outcome, SuccessCheck: g.SuccessCheck, Constraints: g.Constraints,
		Status: g.Status, EveryMinutes: g.EveryMinutes, Deadline: g.Deadline, CreatedAt: g.CreatedAt, Question: g.Question, Note: g.Note}
	if !g.NextTickAt.IsZero() {
		v.NextTickAt = &g.NextTickAt
	}
	if n := len(g.Journal); n > 0 {
		last := g.Journal[n-1]
		v.Last = &goalLastView{At: last.At, Progress: last.Progress, Summary: last.Summary}
	}
	if withJournal {
		v.Journal = g.Journal
	}
	return v
}

func (h *GoalHandlers) control(w http.ResponseWriter) (GoalControl, bool) {
	if h == nil || h.svc == nil || h.svc() == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "goals are not available")
		return nil, false
	}
	return h.svc(), true
}

// List answers every goal: those waiting on the owner first.
func (h *GoalHandlers) List(w http.ResponseWriter, r *http.Request) {
	svc, ok := h.control(w)
	if !ok {
		return
	}
	all, err := svc.ListAll(r.Context())
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "goals could not be read")
		return
	}
	items := make([]goalView, len(all))
	for i, g := range all {
		items[i] = goalViewOf(g, false)
	}
	respondJSON(w, map[string]any{"items": items})
}

// Get answers one goal with its journal.
func (h *GoalHandlers) Get(w http.ResponseWriter, r *http.Request) {
	svc, ok := h.control(w)
	if !ok {
		return
	}
	g, err := svc.Get(r.Context(), r.PathValue("id"))
	if err != nil {
		writeGoalError(w, err)
		return
	}
	respondJSON(w, goalViewOf(g, true))
}

type goalBody struct {
	Workspace       string `json:"workspace"`
	Title           string `json:"title"`
	Outcome         string `json:"outcome"`
	SuccessCheck    string `json:"success_check"`
	Constraints     string `json:"constraints"`
	CheckEveryHours int    `json:"check_every_hours"`
	Days            int    `json:"days"`
}

// Create starts a goal the owner made on the screen. It gets the tools an unattended run of the workspace is offered, and the workspace's own network
// scope; the owner's words are the only part the screen sends.
func (h *GoalHandlers) Create(w http.ResponseWriter, r *http.Request) {
	svc, ok := h.control(w)
	if !ok {
		return
	}
	var b goalBody
	if !decodeJSONBody(w, r, &b) {
		return
	}
	if h.grants == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "goals are not available")
		return
	}
	tools, err := h.grants(r.Context(), b.Workspace)
	if err != nil {
		writeJSONError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	g, err := svc.Create(r.Context(), goals.Request{Workspace: b.Workspace, Title: b.Title, Outcome: b.Outcome, SuccessCheck: b.SuccessCheck,
		Constraints: b.Constraints, Every: time.Duration(b.CheckEveryHours) * time.Hour, Days: b.Days, Tools: tools, Scope: models.NetworkScopeInherit})
	if err != nil {
		writeGoalError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(goalViewOf(g, false))
}

// Act applies one of the owner's actions to a goal.
func (h *GoalHandlers) Act(a goals.Action) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		svc, ok := h.control(w)
		if !ok {
			return
		}
		g, err := svc.Do(r.Context(), r.PathValue("id"), a)
		if err != nil {
			writeGoalError(w, err)
			return
		}
		respondJSON(w, goalViewOf(g, true))
	}
}

type steerBody struct {
	Text string `json:"text"`
}

// Steer adds the owner's own words to a goal's journal.
func (h *GoalHandlers) Steer(w http.ResponseWriter, r *http.Request) {
	svc, ok := h.control(w)
	if !ok {
		return
	}
	var b steerBody
	if !decodeJSONBody(w, r, &b) {
		return
	}
	g, err := svc.Steer(r.Context(), r.PathValue("id"), b.Text)
	if err != nil {
		writeGoalError(w, err)
		return
	}
	respondJSON(w, goalViewOf(g, true))
}

func writeGoalError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, goals.ErrNotFound):
		writeJSONError(w, http.StatusNotFound, "no such goal")
	case errors.Is(err, goals.ErrNotNow):
		writeJSONError(w, http.StatusConflict, err.Error())
	case errors.Is(err, goals.ErrInvalid):
		writeJSONError(w, http.StatusBadRequest, err.Error())
	default:
		writeJSONError(w, http.StatusInternalServerError, "the goal could not be changed")
	}
}
