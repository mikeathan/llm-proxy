package agents

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"llm-proxy-stacks/agents/mcpclient"
	"llm-proxy-stacks/agents/sources"
	"llm-proxy-stacks/sdk"
)

const (
	// ProposeMCPReadTool is the tool the model drafts a saved MCP read with, so the owner never writes a tool's arguments by hand (ADR-0154 amended).
	ProposeMCPReadTool = stacksdk.ProposeMCPReadTool
	// MCPReadCardKind is the kind of the chat card a drafted read becomes.
	MCPReadCardKind = "mcp_read_draft"
	// maxReadAnswerText is how much of the answer the model is shown, to pick fields from.
	maxReadAnswerText = 2000
)

const proposeMCPReadDescription = "Draft a saved read of an MCP server's tool so a script can be built over it: one tool with its arguments fixed, which the owner saves on a card. " +
	"Call the server's guide tool first and use its exact device names, metric names and other values: never guess them, and never ask the owner for them. " +
	"The draft is called once now; if the server refuses it, you are told why, and you correct the arguments and draft again. " +
	"Nothing is saved until the owner presses Save. After it is saved, build the script with propose_script_source. " + stacksdk.DraftFixRule

const proposeMCPReadSchema = `{"type":"object","required":["server","name","tool"],"properties":{` +
	`"server":{"type":"string","description":"the MCP server's name; it must be set to Allow"},` +
	`"name":{"type":"string","description":"the read's name: lower-case letters, digits and hyphens, starting with a letter"},` +
	`"tool":{"type":"string","description":"the server's tool the read calls"},` +
	`"args":{"type":"object","description":"the arguments the tool is always called with; every value the tool requires"},` +
	`"about":{"type":"string","description":"what the read answers, in a short sentence"},` +
	`"fields":{"type":"array","maxItems":8,"description":"optional values to pick from the answer once you have seen it","items":{"type":"object","required":["label","path"],"properties":{"label":{"type":"string"},"path":{"type":"string","description":"where the value is in the answer, e.g. data[0].values[0].value; for a list of named records write [key=name] (items[name=cpu].value) rather than a position, as a server may reorder it"},"unit":{"type":"string"}}}}}}`

func proposeMCPReadTool() stacksdk.DynamicTool {
	return stacksdk.DynamicTool{
		Name: ProposeMCPReadTool, Title: "Draft an MCP read", Source: "scripts",
		Description: stacksdk.CleanText(proposeMCPReadDescription, stacksdk.MaxDynamicToolDescription), Schema: json.RawMessage(proposeMCPReadSchema),
	}
}

// mcpReadable says whether a read could be fixed now and a script follow: the host runs scripts, sources are on, and an enabled MCP server is set to Allow.
func mcpReadable(t *toolsState, set settings) bool {
	return t != nil && t.host.Script != nil && !set.SourcesOff && !set.MCPOff && slices.ContainsFunc(set.MCPServers, func(sv mcpclient.Server) bool {
		sv = sv.Normalize()
		return sv.Enabled && sv.Trust == mcpclient.TrustAllow
	})
}

// mcpReadDraft is what propose_mcp_read reads.
type mcpReadDraft struct {
	Server string                `json:"server"`
	Name   string                `json:"name"`
	Tool   string                `json:"tool"`
	Args   json.RawMessage       `json:"args"`
	About  string                `json:"about"`
	Fields []mcpclient.ReadField `json:"fields"`
}

// mcpReadCard is what the chat card carries: the exact call the owner approves by saving it.
type mcpReadCard struct {
	Server string              `json:"server"`
	Read   mcpclient.SavedRead `json:"read"`
}

