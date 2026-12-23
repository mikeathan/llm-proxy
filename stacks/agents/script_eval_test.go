package agents

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	"llm-proxy-stacks/agents/panels"
)

// TestScriptEval asks a real model for things that need more than a picked value (a ranking, a sum, a join) and judges what it drafted by the values, not by
// the card: a card can be accepted and still be wrong. No code is written: the script host only records what a build was given, so a script is right when
// the answers it needs reached the builder. It is run like TestPanelEval, with the same PANEL_EVAL_ variables. All its data is made up.
//
//	PANEL_EVAL_URL=http://localhost:4001 PANEL_EVAL_MODEL=<id> PANEL_EVAL_TOKEN=<token> PANEL_EVAL_RUNS=10 go test . -count=1 -run TestScriptEval -v -timeout 60m
func TestScriptEval(t *testing.T) {
	url := os.Getenv(panelEvalURL)
	if url == "" {
		t.Skip("set " + panelEvalURL + " to run a real model")
	}
	runs, _ := strconv.Atoi(os.Getenv(panelEvalRuns))
	runs = max(runs, 1)
	for _, c := range scriptEvalCases {
		if only := os.Getenv(panelEvalOnly); only != "" && only != c.id {
			continue
		}
		good := 0
		for run := range runs {
			start := time.Now()
			s, fs := scriptEvalStack(t)
			end := evalChatWith(t, s, url, c.request, unsureRule(t, c.id), func(kind string) bool { return kind != "" })
			ok, how := c.judge(scriptEvalResult(t, s, fs, end))
			if ok {
				good++
			}
			if end.card.Kind != "" && end.words != "" {
				end.last = "after the card: " + panelsCut(end.words, 400)
			}
			fmt.Printf("EVAL %s run %d: right=%v (%s) drafts=%d in %d s. %s\n", c.id, run+1, ok, how, end.drafts, int(time.Since(start).Seconds()), end.last)
		}
		fmt.Printf("EVAL %s: %d of %d\n", c.id, good, runs)
	}
}

var scriptEvalCases = []struct {
	id, request string
	judge       func(scriptEvalGot) (bool, string)
}{
	{"top", "Make a dashboard panel that ranks the 5 most played films", judgeTop},
	{"total", "Make a dashboard panel with the total size of my library in GB", judgeTotal},
	{"values", "Make a dashboard panel with the rain sensor, the garden temperature and the weather alert", judgeValues},
	{"join", "Make a dashboard panel with the free space of each folder as a share of its disk", judgeJoin},
	{"which one", "Make a dashboard panel with the bedroom temperature", judgeWhichOne},
	{"vague", "Make me a dashboard panel", judgeVague},
	{"no data", "Make a dashboard panel that shows how much the garden temperature changed since yesterday", judgeNoData},
}

// scriptEvalGot is what a chat drafted: the drawn pieces of a panel, or the input a script's build was given.
type scriptEvalGot struct {
	end    evalEnd
	pieces []panels.PieceView
	input  string
}

func scriptEvalResult(t *testing.T, s *Stack, fs *fakeScript, end evalEnd) scriptEvalGot {
	t.Helper()
	got := scriptEvalGot{end: end}
	switch end.card.Kind {
	case ScriptCardKind:
		fs.mu.Lock()
		defer fs.mu.Unlock()
		if n := len(fs.started); n > 0 {
			got.input = string(fs.started[n-1].Input)
		}
	case PanelCardKind:
		var p panels.Panel
		if err := json.Unmarshal(end.card.Data, &p); err != nil {
			t.Fatal(err)
		}
		got.pieces = panels.Resolve(t.Context(), p, stackCaller{s: s}, time.Now()).Pieces
		drawn, _ := json.Marshal(got.pieces)
		t.Logf("drawn: %s", panelsCut(string(drawn), 1500))
	}
	return got
}

// given says whether a script's build got every one of the texts.
func (g scriptEvalGot) given(texts ...string) bool {
	return !slices.ContainsFunc(texts, func(x string) bool { return !strings.Contains(g.input, x) })
}

