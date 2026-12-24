package agents

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"llm-proxy-stacks/agents/panels"
)

// drafted is the panel of a proposed card, and that nothing but a panel's own fields went into it.
func drafted(t *testing.T, s *Stack, args string) (panels.Panel, string) {
	t.Helper()
	res, err := s.CallDynamic(t.Context(), ProposePanelTool, json.RawMessage(args))
	if err != nil || res.IsError || res.Card.Kind != PanelCardKind {
		t.Fatalf("%s\n  -> %v %+v", args, err, res)
	}
	var raw map[string]any
	var p panels.Panel
	if json.Unmarshal(res.Card.Data, &raw) != nil || json.Unmarshal(res.Card.Data, &p) != nil {
		t.Fatalf("card: %s", res.Card.Data)
	}
	for _, k := range []string{"tool", "args", "show", "sort", "top", "total"} {
		if _, has := raw[k]; has {
			t.Errorf("%q is how a draft is written, not part of a saved panel: %s", k, res.Card.Data)
		}
	}
	return p, res.Text
}

func pieceTitles(p panels.Panel) string {
	var out []string
	for _, pc := range p.Pieces {
		out = append(out, pc.Title)
	}
	return strings.Join(out, ", ")
}

// A title and a tool is a whole draft, and so is a piece that names a tool and holds typed readings: that one used to be drawn as the answer's JSON.
func TestProposePanel_ATitleAndAToolIsEnough(t *testing.T) {
	s := panelEvalStack(t)
	for _, args := range []string{
		`{"title":"Today's weather","tool":"weather"}`,
		`{"title":"Today's weather","tool":"weather","args":{"hours":8},"pieces":[]}`,
		`{"title":"Today's weather","pieces":[{"kind":"text","title":"Hourly","tool":"weather","value":"Cloudy throughout the day."}]}`,
	} {
		p, _ := drafted(t, s, args)
		if got := pieceTitles(p); got != "Conditions, Temperature now, Rain chance now, Today high, Today low, Next hours: temperature, Next hours" {
			t.Errorf("%s gave %s", args, got)
		}
	}
	p, _ := drafted(t, s, `{"title":"This computer","tool":"machine","show":["CPU percent","memory_percent"]}`)
	if got := pieceTitles(p); got != "CPU, Memory" || p.Pieces[0].Unit != "%" {
		t.Errorf("only what was asked for, with its unit: %s %+v", got, p.Pieces)
	}
	p, _ = drafted(t, s, `{"title":"Library","tool":"source__jellyfin","args":{"read":"counts"}}`)
	if got := pieceTitles(p); got != "Episode count, Movie count, Series count" {
		t.Errorf("a source's values: %s", got)
	}
}

// The calls of conv_20261223150830: readings typed into the pieces, no tool anywhere. The first refusal must say all of it and end with the call that works.
func TestProposePanel_TypedReadingsAreRefusedWithTheCallThatWorks(t *testing.T) {
	s := panelEvalStack(t)
	for _, args := range []string{
		`{"title":"Weather","pieces":[{"kind":"text","label":"Summary","path":"summary","value":"Cloudy."},{"kind":"table","label":"Hourly forecast","path":"hourly","value":[{"time":"16:00"}]}]}`,
		`{"title":"Weather","pieces":[{"kind":"text","label":"Summary","path":"summary","value":"Cloudy."},{"kind":"table","label":"Hourly forecast","path":"hourly","value":"[]","unit":"table"}],"actions":[]}`,
	} {
		res, err := s.CallDynamic(t.Context(), ProposePanelTool, json.RawMessage(args))
		if err != nil || !res.IsError {
			t.Fatalf("%v %+v", err, res)
		}
		for _, want := range []string{"readings", "leave pieces out and pass title and tool", "Tools: machine, weather, source__jellyfin"} {
			if !strings.Contains(res.Text, want) {
				t.Errorf("%q does not say %q", res.Text, want)
			}
		}
		if strings.Contains(res.Text, "needs a title") {
			t.Errorf("a title can be taken from the label: %s", res.Text)
		}
	}
}

