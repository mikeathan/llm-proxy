// Package places is the Places stack: what is around the owner, on a map (ADR-0178). It reads the map and its points of interest from OpenFreeMap and finds
// a place by name with Photon; both are open data from OpenStreetMap and need no key. It has one module, off until the owner switches it on, because using it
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
	// ToolNearby is the one tool: what is around the owner or a named place.
	ToolNearby = "places_nearby"
)

// Settings is the stack's settings document.
type Settings struct {
	Enabled bool `json:"enabled"`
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
}

// New returns the stack.
func New() *Stack { return newWithClock(time.Now) }

func newWithClock(now func() time.Time) *Stack { return &Stack{now: now} }

// About is what the module does, for the stack's page; it says what leaves this computer. The core's registry shows the same words, and a test holds them equal.
var About = stacksdk.About{
	Watches:  "Nothing by itself. It answers when you open the map or ask the assistant what is around you.",
	Never:    "It never follows you: a position from your browser is forgotten after 30 minutes and never shown to a model, though the map and search servers see which area you look at.",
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
			{Method: http.MethodPost, Path: RoutePins},
			{Method: http.MethodDelete, Path: RoutePin},
		},
		Settings:      stacksdk.SettingsSchema{Key: SettingsKey, Version: 1},
		Storage:       []string{StorageFile},
		StorageTitles: map[string]string{StorageFile: "Start point and saved places"},
		Requires:      []string{stacksdk.PortConfig, stacksdk.PortLog, stacksdk.PortDataDir, stacksdk.PortFetch},
	}
}

// Start reads the saved places. The stack has no background work: it acts only when it is asked.
func (s *Stack) Start(_ context.Context, h stacksdk.Host) error {
	st, err := openStore(h.DataDir)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.h, s.store = h, st
	s.atlas = newAtlas(h.Fetch, s.now)
	s.pois = newRecent[tile, []poi](s.now, poiLife, maxPOITiles)
	s.results = results{newRecent[string, Result](s.now, resultLife, maxResults)}
	s.started = true
	return nil
}

// Stop has nothing running to end.
func (s *Stack) Stop(context.Context) error { return nil }

// ConfigChanged forgets where the owner is once the module is switched off.
func (s *Stack) ConfigChanged(ctx context.Context) error {
	if s.running() && !s.enabled(ctx) {
		s.forget()
	}
	return nil
}

// forget drops everything kept in memory about where the owner is or looked.
func (s *Stack) forget() {
	s.here.set(Point{}, time.Time{})
	s.results.clear()
}

// EraseAll removes the start point and the saved places, for a factory reset.
func (s *Stack) EraseAll() error {
	if !s.running() {
		return nil
	}
	s.forget()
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

// enabled reads the switch. Settings that cannot be read count as off.
func (s *Stack) enabled(ctx context.Context) bool {
	raw, err := s.h.Config.Load(ctx)
	if err != nil {
		return false
	}
	var set Settings
	return json.Unmarshal(raw, &set) == nil && set.Enabled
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
