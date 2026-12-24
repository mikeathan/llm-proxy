package agents

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"llm-proxy-stacks/agents/panels"
	"llm-proxy-stacks/sdk"
)

func ownerAskArgs(t *testing.T, request string, answers ...string) string {
	t.Helper()
	raw, err := json.Marshal(ownerAsk{Request: request, Answers: answers})
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// finished is what the core's last call makes: the card of a panel, or what the owner is told or asked.
func finished(t *testing.T, s *Stack, request string, answers ...string) (panel panelDraft, reply stacksdk.DraftReply) {
	t.Helper()
	res, err := s.CallDynamic(t.Context(), ProposePanelTool, json.RawMessage(ownerAskArgs(t, request, answers...)))
	if err != nil || res.IsError {
		t.Fatalf("%v %s", err, res.Text)
	}
	target := any(&panel)
	if res.Card.Kind == stacksdk.DraftReplyCard {
		target = &reply
	}
	if err := json.Unmarshal(res.Card.Data, target); err != nil {
		t.Fatalf("%s: %v", res.Card.Data, err)
	}
	return panel, reply
}

func toolsOf(d panelDraft) (tools []string) {
	for _, pc := range d.Pieces {
		if !slices.Contains(tools, pc.Tool) {
			tools = append(tools, pc.Tool)
		}
	}
	return tools
}

func TestDraftForOwner_WhatTheWordsNameIsDrafted(t *testing.T) {
	s := panelEvalStack(t)
	for request, want := range map[string][]string{
		"Make a dashboard panel with today's weather":              {"weather"},
		"can you add tomorrow's forecast to my dashboard?":         {"weather"},
		"Make a panel of this computer's CPU and memory":           {"machine"},
		"a panel with how many films and series I have":            {"source__jellyfin"},
		"Create a dashboard with the weather and jellyfin counts.": {"weather", "source__jellyfin"},
	} {
		panel, reply := finished(t, s, request)
		if got := toolsOf(panel); len(got) != len(want) || slices.ContainsFunc(want, func(w string) bool { return !slices.Contains(got, w) }) {
			t.Errorf("%q: %v, reply %+v", request, got, reply)
		}
		if !strings.HasPrefix(panel.Note, "Made from “") {
			t.Errorf("%q: the card says what it was made from: %q", request, panel.Note)
		}
	}
	panel, _ := finished(t, s, "Make a dashboard panel with today's weather")
	if panel.Title != "Weather" || len(panel.Pieces) < 5 || strings.Contains(panel.Note, "Not covered") {
		t.Errorf("%q %d pieces, %q", panel.Title, len(panel.Pieces), panel.Note)
	}
	panel, _ = finished(t, s, "Make a panel with the weather in Paris")
	if !strings.Contains(panel.Note, "Not covered: paris") {
		t.Errorf("a word it is not about is said: %q", panel.Note)
	}
}

func TestDraftForOwner_WhatTheWordsDoNotSettleIsAsked(t *testing.T) {
	s := panelEvalStack(t)
	_, reply := finished(t, s, "Make me a dashboard panel")
	if reply.Text != "What should the panel show?" || !slices.Equal(reply.Choices, []string{"Weather at your saved place", "This computer's use", "jellyfin: counts"}) {
		t.Errorf("%+v", reply)
	}
	panel, _ := finished(t, s, "Make me a dashboard panel", "jellyfin: counts")
	if got := toolsOf(panel); !slices.Equal(got, []string{"source__jellyfin"}) {
		t.Errorf("the choice is taken: %v", got)
	}
	if panel, _ = finished(t, s, "Make me a dashboard panel", "the weather please"); !slices.Equal(toolsOf(panel), []string{"weather"}) {
		t.Errorf("and so are the owner's own words: %+v", panel)
	}
	if _, reply = finished(t, s, "Make a panel of my stock prices"); !strings.Contains(reply.Text, "could not find “stock prices”") || len(reply.Choices) != 3 {
		t.Errorf("%+v", reply)
	}
}

func TestDraftForOwner_TwoSourcesOfTheSameThingAreAsked(t *testing.T) {
	ts, _ := jsonServer(t, `{"temperature":21}`)
	s := panelEvalStack(t)
	call(t, s, "POST", RouteSources, `{"name":"garden","about":"sensors","url":"`+ts.URL+`","reads":[{"name":"temperature","path":"/t","about":"the bed"},{"name":"weather","path":"/w","about":"the mast"}]}`)
	_, reply := finished(t, s, "Make a panel with the temperature")
	if len(reply.Choices) != 2 || !slices.Contains(reply.Choices, "garden: temperature") || !slices.Contains(reply.Choices, "Weather at your saved place") {
		t.Errorf("%+v", reply)
	}
	if panel, _ := finished(t, s, "Make a panel with the garden temperature"); len(panel.Pieces) == 0 || !strings.Contains(string(panel.Pieces[0].Args), `"temperature"`) {
		t.Errorf("more of its name settles it: %+v", panel)
	}
	if panel, _ := finished(t, s, "Make a panel with the weather"); !slices.Equal(toolsOf(panel), []string{"weather"}) {
		t.Errorf("what is called just that goes first: %+v", panel)
	}
}

// The weather asked for plainly is that of the saved place, whatever else here is called weather or forecast. Another one is read when more of its name is said.
func TestPlanFor_TheWeatherIsTheConnectorsUnlessAnotherIsNamed(t *testing.T) {
	core := readThing{tool: coreWeatherTool, title: "Weather", label: "Weather at your saved place", named: append([]string{coreWeatherTool}, coreNames[coreWeatherTool]...), values: coreValues[coreWeatherTool]}
	things := []readThing{core}
	for _, name := range []string{"weather", "forecast", "weather_forecast", "garden_weather"} {
		things = append(things, serverThing(t, name, "", true))
	}
	things = append(things, readThing{tool: ScriptToolPrefix + "weather", title: "Weather", label: "Weather (2)", named: []string{"weather"}})
	for request, want := range map[string]string{
		"Make a dashboard panel with today's weather": coreWeatherTool, "a panel with the forecast": coreWeatherTool, "a panel with the weather forecast": coreWeatherTool,
		"add the weather to my home screen": coreWeatherTool, "a panel with the temperature and rain from the weather": coreWeatherTool,
		"a panel with the atlas weather": "mcp__atlas__weather", "a panel with the garden weather": "mcp__atlas__garden_weather",
	} {
		plan := planFor(things, ownerAsk{Request: request})
		if len(plan.picks) != 1 || plan.picks[0].tool != want || !plan.sure {
			t.Errorf("%q: %+v, want %s", request, plan, want)
		}
	}
}

// "Make a dashboard panel with the garden temperature, rain sensor and weather alert" ended on the weather alone, though a saved panel shows the garden's temperature
// under that very name (2026-12-24).
func TestPlanFor_WhatIsNamedInFullIsTakenFirst(t *testing.T) {
	piece := func(title string) readThing {
		return readThing{tool: "mcp__home__query", title: title, label: title + " (in your panel Garden)", named: splitWords(title + " Garden"), piece: &panels.Piece{Title: title, Tool: "mcp__home__query"}}
	}
	things := []readThing{
		{tool: coreWeatherTool, title: "Weather", label: "Weather at your saved place", named: []string{"weather", "forecast"}, values: coreValues[coreWeatherTool]},
		piece("Garden temperature"), piece("Garden humidity"),
	}
	for _, c := range []struct {
		request string
		picks   []string
		unmet   []string
		sure    bool
	}{
		{"Make a dashboard panel with the garden temperature, rain sensor and weather alert", []string{"Garden temperature", "Weather"}, []string{"sensor", "alert"}, false},
		{"a panel with the garden temperature and garden humidity", []string{"Garden temperature", "Garden humidity"}, nil, true},
		{"a panel with the weather and the garden temperature", []string{"Garden temperature", "Weather"}, nil, true},
		{"a panel with the garden temperature", []string{"Garden temperature"}, nil, true},
		{"a panel with the weather temperature", []string{"Weather"}, nil, true},
	} {
		plan := planFor(things, ownerAsk{Request: c.request})
		var got []string
		for _, th := range plan.picks {
			got = append(got, th.title)
		}
		if !slices.Equal(got, c.picks) || !slices.Equal(plan.unmet, c.unmet) || plan.sure != c.sure {
			t.Errorf("%q: %v, unmet %v, sure %v", c.request, got, plan.unmet, plan.sure)
		}
	}
	if plan := planFor(things, ownerAsk{Request: "a panel with the garden temperature and the attic humidity"}); len(plan.picks) != 0 || plan.reply == nil {
		t.Errorf("the garden's humidity is not the attic's: %+v", plan)
	}
}

// A question about the weather is for the saved place's too, so a server's weather tool says when it is the one.
func TestWeatherIsOurs(t *testing.T) {
	tools := []stacksdk.DynamicTool{{Name: "mcp__atlas__get_forecast", Source: "atlas", Description: "The forecast."}, {Name: "mcp__atlas__query", Source: "atlas", Description: "Query."}}
	got := weatherIsOurs(tools, &toolsState{host: stacksdk.Host{Weather: &fakeWeather{}}})
	if !strings.Contains(got[0].Description, "only when the owner names atlas") || !strings.HasSuffix(got[0].Description, "The forecast.") || got[1].Description != "Query." || tools[0].Description != "The forecast." {
		t.Errorf("%+v, was %+v", got, tools)
	}
	if got = weatherIsOurs(tools, &toolsState{}); got[0].Description != "The forecast." {
		t.Errorf("with no weather of our own it is the one there is: %+v", got[0])
	}
}

// A saved script is found by its title, like any other thing.
func TestPlanFor_ASavedScriptIsFoundByItsTitle(t *testing.T) {
	script, ok := toolThing(stacksdk.DynamicTool{Name: ScriptToolPrefix + "bin_day", Source: "scripts", Title: "Next bin day", Description: "Which bin goes out next, and when", ReadOnly: true})
	if !ok {
		t.Fatal("a script is a thing")
	}
	things := []readThing{{tool: coreWeatherTool, title: "Weather", label: "Weather at your saved place", named: []string{"weather"}}, script}
	for _, request := range []string{"Make a panel with the next bin day", "a dashboard panel for bin day"} {
		if plan := planFor(things, ownerAsk{Request: request}); len(plan.picks) != 1 || plan.picks[0].tool != script.tool {
			t.Errorf("%q: %+v", request, plan)
		}
	}
}

func TestDraftForOwner_AToolThatGivesNothingIsSaid(t *testing.T) {
	h := newMCPHost().host()
	h.Weather = &fakeWeather{err: stacksdk.Errorf(stacksdk.CodeUnavailable, stacksdk.WeatherNotSetUp)}
	s := New()
	if err := s.Start(t.Context(), h); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Stop(t.Context()) })
	_, reply := finished(t, s, "Make a panel with the weather")
	if !strings.HasPrefix(reply.Text, "No panel was made: “Weather at your saved place”") || len(reply.Choices) != 0 || strings.Contains(reply.Text, "simple way") {
		t.Errorf("%+v", reply)
	}
}

