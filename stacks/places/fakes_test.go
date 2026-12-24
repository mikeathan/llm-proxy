package places

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"llm-proxy-stacks/sdk"
)

// tower is a public landmark (the Eiffel Tower): no test holds a place of the owner's.
var tower = Point{Lat: 48.8584, Lon: 2.2945}

const testPattern = mapHost + "/planet/20261220_pt/{z}/{x}/{y}.pbf"

// fakeNet answers the two servers from memory and records what was asked.
type fakeNet struct {
	mu      sync.Mutex
	asked   []string
	pattern string
	tiles   map[tile][]byte
	names   string
	fail    func(url string) error
}

func (f *fakeNet) Get(_ context.Context, req stacksdk.FetchRequest) (stacksdk.FetchResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.asked = append(f.asked, req.URL)
	if f.fail != nil {
		if err := f.fail(req.URL); err != nil {
			return stacksdk.FetchResponse{}, err
		}
	}
	switch {
	case req.URL == mapIndex:
		return stacksdk.FetchResponse{Body: fmt.Appendf(nil, `{"tiles":[%q]}`, f.pattern)}, nil
	case strings.HasPrefix(req.URL, nameHost):
		return stacksdk.FetchResponse{Body: []byte(f.names)}, nil
	}
	var t tile
	at := strings.TrimSuffix(req.URL[strings.Index(req.URL, "_pt/")+4:], ".pbf")
	if _, err := fmt.Sscanf(at, "%d/%d/%d", &t.Z, &t.X, &t.Y); err != nil {
		return stacksdk.FetchResponse{}, err
	}
	return stacksdk.FetchResponse{Body: f.tiles[t]}, nil
}

func (f *fakeNet) count(part string) (n int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, a := range f.asked {
		if strings.Contains(a, part) {
			n++
		}
	}
	return n
}

type memDir struct{ files map[string][]byte }

func (d memDir) Read(name string) ([]byte, error) {
	if b, ok := d.files[name]; ok {
		return b, nil
	}
	return nil, stacksdk.Errorf(stacksdk.CodeNotFound, "no file")
}
func (d memDir) Write(name string, data []byte) error { d.files[name] = data; return nil }
func (d memDir) Quarantine(name string) error {
	d.files[name+".corrupt"] = d.files[name]
	delete(d.files, name)
	return nil
}

type fakeConfig struct{ enabled bool }

func (c *fakeConfig) Load(context.Context) (json.RawMessage, error) {
	return json.Marshal(Settings{Enabled: c.enabled})
}
func (c *fakeConfig) Save(context.Context, json.RawMessage) error { return nil }

type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

type rig struct {
	*Stack
	net   *fakeNet
	dir   memDir
	conf  *fakeConfig
	clock *clock
}

func newRig(t *testing.T, places ...spot) rig {
	t.Helper()
	r := rig{net: &fakeNet{pattern: testPattern, tiles: mapOf(places), names: `{"features":[]}`}, dir: memDir{map[string][]byte{}}, conf: &fakeConfig{enabled: true}, clock: &clock{time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)}}
	r.Stack = newWithClock(r.clock.now)
	r.start(t)
	return r
}

func (r *rig) start(t *testing.T) {
	t.Helper()
	if err := r.Stack.Start(t.Context(), stacksdk.Host{Config: r.conf, DataDir: r.dir, Fetch: r.net}); err != nil {
		t.Fatal(err)
	}
}

// do sends one request as the core's route table would, and reads the answer into out.
func (r rig) do(t *testing.T, method, path, body string, out any) error {
	t.Helper()
	req := stacksdk.Request{Method: method, Path: path, Body: []byte(body)}
	for _, route := range r.Manifest().Routes {
		if route.Method == method {
			if p := paramsOf(route.Path, path); p != nil {
				req.Params = p
				break
			}
		}
	}
	resp, err := r.Handle(t.Context(), req)
	if err == nil && out != nil {
		if err := json.Unmarshal(resp.Body, out); err != nil {
			t.Fatalf("%s: %v", resp.Body, err)
		}
	}
	return err
}

func paramsOf(pattern, path string) map[string]string {
	a, b := strings.Split(pattern, "/"), strings.Split(path, "/")
	if len(a) != len(b) {
		return nil
	}
	out := map[string]string{}
	for i := range a {
		if name, ok := strings.CutPrefix(a[i], "{"); ok {
			out[strings.TrimSuffix(name, "}")] = b[i]
		} else if a[i] != b[i] {
			return nil
		}
	}
	return out
}

// spot is a point of interest a test puts on the map, metres north and east of the tower.
type spot struct {
	id              uint64
	name            string
	class, subclass string
	languages       int
	north, east     float64
}

func (s spot) at() Point {
	dLat := s.north / 111195
	return Point{Lat: tower.Lat + dLat, Lon: tower.Lon + s.east/(111195*0.65796)}
}

func mapOf(spots []spot) map[tile][]byte {
	byTile := map[tile][]spot{}
	for _, s := range spots {
		x, y := s.at().position(maxZoom)
		t := tile{Z: maxZoom, X: int(x), Y: int(y)}
		byTile[t] = append(byTile[t], s)
	}
	out := map[tile][]byte{}
	for t, list := range byTile {
		out[t] = encodeTile(t, list)
	}
	return out
}

func bytesField(field int, data []byte) []byte {
	b := binary.AppendUvarint(nil, uint64(field)<<3|2)
	return append(binary.AppendUvarint(b, uint64(len(data))), data...)
}

func numField(field int, v uint64) []byte {
	return binary.AppendUvarint(binary.AppendUvarint(nil, uint64(field)<<3), v)
}

// encodeTile writes a tile as the map server does, with a layer before the one that is read.
func encodeTile(t tile, list []spot) []byte {
	var keys, vals []string
	index := func(list *[]string, s string) uint64 {
		for i, have := range *list {
			if have == s {
				return uint64(i)
			}
		}
		*list = append(*list, s)
		return uint64(len(*list) - 1)
	}
	var features []byte
	for _, s := range list {
		props := [][2]string{{"class", s.class}, {"subclass", s.subclass}}
		if s.name != "" {
			props = append(props, [2]string{"name", s.name})
		}
		for i := range s.languages {
			props = append(props, [2]string{fmt.Sprintf("name:x%d", i), s.name})
		}
		var tags []byte
		for _, p := range props {
			tags = binary.AppendUvarint(binary.AppendUvarint(tags, index(&keys, p[0])), index(&vals, p[1]))
		}
		x, y := s.at().position(t.Z)
		geometry := binary.AppendUvarint(nil, 1<<3|1)
		geometry = binary.AppendVarint(geometry, int64((x-float64(t.X))*defaultExtent))
		geometry = binary.AppendVarint(geometry, int64((y-float64(t.Y))*defaultExtent))
		f := append(numField(featureID, s.id), bytesField(featureTags, tags)...)
		f = append(f, numField(featureType, geometryPoint)...)
		features = append(features, bytesField(layerFeatures, append(f, bytesField(featureGeometry, geometry)...))...)
	}
	l := append(bytesField(layerName, []byte(poiLayer)), features...)
	for _, k := range keys {
		l = append(l, bytesField(layerKeys, []byte(k))...)
	}
	for _, v := range vals {
		l = append(l, bytesField(layerVals, bytesField(valueString, []byte(v)))...)
	}
	l = append(l, numField(layerExtent, defaultExtent)...)
	return append(bytesField(tileLayers, bytesField(layerName, []byte("water"))), bytesField(tileLayers, l)...)
}
