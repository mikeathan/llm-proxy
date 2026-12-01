package handlers

import (
	"errors"
	"net/http"

	"llm-proxy/internal/core/netaudit"
	api "llm-proxy/internal/transport/http"
)

// ProfileSwitch is what the profile handlers read and change: *netaudit.Scope.
type ProfileSwitch interface {
	ProfileOn(m netaudit.Mode) bool
	SetProfile(m netaudit.Mode, on bool) error
}

// NetauditProfileHandlers serve the scan profiles (discover, ports, services, checks) and the switch for each. Turning one ON widens what
// a chat or an automation may send (Feature Builder G2), so it asks for the passphrase; turning one off asks for nothing.
type NetauditProfileHandlers struct{ profiles ProfileSwitch }

func NewNetauditProfileHandlers(p ProfileSwitch) *NetauditProfileHandlers {
	return &NetauditProfileHandlers{profiles: p}
}

type profileView struct {
	Profile string `json:"profile"`
	Label   string `json:"label"`
	Purpose string `json:"purpose"`
	Sends   string `json:"sends"`
	On      bool   `json:"on"`
}

func (h *NetauditProfileHandlers) views() []profileView {
	list := netaudit.Profiles(h.profiles.ProfileOn)
	out := make([]profileView, 0, len(list))
	for _, p := range list {
		out = append(out, profileView{Profile: string(p.Mode), Label: p.Label, Purpose: p.Purpose, Sends: p.Sends, On: p.On})
	}
	return out
}

// Get handles GET /admin/api/netaudit/profiles.
func (h *NetauditProfileHandlers) Get(w http.ResponseWriter, _ *http.Request) {
	respondJSON(w, h.views())
}

type profileRequest struct {
	Profile string `json:"profile"`
	On      bool   `json:"on"`
}

// Put handles PUT /admin/api/netaudit/profiles: one profile on or off. It is decided from the request's own content, so the route is not
// in the middleware's table of step-up routes (that would ask for the passphrase to switch one off).
func (h *NetauditProfileHandlers) Put(w http.ResponseWriter, r *http.Request) {
	var req profileRequest
	if !decodeJSONBody(w, r, &req) {
		return
	}
	mode := netaudit.Mode(req.Profile)
	known := false
	for _, p := range netaudit.Profiles(nil) {
		known = known || p.Mode == mode
	}
	if !known {
		writeJSONError(w, http.StatusBadRequest, "unknown scan profile")
		return
	}
	if req.On && !h.profiles.ProfileOn(mode) && !api.StepUpGranted(r.Context()) {
		api.RefuseStepUp(w, r)
		return
	}
	if err := h.profiles.SetProfile(mode, req.On); err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, netaudit.ErrUnknownProfile) {
			status = http.StatusBadRequest
		}
		writeJSONError(w, status, err.Error())
		return
	}
	respondJSON(w, h.views())
}
