package sources

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// chainServer answers /latest with {"id": <id>} and /items/<id> with the path it was asked, counting each.
func chainServer(t *testing.T, id string) (*httptest.Server, *atomic.Value, *atomic.Int32) {
	t.Helper()
	var asked atomic.Value
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/latest" {
			_, _ = w.Write([]byte(`{"id":` + id + `}`))
			return
		}
		asked.Store(r.URL.RequestURI())
		_, _ = w.Write([]byte(`{"name":"thing"}`))
	}))
	t.Cleanup(srv.Close)
	return srv, &asked, &hits
}

func chained(url string) Source {
	return Source{Name: "svc", URL: url, Enabled: true, Reads: []Read{
		{Name: "latest", Path: "/latest", Fields: []Field{{Label: "id", Path: "id"}}},
		{Name: "detail", From: "latest", Path: "/items/{id}?v=1", Fields: []Field{{Label: "Name", Path: "name"}}},
	}}
}

func TestChain_ASecondReadTakesTheFirstsValue(t *testing.T) {
	srv, asked, hits := chainServer(t, `"abc-123"`)
	s := chained(srv.URL)
	if err := s.Validate(); err != nil {
		t.Fatal(err)
	}
	r := NewReader(plainHTTP{}, openPlain, nil)
	got, err := r.Read(context.Background(), s, "detail")
	if err != nil || len(got.Values) != 1 || got.Values[0].Value != "thing" {
		t.Fatalf("read: %v %+v", err, got)
	}
	if asked.Load() != "/items/abc-123?v=1" {
		t.Errorf("asked %v", asked.Load())
	}
	if _, err := r.Read(context.Background(), s, "detail"); err != nil || hits.Load() != 2 {
		t.Errorf("both readings are kept for MinEvery: %v, %d requests", err, hits.Load())
	}
}

func TestChain_ANumberIdFillsAndAChangedValueIsReadAgain(t *testing.T) {
	var id atomic.Value
	id.Store("42")
	var asked atomic.Value
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/latest" {
			_, _ = w.Write([]byte(`{"id":` + id.Load().(string) + `}`))
			return
		}
		asked.Store(r.URL.Path)
		_, _ = w.Write([]byte(`{"name":"thing"}`))
	}))
	t.Cleanup(srv.Close)
	c := &clock{t: time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)}
	r := NewReader(plainHTTP{}, openPlain, c.now)
	s := chained(srv.URL)
	if _, err := r.Read(context.Background(), s, "detail"); err != nil || asked.Load() != "/items/42" {
		t.Fatalf("a whole number fills: %v %v", err, asked.Load())
	}
	id.Store("43")
	c.t = c.t.Add(MinEvery + time.Second)
	if _, err := r.Read(context.Background(), s, "detail"); err != nil || asked.Load() != "/items/43" {
		t.Errorf("a new value in the first read is a new address for the second: %v %v", err, asked.Load())
	}
}

func TestChain_RefusesValuesThatCouldReshapeTheAddress(t *testing.T) {
	for name, id := range map[string]string{
		"slashes":  `"../admin"`,
		"query":    `"a?x=1"`,
		"host":     `"//evil.example"`,
		"space":    `"a b"`,
		"list":     `["a"]`,
		"object":   `{"a":1}`,
		"fraction": `1.5`,
		"bool":     `true`,
		"null":     `null`,
		"empty":    `""`,
		"dots":     `".."`,
		"long":     `"` + strings.Repeat("a", 129) + `"`,
		"encoded":  `"%2e%2e"`,
	} {
		srv, asked, _ := chainServer(t, id)
		r := NewReader(plainHTTP{}, openPlain, nil)
		_, err := r.Read(context.Background(), chained(srv.URL), "detail")
		if !errors.Is(err, ErrChainValue) {
			t.Errorf("%s: %v", name, err)
		}
		if asked.Load() != nil {
			t.Errorf("%s: nothing is sent when the value is refused, but %v was", name, asked.Load())
		}
	}
}

func TestChain_ATestFetchResolvesToo(t *testing.T) {
	srv, asked, _ := chainServer(t, `7`)
	s := chained(srv.URL)
	rd, _ := s.ReadNamed("detail")
	if _, err := NewReader(plainHTTP{}, openPlain, nil).Fetch(context.Background(), s, rd); err != nil || asked.Load() != "/items/7?v=1" {
		t.Fatalf("fetch: %v %v", err, asked.Load())
	}
}

