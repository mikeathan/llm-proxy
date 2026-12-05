package sources

import (
	"net/http"
	"time"

	"llm-proxy-stacks/sdk"
)

// clientIdle is how long a client may go unused before it is closed and dropped. A client holds a pool of connections for its services, so a
// panel's six reads share one TLS handshake; one that nobody reads through for this long is not worth its sockets.
const clientIdle = 2 * time.Minute

// kept is one shared client and when a read last went through it.
type kept struct {
	client *http.Client
	used   time.Time
}

// clientFor is the client for a source that trusts the certificate with this SHA-256 (nil: the system's own). A client is what the pin and the
// guard make it and nothing more (the sign-in travels in a header of each request), so the pin is the whole key: every source with the same trust
// shares one client, and its connections.
func (r *Reader) clientFor(pin []byte) (*http.Client, error) {
	key := string(pin)
	r.clientMu.Lock()
	defer r.clientMu.Unlock()
	if k, ok := r.clients[key]; ok {
		k.used = r.now()
		return k.client, nil
	}
	hc, err := r.http.Client(stacksdk.HTTPOptions{PinSHA256: pin})
	if err != nil {
		return nil, err
	}
	r.clients[key] = &kept{client: hc, used: r.now()}
	return hc, nil
}

// forgetClients closes the clients whose trust no listed source uses any more.
func (r *Reader) forgetClients(keep []Source) {
	pins := map[string]bool{}
	for _, s := range keep {
		pins[string(s.pinOf())] = true
	}
	r.clientMu.Lock()
	defer r.clientMu.Unlock()
	for key, k := range r.clients {
		if !pins[key] {
			k.client.CloseIdleConnections()
			delete(r.clients, key)
		}
	}
}

// sweepClients closes and drops the clients unused for clientIdle. A read in flight on one keeps working: closing only drops idle connections.
func (r *Reader) sweepClients() {
	now := r.now()
	r.clientMu.Lock()
	defer r.clientMu.Unlock()
	for key, k := range r.clients {
		if now.Sub(k.used) >= clientIdle {
			k.client.CloseIdleConnections()
			delete(r.clients, key)
		}
	}
}

// Close ends every kept connection. The stack calls it when it stops, so nothing the reader opened outlives it.
func (r *Reader) Close() {
	r.clientMu.Lock()
	defer r.clientMu.Unlock()
	for key, k := range r.clients {
		k.client.CloseIdleConnections()
		delete(r.clients, key)
	}
}
