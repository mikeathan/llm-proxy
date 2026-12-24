package places

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"net/url"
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
	// Now, Cuisine and Offers are filled in when the places were checked: open or closed, what is served, and the needs it says it meets.
	Now     *OpenNow `json:"now,omitempty"`
	Cuisine string   `json:"cuisine,omitempty"`
	Offers  []string `json:"offers,omitempty"`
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
	// Needs are what the places were asked to have, as the owner reads it; Checked says that their entries were read.
	Needs   []string `json:"needs,omitempty"`
	Checked bool     `json:"checked,omitempty"`
}

// Search is what to look for and where.
type Search struct {
	What   string
	Center Point
	Around string
	Meters float64
	// Needs are things a place must have (needs.go). Check reads the places' entries without leaving any out.
	Needs []string
	Check bool
}

// find looks around a point. Words that are a kind of place are read from the map itself; anything else is looked for by name and by what is served.
func (s *Stack) find(ctx context.Context, q Search) (Result, error) {
	if err := q.Center.check(); err != nil {
		return Result{}, stacksdk.Errorf(stacksdk.CodeInvalid, err.Error())
	}
	ctx, cancel := context.WithTimeout(ctx, findTimeout)
	defer cancel()
	r := Result{Center: q.Center, Around: q.Around, Meters: int(boundedMeters(q.Meters)), Places: []Place{}}
	k, words, exact := kindFor(oneLine(q.What, maxNameQuery))
	var err error
	if exact {
		err = s.findKind(ctx, &r, k, q)
	} else {
		err = s.findWords(ctx, &r, k, words, q)
	}
	if err != nil {
		return Result{}, err
	}
	r.Total = len(r.Places)
	r.Places = r.Places[:min(len(r.Places), maxShown)]
	return s.results.keep(r), nil
}

// findKind fills in every place of a kind, and leaves out those that do not have what is needed.
func (s *Stack) findKind(ctx context.Context, r *Result, k kind, q Search) error {
	var found []Place
	var notes []string
	var err error
	meters := float64(r.Meters)
	if len(k.match) > 0 {
		if found, meters, notes, err = s.ofKind(ctx, k, q.Center, meters); err != nil {
			return err
		}
	}
	if len(k.tags) > 0 {
		tagged, more, err := s.tagged(ctx, k, q.Center, meters)
		if err != nil {
			return err
		}
		found, notes = joinPlaces(found, tagged), append(notes, more...)
	}
	r.What, r.Kind, r.Meters, r.Places, r.Notes = k.label, k.id, int(meters), append(r.Places, found...), append(r.Notes, notes...)
	return s.narrow(ctx, r, q.Needs, q.Check)
}

// findWords looks for a name; when the words also hold a kind ("thai restaurant"), places of that kind that serve it count too.
func (s *Stack) findWords(ctx context.Context, r *Result, k kind, words string, q Search) error {
	named, err := s.named(ctx, words, k, q.Center, float64(r.Meters))
	if err != nil {
		return err
	}
	r.What, r.Places = words, named
	if k.id == "" {
		r.Notes = append(r.Notes, fmt.Sprintf("Looked for by name (%q), so a place that is called something else may be missing.", words))
		return s.narrow(ctx, r, q.Needs, q.Check)
	}
	of := Result{Center: r.Center, Meters: r.Meters}
	if err := s.findKind(ctx, &of, k, Search{Center: q.Center, Needs: append([]string{words}, q.Needs...)}); err != nil {
		return err
	}
	if len(q.Needs) > 0 || q.Check {
		if err := s.narrow(ctx, r, q.Needs, true); err != nil {
			return err
		}
	}
	r.Places = joinPlaces(r.Places, of.Places)
	r.Notes, r.Checked = append(r.Notes, of.Notes...), r.Checked || of.Checked
	if len(r.Places) > 0 {
		return nil
	}
	every := Search{Center: q.Center, Needs: q.Needs, Check: q.Check}
	r.Needs = nil // the look below names them again
	r.Notes = []string{fmt.Sprintf("No place of that kind says it has %q, so this is every place of that kind.", words)}
	return s.findKind(ctx, r, k, every)
}

// joinPlaces puts two lists together, nearest first, each place once.
func joinPlaces(a, b []Place) []Place {
	out := slices.Clone(a)
	for _, p := range b {
		if !repeats(out, p) {
			out = append(out, p)
		}
	}
	slices.SortStableFunc(out, func(p, q Place) int { return cmp.Compare(p.Meters, q.Meters) })
	return out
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
			out = append(out, f.from(center))
		}
	}
	slices.SortStableFunc(out, func(a, b Place) int { return cmp.Compare(a.Meters, b.Meters) })
	return out, nil
}

// tagged asks the name search for a kind the map's tiles leave out, in one request.
func (s *Stack) tagged(ctx context.Context, k kind, center Point, meters float64) (out []Place, notes []string, err error) {
	c := center.coarse()
	q := url.Values{"lat": {degrees(c.Lat)}, "lon": {degrees(c.Lon)}, "radius": {strconv.FormatFloat((meters+coarseSlack)/1000, 'f', 1, 64)}, "limit": {strconv.Itoa(maxTagged)}, "lang": {"en"}, "osm_tag": k.tags}
	found, err := s.askNames(ctx, tagHost+"?"+q.Encode(), maxTagged)
	if err != nil {
		return nil, nil, err
	}
	for _, f := range found {
		if p := f.from(center); float64(p.Meters) <= meters {
			out = append(out, p)
		}
	}
	if len(found) == maxTagged {
		notes = []string{fmt.Sprintf("Only the nearest %d are shown.", maxTagged)}
	}
	return out, notes, nil
}

// from is a found place as seen from a point.
func (f Found) from(center Point) Place {
	return Place{ID: f.ID, Name: f.Name, Type: f.Type, Point: f.Point, Meters: int(center.metersTo(f.Point)), Direction: center.directionTo(f.Point)}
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
			r.score = nameWeight*fame(p) - edgeCost*d/meters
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

// fame is how well known a place is, by the languages it has a name in. A place that is not usually a sight counts for half, or a city's universities would come
// before its museums.
func fame(p poi) float64 {
	known := math.Log2(1 + float64(p.Languages))
	if !matches(sights, p) {
		known /= 2
	}
	return known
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
	body, err := s.atlas.tile(ctx, square{layerStreets, t})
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
