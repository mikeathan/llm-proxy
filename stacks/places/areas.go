package places

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"sync"
	"time"

	"llm-proxy-stacks/sdk"
)

// areaState is where a saved area stands.
type areaState string

const (
	areaWaiting areaState = "waiting"
	areaLoading areaState = "loading"
	areaKept    areaState = "kept"
	// areaStopped is one that could not be finished; what came is kept, and the owner can go on with it.
	areaStopped areaState = "stopped"
)

// Area is a part of the map the owner keeps on this computer, for use without the internet.
type Area struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Point
	Meters int        `json:"meters"`
	Layers []mapLayer `json:"layers"`
	State  areaState  `json:"state"`
	// Note says in words why an area holds less than was asked, or why it stopped.
	Note  string     `json:"note,omitempty"`
	Tiles int        `json:"tiles"`
	Bytes int64      `json:"bytes"`
	Kept  *time.Time `json:"kept,omitempty"`
	// Done and Total count the tiles of a download that runs.
	Done  int `json:"done,omitempty"`
	Total int `json:"total,omitempty"`
	// asked is when the download was asked for: a tile fetched since then is not fetched again.
	asked time.Time
}

// The terms of OpenFreeMap for a download (2026-12-19): at most 3,000 tiles and 50 MB, at most 4 requests at a time, each started by the user. They are kept
// for the other layers too.
const (
	maxAreaTiles = 3000
	maxAreaBytes = 50 * megabyte
	areaWorkers  = 3
	minAreaSize  = 1000
	maxAreaSize  = 25_000
	maxAreas     = 50
	// maxHeldBytes is what all saved areas together may take.
	maxHeldBytes = 2048 * megabyte
	// areaPatience is how many tiles in a row may fail before a download stops.
	areaPatience = 8
	maxAreaName  = maxPinName
)

// areaTiles are the squares of one layer for an area, the wide view first and then from the middle outwards, so that a download that is cut short holds the
// middle.
func areaTiles(a Area, l mapLayer) []square {
	spec := layerSpecs[l]
	var out []square
	for z := spec.keepFrom; z <= spec.keepTo; z++ {
		list := tilesAround(a.Point, float64(a.Meters), z)
		x, y := a.position(z)
		away := func(t tile) float64 {
			dx, dy := float64(t.X)+0.5-x, float64(t.Y)+0.5-y
			return dx*dx + dy*dy
		}
		slices.SortStableFunc(list, func(p, q tile) int { return cmp.Compare(away(p), away(q)) })
		for _, t := range list {
			out = append(out, square{l, t})
		}
	}
	return out
}

// Guess is how large an area may become, said before anything is fetched.
type Guess struct {
	Tiles int   `json:"tiles"`
	Bytes int64 `json:"bytes"`
}

func (a Area) guess() (g Guess) {
	for _, l := range a.Layers {
		n := len(areaTiles(a, l))
		g.Tiles += n
		g.Bytes += min(int64(n)*layerSpecs[l].fullBytes, maxAreaBytes)
	}
	return g
}

// check refuses an area that is no area or that the map servers do not allow in one download.
func (a Area) check() error {
	if err := a.Point.check(); err != nil {
		return stacksdk.Errorf(stacksdk.CodeInvalid, err.Error())
	}
	if a.Meters < minAreaSize || a.Meters > maxAreaSize {
		return stacksdk.Errorf(stacksdk.CodeInvalid, fmt.Sprintf("an area reaches from %d to %d km around its middle", minAreaSize/1000, maxAreaSize/1000))
	}
	if len(a.Layers) == 0 {
		return stacksdk.Errorf(stacksdk.CodeInvalid, "choose at least one kind of map to keep")
	}
	for _, l := range a.Layers {
		if len(areaTiles(a, l)) > maxAreaTiles {
			return stacksdk.Errorf(stacksdk.CodeInvalid, "this area is too large to download at once; choose a smaller one")
		}
	}
	return nil
}

// keeper downloads the saved areas, one after the other, in one goroutine that ends with the context it was started with.
type keeper struct {
	atlas *atlas
	shelf *shelf
	wake  chan struct{}
	// turn is held while areas are fetched, so a reset can wait until nothing uses the file.
	turn sync.Mutex

	mu sync.Mutex
	// running is the area being fetched (0 for none), with its progress and the way to stop it.
	running     int64
	done, total int
	stop        context.CancelFunc
}

func newKeeper(a *atlas, s *shelf) *keeper {
	return &keeper{atlas: a, shelf: s, wake: make(chan struct{}, 1)}
}

func (k *keeper) nudge() {
	select {
	case k.wake <- struct{}{}:
	default:
	}
}

// run fetches what waits, and what a restart interrupted, until ctx ends.
func (k *keeper) run(ctx context.Context, allowed func(context.Context) bool) {
	for {
		if allowed(ctx) {
			k.fetchWaiting(ctx, allowed)
		}
		select {
		case <-ctx.Done():
			return
		case <-k.wake:
		}
	}
}

func (k *keeper) fetchWaiting(ctx context.Context, allowed func(context.Context) bool) {
	k.turn.Lock()
	defer k.turn.Unlock()
	for ctx.Err() == nil && allowed(ctx) {
		list, err := k.shelf.areas(ctx)
		if err != nil {
			return
		}
		slices.Reverse(list) // the oldest first
		at := slices.IndexFunc(list, func(a Area) bool { return a.State == areaWaiting || a.State == areaLoading })
		if at < 0 {
			return
		}
		if err := k.fetchOne(ctx, list[at], allowed); err != nil {
			return
		}
	}
}

