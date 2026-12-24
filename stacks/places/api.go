package places

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"llm-proxy-stacks/sdk"
)

// The routes the stack declares. A position always travels in a body, never in an address, so it is in no log.
const (
	RouteState  = "/admin/api/places"
	RouteTile   = "/admin/api/places/tiles/{layer}/{z}/{x}/{y}"
	RouteResult = "/admin/api/places/results/{id}"
	RouteFind   = "/admin/api/places/find"
	RouteNames  = "/admin/api/places/names"
	RouteHere   = "/admin/api/places/here"
	RouteStart  = "/admin/api/places/start"
	RoutePins   = "/admin/api/places/pins"
	RoutePin    = "/admin/api/places/pins/{id}"

	RouteQuick = "/admin/api/places/quick"

	RouteDetails = "/admin/api/places/details"
	// RouteDirections gives the way from one point to another.
	RouteDirections = "/admin/api/places/directions"
	// RoutePhoto gives a picture of a place under a name made for the answer that offered it.
	RoutePhoto = "/admin/api/places/photos/{photo}"

	RouteStorage   = "/admin/api/places/storage"
	RouteCache     = "/admin/api/places/storage/cache"
	RouteGuess     = "/admin/api/places/storage/guess"
	RouteAreas     = "/admin/api/places/areas"
	RouteArea      = "/admin/api/places/areas/{area}"
	RouteAreaAgain = "/admin/api/places/areas/{area}/again"
)

const jsonType = "application/json"

type chipView struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

type stateView struct {
	Enabled bool `json:"enabled"`
	// Here is the position the browser gave, while it is remembered.
	Here  *Point `json:"here,omitempty"`
	Start *Pin   `json:"start,omitempty"`
	Pins  []Pin  `json:"pins"`
	// Kinds are all the kinds a search knows, Quick the ones in the owner's row.
	Kinds []kindView `json:"kinds"`
	Quick []Quick    `json:"quick"`
	// Needs are what a search can ask of a place.
	Needs []chipView `json:"needs"`
	// MaxMeters is the largest circle a search takes.
	MaxMeters int `json:"max_meters"`
	MaxZoom   int `json:"max_zoom"`
}

// pointBody is a position with a name for it.
type pointBody struct {
	Name string `json:"name"`
	Point
	pinWords
	Place string `json:"place"`
}

// pinWords is what the owner writes about a saved place.
type pinWords struct {
	Note      string `json:"note"`
	Group     string `json:"group"`
	Favourite bool   `json:"favourite"`
}

func (b pointBody) pin(fallback string) (Pin, error) {
	if err := b.check(); err != nil {
		return Pin{}, stacksdk.Errorf(stacksdk.CodeInvalid, err.Error())
	}
	p := Pin{Name: firstOf(oneLine(b.Name, maxPinName), fallback), Point: b.Point}
	b.pinWords.on(&p)
	if osmIDForm.MatchString(b.Place) {
		p.Place = b.Place
	}
	return p, nil
}

func (w pinWords) on(p *Pin) {
	p.Note, p.Group, p.Favourite = strings.TrimSpace(stacksdk.CleanText(w.Note, maxPinNote)), oneLine(w.Group, maxPinGroup), w.Favourite
}

