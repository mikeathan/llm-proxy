package places

import (
	"crypto/rand"
	"encoding/hex"
	"slices"
	"sync"
	"time"
)

// What this stack only remembers for a while, in memory: where the owner is, what was found, and the points of interest of the squares read.

const (
	// hereLife is how long a position the browser gave is used. It is never written down.
	hereLife = 30 * time.Minute
	// resultLife is how long a map in a chat can still be drawn.
	resultLife = 24 * time.Hour
	maxResults = 40
	poiLife    = 24 * time.Hour
	// maxKnown is how many entries of places stay in memory.
	maxKnown = 500
)

// hereNow is the position the owner's browser gave last.
type hereNow struct {
	mu    sync.Mutex
	at    Point
	until time.Time
}

func (h *hereNow) set(p Point, until time.Time) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.at, h.until = p, until
}

func (h *hereNow) get(now time.Time) (Point, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.at, now.Before(h.until)
}

// recent keeps the newest values of a key for a time: a map with an age and a size.
type recent[K comparable, V any] struct {
	mu   sync.Mutex
	now  func() time.Time
	life time.Duration
	max  int
	byID map[K]dated[V]
}

type dated[V any] struct {
	at    time.Time
	value V
}

func newRecent[K comparable, V any](now func() time.Time, life time.Duration, most int) *recent[K, V] {
	return &recent[K, V]{now: now, life: life, max: most, byID: map[K]dated[V]{}}
}

func (r *recent[K, V]) get(k K) (V, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	d, ok := r.byID[k]
	if !ok || r.now().Sub(d.at) >= r.life {
		var none V
		return none, false
	}
	return d.value, true
}

func (r *recent[K, V]) put(k K, v V) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.byID[k] = dated[V]{at: r.now(), value: v}
	for len(r.byID) > r.max {
		var oldest K
		var at time.Time
		first := true
		for id, d := range r.byID {
			if first || d.at.Before(at) {
				oldest, at, first = id, d.at, false
			}
		}
		delete(r.byID, oldest)
	}
}

func (r *recent[K, V]) clear() {
	r.mu.Lock()
	defer r.mu.Unlock()
	clear(r.byID)
}

// results are the looks around the page and the chat can still show.
type results struct{ *recent[string, Result] }

// keep gives the result an id nobody can guess and remembers it.
func (r results) keep(res Result) Result {
	var b [12]byte
	_, _ = rand.Read(b[:]) // crypto/rand never fails (Go 1.24)
	res.ID = hex.EncodeToString(b[:])
	r.put(res.ID, res)
	return res
}

// toldPlaces are the places the model was given last, so "the second one" can be looked up.
type toldPlaces struct {
	mu   sync.Mutex
	list []Place
}

func (t *toldPlaces) set(list []Place) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.list = slices.Clone(list)
}

func (t *toldPlaces) get() []Place {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.list
}
