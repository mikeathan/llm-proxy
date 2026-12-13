package attention

import (
	"sync"
	"time"
)

// Presence remembers which connector the owner last wrote from, so a notice that would go to every connector can go to the one the
// owner is looking at (plan attention-policy, rule 6). It is kept in memory only: after a restart the first notice goes to every
// connector, as it did before the policy, and the next message the owner sends starts it again. Safe for concurrent use; a nil
// *Presence notes and finds nothing.
type Presence struct {
	mu   sync.Mutex
	now  func() time.Time
	name string
	at   time.Time
}

// NewPresence returns an empty Presence reading time from now.
func NewPresence(now func() time.Time) *Presence { return &Presence{now: now} }

// Note records that the owner just wrote from the connector with this configured name.
func (p *Presence) Note(name string) {
	if p == nil || name == "" {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.name, p.at = name, p.now()
}

// Recent returns the connector the owner wrote from within the window; a zero or negative window is off.
func (p *Presence) Recent(window time.Duration) (string, bool) {
	if p == nil || window <= 0 {
		return "", false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.name == "" || p.now().Sub(p.at) > window {
		return "", false
	}
	return p.name, true
}

// Route points a delivery meant for every connector at the connector the owner wrote from within the window. It reports false, and the
// caller sends as before, when the delivery names its own target (a type, a configured name, the digest), when nothing is recent, or
// when the recent connector is no longer configured (exists says so).
func (p *Presence) Route(d Delivery, window time.Duration, exists func(string) bool) (Delivery, bool) {
	if d.Connector != "" || d.ByName || d.Digest {
		return d, false
	}
	name, ok := p.Recent(window)
	if !ok || !exists(name) {
		return d, false
	}
	d.Connector, d.ByName = name, true
	return d, true
}