const citySchema = `{"type":"object","required":["city"],"properties":{"city":{"type":"string","description":"the city"},"days":{"type":"integer"}}}`

func serverThing(t *testing.T, name, schema string, readOnly bool) readThing {
	t.Helper()
	th, ok := toolThing(stacksdk.DynamicTool{Name: "mcp__atlas__" + name, Source: "atlas", Schema: json.RawMessage(schema), ReadOnly: readOnly})
	if !ok {
		t.Fatal(name)
	}
	return th
}

func TestPlanFor_AValueTheToolNeedsIsAskedFor(t *testing.T) {
	things := []readThing{serverThing(t, "air_quality", citySchema, true)}
	plan := planFor(things, ownerAsk{Request: "make a panel with the air quality"})
	if plan.reply == nil || !strings.Contains(plan.reply.Text, "city: the city") || len(plan.reply.Choices) != 0 {
		t.Fatalf("%+v", plan)
	}
	plan = planFor(things, ownerAsk{Request: "make a panel with the air quality", Answers: []string{"Athens"}})
	if len(plan.picks) != 1 || plan.picks[0].args["city"] != "Athens" {
		t.Errorf("%+v", plan)
	}
	things = []readThing{serverThing(t, "air", `{"required":["n","unit"],"properties":{"n":{"type":"integer"},"unit":{"type":"string","enum":["C","F"]}}}`, true)}
	if plan = planFor(things, ownerAsk{Request: "a panel of air", Answers: []string{"many"}}); plan.reply == nil || !strings.Contains(plan.reply.Text, "(n)") {
		t.Errorf("a word is no number, so it is asked again: %+v", plan)
	}
	if plan = planFor(things, ownerAsk{Request: "a panel of air", Answers: []string{"3"}}); plan.reply == nil || !slices.Equal(plan.reply.Choices, []string{"C", "F"}) {
		t.Errorf("then the next one: %+v", plan)
	}
	if plan = planFor(things, ownerAsk{Request: "a panel of air", Answers: []string{"3", "f"}}); len(plan.picks) != 1 || plan.picks[0].args["n"] != 3.0 || plan.picks[0].args["unit"] != "F" {
		t.Errorf("%+v", plan)
	}
}

