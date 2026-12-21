package agents

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"llm-proxy-stacks/agents/panels"
	"llm-proxy-stacks/sdk"
)

func drawn(t *testing.T, output string) (panels.Panel, string) {
	t.Helper()
	return scriptPanel(savedScript{ID: "top_played", Title: "Top played"}, json.RawMessage(output))
}

func TestScriptPanel_AListOfRecordsIsATableWithTheKeysInTheOrderTheScriptWroteThem(t *testing.T) {
	p, why := drawn(t, `[{"title":"A","year":2001,"play_count":5,"extra":{"x":1}},{"title":"B","year":1999,"play_count":3}]`)
	if why != "" || len(p.Pieces) != 1 {
		t.Fatalf("%q %+v", why, p)
	}
	pc := p.Pieces[0]
	var got []string
	for _, c := range pc.Columns {
		got = append(got, c.Label+"="+c.Path)
	}
	if pc.Kind != panels.KindTable || pc.Tool != "script_top_played" || pc.Path != "" || strings.Join(got, ",") != "Title=title,Year=year,Play count=play_count" {
		t.Errorf("%+v %v (a nested value is no column)", pc, got)
	}
	if p.Title != "Top played" {
		t.Errorf("the panel is named as the script: %q", p.Title)
	}
}

func TestScriptPanel_EachShapeGetsTheFittingPiece(t *testing.T) {
	cases := []struct {
		name, output string
		kind         panels.Kind
		pieces       int
	}{
		{"a list of words", `["a","b"]`, panels.KindList, 1},
		{"a list of numbers", `[1,2]`, panels.KindList, 1},
		{"a number", `42`, panels.KindNumber, 1},
		{"a text", `"hello"`, panels.KindText, 1},
		{"a record of scalars", `{"total":3,"name":"x","nested":{"a":1}}`, panels.KindNumber, 3},
	}
	for _, c := range cases {
		p, why := drawn(t, c.output)
		if why != "" || len(p.Pieces) != c.pieces || p.Pieces[0].Kind != c.kind {
			t.Errorf("%s: %q %+v", c.name, why, p.Pieces)
		}
	}
}

func TestScriptPanel_ARecordGetsOnePiecePerScalarKeyAndAtMostTheLimit(t *testing.T) {
	p, _ := drawn(t, `{"a":1,"b":"two","c":true,"d":4,"e":5,"f":6,"g":7,"h":8,"i":9,"j":10}`)
	if len(p.Pieces) != panels.MaxPieces {
		t.Fatalf("%d pieces", len(p.Pieces))
	}
	if p.Pieces[0].Path != "a" || p.Pieces[0].Kind != panels.KindNumber || p.Pieces[1].Path != "b" || p.Pieces[1].Kind != panels.KindText || p.Pieces[2].Kind != panels.KindText {
		t.Errorf("%+v", p.Pieces[:3])
	}
}

func TestScriptPanel_AnAnswerWithNothingToDrawSaysWhy(t *testing.T) {
	for _, output := range []string{`[]`, `{}`, `null`, `{"a":{"b":[1]}}`, `[[1],[2]]`, `[{"a":{"b":1}}]`, `not json`, ``, `[{"a.b":1,"c[0]":2}]`} {
		if _, why := drawn(t, output); why == "" {
			t.Errorf("%q should not make a panel", output)
		}
	}
}

func TestScriptPanel_TheReasonNamesWhatIsWrongWithTheAnswerAndHoldsNoKeyOrValue(t *testing.T) {
	cases := []struct{ output, want string }{
		{`null`, whyNull},
		{`[]`, whyEmpty},
		{`{}`, whyAllEmpty},
		{`{"garden_secret_key":null,"b":{},"c":[]}`, whyAllEmpty},
		{`[[1],[2]]`, whyNothingFound},
		{`{"a":{"b":[1]}}`, whyNothingFound},
		{`not json`, whyNotJSON},
	}
	for _, c := range cases {
		_, why := drawn(t, c.output)
		if why != c.want {
			t.Errorf("%q: got %q, want %q", c.output, why, c.want)
		}
		if strings.Contains(why, "garden_secret_key") {
			t.Errorf("a key of the owner's data is in the reason: %q", why)
		}
		if got := ScriptAnswerProblem(json.RawMessage(c.output)); got != why {
			t.Errorf("the build and the panel step must agree: %q vs %q", got, why)
		}
	}
	if ScriptAnswerProblem(json.RawMessage(`[1,2]`)) != "" {
		t.Error("a drawable answer has no problem")
	}
}

