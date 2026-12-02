package agents

import (
	"context"
	"encoding/json"
	"strings"

	"llm-proxy-stacks/agents/mcpclient"
	"llm-proxy-stacks/agents/panels"
	"llm-proxy-stacks/agents/sources"
	"llm-proxy-stacks/sdk"
)

// toolsNow is the Tools layer's state, or nil while the stack is not running.
func (s *Stack) toolsNow() *toolsState {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.tools
}

// settingsNow reads the settings on a path that must not wait.
func (s *Stack) settingsNow(ctx context.Context) settings {
	ctx, cancel := context.WithTimeout(ctx, settingsTimeout)
	defer cancel()
	return s.w.settings(ctx)
}

// ListTools offers, from what the stack already holds and without waiting on anything: the tools and guides of the ready MCP servers, one tool
// for each HTTP source, and propose_panel when panels are on and there is something a panel could read. A module that is off offers nothing.
func (s *Stack) ListTools(ctx context.Context) ([]stacksdk.DynamicTool, error) {
	t := s.toolsNow()
	if t == nil {
		return nil, nil
	}
	set := s.settingsNow(ctx)
	out := dataTools(t, set)
	if !set.PanelsOff && len(readable(out)) > 0 && len(out) < stacksdk.MaxDynamicTools {
		out = append(out, proposePanelTool())
	}
	return out, nil
}

// dataTools are the tools that answer with data: the MCP servers' (and their guides) and the HTTP sources'.
func dataTools(t *toolsState, set settings) []stacksdk.DynamicTool {
	var out []stacksdk.DynamicTool
	if !set.MCPOff {
		out = append(out, t.pool.Tools()...)
	}
	if !set.SourcesOff {
		for _, src := range set.Sources {
			if len(out) >= stacksdk.MaxDynamicTools {
				break
			}
			if src.Enabled && src.Validate() == nil {
				out = append(out, src.Tool())
			}
		}
	}
	return out
}

// readable is the names a panel piece may read: every data tool but a guide, which is words for the model and not data.
func readable(tools []stacksdk.DynamicTool) map[string]bool {
	names := map[string]bool{}
	for _, tl := range tools {
		if !strings.HasPrefix(tl.Name, mcpclient.GuideToolName("")) {
			names[tl.Name] = true
		}
	}
	return names
}

// CallDynamic runs one tool by the name ListTools gave it.
func (s *Stack) CallDynamic(ctx context.Context, name string, args json.RawMessage) (stacksdk.ToolResult, error) {
	t := s.toolsNow()
	if t == nil {
		return stacksdk.ToolResult{}, stacksdk.Errorf(stacksdk.CodeUnavailable, "the agents stack is not running")
	}
	set := s.settingsNow(ctx)
	switch {
	case name == ProposePanelTool:
		if set.PanelsOff {
			return stacksdk.ToolResult{}, errPanelsOff
		}
		return s.proposePanel(ctx, t, set, args), nil
	case strings.HasPrefix(name, sources.ToolPrefix):
		return s.callSource(ctx, t, set, name)
	}
	if set.MCPOff {
		return stacksdk.ToolResult{}, errMCPOff
	}
	return t.pool.Call(ctx, name, args)
}

// callSource reads one source. Its failures are the reader's fixed phrases, never the address.
func (s *Stack) callSource(ctx context.Context, t *toolsState, set settings, name string) (stacksdk.ToolResult, error) {
	if set.SourcesOff {
		return stacksdk.ToolResult{}, errSourcesOff
	}
	for _, src := range set.Sources {
		if sources.ToolName(src.Name) != name || !src.Enabled {
			continue
		}
		reading, err := t.reader.Read(ctx, src)
		if err != nil {
			return stacksdk.ToolResult{IsError: true, Text: err.Error()}, nil
		}
		return stacksdk.ToolResult{Text: reading.ToolText()}, nil
	}
	return stacksdk.ToolResult{}, stacksdk.Errorf(stacksdk.CodeNotFound, "no such source is offered now")
}

// stackCaller lets a panel call the stack's data tools, and nothing else: never propose_panel, never a guide.
type stackCaller struct {
	s *Stack
}

func (c stackCaller) Call(ctx context.Context, tool string, args json.RawMessage) (stacksdk.ToolResult, error) {
	t := c.s.toolsNow()
	if t == nil {
		return stacksdk.ToolResult{}, stacksdk.Errorf(stacksdk.CodeUnavailable, "the agents stack is not running")
	}
	if !readable(dataTools(t, c.s.settingsNow(ctx)))[tool] {
		return stacksdk.ToolResult{}, stacksdk.Errorf(stacksdk.CodeNotFound, "the tool is not offered now: its server or source is off or gone")
	}
	return c.s.CallDynamic(ctx, tool, args)
}

var _ panels.Caller = stackCaller{}
