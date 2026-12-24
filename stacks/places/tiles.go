package places

import (
	"container/list"
	"context"
	"encoding/json"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"llm-proxy-stacks/sdk"
)

// The map comes from OpenFreeMap (ADR-0178): no key, no account, no limit on use. The browser asks this service and never that server, so the page's own
// rule that nothing may load from elsewhere stays as it is, and every request passes the guarded fetch.
const (
	mapHost       = "https://tiles.openfreemap.org"
	mapIndex      = mapHost + "/planet"
	tileMediaType = "application/x-protobuf"
	maxZoom       = 14
	// maxTileBytes has room over the fullest city tile measured (the Louvre, 1.19 MB, 2026-12-23). It is more than the Fetch port gives other stacks, so the
	// core raises its ceiling for this one.
	maxTileBytes  = MaxTileBytes
	maxIndexBytes = 256 << 10
	// maxCachedBytes is what the tiles kept in memory may take; the disk holds more (shelf.go).
	maxCachedBytes = 32 << 20
	// The map is renewed about weekly under a new address: it is looked up again after versionLife, and after a failed tile at most every versionRetry.
	versionLife  = 12 * time.Hour
	versionRetry = 5 * time.Minute
	// tilesAtOnce bounds the requests in flight to the map server.
	tilesAtOnce = 6
)

// MaxTileBytes is the largest answer this stack asks for.
const MaxTileBytes = 4 << 20

// atlas reads map tiles: from memory, from disk, and only then from their servers.
type atlas struct {
	fetch stacksdk.Fetch
	now   func() time.Time
	gate  chan struct{}
	// shelf is the map on disk; nil where there is none.
	shelf *shelf
	// gone remembers the deep tiles a server does not have, so they are not asked for again with every move of the map.
	gone *recent[square, struct{}]

	mu      sync.Mutex
	pattern string
	learned time.Time
	order   *list.List
	byTile  map[square]*list.Element
	bytes   int
}

type cachedTile struct {
	q    square
	body []byte
}

const (
	// goneLife is short, because a server that cannot be reached looks the same as one without the tile.
	goneLife = time.Hour
	maxGone  = 4000
)

func newAtlas(fetch stacksdk.Fetch, now func() time.Time, kept *shelf) *atlas {
	return &atlas{fetch: fetch, now: now, gate: make(chan struct{}, tilesAtOnce), shelf: kept, gone: newRecent[square, struct{}](now, goneLife, maxGone), order: list.New(), byTile: map[square]*list.Element{}}
}

var errNoTile = stacksdk.Errorf(stacksdk.CodeNotFound, "the map has nothing here")

// tile returns one tile. A kept one that is old is renewed, and used as it is when that fails: an old map is better than none.
func (a *atlas) tile(ctx context.Context, q square) ([]byte, error) {
	if !q.valid() {
		return nil, stacksdk.Errorf(stacksdk.CodeInvalid, "there is no such map tile")
	}
	if body, ok := a.cached(q); ok {
		return body, nil
	}
	if _, ok := a.gone.get(q); ok {
		return nil, errNoTile
	}
	old, kept := a.onShelf(ctx, q)
	if kept && a.now().Sub(old.got) < layerSpecs[q.Layer].freshFor {
		a.keep(q, old.body)
		return old.body, nil
	}
	body, err := a.renew(ctx, q, 0)
	if err != nil && kept {
		a.keep(q, old.body)
		return old.body, nil
	}
	return body, err
}

// renew fetches a tile from its server and keeps it, for a saved area when area is not zero.
func (a *atlas) renew(ctx context.Context, q square, area int64) ([]byte, error) {
	body, err := a.ask(ctx, q)
	if err != nil {
		return nil, err
	}
	a.keep(q, body)
	if a.shelf != nil {
		if err := a.shelf.put(ctx, q, body, area); err != nil && area != 0 {
			return nil, err // a tile that is only cached is still shown when the disk refuses it
		}
	}
	return body, nil
}

func (a *atlas) onShelf(ctx context.Context, q square) (keptTile, bool) {
	if a.shelf == nil {
		return keptTile{}, false
	}
	return a.shelf.get(ctx, q)
}

// ask is one request to a map server, a few at a time.
func (a *atlas) ask(ctx context.Context, q square) ([]byte, error) {
	select {
	case a.gate <- struct{}{}:
		defer func() { <-a.gate }()
	case <-ctx.Done():
		return nil, stacksdk.Errorf(stacksdk.CodeTimeout, msgMapSlow)
	}
	if spec := layerSpecs[q.Layer]; spec.pattern != "" {
		return a.askPicture(ctx, spec, q)
	}
	pattern, err := a.address(ctx, versionLife)
	if err != nil {
		return nil, err
	}
	body, err := a.get(ctx, pattern, q.tile)
	if err != nil && stacksdk.CodeOf(err) == stacksdk.CodeInternal {
		// The address may be of a map that was replaced since.
		if renewed, again := a.address(ctx, versionRetry); again == nil && renewed != pattern {
			body, err = a.get(ctx, renewed, q.tile)
		}
	}
	return body, err
}

