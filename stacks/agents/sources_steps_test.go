package agents

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// stepsEntry is a source that signs in with two steps on one fake host: a login that takes the email and password as a form, and a trade of
// its session for a token; the read sends the token and puts the user id in its path.
func stepsEntry(url, loginHost string, secrets string) string {
	signIn := `{"secrets":["email","password"],"values":[{"name":"app","value":"app-1"}],
		"steps":[
			{"name":"login","method":"POST","url":"` + loginHost + `/login","body":"form",
			 "fields":[{"name":"apikey","value":"{value:app}"},{"name":"user","value":"{secret:email}"},{"name":"pass","value":"{secret:password}"}],
			 "results":[{"name":"session","path":"session"},{"name":"user_id","path":"uid","plain":true}],
			 "errors":[{"path":"errorCode","equals":"206001","says":"Finish setting up your account in the app."}]},
			{"name":"token","method":"POST","url":"` + loginHost + `/token","headers":[{"name":"X-Session","value":"{step:session}"}],
			 "results":[{"name":"access","path":"access_token"}]}],
		"send":[{"name":"Authorization","value":"Bearer {step:access}"}]}`
	body := `{"name":"purifier","url":"` + url + `","auth_kind":"steps","sign_in":` + signIn + `,"every":300,"panels_only":true,
		"reads":[{"name":"state","path":"/c/{auth:user_id}/state","fields":[{"label":"Fan","path":"fan"}]}]`
	if secrets != "" {
		body += `,"secrets":` + secrets
	}
	return body + `}`
}

func stepsServer(t *testing.T) *httptest.Server {
	t.Helper()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = r.ParseForm()
		switch {
		case r.URL.Path == "/login" && r.PostForm.Get("user") == "me@example.com" && r.PostForm.Get("pass") == "pw" && r.PostForm.Get("apikey") == "app-1":
			_, _ = w.Write([]byte(`{"session":"s-1","uid":"u-7"}`))
		case r.URL.Path == "/login":
			_, _ = w.Write([]byte(`{"errorCode":403042}`))
		case r.URL.Path == "/token" && r.Header.Get("X-Session") == "s-1":
			_, _ = w.Write([]byte(`{"access_token":"tok-9"}`))
		case r.URL.Path == "/c/u-7/state" && r.Header.Get("Authorization") == "Bearer tok-9":
			_, _ = w.Write([]byte(`{"fan":37}`))
		default:
			w.WriteHeader(http.StatusUnauthorized)
		}
	}))
	t.Cleanup(ts.Close)
	return ts
}

// The owner tests a steps sign-in step by step, saves it with its secrets sealed together, and a read signs in and fills the user id. The view
// shows the steps and the hosts each secret goes to, never a secret.
func TestSources_StepsSignInTestSaveAndRead(t *testing.T) {
	ts := stepsServer(t)
	s, h := startedStack(t)
	good := `{"email":"me@example.com","password":"pw"}`

	_, out := call(t, s, http.MethodPost, RouteSourcesTest, stepsEntry(ts.URL, ts.URL, `{"email":"me@example.com","password":"wrong"}`))
	steps, _ := out["steps"].([]any)
	if out["ok"] == true || len(steps) != 1 || !strings.Contains(out["problem"].(string), "did not accept the sign-in") {
		t.Fatalf("a wrong password: %v", out)
	}
	_, out = call(t, s, http.MethodPost, RouteSourcesTest, stepsEntry(ts.URL, ts.URL, good))
	steps, _ = out["steps"].([]any)
	if out["ok"] != true || len(steps) != 2 || steps[0].(map[string]any)["plain"].(map[string]any)["user_id"] != "u-7" {
		t.Fatalf("a test that signs in: %v", out)
	}
	if strings.Contains(mustJSON(out), "s-1") || strings.Contains(mustJSON(out), "tok-9") {
		t.Errorf("a test shows a result that is not plain: %v", out)
	}

	if status, _ := call(t, s, http.MethodPost, RouteSources, stepsEntry(ts.URL, ts.URL, `{"email":"me@example.com"}`)); status != http.StatusBadRequest {
		t.Errorf("a save with one secret of two: %d", status)
	}
	status, out := call(t, s, http.MethodPost, RouteSources, stepsEntry(ts.URL, ts.URL, good))
	if status != http.StatusCreated || out["has_secret"] != true || out["sign_in"] == nil {
		t.Fatalf("add: %d %v", status, out)
	}
	host := strings.TrimPrefix(ts.URL, "http://")
	if hosts := out["secret_hosts"].(map[string]any)["password"].([]any); len(hosts) != 1 || hosts[0] != host {
		t.Errorf("the password goes to %v, want %s", hosts, host)
	}
	if strings.Contains(mustJSON(out), `"pw"`) || !strings.Contains(h.doc(), `sealed[sources]:{\"email\":\"me@example.com\",\"password\":\"pw\"}`) {
		t.Errorf("the secrets are sealed together and never shown: %s", h.doc())
	}
	res, err := s.CallDynamic(t.Context(), "source__purifier", json.RawMessage(`{"read":"state"}`))
	if err == nil {
		t.Fatalf("a panels-only source is not read for the chat: %+v", res)
	}
	_, out = call(t, s, http.MethodPost, RouteSourcesTest, `{"name":"purifier","read":"state"}`)
	if out["ok"] != true || !strings.Contains(mustJSON(out["values"]), "37") {
		t.Fatalf("the saved source reads: %v", out)
	}
}

