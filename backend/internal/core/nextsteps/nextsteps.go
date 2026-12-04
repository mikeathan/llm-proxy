// Package nextsteps offers the owner a few things to do next after a capability chat (ADR-0095). The model picks from a table of actions
// and from typed facts the tools found; this package builds what the model is shown, checks every pick against it, and writes each chip
// from the action's own template. Nothing a device, a page, a file or the model wrote can reach a chip.
package nextsteps

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"llm-proxy/internal/core/assistant/prompts"
	"llm-proxy/models"
)

// Bounds on what the model is shown, so a big scan cannot fill the request. A pick is checked against what was shown.
const (
	maxSteps      = 3
	maxMessage    = 500
	maxDevices    = 20
	maxPorts      = 30
	maxChecks     = 15
	maxLabelRunes = 60
	noValuesLine  = "none"
)

// topic is what a chat was about. An action is offered only when a tool that ran was about one of the action's topics.
type topic int

const (
	topicNetwork topic = iota + 1
	topicComputer
	topicWorkspaceFiles
	// topicLocalChecks is the two checks of this computer and its agent files, so each is offered after the other without the secrets
	// check following the network audit, which reports on this computer too.
	topicLocalChecks
	// topicFolders is a chat that listed folders: the granted folders are offered after it, not after the secrets check of agent files.
	topicFolders
	topicRadio
	topicReminders
	topicNews
	// topicServices is a chat that used one of the owner's MCP servers or HTTP sources (ADR-0100). Their tools are not in toolTopics: a
	// tool is about it when it is a tool of a service in Run.Services.
	topicServices
)

// toolTopics are the capability tools, the tools whose run makes a chat worth next steps, with what each is about. The network audit
// reports on this computer as well as the network. A chat that ran none of them is not asked about. Adding a tool is a row here and the
// actions that may follow it in actionTable. A folder listing counts and reading a file does not: files are read in many chats about
// something else, and each capability chat costs a pick call.
var toolTopics = map[string][]topic{
	models.ToolNetworkScan:      {topicNetwork},
	models.ToolNetworkFindings:  {topicNetwork, topicComputer},
	models.ToolNetworkInfo:      {topicNetwork},
	models.ToolAuditStart:       {topicNetwork},
	models.ToolHostCheck:        {topicComputer, topicLocalChecks},
	models.ToolTopProcesses:     {topicComputer},
	models.ToolAgentSecrets:     {topicWorkspaceFiles, topicLocalChecks},
	models.ToolDirectoryList:    {topicWorkspaceFiles, topicFolders},
	models.ToolRadioDigest:      {topicRadio},
	models.ToolScheduleReminder: {topicReminders},
	models.ToolListReminders:    {topicReminders},
	models.ToolNewsroomFollow:   {topicNews},
	models.ToolNewsroomWatches:  {topicNews},
}

// Run is what one chat turn left for its next steps: the tools it was offered, the tools that ran without error, and their facts. Services
// are the owner's services, as the caller looked them up when a tool that ran may be one of theirs (MayUseServices); Reads are the saved
// reads each tool was called for (NoteCall).
type Run struct {
	Offered  []string
	Ran      []string
	Facts    models.StepFacts
	Services []models.StepService
	Reads    map[string][]string
	// Past counts the earlier turns of the chat that made each HTTP source read (PastReads); a read this turn made that exactly one earlier
	// turn made too is offered as a routine (repeatSteps).
	Past map[string]int
}

// Add records that tool ran and keeps its facts, each port and check marked as found by tool. A later scan's mode and scope replace an
// earlier one's.
func (r *Run) Add(tool string, f models.StepFacts) {
	if !slices.Contains(r.Ran, tool) {
		r.Ran = append(r.Ran, tool)
	}
	r.Facts.Devices = append(r.Facts.Devices, f.Devices...)
	for _, p := range f.Ports {
		p.From = tool
		r.Facts.Ports = append(r.Facts.Ports, p)
	}
	for _, c := range f.Checks {
		c.From = tool
		r.Facts.Checks = append(r.Facts.Checks, c)
	}
	if f.Scan != nil {
		r.Facts.Scan = f.Scan
	}
}

// Wanted reports whether a capability tool ran: one of the core's, or a tool of one of the owner's services.
func (r Run) Wanted() bool {
	return slices.ContainsFunc(r.Ran, func(t string) bool { return len(r.topicsOf(t)) > 0 })
}

// about reports whether a tool that ran was about t.
func (r Run) about(t topic) bool {
	return slices.ContainsFunc(r.Ran, func(tool string) bool { return slices.Contains(r.topicsOf(tool), t) })
}

// topicsOf is what a tool is about: its row in toolTopics, or the owner's services for a tool one of them offers.
func (r Run) topicsOf(tool string) []topic {
	if topics := toolTopics[tool]; len(topics) > 0 {
		return topics
	}
	if r.serviceOf(tool) != nil {
		return []topic{topicServices}
	}
	return nil
}

// Input is everything a pick is made from: the owner's own message and the run.
type Input struct {
	Message string
	Run     Run
}

// Completer asks a model one tool-free question.
type Completer interface {
	Complete(ctx context.Context, system, user string) (string, error)
}

// Offerable reports whether Pick would offer anything: a capability tool ran and a fixed step stands or at least one action fits for the model. A caller uses it to tell the
// owner steps are coming before the call is made.
func Offerable(in Input) bool {
	fixed, _ := fixedSteps(in.Run)
	return in.Run.Wanted() && (len(fixed) > 0 || len(menuOf(in).actions) > 0)
}

