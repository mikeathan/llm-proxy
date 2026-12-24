package agents

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	"llm-proxy-stacks/agents/panels"
)

// The drafts of conv_20261223201436, in order: "Make a dashboard panel with today's weather" on LFM2.5 24B. Each names the weather, and none made a card.
const (
	weatherFilledIn = `{"title":"Weather","actions":[{"label":"Refresh","tool":"weather","args":{}}],"args":{},"choices":[],"items":[],"every":300,"pieces":[{"args":{},"columns":[{"label":"Condition","path":"condition","unit":"text"},{"label":"Temperature","path":"temperature","unit":"°C"},{"label":"Rain Chance","path":"rain_chance","unit":"%"}],"good":["ok"],"kind":"table","label":"Today's weather","tool":"weather"}],"show":["condition","temperature","rain_chance"],"sort":"-key","top":5,"total":"sum"}`
	weatherNoTotal  = `{"title":"Weather","actions":[{"label":"Refresh","tool":"weather","args":{}}],"args":{},"choices":[],"items":[],"every":300,"pieces":[{"args":{},"columns":[{"label":"Condition","path":"condition","unit":"text"},{"label":"Temperature","path":"temperature","unit":"°C"},{"label":"Rain Chance","path":"rain_chance","unit":"%"}],"good":["ok"],"kind":"table","label":"Today's weather","tool":"weather"}],"show":["condition","temperature","rain_chance"],"sort":"-key","top":5}`
	weatherButton   = `{"title":"Weather","actions":[{"label":"Refresh","tool":"weather","args":{}}],"args":{},"choices":[],"items":[],"every":300}`
	weatherSections = `{"title":"Weather","sections":[{"label":"Today's Weather","tool":"weather","args":{"hours":24}}]}`
	weatherNoTool   = `{"title":"Weather","args":{}}`
	weatherNoSource = `{"title":"Weather","pieces":[{"kind":"table","label":"Today's weather (2026-12-23)","path":"days[0]","show":["key"]}]}`
)

func TestProposePanel_ADraftThatNamesItsToolAnywhereMakesACard(t *testing.T) {
	for name, args := range map[string]string{
		"every argument filled in":     weatherFilledIn,
		"the same without the total":   weatherNoTotal,
		"the tool only on a button":    weatherButton,
		"the tool in a board's words":  weatherSections,
		"placeholders beside the tool": `{"title":"Weather","tool":"weather","args":{"hours":24},"sort":"-key","top":5,"total":"sum","show":["key"]}`,
	} {
		t.Run(name, func(t *testing.T) {
			text, card, failed := proposed(t, panelEvalStack(t), ProposePanelTool, args)
			if failed || card == "" {
				t.Fatalf("refused: %s", text)
			}
			if !strings.Contains(card, `"tool":"weather"`) || strings.Contains(card, "actions") || strings.Contains(card, `"sort"`) || strings.Contains(card, `"total"`) {
				t.Errorf("card %s", card)
			}
			if strings.Contains(args, "Refresh") && !strings.Contains(text, `"Refresh" was left out`) {
				t.Errorf("a button that is dropped is said: %s", text)
			}
			if strings.Contains(args, "-key") && !strings.Contains(text, "sort was left out") {
				t.Errorf("a ranking that is dropped is said: %s", text)
			}
		})
	}
}

// Nothing names the tool, so it is not guessed: the refusal is the one thing that is missing and the call that works, never "1 to 8 pieces".
func TestProposePanel_ADraftWithoutAToolIsToldTheCallThatWorks(t *testing.T) {
	for _, args := range []string{weatherNoTool, weatherNoSource} {
		text, card, failed := proposed(t, panelEvalStack(t), ProposePanelTool, args)
		if !failed || card != "" {
			t.Fatalf("a tool nobody named was guessed: %s", card)
		}
		if !strings.Contains(text, `{"title":"Weather","tool":"weather"}`) || strings.Contains(text, "1 to 8 pieces") {
			t.Errorf("%s", text)
		}
	}
	text, _, _ := proposed(t, panelEvalStack(t), ProposePanelTool, `{"title":"Something nice"}`)
	if !strings.Contains(text, "names no tool") || strings.Contains(text, `"tool":"weather"}`) {
		t.Errorf("no tool is put forward where the title fits none: %s", text)
	}
}