func TestScriptPanel_ARecordOfRecordsGetsAPiecePerPlainKeyOfEachAtItsDottedPath(t *testing.T) {
	p, why := drawn(t, `{"garden_temperature":{"status":"ok","level_bytes":5},"attic_leak":null,"weather":{"enabled":true,"nested":{"x":1}}}`)
	if why != "" {
		t.Fatal(why)
	}
	var got []string
	for _, pc := range p.Pieces {
		got = append(got, pc.Title+"="+pc.Path+":"+string(pc.Kind)+":"+pc.Unit)
	}
	want := "Garden temperature · Status=garden_temperature.status:text:,Garden temperature · Level=garden_temperature.level_bytes:number:bytes,Weather · Enabled=weather.enabled:text:"
	if strings.Join(got, ",") != want {
		t.Errorf("got  %v\nwant %s (a null entry and a record inside a record are left out)", got, want)
	}
}

func TestScriptPanel_ATrueOrFalseAloneIsAText(t *testing.T) {
	if p, why := drawn(t, `true`); why != "" || p.Pieces[0].Kind != panels.KindText {
		t.Errorf("%q %+v", why, p.Pieces)
	}
}

func TestScriptPanel_ARecordOfRecordsKeepsToThePieceLimit(t *testing.T) {
	p, _ := drawn(t, `{"a":{"x":1,"y":2,"z":3,"w":4,"v":5},"b":{"x":1,"y":2,"z":3,"w":4,"v":5}}`)
	if len(p.Pieces) != panels.MaxPieces {
		t.Errorf("%d pieces, the limit is %d", len(p.Pieces), panels.MaxPieces)
	}
}

func TestScriptsPanel_ARecordOfRecordsMakesAPanelThatResolvesAtTheDottedPaths(t *testing.T) {
	s, status, out := panelFor(t, `{"garden_temperature":{"status":"ok","enabled":true},"attic_leak":null}`)
	if status != http.StatusOK {
		t.Fatalf("%d %v", status, out)
	}
	body, _ := json.Marshal(out)
	var d panelDraft
	if err := json.Unmarshal(body, &d); err != nil || len(d.Pieces) != 2 {
		t.Fatalf("%v %+v", err, d)
	}
	if failures := panels.Check(t.Context(), d.Panel, stackCaller{s: s}, s.now()); len(failures) != 0 {
		t.Fatalf("the panel must resolve on the script's answer: %+v", failures)
	}
}

func TestScriptsPanel_AnAnswerOfOnlyNullsSaysTheScriptFoundNothing(t *testing.T) {
	_, status, out := panelFor(t, `{"garden_temperature":null,"attic_leak":null}`)
	if status != http.StatusUnprocessableEntity || out["error"] != whyAllEmpty {
		t.Errorf("%d %v", status, out)
	}
}

func TestScriptPanel_AKeyThePathGrammarCannotNameIsLeftOut(t *testing.T) {
	p, why := drawn(t, `[{"a.b":1,"ok":2}]`)
	if why != "" || len(p.Pieces[0].Columns) != 1 || p.Pieces[0].Columns[0].Path != "ok" {
		t.Errorf("%q %+v", why, p.Pieces)
	}
}

// panelFor saves the script with the fake's output and asks for its panel.
func panelFor(t *testing.T, output string) (*Stack, int, map[string]any) {
	t.Helper()
	s, _, fs := startedWithScript(t)
	fs.output = output
	if status, out := saveScript(t, s); status != http.StatusCreated {
		t.Fatalf("save: %d %v", status, out)
	}
	status, out := call(t, s, http.MethodPost, RouteScriptsPanel, `{"id":"sum_of_values"}`)
	return s, status, out
}

func TestScriptsPanel_RunsTheSavedScriptOnceAndDraftsAPanelThatResolvesOnItsAnswer(t *testing.T) {
	s, status, out := panelFor(t, `[{"title":"A","year":2001,"play_count":5},{"title":"B","year":1999,"play_count":3}]`)
	if status != http.StatusOK {
		t.Fatalf("%d %v", status, out)
	}
	body, _ := json.Marshal(out)
	var d panelDraft
	if err := json.Unmarshal(body, &d); err != nil || len(d.Pieces) != 1 || d.Pieces[0].Tool != "script_sum_of_values" || d.ID == "" {
		t.Fatalf("%v %+v", err, d)
	}
	// The gate: the panel's own read path (the same caller a saved panel and the preview use) reaches the script and draws the rows.
	failures := panels.Check(t.Context(), d.Panel, stackCaller{s: s}, s.now())
	if len(failures) != 0 {
		t.Fatalf("a panel on a script must resolve: %+v", failures)
	}
	view := panels.Resolve(t.Context(), d.Panel, stackCaller{s: s}, s.now())
	if len(view.Pieces) != 1 || view.Pieces[0].Problem != "" || len(view.Pieces[0].Rows) != 2 || view.Pieces[0].Rows[0][0] != "A" {
		t.Errorf("%+v", view.Pieces)
	}
}

