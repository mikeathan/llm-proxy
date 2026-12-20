package capabilities

import (
	"fmt"
	"strings"

	"llm-proxy-stacks/sdk"

	"llm-proxy/models"
)

// The services area (ADR-0099): the owner's own MCP servers and HTTP sources, each a line with how it stands, what it offers and sentences to
// try. Every sentence is fixed wording in code around the owner's own names (a server's, a source's or a read's name, each held to a
// lower-case pattern by the stack); a server's own words (its tool names) are shown only as detail, never put into a sentence to send.

// The kinds and statuses of a service, as the stack reports them.
const (
	ServiceMCP  = "mcp"
	ServiceHTTP = "http"

	ServiceReady   = "ready"
	ServiceFailing = "failing"
	ServiceOff     = "off"
)

// FixToAgentTools is the Agents page's Tools section, where servers and sources are set up.
const FixToAgentTools = "agent_tools"

const areaServices = "services"

// maxPartsShown caps the tools or reads named in a line's detail; maxReadSuggestions the reads offered as sentences besides the first.
const (
	maxPartsShown      = 6
	maxReadSuggestions = 2
)

// Service is one service: Tools are the offered tool names behind it (with the server's own name as About), Reads an HTTP source's saved
// reads. Panel says a panel may read it.
type Service struct {
	Kind, Name, Status, Problem string
	Ask, Guide, Panel           bool
	// IdleDays is how many days the owner has not used it, once past a month and not kept; 0 otherwise.
	IdleDays int
	Tools    []Part
	Reads    []Part
	// ScriptReads are the reads a script may be built over now, as the stack decided: the script line offers these and nothing else (ADR-0154).
	ScriptReads []Part
}

// Part is one tool or read of a service.
type Part struct {
	Name, About string
	// Fields are the labels of the values a read picks; when it has any, they say what the read holds and its About line is not used to suggest a script.
	Fields []string
}

func servicesArea(f Facts) Area {
	a := Area{ID: areaServices, Title: "Your services", Summary: servicesSummary(f.Services)}
	if f.Visible[models.ToolWeather] {
		a.Items = append(a.Items, weatherItem(f))
		a.Summary = servicesSummary(append([]Service{{Status: ServiceReady}}, f.Services...))
	}
	if len(f.Services) == 0 {
		a.Items = append(a.Items, Item{Label: "Connect a service (an MCP server or an HTTP source)", Status: StatusOff,
			Fix: "Add one under Agents, Tools. Then the assistant can read it, and draft panels from it.", FixTo: FixToAgentTools})
		return a
	}
	for _, sv := range f.Services {
		a.Items = append(a.Items, serviceItem(sv, f))
	}
	return a
}

func servicesSummary(list []Service) string {
	if len(list) == 0 {
		return "none connected yet"
	}
	ready := 0
	for _, sv := range list {
		if sv.Status == ServiceReady {
			ready++
		}
	}
	return fmt.Sprintf("%d of %d ready", ready, len(list))
}

func serviceItem(sv Service, f Facts) Item {
	it := Item{Label: serviceLabel(sv), Status: StatusReady}
	if len(sv.Tools) > 0 {
		it.Tool = sv.Tools[0].Name
	}
	switch {
	case sv.Status == ServiceOff:
		it.Status, it.Fix, it.FixTo = StatusOff, "Switched off. Switch it on under Agents, Tools.", FixToAgentTools
		return it
	case sv.Status != ServiceReady:
		it.Status, it.Fix, it.FixTo = StatusNeedsYou, "Not working: "+firstWords(sv.Problem, "it does not answer")+". Check it under Agents, Tools.", FixToAgentTools
		return it
	case !shown(sv, f):
		it.Status, it.Fix = StatusOff, hiddenFix(sv, f)
		return it
	}
	it.Detail = serviceDetail(sv)
	it.Try, it.More = suggestions(sv)
	return it
}

