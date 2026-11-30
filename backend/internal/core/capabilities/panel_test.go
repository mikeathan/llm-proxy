package capabilities

import (
	"strings"
	"testing"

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
	ready := BuildPanel(Facts{Workspace: "w", Visible: all, GrantedFolders: []string{"/a"}, DeclaredRanges: []string{"10.0.0.0/24"}})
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