// A tool that nothing marks as only reading may do something, so words that merely fit it never run it.
func TestPlanFor_AToolThatMayActRunsOnlyWhenChosen(t *testing.T) {
	things := []readThing{serverThing(t, "reindex", `{}`, false), serverThing(t, "stats", `{}`, true)}
	plan := planFor(things, ownerAsk{Request: "make a panel with the reindex"})
	if len(plan.picks) != 0 || plan.reply == nil || plan.reply.Choices[0] != "Reindex (atlas)" {
		t.Fatalf("%+v", plan)
	}
	if plan = planFor(things, ownerAsk{Request: "make a panel with the reindex", Answers: []string{"Reindex (atlas)"}}); len(plan.picks) != 1 {
		t.Errorf("%+v", plan)
	}
}

func TestToolThing_WhatNobodyCanTypeIsNotOffered(t *testing.T) {
	if _, ok := toolThing(stacksdk.DynamicTool{Name: "mcp__a__b", Schema: json.RawMessage(`{"required":["f"],"properties":{"f":{"type":"object"}}}`)}); ok {
		t.Error("an object cannot be asked for in one line")
	}
}

func TestUndated(t *testing.T) {
	day := time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC)
	for title, want := range map[string]string{
		"2026-12-23 (Wednesday) Weather":        "Weather",
		"Today's weather (2026-12-23)":          "Today's weather",
		"Weather - Wednesday, 23 December 2026": "Weather",
		"Weather for Dec 23":                    "Weather",
		"Wednesday playlist":                    "Wednesday playlist",
		"Budget 2026":                           "Budget 2026",
		"Launch 2026-12-24":                     "Launch 2026-12-24",
		"2026-12-23":                            "",
	} {
		if got := undated(title, day); got != want {
			t.Errorf("%q: %q, want %q", title, got, want)
		}
	}
}

