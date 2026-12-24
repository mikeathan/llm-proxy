package agents

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"llm-proxy-stacks/agents/panels"
	"llm-proxy-stacks/agents/sources"
)

func jellyfinSource(url string, reads ...sources.Read) sources.Source {
	return sources.Source{Name: "jellyfin", URL: url, Enabled: true, Reads: reads}
}

var jellyfinCounts = sources.Read{Name: "counts", Path: "/Items/Counts", Fields: []sources.Field{{Label: "Series", Path: "SeriesCount"}, {Label: "Movies", Path: "MovieCount"}}}

// A source that already reads what a known service's usual panel shows is offered that panel, ready to add: no model, no guessing at paths.
func TestTemplates_ASourceThatReadsTheFilmCountIsOfferedItsPanel(t *testing.T) {
	offers := panelTemplatesFor(jellyfinSource("http://192.168.50.10:8096", jellyfinCounts))
	if len(offers) != 1 || offers[0].ID != "jellyfin-films" {
		t.Fatalf("offers = %+v", offers)
	}
	p := offers[0].Panel
	if len(p.Pieces) != 1 || p.Pieces[0].Tool != "source__jellyfin" || string(p.Pieces[0].Args) != `{"read":"counts"}` || p.Pieces[0].Path != "values[1].value" {
		t.Fatalf("the piece reads the picked value by its place: %+v", p.Pieces)
	}
	if err := p.Normalize().Validate(func(string) bool { return true }); err != nil {
		t.Fatalf("a template is a valid panel: %v", err)
	}
	for name, src := range map[string]sources.Source{
		"no counts read":         jellyfinSource("http://h", sources.Read{Name: "info", Path: "/System/Info"}),
		"counts, no film field":  jellyfinSource("http://h", sources.Read{Name: "counts", Path: "/Items/Counts", Fields: []sources.Field{{Label: "Series", Path: "SeriesCount"}}}),
		"film field, other path": jellyfinSource("http://h", sources.Read{Name: "x", Path: "/other", Fields: []sources.Field{{Label: "M", Path: "MovieCount"}}}),
	} {
		if got := panelTemplatesFor(src); len(got) != 0 {
			t.Errorf("%s: offered %+v", name, got)
		}
	}
}

// The panel the template makes draws the number: the place it names in the source's answer is the place the value is.
func TestTemplates_TheFilmPanelDrawsTheCount(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"SeriesCount":12,"MovieCount":345}`))
	}))
	t.Cleanup(ts.Close)
	s, _ := startedStack(t)
	src := jellyfinSource(ts.URL, jellyfinCounts)
	if status, _ := call(t, s, http.MethodPost, RouteSources, `{"name":"jellyfin","url":"`+ts.URL+`","reads":[{"name":"counts","path":"/Items/Counts","fields":[{"label":"Series","path":"SeriesCount"},{"label":"Movies","path":"MovieCount"}]}]}`); status != http.StatusCreated {
		t.Fatalf("add: %d", status)
	}
	p := panelTemplatesFor(src)[0].Panel.Normalize()
	p.ID = "films"
	view := s.panelView(t.Context(), s.toolsNow(), p, true)
	if got := view.Pieces[0]; got.Number == nil || *got.Number != 345 {
		t.Fatalf("piece = %+v", got)
	}
	var _ panels.Panel = p
}

func TestTemplates_TheListIsTheSourcedOnes(t *testing.T) {
	for _, tpl := range panelTemplates {
		if tpl.ID == "" || tpl.Title == "" || tpl.Evidence == "" || (tpl.ReadPath == "") == (tpl.ReadPattern == nil) || tpl.FieldPath == "" {
			t.Errorf("a template names where its path came from, and all its parts: %+v", tpl)
		}
	}
}

// Once the panel the template makes is saved, the offer goes away, so a second press cannot be refused as a duplicate.
func TestTemplates_TheOfferGoesOnceItsPanelIsSaved(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"MovieCount":12}`))
	}))
	t.Cleanup(ts.Close)
	s, _ := startedStack(t)
	body := `{"name":"jellyfin","url":"` + ts.URL + `","reads":[{"name":"counts","path":"/Items/Counts","fields":[{"label":"Movies","path":"MovieCount"}]}]}`
	if status, _ := call(t, s, http.MethodPost, RouteSources, body); status != http.StatusCreated {
		t.Fatalf("add source: %d", status)
	}
	offered := func() int {
		t.Helper()
		_, out := call(t, s, http.MethodGet, RouteSources, "")
		list := out["sources"].([]any)
		tpl, _ := list[0].(map[string]any)["templates"].([]any)
		return len(tpl)
	}
	if offered() != 1 {
		t.Fatalf("the usual panel is not offered")
	}
	_, out := call(t, s, http.MethodGet, RouteSources, "")
	panel, _ := json.Marshal(out["sources"].([]any)[0].(map[string]any)["templates"].([]any)[0].(map[string]any)["panel"])
	if status, _ := call(t, s, http.MethodPost, RoutePanels, string(panel)); status != http.StatusCreated {
		t.Fatalf("add panel: %d", status)
	}
	if offered() != 0 {
		t.Fatalf("the usual panel is still offered after it was added")
	}
}

