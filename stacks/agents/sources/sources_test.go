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

func one(path string, fields ...Field) []Read {
	return []Read{{Name: "main", Path: path, Fields: fields}}
}

func TestValidate(t *testing.T) {
	good := Source{Name: "jellyfin", URL: "http://192.168.50.10:8096", Enabled: true, Reads: []Read{
		{Name: "counts", Path: "/Items/Counts", Fields: []Field{{Label: "Movies", Path: "MovieCount"}}},
		{Name: "playing", Path: "/Sessions?activeWithinSeconds=60"},
	}}
	if err := good.Validate(); err != nil {
		t.Fatalf("good: %v", err)
	}
	if err := (Source{Name: "a", URL: "http://x/jf/", Reads: one("/System/Info")}).Validate(); err != nil {
		t.Errorf("a base with a path prefix: %v", err)
	}
	bad := map[string]Source{
		"name":          {Name: "Pi Hole", URL: "http://x", Reads: one("/a")},
		"scheme":        {Name: "a", URL: "ftp://x", Reads: one("/a")},
		"user":          {Name: "a", URL: "http://u:p@x", Reads: one("/a")},
		"query on base": {Name: "a", URL: "http://x/api?summary", Reads: one("/a")},
		"no reads":      {Name: "a", URL: "http://x"},
		"read name":     {Name: "a", URL: "http://x", Reads: []Read{{Name: "Counts", Path: "/a"}}},
		"twin reads":    {Name: "a", URL: "http://x", Reads: []Read{{Name: "a", Path: "/a"}, {Name: "a", Path: "/b"}}},
		"relative path": {Name: "a", URL: "http://x", Reads: one("Items/Counts")},
		"other host":    {Name: "a", URL: "http://x", Reads: one("//evil.example/steal")},
		"at host":       {Name: "a", URL: "http://x", Reads: one("@evil.example/steal")},
		"space":         {Name: "a", URL: "http://x", Reads: one("/a b")},
		"fragment":      {Name: "a", URL: "http://x", Reads: one("/a#b")},
		"key in query":  {Name: "a", URL: "http://x", Reads: one("/api?apikey=abc")},
		"token query":   {Name: "a", URL: "https://x", Reads: one("/api?Token=abc")},
		"field path":    {Name: "a", URL: "http://x", Reads: one("/a", Field{Label: "v", Path: "a..b"})},
		"field address": {Name: "a", URL: "http://x", Reads: one("/a", Field{Label: "counts", Path: "/Items/Counts"})},
		"field label":   {Name: "a", URL: "http://x", Reads: one("/a", Field{Label: "", Path: "a"})},
		"twin labels":   {Name: "a", URL: "http://x", Reads: one("/a", Field{Label: "v", Path: "a"}, Field{Label: "v", Path: "b"})},
		"auth":          {Name: "a", URL: "http://x", Reads: one("/a"), Auth: mcpclient.Auth{Kind: "magic"}},
	}
	for what, s := range bad {
		if err := s.Validate(); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: want a refusal, got %v", what, err)
		}
	}
	if err := bad["field address"].Validate(); !strings.Contains(err.Error(), "read's path") {
		t.Errorf("a value that looks like an address says where it goes: %v", err)
	}
}

func TestAddress_JoinsTheBaseAndThePath(t *testing.T) {
	s := Source{Name: "a", URL: "http://192.168.50.10:8096/jf/", Reads: one("/Items/Counts?x=1")}
	got, err := s.Address(s.Reads[0])
	if err != nil || got != "http://192.168.50.10:8096/jf/Items/Counts?x=1" {
		t.Errorf("address = %q, %v", got, err)
	}
}