func TestProposePanel_OnlyAButtonThatReadsIsDropped(t *testing.T) {
	s := panelEvalStack(t)
	for _, tool := range []string{"nowhere", "execute_terminal_command", "propose_panel"} {
		args := `{"title":"W","tool":"weather","actions":[{"label":"Go","tool":"` + tool + `"}]}`
		if text, _, failed := proposed(t, s, ProposePanelTool, args); !failed || !strings.Contains(text, "not a tool a button can call") {
			t.Errorf("%s: a button that would do something else is refused, not dropped: %s", tool, text)
		}
	}
	if text, _, failed := proposed(t, s, ProposePanelTool, `{"title":"W","actions":[{"label":"a","tool":"weather"},{"label":"b","tool":"machine"}]}`); !failed || !strings.Contains(text, "names no tool") {
		t.Errorf("two tools named is a choice, and it is not made here: %s", text)
	}
}

// A key called "key" is a key like any other where the answer has it.
func TestProposePanel_ARealKeyCalledKeySorts(t *testing.T) {
	ts, _ := jsonServer(t, `{"issues":[{"key":3,"title":"c"},{"key":9,"title":"a"}]}`)
	s := panelEvalStack(t)
	call(t, s, "POST", RouteSources, `{"name":"jira","about":"issues","url":"`+ts.URL+`","reads":[{"name":"open","path":"/open","about":"open issues"}]}`)
	text, card, failed := proposed(t, s, ProposePanelTool, `{"title":"Issues","tool":"source__jira","sort":"-key","top":5}`)
	if failed || !strings.Contains(card, `"sort":"-key"`) {
		t.Errorf("%s\n%s", text, card)
	}
}

func TestSimpleForm_TellsOfARankingOnlyWhereOneWasAskedFor(t *testing.T) {
	s := panelEvalStack(t)
	if text, _, _ := proposed(t, s, ProposePanelTool, weatherNoTool); strings.Contains(text, "ranking") {
		t.Errorf("a model copies what it is shown: %s", text)
	}
	if text, _, _ := proposed(t, s, ProposePanelTool, `{"title":"x","tool":"source__jellyfin","sort":"-size","top":5}`); !strings.Contains(text, "ranking") {
		t.Errorf("%s", text)
	}
}

func TestBoardSchema_ListsAPanelsToolRightAfterItsTitle(t *testing.T) {
	raw := boardSchema()
	if !json.Valid(raw) || !bytes.Contains(raw, []byte(`"properties":{"title":{"type":"string","description":"at most 60 characters"},"tool":`)) {
		t.Errorf("%s", raw)
	}
}

// A board written into the panel tool (the board case of TestPanelEval, 2026-12-23) became a panel of its first tool, and the other half of the request was lost.
func TestProposePanel_SectionsOfSeveralToolsAreSentToTheBoardTool(t *testing.T) {
	s := panelEvalStack(t)
	const sections = `"sections":[{"title":"Weather","tool":"weather","args":{"hours":24}},{"title":"System","tool":"machine","args":{},"show":["cpu_usage"]}]`
	for _, args := range []string{`{"title":"Today",` + sections + `}`, `{"title":"Today","tool":"weather",` + sections + `}`} {
		text, card, failed := proposed(t, s, ProposePanelTool, args)
		_, call, found := strings.Cut(text, "Call propose_board with: ")
		if !failed || card != "" || !found {
			t.Fatalf("half of the request was lost: %s", text)
		}
		if boardText, boardCard, refused := proposed(t, s, ProposeBoardTool, call); refused || !strings.Contains(boardCard, "machine") || !strings.Contains(boardCard, "weather") {
			t.Errorf("the call it was told does not work: %s\n%s", call, boardText)
		}
	}
	if text, _, failed := proposed(t, s, ProposePanelTool, `{"title":"Today","sections":[{"panels":[{"tool":"weather"}]}]}`); failed {
		t.Errorf("sections of one tool are still one panel: %s", text)
	}
}

