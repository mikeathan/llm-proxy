// Package places is the Places stack: what is around the owner, on a map (ADR-0178, ADR-0180). It reads the map and its points of interest from OpenFreeMap,
// hills and pictures from above from Mapterhorn, finds a place by name with Photon, reads what is known of one from Nominatim and Wikipedia, and asks FOSSGIS's OSRM for a route; all of it is
// open data and needs no key. It has one module, off until the owner switches it on, because using it
// tells those servers which part of the world is looked at.
package places

import (
	"context"
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"llm-proxy-stacks/sdk"
)

const (
	// ID is the stack, ModuleID its one module and SettingsKey its section of the settings.
	ID          = "places"
	ModuleID    = "places_map"
	SettingsKey = "places"
	// ToolNearby finds what is around the owner or a named place; ToolDetails says what is known of one place.
	ToolNearby  = "places_nearby"
	ToolDetails = "place_details"
)

// Settings is the stack's settings document.
type Settings struct {
	Enabled bool `json:"enabled"`
	// CacheMB is what the map looked at lately may take on the disk; zero is defaultCacheMB. Saved areas do not count.
	CacheMB int `json:"cache_mb,omitempty"`
	// LookupURL is another Nominatim server for what is known about places; "" is the public one.
	LookupURL string `json:"lookup_url,omitempty"`
}

// Stack is the Places stack.
type Stack struct {
	now func() time.Time

	mu      sync.Mutex
	started bool
	h       stacksdk.Host
	store   *store
	atlas   *atlas
	pois    *recent[tile, []poi]
	results results
	here    hereNow
	// shelf is the map on disk (nil where the data folder cannot name a file), and keeper downloads the saved areas onto it.
	shelf  *shelf
	keeper *keeper
	// known are the entries of places read lately, photos the pictures offered, told the places the model was last given.
	known  *recent[string, record]
	photos *recent[string, string]
	told   toldPlaces
	spacer spacer
	// wayfinding spaces the requests for a route, to a server of its own.
	wayfinding spacer
	stop       context.CancelFunc
	work       sync.WaitGroup
}

// New returns the stack.
func New() *Stack { return newWithClock(time.Now) }

func newWithClock(now func() time.Time) *Stack {
	return &Stack{now: now, spacer: spacer{every: lookupEvery, down: msgLookupDown}, wayfinding: spacer{every: routeEvery, down: msgRouteDown}}
}

// About is what the module does, for the stack's page; it says what leaves this computer. The core's registry shows the same words, and a test holds them equal.
var About = stacksdk.About{
	Watches:  "Nothing by itself. It answers when you open the map or ask the assistant about places, and downloads only the areas you save.",
	Never:    "It never follows you: a position from your browser is forgotten after 30 minutes and never shown to a model, though the map, place and route services see which area, places and routes you look at.",
	ShowsUp:  "On the Around me tab of the dashboard, and as a map under an answer in the chat.",
	Settings: true,
}

// Manifest declares the stack as data.
func (s *Stack) Manifest() stacksdk.Manifest {
	return stacksdk.Manifest{
		ID: ID, Title: "Places", Purpose: "Find what is around you, on a map.",
		Layers: []stacksdk.Layer{{ID: "map", Title: "Map", Purpose: "The map and what is on it"}},
		Modules: []stacksdk.ModuleSpec{
			{ID: ModuleID, Title: "Around me", Purpose: "Show a map and find what is near you.", Layer: "map", Sends: stacksdk.SendsInternet, About: About},
		},
		Tools: []stacksdk.ToolSpec{
			{Name: ToolNearby, Category: "places", Description: "Find places around the owner or around a named place.", Schema: json.RawMessage(nearbySchema)},
			{Name: ToolDetails, Category: "places", Description: "Say what is known about one place.", Schema: json.RawMessage(detailsSchema)},
		},
		Routes: []stacksdk.RouteSpec{
			{Method: http.MethodGet, Path: RouteState},
			{Method: http.MethodGet, Path: RouteTile},
			{Method: http.MethodGet, Path: RouteResult},
			{Method: http.MethodPost, Path: RouteFind},
			{Method: http.MethodPost, Path: RouteNames},
			{Method: http.MethodPost, Path: RouteHere},
			{Method: http.MethodDelete, Path: RouteHere},
			{Method: http.MethodPut, Path: RouteStart},
			{Method: http.MethodDelete, Path: RouteStart},
			{Method: http.MethodPut, Path: RouteQuick},
			{Method: http.MethodPost, Path: RoutePins},
			{Method: http.MethodPut, Path: RoutePin},
			{Method: http.MethodDelete, Path: RoutePin},
			{Method: http.MethodPost, Path: RouteDetails},
			{Method: http.MethodPost, Path: RouteDirections},
			{Method: http.MethodGet, Path: RoutePhoto},
			{Method: http.MethodGet, Path: RouteStorage},
			{Method: http.MethodPut, Path: RouteStorage},
			{Method: http.MethodDelete, Path: RouteCache},
			{Method: http.MethodPost, Path: RouteGuess},
			{Method: http.MethodPost, Path: RouteAreas},
			{Method: http.MethodPost, Path: RouteAreaAgain},
			{Method: http.MethodDelete, Path: RouteArea},
		},
		Settings:      stacksdk.SettingsSchema{Key: SettingsKey, Version: 1},
		Storage:       []string{StorageFile, MapFile},
		StorageTitles: map[string]string{StorageFile: "Start point and saved places", MapFile: "Map kept on this computer"},
		Requires:      []string{stacksdk.PortConfig, stacksdk.PortLog, stacksdk.PortDataDir, stacksdk.PortFetch},
	}
}

