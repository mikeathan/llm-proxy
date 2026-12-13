package capabilities

import (
	"fmt"
	"strings"
	"time"

	"llm-proxy/models"
)

// The owner's own data on the panel (ADR-0101): sentences built by code around addresses, counts and the folders the owner granted, and
// what is worth a look now. Nothing here is model text or text a device wrote. A device's name is only ever a Note, shown beside a sentence
// and never in it, because a sentence goes to the model (ADR-0096).

// Hint is one more sentence for a line: Say goes in the message box, Note is shown beside it only.
type Hint struct {
	Say  string `json:"say"`
	Note string `json:"note,omitempty"`
}

// Look is one thing worth a look: a sentence to send (Say), or a screen to open (To), with a note shown beside it.
type Look struct {
	Text string `json:"text"`
	Say  string `json:"say,omitempty"`
	To   string `json:"to,omitempty"`
	Note string `json:"note,omitempty"`
}

// ToAutomations is the Automations page, where a failed run is read; ToReminders is the Reminders page, where a failed follow-up is.
const (
	ToAutomations = "automations"
	ToReminders   = "reminders"
)

// Device is a device the network audit reports as new (netaudit.NewDeviceIsNews): its address, the name the owner gave it (screen only), and
// when it was first seen.
type Device struct {
	Address string
	Name    string
	Seen    time.Time
}

// Findings is the latest network audit: when it ran and how many of its open findings are new.
type Findings struct {
	At  time.Time
	New int
}

// Run is an automation whose latest run failed.
type Run struct {
	Automation string
	At         time.Time
	// FollowUp marks a follow-up the assistant set for itself: a one-off run that is not on the Automations page, its failure is read on Reminders.
	FollowUp bool
}

// Bounds on what the data adds.
const (
	maxHints = 3
	maxLook  = 3
)

func fixedHints(says ...string) func(Facts) []Hint {
	return func(Facts) []Hint {
		out := make([]Hint, 0, len(says))
		for _, s := range says {
			out = append(out, Hint{Say: s})
		}
		return out
	}
}

func folderHints(f Facts) []Hint {
	var out []Hint
	for _, path := range f.GrantedFolders {
		if len(out) == maxHints {
			break
		}
		out = append(out, Hint{Say: "What is in " + path + "?"})
	}
	return out
}

func deviceHints(f Facts) []Hint {
	var out []Hint
	for _, d := range f.NewDevices {
		if len(out) == maxHints {
			break
		}
		out = append(out, Hint{Say: "Scan " + d.Address, Note: deviceNote(d, f.Now)})
	}
	return out
}

func deviceNote(d Device, now time.Time) string {
	seen := "first seen " + day(d.Seen, now)
	if d.Name == "" {
		return seen
	}
	return d.Name + " · " + seen
}

func findingHints(f Facts) []Hint {
	if f.Findings == nil || f.Findings.New == 0 {
		return nil
	}
	return []Hint{{Say: newFindingsSay(f.Findings.New), Note: "audit " + when(f.Findings.At, f.Now)}}
}

func newFindingsSay(n int) string {
	return fmt.Sprintf("Explain the %d new %s from the last network audit", n, plural(n, "finding", "findings"))
}

// lookOf is what is worth a look, a failed run first: it needs the owner, then what changed on the network.
func lookOf(f Facts) []Look {
	var out []Look
	for _, r := range f.FailedRuns {
		l := Look{Text: r.Automation + " failed", To: ToAutomations, Note: when(r.At, f.Now)}
		if r.FollowUp {
			l.Text, l.To = "A follow-up failed", ToReminders
		}
		out = append(out, l)
	}
	if f.Findings != nil && f.Findings.New > 0 {
		l := Look{Text: fmt.Sprintf("%d new %s in the last audit", f.Findings.New, plural(f.Findings.New, "finding", "findings")), Note: when(f.Findings.At, f.Now)}
		if f.Visible[models.ToolNetworkFindings] {
			l.Say = newFindingsSay(f.Findings.New)
		}
		out = append(out, l)
	}
	if n := len(f.NewDevices); n > 0 {
		first := f.NewDevices[0]
		l := Look{Text: fmt.Sprintf("%d new %s on the network", n, plural(n, "device", "devices")), Note: first.Name}
		if f.Visible[models.ToolNetworkScan] && len(f.DeclaredRanges) > 0 {
			l.Say = "Scan " + first.Address
		}
		out = append(out, l)
	}
	return out[:min(len(out), maxLook)]
}

// day is "today" for the same date as now, the weekday within the last six days, else the date; when adds the time. Both read in now's
// zone.
func day(t, now time.Time) string {
	t = t.In(now.Location())
	if y, m, d := t.Date(); y == now.Year() && m == now.Month() && d == now.Day() {
		return "today"
	}
	if now.Sub(t) < 6*24*time.Hour {
		return t.Format("Mon")
	}
	return t.Format("2 Jan")
}

func when(t, now time.Time) string {
	return day(t, now) + " " + t.In(now.Location()).Format("15:04")
}

// renderLook and renderHints are the owner's data in the chat's own /can reply; a connector's brief reply leaves both out.
func renderLook(b *strings.Builder, look []Look) {
	if len(look) == 0 {
		return
	}
	b.WriteString("Worth a look\n")
	for _, l := range look {
		fmt.Fprintf(b, "- %s", l.Text)
		if l.Say != "" {
			fmt.Fprintf(b, ". Say: %q", l.Say)
		}
		b.WriteString("\n")
	}
}

func renderHints(b *strings.Builder, hints []Hint) {
	for _, h := range hints {
		fmt.Fprintf(b, "; or %q", strings.TrimSpace(h.Say))
	}
}