// Three counts have no order. The draft is made without one and the model is told, where it was refused before and went on to ask for a widget; a total of
// nothing is still refused, and an answer with rows still ranks.
func TestProposePanel_ASortOfAnAnswerWithNoListIsLeftOut(t *testing.T) {
	text, card, failed := proposed(t, panelEvalStack(t), ProposePanelTool, `{"title":"Library","tool":"source__jellyfin","args":{"read":"counts"},"show":["text","table"],"sort":"count","top":10}`)
	if failed || !strings.Contains(card, "MovieCount") || strings.Contains(card, `"sort"`) {
		t.Fatalf("refused: %s", text)
	}
	if !strings.Contains(text, "no list, so there is nothing to put in order") {
		t.Errorf("what was left out is said: %s", text)
	}
	if text, card, failed := proposed(t, panelEvalStack(t), ProposePanelTool, `{"title":"Library","tool":"source__jellyfin","args":{"read":"counts"},"total":"sum"}`); !failed {
		t.Errorf("a total of nothing was made: %s %s", text, card)
	}
	if _, card, failed := proposed(t, panelEvalStack(t), ProposePanelTool, `{"title":"Warmest","tool":"weather","args":{"hours":24},"sort":"-temperature","top":3}`); failed || !strings.Contains(card, `"sort"`) {
		t.Errorf("an answer with rows still ranks: %s", card)
	}
}

// A direction is no key either ("sort":"desc" with "top":5, LFM2.5 24B): it was refused with advice to write "-desc", which names no key.
func TestProposePanel_ASortThatIsOnlyADirectionIsLeftOut(t *testing.T) {
	for _, sort := range []string{"desc", "-desc", "ASC", "descending"} {
		text, card, failed := proposed(t, panelEvalStack(t), ProposePanelTool, `{"title":"Weather","tool":"weather","args":{"hours":24},"show":["table","chart"],"sort":"`+sort+`","top":5}`)
		if failed || strings.Contains(card, `"sort"`) || !strings.Contains(text, "is a direction and names no key") {
			t.Errorf("%s: %s\n%s", sort, text, card)
		}
	}
	ts, _ := jsonServer(t, `{"issues":[{"desc":3,"title":"c"},{"desc":9,"title":"a"}]}`)
	s := panelEvalStack(t)
	call(t, s, "POST", RouteSources, `{"name":"jira","about":"issues","url":"`+ts.URL+`","reads":[{"name":"open","path":"/open","about":"open issues"}]}`)
	if text, card, failed := proposed(t, s, ProposePanelTool, `{"title":"Issues","tool":"source__jira","sort":"-desc","top":5}`); failed || !strings.Contains(card, `"sort":"-desc"`) {
		t.Errorf("a key of that name still sorts: %s\n%s", text, card)
	}
}

// A reading that nothing here has was drafted as a piece of propose_panel itself, and the refusal of it cost the whole panel (LFM2.5 24B, 2026-12-24).
func TestProposePanel_APieceOfADraftingToolIsLeftOut(t *testing.T) {
	s := panelEvalStack(t)
	text, card, failed := proposed(t, s, ProposePanelTool, `{"title":"Weather","tool":"propose_panel","pieces":[{"kind":"number","title":"Temperature","tool":"weather","path":"hours[0].temperature"},{"kind":"text","title":"Storm alert","tool":"propose_panel","path":"alert"}]}`)
	if failed || strings.Contains(card, `"tool":"propose_panel"`) || !strings.Contains(card, "hours[0].temperature") {
		t.Fatalf("%s\n%s", text, card)
	}
	if !strings.Contains(card, "no reading was found here: “Storm alert”") || !strings.Contains(text, "Storm alert") {
		t.Errorf("both the owner and the model are told: %s\n%s", card, text)
	}
	if text, _, failed = proposed(t, s, ProposePanelTool, `{"title":"Storms","pieces":[{"kind":"text","title":"Storm alert","tool":"propose_panel","path":"alert"}]}`); !failed {
		t.Errorf("nothing is left to show: %s", text)
	}
}

func TestProposePanel_APieceSaysWhatItShows(t *testing.T) {
	s := panelEvalStack(t)
	text, card, failed := proposed(t, s, ProposePanelTool, `{"title":"Rain","pieces":[{"kind":"text","title":"Rain","tool":"weather","args":{"hours":24},"show":["rain_chance"]},{"title":"Films","tool":"source__jellyfin"}]}`)
	if failed || !strings.Contains(card, "rain_chance") || strings.Contains(card, "condition") || !strings.Contains(card, "MovieCount") {
		t.Errorf("%s\n%s", text, card)
	}
	if !strings.Contains(card, "Read from jellyfin: counts, the weather at your saved place.") {
		t.Errorf("both are named: %s", card)
	}
	if text, card, failed = proposed(t, s, ProposePanelTool, `{"title":"Weather","pieces":[{"title":"Rain","tool":"weather","show":["rain_chance"]},{"title":"Warmth","tool":"weather","show":["temperature"]}]}`); failed || !strings.Contains(card, "rain_chance") || !strings.Contains(card, "hours[0].temperature") || strings.Contains(card, "condition") {
		t.Errorf("each has its own: %s\n%s", text, card)
	}
}

