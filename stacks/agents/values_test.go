package agents

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"llm-proxy-stacks/sdk"
)

type fakeNotify struct {
	mu       sync.Mutex
	channels []string
	sent     []string
	fail     bool
}

func (f *fakeNotify) Channels(context.Context) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.channels, nil
}

func (f *fakeNotify) Send(_ context.Context, ch, text string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail {
		return stacksdk.Errorf(stacksdk.CodeUnavailable, "down")
	}
	f.sent = append(f.sent, ch+": "+text)
	return nil
}

func (f *fakeNotify) texts() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.sent...)
}

// numberServer answers every GET with {"used": <the current number>}, and counts requests.
func numberServer(t *testing.T) (*httptest.Server, *atomic.Value, *atomic.Int32) {
	t.Helper()
	var n atomic.Value
	n.Store("50")
	var hits atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"used":` + n.Load().(string) + `}`))
	}))
	t.Cleanup(ts.Close)
	return ts, &n, &hits
}

const usedRead = `{"name":"usage","path":"/u","fields":[{"label":"Used","path":"used"}]}`

const aboveWatch = `{"id":"disk","label":"Disk used","source":"nas","read":"usage","field":"used","op":"above","value":80,"every":300,"enabled":true}`

// watchedStack is a started stack with a source "nas" and a clock the test moves.
func watchedStack(t *testing.T) (*Stack, *mcpHost, *fakeNotify, *atomic.Value, *time.Time) {
	t.Helper()
	ts, n, _ := numberServer(t)
	s, h := startedStack(t)
	f := &fakeNotify{channels: []string{"telegram"}}
	s.w.notify = f
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return now }
	if status, out := call(t, s, http.MethodPost, RouteSources, `{"name":"nas","url":"`+ts.URL+`","reads":[`+usedRead+`]}`); status != http.StatusCreated {
		t.Fatalf("source: %d %v", status, out)
	}
	if status, out := call(t, s, http.MethodPost, RouteValueWatches, aboveWatch); status != http.StatusCreated {
		t.Fatalf("watch: %d %v", status, out)
	}
	return s, h, f, n, &now
}

func advance(s *Stack, now *time.Time, d time.Duration) {
	*now = now.Add(d)
	s.checkValueWatches(context.Background())
}

func TestValueWatch_SaysACrossingOnceAndAgainOnlyAfterItCrossedBack(t *testing.T) {
	s, _, f, n, now := watchedStack(t)
	s.checkValueWatches(t.Context())
	if len(f.texts()) != 0 {
		t.Fatalf("under the line: %v", f.texts())
	}
	n.Store("91")
	advance(s, now, 6*time.Minute)
	advance(s, now, 6*time.Minute)
	if got := f.texts(); len(got) != 1 || got[0] != "telegram: Disk used: 91 is above 80." {
		t.Fatalf("one message in the owner's label and numbers: %v", got)
	}
	n.Store("60")
	advance(s, now, 6*time.Minute)
	n.Store("85")
	advance(s, now, 6*time.Minute)
	if len(f.texts()) != 2 {
		t.Errorf("crossing again says it again: %v", f.texts())
	}
}

func TestValueWatch_ARestartDoesNotSayACrossedLineAgain(t *testing.T) {
	s, h, f, n, now := watchedStack(t)
	n.Store("91")
	advance(s, now, 6*time.Minute)
	if len(f.texts()) != 1 {
		t.Fatalf("sent %v", f.texts())
	}
	_ = s.Stop(context.Background())
	s2 := New()
	f2 := &fakeNotify{channels: []string{"telegram"}}
	if err := s2.Start(t.Context(), h.host()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s2.Stop(context.Background()) })
	s2.w.notify = f2
	s2.now = func() time.Time { return now.Add(time.Hour) }
	s2.checkValueWatches(t.Context())
	if len(f2.texts()) != 0 {
		t.Errorf("the crossing was kept in the state file: %v", f2.texts())
	}
}

func TestValueWatch_ACrossingNobodyCouldBeToldIsTriedAgain(t *testing.T) {
	s, _, f, n, now := watchedStack(t)
	f.channels = nil
	n.Store("91")
	advance(s, now, 6*time.Minute)
	if len(f.texts()) != 0 {
		t.Fatal("no connector, nothing sent")
	}
	f.channels = []string{"telegram"}
	advance(s, now, 6*time.Minute)
	if len(f.texts()) != 1 {
		t.Errorf("a connector switched on later gets the crossing: %v", f.texts())
	}
}

func TestValueWatch_ABlindWatchSaysSoOnce(t *testing.T) {
	s, _, f, n, now := watchedStack(t)
	n.Store(`"not a number"`)
	for i := 0; i < 6; i++ {
		advance(s, now, 6*time.Minute)
	}
	got := f.texts()
	if len(got) != 1 || !strings.Contains(got[0], "could not read nas 3 times in a row") || strings.Contains(got[0], "not a number") {
		t.Errorf("one sentence of fixed words, none of the service's: %v", got)
	}
	_, out := call(t, s, http.MethodGet, RouteValueWatches, "")
	first := out["watches"].([]any)[0].(map[string]any)
	if first["problem"] != "the value is not a number" {
		t.Errorf("the screen says why: %v", first)
	}
}

func TestValueWatch_LooksAreBoundedAndOnlyWhenDue(t *testing.T) {
	ts, _, hits := numberServer(t)
	s, _ := startedStack(t)
	s.w.notify = &fakeNotify{channels: []string{"telegram"}}
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return now }
	call(t, s, http.MethodPost, RouteSources, `{"name":"nas","url":"`+ts.URL+`","reads":[`+usedRead+`]}`)
	for i := 0; i < 8; i++ {
		body := strings.Replace(aboveWatch, `"disk"`, fmt.Sprintf(`"w%d"`, i), 1)
		if status, out := call(t, s, http.MethodPost, RouteValueWatches, body); status != http.StatusCreated {
			t.Fatalf("watch %d: %d %v", i, status, out)
		}
	}
	s.checkValueWatches(t.Context())
	// One read serves every watch of the same read within the reader's 30 seconds, so count looks, not requests.
	s.vals.mu.Lock()
	looked := len(s.vals.checked)
	s.vals.mu.Unlock()
	if looked != maxChecksPerTick {
		t.Errorf("a minute looks at %d watches at most: %d", maxChecksPerTick, looked)
	}
	before := hits.Load()
	s.checkValueWatches(t.Context())
	s.vals.mu.Lock()
	looked = len(s.vals.checked)
	s.vals.mu.Unlock()
	if looked != 8 {
		t.Errorf("the next minute takes the rest: %d", looked)
	}
	s.checkValueWatches(t.Context())
	if hits.Load() > before+1 {
		t.Errorf("a watch not yet due makes no request: %d -> %d", before, hits.Load())
	}
}

func TestValueWatch_SwitchedOffWithTheSourcesAndValidated(t *testing.T) {
	s, h, f, n, now := watchedStack(t)
	h.set("sources_off", "true")
	n.Store("99")
	advance(s, now, 6*time.Minute)
	if len(f.texts()) != 0 {
		t.Error("watches stop with the sources")
	}
	h.set("sources_off", "false")
	for name, body := range map[string]string{
		"unknown source": strings.Replace(aboveWatch, `"nas"`, `"nope"`, 1),
		"unknown read":   strings.Replace(aboveWatch, `"usage"`, `"nope"`, 1),
		"unknown field":  strings.Replace(aboveWatch, `"Used"`, `"Nope"`, 1),
		"too often":      strings.Replace(aboveWatch, `"every":300`, `"every":60`, 1),
		"duplicate":      aboveWatch,
	} {
		if status, _ := call(t, s, http.MethodPost, RouteValueWatches, body); status != http.StatusBadRequest && status != http.StatusConflict {
			t.Errorf("%s: %d", name, status)
		}
	}
	if status, _ := call(t, s, http.MethodDelete, RouteValueWatches+"?id=disk", ""); status != http.StatusNoContent {
		t.Errorf("remove: %d", status)
	}
}

// The shipped form sent the value's path and the stack compared it with the label: a watch is tied to the path, so renaming the label of the
// picked value (a card's wording) neither refuses the save nor blinds the watch.
func TestValueWatch_IsTiedToThePathNotTheLabel(t *testing.T) {
	s, _, f, n, now := watchedStack(t)
	s.checkValueWatches(t.Context())
	status, out := call(t, s, http.MethodPut, RouteSources, `{"name":"nas","url":"`+s.w.settings(t.Context()).Sources[0].URL+`","reads":[{"name":"usage","path":"/u","fields":[{"label":"Disk percent","path":"used"}]}]}`)
	if status != http.StatusOK {
		t.Fatalf("rename the value's label: %d %v", status, out)
	}
	n.Store("91")
	advance(s, now, 6*time.Minute)
	if got := f.texts(); len(got) != 1 || got[0] != "telegram: Disk used: 91 is above 80." {
		t.Fatalf("the watch still reads the value after its label changed: %v", got)
	}
	bad := strings.Replace(strings.Replace(aboveWatch, `"disk"`, `"bad"`, 1), `"field":"used"`, `"field":"Disk percent"`, 1)
	if status, _ := call(t, s, http.MethodPost, RouteValueWatches, bad); status != http.StatusBadRequest {
		t.Errorf("a label is not a path: %d", status)
	}
}
