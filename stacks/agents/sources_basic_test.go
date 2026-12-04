package agents

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// A service that wants HTTP Basic is read with the user and password the owner typed once, as one sealed value; a value that could never sign in
// is refused while it is still in the clear, so no source is saved to fail at every read.
func TestSources_BasicSignIn(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, ok := r.BasicAuth()
		if !ok || user != "admin" || pass != "s3:cret" {
			http.Error(w, "no", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ads_blocked_today":1234}`))
	}))
	t.Cleanup(ts.Close)
	s, h := startedStack(t)
	body := func(secret string) string {
		return `{"name":"router","url":"` + ts.URL + `","auth_kind":"basic","secret":"` + secret + `","reads":[` + summaryRead + `]}`
	}

	_, out := call(t, s, http.MethodPost, RouteSourcesTest, body("admin:s3:cret"))
	if out["ok"] != true || !strings.Contains(out["sample"].(string), "1234") {
		t.Fatalf("test with the right user and password: %v", out)
	}
	for _, bad := range []string{"admin", ":s3:cret"} {
		if status, _ := call(t, s, http.MethodPost, RouteSources, body(bad)); status != http.StatusBadRequest {
			t.Errorf("%q must be refused at save: %d", bad, status)
		}
		if _, out := call(t, s, http.MethodPost, RouteSourcesTest, body(bad)); out["ok"] == true {
			t.Errorf("%q must be refused at test: %v", bad, out)
		}
	}
	if strings.Contains(h.doc(), "http_sources") {
		t.Fatal("a refused value saves nothing")
	}
	if status, out := call(t, s, http.MethodPost, RouteSources, body("admin:s3:cret")); status != http.StatusCreated || out["has_secret"] != true {
		t.Fatalf("add: %d %v", status, out)
	}
	if !strings.Contains(h.doc(), "sealed[sources]:admin:s3:cret") {
		t.Error("the whole user:password is sealed under the sources' purpose")
	}
	res, err := s.CallDynamic(t.Context(), "source__router", json.RawMessage(`{"read":"summary"}`))
	if err != nil || res.IsError || !strings.Contains(res.Text, "1234") {
		t.Fatalf("read: %v %+v", err, res)
	}
}