func TestProposePanel_WhatShowNamesAndTheAnswerLacksIsSaid(t *testing.T) {
	s := panelEvalStack(t)
	if _, text := drafted(t, s, `{"title":"T","tool":"machine","show":["cpu_percent","fan speed"]}`); !strings.Contains(text, "left out: fan speed") {
		t.Errorf("the model must be able to tell the owner: %s", text)
	}
	// A small model names piece kinds here; refusing that ended real chats with no card (2026-12-23).
	p, text := drafted(t, s, `{"title":"T","tool":"machine","show":["text","table"]}`)
	if len(p.Pieces) != 5 || !strings.Contains(text, "none of text, table") || !strings.Contains(text, "cpu_percent") {
		t.Errorf("nothing it named is there: all of the answer is shown, and it says so: %d pieces, %s", len(p.Pieces), text)
	}
}

// The simple form reads a tool before the whole draft is checked, so what may be read is checked before that.
func TestProposePanel_TheSimpleFormReadsOnlyWhatAPanelMay(t *testing.T) {
	s := panelEvalStack(t)
	for _, tool := range []string{"fetch_url", "execute_terminal_command", "source__gone"} {
		res, err := s.CallDynamic(t.Context(), ProposePanelTool, json.RawMessage(`{"title":"T","tool":"`+tool+`"}`))
		if err != nil || !res.IsError || !strings.Contains(res.Text, "is not something a panel can read") {
			t.Errorf("%s: %v %+v", tool, err, res)
		}
	}
	res, _ := s.CallDynamic(t.Context(), ProposePanelTool, json.RawMessage(`{"title":"T","tool":"source__jellyfin","args":{"read":"films"}}`))
	if !res.IsError || !strings.Contains(res.Text, "counts") {
		t.Errorf("a read the source does not have is answered with the ones it has: %+v", res)
	}
}

func TestProposeBoard_PanelsMayBeATitleAndATool(t *testing.T) {
	s := panelEvalStack(t)
	res, err := s.CallDynamic(t.Context(), ProposeBoardTool, json.RawMessage(
		`{"title":"Home","sections":[{"title":"Outside","panels":[{"title":"Weather","tool":"weather"}]},{"panels":[{"title":"Computer","tool":"machine","show":["cpu_percent"]}]}]}`))
	if err != nil || res.IsError || res.Card.Kind != BoardCardKind {
		t.Fatalf("%v %+v", err, res)
	}
	if strings.Contains(string(res.Card.Data), `"show"`) || !strings.Contains(string(res.Card.Data), "Next hours: temperature") {
		t.Errorf("card: %s", res.Card.Data)
	}
}

// The board LFM2.5 24B wrote in the evaluation of 2026-12-23: no panel had a title, though each piece or tool gives one, and one panel was empty.
func TestProposeBoard_APanelWithoutATitleIsNamedByItsPieceOrTool(t *testing.T) {
	s := panelEvalStack(t)
	res, err := s.CallDynamic(t.Context(), ProposeBoardTool, json.RawMessage(
		`{"title":"Home","sections":[{"panels":[{"pieces":[{"kind":"text","title":"Weather (today)","tool":"weather"}]},{"panels":[]}]},{"panels":[{"tool":"machine"}]}]}`))
	if err != nil || res.IsError {
		t.Fatalf("%v %+v", err, res)
	}
	var d boardDraft
	if err := json.Unmarshal(res.Card.Data, &d); err != nil {
		t.Fatal(err)
	}
	if len(d.Sections[0].Panels) != 1 || d.Sections[0].Panels[0].Title != "Weather (today)" || d.Sections[1].Panels[0].Title != "Machine" {
		t.Errorf("card: %s", res.Card.Data)
	}
}

