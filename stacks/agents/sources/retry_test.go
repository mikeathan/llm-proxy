package sources

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

// flaky answers the first reply with status (0: drops the connection), and every later one with the data.
func flaky(t *testing.T, status int) *atomic.Int32 {
	t.Helper()
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hits.Add(1) == 1 {
			if status == 0 {
				c, _, _ := w.(http.Hijacker).Hijack()
				_ = c.Close()
				return
			}
			w.WriteHeader(status)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"n":7}`))
	}))
	t.Cleanup(srv.Close)
	flakyURL = srv.URL
	return &hits
}

var flakyURL string

func readOnce(t *testing.T) (Reading, error) {
	t.Helper()
	r := NewReader(plainHTTP{}, openPlain, time.Now)
	r.retryAfter = time.Millisecond
	src := Source{Name: "a", URL: flakyURL, Enabled: true, Reads: one("/x", Field{Label: "N", Path: "n"})}
	return r.Read(context.Background(), src, "main")
}

// A home server that is restarting or briefly overloaded answers a moment later: one more try spares the owner a red card for a blip.
func TestReadTriesOnceMoreAfterABlip(t *testing.T) {
	for name, status := range map[string]int{"dropped connection": 0, "bad gateway": 502, "unavailable": 503, "gateway timeout": 504} {
		t.Run(name, func(t *testing.T) {
			hits := flaky(t, status)
			got, err := readOnce(t)
			if err != nil || len(got.Values) != 1 || got.Values[0].Value != float64(7) {
				t.Fatalf("reading = %+v, %v: the second try should have answered", got, err)
			}
			if hits.Load() != 2 {
				t.Errorf("hits = %d, want 2", hits.Load())
			}
		})
	}
}

// A refusal is an answer, not a blip: trying again would only repeat it (and a wrong key would be sent twice).
func TestReadDoesNotRetryAnAnswer(t *testing.T) {
	for _, status := range []int{400, 401, 403, 404, 429, 500} {
		hits := flaky(t, status)
		if _, err := readOnce(t); err == nil {
			t.Fatalf("status %d: want an error", status)
		}
		if hits.Load() != 1 {
			t.Errorf("status %d: hits = %d, want 1", status, hits.Load())
		}
	}
}