// proposeMCPRead checks a draft, calls it once and hands it to the chat as a card; nothing is saved. Every refusal is worded so the model can
// correct the call. The call is the one the owner's step-up save would approve, and one a chat may already make on an Allow server.
func (s *Stack) proposeMCPRead(ctx context.Context, t *toolsState, set settings, args json.RawMessage) stacksdk.ToolResult {
	var d mcpReadDraft
	if err := stacksdk.DecodeArgs(args, &d); err != nil {
		return refuse(argsRefused, err, "A read is the server, the read's name, the tool and its args as one object")
	}
	if t == nil || t.pool == nil {
		return refuse("MCP servers are not available now")
	}
	if t.host.Script == nil || set.SourcesOff {
		return refuse("%s", scriptsOff)
	}
	writableFields(d.Fields)
	rd := mcpclient.SavedRead{Name: d.Name, Tool: d.Tool, Args: d.Args, About: d.About, Fields: d.Fields}
	sv, refused := readTarget(set, d.Server, rd)
	if refused != nil {
		return *refused
	}
	if err := sv.ValidateReads(); err != nil {
		return refuse("%s", stacksdk.CleanText(err.Error(), 200))
	}
	s.use.touch(kindServer, d.Server, s.now())
	got, why := t.pool.CallRead(ctx, d.Server, rd.Tool, rd.Args)
	if why != "" {
		return refuse("the server refused the call: %s. Read the server's guide tool for the exact values, correct the args and draft again.", stacksdk.CleanText(why, 400))
	}
	settleFields(rd.Fields, got)
	reading, refused := s.readingOfDraft(d, rd, got)
	if refused != nil {
		return *refused
	}
	data, err := json.Marshal(mcpReadCard{Server: d.Server, Read: rd})
	if err != nil {
		return refuse("the draft could not be written")
	}
	text := fmt.Sprintf("The server answered. Check the answer holds the reading the owner wants and not a list of names to choose from or a hint: if it does not, correct the args and draft again. "+
		"If it does, the owner sees a card to save this read of %s; nothing is saved until they do, and you must not say it is saved. "+
		"Once they have saved it, build the script with %s. The answer was: %s", stacksdk.CleanText(d.Server, 40), ProposeScriptTool, reading.ToolText(maxReadAnswerText))
	return stacksdk.ToolResult{Text: text, Card: stacksdk.ToolCard{Kind: MCPReadCardKind, Data: data}}
}

// noSuchServer is the refusal of a server that is not listed, with the ones that are: a name alone cannot be corrected.
func noSuchServer(set settings, server string) string {
	if set.MCPOff || len(set.MCPServers) == 0 {
		return "no MCP server is on, so there is nothing to call: the owner adds one under Agents, Tools"
	}
	names := make([]string, 0, len(set.MCPServers))
	for _, sv := range set.MCPServers {
		names = append(names, sv.Name)
	}
	return fmt.Sprintf("no MCP server named %q is listed; the listed servers are: %s", stacksdk.CleanText(server, 40), stacksdk.CleanText(strings.Join(names, ", "), maxServerNames))
}

// maxServerNames bounds the server names a refusal lists.
const maxServerNames = 400

// readTarget finds the server a read may be fixed on and the server as it would be with the read added, or the refusal.
func readTarget(set settings, server string, rd mcpclient.SavedRead) (mcpclient.Server, *stacksdk.ToolResult) {
	fail := func(format string, a ...any) (mcpclient.Server, *stacksdk.ToolResult) {
		res := refuse(format, a...)
		return mcpclient.Server{}, &res
	}
	i := slices.IndexFunc(set.MCPServers, func(sv mcpclient.Server) bool { return sv.Name == server })
	if set.MCPOff || i < 0 {
		return fail("%s", noSuchServer(set, server))
	}
	sv := set.MCPServers[i].Normalize()
	if !sv.Enabled || sv.Trust != mcpclient.TrustAllow {
		return fail("%s is not set to Allow, so a read of it cannot be fixed: the owner sets it to Allow under Agents, Tools", stacksdk.CleanText(server, 40))
	}
	if slices.ContainsFunc(sv.Reads, func(r mcpclient.SavedRead) bool { return r.Name == rd.Name }) {
		return fail("%s already has a read named %q: choose another name", stacksdk.CleanText(server, 40), stacksdk.CleanText(rd.Name, 40))
	}
	sv.Reads = append(slices.Clone(sv.Reads), rd)
	return sv, nil
}

// readingOfDraft reads the answer as a Reading over the draft's fields; a field the answer does not hold refuses the draft.
func (s *Stack) readingOfDraft(d mcpReadDraft, rd mcpclient.SavedRead, answer json.RawMessage) (sources.Reading, *stacksdk.ToolResult) {
	var body any
	if err := json.Unmarshal(answer, &body); err != nil {
		res := refuse("the answer could not be read as JSON")
		return sources.Reading{}, &res
	}
	read := sources.Read{Name: rd.Name, About: rd.About}
	for _, f := range rd.Fields {
		read.Fields = append(read.Fields, sources.Field{Label: f.Label, Path: f.Path, Unit: f.Unit})
	}
	reading := sources.ReadingOf(d.Server, read, body, s.now())
	for i, v := range reading.Values {
		if v.Missing {
			res := refuse("the answer has no value at %s (%s): correct the path, or leave fields out.%s", stacksdk.CleanText(rd.Fields[i].Label, 40), stacksdk.CleanText(rd.Fields[i].Path, 80), answerExcerpt(body, true))
			res.Corrective = true // the refusal shows the answer it was checked against
			return sources.Reading{}, &res
		}
	}
	return reading, nil
}
