package sources

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"llm-proxy-stacks/agents/mcpclient"
	"llm-proxy-stacks/sdk"
)

type plainHTTP struct{}

func (plainHTTP) Client(stacksdk.HTTPOptions) (*http.Client, error) { return &http.Client{}, nil }

func openPlain(_ context.Context, sealed string) (string, error) {
	if !strings.HasPrefix(sealed, "sealed:") {
		return "", errors.New("does not open")
	}
	return strings.TrimPrefix(sealed, "sealed:"), nil
}

type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

func serve(t *testing.T, body string, check func(*http.Request)) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if check != nil {
			check(r)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv, &hits
}

func TestValidate(t *testing.T) {
	good := Source{Name: "pihole", URL: "http://192.168.50.2/admin/api.php?summary", Enabled: true, Fields: []Field{{Label: "Blocked today", Path: "ads_blocked_today"}}}
	if err := good.Validate(); err != nil {
		t.Fatalf("good: %v", err)
	}
	bad := map[string]Source{
		"name":         {Name: "Pi Hole", URL: "http://x"},
		"scheme":       {Name: "a", URL: "ftp://x"},
		"user":         {Name: "a", URL: "http://u:p@x"},
		"key in query": {Name: "a", URL: "http://x/api?apikey=abc"},
		"token query":  {Name: "a", URL: "https://x/api?Token=abc"},
		"field path":   {Name: "a", URL: "http://x", Fields: []Field{{Label: "v", Path: "a..b"}}},
		"field label":  {Name: "a", URL: "http://x", Fields: []Field{{Label: "", Path: "a"}}},
		"twin labels":  {Name: "a", URL: "http://x", Fields: []Field{{Label: "v", Path: "a"}, {Label: "v", Path: "b"}}},
		"auth":         {Name: "a", URL: "http://x", Auth: mcpclient.Auth{Kind: "magic"}},
	}
	for what, s := range bad {
		if err := s.Validate(); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: want a refusal, got %v", what, err)
		}
	}
}

func TestRead_PicksFieldsAndSendsTheSealedHeader(t *testing.T) {
	var auth atomic.Value
	srv, _ := serve(t, `{"ads_blocked_today":1234,"clients":{"active":7}}`, func(r *http.Request) { auth.Store(r.Header.Get("Authorization")) })
	s := Source{Name: "pihole", URL: srv.URL + "/api", Enabled: true,
		Auth:   mcpclient.Auth{Kind: mcpclient.AuthBearer, Sealed: "sealed:tok"},
		Fields: []Field{{Label: "Blocked today", Path: "ads_blocked_today"}, {Label: "Clients", Path: "clients.active"}, {Label: "Gone", Path: "nope"}}}
	r := NewReader(plainHTTP{}, openPlain, nil)
	got, err := r.Read(context.Background(), s)
	if err != nil {
		t.Fatal(err)
	}
	if auth.Load() != "Bearer tok" {
		t.Errorf("the sealed value should be opened and sent as a bearer header, got %v", auth.Load())
	}
	if len(got.Values) != 3 || got.Values[0].Value != 1234.0 || got.Values[1].Value != 7.0 || !got.Values[2].Missing {
		t.Errorf("values: %+v", got.Values)
	}
	text := got.ToolText()
	if !strings.Contains(text, "Blocked today") || strings.Contains(text, "answer") {
		t.Errorf("with fields the model reads only the fields: %s", text)
	}
}

func TestRead_NoFieldsHandsOnTheAnswer(t *testing.T) {
	srv, _ := serve(t, `{"a":1}`, nil)
	r := NewReader(plainHTTP{}, openPlain, nil)
	got, err := r.Read(context.Background(), Source{Name: "raw", URL: srv.URL, Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(got.ToolText()), &out); err != nil || out["answer"] == nil {
		t.Errorf("tool text: %s (%v)", got.ToolText(), err)
	}
}

func TestRead_SharedForMinEveryAndFreshAfter(t *testing.T) {
	srv, hits := serve(t, `{"v":1}`, nil)
	c := &clock{t: time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)}
	r := NewReader(plainHTTP{}, openPlain, c.now)
	s := Source{Name: "v", URL: srv.URL, Enabled: true}
	for range 3 {
		if _, err := r.Read(context.Background(), s); err != nil {
			t.Fatal(err)
		}
	}
	if hits.Load() != 1 {
		t.Fatalf("three reads inside %v should make one request, made %d", MinEvery, hits.Load())
	}
	c.t = c.t.Add(MinEvery)
	_, _ = r.Read(context.Background(), s)
	s.Fields = []Field{{Label: "v", Path: "v"}}
	_, _ = r.Read(context.Background(), s)
	if hits.Load() != 3 {
		t.Errorf("an old reading and an edited source are read afresh: %d requests", hits.Load())
	}
}

func TestRead_FailuresNeverNameTheAddress(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "no", http.StatusForbidden) }))
	t.Cleanup(srv.Close)
	r := NewReader(plainHTTP{}, openPlain, nil)
	_, err := r.Fetch(context.Background(), Source{Name: "x", URL: srv.URL + "/secret-path", Enabled: true})
	if !errors.Is(err, ErrStatus) || strings.Contains(err.Error(), "secret-path") || !strings.Contains(err.Error(), "403") {
		t.Errorf("status: %v", err)
	}
	_, err = r.Fetch(context.Background(), Source{Name: "x", URL: "http://127.0.0.1:1/secret-path", Enabled: true})
	if !errors.Is(err, ErrUnreachable) || strings.Contains(err.Error(), "secret-path") {
		t.Errorf("unreachable: %v", err)
	}
	_, err = r.Fetch(context.Background(), Source{Name: "x", URL: srv.URL, Enabled: true, Auth: mcpclient.Auth{Kind: mcpclient.AuthBearer, Sealed: "garbage"}})
	if !errors.Is(err, ErrSecret) {
		t.Errorf("secret: %v", err)
	}
}

func TestRead_RefusesAHugeAnswer(t *testing.T) {
	srv, _ := serve(t, strings.Repeat("x", maxBodyBytes+10), nil)
	r := NewReader(plainHTTP{}, openPlain, nil)
	if _, err := r.Fetch(context.Background(), Source{Name: "x", URL: srv.URL, Enabled: true}); !errors.Is(err, ErrTooLarge) {
		t.Errorf("want ErrTooLarge, got %v", err)
	}
}

func TestTool(t *testing.T) {
	s := Source{Name: "pihole", About: "Ad blocking on the home network", URL: "http://192.168.50.2/admin/api.php?summary",
		Fields: []Field{{Label: "Blocked today", Path: "a", Unit: "queries"}}}
	tool := s.Tool()
	if tool.Name != "source__pihole" || tool.Ask || !stacksdk.ValidDynamicToolName(tool.Name) {
		t.Errorf("tool: %+v", tool)
	}
	if !strings.Contains(tool.Description, "Blocked today (queries)") || !strings.Contains(tool.Description, "192.168.50.2") || strings.Contains(tool.Description, "summary") {
		t.Errorf("the description names the fields and the host, never the path or query: %q", tool.Description)
	}
}