// Weather makes 7 pieces and a panel holds 8: the memory asked for beside it was cut off.
func TestProposePanel_TwoToolsShareTheRoom(t *testing.T) {
	s := panelEvalStack(t)
	p, text := drafted(t, s, `{"title":"Both","pieces":[{"kind":"text","tool":"weather"},{"kind":"text","tool":"machine"}]}`)
	got := pieceTitles(p)
	if len(p.Pieces) != panels.MaxPieces || !strings.Contains(got, "CPU") || !strings.Contains(got, "Memory") || !strings.Contains(got, "Temperature now") {
		t.Errorf("pieces: %s", got)
	}
	if !strings.Contains(text, "Only 8 of 12 pieces fit") {
		t.Errorf("text: %s", text)
	}
}

// LFM2.5 24B asked for {"read":"cpu"} and {"read":"memory"} of a tool without arguments (evaluation of 2026-12-23): one answer, so shown once.
func TestProposePanel_InventedArgumentsDoNotDoubleTheMachine(t *testing.T) {
	s := panelEvalStack(t)
	p, _ := drafted(t, s, `{"title":"M","pieces":[{"kind":"number","title":"CPU","tool":"machine","args":{"read":"cpu"}},{"kind":"number","title":"Memory","tool":"machine","args":{"read":"memory"}}]}`)
	if got := pieceTitles(p); len(p.Pieces) != 5 || strings.Count(got, "CPU") != 1 {
		t.Errorf("pieces: %s", got)
	}
}

// What the simple form drafts is saved by the same route as any other panel.
func TestProposePanel_TheSimpleFormsCardCanBeSaved(t *testing.T) {
	s := panelEvalStack(t)
	for _, tool := range []string{"weather", "machine"} {
		p, _ := drafted(t, s, `{"title":"`+tool+`","tool":"`+tool+`"}`)
		body, _ := json.Marshal(p)
		if status, out := call(t, s, http.MethodPost, RoutePanels, string(body)); status != http.StatusCreated {
			t.Errorf("%s: %d %v", tool, status, out)
		}
	}
}

// rankStack has the media server and the home server of the script eval: 30 films, one never played, and five libraries.
func rankStack(t *testing.T) *Stack {
	t.Helper()
	s, _ := scriptEvalStack(t)
	return s
}

func shownPieces(t *testing.T, s *Stack, p panels.Panel) []panels.PieceView {
	t.Helper()
	return panels.Resolve(t.Context(), p, stackCaller{s: s, card: true}, time.Now()).Pieces
}

func TestProposePanel_RanksAndTotalsWithoutAScript(t *testing.T) {
	s := rankStack(t)
	for _, args := range []string{
		`{"title":"Top films","tool":"source__jellyfin","args":{"read":"films"},"sort":"-play_count","top":5}`,
		`{"title":"Top films","tool":"source__jellyfin","args":{"read":"films"},"show":["name","play count"],"sort":"-play count","top":"5"}`,
		`{"title":"Top films","tool":"source__jellyfin","args":{"read":"films"},"pieces":[{"kind":"table"}],"sort":"-play_count","top":5}`,
		`{"title":"Top films","pieces":[{"kind":"table","tool":"source__jellyfin","args":{"read":"films"},"path":"answer.items","sort":"-play_count","top":5}]}`,
		`{"title":"Top films","sort":"-play_count","top":5,"pieces":[{"kind":"list","label":"name","value":"play_count","tool":"source__jellyfin","args":{"read":"films"},"path":"answer.items"}]}`,
		`{"title":"Top films","sort":"-play_count","top":5,"pieces":[{"kind":"chart","x":"name","columns":[{"label":"Plays","path":"play_count"}],"tool":"source__jellyfin","args":{"read":"films"},"path":"answer.items"}]}`,
	} {
		p, _ := drafted(t, s, args)
		if ok, how := judgeTop(scriptEvalGot{pieces: shownPieces(t, s, p)}); !ok || len(p.Pieces) != 1 {
			t.Errorf("%s\n%s %+v", args, how, p.Pieces)
		}
	}
	for _, args := range []string{
		`{"title":"Library","tool":"source__jellyfin","args":{"read":"libraries"},"total":"sum"}`,
		`{"title":"Library","tool":"source__jellyfin","args":{"read":"libraries"},"show":["size_gb"],"total":"sum"}`,
		`{"title":"Library","pieces":[{"kind":"number","tool":"source__jellyfin","args":{"read":"libraries"},"total":"sum","value":"size_gb"}]}`,
		`{"title":"Library","pieces":[{"kind":"number","tool":"source__jellyfin","args":{"read":"libraries"},"total":"sum","path":"answer.libraries","value":"size_gb"}]}`,
		`{"title":"Library","pieces":[{"kind":"number","tool":"source__jellyfin","args":{"read":"libraries"},"total":"sum","path":"answer.libraries[*].size_gb"}]}`,
	} {
		p, _ := drafted(t, s, args)
		if ok, how := judgeTotal(scriptEvalGot{pieces: shownPieces(t, s, p)}); !ok || len(p.Pieces) != 1 {
			t.Errorf("%s\n%s %+v", args, how, p.Pieces)
		}
	}
}