// askPicture gets a terrain or satellite tile. The fetch does not say why a server gave no answer, so below the zoom the whole world has, a failure counts as
// "no such tile": the map then stretches the one above it.
func (a *atlas) askPicture(ctx context.Context, spec layerSpec, q square) ([]byte, error) {
	body, err := a.get(ctx, spec.pattern, q.tile)
	if err == nil && !q.Layer.accepts(body) {
		err = stacksdk.Errorf(stacksdk.CodeInternal, msgMapDown)
	}
	if err != nil && q.Z > spec.everywhere && stacksdk.CodeOf(err) == stacksdk.CodeInternal {
		a.gone.put(q, struct{}{})
		return nil, errNoTile
	}
	return body, err
}

func (a *atlas) get(ctx context.Context, pattern string, t tile) ([]byte, error) {
	at := strings.NewReplacer("{z}", strconv.Itoa(t.Z), "{x}", strconv.Itoa(t.X), "{y}", strconv.Itoa(t.Y)).Replace(pattern)
	resp, err := a.fetch.Get(ctx, stacksdk.FetchRequest{URL: at, MaxBytes: maxTileBytes})
	if err != nil {
		return nil, mapError(err)
	}
	if resp.Truncated {
		return nil, stacksdk.Errorf(stacksdk.CodeInternal, "this part of the map is too large to show")
	}
	return resp.Body, nil
}

// address is the pattern of the current map's tiles, looked up when it is older than age. A lookup that fails leaves the last one in use.
func (a *atlas) address(ctx context.Context, age time.Duration) (string, error) {
	a.mu.Lock()
	pattern, learned := a.pattern, a.learned
	a.mu.Unlock()
	if pattern != "" && a.now().Sub(learned) < age {
		return pattern, nil
	}
	found, err := a.lookUp(ctx)
	if err != nil {
		if pattern != "" {
			return pattern, nil
		}
		return "", err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.pattern, a.learned = found, a.now()
	return found, nil
}

func (a *atlas) lookUp(ctx context.Context) (string, error) {
	resp, err := a.fetch.Get(ctx, stacksdk.FetchRequest{URL: mapIndex, Accept: "application/json", MaxBytes: maxIndexBytes})
	if err != nil {
		return "", mapError(err)
	}
	var index struct {
		Tiles []string `json:"tiles"`
	}
	if json.Unmarshal(resp.Body, &index) != nil || len(index.Tiles) == 0 || !isTilePattern(index.Tiles[0]) {
		return "", stacksdk.Errorf(stacksdk.CodeInternal, msgMapDown)
	}
	return index.Tiles[0], nil
}

// isTilePattern holds the address the map server gives to that same server: what it answers never decides where this service connects.
func isTilePattern(s string) bool {
	u, err := url.Parse(s)
	return err == nil && strings.HasPrefix(s, mapHost+"/") && u.Host == strings.TrimPrefix(mapHost, "https://") && u.User == nil && u.RawQuery == "" &&
		strings.Count(s, "{") == 3 && strings.HasSuffix(s, "/{z}/{x}/{y}.pbf")
}

func (a *atlas) cached(q square) ([]byte, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	e, ok := a.byTile[q]
	if !ok {
		return nil, false
	}
	a.order.MoveToFront(e)
	return e.Value.(cachedTile).body, true
}

// keep puts a tile in memory, in the place of an older copy.
func (a *atlas) keep(q square, body []byte) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if e, ok := a.byTile[q]; ok {
		a.drop(e)
	}
	a.byTile[q] = a.order.PushFront(cachedTile{q: q, body: body})
	a.bytes += len(body)
	for a.bytes > maxCachedBytes {
		a.drop(a.order.Back())
	}
}

func (a *atlas) drop(e *list.Element) {
	gone := a.order.Remove(e).(cachedTile)
	delete(a.byTile, gone.q)
	a.bytes -= len(gone.body)
}

// forget empties the memory, when the owner clears the map or resets everything.
func (a *atlas) forget() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.gone.clear()
	a.order.Init()
	clear(a.byTile)
	a.bytes = 0
}

const (
	msgMapDown = "the map service could not be reached; try again in a moment"
	msgMapSlow = "the map service took too long; try again, or look in a smaller area"
)

// mapError puts the port's refusal in words for this page and keeps its code.
func mapError(err error) error {
	switch code := stacksdk.CodeOf(err); code {
	case stacksdk.CodeUnavailable:
		return stacksdk.Errorf(code, "internet access is switched off, and the map comes from the internet: allow it under Settings, Safety")
	case stacksdk.CodeDenied:
		return stacksdk.Errorf(code, "the network rules under Settings, Safety refuse the map service")
	case stacksdk.CodeTimeout:
		return stacksdk.Errorf(code, msgMapSlow)
	default:
		return stacksdk.Errorf(stacksdk.CodeInternal, msgMapDown)
	}
}