// Portainer's Docker gateway answers a list of containers; the usual panel counts them, whatever the environment id in the path.
func TestTemplates_APortainerContainersReadIsOfferedACountPanelThatDrawsTheCount(t *testing.T) {
	read := sources.Read{Name: "containers", Path: "/api/endpoints/3/docker/containers/json?all=true", Fields: []sources.Field{{Label: "Containers", Path: "[*].Id"}}}
	offers := panelTemplatesFor(sources.Source{Name: "portainer", URL: "https://192.168.50.10:9443", Enabled: true, Reads: []sources.Read{read}})
	if len(offers) != 1 || offers[0].ID != "portainer-containers" {
		t.Fatalf("offers = %+v", offers)
	}
	if err := offers[0].Panel.Normalize().Validate(func(string) bool { return true }); err != nil {
		t.Fatalf("a template is a valid panel: %v", err)
	}
	other := read
	other.Path = "/api/endpoints/3/docker/images/json"
	if got := panelTemplatesFor(sources.Source{Name: "p", URL: "https://h", Reads: []sources.Read{other}}); len(got) != 0 {
		t.Fatalf("another path is offered: %+v", got)
	}
}

// A read with picked values that no usual panel covers is offered a panel of those values, refreshed no faster than the source allows; a read
// a usual panel covers, or one with nothing picked, is not (ADR-0146: how a source kept for panels only reaches the dashboard without a chat).
func TestOffers_APanelOfEachReadsPickedValues(t *testing.T) {
	src := sources.Source{Name: "garmin", URL: "https://personal.connectapi.garmin.com", Every: 900, Reads: []sources.Read{
		{Name: "today", Path: "/s?d={date:today}", Fields: []sources.Field{{Label: "Steps", Path: "steps"}, {Label: "Resting HR", Path: "rhr"}}},
		{Name: "sleep", Path: "/sleep"},
	}}
	offers := offersFor(src)
	if len(offers) != 1 {
		t.Fatalf("offers = %+v", offers)
	}
	p := offers[0].Panel.Normalize()
	if err := p.Validate(func(tool string) bool { return tool == sources.ToolName("garmin") }); err != nil {
		t.Fatalf("the offered panel does not validate: %v", err)
	}
	if p.Every != 900 || len(p.Pieces) != 2 || p.Pieces[1].Path != "values[1].value" || p.Pieces[1].Title != "Resting HR" {
		t.Errorf("panel = %+v", p)
	}
	jelly := sources.Source{Name: "jellyfin", URL: "http://x", Reads: []sources.Read{{Name: "counts", Path: "/Items/Counts", Fields: []sources.Field{{Label: "Movies", Path: "MovieCount"}}}}}
	if got := offersFor(jelly); len(got) != 1 || got[0].ID != "jellyfin-films" {
		t.Errorf("a read the usual panel covers is offered twice: %+v", got)
	}
}

