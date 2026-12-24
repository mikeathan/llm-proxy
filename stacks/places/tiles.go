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
	// maxCachedBytes is what the tiles kept in memory may take.
	maxCachedBytes = 32 << 20
	// The map is renewed about weekly under a new address: it is looked up again after versionLife, and after a failed tile at most every versionRetry.
	versionLife  = 12 * time.Hour
	versionRetry = 5 * time.Minute
	// tilesAtOnce bounds the requests in flight to the map server.
	tilesAtOnce = 6
)

// MaxTileBytes is the largest answer this stack asks for.
const MaxTileBytes = 4 << 20

// atlas reads map tiles and keeps the latest.
type atlas struct {
	fetch stacksdk.Fetch
	now   func() time.Time
	gate  chan struct{}

	mu      sync.Mutex
	pattern string
	learned time.Time
	order   *list.List
	byTile  map[tile]*list.Element
	bytes   int
}

type cachedTile struct {
	t    tile
	body []byte
}

func newAtlas(fetch stacksdk.Fetch, now func() time.Time) *atlas {
	return &atlas{fetch: fetch, now: now, gate: make(chan struct{}, tilesAtOnce), order: list.New(), byTile: map[tile]*list.Element{}}
}

// tile returns one tile, from memory when it is there. keep puts a new one there.
func (a *atlas) tile(ctx context.Context, t tile, keep bool) ([]byte, error) {
	if !t.valid() {
		return nil, stacksdk.Errorf(stacksdk.CodeInvalid, "there is no such map tile")
	}
	if body, ok := a.cached(t); ok {
		return body, nil
	}
	select {
	case a.gate <- struct{}{}:
		defer func() { <-a.gate }()
	case <-ctx.Done():
		return nil, stacksdk.Errorf(stacksdk.CodeTimeout, msgMapSlow)
	}
	pattern, err := a.address(ctx, versionLife)
	if err != nil {
		return nil, err
	}
	body, err := a.get(ctx, pattern, t)
	if err != nil && stacksdk.CodeOf(err) == stacksdk.CodeInternal {
		// The address may be of a map that was replaced since.
		if renewed, again := a.address(ctx, versionRetry); again == nil && renewed != pattern {
			body, err = a.get(ctx, renewed, t)
		}
	}
	if err != nil {
		return nil, err
	}
	if keep {
		a.keep(t, body)
	}
	return body, nil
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

func (a *atlas) cached(t tile) ([]byte, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	e, ok := a.byTile[t]
	if !ok {
		return nil, false
	}
	a.order.MoveToFront(e)
	return e.Value.(cachedTile).body, true
}

func (a *atlas) keep(t tile, body []byte) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if _, ok := a.byTile[t]; ok {
		return
	}
	a.byTile[t] = a.order.PushFront(cachedTile{t: t, body: body})
	a.bytes += len(body)
	for a.bytes > maxCachedBytes {
		last := a.order.Back()
		gone := a.order.Remove(last).(cachedTile)
		delete(a.byTile, gone.t)
		a.bytes -= len(gone.body)
	}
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
