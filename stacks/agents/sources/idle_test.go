package sources

import (
	"context"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"llm-proxy-stacks/sdk"
)

// closingTransport counts the times its client is asked to drop idle connections.
type closingTransport struct {
	inner  http.RoundTripper
	closed *atomic.Int32
}

func (c closingTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	return c.inner.RoundTrip(r)
}
func (c closingTransport) CloseIdleConnections() { c.closed.Add(1) }

type countingHTTP struct{ closed *atomic.Int32 }

func (c countingHTTP) Client(stacksdk.HTTPOptions) (*http.Client, error) {
	return &http.Client{Transport: closingTransport{inner: http.DefaultTransport, closed: c.closed}}, nil
}

// Every read makes its own client, so one that leaves its keep-alive connection open holds a socket and two goroutines for 90 seconds per read.
func TestReadDropsItsIdleConnection(t *testing.T) {
	srv, _ := serve(t, `{"n":1}`, nil)
	var closed atomic.Int32
	r := NewReader(countingHTTP{closed: &closed}, openPlain, time.Now)
	src := Source{Name: "a", URL: srv.URL, Enabled: true, Reads: one("/x", Field{Label: "N", Path: "n"})}
	if _, err := r.Read(context.Background(), src, "main"); err != nil {
		t.Fatalf("read: %v", err)
	}
	if closed.Load() == 0 {
		t.Fatal("the read left its client's idle connection open")
	}
}
