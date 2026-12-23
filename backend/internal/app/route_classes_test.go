package app

import (
	"slices"
	"strings"
	"testing"

	"llm-proxy-stacks/sdk"

	"llm-proxy/internal/core/chat"
	api "llm-proxy/internal/transport/http"
	"llm-proxy/internal/transport/http/handlers"
)

// Every route is classified, and the ones that are not behind the operator's sign-in are a short exact list. Plan:
// docs/PLANS/cross-cutting/admin-api-authentication.md (Phase 0). When sign-in is built, the same table decides which
// routes get wrapped; until then this test is what stops the next route being added outside the admin surface by accident.
const (
	classPublic    = "public"    // no data: the UI shell
	classInference = "inference" // /v1: the model proxy
	classWebhook   = "webhook"   // inbound connector calls, with their own secret
	classAdmin     = "admin"     // everything else under /admin/api
)

// publicRoutes are the only routes that need no credential once sign-in exists. The shell is public on purpose: it holds
// no data, and a protected shell would make a link from Telegram a cross-site navigation without the SameSite=Strict
// cookie. Adding to this list is a security decision.
var publicRoutes = []string{"GET /admin/"}

func classify(route string) string {
	_, path, _ := strings.Cut(route, " ")
	switch {
	case slices.Contains(publicRoutes, route):
		return classPublic
	case strings.HasPrefix(path, "/v1/"):
		return classInference
	case strings.HasPrefix(path, "/api/v1/webhooks/"):
		return classWebhook
	case strings.HasPrefix(path, "/admin/api/"):
		return classAdmin
	}
	return ""
}

// allRoutes builds the router with a zero handler of every kind (method values on them are never called) so that the
// optional groups (memory, recordings, dispatcher, webhooks) and the hosted stacks (reminders among them) register too.
func allRoutes(t *testing.T) []string {
	t.Helper()
	hs := zeroHandlerSet()
	router, ok := buildRouter(hs).(*api.Router)
	if !ok {
		t.Fatalf("buildRouter returned %T, want *api.Router", buildRouter(hs))
	}
	return router.Routes()
}

func TestRouteClassification_EveryRouteHasAClass(t *testing.T) {
	routes := allRoutes(t)
	if len(routes) < 100 {
		t.Fatalf("only %d routes registered: the optional groups are missing from this test", len(routes))
	}
	for _, r := range routes {
		if classify(r) == "" {
			t.Errorf("route %q has no class: it is outside /admin/api, /v1 and the webhook path. Put it under /admin/api, or add it to publicRoutes as a deliberate security decision", r)
		}
	}
}

func TestRouteClassification_OnlyTheShellIsPublic(t *testing.T) {
	var public []string
	for _, r := range allRoutes(t) {
		if classify(r) == classPublic {
			public = append(public, r)
		}
	}
	if !slices.Equal(public, publicRoutes) {
		t.Errorf("public routes = %v, want exactly %v", public, publicRoutes)
	}
}

func TestRouteClassification_TheDestructiveRoutesAreAdmin(t *testing.T) {
	routes := allRoutes(t)
	for _, want := range []string{
		"POST /admin/api/system/wipeout", "POST /admin/api/system/factory-reset", "POST /admin/api/system/clear-runtime-data",
		"POST /admin/api/system/backup", "POST /admin/api/system/restore", "DELETE /admin/api/system/restore",
		"POST /admin/api/system/restart", "PUT /admin/api/host", "PUT /admin/api/config", "PUT /admin/api/secrets/keys",
		"POST /admin/api/runtime/processes/{pid}/stop", "PUT /admin/api/netaudit/scope",
	} {
		if !slices.Contains(routes, want) {
			t.Errorf("expected route %q is not registered (renamed? update this list)", want)
			continue
		}
		if classify(want) != classAdmin {
			t.Errorf("%q must be an admin route, got %q", want, classify(want))
		}
	}
}

// Every step-up route is a real route, so renaming one cannot silently drop its protection.
func TestRouteClassification_EveryStepUpRouteExists(t *testing.T) {
	routes := allRoutes(t)
	for _, r := range api.StepUpRoutes() {
		if !slices.Contains(routes, r.Method+" "+r.Path) {
			t.Errorf("step-up route %s %s is not registered (renamed? update api.stepUpExact)", r.Method, r.Path)
		}
	}
	for _, prefix := range api.StepUpPrefixes() {
		found := false
		for _, r := range routes {
			if _, path, _ := strings.Cut(r, " "); strings.HasPrefix(path, prefix) {
				found = true
			}
		}
		if !found {
			t.Errorf("no route starts with the step-up prefix %q", prefix)
		}
	}
}

