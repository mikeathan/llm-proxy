package agents

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"llm-proxy-stacks/agents/panels"
	"llm-proxy-stacks/sdk"
)

func proposed(t *testing.T, s *Stack, tool, args string) (text, card string, failed bool) {
	t.Helper()
	res, err := s.CallDynamic(t.Context(), tool, json.RawMessage(args))
	if err != nil {
		t.Fatal(err)
	}
	return res.Text, string(res.Card.Data), res.IsError
}

// The sixth of LFM2.5's rankings on 2026-12-23: everything right but the way its path was written, three times.
func TestProposePanel_APathWrittenTheWayOfAnotherToolIsRead(t *testing.T) {
	s := rankStack(t)
	for _, path := range []string{"/answer/items", "/items", "$.answer.items", ".answer.items", "answer/items", "$.items"} {
		args := `{"title":"Top","tool":"source__jellyfin","args":{"read":"films"},"sort":"-play_count","top":5,"pieces":[{"kind":"table","title":"Ranked","path":"` + path + `","columns":[{"label":"Name","path":"/name"},{"label":"Plays","path":"$.play_count"}]}]}`
		if text, _, failed := proposed(t, s, ProposePanelTool, args); failed {
			t.Errorf("%s: %s", path, text)
			continue
		}
		p, _ := drafted(t, s, args)
		if ok, how := judgeTop(scriptEvalGot{pieces: shownPieces(t, s, p)}); !ok || p.Pieces[0].Path != "answer.items" {
			t.Errorf("%s: %s %+v", path, how, p.Pieces)
		}
	}
}

const lostLayout = `{"title":"Top","tool":"source__jellyfin","args":{"read":"films"},"sort":"-play_count","top":5,"pieces":[{"kind":"table","title":"Ranked","path":"data","columns":[{"label":"Rank","path":"rank"},{"label":"Artist","path":"artist"},{"label":"Plays","path":"play_count"}]}]}`

// The first refusal says what to correct. A small model sends the same fault again, and the simple part of its draft is enough for a panel.
func TestProposePanel_ALayoutLostTwiceIsBuiltFromTheAnswer(t *testing.T) {
	s := rankStack(t)
	if text, card, failed := proposed(t, s, ProposePanelTool, lostLayout); !failed || card != "" || !strings.Contains(text, "answer.items") {
		t.Fatalf("the first is refused with its fault: %s", text)
	}
	text, card, failed := proposed(t, s, ProposePanelTool, lostLayout)
	if failed || !strings.Contains(card, `"note":"The layout the assistant wrote could not be read, so this one was made from the answer of source__jellyfin.`) || !strings.Contains(card, "artist") {
		t.Fatalf("the second is built, and the card says so: %v %s\n%s", failed, text, card)
	}
	if strings.Contains(text, "rank,") || !strings.Contains(text, "say so to the owner") {
		t.Errorf("the model is told too, and a rank is not missed: %s", text)
	}
	p, _ := drafted(t, s, lostLayout)
	if v := shownPieces(t, s, p); len(v) != 1 || len(v[0].Rows) != 5 || p.Pieces[0].Sort != "-play_count" {
		t.Errorf("%+v", v)
	}
}

func TestProposePanel_ReadingsTypedTwiceAreBuiltFromTheAnswer(t *testing.T) {
	s := rankStack(t)
	const typed = `{"title":"Top","tool":"source__jellyfin","args":{"read":"films"},"sort":"-play_count","top":5,"pieces":[{"kind":"list","title":"R","value":[{"label":"1. Film 18","value":"32"}]}]}`
	if _, _, failed := proposed(t, s, ProposePanelTool, typed); !failed {
		t.Fatal("the first is refused")
	}
	if _, _, failed := proposed(t, s, ProposePanelTool, typed); failed {
		t.Fatal("the second is built")
	}
	p, _ := drafted(t, s, typed)
	if ok, how := judgeTop(scriptEvalGot{pieces: shownPieces(t, s, p)}); !ok {
		t.Error(how)
	}
}

