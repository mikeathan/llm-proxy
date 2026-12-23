package agents

import (
	"encoding/json"
	"strings"
	"testing"
)

const filmColumns = `"columns":[{"label":"Rank","path":"rank"},{"label":"Film","path":"name"},{"label":"Plays","path":"play_count"}]`

// Rankings LFM2.5 lost on 2026-12-23 (4 of 10), each for a part that can only mean one thing.
func TestProposePanel_LostRankingsAreRead(t *testing.T) {
	s := rankStack(t)
	const head = `{"title":"Top","tool":"source__jellyfin","args":{"read":"films"},"sort":"-play_count","top":5,`
	for name, args := range map[string]string{
		"the object around the list":        head + `"pieces":[{"kind":"table","title":"Ranked","path":"answer",` + filmColumns + `}]}`,
		"a count beside a table":            head + `"total":"count","pieces":[{"kind":"table","title":"Ranked","path":"answer.items",` + filmColumns + `}]}`,
		"a tool misnamed on the panel only": `{"title":"Top","tool":"source","args":{"read":"films"},"sort":"-play_count","top":5,"pieces":[{"kind":"table","title":"Ranked","tool":"source__jellyfin","path":"items",` + filmColumns + `}]}`,
		"the source by two names":           `{"title":"Top","tool":"jellyfin","args":{"read":"films"},"sort":"-play_count","top":5,"pieces":[{"kind":"table","title":"Ranked","tool":"source__jellyfin","path":"items",` + filmColumns + `}]}`,
		"columns of a numbered row":         head + `"pieces":[{"kind":"table","title":"Ranked","path":"answer.items","columns":[{"label":"Rank","path":"0"},{"label":"Film","path":"1.name"},{"label":"Plays","path":"1.play_count"}]}]}`,
		"columns of the first item":         head + `"pieces":[{"kind":"table","title":"Ranked","path":"answer.items","columns":[{"label":"Rank","path":"items[0].rank"},{"label":"Film","path":"items[0].name"},{"label":"Plays","path":"answer.items[0].play_count"}]}]}`,
		"a list with columns":               head + `"pieces":[{"kind":"list","title":"Ranked","path":"answer.items",` + filmColumns + `}]}`,
		"a list with nothing named":         head + `"pieces":[{"kind":"list","title":"Ranked","path":"answer.items"}]}`,
	} {
		res, err := s.CallDynamic(t.Context(), ProposePanelTool, json.RawMessage(args))
		if err != nil || res.IsError {
			t.Errorf("%s: %v %s", name, err, res.Text)
			continue
		}
		p, _ := drafted(t, s, args)
		if ok, how := judgeTop(scriptEvalGot{pieces: shownPieces(t, s, p)}); !ok {
			t.Errorf("%s: %s %+v", name, how, p.Pieces)
		}
	}
}

// What stays open is refused with the words that settle it, never with ones that are not true.
func TestProposePanel_AnOpenRankingIsRefusedInTrueWords(t *testing.T) {
	const head = `{"title":"Top","tool":"source__jellyfin","args":{"read":"films"},"sort":"-play_count","top":5,`
	for name, c := range map[string]struct{ args, want string }{
		"a sum of which value":   {head + `"total":"sum","pieces":[{"kind":"table","title":"Ranked","path":"answer.items",` + filmColumns + `}]}`, `total is a number of its own`},
		"no such place":          {head + `"pieces":[{"kind":"table","title":"Ranked","path":"data",` + filmColumns + `}]}`, `the answer has a list at "answer.items"`},
		"a column of other rows": {head + `"pieces":[{"kind":"table","title":"Ranked","path":"answer.items","columns":[{"label":"Artist","path":"artist.name"}]}]}`, "no row has anything for Artist"},
		"arguments of two tools": {`{"title":"Top","tool":"nothing","args":{"read":"films"},"pieces":[{"kind":"table","tool":"source__jellyfin","path":"items",` + filmColumns + `},{"kind":"table","tool":"mcp__home__list_disks","path":"disks"}]}`, "needs its read in args"},
	} {
		s := rankStack(t) // of its own: a layout lost twice is built from the answer
		res, err := s.CallDynamic(t.Context(), ProposePanelTool, json.RawMessage(c.args))
		if err != nil || !res.IsError || !strings.Contains(res.Text, c.want) {
			t.Errorf("%s: %v %s", name, err, res.Text)
		}
	}
}

// The first five as they came are not a ranking: the owner's card says so, and so must the answer to the model, which can still put it right.
func TestProposePanel_ATopWithoutASortIsSaidToTheModel(t *testing.T) {
	s := rankStack(t)
	for _, args := range []string{
		`{"title":"x","tool":"source__jellyfin","args":{"read":"films"},"top":5}`,
		`{"title":"x","tool":"source__jellyfin","args":{"read":"films"},"pieces":[{"kind":"table","path":"items"}],"top":5}`,
	} {
		if _, text := drafted(t, s, args); !strings.Contains(text, `in the order they came, which is no ranking: for one add "sort"`) {
			t.Errorf("%s", text)
		}
	}
	if _, text := drafted(t, s, `{"title":"x","tool":"source__jellyfin","args":{"read":"films"},"sort":"-play_count","top":5}`); strings.Contains(text, "no ranking") {
		t.Errorf("%s", text)
	}
}
