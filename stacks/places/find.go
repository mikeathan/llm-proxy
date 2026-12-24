package places

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"slices"
	"strconv"
	"sync"
	"time"

	"llm-proxy-stacks/sdk"
)

// The bounds of one look around.
const (
	defaultMeters = 1500
	minMeters     = 200
	// maxMeters is as far as the detailed squares of the map can be read in a few seconds.
	maxMeters = 5000
	// maxTilesPerFind keeps a look around small near the poles, where the squares are.
	maxTilesPerFind = 100
	maxShown        = 60
	findTimeout     = 25 * time.Second
	// maxPOITiles is how many squares keep their points of interest in memory.
	maxPOITiles = 300
	// nameWeight is how much each doubling of the languages counts against distance; a place at the edge of the circle loses edgeCost.
	nameWeight = 1.0
	edgeCost   = 2.5
)

// Place is one thing found.
type Place struct {
	// ID is the place in OpenStreetMap: n, w or r and its number.
	ID   string `json:"id,omitempty"`
	Name string `json:"name"`
	// English is the English name where it differs.
	English string `json:"english,omitempty"`
	Type    string `json:"type"`
	Point
	Meters    int    `json:"meters"`
	Direction string `json:"direction"`
}

// Result is one look around, kept for a while so the chat and the map can show it.
type Result struct {
	ID     string  `json:"id"`
	What   string  `json:"what"`
	Kind   string  `json:"kind,omitempty"`
	Center Point   `json:"center"`
	Around string  `json:"around"`
	Meters int     `json:"meters"`
	Places []Place `json:"places"`
	// Total is how many there are; Places holds the first maxShown.
	Total int      `json:"total"`
	Notes []string `json:"notes,omitempty"`
}

// Search is what to look for and where.
type Search struct {
	What   string
	Center Point
	Around string
	Meters float64
}

// find looks around a point. Words that are a kind of place are read from the map itself; anything else is looked for by name.
func (s *Stack) find(ctx context.Context, q Search) (Result, error) {
	if err := q.Center.check(); err != nil {
		return Result{}, stacksdk.Errorf(stacksdk.CodeInvalid, err.Error())
	}
	ctx, cancel := context.WithTimeout(ctx, findTimeout)
	defer cancel()
	meters := boundedMeters(q.Meters)
	r := Result{Center: q.Center, Around: q.Around, Meters: int(meters), Places: []Place{}}
	k, words, exact := kindFor(oneLine(q.What, maxNameQuery))
	if !exact {
		named, err := s.named(ctx, words, k, q.Center, meters)
		if err != nil {
			return Result{}, err
		}
		if len(named) > 0 || k.id == "" {
			r.What, r.Places, r.Total = words, named, len(named)
			r.Notes = append(r.Notes, fmt.Sprintf("Looked for by name (%q): the map knows what kind of place each is, but not its cuisine or what it sells, so one with another name may be missing.", words))
			return s.results.keep(r), nil
		}
		r.Notes = append(r.Notes, fmt.Sprintf("Nothing of that kind has %q in its name here, and the map does not know cuisines or what is sold, so this is every place of that kind.", words))
	}
	r.What, r.Kind = k.label, k.id
	found, meters, notes, err := s.ofKind(ctx, k, q.Center, meters)
	if err != nil {
		return Result{}, err
	}
	r.Meters, r.Total, r.Notes = int(meters), len(found), append(r.Notes, notes...)
	r.Places = append(r.Places, found[:min(len(found), maxShown)]...)
	return s.results.keep(r), nil
}

func boundedMeters(m float64) float64 {
	if !(m > 0) { // zero, negative or not a number
		return defaultMeters
	}
	return min(max(m, minMeters), maxMeters)
}

// named are the places whose name fits, nearest first; of the kind that was asked for when the words named one.
func (s *Stack) named(ctx context.Context, words string, k kind, center Point, meters float64) ([]Place, error) {
	found, err := s.byName(ctx, words, &center, meters, maxShown/2)
	if err != nil {
		return nil, err
	}
	out := []Place{}
	for _, f := range found {
		if d := center.metersTo(f.Point); d <= meters && (k.id == "" || k.covers(f)) {
			out = append(out, Place{ID: f.id, Name: f.Name, Type: f.typeName, Point: f.Point, Meters: int(d), Direction: center.directionTo(f.Point)})
		}
	}
	slices.SortStableFunc(out, func(a, b Place) int { return cmp.Compare(a.Meters, b.Meters) })
	return out, nil
}