func TestDrafts_ATitleHasNoDateOfToday(t *testing.T) {
	s := panelEvalStack(t)
	today := time.Now().Format("2006-01-02 (Monday)")
	if _, card, failed := proposed(t, s, ProposePanelTool, `{"title":"`+today+` Weather","tool":"weather"}`); failed || !strings.Contains(card, `"title":"Weather"`) {
		t.Errorf("%s", card)
	}
	if _, card, failed := proposed(t, s, ProposePanelTool, `{"title":"`+today+`","tool":"weather"}`); failed || strings.Contains(card, today) {
		t.Errorf("a title that was only a date is made from the tool: %s", card)
	}
	if _, card, failed := proposed(t, s, ProposeBoardTool, `{"title":"Home `+today+`","sections":[{"panels":[{"title":"Weather `+today+`","tool":"weather"}]}]}`); failed || strings.Contains(card, today[:10]) || !strings.Contains(card, `"title":"Home"`) {
		t.Errorf("%s", card)
	}
}

// before is the core's call before the model has tried: only words that leave nothing open are acted on.
func before(t *testing.T, s *Stack, request string) stacksdk.ToolResult {
	t.Helper()
	raw, err := json.Marshal(ownerAsk{Request: request, First: true})
	if err != nil {
		t.Fatal(err)
	}
	res, err := s.CallDynamic(t.Context(), ProposePanelTool, raw)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestDraftForOwner_BeforeTheModelOnlyWhatIsSure(t *testing.T) {
	s := panelEvalStack(t)
	for request, kind := range map[string]string{
		"Make a dashboard panel with today's weather":        PanelCardKind,
		"Add the weather forecast to my dashboard":           PanelCardKind,
		"Make a panel with the weather and jellyfin counts":  PanelCardKind,
		"Make me a dashboard panel":                          stacksdk.DraftReplyCard,
		"Make a panel with the temperature":                  PanelCardKind,
		"Make a panel of this computer's CPU and memory":     PanelCardKind,
		"Make a panel with the bedroom temperature":          "", // the weather has a temperature, and no bedroom
		"Make a weather panel with a chart":                  "",
		"Make a panel with how many films I have":            "", // only a description says so
		"Make a panel of that":                               "", // said before, and only the model has read it
		"Make a panel of my stock prices":                    "",
		"Make a panel with the weather and remind me at six": "",
	} {
		res := before(t, s, request)
		if res.IsError || res.Card.Kind != kind {
			t.Errorf("%q: %q %s", request, res.Card.Kind, res.Text)
		}
		if kind == "" && (!strings.HasPrefix(res.Text, "Nothing is drafted yet") || !strings.Contains(res.Text, `{"title":`)) {
			t.Errorf("%q: the model is told what there is: %s", request, res.Text)
		}
	}
	if res := before(t, s, "Make a panel with how many films I have"); !strings.Contains(res.Text, `{"title":"jellyfin: counts","tool":"source__jellyfin","args":{"read":"counts"}}`) || strings.Contains(res.Text, "weather") {
		t.Errorf("only what fits: %s", res.Text)
	}
	if res := before(t, s, "Make a panel with the bedroom temperature"); !strings.Contains(res.Text, "no name here has bedroom") || !strings.Contains(res.Text, "jellyfin") {
		t.Errorf("what no name has is said, and all of it is shown: %s", res.Text)
	}
	if res := before(t, s, "Make a panel with today's weather"); !strings.Contains(res.Text, `{"title":"Weather","tool":"weather"}`) {
		t.Errorf("a change starts from the draft it is: %s", res.Text)
	}
}

func TestDraftForOwner_ValuesThatAreNamedAreAllThatIsShown(t *testing.T) {
	s := panelEvalStack(t)
	panel, _ := finished(t, s, "Make a dashboard panel that shows this computer's CPU and memory")
	if len(panel.Pieces) != 2 || panel.Pieces[0].Path != "cpu_percent" || panel.Pieces[1].Path != "memory_percent" {
		t.Errorf("%+v", panel.Pieces)
	}
	panel, _ = finished(t, s, "Make a dashboard board with today's weather and this computer's CPU and memory")
	machine := slices.DeleteFunc(slices.Clone(panel.Pieces), func(pc panels.Piece) bool { return pc.Tool != "machine" })
	if len(machine) != 2 || len(panel.Pieces) < 5 || strings.Contains(panel.Note, "none of") {
		t.Errorf("%d of %d pieces, %q", len(machine), len(panel.Pieces), panel.Note)
	}
	if _, reply := finished(t, s, "Make a panel with the bedroom temperature"); len(reply.Choices) < 2 || reply.Choices[0] != "Weather at your saved place" {
		t.Errorf("a value alone does not settle whose it is: %+v", reply)
	}
}

func TestPlanFor_AnOptionThatIsNoValueIsAskedForAndNotTriedForever(t *testing.T) {
	things := []readThing{serverThing(t, "air", `{"required":["n","unit"],"properties":{"n":{"type":"integer","enum":["many"]},"unit":{"type":"string","enum":["C"]}}}`, true)}
	if plan := planFor(things, ownerAsk{Request: "a panel of air"}); plan.reply == nil {
		t.Errorf("%+v", plan)
	}
	things = []readThing{serverThing(t, "air", `{"required":["n","unit"],"properties":{"n":{"type":"integer","enum":[3]},"unit":{"type":"string","enum":["C"]}}}`, true)}
	if plan := planFor(things, ownerAsk{Request: "a panel of air"}); len(plan.picks) != 1 || plan.picks[0].args["n"] != 3.0 || plan.picks[0].args["unit"] != "C" {
		t.Errorf("what has one option needs no question: %+v", plan)
	}
	things = []readThing{serverThing(t, "air_quality", citySchema, true)}
	if plan := planFor(things, ownerAsk{Request: "a panel of the air quality", Answers: []string{"what do you mean?"}}); plan.reply == nil {
		t.Errorf("a question back is no city: %+v", plan)
	}
}

// Real chats of 2026-12-23: after our own card, "show only the temperature and the rain chance" cost the model a minute, and one card in three showed everything.
func TestDraftForOwner_LessOfOurOwnCard(t *testing.T) {
	s := panelEvalStack(t)
	less := func(request, change string) stacksdk.ToolResult {
		t.Helper()
		raw, err := json.Marshal(ownerAsk{Request: request, Change: change, First: true})
		if err != nil {
			t.Fatal(err)
		}
		res, err := s.CallDynamic(t.Context(), ProposePanelTool, raw)
		if err != nil || res.IsError {
			t.Fatalf("%v %s", err, res.Text)
		}
		return res
	}
	const weather = "Make a dashboard panel with today's weather"
	res := less(weather, "show only the temperature and the rain chance")
	if card := string(res.Card.Data); res.Card.Kind != PanelCardKind || !strings.Contains(card, "temperature") || !strings.Contains(card, "rain_chance") || strings.Contains(card, "wind") || strings.Contains(card, "condition") {
		t.Fatalf("%s\n%s", res.Text, card)
	}
	if res = less("Make a weather panel with the wind", "now just show the temperature"); res.Card.Kind != PanelCardKind || strings.Contains(string(res.Card.Data), "wind") {
		t.Errorf("the later words count: %s", res.Card.Data)
	}
	for _, change := range []string{"show only the weekend", "show only the temperature in Paris", "show only", "keep only jellyfin", "make only the temperature red"} {
		if res = less(weather, change); res.Card.Kind != "" {
			t.Errorf("%q is for the model: %q %s", change, res.Card.Kind, res.Text)
		}
	}
	if res = less("Make a panel with the weather and jellyfin counts", "show only the temperature"); res.Card.Kind != "" {
		t.Errorf("which of the two is not said: %s", res.Card.Data)
	}
	whole, err := json.Marshal(ownerAsk{Request: weather})
	if err != nil {
		t.Fatal(err)
	}
	added, err := s.CallDynamic(t.Context(), ProposePanelTool, whole)
	if err != nil {
		t.Fatal(err)
	}
	var panel panels.Panel
	if err := json.Unmarshal(added.Card.Data, &panel); err != nil {
		t.Fatal(err)
	}
	body, err := json.Marshal(panel)
	if err != nil {
		t.Fatal(err)
	}
	if status, out := call(t, s, "POST", RoutePanels, string(body)); status != 200 && status != 201 {
		t.Fatalf("%d %v", status, out)
	}
	if res = less(weather, "show only the temperature"); res.Card.Kind != "" {
		t.Errorf("the owner has added that panel and may mean it: %s", res.Card.Data)
	}
}

// The owner's own service: one weather read, a server whose tools name no reading, a saved "Garden" panel that does, a saved "Weather" of their own making, and a
// source kept for panels. A stand-in with none of these passed while the real one would have been told that nothing reads the garden humidity.
func TestDraftForOwner_LikeTheOwnersOwnService(t *testing.T) {
	s := panelEvalStack(t)
	save := func(body string) {
		t.Helper()
		if status, out := call(t, s, "POST", RoutePanels, body); status != 200 && status != 201 {
			t.Fatalf("%d %v", status, out)
		}
	}
	save(`{"title":"Garden","pieces":[{"kind":"number","title":"Garden films","tool":"source__jellyfin","args":{"read":"counts"},"path":"MovieCount"},{"kind":"number","title":"Garden humidity","tool":"source__jellyfin","args":{"read":"counts"},"path":"SeriesCount"}]}`)
	save(`{"title":"Weather","pieces":[{"kind":"status","title":"Conditions","tool":"weather","path":"hours[0].condition"},{"kind":"table","title":"Hour by hour","tool":"weather","path":"hours","columns":[{"label":"Time","path":"time"}]}]}`)
	res := before(t, s, "Make a panel with the garden humidity")
	if card := string(res.Card.Data); res.Card.Kind != PanelCardKind || !strings.Contains(card, "SeriesCount") || strings.Contains(card, "MovieCount") {
		t.Errorf("what a saved panel shows can be named: %s\n%s", res.Text, card)
	}
	if res = before(t, s, "Make a dashboard panel with today's weather"); res.Card.Kind != PanelCardKind || !strings.Contains(string(res.Card.Data), "Next hours") {
		t.Errorf("%s\n%s", res.Text, res.Card.Data)
	}
	if _, reply := finished(t, s, "Make a panel with the attic humidity"); !strings.Contains(reply.Text, "“attic”") || !strings.Contains(reply.Choices[0], "Garden humidity") {
		t.Errorf("the garden's is not the attic's: %+v", reply)
	}
	if res = before(t, s, "Make a panel of the garden"); res.Card.Kind != stacksdk.DraftReplyCard || !strings.Contains(string(res.Card.Data), "Garden humidity (in your panel Garden)") {
		t.Errorf("two fit alike: %s", res.Card.Data)
	}
	raw, _ := json.Marshal(ownerAsk{Request: "Make a dashboard panel with today's weather", Change: "show only the temperature", First: true})
	if res, _ = s.CallDynamic(t.Context(), ProposePanelTool, raw); res.Card.Kind != PanelCardKind {
		t.Errorf("a panel of the same name that shows other things is another one: %s", res.Text)
	}
}

func TestDraftForOwner_WhatIsKeptForPanelsIsSaid(t *testing.T) {
	s := panelEvalStack(t)
	ts, _ := jsonServer(t, `{"score":81}`)
	if status, out := call(t, s, "POST", RouteSources, `{"name":"garmin","about":"my watch","panels_only":true,"url":"`+ts.URL+`","reads":[{"name":"sleep","path":"/sleep","about":"the sleep score of last night"}]}`); status >= 300 {
		t.Fatalf("%d %v", status, out)
	}
	if res := before(t, s, "Make a panel with my sleep score"); res.Card.Kind != stacksdk.DraftReplyCard || !strings.Contains(string(res.Card.Data), "kept for dashboard panels only") {
		t.Errorf("%s %s", res.Text, res.Card.Data)
	}
	if res := before(t, s, "Make a panel with the weather"); res.Card.Kind != PanelCardKind {
		t.Errorf("%s", res.Text)
	}
}

func TestDraftForOwner_TheTemperatureAsAChart(t *testing.T) {
	s := panelEvalStack(t)
	for request, kind := range map[string]string{
		"Make a panel with the temperature for the next hours as a chart": PanelCardKind,
		"Make a panel with a graph of the temperature":                    PanelCardKind,
		"Make a panel with a chart of the rain chance":                    "",
	} {
		res := before(t, s, request)
		if res.Card.Kind != kind {
			t.Errorf("%q: %q %s", request, res.Card.Kind, res.Text)
		}
		if card := string(res.Card.Data); kind != "" && (!strings.Contains(card, `"kind":"chart"`) || strings.Count(card, `"kind"`) != 1) {
			t.Errorf("%q: the chart and nothing else: %s", request, card)
		}
	}
}

// conv_h1_2586_0 of 2026-12-23 (LFM2.5 24B): it read the garden's humidity, drafted the weather twice, and the owner was told that there is none.
func TestDraftForOwner_WhatTheModelFoundIsUsed(t *testing.T) {
	s, _ := scriptEvalStack(t)
	ask := func(request string, seen ...string) stacksdk.ToolResult {
		t.Helper()
		words := ownerAsk{Request: request}
		for _, device := range seen {
			words.Seen = append(words.Seen, stacksdk.SeenCall{Tool: "mcp__home__query_device", Args: json.RawMessage(`{"device":"` + device + `"}`)})
		}
		raw, err := json.Marshal(words)
		if err != nil {
			t.Fatal(err)
		}
		res, err := s.CallDynamic(t.Context(), ProposePanelTool, raw)
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	res := ask("Make a panel with the garden temperature", "garden-thermometer", "rain-sensor")
	if card := string(res.Card.Data); res.Card.Kind != PanelCardKind || !strings.Contains(card, `"device":"garden-thermometer"`) || strings.Contains(card, `"tool":"weather"`) || !strings.Contains(card, `"title":"Garden temperature"`) {
		t.Errorf("%s\n%s", res.Text, card)
	}
	// A question back repeats the names that were asked for, and holds no reading.
	if res = ask("Make a panel with the attic humidity", "attic humidity"); res.Card.Kind != stacksdk.DraftReplyCard {
		t.Errorf("%s\n%s", res.Text, res.Card.Data)
	}
}

func TestOnlyReads(t *testing.T) {
	for name, want := range map[string]bool{"mcp__home__query_device": true, "mcp__home__open_gate": false, "mcp__home__getaway": false, "source__jellyfin": true} {
		if onlyReads(stacksdk.DynamicTool{Name: name}) != want {
			t.Errorf("%s: want %v", name, want)
		}
	}
	for answer, want := range map[string]bool{`{"status":"ok","data":[1]}`: true, `{"status":"ok","data":[]}`: false, `{"status":"ok"}`: false, `{"state":"off"}`: true, `{"status":"error","message":"no garden humidity"}`: false, `{"error":"x"}`: false, `no garden humidity`: false, `[]`: false} {
		if isReading(answer) != want {
			t.Errorf("%s: want %v", answer, want)
		}
	}
}

// conv_h3_6773_2 and conv_h3_4577_1 of 2026-12-23: cards titled "Attic Humidity" and "Stock Prices" that showed the words "unknown device".
func TestProposePanel_AServersErrorIsNoReading(t *testing.T) {
	s, _ := scriptEvalStack(t)
	for range 3 { // the same draft again is no agreement to it
		if text, card, _ := proposed(t, s, ProposePanelTool, `{"title":"Attic humidity","tool":"mcp__home__query_device","args":{"device":"attic"}}`); card != "" && card != "null" {
			t.Fatalf("%s\n%s", text, card)
		}
	}
	if text, card, _ := proposed(t, s, ProposePanelTool, `{"title":"Stock prices","tool":"mcp__home__query_device"}`); card != "" && card != "null" {
		t.Errorf("%s\n%s", text, card)
	}
	for answer, want := range map[string]bool{
		`{"status":"error","message":"unknown device x"}`: true, `{"error":"unknown device"}`: true, `{"status":"ambiguous","candidates":[1]}`: true, `{"status":"error","data":[]}`: true,
		`{"status":"running","disks":[1]}`: false, `{"status":"error","data":[1]}`: false, `{"error":null,"value":3}`: false, `[1]`: false, `text`: false,
	} {
		if isServerError(answer) != want {
			t.Errorf("%s: want %v", answer, want)
		}
	}
}
