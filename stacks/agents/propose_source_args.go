package agents

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"llm-proxy-stacks/agents/mcpclient"
	"llm-proxy-stacks/agents/panels"
	"llm-proxy-stacks/agents/sources"
	"llm-proxy-stacks/sdk"
)

// What a drafted piece says of an HTTP source, settled where it can mean one thing (ADR-0174): the source's own name for its tool, and the read of a source
// that has one. It runs before every check, so what may be read is judged on the real name and nothing is opened by the short one.

// nameSources puts the tool of a source where a piece names the source itself. The name must be exactly a saved source's, and no core read's or MCP server's.
func nameSources(pieces []panels.Piece, set settings) {
	for i, pc := range pieces {
		isSource := slices.ContainsFunc(set.Sources, func(s sources.Source) bool { return s.Name == pc.Tool })
		isServer := slices.ContainsFunc(set.MCPServers, func(s mcpclient.Server) bool { return s.Name == pc.Tool })
		if isSource && !isServer && !isCoreRead(pc.Tool) {
			pieces[i].Tool = sources.ToolName(pc.Tool)
		}
		pieces[i].Args = withOnlyRead(pieces[i], set)
	}
}

// withOnlyRead is the piece's arguments, with the read named when they name none and the source has one. The panel then keeps showing that read when the
// source gets another.
func withOnlyRead(pc panels.Piece, set settings) json.RawMessage {
	src, asked, ok := readAsked(pc, set)
	if !ok || asked != "" || len(src.Reads) != 1 {
		return pc.Args
	}
	args, err := json.Marshal(map[string]string{"read": src.Reads[0].Name})
	if err != nil {
		return pc.Args
	}
	return args
}

// readAsked is the source a piece reads and the read its arguments name, "" when they name none; ok is false for a piece of anything else.
func readAsked(pc panels.Piece, set settings) (src sources.Source, read string, ok bool) {
	at := slices.IndexFunc(set.Sources, func(s sources.Source) bool { return sources.ToolName(s.Name) == pc.Tool })
	if at < 0 {
		return sources.Source{}, "", false
	}
	var in struct {
		Read string `json:"read"`
	}
	if len(pc.Args) > 0 && stacksdk.DecodeArgs(pc.Args, &in) != nil {
		return sources.Source{}, "", false // refused as arguments, in their own words
	}
	return set.Sources[at], strings.TrimSpace(in.Read), true
}

// readMissing is the refusal of a piece that does not say which read of its source it shows, with the arguments that would, or "".
func readMissing(pieces []panels.Piece, set settings) string {
	for _, pc := range pieces {
		src, read, ok := readAsked(pc, set)
		if !ok || read != "" {
			continue
		}
		ways := make([]string, 0, len(src.Reads))
		for _, r := range src.Reads {
			ways = append(ways, fmt.Sprintf(`{"read":%q}%s`, r.Name, inBrackets(r.About)))
		}
		return fmt.Sprintf("%s needs its read in args: %s", pc.Tool, strings.Join(ways, "; or "))
	}
	return ""
}

// noRead answers a call of a source that names no read of its, with what each one holds.
func noRead(tool string, reads []sources.Read, asked string) stacksdk.ToolResult {
	names := make([]string, 0, len(reads))
	for _, r := range reads {
		names = append(names, r.Name+inBrackets(r.About))
	}
	list := strings.Join(names, "; ")
	if asked == "" {
		return stacksdk.ToolResult{IsError: true, Text: fmt.Sprintf(`%s needs "read", one of: %s`, tool, list)}
	}
	return stacksdk.ToolResult{IsError: true, Text: fmt.Sprintf("%s has no read %q; its reads are: %s", tool, stacksdk.CleanText(asked, 40), list)}
}

// inBrackets is what a read holds, after its name; empty when the owner wrote nothing.
func inBrackets(about string) string {
	if about = stacksdk.CleanText(about, 120); about == "" {
		return ""
	}
	return " (" + about + ")"
}