type findBody struct {
	What   string   `json:"what"`
	Around string   `json:"around"`
	Meters float64  `json:"meters"`
	Needs  []string `json:"needs"`
	Check  bool     `json:"check"`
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
	if strings.HasPrefix(req.Path, RouteStorage) || strings.HasPrefix(req.Path, RouteAreas) {
		return s.handleMap(ctx, req)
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
	v := stateView{Enabled: s.enabled(ctx), Start: doc.Start, Pins: append([]Pin{}, doc.Pins...), Kinds: kindViews(), Quick: doc.quick(), Needs: needViews(), MaxMeters: maxMeters, MaxZoom: maxZoom}
	if at, ok := s.here.get(s.now()); ok {
		v.Here = &at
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
	if id, ok := req.Params["photo"]; ok {
		return s.photo(ctx, id)
	}
	q, ok := squareOf(req.Params)
	if !ok {
		return stacksdk.Response{}, stacksdk.Errorf(stacksdk.CodeInvalid, "there is no such map tile")
	}
	body, err := s.atlas.tile(ctx, q)
	if err != nil {
		return stacksdk.Response{}, err
	}
	return stacksdk.Response{Status: http.StatusOK, ContentType: layerSpecs[q.Layer].mediaType, Body: body}, nil
}

func squareOf(params map[string]string) (square, bool) {
	z, zErr := strconv.Atoi(params["z"])
	x, xErr := strconv.Atoi(params["x"])
	y, yErr := strconv.Atoi(params["y"])
	q := square{Layer: mapLayer(params["layer"]), tile: tile{Z: z, X: x, Y: y}}
	return q, zErr == nil && xErr == nil && yErr == nil && q.valid()
}

func (s *Stack) handlePost(ctx context.Context, req stacksdk.Request) (stacksdk.Response, error) {
	switch req.Path {
	case RouteFind:
		var b findBody
		if err := decode(req.Body, &b); err != nil {
			return stacksdk.Response{}, err
		}
		found, err := s.find(ctx, Search{What: b.What, Center: b.Point, Around: oneLine(b.Around, maxPinName), Meters: b.Meters, Needs: b.Needs, Check: b.Check})
		return answer(found, err)
	case RouteNames:
		found, err := s.handleNames(ctx, req.Body)
		return answer(map[string]any{"places": found}, err)
	case RouteDetails:
		var b struct {
			ID string `json:"id"`
		}
		if err := decode(req.Body, &b); err != nil {
			return stacksdk.Response{}, err
		}
		found, err := s.details(ctx, b.ID)
		return answer(found, err)
	case RouteDirections:
		way, err := s.handleDirections(ctx, req.Body)
		return answer(way, err)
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

func (s *Stack) handleNames(ctx context.Context, body []byte) ([]Found, error) {
	var b namesBody
	if err := decode(body, &b); err != nil {
		return nil, err
	}
	if b.Near != nil && b.Near.check() != nil {
		b.Near = nil
	}
	return s.byName(ctx, b.Text, b.Near, 0, maxCandidates)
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
	case req.Method == http.MethodPut && req.Path == RouteQuick:
		var b struct {
			Quick []Quick `json:"quick"`
		}
		if err := decode(req.Body, &b); err != nil {
			return stacksdk.Response{}, err
		}
		row, err := s.store.setQuick(b.Quick)
		return answer(map[string]any{"quick": row}, err)
	case req.Method == http.MethodDelete && req.Path == RouteStart:
		return done(s.store.setStart(nil))
	case req.Method == http.MethodDelete && req.Path == RouteHere:
		s.here.set(Point{}, time.Time{})
		return done(nil)
	case req.Params["id"] != "":
		return s.handlePin(req)
	}
	return stacksdk.Response{}, noRoute(req)
}

// handlePin changes what is written about a saved place, or removes it.
func (s *Stack) handlePin(req stacksdk.Request) (stacksdk.Response, error) {
	id, err := strconv.ParseInt(req.Params["id"], 10, 64)
	if err != nil {
		return stacksdk.Response{}, stacksdk.Errorf(stacksdk.CodeInvalid, "that is not a saved place")
	}
	if req.Method == http.MethodDelete {
		return done(s.store.removePin(id))
	}
	var b struct {
		Name string `json:"name"`
		pinWords
	}
	if err := decode(req.Body, &b); err != nil {
		return stacksdk.Response{}, err
	}
	p := Pin{Name: oneLine(b.Name, maxPinName)}
	b.on(&p)
	return answer(s.store.changePin(id, p))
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