func TestChain_ValidationRules(t *testing.T) {
	base := "http://svc.example"
	first := Read{Name: "latest", Path: "/latest", Fields: []Field{{Label: "id", Path: "id"}}}
	cases := map[string][]Read{
		"a place and no From":      {first, {Name: "d", Path: "/items/{id}"}},
		"a From and no place":      {first, {Name: "d", From: "latest", Path: "/items"}},
		"a From that is not there": {first, {Name: "d", From: "nope", Path: "/items/{id}"}},
		"itself":                   {{Name: "d", From: "d", Path: "/items/{id}", Fields: []Field{{Label: "id", Path: "i"}}}},
		"a chain of two":           {first, {Name: "d", From: "latest", Path: "/i/{id}", Fields: []Field{{Label: "id", Path: "id"}}}, {Name: "e", From: "d", Path: "/j/{id}"}},
		"a label it does not pick": {first, {Name: "d", From: "latest", Path: "/items/{other}"}},
		"too many places":          {{Name: "latest", Path: "/l", Fields: []Field{{Label: "a", Path: "a"}, {Label: "b", Path: "b"}, {Label: "c", Path: "c"}, {Label: "d", Path: "d"}, {Label: "e", Path: "e"}}}, {Name: "x", From: "latest", Path: "/{a}/{b}/{c}/{d}/{e}"}},
		"a key in the address":     {first, {Name: "d", From: "latest", Path: "/items/{id}?token=x"}},
		"another host":             {first, {Name: "d", From: "latest", Path: "//evil.example/{id}"}},
	}
	for name, reads := range cases {
		if err := (Source{Name: "svc", URL: base, Reads: reads}).Validate(); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if err := (Source{Name: "svc", URL: base, Reads: []Read{first, {Name: "d", From: "latest", Path: "/items/{id}/files?id={id}"}}}).Validate(); err != nil {
		t.Errorf("a label may sit twice: %v", err)
	}
}

func TestChain_TheFirstReadFailingIsTheSecondsFailure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusInternalServerError) }))
	t.Cleanup(srv.Close)
	r := NewReader(plainHTTP{}, openPlain, nil)
	if _, err := r.Read(context.Background(), chained(srv.URL), "detail"); !errors.Is(err, ErrStatus) {
		t.Errorf("err = %v", err)
	}
}

// A POST that follows another read takes the value in its body, inside a JSON string, and a JSON object in the body is never taken for a place.
func TestChain_APostTakesTheValueInItsBody(t *testing.T) {
	var body atomic.Value
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/devices" {
			_, _ = w.Write([]byte(`{"devices":[{"uuid":"dev-1"}]}`))
			return
		}
		b, _ := io.ReadAll(r.Body)
		body.Store(string(b))
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	t.Cleanup(srv.Close)
	s := Source{Name: "svc", URL: srv.URL, Enabled: true, Reads: []Read{
		{Name: "devices", Path: "/devices", Fields: []Field{{Label: "uuid", Path: "devices[0].uuid"}}},
		{Name: "state", From: "devices", Method: MethodPost, Path: "/state", Body: `{"q":[{"id":"{uuid}","r":{"r":["sensors"]}}],"all":true}`},
	}}
	if err := s.Validate(); err != nil {
		t.Fatal(err)
	}
	if _, err := NewReader(plainHTTP{}, openPlain, nil).Read(context.Background(), s, "state"); err != nil {
		t.Fatal(err)
	}
	if got := body.Load(); got != `{"q":[{"id":"dev-1","r":{"r":["sensors"]}}],"all":true}` {
		t.Errorf("body sent %v", got)
	}
}

// Epoch places are not chain labels, and they are filled only when the request is sent: the kept reading's key holds the place, so a panel that
// refreshes inside the floor makes one request, not one per second.
func TestChain_EpochPlacesAreFilledLateAndKeepTheCache(t *testing.T) {
	var asked atomic.Value
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		asked.Store(r.URL.RawQuery)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[]`))
	}))
	t.Cleanup(srv.Close)
	c := &clock{t: time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC)}
	s := Source{Name: "svc", URL: srv.URL, Enabled: true, Reads: []Read{{Name: "air", Path: "/t?from={epoch:-1h}&to={epoch:now}"}}}
	if err := s.Validate(); err != nil {
		t.Fatal(err)
	}
	r := NewReader(plainHTTP{}, openPlain, c.now)
	if _, err := r.Read(context.Background(), s, "air"); err != nil {
		t.Fatal(err)
	}
	if got := asked.Load(); got != "from=1797408000&to=1797411600" {
		t.Errorf("asked %v", got)
	}
	c.t = c.t.Add(5 * time.Second)
	if _, err := r.Read(context.Background(), s, "air"); err != nil || hits.Load() != 1 {
		t.Errorf("a second read inside the floor: %v, %d requests", err, hits.Load())
	}
}