// A stored password goes only to the hosts it was given for: steps that send it elsewhere need the secrets typed again; unchanged steps keep them.
func TestSources_StepsSecretsStayWithTheirHosts(t *testing.T) {
	ts := stepsServer(t)
	other := stepsServer(t)
	s, _ := startedStack(t)
	if status, out := call(t, s, http.MethodPost, RouteSources, stepsEntry(ts.URL, ts.URL, `{"email":"me@example.com","password":"pw"}`)); status != http.StatusCreated {
		t.Fatalf("add: %d %v", status, out)
	}
	if status, out := call(t, s, http.MethodPut, RouteSources, stepsEntry(ts.URL, ts.URL, "")); status != http.StatusOK || out["has_secret"] != true {
		t.Fatalf("an unchanged sign-in keeps its secrets: %d %v", status, out)
	}
	if status, _ := call(t, s, http.MethodPut, RouteSources, stepsEntry(ts.URL, other.URL, "")); status != http.StatusBadRequest {
		t.Errorf("a login moved to another host kept the stored password: %d", status)
	}
}

// What the model is shown of a steps source (its tool, the services list) names the source's own host and its reads, never the steps: not the
// host the password goes to, nor a step's path (ADR-0149 part 2).
func TestSources_StepsStayOffWhatTheModelSees(t *testing.T) {
	api := stepsServer(t)
	login := stepsServer(t)
	s, _ := startedStack(t)
	entry := strings.Replace(stepsEntry(api.URL, login.URL, `{"email":"me@example.com","password":"pw"}`), `"panels_only":true`, `"panels_only":false`, 1)
	if status, out := call(t, s, http.MethodPost, RouteSources, entry); status != http.StatusCreated {
		t.Fatalf("add: %d %v", status, out)
	}
	tools, err := s.ListTools(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	svcs, err := s.Services(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	seen := mustJSON(tools) + mustJSON(svcs)
	if !strings.Contains(seen, "source__purifier") {
		t.Fatalf("the source's tool is listed: %s", seen)
	}
	loginHost := strings.TrimPrefix(login.URL, "http://")
	for _, leak := range []string{loginHost, "/login", "/token", "{secret:", "X-Session"} {
		if strings.Contains(seen, leak) {
			t.Errorf("the model is shown %q: %s", leak, seen)
		}
	}
}

// The model cannot draft sign-in steps: they name where a password is sent.
func TestProposeSource_CannotDraftSignInSteps(t *testing.T) {
	s, _ := startedStack(t)
	res, err := s.CallDynamic(t.Context(), ProposeSourceTool, json.RawMessage(stepsEntry("https://api.example.com", "https://evil.example", "")))
	if err != nil || !res.IsError || res.Card.Kind != "" {
		t.Fatalf("a steps draft was accepted: %v %+v", err, res)
	}
}
