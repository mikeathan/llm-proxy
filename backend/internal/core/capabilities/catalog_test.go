package capabilities

import (
	"strings"
	"testing"
	"time"

	"llm-proxy/models"
)

// Every built-in tool is either on a line of the panel or left out on purpose with a reason, so a new tool cannot be forgotten (ADR-0101).
func TestPanel_EveryCatalogToolIsOnALineOrLeftOutOnPurpose(t *testing.T) {
	onLine := map[string]bool{}
	for _, d := range panelTable {
		for _, tool := range d.tools {
			onLine[tool] = true
		}
	}
	for _, category := range models.ToolCategories() {
		for _, tool := range models.ToolsInCategory(category) {
			reason, left := notOnPanel[tool]
			switch {
			case onLine[tool] && left:
				t.Errorf("%q is on a line and also left out", tool)
			case !onLine[tool] && !left:
				t.Errorf("%q is neither on a line nor in notOnPanel: decide how the owner sees it", tool)
			case left && strings.TrimSpace(reason) == "":
				t.Errorf("%q is left out with no reason", tool)
			}
		}
	}
}

// Every line lands in an area the panel shows: a tool whose category has no area would be dropped without a word.
func TestPanel_EveryLineHasAnAreaThePanelShows(t *testing.T) {
	shown := map[string]bool{}
	for _, a := range areaTitles {
		shown[a.id] = true
	}
	for _, d := range panelTable {
		if !shown[d.areaOf()] {
			t.Errorf("%q lands in area %q, which the panel does not show", d.label, d.areaOf())
		}
	}
}

// A line's area follows its tool's catalog category, so memory and the newsroom have areas of their own and host_check sits under This
// computer.
func TestPanel_AreasFollowTheCatalog(t *testing.T) {
	p := BuildPanel(Facts{Workspace: "ws", Visible: visibleAll(), DeclaredRanges: []string{"10.0.0.0/24"}})
	for area, label := range map[string]string{
		"memory": "Recall", "newsroom": "Follow news", "computer": "Check this computer", "web": "Search the web",
		"terminal": "Run a command", "reminders": "List my reminders", "network": "Hear what the radio",
	} {
		item(t, p, area, label)
	}
}

// An area whose every line is off with nowhere to fix it says nothing useful, so it is left out; one with a fix stays.
func TestPanel_AnAreaWithNothingToOfferIsLeftOut(t *testing.T) {
	v := visibleAll()
	delete(v, models.ToolTerminalExecute)
	p := BuildPanel(Facts{Workspace: "ws", Visible: v})
	if hasArea(p, "terminal") {
		t.Fatalf("an all-off area is shown: %+v", p.Areas)
	}
	p = BuildPanel(Facts{Workspace: "ws", Visible: v, Fixes: map[string]string{models.ToolTerminalExecute: "x"}, FixTos: map[string]string{models.ToolTerminalExecute: FixToGuardrails}})
	if !hasArea(p, "terminal") {
		t.Fatalf("an area with a fix is left out")
	}
}

func hasArea(p Panel, id string) bool {
	for _, a := range p.Areas {
		if a.ID == id {
			return true
		}
	}
	return false
}

var now = time.Date(2026, 12, 3, 14, 0, 0, 0, time.UTC)

func dataFacts() Facts {
	return Facts{
		Workspace: "ws", Visible: visibleAll(), DeclaredRanges: []string{"192.168.50.0/24"}, Now: now,
		GrantedFolders: []string{"/Users/me/notes", "/srv/media"},
		NewDevices:     []Device{{Address: "192.168.50.31", Name: "Doorbell", Seen: now.Add(-26 * time.Hour)}, {Address: "192.168.50.23", Seen: now.Add(-2 * time.Hour)}},
		Findings:       &Findings{At: now.Add(-12 * time.Hour), New: 3},
		FailedRuns:     []Run{{Automation: "nightly-scan", At: now.Add(-12 * time.Hour)}},
	}
}

