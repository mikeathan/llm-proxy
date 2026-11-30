package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"

	"llm-proxy/internal/core/netaudit"
	api "llm-proxy/internal/transport/http"
	"llm-proxy/models"
)

type nasNames struct{}

func (nasNames) LookupNetIP(_ context.Context, _, host string) ([]netip.Addr, error) {
	if host == "nas.local" {
		return []netip.Addr{netip.MustParseAddr("10.9.9.9")}, nil
	}
	return nil, context.Canceled
}

func scopeHandlers(cfg models.NetauditConfig) (*NetauditHandlers, *scopeStore) {
	store := &scopeStore{cfg: cfg}
	return NewNetauditHandlers(netaudit.NewScope(store, nasNames{}, nil), stubReadiness{}, nil, nil), store
}

func putScopeAs(h *NetauditHandlers, granted bool, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPut, "/admin/api/netaudit/scope", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req = req.WithContext(api.WithStepUp(req.Context(), granted))
	rec := httptest.NewRecorder()
	h.PutScope(rec, req)
	return rec
}

// G2: a wider scope needs the passphrase, narrowing and neutral changes do not, and nothing is saved when it is asked for.
func TestPutScope_OnlyAWideningNeedsThePassphrase(t *testing.T) {
	held := models.NetauditConfig{ScanRanges: []string{"192.168.1.0/24"}}
	for _, c := range []struct {
		name, body string
		cfg        models.NetauditConfig
		want       int
	}{
		{"a new range", `{"entries":["192.168.1.0/24","10.0.0.0/24"]}`, held, http.StatusForbidden},
		{"a name resolving to a new place", `{"entries":["192.168.1.0/24","nas.local"]}`, held, http.StatusForbidden},
		{"allowing scans with no file confinement", `{"allow_unconfined":true}`, held, http.StatusForbidden},
		{"a widening together with a neutral field", `{"entries":["10.0.0.0/24"],"device_timeout_minutes":5}`, held, http.StatusForbidden},
		{"narrowing", `{"entries":[]}`, held, http.StatusOK},
		{"the same range", `{"entries":["192.168.1.0/24"]}`, held, http.StatusOK},
		{"a time limit alone", `{"device_timeout_minutes":5}`, held, http.StatusOK},
		{"turning the unconfined switch off", `{"allow_unconfined":false}`, models.NetauditConfig{ScanRanges: held.ScanRanges, AllowUnconfined: true}, http.StatusOK},
		{"leaving the unconfined switch on", `{"allow_unconfined":true}`, models.NetauditConfig{ScanRanges: held.ScanRanges, AllowUnconfined: true}, http.StatusOK},
	} {
		h, store := scopeHandlers(c.cfg)
		before := store.cfg
		rec := putScopeAs(h, false, c.body)
		if rec.Code != c.want {
			t.Errorf("%s: code %d, want %d (%s)", c.name, rec.Code, c.want, rec.Body.String())
		}
		if c.want == http.StatusForbidden {
			if !strings.Contains(rec.Body.String(), "reauth_required") {
				t.Errorf("%s: a session must be told to confirm the passphrase: %s", c.name, rec.Body.String())
			}
			if len(store.cfg.ScanRanges) != len(before.ScanRanges) || store.cfg.AllowUnconfined != before.AllowUnconfined || store.cfg.DeviceTimeoutMinutes != before.DeviceTimeoutMinutes {
				t.Errorf("%s: something was saved before the passphrase was asked: %+v", c.name, store.cfg)
			}
		}
	}
}

func TestPutScope_WithThePassphraseAWideningIsSaved(t *testing.T) {
	h, store := scopeHandlers(models.NetauditConfig{ScanRanges: []string{"192.168.1.0/24"}})
	if rec := putScopeAs(h, true, `{"entries":["192.168.1.0/24","10.0.0.0/24"]}`); rec.Code != http.StatusOK {
		t.Fatalf("code %d: %s", rec.Code, rec.Body.String())
	}
	if len(store.cfg.ScanRanges) != 2 {
		t.Fatalf("stored = %v", store.cfg.ScanRanges)
	}
}

// flipNames resolves "nas.local" to a held address the first time and to a new one every time after, as a name that moves would.
type flipNames struct{ calls int }

func (f *flipNames) LookupNetIP(_ context.Context, _, host string) ([]netip.Addr, error) {
	if host != "nas.local" {
		return nil, context.Canceled
	}
	f.calls++
	if f.calls == 1 {
		return []netip.Addr{netip.MustParseAddr("192.168.1.9")}, nil
	}
	return []netip.Addr{netip.MustParseAddr("10.9.9.9")}, nil
}

// What is saved is the plan that was judged, so a name that resolves differently the second time cannot slip a wider block in.
func TestPutScope_SavesTheBlocksItJudgedNotAFreshLookup(t *testing.T) {
	store := &scopeStore{cfg: models.NetauditConfig{ScanRanges: []string{"192.168.1.0/24"}}}
	h := NewNetauditHandlers(netaudit.NewScope(store, &flipNames{}, nil), stubReadiness{}, nil, nil)
	if rec := putScopeAs(h, false, `{"entries":["192.168.1.0/24","nas.local"]}`); rec.Code != http.StatusOK {
		t.Fatalf("the first lookup is inside the held range, so no passphrase is needed: %d %s", rec.Code, rec.Body.String())
	}
	for _, r := range store.cfg.ScanRanges {
		if strings.HasPrefix(r, "10.") {
			t.Fatalf("a block that was never judged was saved: %v", store.cfg.ScanRanges)
		}
	}
}

func TestPutScope_ABadEntryIsStillRefusedBeforeTheQuestionOfThePassphrase(t *testing.T) {
	h, _ := scopeHandlers(models.NetauditConfig{})
	if rec := putScopeAs(h, false, `{"entries":["8.8.8.8"]}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("code %d, want 400", rec.Code)
	}
}