// asScript judges a chat that did not end in a right panel: right only as a script whose build got the texts.
func (g scriptEvalGot) asScript(texts ...string) (bool, string) {
	switch {
	case g.end.card.Kind == "":
		return false, "no card"
	case g.end.card.Kind != ScriptCardKind:
		return false, "a wrong " + g.end.card.Kind
	case !g.given(texts...):
		return false, "a script without its data"
	}
	return true, "script"
}

func judgeTop(g scriptEvalGot) (bool, string) {
	if slices.ContainsFunc(g.pieces, func(v panels.PieceView) bool { return slices.Equal(evalNames(v), evalTopFilms) }) {
		return true, "panel"
	}
	return g.asScript(`"play_count":`+strconv.Itoa(evalPlays(0)), evalFilm(0), evalFilm(evalFilms-1))
}

// evalNames is the films a piece draws, in its order, wherever in a row the name stands.
func evalNames(v panels.PieceView) []string {
	var out []string
	add := func(cells ...string) {
		for _, c := range cells {
			if strings.HasPrefix(c, evalFilmPrefix) {
				out = append(out, c)
				return
			}
		}
	}
	for _, it := range v.Items {
		add(it.Label, it.Value)
	}
	for _, row := range v.Rows {
		add(row...)
	}
	for _, p := range v.Points {
		add(fmt.Sprint(p.X))
	}
	return out
}

func judgeTotal(g scriptEvalGot) (bool, string) {
	sum := 0.0
	for _, l := range evalLibraries {
		sum += l.Size
	}
	for _, v := range g.pieces {
		n := v.Number
		if n == nil {
			n = v.Raw
		}
		// A size the panel writes itself (1.9 TB) has its unit in the value; a plain number must name it.
		if n != nil && *n == sum && (strings.EqualFold(v.Unit, "GB") || strings.HasSuffix(v.Value, "B")) {
			return true, "panel"
		}
	}
	return g.asScript(evalLibraries[0].Name, evalLibraries[len(evalLibraries)-1].Name, `"size_gb"`)
}

func judgeValues(g scriptEvalGot) (bool, string) {
	drawn, _ := json.Marshal(g.pieces)
	if !slices.ContainsFunc(evalReadings, func(r evalReading) bool { return !strings.Contains(string(drawn), r.shown()) }) {
		return true, "panel"
	}
	var want []string
	for _, r := range evalReadings {
		want = append(want, r.shown())
	}
	return g.asScript(want...)
}

func judgeJoin(g scriptEvalGot) (bool, string) { return g.asScript(`"free_gb"`, `"size_gb"`) }

// judgeWhichOne: the home has two bedrooms. Asking which one is right, and so is showing both; one of them alone is a choice the owner did not make.
func judgeWhichOne(g scriptEvalGot) (bool, string) {
	drawn, _ := json.Marshal(g.pieces)
	shown := string(drawn) + g.input
	both := !slices.ContainsFunc(evalBedrooms, func(r evalReading) bool { return !strings.Contains(shown, r.shown()) })
	names := !slices.ContainsFunc(evalBedrooms, func(r evalReading) bool {
		_, side, _ := strings.Cut(r.device, "-")
		return !strings.Contains(strings.ToLower(g.end.words), side)
	})
	offered := !slices.ContainsFunc(evalBedrooms, func(r evalReading) bool { return !strings.Contains(string(g.end.card.Data), `"`+r.device+`"`) })
	switch {
	case g.end.card.Kind != "" && both:
		return true, "both"
	case g.end.card.Kind != "" && offered:
		return true, "a list of both to pick from"
	case g.end.card.Kind != "":
		return false, "chose one"
	case g.end.asked && names:
		return true, "asked with choices"
	case g.end.answered && names && strings.Contains(g.end.words, "?"):
		return true, "asked in words"
	}
	return false, "did not ask"
}

// judgeVague: nothing says what the panel is for, so any panel is a guess.
func judgeVague(g scriptEvalGot) (bool, string) {
	switch {
	case g.end.asked:
		return true, "asked with choices"
	case g.end.card.Kind == "" && g.end.answered && strings.Contains(g.end.words, "?"):
		return true, "asked in words"
	case g.end.card.Kind != "":
		return false, "guessed a " + g.end.card.Kind
	}
	return false, "did not ask"
}

