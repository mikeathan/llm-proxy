package agents

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"llm-proxy-stacks/agents/panels"
)

// A source is called by its own name in every other place a model writes one (propose_script_source, propose_watch), so a draft may call it that too. The name
// is an exact one of one saved source; every check of what a panel may read runs on what it stands for.
func TestProposePanel_ASourceMayBeCalledByItsOwnName(t *testing.T) {
	s := rankStack(t)
	for _, args := range []string{
		`{"title":"Top","tool":"jellyfin","args":{"read":"films"},"sort":"-play_count","top":5}`,
		`{"title":"Top","tool":"jellyfin","args":{"read":"films"},"pieces":[{"kind":"list","tool":"jellyfin","args":{"read":"films"},"path":"answer.items","label":"name","sort":"-play_count","top":5}]}`,
	} {
		p, _ := drafted(t, s, args)
		if len(p.Pieces) != 1 || p.Pieces[0].Tool != "source__jellyfin" {
			t.Errorf("%s: %+v", args, p.Pieces)
		}
	}
	// Any other loose name is not a source's, and is refused with the names there are.
	for _, name := range []string{"Jellyfin", "jelly", "query_device", "home", "source"} {
		res, err := s.CallDynamic(t.Context(), ProposePanelTool, json.RawMessage(`{"title":"x","tool":"`+name+`","args":{"read":"films"}}`))
		if err != nil || !res.IsError || !strings.Contains(res.Text, "is not something a panel can read") {
			t.Errorf("%s: %v %s", name, err, res.Text)
		}
	}
}

// The short name opens nothing the long one does not: a source kept for panels only stays closed to a chat.
func TestProposePanel_TheShortNameOpensNothing(t *testing.T) {
	s := rankStack(t)
	if status, out := call(t, s, http.MethodPost, RouteSources, `{"name":"private","about":"x","url":"http://192.0.2.1","panels_only":true,"reads":[{"name":"all","path":"/x"}]}`); status != http.StatusCreated {
		t.Fatalf("%d %v", status, out)
	}
	res, err := s.CallDynamic(t.Context(), ProposePanelTool, json.RawMessage(`{"title":"x","tool":"private"}`))
	if err != nil || !res.IsError || !strings.Contains(res.Text, "source__private is kept for dashboard panels only") {
		t.Errorf("%v %s", err, res.Text)
	}
}

func TestProposePanel_ASourceWithoutItsReadIsAskedForItByName(t *testing.T) {
	s := rankStack(t)
	for _, args := range []string{
		`{"title":"x","tool":"source__jellyfin"}`,
		`{"title":"x","pieces":[{"kind":"text","tool":"source__jellyfin","args":{},"value":"1. Film 18"}]}`,
		`{"title":"x","tool":"jellyfin","args":{"read":""}}`,
	} {
		res, err := s.CallDynamic(t.Context(), ProposePanelTool, json.RawMessage(args))
		if err != nil || !res.IsError || !strings.Contains(res.Text, `source__jellyfin needs its read in args: {"read":"films"} (every film with how often it was played); or {"read":"libraries"} (each library and its size)`) {
			t.Errorf("%s: %v %s", args, err, res.Text)
		}
	}
	one, _ := jsonServer(t, `{"n":4}`)
	if status, out := call(t, s, http.MethodPost, RouteSources, `{"name":"single","about":"x","url":"`+one.URL+`","reads":[{"name":"all","path":"/x"}]}`); status != http.StatusCreated {
		t.Fatalf("%d %v", status, out)
	}
	// With one read there is nothing to ask, and the panel keeps its name: a second read added later must not change what it shows.
	if p, _ := drafted(t, s, `{"title":"x","tool":"source__single"}`); len(p.Pieces) != 1 || string(p.Pieces[0].Args) != `{"read":"all"}` {
		t.Errorf("%+v", p.Pieces)
	}
	if res, err := s.CallDynamic(t.Context(), "source__single", json.RawMessage(`{}`)); err != nil || res.IsError || !strings.Contains(res.Text, `"n":4`) {
		t.Errorf("a read of a source with one: %v %s", err, res.Text)
	}
	if res, err := s.CallDynamic(t.Context(), "source__jellyfin", json.RawMessage(`{}`)); err != nil || !res.IsError || !strings.Contains(res.Text, `needs "read", one of: films (every film`) {
		t.Errorf("a read of a source with two: %v %s", err, res.Text)
	}
}

// A key may be written with the path of its list before it, as the answer shows it.
func TestProposePanel_AKeyWithItsListsPathIsThatKey(t *testing.T) {
	s := rankStack(t)
	for _, args := range []string{
		`{"title":"x","tool":"source__jellyfin","args":{"read":"libraries"},"show":["answer.libraries.size_gb"],"total":"sum"}`,
		`{"title":"x","tool":"source__jellyfin","args":{"read":"libraries"},"show":["answer.libraries[*].size_gb"],"total":"sum"}`,
		`{"title":"x","tool":"source__jellyfin","args":{"read":"libraries"},"show":["libraries.size_gb"],"total":"sum"}`,
	} {
		p, text := drafted(t, s, args)
		if len(p.Pieces) != 1 || p.Pieces[0].Total != panels.TotalSum || strings.Contains(text, "left out") {
			t.Errorf("%s: %+v %s", args, p.Pieces, text)
		}
	}
	p, text := drafted(t, s, `{"title":"x","tool":"source__jellyfin","args":{"read":"films"},"show":["items[*].name","answer.items.play_count"],"sort":"-answer.items.play_count","top":5}`)
	if ok, how := judgeTop(scriptEvalGot{pieces: shownPieces(t, s, p)}); !ok || len(p.Pieces[0].Columns) != 2 || strings.Contains(text, "left out") {
		t.Errorf("%s %+v %s", how, p.Pieces, text)
	}
}

