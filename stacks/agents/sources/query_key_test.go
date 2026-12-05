package sources

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"llm-proxy-stacks/agents/mcpclient"
)

const queryKey = "s3cr3t/key+1"

func querySource(url string) Source {
	return Source{Name: "plex", URL: url, Enabled: true,
		Auth:  mcpclient.Auth{Kind: mcpclient.AuthQuery, Header: "X-Plex-Token", Sealed: "sealed:" + queryKey},
		Reads: []Read{{Name: "main", Path: "/status?details=1", Fields: []Field{{Label: "N", Path: "n"}}}},
	}
}

// A service that only takes its key in the query gets it there, escaped, after the read's own query, and nowhere else.
func TestQueryKeyIsSentInTheQuery(t *testing.T) {
	var got *http.Request
	srv, _ := serve(t, `{"n":1}`, func(r *http.Request) { got = r.Clone(context.Background()) })
	r := NewReader(plainHTTP{}, openPlain, time.Now)
	src := querySource(srv.URL)
	if _, err := r.Read(context.Background(), src, "main"); err != nil {
		t.Fatalf("read: %v", err)
	}
	q := got.URL.Query()
	if q.Get("X-Plex-Token") != queryKey || q.Get("details") != "1" {
		t.Fatalf("query = %v: the key and the read's own query must both arrive", q)
	}
	if !strings.HasPrefix(got.URL.RawQuery, "details=1&") {
		t.Errorf("raw query = %q: the read's own query keeps its place", got.URL.RawQuery)
	}
	if got.Header.Get("Authorization") != "" {
		t.Error("a key in the query must not also go in a header")
	}
}

// The saved address never holds the key: it is added when the request is made, so no screen, ledger line or error that prints an address can show it.
func TestQueryKeyIsNeverInTheSavedAddress(t *testing.T) {
	src := querySource("http://192.168.50.10:32400")
	addr, err := src.Address(src.Reads[0])
	if err != nil || strings.Contains(addr, queryKey) || strings.Contains(addr, "X-Plex-Token") {
		t.Fatalf("address = %q, %v", addr, err)
	}
}

// Every failure of a read is a fixed phrase: none carries the key, whatever the transport's own error said.
func TestQueryKeyNeverAppearsInAFailure(t *testing.T) {
	status := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(401) }))
	defer status.Close()
	dead := httptest.NewServer(http.NotFoundHandler())
	deadURL := dead.URL
	dead.Close()
	for name, url := range map[string]string{"status": status.URL, "unreachable": deadURL} {
		r := NewReader(plainHTTP{}, openPlain, time.Now)
		r.retryAfter = time.Millisecond
		src := querySource(url)
		_, err := r.Read(context.Background(), src, "main")
		if err == nil {
			t.Fatalf("%s: expected a failure", name)
		}
		for _, text := range []string{err.Error(), r.States(src)[0].Detail} {
			if strings.Contains(text, queryKey) || strings.Contains(text, "s3cr3t") || strings.Contains(text, "%2F") {
				t.Errorf("%s: failure %q holds the key", name, text)
			}
		}
	}
}

func TestQueryKeyNeedsAParameterNameAndAKey(t *testing.T) {
	for _, bad := range []string{"", "x y", "1st", "a=b", "a&b", strings.Repeat("a", 41)} {
		a := mcpclient.Auth{Kind: mcpclient.AuthQuery, Header: bad}
		if a.Validate() == nil {
			t.Errorf("parameter name %q must be refused", bad)
		}
	}
	good := mcpclient.Auth{Kind: mcpclient.AuthQuery, Header: "api_key"}
	if err := good.Validate(); err != nil || !good.NeedsSecret() {
		t.Fatalf("good: %v", err)
	}
	if _, err := good.Headers(""); err == nil {
		t.Error("a half-set sign-in never goes out as none")
	}
	if _, err := good.Headers("k"); err != nil {
		t.Errorf("headers: %v", err)
	}
}

// A read that already names the parameter would send it twice, one of them the owner's own value: refused where the source is saved.
func TestAReadMayNotNameTheKeysParameter(t *testing.T) {
	src := querySource("http://192.168.50.10:32400")
	src.Reads[0].Path = "/status?x-plex-token=abc"
	if err := src.Validate(); err == nil {
		t.Fatal("a read that names the key's own parameter must be refused")
	}
	src.Reads[0].Path = "/status?details=1"
	if err := src.Validate(); err != nil {
		t.Fatalf("a clean read: %v", err)
	}
}

// The core's own warning stays: a key typed into a read's path is refused, because it would be saved in the clear.
func TestAKeyInAPathIsStillRefused(t *testing.T) {
	src := querySource("http://192.168.50.10:32400")
	src.Reads[0].Path = "/status?api_key=abc"
	if err := src.Validate(); err == nil {
		t.Fatal("a key typed into a path must still be refused")
	}
}
