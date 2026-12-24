package places

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strconv"

	"llm-proxy-stacks/sdk"
)

// storageView is what the map takes on this computer.
type storageView struct {
	// CacheBytes is the map looked at lately, up to LimitMB; AreaBytes is what the saved areas hold.
	CacheBytes int64  `json:"cache_bytes"`
	LimitMB    int    `json:"limit_mb"`
	AreaBytes  int64  `json:"area_bytes"`
	AreaLimit  int64  `json:"area_limit"`
	Areas      []Area `json:"areas"`
}

type areaBody struct {
	Name string `json:"name"`
	Point
	Meters int        `json:"meters"`
	Layers []mapLayer `json:"layers"`
}

func (b areaBody) area() (Area, error) {
	a := Area{Name: firstOf(oneLine(b.Name, maxAreaName), "Saved area"), Point: b.Point, Meters: b.Meters, State: areaWaiting}
	for _, l := range b.Layers {
		if !l.valid() {
			return a, stacksdk.Errorf(stacksdk.CodeInvalid, "there is no such kind of map")
		}
		if !slices.Contains(a.Layers, l) {
			a.Layers = append(a.Layers, l)
		}
	}
	return a, a.check()
}

const msgNoShelf = "the map cannot be kept on this computer"

// handleMap answers what is about the map kept on this computer.
func (s *Stack) handleMap(ctx context.Context, req stacksdk.Request) (stacksdk.Response, error) {
	if s.shelf == nil {
		return stacksdk.Response{}, stacksdk.Errorf(stacksdk.CodeUnavailable, msgNoShelf)
	}
	switch {
	case req.Params["area"] != "":
		return s.handleArea(ctx, req)
	case req.Path == RouteStorage && req.Method == http.MethodGet:
		return answer(s.storage(ctx))
	case req.Path == RouteStorage:
		return s.setLimit(ctx, req.Body)
	case req.Path == RouteCache:
		s.atlas.forget()
		s.known.clear()
		return done(s.shelf.clearLoose(ctx))
	case req.Path == RouteGuess, req.Path == RouteAreas:
		var b areaBody
		if err := decode(req.Body, &b); err != nil {
			return stacksdk.Response{}, err
		}
		a, err := b.area()
		if err != nil {
			return stacksdk.Response{}, err
		}
		if req.Path == RouteGuess {
			return answer(a.guess(), nil)
		}
		return answer(s.saveArea(ctx, a))
	}
	return stacksdk.Response{}, noRoute(req)
}

func (s *Stack) storage(ctx context.Context) (v storageView, err error) {
	u, err := s.shelf.use(ctx)
	if err != nil {
		return v, err
	}
	list, err := s.shelf.areas(ctx)
	if err != nil {
		return v, err
	}
	s.keeper.progress(list)
	return storageView{CacheBytes: u.Loose, LimitMB: int(s.cacheLimit(ctx) / megabyte), AreaBytes: u.Held, AreaLimit: maxHeldBytes, Areas: list}, nil
}

func (s *Stack) setLimit(ctx context.Context, body []byte) (stacksdk.Response, error) {
	var b struct {
		LimitMB int `json:"limit_mb"`
	}
	if err := decode(body, &b); err != nil {
		return stacksdk.Response{}, err
	}
	if b.LimitMB < minCacheMB || b.LimitMB > maxCacheMB {
		return stacksdk.Response{}, stacksdk.Errorf(stacksdk.CodeInvalid, fmt.Sprintf("the limit is from %d to %d MB", minCacheMB, maxCacheMB))
	}
	doc, err := json.Marshal(map[string]int{"cache_mb": b.LimitMB})
	if err != nil {
		return stacksdk.Response{}, fmt.Errorf("failed to write the limit: %w", err)
	}
	if err := s.h.Config.Save(ctx, doc); err != nil {
		return stacksdk.Response{}, err
	}
	return done(s.shelf.fit(ctx))
}

// saveArea notes an area and starts its download.
func (s *Stack) saveArea(ctx context.Context, a Area) (Area, error) {
	if err := s.roomFor(ctx, a); err != nil {
		return a, err
	}
	id, err := s.shelf.addArea(ctx, a)
	if err != nil {
		return a, err
	}
	a.ID = id
	s.keeper.nudge()
	return a, nil
}

func (s *Stack) roomFor(ctx context.Context, a Area) error {
	list, err := s.shelf.areas(ctx)
	if err != nil {
		return err
	}
	if len(list) >= maxAreas {
		return stacksdk.Errorf(stacksdk.CodeInvalid, fmt.Sprintf("there are already %d saved areas; remove one first", maxAreas))
	}
	u, err := s.shelf.use(ctx)
	if err != nil {
		return err
	}
	if u.Held+a.guess().Bytes > maxHeldBytes {
		return stacksdk.Errorf(stacksdk.CodeInvalid, "the saved areas would take more than 2 GB; remove one first")
	}
	return nil
}

// handleArea removes a saved area or downloads it again.
func (s *Stack) handleArea(ctx context.Context, req stacksdk.Request) (stacksdk.Response, error) {
	id, err := strconv.ParseInt(req.Params["area"], 10, 64)
	if err != nil {
		return stacksdk.Response{}, stacksdk.Errorf(stacksdk.CodeInvalid, "that is not a saved area")
	}
	if req.Method == http.MethodDelete {
		err := s.shelf.removeArea(ctx, id)
		s.keeper.cancel(id)
		return done(err)
	}
	if s.keeper.isRunning(id) {
		return done(nil)
	}
	if err := s.shelf.setArea(ctx, id, areaWaiting, ""); err != nil {
		return stacksdk.Response{}, err
	}
	s.keeper.nudge()
	return done(nil)
}

// eraseMap removes every tile, area and reading, and closes the file.
func (s *Stack) eraseMap() error {
	ctx, cancel := context.WithTimeout(context.Background(), detailsTimeout)
	defer cancel()
	list, err := s.shelf.areas(ctx)
	if err != nil {
		return err
	}
	for _, a := range list {
		if err := s.shelf.removeArea(ctx, a.ID); err != nil {
			return err
		}
		s.keeper.cancel(a.ID)
	}
	s.keeper.turn.Lock() // a download that ends would open the file again
	defer s.keeper.turn.Unlock()
	if err := s.shelf.clearLoose(ctx); err != nil {
		return err
	}
	return s.shelf.close()
}

// StorageUse reports the kept map for the data page. A file that was never made is not reported, and is not made by asking.
func (s *Stack) StorageUse(ctx context.Context) ([]stacksdk.StorageUse, error) {
	if !s.running() || s.shelf == nil || !s.shelf.exists() {
		return nil, nil
	}
	u, err := s.shelf.use(ctx)
	if err != nil {
		return nil, err
	}
	return []stacksdk.StorageUse{{File: MapFile, Bytes: u.Loose + u.Held, CapBytes: s.cacheLimit(ctx) + maxHeldBytes, Rows: u.Tiles}}, nil
}
