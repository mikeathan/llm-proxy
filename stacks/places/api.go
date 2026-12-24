package places

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"llm-proxy-stacks/sdk"
)

// The routes the stack declares. A position always travels in a body, never in an address, so it is in no log.
const (
	RouteState  = "/admin/api/places"
	RouteTile   = "/admin/api/places/tiles/{z}/{x}/{y}"
	RouteResult = "/admin/api/places/results/{id}"
	RouteFind   = "/admin/api/places/find"
	RouteNames  = "/admin/api/places/names"
	RouteHere   = "/admin/api/places/here"
	RouteStart  = "/admin/api/places/start"
	RoutePins   = "/admin/api/places/pins"
	RoutePin    = "/admin/api/places/pins/{id}"
)

const jsonType = "application/json"

type chipView struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

type stateView struct {
	Enabled bool `json:"enabled"`
	// Here is the position the browser gave, while it is remembered.
	Here  *Point     `json:"here,omitempty"`
	Start *Pin       `json:"start,omitempty"`
	Pins  []Pin      `json:"pins"`
	Kinds []chipView `json:"kinds"`
	// MaxMeters is the largest circle a search takes.
	MaxMeters int `json:"max_meters"`
	MaxZoom   int `json:"max_zoom"`
}

// pointBody is a position with a name for it.
type pointBody struct {
	Name string `json:"name"`
	Point
}

func (b pointBody) pin(fallback string) (Pin, error) {
	if err := b.check(); err != nil {
		return Pin{}, stacksdk.Errorf(stacksdk.CodeInvalid, err.Error())
	}
	return Pin{Name: firstOf(oneLine(b.Name, maxPinName), fallback), Point: b.Point}, nil
}

type findBody struct {
	What   string  `json:"what"`
	Around string  `json:"around"`
	Meters float64 `json:"meters"`
	Point
}

type namesBody struct {
	Text string `json:"text"`
	Near *Point `json:"near"`
}

// Handle answers the declared routes.
func (s *Stack) Handle(ctx context.Context, req stacksdk.Request) (stacksdk.Response, error) {
	if !s.running() {
		return stacksdk.Response{}, s.ready(ctx)
	}
	if req.Method == http.MethodGet && req.Path == RouteState {
		return answer(s.state(ctx), nil)
	}
	if err := s.ready(ctx); err != nil {
		return stacksdk.Response{}, err
	}
	switch req.Method {
	case http.MethodGet:
		return s.handleRead(ctx, req)
	case http.MethodPost:
		return s.handlePost(ctx, req)
	case http.MethodPut, http.MethodDelete:
		return s.handleOwn(req)
	}
	return stacksdk.Response{}, noRoute(req)
}

func noRoute(req stacksdk.Request) error {
	return stacksdk.Errorf(stacksdk.CodeNotFound, "no route "+req.Method+" "+req.Path)
}

func (s *Stack) state(ctx context.Context) stateView {
	doc := s.store.read()
	v := stateView{Enabled: s.enabled(ctx), Start: doc.Start, Pins: append([]Pin{}, doc.Pins...), Kinds: []chipView{}, MaxMeters: maxMeters, MaxZoom: maxZoom}
	if at, ok := s.here.get(s.now()); ok {
		v.Here = &at
	}
	for _, k := range kinds {
		if k.chip {
			v.Kinds = append(v.Kinds, chipView{ID: k.id, Label: k.label})
		}
	}
	return v
}

func (s *Stack) handleRead(ctx context.Context, req stacksdk.Request) (stacksdk.Response, error) {
	if id, ok := req.Params["id"]; ok {
		found, ok := s.results.get(id)
		if !ok {
			return stacksdk.Response{}, stacksdk.Errorf(stacksdk.CodeNotFound, "this map is no longer kept; ask again to see it")
		}
		return answer(found, nil)
	}
	t, ok := tileOf(req.Params)
	if !ok {
		return stacksdk.Response{}, stacksdk.Errorf(stacksdk.CodeInvalid, "there is no such map tile")
	}
	body, err := s.atlas.tile(ctx, t, true)
	if err != nil {
		return stacksdk.Response{}, err
	}
	return stacksdk.Response{Status: http.StatusOK, ContentType: tileMediaType, Body: body}, nil
}