// ofKind reads the squares of the map around center and gives what k covers, best first. meters comes back smaller where the circle held too many squares.
func (s *Stack) ofKind(ctx context.Context, k kind, center Point, meters float64) (found []Place, within float64, notes []string, err error) {
	tiles := tilesAround(center, meters, maxZoom)
	for len(tiles) > maxTilesPerFind {
		meters *= 0.8
		tiles = tilesAround(center, meters, maxZoom)
		notes = []string{"The map is very detailed here, so a smaller area was searched."}
	}
	pois, missing, err := s.poisOf(ctx, tiles)
	if err != nil {
		return nil, 0, nil, err
	}
	if missing > 0 {
		notes = append(notes, fmt.Sprintf("%d of %d parts of the map could not be read, so some places may be missing. Search again in a moment.", missing, len(tiles)))
	}
	type ranked struct {
		Place
		score float64
	}
	var list []ranked
	for _, p := range pois {
		d := center.metersTo(p.At)
		if d > meters || !k.has(p) {
			continue
		}
		pl := Place{ID: osmID(p.ID), Name: p.Name, Type: p.typeName(), Point: p.At, Meters: int(d), Direction: center.directionTo(p.At)}
		if p.English != p.Name {
			pl.English = p.English
		}
		if pl.Name == "" {
			pl.Name = p.typeName()
		}
		r := ranked{Place: pl, score: -d}
		if k.famous {
			r.score = nameWeight*math.Log2(1+float64(p.Languages)) - edgeCost*d/meters
		}
		list = append(list, r)
	}
	slices.SortStableFunc(list, func(a, b ranked) int {
		return cmp.Or(cmp.Compare(b.score, a.score), cmp.Compare(a.Name, b.Name))
	})
	for _, r := range list {
		if !repeats(found, r.Place) {
			found = append(found, r.Place)
		}
	}
	return found, meters, notes, nil
}

// repeatMeters is how close two entries of one name and type are when they are one place mapped twice (its building and its door).
const repeatMeters = 80

func repeats(list []Place, p Place) bool {
	return slices.ContainsFunc(list, func(q Place) bool {
		return (p.ID != "" && p.ID == q.ID) || (p.Name == q.Name && p.Type == q.Type && p.Name != p.Type && p.metersTo(q.Point) < repeatMeters)
	})
}

// osmID turns the map's number for a place into OpenStreetMap's: the last digit says what it is.
func osmID(id uint64) string {
	letter, ok := map[uint64]string{1: "n", 2: "w", 3: "r"}[id%10]
	if !ok || id < 10 {
		return ""
	}
	return letter + strconv.FormatUint(id/10, 10)
}

// poisOf reads the points of interest of every square. missing counts those that could not be read; when none could, the reason is the error.
func (s *Stack) poisOf(ctx context.Context, tiles []tile) (all []poi, missing int, err error) {
	got := make([][]poi, len(tiles))
	errs := make([]error, len(tiles))
	var wg sync.WaitGroup
	for i, t := range tiles {
		wg.Go(func() { got[i], errs[i] = s.poisIn(ctx, t) }) // the atlas lets tilesAtOnce through at a time
	}
	wg.Wait()
	for i := range tiles {
		if errs[i] != nil {
			missing++
			err = errs[i]
		}
		all = append(all, got[i]...)
	}
	if missing < len(tiles) {
		err = nil
	}
	return all, missing, err
}

func (s *Stack) poisIn(ctx context.Context, t tile) ([]poi, error) {
	if known, ok := s.pois.get(t); ok {
		return known, nil
	}
	body, err := s.atlas.tile(ctx, t, false)
	if err != nil {
		return nil, err
	}
	list, err := readPOIs(body, t, wanted)
	if err != nil {
		return nil, stacksdk.Errorf(stacksdk.CodeInternal, "a part of the map could not be read")
	}
	s.pois.put(t, list)
	return list, nil
}
