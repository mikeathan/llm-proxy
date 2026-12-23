package agents

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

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
	for _, k := range []string{"tool", "args", "show"} {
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
