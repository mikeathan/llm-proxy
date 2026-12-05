package capabilities

import (
	"strings"
	"testing"

	"llm-proxy/models"
)

func hintSays(it Item) string {
	var b strings.Builder
	for _, m := range it.More {
		b.WriteString(m.Say + "\n")
	}
	return b.String()
}

func TestHints_ReadOnlyLinesOfferFixedSentences(t *testing.T) {
	p := BuildPanel(Facts{Workspace: "ws", Visible: visibleAll()})
	for area, labels := range map[string][]string{
		"computer": {"See what uses CPU and memory", "Check this computer for changes"},
		"web":      {"Weather at my place"},
		"network":  {"Hear what the radio picked up"},
	} {
		for _, l := range labels {
			it := item(t, p, area, l)
			if len(it.More) == 0 || len(it.More) > maxHints {
				t.Errorf("%s: %d sentences, want 1 to %d", l, len(it.More), maxHints)
			}
			for _, m := range it.More {
				if m.Say == "" || m.Say == it.Try {
					t.Errorf("%s: a sentence that is empty or only repeats the first: %q", l, m.Say)
				}
			}
		}
	}
	proc := hintSays(item(t, p, "computer", "See what uses CPU and memory"))
	if !strings.Contains(proc, "RAM") || !strings.Contains(strings.ToLower(proc), "program") || !strings.Contains(strings.ToLower(proc), "slow") {
		t.Errorf("the process line is found by RAM, program and slow: %q", proc)
	}
}

func TestHints_ASentenceNamingAnotherToolNeedsThatToolShown(t *testing.T) {
	v := visibleAll()
	delete(v, models.ToolScheduleReminder)
	p := BuildPanel(Facts{Workspace: "ws", Visible: v})
	if got := hintSays(item(t, p, "web", "Weather at my place")); strings.Contains(strings.ToLower(got), "remind") {
		t.Errorf("a reminder is offered with no reminder tool: %q", got)
	}
	p = BuildPanel(Facts{Workspace: "ws", Visible: visibleAll()})
	if got := hintSays(item(t, p, "web", "Weather at my place")); !strings.Contains(strings.ToLower(got), "remind") {
		t.Errorf("a reminder is offered when the tool is shown: %q", got)
	}
}

func TestHints_WeeklyReviewNamesOnlyWhatCanBeRead(t *testing.T) {
	p := BuildPanel(Facts{Workspace: "ws", Visible: visibleAll()})
	got := hintSays(item(t, p, "reminders", "List my reminders"))
	for _, want := range []string{"weekly review", "reminders", "audit", "weather"} {
		if !strings.Contains(strings.ToLower(got), want) {
			t.Errorf("missing %q in %q", want, got)
		}
	}
	v := map[string]bool{models.ToolListReminders: true}
	if got := hintSays(item(t, BuildPanel(Facts{Workspace: "ws", Visible: v}), "reminders", "List my reminders")); strings.Contains(got, "weekly review") {
		t.Errorf("one source is not a review: %q", got)
	}
	v[models.ToolNetworkFindings] = true
	got = hintSays(item(t, BuildPanel(Facts{Workspace: "ws", Visible: v}), "reminders", "List my reminders"))
	if !strings.Contains(got, "weekly review") || strings.Contains(strings.ToLower(got), "weather") {
		t.Errorf("only the sources shown are named: %q", got)
	}
}