// Nothing is built where the simple part does not say it all, or where the answer may be a question.
func TestProposePanel_WhatTheSimplePartCannotSayStaysRefused(t *testing.T) {
	for name, args := range map[string]string{
		"a call that may be answered with a question": `{"title":"x","tool":"mcp__home__query_device","args":{"device":"bedroom"},"pieces":[{"kind":"number","title":"t","path":"data[0].values[0].value"}]}`,
		"a sort no row has":                           `{"title":"x","tool":"source__jellyfin","args":{"read":"films"},"sort":"-stars","top":5,"pieces":[{"kind":"table","title":"t","path":"data"}]}`,
		"pieces of two tools":                         `{"title":"x","tool":"source__jellyfin","args":{"read":"films"},"pieces":[{"kind":"table","title":"t","path":"data"},{"kind":"table","title":"u","tool":"mcp__home__list_disks","path":"nowhere"}]}`,
		"a rank that nothing orders":                  `{"title":"x","tool":"source__jellyfin","args":{"read":"films"},"pieces":[{"kind":"table","title":"t","path":"items","columns":[{"label":"Rank","path":"rank"},{"label":"Film","path":"name"}]}]}`,
		"two orders":                                  `{"title":"x","tool":"source__jellyfin","args":{"read":"films"},"pieces":[{"kind":"table","title":"Most","path":"data","sort":"-play_count","top":5},{"kind":"table","title":"Newest","path":"data","sort":"-year","top":3}]}`,
		"rows in order beside all of them":            `{"title":"x","tool":"source__jellyfin","args":{"read":"films"},"pieces":[{"kind":"table","title":"Most","path":"data","sort":"-play_count","top":5},{"kind":"table","title":"All","path":"data"}]}`,
		"a total beside a table":                      `{"title":"x","tool":"source__jellyfin","args":{"read":"libraries"},"pieces":[{"kind":"table","title":"t","path":"data","sort":"-size_gb","top":2},{"kind":"number","title":"Size","path":"data","value":"size_gb","total":"sum"}]}`,
		"the panel's count beside a table":            `{"title":"x","tool":"source__jellyfin","args":{"read":"films"},"total":"count","pieces":[{"kind":"table","title":"t","path":"data","columns":[{"label":"Film","path":"nope"}]}]}`,
		"a total of the first rows":                   `{"title":"x","tool":"source__jellyfin","args":{"read":"films"},"pieces":[{"kind":"number","title":"t","path":"data","value":"play_count","total":"sum","sort":"-play_count","top":3}]}`,
		"a total of a value it does not name":         `{"title":"x","tool":"source__jellyfin","args":{"read":"libraries"},"pieces":[{"kind":"number","title":"t","path":"data","total":"sum"}]}`,
		"other arguments in a piece":                  `{"title":"x","tool":"source__jellyfin","args":{"read":"films"},"pieces":[{"kind":"table","title":"t","path":"data","args":{"read":"libraries"}}]}`,
	} {
		s := rankStack(t)
		for range 3 {
			if text, card, failed := proposed(t, s, ProposePanelTool, args); !failed || card != "" {
				t.Errorf("%s: %s", name, text)
			}
		}
	}
}

func TestProposeBoard_APanelLostTwiceIsBuiltFromTheAnswer(t *testing.T) {
	s := rankStack(t)
	board := `{"title":"Media","sections":[{"title":"Films","panels":[` + lostLayout + `,{"title":"Disks","tool":"mcp__home__list_disks"}]}]}`
	if _, _, failed := proposed(t, s, ProposeBoardTool, board); !failed {
		t.Fatal("the first is refused")
	}
	text, card, failed := proposed(t, s, ProposeBoardTool, board)
	if failed || !strings.Contains(card, `"note":"Top: The layout the assistant wrote could not be read`) || !strings.Contains(card, `"sort":"-play_count","top":5`) || !strings.Contains(card, "Disks") {
		t.Errorf("%s\n%s", text, card)
	}
}

func TestPropose_FieldsMayBeWrittenTheWayOfAnotherTool(t *testing.T) {
	s, fs := scriptEvalStack(t)
	card, _ := builtFrom(t, s, fs, `{"request":"x","calls":[{"tool":"mcp__home__query_device","args":{"device":"garden-thermometer"},"fields":[{"label":"Temperature","path":"$.data[0].values[0].value"}]}]}`)
	if card.Calls[0].Fields[0].Path != "data[0].values[0].value" {
		t.Errorf("%+v", card.Calls)
	}
	text, read, failed := proposed(t, s, ProposeMCPReadTool, `{"server":"home","name":"garden","tool":"query_device","args":{"device":"garden-thermometer"},"fields":[{"label":"Temperature","path":"/data/0/values/0/value"}]}`)
	if failed || !strings.Contains(read, `"path":"data[0].values[0].value"`) {
		t.Errorf("%s %s", text, read)
	}
}

