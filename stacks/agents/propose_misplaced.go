// propose_misplaced.go — a right call in the wrong slot of a draft (ADR-0177): a device's name where its tool goes, or a whole script request inside a panel's. LFM2.5 24B was
// refused for both with everything it needed in the draft (2026-12-24), and went on to something else.
package agents

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"llm-proxy-stacks/agents/panels"
	stacksdk "llm-proxy-stacks/sdk"
)

// proposePanelOrScript is a call of propose_panel, which may hold a script's request.
func (s *Stack) proposePanelOrScript(ctx context.Context, t *toolsState, set settings, args json.RawMessage) stacksdk.ToolResult {
	if script, ok := scriptInside(args); ok && scriptable(t, set) {
		return s.proposeScript(ctx, t, set, script)
	}
	return s.proposePanel(ctx, t, set, args)
}

// scriptInside is the script request that a draft of a panel is really made of: it names the script tool, and holds that tool's request and calls.
func scriptInside(raw json.RawMessage) (args json.RawMessage, ok bool) {
	var d struct {
		Args  json.RawMessage `json:"args"`
		Calls json.RawMessage `json:"calls"`
	}
	if !strings.Contains(string(raw), `"`+ProposeScriptTool+`"`) || json.Unmarshal(raw, &d) != nil {
		return nil, false
	}
	args = d.Args
	if len(d.Calls) > 0 {
		args = raw
	}
	var script struct {
		Request string            `json:"request"`
		Calls   []json.RawMessage `json:"calls"`
		Title   string            `json:"title"`
	}
	if json.Unmarshal(args, &script) != nil || strings.TrimSpace(script.Request) == "" || len(script.Calls) == 0 {
		return nil, false
	}
	args, err := json.Marshal(script)
	return args, err == nil
}

// toolsByArgs puts the tool in where a draft has the value of one of its arguments in the tool's place ("hall-lamp"), and only one tool that panels read takes those
// arguments. A name that is nowhere else in the draft is refused as before.
func toolsByArgs(d *draftPanel, data []stacksdk.DynamicTool, names map[string]bool, set settings) (note string) {
	fix := func(tool *string, args json.RawMessage) {
		own := []panels.Piece{{Tool: strings.TrimSpace(*tool), Args: args}}
		nameSources(own, set)
		if own[0].Tool == "" || !slices.Contains(textsOf(args), own[0].Tool) || slices.ContainsFunc(data, func(tl stacksdk.DynamicTool) bool { return tl.Name == own[0].Tool }) {
			return
		}
		if fits := toolTaking(args, data, names); fits != "" {
			note += fmt.Sprintf(" %q is no tool; its arguments are those of %s.", stacksdk.CleanText(*tool, 60), fits)
			*tool = fits
		}
	}
	d.Pieces = slices.Clone(d.Pieces)
	for i := range d.Pieces {
		fix(&d.Pieces[i].Tool, d.Pieces[i].Args)
	}
	if len(d.Pieces) == 0 {
		fix(&d.Tool, d.Args)
	}
	return note
}

// textsOf is the plain texts among a call's arguments.
func textsOf(args json.RawMessage) (texts []string) {
	var given map[string]any
	if json.Unmarshal(args, &given) != nil {
		return nil
	}
	for _, v := range given {
		if text, ok := v.(string); ok {
			texts = append(texts, text)
		}
	}
	return texts
}

// toolTaking is the one readable tool that has every one of these arguments and needs no other, or "".
func toolTaking(args json.RawMessage, data []stacksdk.DynamicTool, names map[string]bool) (found string) {
	var given map[string]json.RawMessage
	if json.Unmarshal(args, &given) != nil || len(given) == 0 {
		return ""
	}
	for _, tl := range data {
		if !names[tl.Name] || !onlyReads(tl) || !takes(tl.Schema, given) {
			continue
		}
		if found != "" {
			return ""
		}
		found = tl.Name
	}
	return found
}

func takes(schema json.RawMessage, given map[string]json.RawMessage) bool {
	var has struct {
		Properties map[string]json.RawMessage `json:"properties"`
		Required   []string                   `json:"required"`
	}
	if json.Unmarshal(schema, &has) != nil {
		return false
	}
	for name := range given {
		if _, ok := has.Properties[name]; !ok {
			return false
		}
	}
	return !slices.ContainsFunc(has.Required, func(name string) bool { return given[name] == nil })
}

// readAsAsked reads a call of the chat again. One that gave nothing is tried once more with only its plain texts: the model had asked a lamp for its "brightness" and its "level",
// which it does not have, and without them it says that it is off.
func (s *Stack) readAsAsked(ctx context.Context, c stacksdk.SeenCall) (call stacksdk.SeenCall, answer string, ok bool) {
	answer, read := s.answerOf(ctx, panels.Piece{Tool: c.Tool, Args: c.Args})
	if read && isReading(answer) {
		return c, answer, true
	}
	var args map[string]any
	if !read || json.Unmarshal(c.Args, &args) != nil {
		return c, "", false
	}
	before := len(args)
	for name, v := range args {
		if _, isText := v.(string); !isText {
			delete(args, name)
		}
	}
	plainer, err := json.Marshal(args)
	if err != nil || len(args) == before || len(args) == 0 {
		return c, "", false
	}
	c.Args = plainer
	answer, read = s.answerOf(ctx, panels.Piece{Tool: c.Tool, Args: c.Args})
	return c, answer, read && isReading(answer)
}