func TestScriptsPanel_RefusalsAreNamed(t *testing.T) {
	s, _, fs := startedWithScript(t)
	if status, _ := call(t, s, http.MethodPost, RouteScriptsPanel, `{"id":"nope"}`); status != http.StatusNotFound {
		t.Errorf("an unknown script: %d", status)
	}
	if status, _ := call(t, s, http.MethodPost, RouteScriptsPanel, `{}`); status != http.StatusBadRequest {
		t.Errorf("no id: %d", status)
	}
	fs.output = `[]`
	if status, _ := saveScript(t, s); status != http.StatusCreated {
		t.Fatal("save")
	}
	if status, out := call(t, s, http.MethodPost, RouteScriptsPanel, `{"id":"sum_of_values"}`); status != http.StatusUnprocessableEntity || out["error"] == "" {
		t.Errorf("an answer with nothing to draw: %d %v", status, out)
	}
	fs.runErr = stacksdk.Errorf(stacksdk.CodeUnavailable, "busy")
	if status, _ := call(t, s, http.MethodPost, RouteScriptsPanel, `{"id":"sum_of_values"}`); status != http.StatusServiceUnavailable {
		t.Errorf("a busy host is a retry, not a broken script: %d", status)
	}
	fs.runErr = stacksdk.Errorf(stacksdk.CodeInvalid, "bad")
	if status, _ := call(t, s, http.MethodPost, RouteScriptsPanel, `{"id":"sum_of_values"}`); status != http.StatusUnprocessableEntity {
		t.Errorf("a script that fails: %d", status)
	}
}

func TestScriptsPanel_TheDraftIsSavedAsItIsAndThenDrawsTheScriptsRows(t *testing.T) {
	s, status, out := panelFor(t, `[{"title":"A","year":2001,"play_count":5},{"title":"B","year":1999,"play_count":3}]`)
	if status != http.StatusOK {
		t.Fatalf("%d %v", status, out)
	}
	body, _ := json.Marshal(out)
	// What the owner's Add sends is the draft as the card holds it (the step-up is the host's, in front of this).
	if status, saved := call(t, s, http.MethodPost, RoutePanels, string(body)); status != http.StatusCreated {
		t.Fatalf("the draft must save as it is: %d %v", status, saved)
	}
	status, view := call(t, s, http.MethodGet, RoutePanelData+"?id="+out["id"].(string), "")
	if status != http.StatusOK {
		t.Fatalf("%d %v", status, view)
	}
	raw, _ := json.Marshal(view)
	var v panels.View
	if err := json.Unmarshal(raw, &v); err != nil || len(v.Pieces) != 1 || v.Pieces[0].Problem != "" || len(v.Pieces[0].Rows) != 2 || v.Pieces[0].Rows[1][0] != "B" {
		t.Errorf("%v %s", err, raw)
	}
}

func TestScriptPanel_ASizeOrDurationKeyIsDrawnWithTheSharedUnitFormatter(t *testing.T) {
	p, why := drawn(t, `[{"name":"Main database","size_bytes":903300000},{"name":"Log files","size_bytes":884528}]`)
	if why != "" || len(p.Pieces) != 1 {
		t.Fatalf("%q %+v", why, p)
	}
	cols := p.Pieces[0].Columns
	if len(cols) != 2 || cols[1].Label != "Size" || cols[1].Unit != "bytes" || cols[0].Unit != "" {
		t.Errorf("%+v", cols)
	}
	r, why := drawn(t, `{"total_seconds":5340,"count":3}`)
	if why != "" || len(r.Pieces) != 2 || r.Pieces[0].Unit != "seconds" || r.Pieces[1].Unit != "" {
		t.Errorf("%q %+v", why, r.Pieces)
	}
}

