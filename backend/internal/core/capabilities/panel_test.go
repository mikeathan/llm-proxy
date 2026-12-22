package capabilities

import (
	"strings"
	"testing"

	"llm-proxy-stacks/sdk"

	"llm-proxy/models"
)

func visibleAll() map[string]bool {
	v := map[string]bool{}
	for _, d := range panelTable {
		for _, t := range d.tools {
			v[t] = true
		}
	}
	return v
}

func item(t *testing.T, p Panel, area, label string) Item {
	t.Helper()
	for _, a := range p.Areas {
		if a.ID != area {
			continue
		}
		for _, it := range a.Items {
			if strings.HasPrefix(it.Label, label) {
				return it
			}
		}
	}
	t.Fatalf("no %q in area %q: %+v", label, area, p)
	return Item{}
}

func TestBuildPanelEveryToolInTheTableIsABuiltIn(t *testing.T) {
	for _, d := range panelTable {
		for _, tool := range d.tools {
			if _, ok := models.SpecOf(tool); !ok {
				t.Errorf("%q names %q, which is not a built-in tool", d.label, tool)
			}
		}
	}
}

func TestBuildPanelAllVisibleIsReadyWithTheScopeShown(t *testing.T) {
	p := BuildPanel(Facts{Workspace: "ws", Visible: visibleAll(), GrantedFolders: []string{"/a/notes"}, DeclaredRanges: []string{"192.168.1.0/24"}})
	if got := item(t, p, "network", "Scan a device").Status; got != StatusReady {
		t.Fatalf("scan = %s", got)
	}
	if got := item(t, p, "network", "Scan a device").Detail; !strings.Contains(got, "192.168.1.0/24") {
		t.Fatalf("detail = %q", got)
	}
	if got := item(t, p, "files", "Look in a folder you granted"); got.Status != StatusReady || !strings.Contains(got.Detail, "/a/notes") {
		t.Fatalf("granted = %+v", got)
	}
	if p.Ready == 0 || p.Ready+p.NeedsYou+p.Off != countItems(p) {
		t.Fatalf("counts do not add up: %+v", p)
	}
}

func TestBuildPanelNoRangesAndNoFoldersNeedYou(t *testing.T) {
	p := BuildPanel(Facts{Workspace: "ws", Visible: visibleAll()})
	scan := item(t, p, "network", "Scan a device")
	if scan.Status != StatusNeedsYou || !strings.Contains(scan.Fix, "scan range") {
		t.Fatalf("scan = %+v", scan)
	}
	if got := item(t, p, "files", "Look in a folder you granted"); got.Status != StatusNeedsYou || got.Fix == "" {
		t.Fatalf("granted = %+v", got)
	}
}

func TestBuildPanelAHiddenToolFollowsWhatTheChatIsShown(t *testing.T) {
	v := visibleAll()
	delete(v, models.ToolHostCheck)
	delete(v, models.ToolScheduleReminder)
	p := BuildPanel(Facts{Workspace: "ws", Visible: v, Fixes: map[string]string{models.ToolHostCheck: "Run a network audit first."}, DeclaredRanges: []string{"10.0.0.0/8"}})
	if got := item(t, p, "computer", "Check this computer"); got.Status != StatusNeedsYou || got.Fix != "Run a network audit first." {
		t.Fatalf("host = %+v", got)
	}
	if got := item(t, p, "reminders", "Remind me"); got.Status != StatusOff || got.Fix == "" {
		t.Fatalf("reminder = %+v", got)
	}
}

func TestBuildPanelOffProfilesAreListedWithWhereToSwitchThemOn(t *testing.T) {
	p := BuildPanel(Facts{Workspace: "ws", Visible: visibleAll(), DeclaredRanges: []string{"10.0.0.0/8"}, Profiles: []Profile{
		{Name: "ports", Label: "Port scan", On: true},
		{Name: "services", Label: "Services and versions", On: false, Fix: "Switch it on in the network audit settings."},
	}})
	if got := item(t, p, "network", "Services and versions"); got.Label != "Services and versions" || got.Status != StatusOff || got.Fix == "" || got.FixTo != FixToProfiles {
		t.Fatalf("profile = %+v", got)
	}
}

