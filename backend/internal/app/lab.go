package app

import (
	"llm-proxy/internal/core/lab"
	"llm-proxy/internal/platform/labstore"
	"llm-proxy/internal/platform/logging"
	api "llm-proxy/internal/transport/http"
	"llm-proxy/internal/transport/http/handlers"
)

// wireLab builds the Lab (ADR-0188) over the one build service, which the Agents stack's host makes: it must be wired first. Without it there is no Lab.
func (s *AppServices) wireLab() {
	if s.scriptBuilds == nil {
		return
	}
	s.lab = lab.New(lab.Config{Store: labstore.New(s.AppCtx.RootDir()), Builds: s.scriptBuilds,
		Warn: func(msg string, err error) { logging.Warn("lab: "+msg, "error", err.Error()) },
		Note: func(msg string, args ...any) { logging.Info(msg, args...) }})
	s.AppCtx.AfterFactoryReset("Your experiments", s.lab.DeleteAll)
}

// labHandlers is nil when there is no Lab, and then there are no routes for it.
func (s *AppServices) labHandlers() *handlers.LabHandlers {
	if s.lab == nil {
		return nil
	}
	return handlers.NewLabHandlers(s.lab)
}

// registerLabRoutes: ordinary signed-in routes. None takes code (ADR-0188).
func registerLabRoutes(router *api.Router, h *handlers.LabHandlers, notAllowed api.RouteOption) {
	if h == nil {
		return
	}
	const all, one = "/admin/api/lab/experiments", "/admin/api/lab/experiments/{" + handlers.LabIDParam + "}"
	router.Get(all, h.List, notAllowed)
	router.Post(all, h.Create, notAllowed)
	router.Delete(all, h.DeleteAll, notAllowed)
	router.Get(one, h.Get, notAllowed)
	router.Patch(one, h.Update, notAllowed)
	router.Delete(one, h.Delete, notAllowed)
	router.Get(one+"/written", h.Written, notAllowed)
	router.Post(one+"/change", h.Change, notAllowed)
	router.Post(one+"/retry", h.Retry, notAllowed)
	router.Post(one+"/stop", h.Stop, notAllowed)
	router.Get(one+"/versions/{"+handlers.LabVersionParam+"}", h.Code, notAllowed)
	router.Post(one+"/versions/{"+handlers.LabVersionParam+"}/fault", h.Fault, notAllowed)
	router.Get(one+"/versions/{"+handlers.LabVersionParam+"}/picture", h.Picture, notAllowed)
	router.Post(one+"/versions/{"+handlers.LabVersionParam+"}/picture", h.SavePicture, notAllowed)
}
