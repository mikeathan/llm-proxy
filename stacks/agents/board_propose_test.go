package agents

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"llm-proxy-stacks/sdk"
)

// A panel body as propose_board takes it: propose_panel's panel without its own buttons.
const boardPanel = `{"title":"Ads","pieces":[{"kind":"number","title":"Blocked","tool":"source__pihole","args":{"read":"summary"},"path":"values[0].value"}]}`

func boardArgs(sections ...string) string {
	return `{"title":"Home network","sections":[` + strings.Join(sections, ",") + `]}`
}

func section(title string, panels ...string) string {
	return `{"title":"` + title + `","panels":[` + strings.Join(panels, ",") + `]}`
}

type boardCard struct {
	Title    string `json:"title"`
	Sections []struct {
		Title  string `json:"title"`
		Panels []struct {
			ID    string `json:"id"`
			Title string `json:"title"`
		} `json:"panels"`
	} `json:"sections"`
}

func proposeBoard(t *testing.T, s *Stack, args string) stacksdk.ToolResult {
	t.Helper()
	res, err := s.CallDynamic(t.Context(), ProposeBoardTool, json.RawMessage(args))
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func boardStack(t *testing.T) *Stack {
	t.Helper()
	ts, _ := jsonServer(t, `{"ads_blocked_today":1234}`)
	s, _ := startedStack(t)
	call(t, s, http.MethodPost, RouteSources, `{"name":"pihole","url":"`+ts.URL+`","reads":[`+summaryRead+`]}`)
	return s
}

func TestProposeBoard_ChecksEveryPanelAndSavesNothing(t *testing.T) {
	s := boardStack(t)
	other := strings.Replace(boardPanel, `"Ads"`, `"Ads again"`, 1)
	res := proposeBoard(t, s, boardArgs(section("Today", boardPanel, other), section("", boardPanel)))
	if res.IsError || res.Card.Kind != BoardCardKind {
		t.Fatalf("%+v", res)
	}
	var card boardCard
	if err := json.Unmarshal(res.Card.Data, &card); err != nil {
		t.Fatal(err)
	}
	ids := map[string]bool{}
	n := 0
	for _, sec := range card.Sections {
		for _, p := range sec.Panels {
			ids[p.ID] = true
			n++
		}
	}
	if card.Title != "Home network" || len(card.Sections) != 2 || n != 3 || len(ids) != 3 {
		t.Errorf("the card carries the sections, and each panel has an id of its own, even two drafted with one title: %+v", card)
	}
	if !strings.Contains(res.Text, "not on the dashboard yet") {
		t.Errorf("the model is told it is a draft: %q", res.Text)
	}
	if _, out := call(t, s, http.MethodGet, RoutePanels, ""); len(out["panels"].([]any)) != 0 {
		t.Errorf("a proposal saves no panel: %v", out)
	}
}

func TestProposeBoard_TakesNoSavedPanelsId(t *testing.T) {
	s := boardStack(t)
	call(t, s, http.MethodPost, RoutePanels, panelBody)
	res := proposeBoard(t, s, boardArgs(section("", boardPanel)))
	if !strings.Contains(string(res.Card.Data), `"id":"ads-2"`) {
		t.Errorf("a draft never takes a saved panel's id: %s", res.Card.Data)
	}
}

func TestProposeBoard_RefusesInWordsTheModelCanActOn(t *testing.T) {
	s := boardStack(t)
	broken := strings.Replace(boardPanel, `values[0].value`, `nothing.here`, 1)
	seven := make([]string, 0, 7)
	for range 7 {
		seven = append(seven, boardPanel)
	}
	four := section("", boardPanel, boardPanel, boardPanel, boardPanel)
	buttons := strings.Replace(boardPanel, `"pieces"`, `"actions":[{"label":"Go","tool":"x"}],"pieces"`, 1)
	for name, c := range map[string]struct{ args, want string }{
		"no sections":                {boardArgs(), "section"},
		"an empty section":           {boardArgs(section("A")), "panel"},
		"five sections":              {boardArgs(section("", boardPanel), section("", boardPanel), section("", boardPanel), section("", boardPanel), section("", boardPanel)), "at most 4 sections"},
		"four columns":               {boardArgs(four), "at most 3"},
		"seven panels in all":        {boardArgs(section("", seven[:3]...), section("", seven[3:6]...), section("", seven[6:]...)), "at most 6 panels"},
		"a panel that shows nothing": {boardArgs(section("", broken)), "Panel 1"},
		"a button":                   {boardArgs(section("", buttons)), "button"},
		"no title":                   {strings.Replace(boardArgs(section("", boardPanel)), `"Home network"`, `""`, 1), "title"},
	} {
		t.Run(name, func(t *testing.T) {
			res := proposeBoard(t, s, c.args)
			if !res.IsError || res.Card.Kind != "" || !strings.Contains(res.Text, c.want) {
				t.Errorf("want a refusal naming %q, no card: %+v", c.want, res)
			}
		})
	}
}

func TestProposeBoard_OfferedBesideProposePanelAndWithinTheSchemaBound(t *testing.T) {
	s := boardStack(t)
	tools, _ := s.ListTools(t.Context())
	var found bool
	for _, tl := range tools {
		if tl.Name != ProposeBoardTool {
			continue
		}
		found = true
		if len(tl.Schema) > stacksdk.MaxDynamicToolSchema || len(tl.Description) > 700 {
			t.Errorf("schema %d, description %d", len(tl.Schema), len(tl.Description))
		}
	}
	if !found {
		t.Fatalf("propose_board is offered when something can be read: %v", toolNames(tools))
	}
}

func TestProposeBoard_ListsEveryPanelThatShowsNothing(t *testing.T) {
	ts, _ := jsonServer(t, `{"data":[]}`)
	s, _ := startedStack(t)
	call(t, s, http.MethodPost, RouteSources, `{"name":"pihole","url":"`+ts.URL+`","reads":[`+summaryRead+`]}`)
	empty := strings.Replace(boardPanel, `values[0].value`, `data[0].x`, 1)
	res := proposeBoard(t, s, boardArgs(section("", empty, strings.Replace(empty, `"Ads"`, `"Second"`, 1))))
	if !res.IsError || !strings.Contains(res.Text, `Panel 1 "Ads"`) || !strings.Contains(res.Text, `Panel 2 "Second"`) {
		t.Errorf("one refusal names every panel that showed nothing: %+v", res)
	}
}
