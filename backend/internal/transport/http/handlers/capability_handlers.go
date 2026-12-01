package handlers

import (
	"context"
	"net/http"

	"llm-proxy/internal/core/capabilities"
)

// CapabilityHandlers serve the capability panel of the assistant screen: what the assistant can do in a workspace, grouped into areas, each
// line ready, waiting on the owner, or off. It only reads. Widening anything (a folder, a scan range) is the owner's own step elsewhere.
type CapabilityHandlers struct {
	facts  func(ctx context.Context, workspace, profile string) (capabilities.Facts, error)
	exists func(workspace string) bool
}

// NewCapabilityHandlers serves the panel over a function that gathers one workspace's facts, and one that says whether the workspace is
// there (an id that is well formed but unknown is a 404, never a failure of the server).
func NewCapabilityHandlers(facts func(ctx context.Context, workspace, profile string) (capabilities.Facts, error), exists func(workspace string) bool) *CapabilityHandlers {
	return &CapabilityHandlers{facts: facts, exists: exists}
}

// Get handles GET /admin/api/capabilities?workspace=<id>.
func (h *CapabilityHandlers) Get(w http.ResponseWriter, r *http.Request) {
	workspace := r.URL.Query().Get("workspace")
	if workspace == "" || !validateID(workspace) {
		respondError(w, http.StatusBadRequest, "invalid workspace")
		return
	}
	if !h.exists(workspace) {
		respondError(w, http.StatusNotFound, "no such workspace")
		return
	}
	// The agent profile the chat runs with narrows what it is shown; empty is the default. An id that is not a profile is the default too.
	profile := r.URL.Query().Get("profile")
	if profile != "" && !validateID(profile) {
		respondError(w, http.StatusBadRequest, "invalid profile")
		return
	}
	facts, err := h.facts(r.Context(), workspace, profile)
	if err != nil {
		respondError(w, http.StatusInternalServerError, err.Error())
		return
	}
	respondJSON(w, capabilities.BuildPanel(facts))
}