func serviceLabel(sv Service) string {
	if sv.Kind == ServiceHTTP {
		return fmt.Sprintf("Read %s (HTTP source)", sv.Name)
	}
	return fmt.Sprintf("Ask %s (MCP server)", sv.Name)
}

// shown says the chat is shown at least one of the service's tools: the stack may call a service ready while this chat cannot use it.
func shown(sv Service, f Facts) bool {
	for _, p := range sv.Tools {
		if f.Visible[p.Name] {
			return true
		}
	}
	return false
}

func hiddenFix(sv Service, f Facts) string {
	for _, p := range sv.Tools {
		if fix := f.Fixes[p.Name]; fix != "" {
			return fix
		}
	}
	return offFix + " A small model window or an agent profile can hide these tools."
}

func serviceDetail(sv Service) string {
	parts, what := sv.Tools, "tools"
	if sv.Kind == ServiceHTTP {
		parts, what = sv.Reads, "reads"
	}
	names := make([]string, 0, min(len(parts), maxPartsShown))
	for i, p := range parts {
		if i == maxPartsShown {
			break
		}
		names = append(names, firstWords(p.About, p.Name))
		if sv.Kind == ServiceHTTP {
			names[i] = p.Name
		}
	}
	detail := what + ": " + strings.Join(names, ", ")
	if more := len(parts) - len(names); more > 0 {
		detail += fmt.Sprintf(" and %d more", more)
	}
	if sv.Ask {
		detail += "; asks before each call"
	}
	if sv.IdleDays > 0 {
		detail += fmt.Sprintf("; not used for %d days: remove it under Agents, Tools, or choose Keep there", sv.IdleDays)
	}
	return detail
}

// suggestions is the sentence a ready line sends, and the others worth trying. They name the service and its reads, never a server's text.
func suggestions(sv Service) (string, []Hint) {
	var try string
	var more []Hint
	switch {
	case sv.Kind == ServiceHTTP && len(sv.Reads) > 0:
		try = fmt.Sprintf("What does %s say about %s?", sv.Name, sv.Reads[0].Name)
		for i, rd := range sv.Reads[1:] {
			if i == maxReadSuggestions {
				break
			}
			more = append(more, Hint{Say: fmt.Sprintf("What does %s say about %s?", sv.Name, rd.Name)})
		}
	case sv.Kind == ServiceHTTP:
		try = fmt.Sprintf("What can %s tell me?", sv.Name)
	case sv.Guide:
		try = fmt.Sprintf("Read the %s guide and tell me what you can do with it", sv.Name)
	default:
		try = fmt.Sprintf("What can you do with my %s tools?", sv.Name)
	}
	if sv.Panel {
		more = append(more, Hint{Say: "Make a dashboard panel from " + sv.Name})
	}
	return try, more
}

func firstWords(s, fallback string) string {
	if s = strings.TrimSpace(s); s != "" {
		return s
	}
	return fallback
}

// weatherPanelSay is the sentence that asks for a panel from the weather, which a panel reads as a built-in read (ADR-0118).
const weatherPanelSay = "Make a dashboard panel with today's weather"

// weatherItem is the built-in weather line: not a server or a source the owner connected, but the weather they set up once, which the chat, an
// automation and a dashboard panel can all read. It is listed here so the assistant finds it where it looks for what the owner can read.
func weatherItem(f Facts) Item {
	it := Item{Label: "Read the weather at your saved place (built in)", Status: StatusReady, Tool: models.ToolWeather, Try: "Will it rain today?",
		Detail: "Chat and automations can read it, and the dashboard's Weather card shows it. A panel can combine it with a service you connect."}
	if f.Visible[stacksdk.ProposePanelTool] {
		it.Detail = "Chat, automations and dashboard panels can read it, and the dashboard's Weather card shows it."
		it.More = []Hint{{Say: weatherPanelSay}}
	}
	return it
}