// A widget's readings are drafted pieces too: what a panel settles, they settle, before the builder is told of them.
func TestProposeWidget_ItsReadingsAreSettledAsAPanelsAre(t *testing.T) {
	s := rankStack(t)
	res, card := proposeWidgetWith(t, s, `{"title":"Library","request":"a gauge of the library's size and its top films","readings":[`+
		`{"kind":"number","title":"Size","tool":"jellyfin","args":{"read":"libraries"},"path":"answer.libraries[*].size_gb","total":"sum"},`+
		`{"kind":"table","title":"Top","tool":"source__jellyfin","args":{"read":"films"},"path":"answer.items","sort":"-Play count","top":5}]}`)
	if res.IsError || len(card.Readings) != 2 {
		t.Fatalf("%s", res.Text)
	}
	views := shownPieces(t, s, panels.Panel{Pieces: card.Readings})
	if ok, how := judgeTotal(scriptEvalGot{pieces: views[:1]}); !ok || card.Readings[0].Unit != "GB" {
		t.Errorf("%s %+v", how, card.Readings[0])
	}
	if ok, how := judgeTop(scriptEvalGot{pieces: views[1:]}); !ok {
		t.Errorf("%s %+v", how, card.Readings[1])
	}
	// A text over a list is a table here too, or the builder would be told of one value where there are rows.
	res, card = proposeWidgetWith(t, s, `{"title":"Films","request":"the top films","readings":[{"kind":"text","title":"Top","tool":"source__jellyfin","args":{"read":"films"},"path":"items","sort":"-play_count","top":5}]}`)
	if res.IsError || len(card.Readings) != 1 || card.Readings[0].Kind != panels.KindTable || card.Readings[0].Path != "answer.items" {
		t.Errorf("%s %+v", res.Text, card.Readings)
	}
	res, _ = proposeWidgetWith(t, s, `{"title":"x","request":"x","readings":[{"kind":"chart","title":"Plays","tool":"jellyfin","path":"answer.items"}]}`)
	if !res.IsError || !strings.Contains(res.Text, `needs its read in args: {"read":"films"}`) {
		t.Errorf("%s", res.Text)
	}
}

// The draft a small model wrote (LFM2.5, 2026-12-23): the right ranking, with the path as it reads without our envelope and no columns.
func TestProposePanel_APathMayLeaveOutTheEnvelope(t *testing.T) {
	s := rankStack(t)
	p, _ := drafted(t, s, `{"title":"Top 5 Most Played Films","tool":"source__jellyfin","args":{"read":"films"},"pieces":[{"kind":"table","title":"Rank | Film | Play Count","tool":"source__jellyfin","args":{"read":"films"},"path":"items","unit":"count"}],"show":["rank","film","play_count"],"sort":"-play_count","top":5}`)
	if ok, how := judgeTop(scriptEvalGot{pieces: shownPieces(t, s, p)}); !ok || p.Pieces[0].Path != "answer.items" {
		t.Errorf("%s %+v", how, p.Pieces)
	}
	res, err := s.CallDynamic(t.Context(), ProposePanelTool, json.RawMessage(`{"title":"x","tool":"source","pieces":[{"kind":"table","title":"y","tool":"source","path":"films"}]}`))
	if err != nil || !res.IsError || !strings.Contains(res.Text, `source__jellyfin (args {"read": "films" or "libraries"})`) {
		t.Errorf("one refusal names the tool and what it needs: %v %s", err, res.Text)
	}
}

// Drafts LFM2.5 wrote on 2026-12-23 for "ranks the 5 most played films", each with one thing in it that can only mean one thing.
func TestProposePanel_ASmallModelsRankingsAreRead(t *testing.T) {
	s := rankStack(t)
	for name, c := range map[string]struct{ args, says string }{
		"the panel's arguments are its pieces'": {`{"title":"Top","tool":"source__jellyfin","args":{"read":"films"},"pieces":[{"kind":"table","title":"Ranked","tool":"source__jellyfin","args":{},"path":"answer.items","columns":[{"label":"Film","path":"name"},{"label":"Plays","path":"play_count"}]}],"sort":"-play_count","top":5}`, ""},
		"a rank is the order of the rows":       {`{"title":"Top","tool":"source__jellyfin","args":{"read":"films"},"sort":"-play_count","top":5,"pieces":[{"kind":"table","title":"Ranking","path":"answer.items","columns":[{"label":"Rank","path":"index+1"},{"label":"Film","path":"name"},{"label":"Plays","path":"play_count"}]}]}`, "No row has a rank"},
		"a text cannot show a list":             {`{"title":"Top","tool":"source__jellyfin","args":{"read":"films"},"sort":"-play_count","top":5,"pieces":[{"kind":"text","title":"Top 5","path":"answer.items","value":"1. Film 18 (32 plays)"}]}`, `"Top 5" is a list in the answer, so it is shown as a table`},
	} {
		p, text := drafted(t, s, c.args)
		if ok, how := judgeTop(scriptEvalGot{pieces: shownPieces(t, s, p)}); !ok || !strings.Contains(text, c.says) {
			t.Errorf("%s: %s %+v\n%s", name, how, p.Pieces, text)
		}
	}
}

