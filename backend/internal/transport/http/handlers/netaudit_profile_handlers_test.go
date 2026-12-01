package handlers

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"llm-proxy/internal/core/netaudit"
	api "llm-proxy/internal/transport/http"
)

func profileRequestTo(h *NetauditProfileHandlers, body string, stepUp bool) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPut, "/admin/api/netaudit/profiles", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req = req.WithContext(api.WithStepUp(req.Context(), stepUp))
	rec := httptest.NewRecorder()
	h.Put(rec, req)
	return rec
}

// Turning a profile on widens what may be sent, so it needs the passphrase; turning one off does not.
func TestProfileHandlers_OnAsksForThePassphraseAndOffDoesNot(t *testing.T) {
	store := &scopeStore{}
	scope := netaudit.NewScope(store, noResolver{}, nil)
	h := NewNetauditProfileHandlers(scope)

	if rec := profileRequestTo(h, `{"profile":"checks","on":false}`, false); rec.Code != http.StatusOK || scope.ProfileOn(netaudit.ModeChecks) {
		t.Fatalf("switching off needs no passphrase: %d %s", rec.Code, rec.Body.String())
	}
	if rec := profileRequestTo(h, `{"profile":"checks","on":true}`, false); rec.Code != http.StatusForbidden || scope.ProfileOn(netaudit.ModeChecks) {
		t.Fatalf("switching on without the passphrase is refused and changes nothing: %d", rec.Code)
	}
	if rec := profileRequestTo(h, `{"profile":"checks","on":true}`, true); rec.Code != http.StatusOK || !scope.ProfileOn(netaudit.ModeChecks) {
		t.Fatalf("switching on with the passphrase works: %d %s", rec.Code, rec.Body.String())
	}
	// Already on: nothing widens, so nothing is asked.
	if rec := profileRequestTo(h, `{"profile":"ports","on":true}`, false); rec.Code != http.StatusOK {
		t.Errorf("a profile that is already on asks for nothing: %d", rec.Code)
	}
}

func TestProfileHandlers_AnUnknownProfileIsRefusedAndTheListNamesAllFour(t *testing.T) {
	h := NewNetauditProfileHandlers(netaudit.NewScope(&scopeStore{}, noResolver{}, nil))
	for _, body := range []string{`{"profile":"deep","on":false}`, `{"profile":"--script vuln","on":true}`, `{}`} {
		if rec := profileRequestTo(h, body, true); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: %d, want 400", body, rec.Code)
		}
	}
	rec := httptest.NewRecorder()
	h.Get(rec, httptest.NewRequest(http.MethodGet, "/admin/api/netaudit/profiles", nil))
	for _, want := range []string{"discover", "ports", "services", "checks"} {
		if !strings.Contains(rec.Body.String(), `"profile":"`+want+`"`) {
			t.Errorf("the list lacks %s: %s", want, rec.Body.String())
		}
	}
}