func TestProposePanel_ARankingItCannotMakeIsRefusedWithTheNamesThereAre(t *testing.T) {
	s := rankStack(t)
	for args, want := range map[string]string{
		`{"title":"x","tool":"source__jellyfin","args":{"read":"films"},"sort":"-plays","top":5}`:                                                                   "they have: name, play_count, year",
		`{"title":"x","tool":"source__jellyfin","args":{"read":"films"},"total":"sum"}`:                                                                             "numbers at: play_count, year",
		`{"title":"x","tool":"mcp__home__list_disks","sort":"-weight"}`:                                                                                             `no list of its answer has "weight"`,
		`{"title":"x","tool":"source__jellyfin","args":{"read":"films"},"total":"median"}`:                                                                          "sum, avg, min, max, count",
		`{"title":"x","total":"sum","pieces":[{"kind":"table","tool":"source__jellyfin","args":{"read":"films"},"path":"answer.items"}]}`:                           "total is a number of its own",
		`{"title":"x","pieces":[{"kind":"table","tool":"source__jellyfin","args":{"read":"films"},"path":"answer.items","sort":"-plays"}]}`:                         "the rows have the keys name, play_count, year",
		`{"title":"x","pieces":[{"kind":"chart","title":"Plays","tool":"source__jellyfin","args":{"read":"films"},"path":"answer.items","x":"name","columns":[]}]}`: `name it in "value", not in columns; its rows have numbers at play_count, year`,
		`{"title":"x","tool":"source__jellyfin","args":{"read":"films"},"sort":"+year","top":51}`:                                                                   "top must be 1 to 50",
	} {
		res, err := s.CallDynamic(t.Context(), ProposePanelTool, json.RawMessage(args))
		if err != nil || !res.IsError || !strings.Contains(res.Text, want) {
			t.Errorf("%s\n  -> %v %s", args, err, res.Text)
		}
	}
}

// A board's panels take them alike, and a status answer shows them, so a panel can be changed by what it is.
func TestProposeBoard_PanelsRankToo(t *testing.T) {
	s := rankStack(t)
	res, err := s.CallDynamic(t.Context(), ProposeBoardTool, json.RawMessage(`{"title":"Media","sections":[{"panels":[{"title":"Top","tool":"source__jellyfin","args":{"read":"films"},"sort":"-play_count","top":5}]}]}`))
	if err != nil || res.IsError || !strings.Contains(string(res.Card.Data), `"sort":"-play_count","top":5`) {
		t.Fatalf("%v %s %s", err, res.Text, res.Card.Data)
	}
}