// Start reads the saved places and starts the one loop that downloads saved areas. It ends with ctx or Stop.
func (s *Stack) Start(ctx context.Context, h stacksdk.Host) error {
	st, err := openStore(h.DataDir)
	if err != nil {
		return err
	}
	kept, err := newShelf(h.DataDir, s.now, s.cacheLimit)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.h, s.store, s.shelf = h, st, kept
	s.atlas = newAtlas(h.Fetch, s.now, kept)
	s.pois = newRecent[tile, []poi](s.now, poiLife, maxPOITiles)
	s.results = results{newRecent[string, Result](s.now, resultLife, maxResults)}
	s.known = newRecent[string, record](s.now, day, maxKnown)
	s.photos = newRecent[string, string](s.now, day, maxPhotos)
	s.started = true
	if kept != nil {
		var own context.Context
		own, s.stop = context.WithCancel(ctx)
		s.keeper = newKeeper(s.atlas, kept)
		s.work.Go(func() { s.keeper.run(own, s.enabled) })
	}
	return nil
}

// Stop ends the download that runs, which goes on at the next start, and closes the map.
func (s *Stack) Stop(context.Context) error {
	s.mu.Lock()
	stop, kept := s.stop, s.shelf
	s.stop = nil
	s.mu.Unlock()
	if stop == nil {
		return nil
	}
	stop()
	s.work.Wait()
	return kept.close()
}

// ConfigChanged forgets where the owner is and stops a download once the module is switched off.
func (s *Stack) ConfigChanged(ctx context.Context) error {
	if !s.running() {
		return nil
	}
	if !s.enabled(ctx) {
		s.forget()
		if s.keeper != nil {
			s.keeper.halt()
		}
	} else if s.keeper != nil {
		s.keeper.nudge() // an area may wait since the module was switched off
	}
	return nil
}

// forget drops everything kept in memory about where the owner is or looked.
func (s *Stack) forget() {
	s.here.set(Point{}, time.Time{})
	s.results.clear()
	s.known.clear()
	s.photos.clear()
	s.told.set(nil)
}

// EraseAll removes the start point, the saved places and the map on disk, for a factory reset. The map's file is closed, so the core can delete it; the next
// use makes a new one.
func (s *Stack) EraseAll() error {
	if !s.running() {
		return nil
	}
	s.forget()
	s.atlas.forget()
	if s.shelf != nil {
		if err := s.eraseMap(); err != nil {
			return err
		}
	}
	return s.store.change(func(d *document) error { *d = document{Version: fileVersion, NextID: 1}; return nil })
}

func (s *Stack) running() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.started
}

// Status says whether the module is on.
func (s *Stack) Status(ctx context.Context) ([]stacksdk.ModuleStatus, error) {
	return []stacksdk.ModuleStatus{{ID: ModuleID, Enabled: s.running() && s.enabled(ctx)}}, nil
}

// Findings: the stack audits nothing.
func (s *Stack) Findings(context.Context) ([]stacksdk.StackFinding, error) { return nil, nil }

// settings reads the settings document. One that cannot be read counts as empty, which is off.
func (s *Stack) settings(ctx context.Context) (set Settings) {
	raw, err := s.h.Config.Load(ctx)
	if err != nil || json.Unmarshal(raw, &set) != nil {
		return Settings{}
	}
	return set
}

func (s *Stack) enabled(ctx context.Context) bool { return s.settings(ctx).Enabled }

// cacheLimit is what the map looked at lately may take on the disk, in bytes.
func (s *Stack) cacheLimit(ctx context.Context) int64 {
	mb := s.settings(ctx).CacheMB
	if mb == 0 {
		mb = defaultCacheMB
	}
	return int64(min(max(mb, minCacheMB), maxCacheMB)) * megabyte
}

const msgOff = "Around me is switched off: switch it on under Stacks, Places"

// ready refuses whatever would use the map or a position while the module is off or not started.
func (s *Stack) ready(ctx context.Context) error {
	if !s.running() {
		return stacksdk.Errorf(stacksdk.CodeUnavailable, "the Places stack is not running")
	}
	if !s.enabled(ctx) {
		return stacksdk.Errorf(stacksdk.CodeUnavailable, msgOff)
	}
	return nil
}
