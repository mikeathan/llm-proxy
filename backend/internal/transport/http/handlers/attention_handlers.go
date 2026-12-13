package handlers

import (
	"net/http"
	"time"

	"llm-proxy/internal/core/attention"
)

// AttentionView is the attention policy as the handlers read it: *attention.Service.
type AttentionView interface {
	Status() attention.Status
}

// AttentionHandlers serve what the attention policy is holding for the digest (ADR-0137). Read only: the policy is switched on and off in the
// settings, and a held message goes out with the digest.
type AttentionHandlers struct {
	svc func() AttentionView
}

// NewAttentionHandlers returns the handlers. svc is read on each request; nil means there is no policy (its saved state could not be read), which
// answers like an off policy.
func NewAttentionHandlers(svc func() AttentionView) *AttentionHandlers {
	return &AttentionHandlers{svc: svc}
}

// heldView is one message waiting for the digest.
type heldView struct {
	Source    string    `json:"source"`
	Topic     string    `json:"topic,omitempty"`
	Body      string    `json:"body"`
	Connector string    `json:"connector,omitempty"`
	ByName    bool      `json:"by_name,omitempty"`
	Reason    string    `json:"reason"`
	HeldAt    time.Time `json:"held_at"`
	Count     int       `json:"count"`
}

// Held answers whether the policy is on, when its digest goes out, until when a /mute runs (if one does) and what waits for it.
func (h *AttentionHandlers) Held(w http.ResponseWriter, _ *http.Request) {
	var st attention.Status
	if h != nil && h.svc != nil {
		if v := h.svc(); v != nil {
			st = v.Status()
		}
	}
	items := make([]heldView, len(st.Held))
	for i, n := range st.Held {
		items[i] = heldView{Source: n.Source, Topic: n.Topic, Body: n.Body, Connector: n.Connector, ByName: n.ByName, Reason: n.Reason, HeldAt: n.At, Count: n.Count}
	}
	out := map[string]any{"enabled": st.Enabled, "digest_at": st.DigestAt, "items": items}
	if !st.MutedUntil.IsZero() {
		out["muted_until"] = st.MutedUntil // a running /mute; absent when none is
	}
	if !st.QuietUntil.IsZero() {
		out["quiet_until"] = st.QuietUntil // the quiet hours the clock is inside end then; absent outside them
	}
	respondJSON(w, out)
}