// Readings typed in the wrong place make one answer, not one for each of them; and every chart that lacks its value is named at once.
func TestProposePanel_WhatWasTypedWrongIsReadOnce(t *testing.T) {
	s := rankStack(t)
	p, _ := drafted(t, s, `{"title":"Weather","pieces":[{"kind":"text","tool":"weather","value":"Cloudy"},{"kind":"text","tool":"weather","value":"9 degrees"}]}`)
	if len(p.Pieces) != 7 {
		t.Errorf("the weather once: %s", pieceTitles(p))
	}
	chart := func(title string) string {
		return `{"kind":"chart","title":"` + title + `","tool":"source__jellyfin","args":{"read":"films"},"path":"answer.items","x":"name"}`
	}
	res, err := s.CallDynamic(t.Context(), ProposePanelTool, json.RawMessage(`{"title":"x","pieces":[`+chart("One")+`,`+chart("Two")+`]}`))
	if err != nil || !res.IsError || !strings.Contains(res.Text, `"One"`) || !strings.Contains(res.Text, `"Two"`) {
		t.Errorf("%v %s", err, res.Text)
	}
}

// A model may write the path of one value beside the tool, with no piece round it (14 of 534 recorded drafts): run 4 of "no data" on 2026-12-23 lost its
// temperature so, and was told that every piece showed a value.
func TestProposePanel_APathBesideTheToolIsThePieceItMeans(t *testing.T) {
	const garden = `"title":"Garden now","tool":"mcp__home__query_device","args":{"device":"garden-thermometer"}`
	for _, path := range []string{"data[0].values[0].value", "$.data[0].values[0].value", "/data/0/values/0/value"} {
		one := `{` + garden + `,"path":"` + path + `","unit":"°C","time":"data[0].values[0].time"}`
		for tool, args := range map[string]string{ProposePanelTool: one, ProposeBoardTool: `{"title":"x","sections":[{"title":"s","panels":[` + one + `]}]}`} {
			s := rankStack(t)
			proposed(t, s, tool, args) // the first shows the answer that the chat has not seen
			text, card, failed := proposed(t, s, tool, args)
			if failed || strings.Count(card, `"kind"`) != 1 || !strings.Contains(card, `{"kind":"number","title":"Garden now","tool":"mcp__home__query_device","args":{"device":"garden-thermometer"},"path":"data[0].values[0].value","unit":"°C","time":"data[0].values[0].time"}`) || strings.Count(card, `"path"`) != 1 {
				t.Errorf("%s %s: %s\n%s", tool, path, text, card)
			}
		}
	}
	s := rankStack(t)
	want, _ := drafted(t, s, `{"title":"Disks","tool":"mcp__home__list_disks"}`)
	for _, beside := range []string{`"path":"cpu, memory","unit":"s"`, `"path":"disks"`, `"path":["disks"]`, `"path":"nowhere","time":7`, `"path":""`, `"path":"disks[0].size_gb","show":["id"]`} {
		p, _ := drafted(t, s, `{"title":"Disks","tool":"mcp__home__list_disks",`+beside+`}`)
		if len(p.Pieces) != 1 || p.Pieces[0].Kind != want.Pieces[0].Kind || p.Pieces[0].Path != want.Pieces[0].Path {
			t.Errorf("%s: a path that names no one value changes nothing: %+v", beside, p.Pieces)
		}
	}
	p, _ := drafted(t, s, `{"title":"Top","tool":"source__jellyfin","args":{"read":"films"},"path":"answer.items[0].name","sort":"-play_count","top":5}`)
	if ok, how := judgeTop(scriptEvalGot{pieces: shownPieces(t, s, p)}); !ok {
		t.Errorf("a ranking is of the rows, whatever stands beside it: %s", how)
	}
}

func TestReallyShows_ATitleOfSomethingElseIsPutRightOnTheCard(t *testing.T) {
	for title, tool := range map[string]string{
		"Total Library Size": coreMachineTool, "Bedroom temperature": coreWeatherTool,
	} {
		if reallyShows(title, []panels.Piece{{Tool: tool}}) != coreTold[tool] {
			t.Errorf("%s: the card does not say what it shows", title)
		}
	}
	for title, tool := range map[string]string{
		"CPU & Memory": coreMachineTool, "Computer disk usage": coreMachineTool, "System load (%)": coreMachineTool, "Disks: free space": coreMachineTool, "Today's Weather": coreWeatherTool, "Total library size": "source__jellyfin",
	} {
		if got := reallyShows(title, []panels.Piece{{Tool: tool}}); got != "" {
			t.Errorf("%s: %q", title, got)
		}
	}
	if got := reallyShows("Library and weather", []panels.Piece{{Tool: coreMachineTool}, {Tool: coreWeatherTool}}); got != "" {
		t.Errorf("a panel of both: %q", got)
	}
}