// panelTemplatesFor is the usual panels alone, as these tests pin them.
func panelTemplatesFor(src sources.Source) []templateOffer {
	usual, _ := usualPanels(src)
	return usual
}

// A card reads the whole answer, so a piece can show a value the read never picked (ADR-0147). The check of the assistant's draft reads as a
// chat does: it tells the model only what the read picked, never the rest of the answer.
func TestPanels_ACardReadsTheAnswerAndADraftCheckDoesNot(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"SeriesCount":12,"MovieCount":345}`))
	}))
	t.Cleanup(ts.Close)
	s, _ := startedStack(t)
	if status, _ := call(t, s, http.MethodPost, RouteSources, `{"name":"jellyfin","url":"`+ts.URL+`","reads":[{"name":"counts","path":"/Items/Counts","fields":[{"label":"Series","path":"SeriesCount"}]}]}`); status != http.StatusCreated {
		t.Fatalf("add: %d", status)
	}
	p := panels.Panel{ID: "films", Title: "Films", Pieces: []panels.Piece{{Kind: panels.KindNumber, Title: "Movies", Tool: sources.ToolName("jellyfin"), Args: json.RawMessage(`{"read":"counts"}`), Path: "answer.MovieCount"}}}.Normalize()

	view := s.panelView(t.Context(), s.toolsNow(), p, true)
	if got := view.Pieces[0]; got.Number == nil || *got.Number != 345 {
		t.Fatalf("the card's piece = %+v, want 345 from the answer", got)
	}
	if status, body := call(t, s, http.MethodPost, RoutePanelPreview, mustJSON(p)); status != http.StatusOK || !strings.Contains(fmt.Sprint(body), "345") {
		t.Fatalf("preview: %d %v", status, body)
	}
	if msg, _, _ := s.dryRun(t.Context(), p); msg == "" || strings.Contains(msg, "345") {
		t.Fatalf("the draft check showed the model what the read did not pick: %q", msg)
	}
}

// A draft's failure goes back to the model ahead of the start of the answer: the window's sieve may cut a message to its first and last 128
// characters, and the excerpt (up to 600) would otherwise carry the fix away with the middle.
func TestDryRunText_TheFixComesBeforeTheExcerpt(t *testing.T) {
	msg := dryRunText([]panels.Failure{{Piece: 1, Title: "Battery", Problem: "nothing at data[0].values[0].value", Excerpt: "THE-ANSWER",
		Stops: "data[0].values is an empty list", Names: "the items of data are named by \"expose\": a, b", Paths: []string{"data[expose=battery].values[0].value"}}})
	fix, excerpt := strings.Index(msg, "data[expose=battery]"), strings.Index(msg, "THE-ANSWER")
	if fix < 0 || excerpt < 0 || fix > excerpt {
		t.Fatalf("the fix must come before the excerpt: %q", msg)
	}
	for _, want := range []string{"empty list", "named by"} {
		if !strings.Contains(msg, want) {
			t.Errorf("the message lacks %q: %q", want, msg)
		}
	}
}

// A panel refusal is guidance only when every failed piece shows what its tool answered; a tool the server refused has no answer, and that failure counts
// with the others (ADR-0158).
func TestAllAnswered_OnlyAnswersMakeAPanelRefusalCorrective(t *testing.T) {
	answered := panels.Failure{Piece: 1, Problem: "nothing at x", Excerpt: `{"candidates":[]}`}
	refused := panels.Failure{Piece: 2, Problem: "the tool answered with an error: device not found"}
	if !allAnswered([]panels.Failure{answered}) {
		t.Error("a piece that read nothing from an answer is guidance")
	}
	if allAnswered([]panels.Failure{answered, refused}) || allAnswered([]panels.Failure{refused}) || allAnswered(nil) {
		t.Error("a server's own refusal, or no failure, is not guidance")
	}
}
