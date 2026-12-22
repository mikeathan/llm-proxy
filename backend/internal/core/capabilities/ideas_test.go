package capabilities

import (
	"slices"
	"testing"

	"llm-proxy-stacks/sdk"

	"llm-proxy/models"
)

// everything is a chat that is shown every tool, with a range to scan and a source to read.
func everything() Facts {
	v := visibleAll()
	for _, t := range []string{models.ToolDraftSetup, stacksdk.ProposePanelTool, stacksdk.ProposeBoardTool, stacksdk.ProposeWidgetTool, stacksdk.ProposeWatchTool, stacksdk.ProposeScriptTool, stacksdk.ProposeSourceTool, "source__jellyfin"} {
		v[t] = true
	}
	return Facts{Workspace: "ws", Visible: v, DeclaredRanges: []string{"10.0.0.0/24"},
		Unattended: map[string]bool{models.ToolNetworkScan: true, models.ToolNetworkFindings: true, models.ToolWeather: true},
		Services: []Service{{Kind: ServiceHTTP, Name: "jellyfin", Status: ServiceReady, Panel: true, Tools: []Part{{Name: "source__jellyfin"}},
			Reads: []Part{{Name: "sizes"}}, ScriptReads: []Part{{Name: "sizes", About: "size of each item"}}}}}
}

// A title whose sentence no line offers would silently never show, so every one of the table must be found when everything is there.
func TestIdeas_EveryTitleIsForASentenceThePanelOffers(t *testing.T) {
	got := BuildPanel(everything()).Ideas
	if len(got) != len(ideaTable) {
		t.Fatalf("%d groups, want %d", len(got), len(ideaTable))
	}
	for i, g := range ideaTable {
		for _, d := range g.ideas {
			if !slices.ContainsFunc(got[i].Ideas, func(x Idea) bool { return x.Title == d.title && x.Say != "" }) {
				t.Errorf("%s: %q is offered by no line", g.id, d.title)
			}
		}
	}
	if from := got[1].Ideas[1]; from.Say != "Make a dashboard panel from jellyfin" {
		t.Errorf("a service's own name is in its idea: %+v", from)
	}
}

func TestIdeas_NothingThatCannotBeDoneHere(t *testing.T) {
	f := everything()
	delete(f.Visible, stacksdk.ProposeWidgetTool)
	delete(f.Unattended, models.ToolNetworkScan)
	f.DeclaredRanges = nil
	for _, g := range BuildPanel(f).Ideas {
		if g.ID == "make" {
			t.Errorf("widgets are off: %+v", g)
		}
		for _, x := range g.Ideas {
			if x.Say == sayAutoScan || x.Say == "Scan my network for devices" {
				t.Errorf("no range and no unattended scan: %+v", x)
			}
		}
	}
	if got := BuildPanel(Facts{Workspace: "ws"}).Ideas; len(got) != 0 {
		t.Errorf("a chat that is shown nothing has no ideas: %+v", got)
	}
}

// The tool travels with the sentence, so a small model picks the draft tool the owner meant.
func TestIdeas_CarryTheToolOfTheirLine(t *testing.T) {
	if first := BuildPanel(everything()).Ideas[0].Ideas[0]; first.Tool != stacksdk.ProposeWidgetTool || first.Say != sayWidgetGauge {
		t.Errorf("%+v", first)
	}
}