func TestRead_PicksFieldsAndSendsTheSealedHeader(t *testing.T) {
	var auth, path atomic.Value
	srv, _ := serve(t, `{"ads_blocked_today":1234,"clients":{"active":7}}`, func(r *http.Request) {
		auth.Store(r.Header.Get("Authorization"))
		path.Store(r.URL.Path)
	})
	s := Source{Name: "pihole", URL: srv.URL, Enabled: true,
		Auth:  mcpclient.Auth{Kind: mcpclient.AuthBearer, Sealed: "sealed:tok"},
		Reads: []Read{{Name: "summary", Path: "/api/summary", Fields: []Field{{Label: "Blocked today", Path: "ads_blocked_today"}, {Label: "Clients", Path: "clients.active"}, {Label: "Gone", Path: "nope"}}}}}
	r := NewReader(plainHTTP{}, openPlain, nil)
	got, err := r.Read(context.Background(), s, "summary")
	if err != nil {
		t.Fatal(err)
	}
	if auth.Load() != "Bearer tok" || path.Load() != "/api/summary" {
		t.Errorf("the sealed value goes as a bearer header to the read's path: %v %v", auth.Load(), path.Load())
	}
	if len(got.Values) != 3 || got.Values[0].Value != 1234.0 || got.Values[1].Value != 7.0 || !got.Values[2].Missing || got.AllMissing() {
		t.Errorf("values: %+v", got.Values)
	}
	text := got.ToolText(0)
	if !strings.Contains(text, "Blocked today") || strings.Contains(text, "answer") {
		t.Errorf("with fields the model reads only the fields: %s", text)
	}
	if _, err := r.Read(context.Background(), s, "other"); !errors.Is(err, ErrNoRead) {
		t.Errorf("an unsaved read is refused: %v", err)
	}
}

func TestReading_AllMissing(t *testing.T) {
	if !(Reading{Values: []Value{{Missing: true}, {Missing: true}}}).AllMissing() || (Reading{}).AllMissing() {
		t.Error("all missing only when values were asked for and none came")
	}
}

func TestRead_NoFieldsHandsOnTheAnswer(t *testing.T) {
	srv, _ := serve(t, `{"a":1}`, nil)
	r := NewReader(plainHTTP{}, openPlain, nil)
	got, err := r.Read(context.Background(), Source{Name: "raw", URL: srv.URL, Enabled: true, Reads: one("/")}, "")
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(got.ToolText(0)), &out); err != nil || out["answer"] == nil || out["read"] != "main" {
		t.Errorf("tool text: %s (%v)", got.ToolText(0), err)
	}
}

func TestRead_AWebPageIsRefused(t *testing.T) {
	for what, h := range map[string]http.HandlerFunc{
		"by type": func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte("<div>hi</div>"))
		},
		"by body": func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/octet-stream")
			_, _ = w.Write([]byte("\n <!DOCTYPE html><html><title>Jellyfin</title></html>"))
		},
	} {
		srv := httptest.NewServer(h)
		r := NewReader(plainHTTP{}, openPlain, nil)
		_, err := r.Fetch(context.Background(), Source{Name: "x", URL: srv.URL, Reads: one("/")}, one("/")[0])
		srv.Close()
		if !errors.Is(err, ErrWebPage) {
			t.Errorf("%s: want ErrWebPage, got %v", what, err)
		}
	}
	srv, _ := serve(t, "plain words", nil)
	if got, err := NewReader(plainHTTP{}, openPlain, nil).Fetch(context.Background(), Source{Name: "x", URL: srv.URL, Reads: one("/")}, one("/")[0]); err != nil || got.Body != "plain words" {
		t.Errorf("plain text is still an answer: %v %v", got.Body, err)
	}
}

func TestRead_SharedForMinEveryPerReadAndFreshAfter(t *testing.T) {
	srv, hits := serve(t, `{"v":1}`, nil)
	c := &clock{t: time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)}
	r := NewReader(plainHTTP{}, openPlain, c.now)
	s := Source{Name: "v", URL: srv.URL, Enabled: true, Reads: []Read{{Name: "a", Path: "/a"}, {Name: "b", Path: "/b"}}}
	for range 3 {
		if _, err := r.Read(context.Background(), s, "a"); err != nil {
			t.Fatal(err)
		}
	}
	if hits.Load() != 1 {
		t.Fatalf("three reads inside %v should make one request, made %d", MinEvery, hits.Load())
	}
	if got, _ := r.Read(context.Background(), s, "b"); got.Read != "b" || hits.Load() != 2 {
		t.Fatalf("another read of the same source is its own request: %+v %d", got, hits.Load())
	}
	c.t = c.t.Add(MinEvery)
	_, _ = r.Read(context.Background(), s, "a")
	s.Reads[0].Fields = []Field{{Label: "v", Path: "v"}}
	_, _ = r.Read(context.Background(), s, "a")
	if hits.Load() != 4 {
		t.Errorf("an old reading and an edited read are read afresh: %d requests", hits.Load())
	}
}