// "The total size of my music library" was made of the films, as a table beside their count and without the sum (LFM2.5 24B, 2026-12-24).
func TestProposePanel_ATotalStandsBesideACountAndTheCardSaysWhatWasRead(t *testing.T) {
	ts, _ := jsonServer(t, `{"Items":[{"Name":"Up","SizeGB":5.1,"Year":2009},{"Name":"Heat","SizeGB":14.2,"Year":1995}],"TotalRecordCount":2}`)
	s := panelEvalStack(t)
	call(t, s, "POST", RouteSources, `{"name":"media","about":"films","url":"`+ts.URL+`","reads":[{"name":"films","path":"/all","about":"every film"}]}`)
	text, card, failed := proposed(t, s, ProposePanelTool, `{"title":"Music Library Size","tool":"source__media","pieces":[{"kind":"table","tool":"source__media","args":{"read":"films"},"title":"Total Library Size","value":"19.3 GB"}]}`)
	if failed || !strings.Contains(card, `"total":"sum"`) || !strings.Contains(card, "TotalRecordCount") {
		t.Errorf("%s\n%s", text, card)
	}
	if !strings.Contains(text, "19.3 GB") || !strings.Contains(text, "Total record count 2") || !strings.Contains(text, "Name no other figures") {
		t.Errorf("the model is told what the card shows: %s", text)
	}
	if !strings.Contains(card, "Read from media: films.") {
		t.Errorf("the owner sees what it is made of: %s", card)
	}
}

// "My Biggest Films by Size" was drafted with "desc" and then with "size", and took six drafts and 216 seconds (LFM2.5 24B, 2026-12-24). The title says both.
func TestProposePanel_ATitleSettlesTheSort(t *testing.T) {
	ts, _ := jsonServer(t, `{"Items":[{"Name":"Up","SizeGB":5.1,"Year":2009},{"Name":"Heat","SizeGB":14.2,"Year":1995},{"Name":"Alien","SizeGB":9.8,"Year":1979}]}`)
	s := panelEvalStack(t)
	call(t, s, "POST", RouteSources, `{"name":"films","about":"films","url":"`+ts.URL+`","reads":[{"name":"all","path":"/all","about":"every film"}]}`)
	for _, c := range []struct{ title, sort, want string }{
		{"My Biggest Films by Size", "desc", `"sort":"-SizeGB"`}, {"My Biggest Films by Size", "size", `"sort":"-SizeGB"`}, {"The largest films", "SizeGB", `"sort":"-SizeGB"`},
		{"Smallest films", "SizeGB", `"sort":"SizeGB"`}, {"Films by size", "asc", `"sort":"SizeGB"`}, {"Smallest films", "-SizeGB", `"sort":"-SizeGB"`},
	} {
		text, card, failed := proposed(t, s, ProposePanelTool, `{"title":"`+c.title+`","tool":"source__films","sort":"`+c.sort+`","top":2}`)
		if failed || !strings.Contains(card, c.want) {
			t.Errorf("%s, %s: %s\n%s", c.title, c.sort, text, card)
		}
	}
	if text, card, failed := proposed(t, s, ProposePanelTool, `{"title":"Biggest Films by Size","tool":"source__films","show":["table"]}`); failed || !strings.Contains(card, `"sort":"-SizeGB"`) || strings.Contains(card, `"top"`) {
		t.Errorf("a title with no sort at all: %s\n%s", text, card)
	}
	if _, card, _ := proposed(t, s, ProposePanelTool, `{"title":"Films by size","tool":"source__films"}`); strings.Contains(card, `"sort"`) {
		t.Errorf("no end is named: %s", card)
	}
	for _, c := range []struct{ title, sort string }{{"Films", "SizeGB"}, {"Biggest and smallest films", "SizeGB"}} {
		if text, _, failed := proposed(t, s, ProposePanelTool, `{"title":"`+c.title+`","tool":"source__films","sort":"`+c.sort+`","top":2}`); !failed || !strings.Contains(text, "which end to keep") {
			t.Errorf("%s: nothing says which end, so it is asked: %s", c.title, text)
		}
	}
	if text, card, _ := proposed(t, s, ProposePanelTool, `{"title":"Films by size and year","tool":"source__films","sort":"desc","top":2}`); strings.Contains(card, `"sort"`) {
		t.Errorf("two keys are no answer: %s\n%s", text, card)
	}
}