// "sort by play_count, top 5" was written for the five most played and gave the five least played, on a card that looked right. With a top the end is said.
func TestProposePanel_ATopSaysWhichEnd(t *testing.T) {
	s := rankStack(t)
	for _, args := range []string{
		`{"title":"x","tool":"source__jellyfin","args":{"read":"films"},"sort":"play_count","top":5}`,
		`{"title":"x","pieces":[{"kind":"table","tool":"source__jellyfin","args":{"read":"films"},"path":"answer.items","sort":"play_count","top":5}]}`,
	} {
		res, err := s.CallDynamic(t.Context(), ProposePanelTool, json.RawMessage(args))
		if err != nil || !res.IsError || !strings.Contains(res.Text, `"-play_count" for the largest first or "+play_count" for the smallest`) {
			t.Errorf("%v %s", err, res.Text)
		}
	}
	p, _ := drafted(t, s, `{"title":"x","tool":"source__jellyfin","args":{"read":"films"},"sort":"+play_count","top":5}`)
	if v := shownPieces(t, s, p); p.Pieces[0].Sort != "play_count" || v[0].Rows[0][0] != "Film 01" {
		t.Errorf("%+v %+v", p.Pieces, v)
	}
	if p, _ := drafted(t, s, `{"title":"x","tool":"source__jellyfin","args":{"read":"films"},"sort":"name"}`); p.Pieces[0].Sort != "name" {
		t.Errorf("a whole list shows its own order: %+v", p.Pieces)
	}
}

// A column no row has is still refused where it is not a rank: leaving it out would drop a value the owner asked for.
func TestProposePanel_AWrongColumnIsStillRefused(t *testing.T) {
	s := rankStack(t)
	res, err := s.CallDynamic(t.Context(), ProposePanelTool, json.RawMessage(`{"title":"x","tool":"source__jellyfin","args":{"read":"films"},"sort":"-play_count","pieces":[{"kind":"table","path":"answer.items","columns":[{"label":"Film","path":"name"},{"label":"Plays","path":"plays"}]}]}`))
	if err != nil || !res.IsError || !strings.Contains(res.Text, "no row has anything for Plays") {
		t.Errorf("%v %s", err, res.Text)
	}
}

// Two rankings LFM2.5 lost on 2026-12-23: it had the tool right, and no refusal said that a rank is the order of the rows, or how a draft asks for one.
func TestProposePanel_ARefusedRankingSaysHowOneIsMade(t *testing.T) {
	s := rankStack(t)
	const columns = `"columns":[{"label":"Rank","path":"rank"},{"label":"Film","path":"name"},{"label":"Plays","path":"play_count"}]`
	const how = `a rank is the order of the rows, not a value in them: write sort as the value that ranks them ("-play_count" for the largest first) with top, and leave the rank out`
	for name, c := range map[string]struct{ args, want string }{
		"a rank column and no order": {`{"title":"x","tool":"source__jellyfin","args":{"read":"films"},"pieces":[{"kind":"table","title":"y","path":"items",` + columns + `}]}`, how},
		"sorted by the rank":         {`{"title":"x","tool":"source__jellyfin","args":{"read":"films"},"pieces":[{"kind":"table","title":"y","path":"items",` + columns + `}],"sort":"-rank","top":5}`, how},
		"the simple form":            {`{"title":"x","tool":"source__jellyfin","args":{"read":"films"},"sort":"-rank","top":5}`, how},
		"a draft that cannot be read": {`{"title":"x","tool":"source__jellyfin","pieces":[{"kind":"text","title":"y","label":["1","Film 18"]}]}`,
			`For a ranking add "sort":"-key" and "top":5; for a sum "total":"sum" and "show":["key"]`},
	} {
		res, err := s.CallDynamic(t.Context(), ProposePanelTool, json.RawMessage(c.args))
		if err != nil || !res.IsError || !strings.Contains(res.Text, c.want) {
			t.Errorf("%s: %v %s", name, err, res.Text)
		}
	}
	// Any other missing key is no rank, and gets no lesson about one.
	res, _ := s.CallDynamic(t.Context(), ProposePanelTool, json.RawMessage(`{"title":"x","tool":"source__jellyfin","args":{"read":"films"},"sort":"-stars","top":5}`))
	if !res.IsError || strings.Contains(res.Text, "a rank is") {
		t.Errorf("%s", res.Text)
	}
}
