package agents

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"llm-proxy-stacks/agents/panels"
)

// roomsStack has a source with a read per room (bath, kitchen, hall): each answers its own number, and hall can be made to answer nothing.
func roomsStack(t *testing.T) (s *Stack, hits *atomic.Int32, silent *atomic.Bool) {
	t.Helper()
	hits, silent = &atomic.Int32{}, &atomic.Bool{}
	answers := map[string]string{"/bath": `{"h":61}`, "/kitchen": `{"h":47}`, "/hall": `{"h":52}`}
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/kitchen" && silent.Load() {
			_, _ = w.Write([]byte(`{"none":true}`))
			return
		}
		_, _ = w.Write([]byte(answers[r.URL.Path]))
	}))
	t.Cleanup(ts.Close)
	s, _ = startedStack(t)
	var reads []string
	for _, room := range []string{"bath", "kitchen", "hall"} {
		reads = append(reads, fmt.Sprintf(`{"name":%q,"path":"/%s"}`, room, room))
	}
	if status, out := call(t, s, http.MethodPost, RouteSources, `{"name":"rooms","url":"`+ts.URL+`","reads":[`+strings.Join(reads, ",")+`]}`); status != http.StatusCreated {
		t.Fatalf("source: %d %v", status, out)
	}
	return s, hits, silent
}

const roomsPanel = `{"title":"Humidity","pieces":[{"kind":"number","title":"Now","tool":"source__rooms","args":{"read":"bath"},"path":"answer.h"}],` +
	`"choices":[{"name":"read","label":"Room","options":[{"label":"bath"},{"label":"Kitchen","value":"kitchen"}]}]}`

func shownNumber(t *testing.T, s *Stack, query string) (float64, float64) {
	t.Helper()
	status, out := call(t, s, http.MethodGet, RoutePanelData+"?id=humidity"+query, "")
	var v struct {
		Pieces  []panels.PieceView  `json:"pieces"`
		Choices []panels.ChoiceView `json:"choices"`
	}
	if err := json.Unmarshal([]byte(mustJSON(out)), &v); err != nil || status != http.StatusOK || len(v.Pieces) != 1 || len(v.Choices) != 1 {
		t.Fatalf("%d %v %v", status, out, err)
	}
	if v.Pieces[0].Number == nil {
		return -1, float64(v.Choices[0].At)
	}
	return *v.Pieces[0].Number, float64(v.Choices[0].At)
}

func TestPanelChoices_TheCardAsksForAnOptionByItsPlaceOnly(t *testing.T) {
	s, hits, _ := roomsStack(t)
	if status, out := call(t, s, http.MethodPost, RoutePanels, roomsPanel); status != http.StatusCreated {
		t.Fatalf("save: %d %v", status, out)
	}
	for query, want := range map[string][2]float64{"": {61, 0}, "&pick=0": {61, 0}, "&pick=1": {47, 1}, "&pick=9": {61, 0}, "&pick=hall": {61, 0}, "&pick=-1": {61, 0}} {
		if n, at := shownNumber(t, s, query); n != want[0] || at != want[1] {
			t.Errorf("%q shows %v of option %v, want %v", query, n, at, want)
		}
	}
	if hits.Load() != 2 {
		t.Errorf("each option is read once while it is fresh: %d requests", hits.Load())
	}
}

// What one option last showed is never shown as another's.
func TestPanelChoices_AKeptReadingStaysWithItsOption(t *testing.T) {
	s, _, silent := roomsStack(t)
	if status, out := call(t, s, http.MethodPost, RoutePanels, roomsPanel); status != http.StatusCreated {
		t.Fatalf("save: %d %v", status, out)
	}
	clock := time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return clock }
	if n, _ := shownNumber(t, s, ""); n != 61 {
		t.Fatalf("bath: %v", n)
	}
	silent.Store(true)
	if n, at := shownNumber(t, s, "&pick=1"); n != -1 || at != 1 {
		t.Errorf("the kitchen answered nothing and has no earlier reading, but shows %v", n)
	}
}

func TestPanelViews_KeepsFewPicksAndTheFirstOptionsAlways(t *testing.T) {
	v := newPanelViews()
	p := panels.Panel{ID: "p", Choices: []panels.Choice{{Options: make([]panels.Option, 10)}}}
	first := v.entry(p.Pick(nil))
	for n := range 10 {
		v.entry(p.Pick([]int{n}))
	}
	if v.entry(p) != first || len(v.m) != maxPickedViews+1 {
		t.Errorf("%d views are kept", len(v.m))
	}
	other := panels.Panel{ID: "p-2"}
	v.entry(other)
	v.stale("p")
	if len(v.m) != 2 {
		t.Errorf("a press makes every pick of that panel stale, and no other panel's: %d views", len(v.m))
	}
	v.entry(p.Pick([]int{3}))
	v.forget([]panels.Panel{other})
	if len(v.m) != 1 || len(v.picks) != 0 {
		t.Errorf("a removed panel leaves nothing: %v %v", v.m, v.picks)
	}
}

func TestProposePanel_TriesEveryOptionOfAChoice(t *testing.T) {
	s, _, silent := roomsStack(t)
	res, err := s.CallDynamic(t.Context(), ProposePanelTool, json.RawMessage(roomsPanel))
	if err != nil || res.IsError || !strings.Contains(res.Text, "every option") || !strings.Contains(string(res.Card.Data), `"value":"kitchen"`) {
		t.Fatalf("%v %+v", err, res)
	}
	silent.Store(true)
	s.now = func() time.Time { return time.Now().Add(time.Hour) } // past the source's shared answers
	res, _ = s.CallDynamic(t.Context(), ProposePanelTool, json.RawMessage(roomsPanel))
	if !res.IsError || res.Card.Kind != "" || !strings.Contains(res.Text, `Room = "Kitchen"`) {
		t.Errorf("an option that shows nothing goes back to the model by name: %+v", res)
	}
	res, _ = s.CallDynamic(t.Context(), ProposePanelTool, json.RawMessage(strings.Replace(roomsPanel, `"value":"kitchen"`, `"value":"attic"`, 1)))
	if !res.IsError || !strings.Contains(res.Text, "is not one source__rooms takes") {
		t.Errorf("a value outside the tool's own list is refused: %+v", res)
	}
}

func TestProposeBoard_TakesNoChoices(t *testing.T) {
	s, _, _ := roomsStack(t)
	res, _ := s.CallDynamic(t.Context(), ProposeBoardTool, json.RawMessage(`{"title":"B","sections":[{"panels":[`+roomsPanel+`]}]}`))
	if !res.IsError || !strings.Contains(res.Text, "no choices") {
		t.Errorf("%+v", res)
	}
}

// The fix it names sends the whole panel again: without the lists in the answer a changed panel would lose them.
func TestCheckSetup_ShowsAPanelsChoices(t *testing.T) {
	s, _, _ := roomsStack(t)
	call(t, s, http.MethodPost, RoutePanels, roomsPanel)
	res, _ := s.CallDynamic(t.Context(), CheckSetupTool, json.RawMessage(`{"kind":"panel","name":"humidity"}`))
	if !strings.Contains(res.Text, `"choices":[{"name":"read","label":"Room"`) {
		t.Errorf("%s", res.Text)
	}
}