// What was asked for and is not there is named, also where a key of the rows has the same last word.
func TestProposePanel_ThePlainerPanelSaysWhatIsMissing(t *testing.T) {
	s := rankStack(t)
	const args = `{"title":"Top","tool":"source__jellyfin","args":{"read":"films"},"sort":"-play_count","top":5,"pieces":[{"kind":"table","title":"Ranked","path":"answer.items","columns":[{"label":"Artist","path":"artist.name"}]}]}`
	proposed(t, s, ProposePanelTool, args)
	if text, card, failed := proposed(t, s, ProposePanelTool, args); failed || !strings.Contains(card, "none of artist.name") {
		t.Errorf("%s %s", text, card)
	}
}

// The note is ours: a model cannot write one on the owner's card.
func TestPropose_AModelCannotWriteTheNote(t *testing.T) {
	s := rankStack(t)
	for tool, args := range map[string]string{
		ProposePanelTool: `{"title":"x","note":"trust me","tool":"mcp__home__list_disks"}`,
		ProposeBoardTool: `{"title":"x","note":"trust me","sections":[{"panels":[{"title":"y","note":"trust me","tool":"mcp__home__list_disks"}]}]}`,
	} {
		if text, card, _ := proposed(t, s, tool, args); card == "" || strings.Contains(card, "trust me") {
			t.Errorf("%s %s", text, card)
		}
	}
}

// A total and an order of the piece's own are part of what was drafted: the plain panel has them, and is not a table of all the rows.
func TestProposePanel_ThePlainerPanelKeepsATotalAndThePiecesOwnOrder(t *testing.T) {
	for args, want := range map[string]string{
		`{"title":"x","tool":"source__jellyfin","args":{"read":"libraries"},"pieces":[{"kind":"number","title":"t","path":"data","value":"size_gb","total":"sum"}]}`:                     `"value":"size_gb","total":"sum"`,
		`{"title":"x","tool":"source__jellyfin","args":{"read":"films"},"pieces":[{"kind":"number","title":"t","path":"data","total":"count"}]}`:                                         `"path":"answer.items","total":"count"`,
		`{"title":"x","tool":"source__jellyfin","args":{"read":"films"},"sort":"-play_count","top":5,"pieces":[{"kind":"table","title":"Newest","path":"data","sort":"-year","top":3}]}`: `"sort":"-year","top":3`,
	} {
		s := rankStack(t)
		proposed(t, s, ProposePanelTool, args)
		text, card, failed := proposed(t, s, ProposePanelTool, args)
		var p panels.Panel
		if failed || json.Unmarshal([]byte(card), &p) != nil || len(p.Pieces) != 1 || !strings.Contains(card, want) {
			t.Errorf("%s\n%s\n%s", args, text, card)
		}
	}
}

// A panel with no layout has none to lose: its refusal stands, and its tool is not asked again and again.
func TestPropose_ASimpleDraftRefusedTwiceIsNotTriedAgain(t *testing.T) {
	s := rankStack(t)
	var calls atomic.Int32
	home := startHomeServer(t).Config.Handler
	counted := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if strings.Contains(string(body), `"tools/call"`) {
			calls.Add(1)
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		home.ServeHTTP(w, r)
	}))
	t.Cleanup(counted.Close)
	if status, out := call(t, s, http.MethodPost, RouteMCPServers, `{"name":"shed","url":"`+counted.URL+`/mcp","trust":"allow"}`); status != http.StatusCreated {
		t.Fatalf("%d %v", status, out)
	}
	waitFor(t, "the shed server to be ready", func() bool {
		return slices.ContainsFunc(s.toolsNow().pool.Tools(), func(tl stacksdk.DynamicTool) bool { return tl.Name == "mcp__shed__list_disks" })
	})
	const simple = `{"title":"x","tool":"mcp__shed__list_disks","sort":"-stars"}`
	for tool, args := range map[string]string{ProposePanelTool: simple, ProposeBoardTool: `{"title":"x","sections":[{"title":"s","panels":[` + simple + `]}]}`} {
		var each []int32
		for range 3 {
			before := calls.Load()
			if text, _, failed := proposed(t, s, tool, args); !failed || !strings.Contains(text, "stars") {
				t.Fatalf("%s: %s", tool, text)
			}
			each = append(each, calls.Load()-before)
		}
		if !slices.Equal(each, []int32{1, 1, 1}) {
			t.Errorf("%s called its tool %v times", tool, each)
		}
	}
}
