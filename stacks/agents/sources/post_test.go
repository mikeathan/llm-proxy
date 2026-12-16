package sources

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const graphQL = `{"query":"{ series { title } }"}`

func postRead(body string) Read {
	return Read{Name: "main", Method: MethodPost, Path: "/graphql", Body: body, Fields: []Field{{Label: "N", Path: "n"}}}
}

// A read may be a POST with a fixed body (a GraphQL query, a search the service takes only in a body): the owner saved the whole request, so the
// model still chooses only which read, never what is sent.
func TestPostReadSendsItsFixedBody(t *testing.T) {
	var method, ctype, got string
	srv, _ := serve(t, `{"n":3}`, func(r *http.Request) {
		method, ctype = r.Method, r.Header.Get("Content-Type")
		b, _ := io.ReadAll(r.Body)
		got = string(b)
	})
	r := NewReader(plainHTTP{}, openPlain, time.Now)
	src := Source{Name: "sonarr", URL: srv.URL, Enabled: true, Reads: []Read{postRead(graphQL)}}
	if err := src.Validate(); err != nil {
		t.Fatalf("validate: %v", err)
	}
	reading, err := r.Read(context.Background(), src, "main")
	if err != nil || len(reading.Values) != 1 || reading.Values[0].Value != float64(3) {
		t.Fatalf("reading = %+v, %v", reading, err)
	}
	if method != http.MethodPost || got != graphQL || !strings.HasPrefix(ctype, "application/json") {
		t.Errorf("method %q, content type %q, body %q", method, ctype, got)
	}
}

// A GET that was never given a method or body goes out as before.
func TestAReadWithoutAMethodIsAGet(t *testing.T) {
	var method string
	var length int64
	srv, _ := serve(t, `{"n":3}`, func(r *http.Request) { method, length = r.Method, r.ContentLength })
	r := NewReader(plainHTTP{}, openPlain, time.Now)
	src := Source{Name: "a", URL: srv.URL, Enabled: true, Reads: one("/x", Field{Label: "N", Path: "n"})}
	if _, err := r.Read(context.Background(), src, "main"); err != nil || method != http.MethodGet || length > 0 {
		t.Fatalf("method %q, length %d, %v", method, length, err)
	}
}

// A POST may not be a blip retried: the first try may have reached the service, and a service that treats a POST as an action would do it twice.
func TestAPostIsNeverRetried(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()
	r := NewReader(plainHTTP{}, openPlain, time.Now)
	r.retryAfter = time.Millisecond
	src := Source{Name: "a", URL: srv.URL, Enabled: true, Reads: []Read{postRead(graphQL)}}
	if _, err := r.Read(context.Background(), src, "main"); err == nil {
		t.Fatal("a 503 is a failure")
	}
	if hits.Load() != 1 {
		t.Errorf("hits = %d, want 1: a POST is sent once", hits.Load())
	}
}

func TestPostReadRules(t *testing.T) {
	base := "http://192.168.50.10:8989"
	ok := func(rd Read) error { return Source{Name: "a", URL: base, Reads: []Read{rd}}.Normalize().Validate() }
	if err := ok(postRead(graphQL)); err != nil {
		t.Fatalf("a good POST: %v", err)
	}
	bad := map[string]Read{
		"unknown method":        {Name: "main", Method: "DELETE", Path: "/x"},
		"put":                   {Name: "main", Method: "PUT", Path: "/x", Body: "{}"},
		"post with no body":     postRead(""),
		"body that is not JSON": postRead("query { x"),
		"body on a get":         {Name: "main", Path: "/x", Body: "{}"},
		"body with a key":       postRead(`{"query":"{x}","api_key":"abc"` + "}"),
		"nested password":       postRead(`{"variables":{"password":"abc"}}`),
		"too large":             postRead(`{"query":"` + strings.Repeat("a", maxBodyText) + `"}`),
	}
	for name, rd := range bad {
		if err := ok(rd); err == nil {
			t.Errorf("%s must be refused", name)
		}
	}
	if err := ok(Read{Name: "main", Method: "get", Path: "/x"}); err != nil {
		t.Errorf("a method is not case sensitive and GET is allowed: %v", err)
	}
	// ADR-0149 amends ADR-0115: a POST may follow another read, and its body may take the values (Blueair names the device in the body).
	chained := postRead(`{"ids":["{id}"]}`)
	chained.From = "other"
	if err := (Source{Name: "a", URL: base, Reads: []Read{{Name: "other", Path: "/y", Fields: []Field{{Label: "id", Path: "id"}}}, chained}}).Validate(); err != nil {
		t.Errorf("a chained POST that takes its value in the body: %v", err)
	}
	unquoted := postRead(`{"ids":[1]}`)
	unquoted.From = "other"
	if err := (Source{Name: "a", URL: base, Reads: []Read{{Name: "other", Path: "/y", Fields: []Field{{Label: "id", Path: "id"}}}, unquoted}}).Validate(); err == nil {
		t.Error("a chained read must take a value somewhere")
	}
}

// A POST and a GET of the same path are different reads: the saved one is kept separately.
func TestPostChangesTheCacheKey(t *testing.T) {
	s := Source{Name: "a", URL: "http://h"}
	get := Read{Name: "main", Path: "/g"}
	post := Read{Name: "main", Path: "/g", Method: MethodPost, Body: "{}"}
	if cacheKey(s, get) == cacheKey(s, post) {
		t.Error("a POST must not be answered from a GET's reading")
	}
}