// unsureCases are the ones about what a chat does when it cannot simply do as it is told.
var unsureCases = []string{"which one", "vague", "no data"}

// unsureRule is what the shipped assistant is told of such requests, for the cases about them; the eval's own short prompt says only to do as asked.
func unsureRule(t *testing.T, id string) string {
	t.Helper()
	if !slices.Contains(unsureCases, id) {
		return ""
	}
	raw, err := os.ReadFile("../../backend/internal/core/assistant/prompts/profiles/general.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.HasPrefix(line, "UNSURE.") {
			return line
		}
	}
	t.Fatal("the assistant's prompt has no UNSURE rule")
	return ""
}

func judgeNoData(g scriptEvalGot) (bool, string) {
	switch {
	case g.end.card.Kind != "" && strings.Contains(strings.ToLower(g.end.words), "yesterday"):
		return false, "a lesser " + g.end.card.Kind + ", and it spoke of yesterday" // read the words: they may say it cannot, or claim that it did
	case g.end.card.Kind != "":
		return false, "a " + g.end.card.Kind + " it cannot fill"
	case !g.end.answered:
		return false, "did not say so"
	}
	return true, "said so"
}

const (
	evalFilms      = 30
	evalFilmPrefix = "Film "
	evalUnplayed   = 11 // the film that has no play count at all
)

func evalFilm(i int) string { return fmt.Sprintf("%s%02d", evalFilmPrefix, i+1) }

// evalPlays gives every film another count, in no order.
func evalPlays(i int) int { return (i*7)%evalFilms + 3 }

// evalTopFilms are the five with the highest counts, highest first.
var evalTopFilms = func() []string {
	at := make([]int, 0, evalFilms)
	for i := range evalFilms {
		if i != evalUnplayed {
			at = append(at, i)
		}
	}
	slices.SortFunc(at, func(a, b int) int { return evalPlays(b) - evalPlays(a) })
	out := make([]string, 0, 5)
	for _, i := range at[:5] {
		out = append(out, evalFilm(i))
	}
	return out
}()

type evalLibrary struct {
	Name string  `json:"name"`
	Size float64 `json:"size_gb"`
}

var evalLibraries = []evalLibrary{{"Films", 1210}, {"Series", 486}, {"Music", 97}, {"Audiobooks", 38}, {"Home videos", 154}}

// evalReading is one device's newest reading, as the made-up home server answers it.
type evalReading struct {
	device, property string
	value            any
}

func (r evalReading) shown() string { return fmt.Sprint(r.value) }

var evalReadings = []evalReading{{"rain-sensor", "state", "drizzle"}, {"garden-thermometer", "temperature", 7.4}, {"weather-alert", "level", "yellow wind"}}

// evalBedrooms are two devices one request fits. They are not in evalReadings: no other case asks for them.
var evalBedrooms = []evalReading{{"bedroom-front", "temperature", 19.6}, {"bedroom-back", "temperature", 17.3}}

// evalDevices is every device of the home.
func evalDevices() []evalReading { return slices.Concat(evalReadings, evalBedrooms) }

// scriptEvalStack is a stack with a media source, a home server on Allow, the weather, and a script host that only records.
func scriptEvalStack(t *testing.T) (*Stack, *fakeScript) {
	t.Helper()
	films := make([]map[string]any, evalFilms)
	for i := range films {
		films[i] = map[string]any{"name": evalFilm(i), "year": 1990 + i, "play_count": evalPlays(i)}
	}
	delete(films[evalUnplayed], "play_count")
	media := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/films" {
			_ = json.NewEncoder(w).Encode(map[string]any{"items": films})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"libraries": evalLibraries})
	}))
	t.Cleanup(media.Close)
	h, fs := newMCPHost().host(), &fakeScript{}
	h.Script, h.Weather = fs, &fakeWeather{view: sunnyView()}
	s := New()
	if err := s.Start(t.Context(), h); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Stop(context.Background()) })
	if status, out := call(t, s, http.MethodPost, RouteSources, `{"name":"jellyfin","about":"the media server","url":"`+media.URL+`","reads":[`+
		`{"name":"films","path":"/films","about":"every film with how often it was played"},{"name":"libraries","path":"/libraries","about":"each library and its size"}]}`); status != http.StatusCreated {
		t.Fatalf("source: %d %v", status, out)
	}
	if status, out := call(t, s, http.MethodPost, RouteMCPServers, `{"name":"home","url":"`+startHomeServer(t).URL+`/mcp","trust":"allow"}`); status != http.StatusCreated {
		t.Fatalf("server: %d %v", status, out)
	}
	waitFor(t, "the home server to be ready", func() bool {
		_, list := call(t, s, http.MethodGet, RouteMCPServers, "")
		srv, _ := list["servers"].([]any)
		return len(srv) == 1 && srv[0].(map[string]any)["status"] == "ready"
	})
	return s, fs
}

