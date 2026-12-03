package nextsteps

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"

	stacksdk "llm-proxy-stacks/sdk"

	"llm-proxy/models"
)

// The owner's services in next steps (ADR-0100). A service, its kind and its reads come from the saved settings, never from a tool's answer;
// a name reaches a chip only when it is a saved name the model was shown, and it is checked again here against the rule every name is saved
// under, so no other text can ride on it.
const (
	maxServices = 8
	// readArg is the one argument of an HTTP source's tool: the name of a saved read.
	readArg = "read"
	// maxReadsNoted bounds the reads one chat's calls of one tool are remembered by.
	maxReadsNoted = 16
)

// savedName is the rule the Agents stack saves an MCP server's, a source's and a read's name under: lower-case letters, digits and hyphens,
// starting with a letter, at most 24 characters.
var savedName = regexp.MustCompile(`^[a-z][a-z0-9-]{0,23}$`)

// ServiceLookup returns the owner's services as next steps see them: the Agents stack's MCP servers and HTTP sources that are ready.
type ServiceLookup func(context.Context) []models.StepService

// NoteCall remembers which saved read a call of tool asked for, so the read just made is never offered again. Arguments that are not an
// object with a read name are ignored; whether the name is one of the source's reads is checked when the steps are built.
func (r *Run) NoteCall(tool, args string) {
	var in map[string]any
	if json.Unmarshal([]byte(args), &in) != nil {
		return
	}
	read, ok := in[readArg].(string)
	if !ok || !savedName.MatchString(read) || slices.Contains(r.Reads[tool], read) || len(r.Reads[tool]) >= maxReadsNoted {
		return
	}
	if r.Reads == nil {
		r.Reads = map[string][]string{}
	}
	r.Reads[tool] = append(r.Reads[tool], read)
}

// MayUseServices reports whether a tool that ran is none of the core's capability tools, so it may be a tool of one of the owner's services
// and the caller should look the services up.
func (r Run) MayUseServices() bool {
	return slices.ContainsFunc(r.Ran, func(t string) bool { return len(toolTopics[t]) == 0 })
}

// serviceOf is the valid service that offers tool, or nil.
func (r Run) serviceOf(tool string) *models.StepService {
	for i := range r.Services {
		sv := &r.Services[i]
		if sv.Kind.Valid() && savedName.MatchString(sv.Name) && slices.Contains(sv.Tools, tool) {
			return sv
		}
	}
	return nil
}

// usedService is a service a tool of the chat ran, with the saved reads it did not make yet.
type usedService struct {
	models.StepService
	unread []string
}

// usedServices are the services whose tools ran, in the order they first ran, at most maxServices.
func (r Run) usedServices() []usedService {
	var out []usedService
	for _, tool := range r.Ran {
		sv := r.serviceOf(tool)
		if sv == nil || len(out) == maxServices || slices.ContainsFunc(out, func(u usedService) bool { return u.Name == sv.Name }) {
			continue
		}
		u := usedService{StepService: *sv}
		for _, read := range sv.Reads {
			if savedName.MatchString(read) && !r.readMade(sv, read) {
				u.unread = append(u.unread, read)
			}
		}
		out = append(out, u)
	}
	return out
}

// readMade reports whether a tool of sv was called for read in this chat.
func (r Run) readMade(sv *models.StepService, read string) bool {
	return slices.ContainsFunc(sv.Tools, func(t string) bool { return slices.Contains(r.Reads[t], read) })
}

// serviceLine is how the model reads the services the chat used.
func serviceLine(services []usedService) string {
	parts := make([]string, len(services))
	for i, sv := range services {
		words := []string{kindWords[sv.Kind]}
		if sv.Kind == models.StepServiceHTTP && len(sv.unread) > 0 {
			words = append(words, "reads not read yet: "+strings.Join(sv.unread, ", "))
		}
		if sv.Panel {
			words = append(words, "a panel can read it")
		}
		parts[i] = sv.Name + " (" + strings.Join(words, "; ") + ")"
	}
	return "services: " + strings.Join(parts, "; ")
}

// kindWords is a kind as the model and a chip's sentence read it.
var kindWords = map[models.StepServiceKind]string{
	models.StepServiceHTTP: "HTTP source",
	models.StepServiceMCP:  "MCP server",
}

// isSource, isServer and panelReads are what an action asks of the service it names.
func isSource(sv usedService) bool   { return sv.Kind == models.StepServiceHTTP }
func isServer(sv usedService) bool   { return sv.Kind == models.StepServiceMCP }
func panelReads(sv usedService) bool { return sv.Panel }
func hasUnread(sv usedService) bool  { return isSource(sv) && len(sv.unread) > 0 }

// usedAny makes an action's fits: a service the chat used is one the action can name.
func usedAny(serves func(usedService) bool) func(Run) bool {
	return func(r Run) bool { return slices.ContainsFunc(r.usedServices(), serves) }
}

// serviceActions are the next steps after a chat used one of the owner's services. Each names a service (and a read) the model was shown.
var serviceActions = []action{
	{
		id: "source_read", about: "read another of the source's saved reads",
		topics: []topic{topicServices}, takes: valueService | valueRead, serves: hasUnread, fits: usedAny(hasUnread),
		label:  func(v values, _ Run) string { return cut("Read "+v.read+" from "+v.service, maxLabelRunes) },
		prompt: func(v values, _ Run) string { return "Read " + v.read + " from my " + v.service + " source." },
	},
	{
		id: "source_new_read", about: "draft a new read for the source that answers what the owner asked, when none of its reads does",
		topics: []topic{topicServices}, tools: []string{stacksdk.ProposeSourceTool}, takes: valueService, serves: isSource, fits: usedAny(isSource),
		label: func(v values, _ Run) string { return cut("Add a read to "+v.service, maxLabelRunes) },
		prompt: func(v values, _ Run) string {
			return "Draft a new read for my " + v.service + " source that answers my last question."
		},
	},
	{
		id: "service_panel", about: "make a dashboard panel that reads the service",
		topics: []topic{topicServices}, tools: []string{stacksdk.ProposePanelTool}, takes: valueService, serves: panelReads, fits: usedAny(panelReads),
		label: func(v values, _ Run) string { return cut("Put "+v.service+" on a panel", maxLabelRunes) },
		prompt: func(v values, _ Run) string {
			return fmt.Sprintf("Make a dashboard panel from my %s %s.", v.service, kindWords[v.kind])
		},
	},
	{
		id: "mcp_more", about: "say what else the MCP server's tools can do",
		topics: []topic{topicServices}, takes: valueService, serves: isServer, fits: usedAny(isServer),
		label:  func(v values, _ Run) string { return cut("What else can "+v.service+" do?", maxLabelRunes) },
		prompt: func(v values, _ Run) string { return "What else can my " + v.service + " MCP server do?" },
	},
}

// checkedService keeps the service (and the read) a pick names, only when it is a service the model was shown that the action can name,
// and a read of it the model was shown.
func (m menu) checkedService(a action, p pick, v *values) bool {
	name := strings.TrimSpace(p.Service)
	i := slices.IndexFunc(m.services, func(u usedService) bool { return u.Name == name })
	if i < 0 || (a.serves != nil && !a.serves(m.services[i])) {
		return false
	}
	sv := m.services[i]
	v.service, v.kind = sv.Name, sv.Kind
	if a.takes&valueRead == 0 {
		return true
	}
	read := strings.TrimSpace(p.Read)
	if !slices.Contains(sv.unread, read) {
		return false
	}
	v.read = read
	return true
}
