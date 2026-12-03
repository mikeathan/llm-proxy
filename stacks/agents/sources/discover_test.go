package sources

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"llm-proxy-stacks/agents/mcpclient"
)

const openAPI3 = `{"openapi":"3.0.1","info":{"title":"Jellyfin API","version":"10.11"},"servers":[{"url":"/api"}],"paths":{
"/System/Info":{"get":{"summary":"Gets information about the server.","operationId":"GetSystemInfo"}},
"/Items/Counts":{"get":{"operationId":"GetItemCounts"}},
"/Items/{itemId}":{"get":{"summary":"Gets an item."}},
"/Search":{"get":{"summary":"Search.","parameters":[{"name":"term","in":"query","required":true}]}},
"/Sessions":{"get":{"summary":"Gets sessions.","parameters":[{"name":"activeWithinSeconds","in":"query"}]}},
"/Library/Refresh":{"post":{"summary":"Starts a scan."}}}}`

func TestParseSpec_OpenAPI3(t *testing.T) {
	base, _ := url.Parse("http://192.168.50.10:8096")
	d, err := ParseSpec([]byte(openAPI3), base)
	if err != nil {
		t.Fatal(err)
	}
	if d.Title != "Jellyfin API" || d.Version != "10.11" {
		t.Errorf("info: %+v", d)
	}
	var paths []string
	for _, c := range d.Reads {
		paths = append(paths, c.Path)
	}
	if strings.Join(paths, ",") != "/api/Items/Counts,/api/Sessions,/api/System/Info" {
		t.Fatalf("reads = %v", paths)
	}
	if d.NeedValues != 2 {
		t.Errorf("a path with a {part} and a required query are counted, not offered: %d", d.NeedValues)
	}
	if d.Reads[2].Name != "info" || d.Reads[2].About != "Gets information about the server." || d.Reads[0].Name != "counts" || d.Reads[0].About != "GetItemCounts" {
		t.Errorf("names and summaries: %+v", d.Reads)
	}
	for _, c := range d.Reads {
		if !namePattern.MatchString(c.Name) {
			t.Errorf("a name the form can save: %q", c.Name)
		}
	}
}

func TestParseSpec_SwaggerBasePathAndForeignServer(t *testing.T) {
	base, _ := url.Parse("http://pi.hole")
	d, err := ParseSpec([]byte(`{"swagger":"2.0","basePath":"/admin/api","paths":{"/stats/summary":{"get":{}}}}`), base)
	if err != nil || len(d.Reads) != 1 || d.Reads[0].Path != "/admin/api/stats/summary" || d.Reads[0].Name != "summary" {
		t.Fatalf("swagger: %+v %v", d, err)
	}
	d, err = ParseSpec([]byte(`{"openapi":"3.1.0","servers":[{"url":"https://evil.example/v1"}],"paths":{"/a":{"get":{}}}}`), base)
	if err != nil || len(d.Reads) != 1 || d.Reads[0].Path != "/a" {
		t.Fatalf("a server on another host is not a prefix, and never a target: %+v %v", d, err)
	}
	d, _ = ParseSpec([]byte(`{"openapi":"3.1.0","servers":[{"url":"http://pi.hole/api"}],"paths":{"/a":{"get":{}}}}`), base)
	if len(d.Reads) != 1 || d.Reads[0].Path != "/api/a" {
		t.Fatalf("a server on the same host gives its path: %+v", d)
	}
}

func TestParseSpec_Refusals(t *testing.T) {
	base, _ := url.Parse("http://x")
	if _, err := ParseSpec([]byte("openapi: 3.0.0\npaths: {}\n"), base); !errors.Is(err, ErrSpecNotJSON) {
		t.Errorf("YAML: %v", err)
	}
	if _, err := ParseSpec([]byte(`{"hello":"world"}`), base); !errors.Is(err, ErrNoSpec) {
		t.Errorf("JSON that is not a description: %v", err)
	}
	if _, err := ParseSpec([]byte(`{"openapi":"3","paths":{"/a?apikey=1":{"get":{}}}}`), base); err != nil {
		t.Errorf("a path holding a key is left out, not an error: %v", err)
	}
}

func TestParseSpec_Bounds(t *testing.T) {
	base, _ := url.Parse("http://x")
	var b strings.Builder
	b.WriteString(`{"openapi":"3","paths":{`)
	for i := range MaxCandidates + 20 {
		if i > 0 {
			b.WriteString(",")
		}
		fmt.Fprintf(&b, `"/things/item%d":{"get":{}}`, i)
	}
	b.WriteString("}}")
	d, err := ParseSpec([]byte(b.String()), base)
	if err != nil || len(d.Reads) != MaxCandidates || d.More != 20 {
		t.Fatalf("bounded: %d more %d %v", len(d.Reads), d.More, err)
	}
	seen := map[string]bool{}
	for _, c := range d.Reads {
		if seen[c.Name] {
			t.Fatalf("names are unique: %q", c.Name)
		}
		seen[c.Name] = true
	}
}

// Discover tries the usual places in order through the source's own sign-in, skips a web page and a missing one, and stops at the first
// description.
func TestDiscover_TriesTheUsualPlaces(t *testing.T) {
	var asked []string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.Path)
		if r.Header.Get("X-Api-Key") != "k1" {
			http.Error(w, "no", http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/openapi.json":
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte("<!doctype html><html></html>"))
		case "/api-docs/openapi.json":
			_, _ = w.Write([]byte(openAPI3))
		default:
			http.NotFound(w, r)
		}
	}))
	defer ts.Close()
	r := NewReader(plainHTTP{}, openPlain, nil)
	src := Source{Name: "jf", URL: ts.URL, Auth: mcpclient.Auth{Kind: mcpclient.AuthHeader, Header: "X-Api-Key", Sealed: "sealed:k1"}}
	d, err := r.Discover(t.Context(), src, "")
	if err != nil || d.SpecPath != "/api-docs/openapi.json" || len(d.Reads) != 3 {
		t.Fatalf("discover: %+v %v (asked %v)", d, err, asked)
	}
	if strings.Join(asked, ",") != "/openapi.json,/swagger.json,/api-docs/openapi.json" {
		t.Errorf("asked = %v", asked)
	}
	if _, err := r.Discover(t.Context(), src, "/nope.json"); !errors.Is(err, ErrNoSpec) {
		t.Errorf("a typed path that is not there: %v", err)
	}
	if _, err := r.Discover(t.Context(), src, "//evil.example/x"); err == nil {
		t.Error("a typed path stays on the source's host")
	}
}
