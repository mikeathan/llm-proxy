package agents

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"llm-proxy-stacks/agents/mcpclient"
	"llm-proxy-stacks/agents/panels"
	"llm-proxy-stacks/agents/sources"
	"llm-proxy-stacks/sdk"
)

// What a script reads is named as the chat names it (ADR-0175): a tool and its arguments. Which server that is, what the answer is called in the script's
// input and where its values are follow from it, so a model is not asked for them. All of it is settled before the checks of what a script may read.

// ofSource says the call is a read of a saved HTTP source: it has the source's tool and no server.
func (c scriptCall) ofSource() bool {
	return c.Server == "" && strings.HasPrefix(c.Tool, sources.ToolPrefix)
}

// readsFrom is the server or the source the call reads.
func (c scriptCall) readsFrom() string {
	if c.ofSource() {
		return strings.TrimPrefix(c.Tool, sources.ToolPrefix)
	}
	return c.Server
}

// settleCalls gives each call its server, its tool's own name and a name in the input.
func settleCalls(calls []scriptCall, t *toolsState, set settings) []scriptCall {
	out := slices.Clone(calls)
	taken := map[string]bool{}
	for i, c := range out {
		c.Server, c.Tool = strings.TrimSpace(c.Server), strings.TrimSpace(c.Tool)
		writableFields(c.Fields)
		c = settleCall(c, t, set)
		if c.Name = slug(c.Name); c.Name != "" {
			taken[c.Name] = true
		}
		out[i] = c
	}
	for i, c := range out {
		if c.Name == "" {
			out[i].Name = freeCallName(c, taken)
			taken[out[i].Name] = true
		}
	}
	return out
}

// settleCall finds the server of a tool named as the chat names it, or the source. A server named beside it must be the same one; what fits neither stays as it
// was written, and is refused by name.
func settleCall(c scriptCall, t *toolsState, set settings) scriptCall {
	if t.pool != nil {
		if server, tool, ok := t.pool.Resolve(c.Tool); ok && (c.Server == "" || c.Server == server) {
			c.Server, c.Tool = server, tool
			return c
		}
	}
	if slices.ContainsFunc(set.MCPServers, func(sv mcpclient.Server) bool { return sv.Name == c.Server }) {
		return c
	}
	pc := []panels.Piece{{Tool: c.Tool, Args: c.Args}}
	nameSources(pc, set)
	if src, _, ok := readAsked(pc[0], set); ok && (c.Server == "" || c.Server == src.Name) {
		c.Server, c.Tool, c.Args = "", pc[0].Tool, pc[0].Args
	}
	return c
}

// freeCallName names a call by what it asks: the read of a source, the one text among its arguments ("rain-sensor"), or its tool.
func freeCallName(c scriptCall, taken map[string]bool) string {
	var args map[string]any
	_ = json.Unmarshal(c.Args, &args) // arguments that are no object are refused in their own words
	var texts []string
	for _, k := range slices.Sorted(maps.Keys(args)) {
		if text, ok := args[k].(string); ok {
			texts = append(texts, text)
		}
	}
	base := ""
	if len(texts) == 1 {
		base = slug(texts[0])
	}
	if base == "" {
		base = slug(c.Tool)
	}
	if base == "" {
		base = "answer"
	}
	name := base
	for n := 2; taken[name]; n++ {
		end := fmt.Sprintf("-%d", n)
		name = strings.TrimRight(base[:min(len(base), maxCallName-len(end))], "-") + end
	}
	return name
}

// maxCallName is the longest name of a call, the bound of a saved read's (mcpclient).
const maxCallName = 24

// slug writes a name as a key of the input: lower-case letters, digits and hyphens, a letter first; "" when nothing is left of it.
func slug(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9' && b.Len() > 0:
			b.WriteRune(r)
		case b.Len() > 0 && !strings.HasSuffix(b.String(), "-"):
			b.WriteByte('-')
		}
	}
	out := b.String()
	return strings.TrimRight(out[:min(len(out), maxCallName)], "-")
}

// checkCallSource is the refusal of a call that is of no server: a source that is off or does not have the read, or a name nobody has.
func checkCallSource(t *toolsState, set settings, c scriptCall) *stacksdk.ToolResult {
	src, found := sourceNamed(set, c.readsFrom())
	if !c.ofSource() || !found || !src.Enabled || src.Validate() != nil {
		res := refuse("%q is not a tool a script can read: write it as it is in your list of tools, one of %s", stacksdk.CleanText(c.Tool, 80), strings.Join(scriptToolNames(t, set), ", "))
		return &res
	}
	if msg := readMissing([]panels.Piece{{Tool: c.Tool, Args: c.Args}}, set); msg != "" {
		res := refuse("%s", msg)
		return &res
	}
	if _, read := c.sourceRead(set); read == "" {
		res := noRead(c.Tool, src.Reads, c.readAsked(set))
		return &res
	}
	return nil
}

func (c scriptCall) readAsked(set settings) string {
	_, read, _ := readAsked(panels.Piece{Tool: c.Tool, Args: c.Args}, set)
	return read
}

// sourceRead is the source and the read of a call of one, the read "" when the source is not on or does not have it.
func (c scriptCall) sourceRead(set settings) (source, read string) {
	src, found := sourceNamed(set, c.readsFrom())
	if !c.ofSource() || !found || set.SourcesOff || !src.Enabled || src.Validate() != nil {
		return "", ""
	}
	rd, ok := src.ReadNamed(c.readAsked(set))
	if !ok {
		return src.Name, ""
	}
	return src.Name, rd.Name
}

// callAnswer makes one call and gives its whole answer as JSON, or why there is none.
func (s *Stack) callAnswer(ctx context.Context, t *toolsState, set settings, c scriptCall) (json.RawMessage, string) {
	if c.ofSource() {
		source, read := c.sourceRead(set)
		if read == "" {
			return nil, "the source is off or no longer has that read"
		}
		return s.scriptInput(ctx, t, set, source, read)
	}
	if t.pool == nil || set.MCPOff {
		return nil, "MCP servers are not available now"
	}
	return t.pool.CallRead(ctx, c.Server, c.Tool, c.Args)
}

// maxScriptTools bounds the tools a refusal names.
const maxScriptTools = 24

// scriptToolNames is the tools a script can read, as the chat names them: those of the servers on Allow, and the sources with their reads, but
// for one kept off the chat.
func scriptToolNames(t *toolsState, set settings) []string {
	var out []string
	if t.pool != nil && !set.MCPOff {
		for _, tl := range t.pool.Tools() {
			if !tl.Ask && mcpclient.IsToolName(tl.Name) {
				out = append(out, tl.Name)
			}
		}
	}
	for _, src := range set.Sources {
		if !set.SourcesOff && src.Enabled && !src.PanelsOnly && src.Validate() == nil {
			out = append(out, sources.ToolName(src.Name)+readsNamed(sources.ToolName(src.Name), set))
		}
	}
	return out[:min(len(out), maxScriptTools)]
}

// holdsNothing says an answer has no value in it at any depth: a build would have only empty lists to go by. A zero and a false are values.
func holdsNothing(v any) bool {
	switch x := v.(type) {
	case nil:
		return true
	case string:
		return strings.TrimSpace(x) == ""
	case []any:
		return !slices.ContainsFunc(x, func(e any) bool { return !holdsNothing(e) })
	case map[string]any:
		for _, e := range x {
			if !holdsNothing(e) {
				return false
			}
		}
		return true
	}
	return false
}
