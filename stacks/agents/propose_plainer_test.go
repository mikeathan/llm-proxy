package agents

import (
	"encoding/json"
	"strings"
	"testing"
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
