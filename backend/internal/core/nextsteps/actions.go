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
	// valueService is the name of one of the owner's services the chat used, and valueRead one of its saved reads (ADR-0100).
	valueService
	valueRead
)

// values is a pick's checked values. from is the tool that found the port.
type values struct {
	address string
	port    int
	from    string
	check   models.StepCheck
	service string
	kind    models.StepServiceKind
	read    string
}

// sources says where a finding came from, so a step's sentence tells the model where to look again when the result has left its
// context. A tool that is not here adds nothing to the sentence.
var sources = map[string]string{
	models.ToolNetworkScan:     "my scan",
	models.ToolNetworkFindings: "my last network audit",
	models.ToolHostCheck:       "the check of this computer",
}

// inSource is " in <where it came from>" for a fact's tool, or "".
func inSource(tool string) string {
	if s := sources[tool]; s != "" {
		return " in " + s
	}
	return ""
}

// action is one thing the owner may be offered. topics are what it is about: it is offered only after a tool of one of them ran, so a
// chat about one thing is never followed by steps about another. tools must all have been offered to the chat; fits says the facts it
// needs are there. rerun marks an action that only runs its tool again, so it is never offered right after that tool ran. label and
// prompt are the chip's words, filled with checked values only.
type action struct {
	id     string
	about  string
	topics []topic
	tools  []string
	takes  value
	// serves says which of the services the chat used the action can name; set only on an action that takes valueService.
	serves func(usedService) bool
	rerun  bool
	fits   func(Run) bool
	label  func(values, Run) string
	prompt func(values, Run) string
}

// onTopic reports whether the action is about something a tool of the run was about.
func (a action) onTopic(r Run) bool {
	return slices.ContainsFunc(a.topics, r.about)
}

// justRan reports whether the action would only repeat a tool the chat just ran.
func (a action) justRan(r Run) bool {
	return a.rerun && slices.Contains(r.Ran, a.tools[0])
}

// fixed is a label or sentence that takes no value.
func fixed(s string) func(values, Run) string { return func(values, Run) string { return s } }

// actionTable is every next step there is: the core's capability steps and the steps after a chat used one of the owner's services.
var actionTable = slices.Concat(coreActions, serviceActions)