func TestRead_FailuresNeverNameTheAddress(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "no", http.StatusForbidden) }))
	t.Cleanup(srv.Close)
	r := NewReader(plainHTTP{}, openPlain, nil)
	rd := Read{Name: "x", Path: "/secret-path"}
	_, err := r.Fetch(context.Background(), Source{Name: "x", URL: srv.URL, Enabled: true}, rd)
	if !errors.Is(err, ErrStatus) || strings.Contains(err.Error(), "secret-path") || !strings.Contains(err.Error(), "403") {
		t.Errorf("status: %v", err)
	}
	_, err = r.Fetch(context.Background(), Source{Name: "x", URL: "http://127.0.0.1:1", Enabled: true}, rd)
	if !errors.Is(err, ErrUnreachable) || strings.Contains(err.Error(), "secret-path") {
		t.Errorf("unreachable: %v", err)
	}
	_, err = r.Fetch(context.Background(), Source{Name: "x", URL: srv.URL, Enabled: true, Auth: mcpclient.Auth{Kind: mcpclient.AuthBearer, Sealed: "garbage"}}, rd)
	if !errors.Is(err, ErrSecret) {
		t.Errorf("secret: %v", err)
	}
}

func TestRead_RefusesAHugeAnswer(t *testing.T) {
	srv, _ := serve(t, strings.Repeat("x", maxBodyBytes+10), nil)
	r := NewReader(plainHTTP{}, openPlain, nil)
	if _, err := r.Fetch(context.Background(), Source{Name: "x", URL: srv.URL, Enabled: true}, one("/")[0]); !errors.Is(err, ErrTooLarge) {
		t.Errorf("want ErrTooLarge, got %v", err)
	}
}

func TestForget_DropsGoneReads(t *testing.T) {
	srv, hits := serve(t, `{}`, nil)
	r := NewReader(plainHTTP{}, openPlain, nil)
	s := Source{Name: "v", URL: srv.URL, Reads: []Read{{Name: "a", Path: "/a"}, {Name: "b", Path: "/b"}}}
	_, _ = r.Read(context.Background(), s, "a")
	_, _ = r.Read(context.Background(), s, "b")
	r.Forget([]Source{{Name: "v", Reads: []Read{{Name: "a", Path: "/a"}}}})
	if len(r.cache) != 1 || len(r.locks) != 1 || hits.Load() != 2 {
		t.Errorf("kept: %d cached, %d locks", len(r.cache), len(r.locks))
	}
}

func TestTool(t *testing.T) {
	s := Source{Name: "jellyfin", About: "The home media server", URL: "http://192.168.50.10:8096", Reads: []Read{
		{Name: "counts", Path: "/Items/Counts?secretish=1", Fields: []Field{{Label: "Movies", Path: "MovieCount", Unit: "films"}}},
		{Name: "playing", Path: "/Sessions", About: "what is playing now"},
	}}
	tool := s.Tool()
	if tool.Name != "source__jellyfin" || tool.Ask || !stacksdk.ValidDynamicToolName(tool.Name) {
		t.Errorf("tool: %+v", tool)
	}
	for _, want := range []string{"counts (answers Movies in films)", "playing (what is playing now)", "192.168.50.10:8096", `"read"`} {
		if !strings.Contains(tool.Description, want) {
			t.Errorf("description lacks %q: %q", want, tool.Description)
		}
	}
	if strings.Contains(tool.Description, "Items") || strings.Contains(tool.Description, "secretish") {
		t.Errorf("the description never names a path or a query: %q", tool.Description)
	}
	var schema struct {
		Required   []string
		Properties map[string]struct{ Enum []string }
	}
	if err := json.Unmarshal(tool.Schema, &schema); err != nil || len(schema.Properties["read"].Enum) != 2 || schema.Required[0] != "read" {
		t.Errorf("schema: %s %v", tool.Schema, err)
	}
}