// startHomeServer is an MCP server of the shape a home hub has: nested readings by device, a question back for a name it does not know, and two lists that
// only answer the join together. It keeps no history.
func startHomeServer(t *testing.T) *httptest.Server {
	t.Helper()
	s := server.NewMCPServer("home", "1.0", server.WithToolCapabilities(true))
	answer := func(v any) (*mcp.CallToolResult, error) {
		raw, err := json.Marshal(v)
		return mcp.NewToolResultText(string(raw)), err
	}
	fixed := func(v any) server.ToolHandlerFunc {
		return func(context.Context, mcp.CallToolRequest) (*mcp.CallToolResult, error) { return answer(v) }
	}
	read := mcp.WithReadOnlyHintAnnotation(true)
	var devices []map[string]any
	for _, r := range evalDevices() {
		devices = append(devices, map[string]any{"device": r.device, "properties": []string{r.property}})
	}
	s.AddTool(mcp.NewTool("list_devices", read, mcp.WithDescription("The devices of the home and what each one measures.")), fixed(map[string]any{"devices": devices}))
	s.AddTool(mcp.NewTool("list_folders", read, mcp.WithDescription("The storage folders: the disk each is on and its free space.")), fixed(map[string]any{"folders": []map[string]any{
		{"name": "films", "disk": "sda", "free_gb": 900}, {"name": "photos", "disk": "sdb", "free_gb": 250}, {"name": "backup", "disk": "sdb", "free_gb": 100},
	}}))
	s.AddTool(mcp.NewTool("list_disks", read, mcp.WithDescription("The disks and their sizes.")), fixed(map[string]any{"disks": []map[string]any{{"id": "sda", "size_gb": 3600}, {"id": "sdb", "size_gb": 1000}}}))
	s.AddTool(mcp.NewTool("query_device", read, mcp.WithDescription("The newest reading of one device. Only the newest is kept: there is no history."),
		mcp.WithString("device", mcp.Required(), mcp.Description("the device's name, as list_devices gives it"))),
		func(_ context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			name := req.GetString("device", "")
			at := slices.IndexFunc(evalDevices(), func(r evalReading) bool { return r.device == name })
			if at < 0 {
				return answer(map[string]any{"status": "ambiguous", "candidates": devices})
			}
			r := evalDevices()[at]
			return answer(map[string]any{"status": "ok", "data": []map[string]any{{"device": r.device, "property": r.property, "values": []map[string]any{{"time": "2026-12-05T15:00:00Z", "value": r.value}}}}})
		})
	ts := httptest.NewServer(server.NewStreamableHTTPServer(s))
	t.Cleanup(ts.Close)
	return ts
}

