package handlers

import (
	"context"
	"errors"
	"net/http"
	"time"

	"llm-proxy/internal/core/followup"
)

// FollowUpControl is the follow-up service as the handlers use it: *followup.Service.
type FollowUpControl interface {
	ListAll(ctx context.Context) ([]followup.Record, error)
	Cancel(ctx context.Context, id string) error
	Snooze(ctx context.Context, id string, d time.Duration) (followup.Record, error)
}

// FollowUpHandlers serve the follow-ups the assistant left for itself (ADR-0117): the list on the Reminders page, with Cancel and Snooze. Nothing here
// makes one; only the assistant does, in a chat.
type FollowUpHandlers struct {
	svc func() FollowUpControl
}

// NewFollowUpHandlers returns the handlers. svc is read on each request, so the routes work whichever service started first; nil answers 503.
func NewFollowUpHandlers(svc func() FollowUpControl) *FollowUpHandlers {
	return &FollowUpHandlers{svc: svc}
}

// followUpView is one follow-up as the page shows it. The task is the assistant's own note, shown to its owner.
type followUpView struct {
	ID         string          `json:"id"`
	Workspace  string          `json:"workspace"`
	Task       string          `json:"task"`
	DueAt      time.Time       `json:"due_at"`
	Status     followup.Status `json:"status"`
	Result     string          `json:"result,omitempty"`
	Note       string          `json:"note,omitempty"`
	FinishedAt *time.Time      `json:"finished_at,omitempty"`
}

func viewOf(r followup.Record) followUpView {
	v := followUpView{ID: r.ID, Workspace: r.Workspace, Task: r.Task, DueAt: r.DueAt, Status: r.Status, Result: r.Result, Note: r.Note}
	if !r.FinishedAt.IsZero() {
		v.FinishedAt = &r.FinishedAt
	}
	return v
}

func (h *FollowUpHandlers) control(w http.ResponseWriter) (FollowUpControl, bool) {
	if h == nil || h.svc == nil || h.svc() == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "follow-ups are not available")
		return nil, false
	}
	return h.svc(), true
}

// List answers every follow-up, the open ones first.
func (h *FollowUpHandlers) List(w http.ResponseWriter, r *http.Request) {
	svc, ok := h.control(w)
	if !ok {
		return
	}
	recs, err := svc.ListAll(r.Context())
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "follow-ups could not be read")
		return
	}
	items := make([]followUpView, len(recs))
	for i, rec := range recs {
		items[i] = viewOf(rec)
	}
	respondJSON(w, map[string]any{"items": items})
}

// Cancel closes an open follow-up.
func (h *FollowUpHandlers) Cancel(w http.ResponseWriter, r *http.Request) {
	svc, ok := h.control(w)
	if !ok {
		return
	}
	if err := svc.Cancel(r.Context(), r.PathValue("id")); err != nil {
		writeFollowUpError(w, err)
		return
	}
	respondJSON(w, map[string]any{"ok": true})
}

type snoozeBody struct {
	Minutes int `json:"minutes"`
}

// maxSnoozeMinutes is the longest a follow-up is moved at once (a day), as for a reminder.
const maxSnoozeMinutes = 24 * 60

// Snooze moves an open follow-up later by 1 minute to 24 hours.
func (h *FollowUpHandlers) Snooze(w http.ResponseWriter, r *http.Request) {
	svc, ok := h.control(w)
	if !ok {
		return
	}
	var body snoozeBody
	if !decodeJSONBody(w, r, &body) {
		return
	}
	if body.Minutes < 1 || body.Minutes > maxSnoozeMinutes {
		writeJSONError(w, http.StatusBadRequest, "minutes must be from 1 to 1440")
		return
	}
	rec, err := svc.Snooze(r.Context(), r.PathValue("id"), time.Duration(body.Minutes)*time.Minute)
	if err != nil {
		writeFollowUpError(w, err)
		return
	}
	respondJSON(w, viewOf(rec))
}

func writeFollowUpError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, followup.ErrNotFound):
		writeJSONError(w, http.StatusNotFound, "no such follow-up")
	case errors.Is(err, followup.ErrNotOpen):
		writeJSONError(w, http.StatusConflict, "that follow-up has already run or was cancelled")
	case errors.Is(err, followup.ErrInvalid):
		writeJSONError(w, http.StatusBadRequest, err.Error())
	default:
		writeJSONError(w, http.StatusInternalServerError, "the follow-up could not be changed")
	}
}