func TestRenderPanelListsEachAreaWithItsStatusAndFix(t *testing.T) {
	v := visibleAll()
	delete(v, models.ToolScheduleReminder)
	p := BuildPanel(Facts{Workspace: "ws", Visible: v})
	out := RenderPanel(p, false)
	for _, want := range []string{"Files", "Network", "Ready:", "Needs you:", "Add a scan range", "Not available:"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
}

func TestRenderPanelBriefLeavesOutWhereThingsAre(t *testing.T) {
	p := BuildPanel(Facts{Workspace: "secret-ws", Visible: visibleAll(), GrantedFolders: []string{"/home/me/private"}, DeclaredRanges: []string{"10.1.2.0/24"}})
	out := RenderPanel(p, true)
	for _, leak := range []string{"secret-ws", "/home/me/private", "10.1.2.0/24"} {
		if strings.Contains(out, leak) {
			t.Errorf("a connector reply names %q:\n%s", leak, out)
		}
	}
	if !strings.Contains(out, "Network") {
		t.Fatalf("areas missing:\n%s", out)
	}
}

func TestBuildPanelFixesCarryWhereTheyAreMade(t *testing.T) {
	v := visibleAll()
	delete(v, models.ToolHostCheck)
	p := BuildPanel(Facts{Workspace: "ws", Visible: v, Fixes: map[string]string{models.ToolHostCheck: "x"}, FixTos: map[string]string{models.ToolHostCheck: FixToGuardrails}})
	if got := item(t, p, "computer", "Check this computer").FixTo; got != FixToGuardrails {
		t.Fatalf("host fixTo = %q", got)
	}
	if got := item(t, p, "files", "Look in a folder you granted").FixTo; got != FixToGrants {
		t.Fatalf("folders fixTo = %q", got)
	}
	if got := item(t, p, "network", "Scan a device").FixTo; got != FixToScanRanges {
		t.Fatalf("scan fixTo = %q", got)
	}
}

func countItems(p Panel) int {
	n := 0
	for _, a := range p.Areas {
		n += len(a.Items)
	}
	return n
}

// Every line that is ready says what to type to use it, and no other line does: a line waiting on the owner points at its fix instead.
func TestBuildPanel_OnlyAReadyLineHasASentenceToSay(t *testing.T) {
	all := map[string]bool{}
	for _, d := range panelTable {
		for _, tool := range d.tools {
			all[tool] = true
		}
	}
	all["source__jellyfin"] = true
	all[models.ToolDraftSetup], all[stacksdk.ProposePanelTool], all[stacksdk.ProposeSourceTool], all[stacksdk.ProposeWatchTool], all[stacksdk.ProposeBoardTool], all[stacksdk.ProposeScriptTool], all[stacksdk.ProposeWidgetTool] = true, true, true, true, true, true, true
	jellyfin := []Service{{Kind: ServiceHTTP, Name: "jellyfin", Status: ServiceReady, Reads: []Part{{Name: "counts"}}, Tools: []Part{{Name: "source__jellyfin"}}}}
	ready := BuildPanel(Facts{Workspace: "w", Visible: all, GrantedFolders: []string{"/a"}, DeclaredRanges: []string{"10.0.0.0/24"}, Services: jellyfin})
	for _, a := range ready.Areas {
		for _, it := range a.Items {
			if it.Status != StatusReady || strings.TrimSpace(it.Try) == "" {
				t.Errorf("%q: status %s, try %q", it.Label, it.Status, it.Try)
			}
		}
	}
	waiting := BuildPanel(Facts{Workspace: "w", Visible: all})
	for _, a := range waiting.Areas {
		for _, it := range a.Items {
			if it.Status != StatusReady && it.Try != "" {
				t.Errorf("%q waits on the owner but has a sentence: %q", it.Label, it.Try)
			}
		}
	}
	if out := RenderPanel(ready, false); !strings.Contains(out, `Say: "Look for secrets in agent files"`) {
		t.Errorf("connector text has no sentence to say:\n%s", out)
	}
}

// The request log reaches the panel as plain lines, the most refused first, a few at most, and nothing refused adds nothing.
func TestBuildPanel_AskedButNotSetUpIsPlainLines(t *testing.T) {
	f := Facts{Workspace: "ws", Refusals: []models.DraftRefusal{
		{Tool: "radio_digest", Kind: RefusedToolOff, Count: 3},
		{Kind: RefusedSchedule, Count: 2},
		{Tool: "no_such_tool", Kind: RefusedToolUnknown, Count: 1},
		{Tool: "a", Kind: RefusedToolOff, Count: 1}, {Tool: "b", Kind: RefusedToolOff, Count: 1}, {Tool: "c", Kind: RefusedToolOff, Count: 1},
	}}
	p := BuildPanel(f)
	if len(p.Asked) != maxAsked {
		t.Fatalf("asked = %d lines, want at most %d: %+v", len(p.Asked), maxAsked, p.Asked)
	}
	if p.Asked[0].Count != 3 || !strings.Contains(p.Asked[0].Text, "radio_digest") || !strings.Contains(p.Asked[0].Text, "off") {
		t.Errorf("first line = %+v", p.Asked[0])
	}
	if !strings.Contains(p.Asked[1].Text, "schedule") {
		t.Errorf("second line = %+v", p.Asked[1])
	}
	if got := BuildPanel(Facts{Workspace: "ws"}).Asked; len(got) != 0 {
		t.Errorf("nothing refused, nothing asked: %+v", got)
	}
}

// A refused tool that can be turned on from a screen carries that screen's place, so the line is a way forward and not a dead end. The place is
// the one the panel's own line for the tool names (Facts.FixTos); a tool with no place, and every other kind of refusal, carries none.
func TestBuildPanel_AskedLineCarriesWhereTheToolIsTurnedOn(t *testing.T) {
	f := Facts{Workspace: "ws",
		Fixes:  map[string]string{"radio_digest": "Turn on the radio sensor."},
		FixTos: map[string]string{"radio_digest": "guardrails"},
		Refusals: []models.DraftRefusal{
			{Tool: "radio_digest", Kind: RefusedToolOff, Count: 3},
			{Tool: "weather", Kind: RefusedToolOff, Count: 2},
			{Kind: RefusedSchedule, Count: 1},
		}}
	asked := BuildPanel(f).Asked
	if len(asked) != 3 || asked[0].FixTo != "guardrails" || asked[1].FixTo != "" || asked[2].FixTo != "" {
		t.Fatalf("asked = %+v", asked)
	}
}