func tileOf(params map[string]string) (tile, bool) {
	z, zErr := strconv.Atoi(params["z"])
	x, xErr := strconv.Atoi(params["x"])
	y, yErr := strconv.Atoi(params["y"])
	t := tile{Z: z, X: x, Y: y}
	return t, zErr == nil && xErr == nil && yErr == nil && t.valid()
}

func (s *Stack) handlePost(ctx context.Context, req stacksdk.Request) (stacksdk.Response, error) {
	switch req.Path {
	case RouteFind:
		var b findBody
		if err := decode(req.Body, &b); err != nil {
			return stacksdk.Response{}, err
		}
		found, err := s.find(ctx, Search{What: b.What, Center: b.Point, Around: oneLine(b.Around, maxPinName), Meters: b.Meters})
		return answer(found, err)
	case RouteNames:
		var b namesBody
		if err := decode(req.Body, &b); err != nil {
			return stacksdk.Response{}, err
		}
		if b.Near != nil && b.Near.check() != nil {
			b.Near = nil
		}
		found, err := s.byName(ctx, b.Text, b.Near, 0, maxCandidates)
		return answer(map[string]any{"places": found}, err)
	case RouteHere:
		pin, err := pinFrom(req.Body, "")
		if err != nil {
			return stacksdk.Response{}, err
		}
		until := s.now().Add(hereLife)
		s.here.set(pin.Point, until)
		return answer(map[string]any{"here": pin.Point, "until": until.UTC().Format(time.RFC3339)}, nil)
	case RoutePins:
		pin, err := pinFrom(req.Body, "Saved place")
		if err != nil {
			return stacksdk.Response{}, err
		}
		saved, err := s.store.addPin(pin)
		return answer(saved, err)
	}
	return stacksdk.Response{}, noRoute(req)
}

// handleOwn changes or removes what the owner keeps.
func (s *Stack) handleOwn(req stacksdk.Request) (stacksdk.Response, error) {
	switch {
	case req.Method == http.MethodPut && req.Path == RouteStart:
		pin, err := pinFrom(req.Body, "Start point")
		if err != nil {
			return stacksdk.Response{}, err
		}
		return answer(pin, s.store.setStart(&pin))
	case req.Method == http.MethodDelete && req.Path == RouteStart:
		return done(s.store.setStart(nil))
	case req.Method == http.MethodDelete && req.Path == RouteHere:
		s.here.set(Point{}, time.Time{})
		return done(nil)
	case req.Method == http.MethodDelete && req.Params["id"] != "":
		id, err := strconv.ParseInt(req.Params["id"], 10, 64)
		if err != nil {
			return stacksdk.Response{}, stacksdk.Errorf(stacksdk.CodeInvalid, "that is not a saved place")
		}
		return done(s.store.removePin(id))
	}
	return stacksdk.Response{}, noRoute(req)
}

func pinFrom(body []byte, fallback string) (Pin, error) {
	var b pointBody
	if err := decode(body, &b); err != nil {
		return Pin{}, err
	}
	return b.pin(fallback)
}

func decode(body []byte, v any) error {
	if err := json.Unmarshal(body, v); err != nil {
		return stacksdk.Errorf(stacksdk.CodeInvalid, "the request could not be read")
	}
	return nil
}

func done(err error) (stacksdk.Response, error) {
	if err != nil {
		return stacksdk.Response{}, err
	}
	return stacksdk.Response{Status: http.StatusNoContent}, nil
}

func answer(v any, err error) (stacksdk.Response, error) {
	if err != nil {
		return stacksdk.Response{}, err
	}
	body, err := json.Marshal(v)
	if err != nil {
		return stacksdk.Response{}, stacksdk.Errorf(stacksdk.CodeInternal, "the answer could not be written")
	}
	return stacksdk.Response{Status: http.StatusOK, ContentType: jsonType, Body: body}, nil
}