// A draft for a saved source at the same host adds its reads to the saved ones (a read of the same name is replaced in its place) and
// keeps the saved sign-in; a draft for another host is taken as it is, with no sign-in, so a key never follows a draft to a new host.
func TestWithDraft(t *testing.T) {
	saved := Source{
		Name: "jellyfin", About: "My media server", URL: "http://192.168.50.10:8096", Enabled: true,
		Auth:  mcpclient.Auth{Kind: mcpclient.AuthHeader, Header: "Authorization", Sealed: "sealed"},
		Reads: []Read{{Name: "items", Path: "/Items"}, {Name: "counts", Path: "/Items/Counts"}},
	}
	draft := Source{
		Name: "jellyfin", URL: "http://192.168.50.10:8096/", Auth: mcpclient.Auth{Kind: mcpclient.AuthNone},
		Reads: []Read{{Name: "movies", Path: "/Items?IncludeItemTypes=Movie&Recursive=true"}, {Name: "counts", Path: "/Items/Counts?x=1"}},
	}
	got, merged := saved.WithDraft(draft)
	if !merged {
		t.Fatal("a draft for the same host is merged")
	}
	names := make([]string, len(got.Reads))
	for i, r := range got.Reads {
		names[i] = r.Name
	}
	if strings.Join(names, ",") != "items,counts,movies" || got.Reads[1].Path != "/Items/Counts?x=1" {
		t.Errorf("reads = %+v", got.Reads)
	}
	if got.Auth.Kind != mcpclient.AuthHeader || got.Auth.Header != "Authorization" || got.Auth.Sealed != "" || got.About != "My media server" || !got.Enabled {
		t.Errorf("merged = %+v: the sign-in kind, the words and the switch are kept, never the sealed key", got)
	}
	elsewhere := draft
	elsewhere.URL = "http://203.0.113.9:8096"
	if got, merged := saved.WithDraft(elsewhere); merged || len(got.Reads) != 2 || got.Auth.Kind != mcpclient.AuthNone || got.Reads[0].Name != "movies" {
		t.Errorf("a draft for another host is taken as it is: %+v", got)
	}
}

func TestReader_RemembersEachReadsLastOutcome(t *testing.T) {
	s := Source{Name: "jf", URL: "http://x", Enabled: true, Reads: []Read{{Name: "movies", Path: "/m"}, {Name: "info", Path: "/i"}}}
	r := NewReader(nil, nil, nil)
	if got := r.States(s); len(got) != 2 || got[0].State != StateUnknown {
		t.Fatalf("nothing read yet: %+v", got)
	}
	r.Note(s, s.Reads[0], StateNeedsPicks, "")
	if got := r.States(s); got[0].State != StateNeedsPicks || got[1].State != StateUnknown {
		t.Errorf("one read cut: %+v", got)
	}
	r.Note(s, s.Reads[0], StateOK, "")
	if r.States(s)[0].State != StateOK {
		t.Error("a later whole answer clears it")
	}
	r.Note(s, s.Reads[0], StateNeedsPicks, "")
	changed := s
	changed.Reads = []Read{{Name: "movies", Path: "/m", Fields: []Field{{Label: "Name", Path: "Items[*].Name"}}}, s.Reads[1]}
	if r.States(changed)[0].State != StateUnknown {
		t.Error("an edited read starts clean: the old outcome is about a read that no longer exists")
	}
}

func TestReadingDry_OnlyAFieldEmptyBesideItsFilledSiblingsIsDry(t *testing.T) {
	rd := Read{Name: "r", Fields: []Field{{Label: "Title", Path: "Items[*].Name"}, {Label: "Plays", Path: "Items[*].UserData.PlayCount"}, {Label: "Total", Path: "Count"}}}
	list := func(n int) any { return make([]any, n) }
	got := func(vs ...Value) []string {
		var out []string
		for _, f := range (Reading{Values: vs}).Dry(rd) {
			out = append(out, f.Label)
		}
		return out
	}
	if d := got(Value{Value: list(101)}, Value{Value: list(0)}, Value{Value: 101}); len(d) != 1 || d[0] != "Plays" {
		t.Errorf("Plays is empty beside 101 titles: %v", d)
	}
	if d := got(Value{Value: list(0)}, Value{Value: list(0)}, Value{Value: 0}); len(d) != 0 {
		t.Errorf("an empty library is not a broken read: %v", d)
	}
	if d := got(Value{Value: list(0)}, Value{Value: list(0)}, Value{Value: 0, Missing: true}); len(d) != 0 {
		t.Errorf("nothing filled, so nothing to compare: %v", d)
	}
}