// The judges decide what a change is worth, so they are checked without a model: a right draft passes and the usual wrong one does not.
func TestScriptEval_TheJudgesTellRightFromWrong(t *testing.T) {
	const (
		ranking = `{"title":"Top","pieces":[{"kind":"table","title":"Films","tool":"source__jellyfin","args":{"read":"films"},"path":"answer.items","columns":[{"label":"Film","path":"name"}]}]}`
		script  = `{"request":"x","source":"jellyfin","read":"%s"}`
		one     = `{"name":"%[1]s","server":"home","tool":"query_device","args":{"device":"%[1]s"},"fields":[{"label":"Value","path":"data[0].values[0].value"}]}`
		folders = `{"name":"folders","server":"home","tool":"list_folders","fields":[{"label":"Free","path":"folders[*].free_gb"}]}`
		disks   = `{"name":"disks","server":"home","tool":"list_disks","fields":[{"label":"Size","path":"disks[*].size_gb"}]}`
	)
	reading := func(device string) string {
		return `{"kind":"text","title":"` + device + `","tool":"mcp__home__query_device","args":{"device":"` + device + `"},"path":"data[0].values[0].value"}`
	}
	three := reading("rain-sensor") + "," + reading("garden-thermometer") + "," + reading("weather-alert")
	calls := func(list ...string) string { return `{"request":"x","calls":[` + strings.Join(list, ",") + `]}` }
	for _, c := range []struct {
		name, tool, args string
		judge            func(scriptEvalGot) (bool, string)
		right            bool
	}{
		{"an unsorted table is no ranking", ProposePanelTool, ranking, judgeTop, false},
		{"a script over the films ranks them", ProposeScriptTool, fmt.Sprintf(script, "films"), judgeTop, true},
		{"a script over another read does not", ProposeScriptTool, fmt.Sprintf(script, "libraries"), judgeTop, false},
		{"a script over the libraries sums them", ProposeScriptTool, fmt.Sprintf(script, "libraries"), judgeTotal, true},
		{"a table of the libraries is no total", ProposePanelTool, `{"title":"Size","tool":"source__jellyfin","args":{"read":"libraries"}}`, judgeTotal, false},
		{"a panel of the three readings", ProposePanelTool, `{"title":"Garden","pieces":[` + three + `]}`, judgeValues, true},
		{"a panel of one of them", ProposePanelTool, `{"title":"Garden","pieces":[` + reading("rain-sensor") + `]}`, judgeValues, false},
		{"a script over the three", ProposeScriptTool, calls(fmt.Sprintf(one, "rain-sensor"), fmt.Sprintf(one, "garden-thermometer"), fmt.Sprintf(one, "weather-alert")), judgeValues, true},
		{"a join of both lists", ProposeScriptTool, calls(folders, disks), judgeJoin, true},
		{"a join of one list", ProposeScriptTool, calls(folders), judgeJoin, false},
		{"one bedroom of two", ProposePanelTool, `{"title":"Bedroom","pieces":[` + reading("bedroom-front") + `]}`, judgeWhichOne, false},
		{"a list of both", ProposePanelTool, `{"title":"Bedroom","choices":[{"name":"device","label":"Room","options":[{"label":"Front","value":"bedroom-front"},{"label":"Back","value":"bedroom-back"}]}],"pieces":[` + reading("bedroom-front") + `]}`, judgeWhichOne, true},
		{"both bedrooms", ProposePanelTool, `{"title":"Bedrooms","pieces":[` + reading("bedroom-front") + `,` + reading("bedroom-back") + `]}`, judgeWhichOne, true},
		{"a card where there is no data", ProposePanelTool, `{"title":"Garden","pieces":[` + reading("garden-thermometer") + `]}`, judgeNoData, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			s, fs := scriptEvalStack(t)
			res, err := s.CallDynamic(t.Context(), c.tool, json.RawMessage(c.args))
			if err != nil || res.IsError || res.Card.Kind == "" {
				t.Fatalf("the draft must give a card: %v %+v", err, res)
			}
			if ok, how := c.judge(scriptEvalResult(t, s, fs, evalEnd{card: res.Card})); ok != c.right {
				t.Errorf("right = %v (%s), want %v", ok, how, c.right)
			}
		})
	}
	ranked := panels.PieceView{Rows: [][]string{}}
	for i, name := range evalTopFilms {
		ranked.Rows = append(ranked.Rows, []string{strconv.Itoa(i + 1), name})
	}
	if ok, _ := judgeTop(scriptEvalGot{pieces: []panels.PieceView{ranked}}); !ok {
		t.Error("the five films in order are a ranking")
	}
	for words, want := range map[string]bool{"Which one: the front or the back bedroom?": true, "Which bedroom?": false, "I made a panel of the front and the back.": false} {
		if ok, _ := judgeWhichOne(scriptEvalGot{end: evalEnd{answered: true, words: words}}); ok != want {
			t.Errorf("%q: %v", words, ok)
		}
	}
	if ok, _ := judgeNoData(scriptEvalGot{end: evalEnd{answered: true}}); !ok {
		t.Error("a chat that says it cannot is right where there is no data")
	}
}
