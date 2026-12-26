package netaudit

import (
	"slices"

	"llm-proxy/models"
)

// maxNextSteps is how many kinds of problem the overview lists: enough to act on, few enough to read.
const maxNextSteps = 4

// NextStep is one thing worth doing: a kind of problem with its fix in one short line (StepAction), and how many places it was found in. Every word is this program's
// own; Key is the first place, for the link to it.
type NextStep struct {
	Check     string `json:"check"`
	Title     string `json:"title"`
	Fix       string `json:"fix"`
	Severity  string `json:"severity"`
	Places    int    `json:"places"`
	Exploited bool   `json:"exploited,omitempty"`
	Key       string `json:"key"`
}

// NextStepsOf groups the open problems by what fixes them and returns the few to deal with first, and how many more kinds there are. An
// open port and a low or informational note are not steps: the Findings card has them. Nor is a stopped monitor: the overview names it itself. Worst severity first, a flaw known to be
// exploited before the rest of its severity, then the one found in most places.
func NextStepsOf(visible []models.ScanFinding) ([]NextStep, int) {
	at := map[string]int{}
	steps := []NextStep{}
	for _, f := range visible {
		if f.Check == CheckOpenPort || f.Check == CheckMonitorStalled || severityRank(f.Severity) < severityRank(SeverityMedium) {
			continue
		}
		group := RemediationFor(f.Check)
		if group == "" {
			group = f.Check
		}
		i, seen := at[group]
		if !seen {
			i, at[group] = len(steps), len(steps)
			steps = append(steps, NextStep{Check: f.Check, Title: CheckTitle(f.Check), Fix: StepAction(f.Check), Severity: f.Severity, Key: f.Key()})
		}
		s := &steps[i]
		s.Places++
		s.Exploited = s.Exploited || len(f.Exploited) > 0
		if severityRank(f.Severity) > severityRank(s.Severity) {
			s.Severity, s.Key, s.Check, s.Title, s.Fix = f.Severity, f.Key(), f.Check, CheckTitle(f.Check), StepAction(f.Check)
		}
	}
	slices.SortStableFunc(steps, compareSteps)
	shown := min(len(steps), maxNextSteps)
	return steps[:shown], len(steps) - shown
}

func compareSteps(a, b NextStep) int {
	if d := severityRank(b.Severity) - severityRank(a.Severity); d != 0 {
		return d
	}
	if a.Exploited != b.Exploited {
		if a.Exploited {
			return -1
		}
		return 1
	}
	return b.Places - a.Places
}