// coreActions are the steps after the core's capability tools. Adding one is a row here and, when it needs values, facts from its tool.
var coreActions = []action{
	{
		id: "scan_services", about: "scan one device for services and versions",
		topics: []topic{topicNetwork}, tools: []string{models.ToolNetworkScan}, takes: valueAddress,
		fits:   hasDevices,
		label:  func(v values, _ Run) string { return "Look closer at " + v.address },
		prompt: func(v values, _ Run) string { return "Scan " + v.address + " for services and versions." },
	},
	{
		id: "scan_checks", about: "run the safety checks scan on one device",
		topics: []topic{topicNetwork}, tools: []string{models.ToolNetworkScan}, takes: valueAddress,
		fits:   hasDevices,
		label:  func(v values, _ Run) string { return "Run the checks on " + v.address },
		prompt: func(v values, _ Run) string { return "Run the checks scan on " + v.address + "." },
	},
	{
		id: "scan_all_services", about: "scan every device of the last scan for services",
		topics: []topic{topicNetwork}, tools: []string{models.ToolNetworkScan},
		fits:   func(r Run) bool { return shallowScan(r) && len(r.Facts.Devices) > 1 },
		label:  fixed("Scan every device for services"),
		prompt: func(_ values, r Run) string { return "Scan " + r.Facts.Scan.Scope + " for services and versions." },
	},
	{
		id: "explain_port", about: "explain an open port or a finding on it and what to do about it",
		topics: []topic{topicNetwork}, takes: valueAddress | valuePort,
		fits:  func(r Run) bool { return len(r.Facts.Ports) > 0 },
		label: func(v values, _ Run) string { return fmt.Sprintf("Explain port %d on %s", v.port, v.address) },
		prompt: func(v values, _ Run) string {
			return fmt.Sprintf("Explain what was found on %s port %d%s and what I can do about it.", v.address, v.port, inSource(v.from))
		},
	},
	{
		id: "scan_nightly", about: "run the last scan every night as an automation",
		topics: []topic{topicNetwork}, tools: []string{models.ToolNetworkScan, models.ToolDraftSetup},
		fits:  func(r Run) bool { return r.Facts.Scan != nil },
		label: fixed("Run this scan every night"),
		prompt: func(_ values, r Run) string {
			return fmt.Sprintf("Set up an automation that runs this %s scan of %s every night.", r.Facts.Scan.Mode, r.Facts.Scan.Scope)
		},
	},
	{
		id: "scan_network", about: "scan the owner's network for devices",
		topics: []topic{topicNetwork}, tools: []string{models.ToolNetworkScan}, rerun: true,
		label: fixed("Scan my network for devices"), prompt: fixed("Scan my network for devices."),
	},
	{
		id: "audit_findings", about: "read what the last network audit found",
		topics: []topic{topicNetwork, topicComputer, topicRadio}, tools: []string{models.ToolNetworkFindings}, rerun: true,
		label: fixed("What did the last audit find?"), prompt: fixed("What did the last network audit find?"),
	},
	{
		id: "audit_start", about: "start the network audit now",
		topics: []topic{topicNetwork}, tools: []string{models.ToolAuditStart}, rerun: true,
		label: fixed("Start my network audit now"), prompt: fixed("Start my network audit now."),
	},
	{
		id: "host_check", about: "check this computer for changes",
		topics: []topic{topicComputer, topicLocalChecks}, tools: []string{models.ToolHostCheck}, rerun: true,
		label: fixed("Check this computer for changes"), prompt: fixed("Check this computer for changes."),
	},
	{
		id: "explain_check", about: "explain a finding and what to do about it",
		topics: []topic{topicNetwork, topicComputer}, takes: valueCheck,
		fits:  func(r Run) bool { return len(r.Facts.Checks) > 0 },
		label: func(v values, _ Run) string { return cut("Explain "+v.check.Title, maxLabelRunes) },
		prompt: func(v values, _ Run) string {
			return "Explain the finding \"" + v.check.Title + "\"" + inSource(v.check.From) + " and what I can do about it."
		},
	},
	{
		id: "top_processes", about: "see what is using CPU and memory now",
		topics: []topic{topicComputer}, tools: []string{models.ToolTopProcesses}, rerun: true,
		label: fixed("What is using CPU and memory?"), prompt: fixed("What is using my CPU and memory right now?"),
	},
	// A fixed sentence about what the list showed: a process name is text from outside, so it never reaches a chip or this sentence. There is
	// no "check again later" step here: a follow-up or scheduled run is unattended, and top_processes is hidden in one.
	{
		id: "processes_normal", about: "ask whether what the process list showed is normal",
		topics: []topic{topicComputer},
		fits:   func(r Run) bool { return slices.Contains(r.Ran, models.ToolTopProcesses) },
		label:  fixed("Is this normal for my computer?"),
		prompt: fixed("Is what the process list showed normal for this computer, and is anything worth my attention?"),
	},
	{
		id: "host_check_daily", about: "check this computer every day as an automation",
		topics: []topic{topicComputer}, tools: []string{models.ToolHostCheck, models.ToolDraftSetup},
		fits:   func(r Run) bool { return slices.Contains(r.Ran, models.ToolHostCheck) },
		label:  fixed("Check this computer every day"),
		prompt: fixed("Set up an automation that checks this computer every day."),
	},
	{
		id: "agent_secrets", about: "look for secrets in agent files",
		topics: []topic{topicWorkspaceFiles, topicLocalChecks}, tools: []string{models.ToolAgentSecrets}, rerun: true,
		label: fixed("Look for secrets in agent files"), prompt: fixed("Look for secrets in my agent files."),
	},
	// A file chat's steps are fixed sentences: a file or folder name can be written by an agent, so it never reaches a chip.
	{
		id: "granted_folders", about: "list the files in the folders the owner granted",
		topics: []topic{topicFolders}, tools: []string{models.ToolDirectoryList},
		label: fixed("What is in my granted folders?"), prompt: fixed("What files are in my granted folders?"),
	},
	{
		id: "radio_daily", about: "send the owner the radio digest every day as an automation",
		topics: []topic{topicRadio}, tools: []string{models.ToolRadioDigest, models.ToolDraftSetup},
		label: fixed("Send me the radio digest every day"), prompt: fixed("Set up an automation that sends me the radio digest every day."),
	},
	{
		id: "reminders_list", about: "show the owner's reminders",
		topics: []topic{topicReminders}, tools: []string{models.ToolListReminders}, rerun: true,
		label: fixed("Show my reminders"), prompt: fixed("Show my reminders."),
	},
	{
		id: "news_watches", about: "show the news watches the owner follows",
		topics: []topic{topicNews}, tools: []string{models.ToolNewsroomWatches}, rerun: true,
		label: fixed("Show what I follow"), prompt: fixed("Show the news watches I follow."),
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
	if a.takes&valueService != 0 {
		names = append(names, "service")
	}
	if a.takes&valueRead != 0 {
		names = append(names, "read")
	}
	if len(names) == 0 {
		return a.id
	}
	return a.id + "(" + strings.Join(names, ", ") + ")"
}