// fetchOne downloads one area and writes down how it ended. Its error is one of the disk: going on would repeat it. It can be stopped from the moment it
// begins, so what was switched off or removed just before is seen here.
func (k *keeper) fetchOne(ctx context.Context, a Area, allowed func(context.Context) bool) error {
	own, cancel := context.WithCancel(ctx)
	defer cancel()
	var tiles []square
	for _, l := range a.Layers {
		tiles = append(tiles, areaTiles(a, l)...)
	}
	k.begin(a.ID, len(tiles), cancel)
	defer k.begin(0, 0, nil)
	if !allowed(ctx) {
		return nil
	}
	if err := k.shelf.setArea(ctx, a.ID, areaLoading, ""); err != nil {
		return ignoreRemoved(err)
	}
	note, err := k.fetchTiles(own, a, tiles)
	if own.Err() != nil {
		return nil // the service stops or the module was switched off, and the area goes on later; or it was removed
	}
	state := areaKept
	if err != nil {
		state, note = areaStopped, errorWords(err)
	}
	return ignoreRemoved(k.shelf.setArea(ctx, a.ID, state, note))
}

// ignoreRemoved takes away the error of an area the owner removed while it was fetched.
func ignoreRemoved(err error) error {
	if stacksdk.CodeOf(err) == stacksdk.CodeNotFound {
		return nil
	}
	return err
}

func (k *keeper) begin(id int64, total int, stop context.CancelFunc) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.running, k.done, k.total, k.stop = id, 0, total, stop
}

func (k *keeper) step() {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.done++
}

// halt stops the download that runs, when the module is switched off.
func (k *keeper) halt() {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.stop != nil {
		k.stop()
	}
}

// cancel stops the download of one area, when that is the one that runs. The area is removed first, so it is not taken up again.
func (k *keeper) cancel(id int64) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.running == id && k.stop != nil {
		k.stop()
	}
}

func (k *keeper) isRunning(id int64) bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.running == id
}

// progress adds the progress of the running download to the areas.
func (k *keeper) progress(list []Area) {
	k.mu.Lock()
	defer k.mu.Unlock()
	for i := range list {
		if list[i].ID == k.running {
			list[i].Done, list[i].Total = k.done, k.total
		}
	}
}

// haul is one download as its workers share it.
type haul struct {
	mu    sync.Mutex
	bytes map[mapLayer]int64
	full  map[mapLayer]bool
	// misses counts the failures since the last tile that came; failed is every tile that did not come.
	misses, failed int
	err            error
}

func (h *haul) skips(l mapLayer) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.full[l]
}

// took notes one tile, and says whether the download should go on.
func (h *haul) took(q square, size int, err error) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	switch {
	case err == nil:
		h.misses = 0
		h.bytes[q.Layer] += int64(size)
		h.full[q.Layer] = h.bytes[q.Layer] >= maxAreaBytes
	case stacksdk.CodeOf(err) == stacksdk.CodeNotFound: // nothing is there, as in the middle of a sea
	default:
		h.misses++
		h.failed++
		if h.misses >= areaPatience || !passes(err) {
			h.err = err
			return false
		}
	}
	return true
}

// passes says whether another try could do better: not when the internet is switched off or the disk is full.
func passes(err error) bool {
	code := stacksdk.CodeOf(err)
	return code == stacksdk.CodeInternal || code == stacksdk.CodeTimeout
}

// fetchTiles gets the tiles with a few workers. note says what is missing of a download that went through.
func (k *keeper) fetchTiles(ctx context.Context, a Area, tiles []square) (note string, err error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	h := &haul{bytes: map[mapLayer]int64{}, full: map[mapLayer]bool{}}
	next := make(chan square)
	var wg sync.WaitGroup
	for range areaWorkers {
		wg.Go(func() {
			for q := range next {
				if !h.skips(q.Layer) {
					size, err := k.fetchTile(ctx, a, q)
					if ctx.Err() == nil && !h.took(q, size, err) {
						cancel()
					}
				}
				k.step()
			}
		})
	}
	feed(ctx, tiles, next)
	wg.Wait()
	if h.err != nil {
		return "", h.err
	}
	return h.words(), nil
}

func feed(ctx context.Context, tiles []square, next chan<- square) {
	defer close(next)
	for _, q := range tiles {
		select {
		case next <- q:
		case <-ctx.Done():
			return
		}
	}
}

func (h *haul) words() string {
	for _, l := range []mapLayer{layerStreets, layerSatellite, layerTerrain} {
		if h.full[l] {
			return "One download may take 50 MB, and this area is very detailed, so only the part around its middle is kept in full. Save a second area beside it for the rest."
		}
	}
	if h.failed > 0 {
		return strconv.Itoa(h.failed) + " small parts did not come. Press Update to fetch them."
	}
	return ""
}

// fetchTile makes one tile part of the area. One that came since the download was asked for is not fetched again, so a download that was interrupted goes on.
func (k *keeper) fetchTile(ctx context.Context, a Area, q square) (int, error) {
	if old, ok := k.shelf.get(ctx, q); ok && !old.got.Before(a.asked) {
		return len(old.body), k.shelf.holdKept(ctx, q, a.ID)
	}
	body, err := k.atlas.renew(ctx, q, a.ID)
	return len(body), err
}

// errorWords is why a download stopped, for the owner.
func errorWords(err error) string {
	var coded *stacksdk.Error
	if errors.As(err, &coded) {
		return coded.Message
	}
	return "the map could not be written to the disk"
}