// A script may wrap its list in a record next to other keys; the list is still the table, headed by its own key's name.
func TestScriptPanel_AListUnderARecordKeyIsATableAtThatKey(t *testing.T) {
	p, why := drawn(t, `{"stacks":[{"Name":"web","State":"active"},{"Name":"db","State":"error"}],"total":2}`)
	if why != "" || len(p.Pieces) != 2 {
		t.Fatalf("%q %+v", why, p.Pieces)
	}
	tb := p.Pieces[0]
	var cols []string
	for _, c := range tb.Columns {
		cols = append(cols, c.Label+"="+c.Path)
	}
	if tb.Kind != panels.KindTable || tb.Path != "stacks" || tb.Title != "Stacks" || strings.Join(cols, ",") != "Name=Name,State=State" {
		t.Errorf("%+v %v", tb, cols)
	}
	if p.Pieces[1].Kind != panels.KindNumber || p.Pieces[1].Path != "total" {
		t.Errorf("a plain key beside the list still gets its piece: %+v", p.Pieces[1])
	}
}

func TestScriptPanel_AListOfWordsUnderARecordKeyIsAListAndAnEmptyOneIsLeftOut(t *testing.T) {
	p, why := drawn(t, `{"names":["a","b"],"none":[]}`)
	if why != "" || len(p.Pieces) != 1 || p.Pieces[0].Kind != panels.KindList || p.Pieces[0].Path != "names" {
		t.Errorf("%q %+v", why, p.Pieces)
	}
}

// A list whose records share some keys is one table, with a column for every key any record carries, in the order first written, so each record's
// own values are drawn.
func TestScriptPanel_ATableHasAColumnForEveryKeyAnyRecordCarries(t *testing.T) {
	p, why := drawn(t, `[{"name":"a","up":true},{"name":"b","temperature":4.5},{"name":"c","status":"ok"}]`)
	if why != "" || len(p.Pieces) != 1 {
		t.Fatalf("%q %+v", why, p)
	}
	var got []string
	for _, c := range p.Pieces[0].Columns {
		got = append(got, c.Path)
	}
	if want := "name,up,temperature,status"; strings.Join(got, ",") != want {
		t.Errorf("columns %v, want %s", got, want)
	}
}

// Records that share no key are one answer per thing asked for, not rows of one kind: they are drawn as one record of header and value pairs, each
// value read at its record's position ("[1].temperature"), not as a table of dashes.
func TestScriptPanel_RecordsThatShareNoKeyAreOneRecordOfPairs(t *testing.T) {
	p, why := drawn(t, `[{"water_leak":false,"tamper":false},{"temperature":4.5},{"status":"ok","warnings":"none"}]`)
	if why != "" {
		t.Fatalf("%q", why)
	}
	var got []string
	for _, pc := range p.Pieces {
		if pc.Kind == panels.KindTable {
			t.Fatalf("a table: %+v", pc)
		}
		got = append(got, pc.Title+"="+pc.Path)
	}
	want := "Water leak=[0].water_leak,Tamper=[0].tamper,Temperature=[1].temperature,Status=[2].status,Warnings=[2].warnings"
	if strings.Join(got, ",") != want {
		t.Errorf("pieces %v, want %s", got, want)
	}
	if p.Pieces[2].Kind != panels.KindNumber {
		t.Errorf("a number stays a number: %+v", p.Pieces[2])
	}
}

// Records that share no key but carry more between them than a panel may hold keep the first ones written; the rest are left out, never an error.
func TestScriptPanel_PairsFromSeparateRecordsStopAtThePieceLimit(t *testing.T) {
	p, why := drawn(t, `[{"a":1,"b":2,"c":3,"d":4,"e":5},{"f":6,"g":7,"h":8,"i":9,"j":10}]`)
	if why != "" || len(p.Pieces) != panels.MaxPieces || p.Pieces[len(p.Pieces)-1].Path != "[1].h" {
		t.Errorf("%q %d pieces %+v", why, len(p.Pieces), p.Pieces)
	}
}

func TestCutRunes_ShortensInWholeWordsAndLeavesNoLooseEnd(t *testing.T) {
	for in, want := range map[string]string{
		"Garden and attic": "Garden and attic",
		"List all info from: attic room rain sensor (water_leak, battery)":                   "List all info from: attic room rain sensor",
		"List garden temperature, attic rain sensor status, and weather alert status":        "List garden temperature, attic rain sensor",
		"Rank the top five played movies by count and of the year":                           "Rank the top five played movies by count",
		"Pneumonoultramicroscopicsilicovolcanoconiosispneumonoultramicroscopic":              "Pneumonoultramicroscopicsilicovolcanoconiosispne",
		"----------------------------------------------------------------------------------": strings.Repeat("-", 48),
	} {
		if got := cutRunes(in, 48); got != want {
			t.Errorf("%q\n got %q\nwant %q", in, got, want)
		}
	}
}
