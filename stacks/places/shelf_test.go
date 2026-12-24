package places

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"llm-proxy-stacks/sdk"
)

func (r rig) storageNow(t *testing.T) storageView {
	t.Helper()
	var v storageView
	if err := r.do(t, "GET", RouteStorage, "", &v); err != nil {
		t.Fatal(err)
	}
	return v
}

// settled waits until no area is being fetched any more.
func (r rig) settled(t *testing.T) storageView {
	t.Helper()
	for range 500 {
		v := r.storageNow(t)
		busy := false
		for _, a := range v.Areas {
			busy = busy || a.State == areaWaiting || a.State == areaLoading
		}
		if !busy {
			return v
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("the download does not end")
	return storageView{}
}

func TestShelf_AMapSeenOnceIsThereAfterARestartAndWithoutTheInternet(t *testing.T) {
	at := t.TempDir()
	r := newDiskRig(t, at, eiffel)
	x, y := tower.position(maxZoom)
	q := square{layerStreets, tile{maxZoom, int(x), int(y)}}
	want, err := r.atlas.tile(t.Context(), q)
	if err != nil || len(want) == 0 {
		t.Fatal(err)
	}
	if err := r.Stop(t.Context()); err != nil {
		t.Fatal(err)
	}
	again := newDiskRig(t, at)
	again.net.fail = func(string) error { return stacksdk.Errorf(stacksdk.CodeUnavailable, "off") }
	again.clock.t = again.clock.t.Add(400 * day) // older than it should be, and still better than nothing
	if got, err := again.atlas.tile(t.Context(), q); err != nil || !bytes.Equal(got, want) {
		t.Errorf("%d bytes, %v", len(got), err)
	}
	if info, err := os.Stat(filepath.Join(at, MapFile)); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("%v %v", info, err)
	}
}

func TestShelf_TheMapSeenLongestAgoMakesRoom(t *testing.T) {
	r := newDiskRig(t, t.TempDir())
	limit := int64(1000)
	r.shelf.limit = func(context.Context) int64 { return limit }
	for x := range 20 {
		r.clock.t = r.clock.t.Add(time.Minute)
		if err := r.shelf.put(t.Context(), square{layerStreets, tile{14, x, 0}}, make([]byte, 100), 0); err != nil {
			t.Fatal(err)
		}
	}
	if u, err := r.shelf.use(t.Context()); err != nil || u.Loose > limit {
		t.Errorf("%+v %v", u, err)
	}
	if _, ok := r.shelf.get(t.Context(), square{layerStreets, tile{14, 19, 0}}); !ok {
		t.Error("the newest is gone")
	}
}

const smallArea = `{"name":"Paris","lat":48.8584,"lon":2.2945,"meters":1000,"layers":["streets"]}`

func TestAreas_AreKeptWhateverTheLimitAndGoWhenRemoved(t *testing.T) {
	r := newDiskRig(t, t.TempDir(), paris...)
	var g Guess
	if err := r.do(t, "POST", RouteGuess, smallArea, &g); err != nil || g.Tiles == 0 || g.Bytes == 0 || len(r.net.asked) != 0 {
		t.Fatalf("%+v %v", g, err)
	}
	if err := r.do(t, "POST", RouteAreas, smallArea, nil); err != nil {
		t.Fatal(err)
	}
	v := r.settled(t)
	if len(v.Areas) != 1 || v.Areas[0].State != areaKept || v.Areas[0].Tiles != g.Tiles || v.Areas[0].Kept == nil || v.AreaBytes == 0 || v.CacheBytes != 0 {
		t.Fatalf("%+v", v)
	}
	if err := r.do(t, "DELETE", RouteCache, "", nil); err != nil || r.storageNow(t).AreaBytes != v.AreaBytes {
		t.Errorf("clearing the map looked at took a saved area: %v", err)
	}
	r.net.fail = func(string) error { return stacksdk.Errorf(stacksdk.CodeUnavailable, "off") }
	if got, err := r.find(t.Context(), Search{Center: tower, Meters: 900}); err != nil || got.Total == 0 {
		t.Errorf("a look around without the internet: %+v %v", got, err)
	}
	if err := r.do(t, "DELETE", "/admin/api/places/areas/1", "", nil); err != nil {
		t.Fatal(err)
	}
	if v := r.storageNow(t); len(v.Areas) != 0 || v.AreaBytes != 0 || v.CacheBytes != 0 {
		t.Errorf("%+v", v)
	}
	if err := r.do(t, "DELETE", "/admin/api/places/areas/1", "", nil); stacksdk.CodeOf(err) != stacksdk.CodeNotFound {
		t.Errorf("%v", err)
	}
}

func TestAreas_ATileTwoAreasShareStaysWithTheOther(t *testing.T) {
	r := newDiskRig(t, t.TempDir(), paris...)
	for range 2 {
		if err := r.do(t, "POST", RouteAreas, smallArea, nil); err != nil {
			t.Fatal(err)
		}
	}
	one := r.settled(t).AreaBytes
	if err := r.do(t, "DELETE", "/admin/api/places/areas/1", "", nil); err != nil {
		t.Fatal(err)
	}
	if v := r.storageNow(t); v.AreaBytes != one || v.Areas[0].Bytes != one {
		t.Errorf("%+v, want %d", v, one)
	}
}

func TestAreas_ADownloadThatStopsSaysWhyAndGoesOn(t *testing.T) {
	r := newDiskRig(t, t.TempDir(), paris...)
	r.net.fail = func(u string) error {
		if strings.Contains(u, "/14/") {
			return stacksdk.Errorf(stacksdk.CodeUnavailable, "off")
		}
		return nil
	}
	if err := r.do(t, "POST", RouteAreas, smallArea, nil); err != nil {
		t.Fatal(err)
	}
	a := r.settled(t).Areas[0]
	if a.State != areaStopped || !strings.Contains(a.Note, "switched off") || a.Tiles == 0 {
		t.Fatalf("%+v", a)
	}
	r.net.mu.Lock()
	r.net.fail = nil
	r.net.mu.Unlock()
	if err := r.do(t, "POST", "/admin/api/places/areas/1/again", "", nil); err != nil {
		t.Fatal(err)
	}
	if a := r.settled(t).Areas[0]; a.State != areaKept || a.Note != "" {
		t.Errorf("%+v", a)
	}
}

func TestAreas_ADownloadInterruptedByARestartGoesOn(t *testing.T) {
	at := t.TempDir()
	r := newDiskRig(t, at, paris...)
	r.conf.turn(false) // nothing is fetched while the module is off
	id, err := r.shelf.addArea(t.Context(), Area{Name: "Paris", Point: tower, Meters: 1000, Layers: []mapLayer{layerStreets}, State: areaLoading})
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Stop(t.Context()); err != nil {
		t.Fatal(err)
	}
	again := newDiskRig(t, at, paris...)
	if v := again.settled(t); v.Areas[0].ID != id || v.Areas[0].State != areaKept {
		t.Errorf("%+v", v)
	}
}

func TestAreas_KeepToTheTermsOfTheMapServer(t *testing.T) {
	for _, lat := range []float64{0.5, 48.8, 60, 70} {
		a := Area{Point: Point{Lat: lat, Lon: 10}, Meters: maxAreaSize, Layers: []mapLayer{layerStreets, layerTerrain, layerSatellite}}
		n := len(areaTiles(a, layerStreets))
		if err := a.check(); (err != nil) != (n > maxAreaTiles) {
			t.Errorf("%v: %d tiles, %v", lat, n, err)
		}
	}
	h := &haul{bytes: map[mapLayer]int64{}, full: map[mapLayer]bool{}}
	for range 60 {
		if !h.skips(layerStreets) {
			h.took(square{Layer: layerStreets}, megabyte, nil)
		}
	}
	if h.bytes[layerStreets] != maxAreaBytes || h.words() == "" || h.skips(layerTerrain) {
		t.Errorf("%+v", h.bytes)
	}
	if areaWorkers > 4 {
		t.Error("at most four requests at a time")
	}
	r := newDiskRig(t, t.TempDir())
	for _, bad := range []string{`{"lat":48.8,"lon":2.2,"meters":1000}`, `{"lat":48.8,"lon":2.2,"meters":90000,"layers":["streets"]}`, `{"lat":48.8,"lon":2.2,"meters":2000,"layers":["roads"]}`, `{"meters":2000,"layers":["streets"]}`} {
		if err := r.do(t, "POST", RouteAreas, bad, nil); stacksdk.CodeOf(err) != stacksdk.CodeInvalid {
			t.Errorf("%s: %v", bad, err)
		}
	}
}

func TestStorage_TheLimitIsTheOwnersAndIsAppliedAtOnce(t *testing.T) {
	r := newDiskRig(t, t.TempDir())
	if v := r.storageNow(t); v.LimitMB != defaultCacheMB {
		t.Errorf("%+v", v)
	}
	if err := r.do(t, "PUT", RouteStorage, `{"limit_mb":100}`, nil); err != nil || r.storageNow(t).LimitMB != 100 || !r.conf.enabled {
		t.Errorf("%v %+v", err, r.conf)
	}
	for _, bad := range []string{`{"limit_mb":1}`, `{"limit_mb":999999}`, `{}`} {
		if err := r.do(t, "PUT", RouteStorage, bad, nil); stacksdk.CodeOf(err) != stacksdk.CodeInvalid {
			t.Errorf("%s: %v", bad, err)
		}
	}
}

func TestEraseAll_LeavesNothingOfTheMapAndTheStackGoesOn(t *testing.T) {
	r := newDiskRig(t, t.TempDir(), paris...)
	if err := r.do(t, "POST", RouteAreas, smallArea, nil); err != nil {
		t.Fatal(err)
	}
	r.settled(t)
	if err := r.EraseAll(); err != nil {
		t.Fatal(err)
	}
	for _, suffix := range []string{"", "-wal", "-shm"} { // as the core does after EraseAll
		_ = os.Remove(r.shelf.path + suffix)
	}
	if v := r.storageNow(t); len(v.Areas) != 0 || v.AreaBytes+v.CacheBytes != 0 {
		t.Errorf("%+v", v)
	}
	if use, err := r.StorageUse(t.Context()); err != nil || len(use) != 1 || use[0].File != MapFile {
		t.Errorf("%+v %v", use, err)
	}
}

func TestShelf_AFileThatIsNoMapIsSetAside(t *testing.T) {
	at := t.TempDir()
	if err := os.WriteFile(filepath.Join(at, MapFile), []byte(strings.Repeat("not a database ", 100)), 0o600); err != nil {
		t.Fatal(err)
	}
	r := newDiskRig(t, at)
	if v := r.storageNow(t); v.CacheBytes != 0 {
		t.Errorf("%+v", v)
	}
	if _, err := os.Stat(filepath.Join(at, MapFile+".corrupt")); err != nil {
		t.Error(err)
	}
}

func TestPins_CanBeDescribedAndSorted(t *testing.T) {
	r := newRig(t)
	var p, changed, plain Pin
	if err := r.do(t, "POST", RoutePins, `{"name":"Bistro","lat":48.86,"lon":2.3,"place":"n4","note":" by the\nriver "}`, &p); err != nil || p.Place != "n4" || p.Note != "by the\nriver" {
		t.Fatalf("%+v %v", p, err)
	}
	if err := r.do(t, "PUT", fmt.Sprintf("/admin/api/places/pins/%d", p.ID), `{"name":"","note":"","group":"Food","favourite":true,"lat":1,"lon":1}`, &changed); err != nil {
		t.Fatal(err)
	}
	if p = changed; p.Name != "Bistro" || p.Group != "Food" || !p.Favourite || p.Note != "" || p.Lat != 48.86 || p.Place != "n4" {
		t.Errorf("%+v", p)
	}
	if err := r.do(t, "PUT", "/admin/api/places/pins/99", `{}`, nil); stacksdk.CodeOf(err) != stacksdk.CodeNotFound {
		t.Errorf("%v", err)
	}
	if err := r.do(t, "POST", RoutePins, `{"name":"x","lat":1,"lon":1,"place":"../x"}`, &plain); err != nil || plain.Place != "" {
		t.Errorf("%+v %v", plain, err)
	}
}

// idle waits until the keeper fetches nothing.
func (r rig) idle(t *testing.T) {
	t.Helper()
	for range 500 {
		if r.keeper.isRunning(0) {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("the download goes on")
}

func TestAreas_SwitchingTheModuleOffStopsTheDownloadUntilItIsOnAgain(t *testing.T) {
	r := newDiskRig(t, t.TempDir(), paris...)
	var g Guess
	if err := r.do(t, "POST", RouteGuess, smallArea, &g); err != nil {
		t.Fatal(err)
	}
	begun := make(chan struct{})
	n := 0
	r.net.fail = func(string) error { // called one at a time
		if n++; n == 3 {
			r.conf.turn(false)
			_ = r.ConfigChanged(context.Background())
			close(begun)
		}
		return nil
	}
	if err := r.do(t, "POST", RouteAreas, smallArea, nil); err != nil {
		t.Fatal(err)
	}
	<-begun
	r.idle(t)
	if asked := r.net.count(mapHost); asked > 3+2*areaWorkers || asked >= g.Tiles {
		t.Errorf("%d requests of %d after it was switched off", asked, g.Tiles)
	}
	r.conf.turn(true)
	if err := r.ConfigChanged(t.Context()); err != nil {
		t.Fatal(err)
	}
	if a := r.settled(t).Areas[0]; a.State != areaKept || a.Tiles != g.Tiles {
		t.Errorf("%+v", a)
	}
}

func TestEraseAll_DuringADownloadLeavesNoFileOpen(t *testing.T) {
	r := newDiskRig(t, t.TempDir(), paris...)
	begun := make(chan struct{})
	n := 0
	r.net.fail = func(string) error {
		if n++; n == 3 {
			close(begun)
		}
		time.Sleep(2 * time.Millisecond)
		return nil
	}
	if err := r.do(t, "POST", RouteAreas, smallArea, nil); err != nil {
		t.Fatal(err)
	}
	<-begun
	if err := r.EraseAll(); err != nil {
		t.Fatal(err)
	}
	for _, suffix := range []string{"", "-wal", "-shm"} {
		_ = os.Remove(r.shelf.path + suffix)
	}
	r.idle(t)
	time.Sleep(50 * time.Millisecond)
	if r.shelf.exists() {
		t.Error("the download made the file again")
	}
}

func TestAtlas_APictureThatDidNotComeIsAskedForAgainLater(t *testing.T) {
	r := newRig(t)
	q := square{layerSatellite, tile{16, 33190, 22540}}
	for range 2 {
		if _, err := r.atlas.tile(t.Context(), q); stacksdk.CodeOf(err) != stacksdk.CodeNotFound {
			t.Fatal(err)
		}
	}
	if n := r.net.count("/imagery/16/"); n != 1 {
		t.Errorf("asked %d times", n)
	}
	r.clock.t = r.clock.t.Add(2 * time.Hour)
	_, _ = r.atlas.tile(t.Context(), q)
	if n := r.net.count("/imagery/16/"); n != 2 {
		t.Errorf("asked %d times", n)
	}
}