// conv_g2 of 2026-12-23 (LFM2.5 24B), "show only the temperature and the rain chance": the arguments were ignored and everything was shown.
func TestProposePanel_ArgumentsAToolDoesNotHaveAreWhatToShow(t *testing.T) {
	s := panelEvalStack(t)
	text, card, failed := proposed(t, s, ProposePanelTool, `{"title":"Weather","tool":"weather","args":{"hours":6,"readings":[{"name":"temperature","path":"temperature"},{"name":"rain_chance","path":"rain_chance"}]}}`)
	if failed || strings.Contains(card, "readings") || strings.Contains(card, "condition") || !strings.Contains(card, "temperature") || !strings.Contains(card, "rain_chance") || !strings.Contains(card, `"hours":6`) {
		t.Errorf("%s\n%s", text, card)
	}
	if !strings.Contains(text, "weather does not have: readings") || !strings.Contains(text, "shows only what they named") {
		t.Errorf("both are said: %s", text)
	}
	text, card, failed = proposed(t, s, ProposePanelTool, `{"title":"Weather","tool":"weather","args":{"date":"2026-12-23"}}`)
	if failed || !strings.Contains(card, "condition") || !strings.Contains(text, "does not have: date") || strings.Contains(text, "only what they named") {
		t.Errorf("a word that is no value of the answer names nothing: %s\n%s", text, card)
	}
}

// conv_g4_5817_2 of 2026-12-23 (LFM2.5 24B): refused for its paths, and the draft after it showed everything.
func TestProposePanel_PiecesThatOnlyNameValuesAreWhatToShow(t *testing.T) {
	s := panelEvalStack(t)
	text, card, failed := proposed(t, s, ProposePanelTool, `{"title":"Weather","tool":"weather","pieces":[{"kind":"number","title":"Temperature","tool":"weather","path":"temperature","unit":"°C"},{"kind":"number","title":"Rain Chance","tool":"weather","path":"rain_chance","unit":"%"}],"show":["temperature","rain_chance"],"sort":"desc","every":60}`)
	if failed || !strings.Contains(card, "temperature") || !strings.Contains(card, "rain_chance") || strings.Contains(card, "condition") || strings.Contains(card, "wind") {
		t.Errorf("%s\n%s", text, card)
	}
	if !strings.Contains(text, "read as show: temperature, rain_chance") {
		t.Errorf("it is said: %s", text)
	}
	if text, _, failed = proposed(t, s, ProposePanelTool, `{"title":"Weather","pieces":[{"kind":"number","tool":"weather","path":"humidity"}]}`); !failed && strings.Contains(text, "read as show") {
		t.Errorf("a name the answer does not have shows nothing: %s", text)
	}
	if text, card, failed = proposed(t, s, ProposePanelTool, `{"title":"Machine","pieces":[{"kind":"number","tool":"machine","path":"cpu_percent"}]}`); failed || strings.Contains(text, "read as show") || !strings.Contains(card, "cpu_percent") {
		t.Errorf("a path that reads a value stays as written: %s\n%s", text, card)
	}
}

// conv_g6_8945_0 of 2026-12-23 (LFM2.5 24B): asked for the garden humidity, it drafted the weather, which has none, and said that it was in the panel.
func TestProposePanel_ATitleDoesNotPromiseWhatACoreReadDoesNotHave(t *testing.T) {
	s := panelEvalStack(t)
	for _, args := range []string{
		`{"title":"Garden Humidity","tool":"weather","show":["humidity"]}`,
		`{"title":"Temperature and humidity","tool":"weather","show":["temperature","humidity"]}`,
	} {
		if text, card, failed := proposed(t, s, ProposePanelTool, args); !failed || !strings.Contains(text, "weather has no humidity") {
			t.Errorf("%s: %s\n%s", args, text, card)
		}
	}
	for _, args := range []string{
		`{"title":"CPU and Memory","tool":"machine","show":["text","number"]}`,
		`{"title":"CPU and Memory","tool":"machine","show":["cpu","memory"]}`,
		`{"title":"Today's weather forecast","tool":"weather","show":["weather","forecast","today"]}`,
		`{"title":"Films and series","tool":"source__jellyfin","args":{"read":"counts"},"show":["films","series"]}`,
	} {
		if text, _, failed := proposed(t, s, ProposePanelTool, args); failed {
			t.Errorf("%s: %s", args, text)
		}
	}
}

