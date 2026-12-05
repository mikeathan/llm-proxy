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

// countingHTTP counts the clients it makes and the times a client is told to drop its idle connections.
type countingHTTP struct {
	made   *atomic.Int32
	closed *atomic.Int32
}

func newCounting() countingHTTP { return countingHTTP{made: &atomic.Int32{}, closed: &atomic.Int32{}} }

func (c countingHTTP) Client(stacksdk.HTTPOptions) (*http.Client, error) {
	c.made.Add(1)
	return &http.Client{Transport: closingTransport{inner: http.DefaultTransport, closed: c.closed}}, nil
}

func readAt(t *testing.T, r *Reader, url, name string) {
	t.Helper()
	src := Source{Name: name, URL: url, Enabled: true, Reads: one("/x", Field{Label: "N", Path: "n"})}
	if _, err := r.Fetch(context.Background(), src, src.Reads[0]); err != nil {
		t.Fatalf("read: %v", err)
	}
}

// Every read of a panel used to make its own client, and with it a new connection and a new TLS handshake: the clients are kept and shared.
func TestReadsShareOneClient(t *testing.T) {
	srv, _ := serve(t, `{"n":1}`, nil)
	h := newCounting()
	r := NewReader(h, openPlain, time.Now)
	for i := 0; i < 6; i++ {
		readAt(t, r, srv.URL, "a")
	}
	readAt(t, r, srv.URL, "b") // another source with the same trust shares it too
	if got := h.made.Load(); got != 1 {
		t.Fatalf("clients made = %d, want 1", got)
	}
}

// A pinned certificate is part of what a client is, so a source that trusts one never shares a client with one that trusts none.
func TestClientsAreKeyedByThePinnedCertificate(t *testing.T) {
	h := newCounting()
	r := NewReader(h, openPlain, time.Now)
	a, err := r.clientFor(nil)
	b, err2 := r.clientFor(make([]byte, 32))
	if err != nil || err2 != nil || a == b || h.made.Load() != 2 {
		t.Fatalf("a=%p b=%p made=%d: a pinned client must be its own", a, b, h.made.Load())
	}
	if again, _ := r.clientFor(nil); again != a {
		t.Fatal("the same trust must give the same client")
	}
}

// A client nobody has used for a while is closed and dropped, so a source that was deleted or never read again holds no socket.
func TestAnIdleClientIsClosedAndRebuilt(t *testing.T) {
	srv, _ := serve(t, `{"n":1}`, nil)
	h := newCounting()
	c := &clock{t: time.Unix(1000, 0)}
	r := NewReader(h, openPlain, c.now)
	readAt(t, r, srv.URL, "a")
	c.t = c.t.Add(clientIdle + time.Second)
	r.sweepClients()
	if h.closed.Load() != 1 {
		t.Fatalf("closed = %d, want 1: the idle client should have dropped its connections", h.closed.Load())
	}
	readAt(t, r, srv.URL, "a")
	if h.made.Load() != 2 {
		t.Fatalf("made = %d, want 2: a new client after the old one was dropped", h.made.Load())
	}
}

// A client that was just used is not swept.
func TestAClientInUseIsKept(t *testing.T) {
	srv, _ := serve(t, `{"n":1}`, nil)
	h := newCounting()
	c := &clock{t: time.Unix(1000, 0)}
	r := NewReader(h, openPlain, c.now)
	readAt(t, r, srv.URL, "a")
	c.t = c.t.Add(clientIdle - time.Second)
	r.sweepClients()
	if h.closed.Load() != 0 {
		t.Fatal("a client used a moment ago was closed")
	}
}

// Close, called when the stack stops, ends every connection.
func TestCloseDropsEveryClient(t *testing.T) {
	srv, _ := serve(t, `{"n":1}`, nil)
	h := newCounting()
	r := NewReader(h, openPlain, time.Now)
	readAt(t, r, srv.URL, "a")
	r.Close()
	if h.closed.Load() != 1 || len(r.clients) != 0 {
		t.Fatalf("closed = %d, kept = %d: Close must drop every client", h.closed.Load(), len(r.clients))
	}
}

// The one more try after a blip must not reuse the connection that just failed: a shared client may hold a socket the server already dropped.
func TestTheSecondTryStartsOnAFreshConnection(t *testing.T) {
	hits := flaky(t, 0)
	h := newCounting()
	r := NewReader(h, openPlain, time.Now)
	r.retryAfter = time.Millisecond
	src := Source{Name: "a", URL: flakyURL, Enabled: true, Reads: one("/x", Field{Label: "N", Path: "n"})}
	if _, err := r.Read(context.Background(), src, "main"); err != nil || hits.Load() != 2 {
		t.Fatalf("read: %v, hits %d", err, hits.Load())
	}
	if h.closed.Load() == 0 {
		t.Fatal("the retry reused the failed connection")
	}
}