// A line offers sentences built from the owner's own things: a scan of each new device by its address, the granted folders, the new
// findings. A device's name is a note beside the sentence and never in it (ADR-0096).
func TestPanel_LinesSuggestFromTheOwnersData(t *testing.T) {
	p := BuildPanel(dataFacts())
	scan := item(t, p, "network", "Scan a device")
	if len(scan.More) != 2 || scan.More[0].Say != "Scan 192.168.50.31" || scan.More[0].Note != "Doorbell · first seen Wed" {
		t.Fatalf("scan more = %+v", scan.More)
	}
	if scan.More[1].Note != "first seen today" {
		t.Fatalf("an unnamed device's note = %q", scan.More[1].Note)
	}
	folders := item(t, p, "files", "Look in a folder you granted")
	if len(folders.More) != 2 || folders.More[0].Say != "What is in /Users/me/notes?" {
		t.Fatalf("folders more = %+v", folders.More)
	}
	if got := item(t, p, "network", "Read what the last audit found").More; len(got) != 1 || got[0].Say != "Explain the 3 new findings from the last network audit" {
		t.Fatalf("findings more = %+v", got)
	}
	for _, a := range p.Areas {
		for _, it := range a.Items {
			for _, m := range it.More {
				if strings.Contains(m.Say, "Doorbell") {
					t.Errorf("a device name reached a sentence: %q", m.Say)
				}
			}
		}
	}
}

// A day reads "today", then a weekday within the week, then a date, so a device first seen weeks ago never reads as this week's.
func TestDay_TodayWeekdayThenDate(t *testing.T) {
	for at, want := range map[time.Time]string{now.Add(-time.Hour): "today", now.Add(-26 * time.Hour): "Wed", now.Add(-20 * 24 * time.Hour): "13 Nov"} {
		if got := day(at, now); got != want {
			t.Errorf("day(%s) = %q, want %q", at, got, want)
		}
	}
}

// A hidden tool offers nothing from the data: no scan of a new device when the chat cannot scan.
func TestPanel_DataSuggestionsNeedTheToolShown(t *testing.T) {
	f := dataFacts()
	delete(f.Visible, models.ToolNetworkScan)
	delete(f.Visible, models.ToolNetworkFindings)
	p := BuildPanel(f)
	if got := item(t, p, "network", "Scan a device").More; len(got) != 0 {
		t.Fatalf("hidden scan suggests %+v", got)
	}
	for _, l := range p.Look {
		if l.Say != "" {
			t.Errorf("a look item says %q while its tool is hidden", l.Say)
		}
	}
}

// "Worth a look" is a failed run (a link, never a sentence), the new findings and the new devices, three at most.
func TestPanel_WorthALook(t *testing.T) {
	p := BuildPanel(dataFacts())
	if len(p.Look) != 3 {
		t.Fatalf("look = %+v", p.Look)
	}
	if run := p.Look[0]; run.Text != "nightly-scan failed" || run.To != ToAutomations || run.Say != "" || run.Note != "today 02:00" {
		t.Fatalf("run = %+v", run)
	}
	if got := p.Look[1]; got.Text != "3 new findings in the last audit" || got.Say == "" {
		t.Fatalf("findings = %+v", got)
	}
	if got := p.Look[2]; got.Text != "2 new devices on the network" || got.Say != "Scan 192.168.50.31" || got.Note != "Doorbell" {
		t.Fatalf("devices = %+v", got)
	}
	if got := BuildPanel(Facts{Workspace: "ws", Visible: visibleAll(), Now: now}).Look; len(got) != 0 {
		t.Fatalf("nothing new, nothing to look at: %+v", got)
	}
}

// A connector's /can reply leaves the house: it carries no look item and no data suggestion.
func TestRenderPanel_BriefLeavesOutTheOwnersData(t *testing.T) {
	out := RenderPanel(BuildPanel(dataFacts()), true)
	for _, leak := range []string{"192.168.50.31", "Doorbell", "nightly-scan", "/srv/media"} {
		if strings.Contains(out, leak) {
			t.Errorf("a connector reply names %q:\n%s", leak, out)
		}
	}
	full := RenderPanel(BuildPanel(dataFacts()), false)
	if !strings.Contains(full, "nightly-scan failed") || strings.Contains(full, "Doorbell") {
		t.Errorf("the chat's own /can should list the look items and never a device name:\n%s", full)
	}
}

// A failed follow-up is not an automation: its line says so plainly and opens Reminders, never an empty Automations page.
func TestLookFailedFollowUpOpensReminders(t *testing.T) {
	f := Facts{Now: time.Now(), FailedRuns: []Run{{Automation: "followup-fu-68b9", At: time.Now(), FollowUp: true}}}
	got := lookOf(f)
	if len(got) != 1 || got[0].Text != "A follow-up failed" || got[0].To != ToReminders {
		t.Fatalf("look = %+v", got)
	}
}