// "Garden temperature, rain sensor, weather alert" came out as three readings of the weather under those names (2026-12-24).
func TestTrueTitles_AReadingIsCalledWhatItIs(t *testing.T) {
	weather := func(title, path string) panels.Piece {
		return panels.Piece{Tool: coreWeatherTool, Kind: panels.KindNumber, Title: title, Path: path}
	}
	for _, c := range []struct {
		piece panels.Piece
		want  string
	}{
		{weather("Weather Alert", "days[0].condition"), "Today condition"},
		{weather("Rain Sensor (Rain Chance)", "hours[0].rain_chance"), "Rain chance now"},
		{weather("Garden Temperature", "hours[0].temperature"), "Temperature now"},
		{weather("Garden high", "days[1].high"), "Tomorrow high"},
		{panels.Piece{Tool: coreMachineTool, Kind: panels.KindNumber, Title: "Library size", Path: "disks.system.total_gb"}, "System total"},
	} {
		got, renamed := trueTitles([]panels.Piece{c.piece}, nil)
		if got[0].Title != c.want || len(renamed) != 1 {
			t.Errorf("%s: %q, want %q (%v)", c.piece.Title, got[0].Title, c.want, renamed)
		}
	}
	kept := []panels.Piece{
		weather("Temperature", "hours[0].temperature"), weather("Outside temperature now", "hours[0].temperature"), weather("Tomorrow's high (°C)", "days[1].high"), weather("Chance of rain, next hour", "hours[0].rain_chance"),
		weather("Wind speed km/h", "hours[0].wind_kmh"), weather("Monday high", "days[2].high"), weather("Θερμοκρασία", "hours[0].temperature"), weather("Max temp today", "days[0].high"), weather("Weather summary", "days[0].condition"),
		{Tool: coreMachineTool, Title: "CPU load %", Path: "cpu_percent"}, {Tool: coreMachineTool, Title: "System disk free space", Path: "disks.system.free_gb"}, {Tool: coreMachineTool, Title: "RAM in use", Path: "memory_percent"},
		{Tool: "mcp__home__query", Title: "Garden temperature", Path: "value"},
	}
	kept = append(kept, weatherPieces(nil)...)
	if got, renamed := trueTitles(kept, nil); len(renamed) != 0 {
		t.Errorf("%v: %+v", renamed, got)
	}
	own := weather("Garden temperature", "hours[0].temperature")
	if _, renamed := trueTitles([]panels.Piece{own}, []panels.Panel{{Pieces: []panels.Piece{own}}}); len(renamed) != 0 {
		t.Errorf("a name the owner's saved panel has is the owner's: %v", renamed)
	}
}

func TestProposePanel_ARenamedReadingIsSaidOnTheCard(t *testing.T) {
	s := panelEvalStack(t)
	res, err := s.CallDynamic(t.Context(), ProposePanelTool, json.RawMessage(`{"title":"Weather","pieces":[{"kind":"text","title":"Weather Alert","tool":"weather","path":"hours[0].condition"},{"kind":"number","title":"Temperature now","tool":"weather","path":"hours[0].temperature"}]}`))
	if err != nil || res.IsError {
		t.Fatalf("%v %s", err, res.Text)
	}
	var d panelDraft
	if err := json.Unmarshal(res.Card.Data, &d); err != nil {
		t.Fatal(err)
	}
	if d.Pieces[0].Title != "Conditions" || !strings.Contains(d.Note, "“Weather Alert”") || !strings.Contains(res.Text, "Weather Alert") {
		t.Errorf("%q, note %q\n%s", d.Pieces[0].Title, d.Note, res.Text)
	}
}
