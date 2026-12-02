package nextsteps

import (
	"fmt"
	"slices"
	"strings"

	"llm-proxy/models"
)

// value is a kind of value an action takes; a pick's value must be one of the run's facts of that kind.
type value int

const (
	valueAddress value = 1 << iota
	valuePort
	valueCheck
)

// values is a pick's checked values.
type values struct {
	address string
	port    int
	check   models.StepCheck
}

// action is one thing the owner may be offered. tools must all have been offered to the chat; fits says the facts it needs are there.
// rerun marks an action that only runs its tool again, so it is never offered right after that tool ran. label and prompt are the chip's
// words, filled with checked values only.
type action struct {
	id     string
	about  string
	tools  []string
	takes  value
	rerun  bool
	fits   func(Run) bool
	label  func(values, Run) string
	prompt func(values, Run) string
}

// justRan reports whether the action would only repeat a tool the chat just ran.
func (a action) justRan(r Run) bool {
	return a.rerun && slices.Contains(r.Ran, a.tools[0])
}

// fixed is a label or sentence that takes no value.
func fixed(s string) func(values, Run) string { return func(values, Run) string { return s } }

// actionTable is every next step there is. Adding one is a row here and, when it needs values, facts from its tool.
var actionTable = []action{
	{
		id: "scan_services", about: "scan one device for services and versions", tools: []string{models.ToolNetworkScan}, takes: valueAddress,
		fits:   hasDevices,
		label:  func(v values, _ Run) string { return "Look closer at " + v.address },
		prompt: func(v values, _ Run) string { return "Scan " + v.address + " for services and versions." },
	},
	{
		id: "scan_checks", about: "run the safety checks scan on one device", tools: []string{models.ToolNetworkScan}, takes: valueAddress,
		fits:   hasDevices,
		label:  func(v values, _ Run) string { return "Run the checks on " + v.address },
		prompt: func(v values, _ Run) string { return "Run the checks scan on " + v.address + "." },
	},
	{
		id: "scan_all_services", about: "scan every device of the last scan for services", tools: []string{models.ToolNetworkScan},
		fits:   func(r Run) bool { return shallowScan(r) && len(r.Facts.Devices) > 1 },
		label:  fixed("Scan every device for services"),
		prompt: func(_ values, r Run) string { return "Scan " + r.Facts.Scan.Scope + " for services and versions." },
	},
	{
		id: "explain_port", about: "explain an open port or a finding on it and what to do about it", takes: valueAddress | valuePort,
		fits:  func(r Run) bool { return len(r.Facts.Ports) > 0 },
		label: func(v values, _ Run) string { return fmt.Sprintf("Explain port %d on %s", v.port, v.address) },
		prompt: func(v values, _ Run) string {
			return fmt.Sprintf("Explain what was found on %s port %d and what I can do about it.", v.address, v.port)
		},
	},
	{
		id: "scan_nightly", about: "run the last scan every night as an automation", tools: []string{models.ToolNetworkScan, models.ToolDraftSetup},
		fits:  func(r Run) bool { return r.Facts.Scan != nil },
		label: fixed("Run this scan every night"),
		prompt: func(_ values, r Run) string {
			return fmt.Sprintf("Set up an automation that runs this %s scan of %s every night.", r.Facts.Scan.Mode, r.Facts.Scan.Scope)
		},
	},
	{
		id: "audit_findings", about: "read what the last network audit found", tools: []string{models.ToolNetworkFindings}, rerun: true,
		label: fixed("What did the last audit find?"), prompt: fixed("What did the last network audit find?"),
	},
	{
		id: "audit_start", about: "start the network audit now", tools: []string{models.ToolAuditStart}, rerun: true,
		label: fixed("Start my network audit now"), prompt: fixed("Start my network audit now."),
	},
	{
		id: "host_check", about: "check this computer for changes", tools: []string{models.ToolHostCheck}, rerun: true,
		label: fixed("Check this computer for changes"), prompt: fixed("Check this computer for changes."),
	},
	{
		id: "explain_check", about: "explain a finding and what to do about it", takes: valueCheck,
		fits:  func(r Run) bool { return len(r.Facts.Checks) > 0 },
		label: func(v values, _ Run) string { return cut("Explain "+v.check.Title, maxLabelRunes) },
		prompt: func(v values, _ Run) string {
			return "Explain the " + v.check.Title + " finding and what I can do about it."
		},
	},
	{
		id: "host_check_daily", about: "check this computer every day as an automation", tools: []string{models.ToolHostCheck, models.ToolDraftSetup},
		fits:   func(r Run) bool { return slices.Contains(r.Ran, models.ToolHostCheck) },
		label:  fixed("Check this computer every day"),
		prompt: fixed("Set up an automation that checks this computer every day."),
	},
	{
		id: "agent_secrets", about: "look for secrets in agent files", tools: []string{models.ToolAgentSecrets}, rerun: true,
		label: fixed("Look for secrets in agent files"), prompt: fixed("Look for secrets in my agent files."),
	},
}

func hasDevices(r Run) bool { return len(r.Facts.Devices) > 0 }

// shallowScan is a last scan that did not read services, so a services scan of the same targets goes further.
func shallowScan(r Run) bool {
	s := r.Facts.Scan
	return s != nil && !s.ServicesRead
}

// offered reports whether every tool the action needs was offered to the chat.
func (a action) offered(r Run) bool {
	for _, t := range a.tools {
		if !slices.Contains(r.Offered, t) {
			return false
		}
	}
	return true
}

// signature is how the model reads the action: its id and the values it takes.
func (a action) signature() string {
	var names []string
	if a.takes&valueAddress != 0 {
		names = append(names, "address")
	}
	if a.takes&valuePort != 0 {
		names = append(names, "port")
	}
	if a.takes&valueCheck != 0 {
		names = append(names, "check")
	}
	if len(names) == 0 {
		return a.id
	}
	return a.id + "(" + strings.Join(names, ", ") + ")"
}