// Pick asks the model for next steps and returns the ones that pass the checks, with the picks that did not and why. A run that ran no
// capability tool, or where no action fits, asks nothing and returns an empty Picked. The fixed steps after a cut source answer
// (cutSteps) come first and stay when the model's call fails or picks nothing.
func Pick(ctx context.Context, c Completer, in Input) (Picked, error) {
	if !in.Run.Wanted() {
		return Picked{}, nil
	}
	fixed, ids := fixedSteps(in.Run)
	out := Picked{Steps: fixed, Kept: ids}
	m := menuOf(in)
	if len(m.actions) == 0 {
		return out, nil
	}
	answer, err := c.Complete(ctx, prompts.NextStepsPrompt, m.question(in))
	if err != nil {
		if errors.Is(err, context.Canceled) {
			// Stop or the next message: nothing is offered, not even a fixed step of the turn that was stopped.
			return Picked{Shown: m.ids()}, fmt.Errorf("failed to pick next steps: %w", err)
		}
		out.Shown = m.ids()
		return out, fmt.Errorf("failed to pick next steps: %w", err)
	}
	return m.withFixed(m.steps(answer, in), out), nil
}

// withFixed puts the fixed steps before the model's, within maxSteps and without a step twice.
func (m menu) withFixed(picked, fixed Picked) Picked {
	steps, kept := slices.Clone(fixed.Steps), slices.Clone(fixed.Kept)
	for i, s := range picked.Steps {
		if len(steps) == maxSteps || slices.ContainsFunc(steps, func(f models.NextStep) bool { return f.Prompt == s.Prompt }) {
			continue
		}
		steps = append(steps, s)
		kept = append(kept, picked.Kept[i])
	}
	picked.Steps, picked.Kept = steps, kept
	return picked
}

// menu is what the model is shown: the actions that fit, the facts, bounded, and the services the chat used.
type menu struct {
	actions  []action
	facts    models.StepFacts
	services []usedService
}

func menuOf(in Input) menu {
	f := bounded(in.Run.Facts)
	m := menu{facts: f, services: in.Run.usedServices()}
	r := in.Run
	r.Facts = f
	for _, a := range actionTable {
		if a.id == "source_new_read" && len(cutSteps(in.Run)) > 0 {
			continue // the fixed step after a cut answer already offers it
		}
		if a.onTopic(r) && a.offered(r) && !a.justRan(r) && (a.fits == nil || a.fits(r)) {
			m.actions = append(m.actions, a)
		}
	}
	return m
}

// bounded cuts the facts to what the model is shown, without repeats.
func bounded(f models.StepFacts) models.StepFacts {
	return models.StepFacts{
		Devices: firstUnique(f.Devices, maxDevices, func(d models.StepDevice) string { return d.Address }),
		Ports:   firstUnique(f.Ports, maxPorts, func(p models.StepPort) string { return fmt.Sprintf("%s:%d", p.Address, p.Port) }),
		Checks:  firstUnique(f.Checks, maxChecks, func(c models.StepCheck) string { return c.ID }),
		Scan:    f.Scan,
	}
}

func firstUnique[T any](all []T, limit int, key func(T) string) []T {
	var out []T
	seen := map[string]bool{}
	for _, v := range all {
		if k := key(v); !seen[k] && len(out) < limit {
			seen[k] = true
			out = append(out, v)
		}
	}
	return out
}

// question is the user message of the call: fixed wording, the owner's message, tool ids, typed values and the action table.
func (m menu) question(in Input) string {
	var b strings.Builder
	fmt.Fprintf(&b, "The owner asked: %s\n", cut(strings.Join(strings.Fields(in.Message), " "), maxMessage))
	fmt.Fprintf(&b, "Tools that ran: %s\n", strings.Join(in.Run.Ran, ", "))
	b.WriteString("Values:\n")
	lines := m.valueLines()
	if len(lines) == 0 {
		lines = []string{noValuesLine}
	}
	for _, l := range lines {
		b.WriteString(l + "\n")
	}
	b.WriteString("\nActions:\n")
	for _, a := range m.actions {
		fmt.Fprintf(&b, "%s: %s\n", a.signature(), a.about)
	}
	return b.String()
}

func (m menu) valueLines() []string {
	var lines []string
	if len(m.facts.Devices) > 0 {
		parts := make([]string, len(m.facts.Devices))
		for i, d := range m.facts.Devices {
			parts[i] = d.Address
			if words := deviceWords(d); words != "" {
				parts[i] += " (" + words + ")"
			}
		}
		lines = append(lines, "devices: "+strings.Join(parts, "; "))
	}
	if len(m.facts.Ports) > 0 {
		parts := make([]string, len(m.facts.Ports))
		for i, p := range m.facts.Ports {
			parts[i] = fmt.Sprintf("%s port %d", p.Address, p.Port)
		}
		lines = append(lines, "open ports and findings: "+strings.Join(parts, "; "))
	}
	if len(m.facts.Checks) > 0 {
		parts := make([]string, len(m.facts.Checks))
		for i, c := range m.facts.Checks {
			parts[i] = c.ID + " (" + c.Title + ")"
		}
		lines = append(lines, "checks: "+strings.Join(parts, "; "))
	}
	if s := m.facts.Scan; s != nil {
		lines = append(lines, fmt.Sprintf("last scan: %s of %s", s.Mode, s.Scope))
	}
	if len(m.services) > 0 {
		lines = append(lines, serviceLine(m.services))
	}
	return lines
}

// deviceWords is a device's standing and class, as far as they are known.
func deviceWords(d models.StepDevice) string {
	var words []string
	if d.Standing.Valid() {
		words = append(words, string(d.Standing))
	}
	if d.Class != "" {
		words = append(words, d.Class)
	}
	return strings.Join(words, ", ")
}

func cut(s string, limit int) string {
	if r := []rune(s); len(r) > limit {
		return string(r[:limit]) + "…"
	}
	return s
}