// conv_g4_5817_1 and conv_g7_1312_1 of 2026-12-23 (LFM2.5 24B), as they were written: "readings" beside the tool was ignored without a word.
func TestProposePanel_ReadingsBesideTheToolAreItsPieces(t *testing.T) {
	s := panelEvalStack(t)
	text, card, failed := proposed(t, s, ProposePanelTool, `{"title":"Today's Weather","tool":"weather","readings":[{"kind":"number","title":"Temperature (°C)","tool":"weather","args":{},"path":"temperature"},{"kind":"number","title":"Rain Chance (%)","tool":"weather","args":{},"path":"rain_chance"}],"show":["table"],"sort":"desc"}`)
	if failed || !strings.Contains(card, "temperature") || !strings.Contains(card, "rain_chance") || strings.Contains(card, "condition") || strings.Contains(card, "wind") {
		t.Errorf("%s\n%s", text, card)
	}
	text, card, failed = proposed(t, s, ProposePanelTool, `{"title":"Temperature (next 24 hours)","tool":"weather","readings":[{"kind":"number","title":"Temperature (°C)","tool":"weather","args":{"time":"time","temperature":"temperature"},"path":"temperature"}],"maxItems":1}`)
	if failed || strings.Contains(card, "rain_chance") || strings.Contains(card, `"time":"time"`) || !strings.Contains(card, "temperature") {
		t.Errorf("%s\n%s", text, card)
	}
	if text, card, failed = proposed(t, s, ProposePanelTool, `{"title":"Weather","tool":"weather","readings":["temperature"]}`); failed || strings.Contains(card, "condition") {
		t.Errorf("%s\n%s", text, card)
	}
}

func TestProposePanel_AChartInTheTitleIsTheChart(t *testing.T) {
	s := panelEvalStack(t)
	for args, only := range map[string]bool{
		`{"title":"Temperature Chart","tool":"weather","args":{"hours":24}}`:           true,
		`{"title":"Temperature chart","tool":"weather","show":["temperature"]}`:        true,
		`{"title":"Temperature and rain chart","tool":"weather"}`:                      false,
		`{"title":"Temperature chart","tool":"weather","show":["temperature","high"]}`: false,
	} {
		_, card, failed := proposed(t, s, ProposePanelTool, args)
		if got := strings.Contains(card, `"kind":"chart"`) && strings.Count(card, `"kind"`) == 1; failed || got != only {
			t.Errorf("%s: %s", args, card)
		}
	}
}

func TestProposePanel_TheCardSaysWhoseWeatherItIs(t *testing.T) {
	s := panelEvalStack(t)
	for args, said := range map[string]bool{
		`{"title":"Bedroom temperature","tool":"weather","show":["temperature"]}`: true,
		`{"title":"Today's weather","tool":"weather"}`:                            false,
		`{"title":"Kitchen","tool":"source__jellyfin","args":{"read":"counts"}}`:  false,
	} {
		if _, card, failed := proposed(t, s, ProposePanelTool, args); failed || strings.Contains(card, "weather at your saved place") != said {
			t.Errorf("%s: %s", args, card)
		}
	}
	if text, _, failed := proposed(t, s, ProposePanelTool, `{"title":"Garden Humidity","tool":"weather"}`); !failed || !strings.Contains(text, "weather has no humidity") {
		t.Errorf("without show too: %s", text)
	}
}