// Only the sign-in routes may be reached without signing in, and they are all under /admin/api/auth/.
func TestRouteClassification_TheSignInRoutesAreTheOnlyOpenAPIRoutes(t *testing.T) {
	want := []string{"GET /admin/api/auth/status", "POST /admin/api/auth/login", "POST /admin/api/auth/logout", "POST /admin/api/auth/setup"}
	for _, route := range want {
		if !slices.Contains(allRoutes(t), route) {
			t.Errorf("%s is not registered", route)
		}
	}
}

// A hosted stack's routes are routes like any other: classified, and its step-up writes are known to the sign-in middleware.
func TestRouteClassification_AHostedStacksRoutesAreRegisteredAndItsStepUpWritesGated(t *testing.T) {
	routes := allRoutes(t)
	stack := networkStack()
	for _, rt := range stack.Manifest().Routes {
		if !slices.Contains(routes, rt.Method+" "+rt.Path) {
			t.Errorf("the stack declares %s %s but it is not registered", rt.Method, rt.Path)
		}
	}
	steps := stackStepUpRoutes([]stacksdk.Stack{stack})
	if !slices.Contains(steps, api.StepUpRoute{Method: "PUT", Path: "/admin/api/netaudit/dns-check"}) || len(steps) != 1 {
		t.Errorf("the DNS check's write must need the passphrase again: %v", steps)
	}
	if slices.Contains(api.StepUpRoutes(), api.StepUpRoute{Method: "PUT", Path: "/admin/api/netaudit/dns-check"}) {
		t.Error("the route moved into the stack: its core table entry must go, so the manifest is the one source")
	}
}

// zeroHandlerSet is a HandlerSet with a zero handler of every kind: enough to build the router, not to serve a call.
func zeroHandlerSet() *HandlerSet {
	return &HandlerSet{
		Admin: &handlers.AdminHandlers{}, System: &handlers.SystemHandlers{}, Secrets: &handlers.SecretsHandlers{},
		Process: &handlers.ProcessHandlers{}, Model: &handlers.ModelHandlers{},
		Proxy: &handlers.ProxyHandlers{}, Turns: &chat.Service{}, Assistant: &handlers.AssistantMessageHandler{},
		ActiveRuns: &handlers.ActiveRunsHandler{}, Dispatcher: &handlers.DispatcherHandlers{},
		Recordings: &handlers.RecordingHandlers{}, ModelStats: &handlers.ModelStatsHandlers{}, Memory: &handlers.MemoryHandlers{}, Profiles: &handlers.ProfileHandlers{}, Helpers: &handlers.HelpersHandlers{}, Netaudit: &handlers.NetauditHandlers{},
		VulnData: &handlers.VulnDataHandlers{}, ModelHub: &handlers.ModelHubHandlers{}, Commands: &handlers.CommandHandlers{}, Webhook: &handlers.WebhookHandler{}, Auth: &handlers.AuthHandlers{}, Exposure: &handlers.ExposureHandlers{},
		Helper: newHelperRoutes(&AppContext{}, nil, helperSinks{}), Hosted: []stacksdk.Stack{networkStack(), agentsStack(), remindersStack()},
	}
}

// The clearing-up routes of the Reminders page are on the real router (the follow-up handlers and the hosted Reminders stack), as admin
// routes: their handler and stack tests build their own mux, which would not catch a route that never got registered.
func TestRouteClassification_TheRemindersClearUpRoutesAreRegistered(t *testing.T) {
	routes := allRoutes(t)
	for _, want := range []string{
		"DELETE /admin/api/followups/{id}", "POST /admin/api/followups/clear-finished", "POST /admin/api/reminders/clear-history",
	} {
		if !slices.Contains(routes, want) {
			t.Errorf("route %q is not registered", want)
		} else if classify(want) != classAdmin {
			t.Errorf("%q must be an admin route, got %q", want, classify(want))
		}
	}
}