// Drafts of the script eval of 2026-12-24 (LFM2.5 24B): "Total library size" listed the sizes, and "Top 5" had all 30 films in no order.
func TestProposePanel_ATotalOrARankingThatTheDraftNames(t *testing.T) {
	s, fs := scriptEvalStack(t)
	res, err := s.CallDynamic(t.Context(), ProposePanelTool, json.RawMessage(`{"title":"Total Library Size","tool":"source__jellyfin","args":{"read":"libraries"},"show":["text"]}`))
	if err != nil {
		t.Fatal(err)
	}
	if ok, how := judgeTotal(scriptEvalResult(t, s, fs, evalEnd{card: res.Card})); !ok {
		t.Errorf("%s: %s", how, res.Card.Data)
	}
	res, err = s.CallDynamic(t.Context(), ProposePanelTool, json.RawMessage(`{"title":"Top 5 Most Played Films","tool":"source__jellyfin","args":{"read":"films"},"sort":"-key","top":5,"show":["name","play_count"]}`))
	if err != nil {
		t.Fatal(err)
	}
	if ok, how := judgeTop(scriptEvalResult(t, s, fs, evalEnd{card: res.Card})); !ok || !strings.Contains(res.Text, "by play_count") {
		t.Errorf("%s: %s", how, res.Text)
	}
	// Two numbers: which one is not said.
	if text, card, _ := proposed(t, s, ProposePanelTool, `{"title":"Total of films","tool":"source__jellyfin","args":{"read":"films"}}`); strings.Contains(card, `"total"`) {
		t.Errorf("%s\n%s", text, card)
	}
	if text, card, _ := proposed(t, s, ProposePanelTool, `{"title":"Films","tool":"source__jellyfin","args":{"read":"films"},"sort":"-key","show":["year","play_count"]}`); strings.Contains(card, `"sort"`) {
		t.Errorf("%s\n%s", text, card)
	}
}

// A share worked out by the model and written into a piece is refused, with the way that can work it out.
func TestProposePanel_AWorkedOutValueNamesTheScript(t *testing.T) {
	s, _ := scriptEvalStack(t)
	res, err := s.CallDynamic(t.Context(), ProposePanelTool, json.RawMessage(`{"title":"Folder Free Space Share","tool":"mcp__home__list_folders","pieces":[`+
		`{"kind":"table","tool":"mcp__home__list_folders","title":"Free Space Share by Folder","path":"folders","value":[{"folder":"films","share_pct":25}]}]}`))
	if err != nil || !res.IsError || !strings.Contains(res.Text, msgWorkedOut) {
		t.Errorf("%v %+v", err, res)
	}
}

// A sum of years or of percentages says nothing: only a unit that adds up gets a total nobody asked for in words.
func TestAddTotal_OnlyWhatAddsUp(t *testing.T) {
	for answer, want := range map[string]bool{
		`{"films":[{"name":"A","year":1999},{"name":"B","year":2004}]}`:             false,
		`{"disks":[{"name":"A","used_percent":40},{"name":"B","used_percent":70}]}`: false,
		`{"disks":[{"name":"A","size_gb":40},{"name":"B","size_gb":70}]}`:           true,
	} {
		ms := server.NewMCPServer("fixture", "1.0", server.WithToolCapabilities(true))
		ms.AddTool(mcp.NewTool("read"), func(context.Context, mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			return mcp.NewToolResultText(answer), nil
		})
		ts := httptest.NewServer(server.NewStreamableHTTPServer(ms))
		t.Cleanup(ts.Close)
		s := startedWithScripts(t)
		addAllowed(t, s, ts.URL)
		_, card, _ := proposed(t, s, ProposePanelTool, `{"title":"Total of it","tool":"mcp__files__read"}`)
		if card == "" || strings.Contains(card, `"total":"sum"`) != want {
			t.Errorf("%s\n%s", answer, card)
		}
	}
}

// Run 5 of the total's eval on 2026-12-24: "Total Size (GB)" was drawn as 5 GB, the number of libraries.
func TestProposePanel_ASumIsNotACountWithAUnit(t *testing.T) {
	s, fs := scriptEvalStack(t)
	for _, path := range []string{"answer.libraries[*].size_gb", "answer.libraries[].size_gb"} {
		res, err := s.CallDynamic(t.Context(), ProposePanelTool, json.RawMessage(`{"title":"Total Library Size","tool":"source__jellyfin","args":{"read":"libraries"},"show":["value"],`+
			`"pieces":[{"kind":"number","tool":"source__jellyfin","title":"Total Size (GB)","args":{},"path":"`+path+`","unit":"GB"}]}`))
		if err != nil {
			t.Fatal(err)
		}
		if ok, how := judgeTotal(scriptEvalResult(t, s, fs, evalEnd{card: res.Card})); !ok {
			t.Errorf("%s: %s: %s %s", path, how, res.Card.Data, res.Text)
		}
	}
	if d := (draftPanel{Panel: panels.Panel{Pieces: []panels.Piece{{Kind: panels.KindNumber, Title: "Films", Path: "items[*].name"}}}}); sumNotCount(&d) != "" {
		t.Error("how many films there are is a count")
	}
}
