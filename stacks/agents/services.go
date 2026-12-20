package agents

import (
	"context"
	"net/url"
	"slices"
	"strings"

	"llm-proxy-stacks/agents/mcpclient"
	"llm-proxy-stacks/agents/sources"
	"llm-proxy-stacks/sdk"
)

// Services reports the owner's MCP servers and HTTP sources for the assistant's capability panel (ADR-0099), from what the stack already
// holds: the saved settings and each connection's last state. It never dials.
func (s *Stack) Services(ctx context.Context) ([]stacksdk.Service, error) {
	t := s.toolsNow()
	if t == nil {
		return nil, nil
	}
	set := s.settingsNow(ctx)
	var out []stacksdk.Service
	for _, v := range t.pool.Views() {
		out = append(out, s.serverFact(set, v))
	}
	for _, src := range set.Sources {
		sv := sourceService(src, set.SourcesOff)
		// A source kept for panels only is offered no chat step, a panel draft included (ADR-0146).
		sv.Panel = !set.PanelsOff && sv.Status == stacksdk.ServiceReady && !src.PanelsOnly
		sv.IdleDays = s.use.idleDays(kindSource, src.Name, s.now())
		if t.reader != nil {
			markCut(&sv, t.reader.States(src))
		}
		if sv.Panel {
			sv.ScriptReads = slices.Clone(sv.Parts)
		}
		out = append(out, sv)
	}
	if len(out) > stacksdk.MaxServices {
		out = out[:stacksdk.MaxServices]
	}
	return out, nil
}

var _ stacksdk.ServiceSource = (*Stack)(nil)

// serverFact is one MCP server as the capability panel sees it, with the saved reads a script may be built over while it is on Allow and panels can read it.
func (s *Stack) serverFact(set settings, v mcpclient.View) stacksdk.Service {
	sv := serverService(v, set.MCPOff)
	sv.Panel = !set.PanelsOff && sv.Status == stacksdk.ServiceReady && (!sv.Ask || len(v.PanelTools) > 0)
	sv.IdleDays = s.use.idleDays(kindServer, v.Name, s.now())
	if sv.Panel {
		sv.ScriptReads = scriptReadParts(mcpScriptReads(set, v.Name))
	}
	return sv
}

func serverService(v mcpclient.View, off bool) stacksdk.Service {
	sv := stacksdk.Service{Kind: stacksdk.ServiceMCP, Name: v.Name, Host: hostOf(v.URL), Ask: v.Trust != mcpclient.TrustAllow}
	switch {
	case off || !v.Enabled || v.Status == mcpclient.StatusOff:
		sv.Status, sv.Problem = stacksdk.ServiceOff, "switched off"
		return sv
	case v.Status == string(mcpclient.StatusConnecting):
		sv.Status, sv.Problem = stacksdk.ServiceFailing, "still connecting"
		return sv
	case v.Status != string(mcpclient.StatusReady):
		sv.Status, sv.Problem = stacksdk.ServiceFailing, firstNonEmpty(v.Problem, "not connected")
		return sv
	}
	sv.Status = stacksdk.ServiceReady
	for _, tl := range v.Tools {
		switch {
		case tl.Disabled:
		case tl.Name == mcpclient.GuideToolID:
			sv.Guide = true
		case len(sv.Parts) < stacksdk.MaxServiceParts:
			sv.Parts = append(sv.Parts, stacksdk.ServicePart{Name: mcpclient.ToolName(v.Name, tl.Name, stacksdk.MaxDynamicToolName), About: tl.Name})
		}
	}
	return sv
}

// markCut flags the reads whose last chat call was too large for the chat (ADR-0106), so next steps can offer to redraft them.
func markCut(sv *stacksdk.Service, states []sources.ReadState) {
	for i, p := range sv.Parts {
		for _, st := range states {
			if st.Name != p.Name {
				continue
			}
			if st.State == sources.StateNeedsPicks || st.State == sources.StateTooBig {
				sv.Parts[i].Cut = true
			}
			// A field the last answer left empty is not offered as something a script can use.
			sv.Parts[i].Fields = slices.DeleteFunc(slices.Clone(p.Fields), func(l string) bool { return slices.Contains(st.Dry, l) })
		}
	}
}

func sourceService(src sources.Source, off bool) stacksdk.Service {
	sv := stacksdk.Service{Kind: stacksdk.ServiceHTTP, Name: src.Name, Host: hostOf(src.URL), Status: stacksdk.ServiceReady, Tool: sources.ToolName(src.Name)}
	switch {
	case off || !src.Enabled:
		sv.Status, sv.Problem = stacksdk.ServiceOff, "switched off"
	default:
		if err := src.Validate(); err != nil {
			sv.Status, sv.Problem = stacksdk.ServiceFailing, needsFix(err)
		}
	}
	if src.PanelsOnly {
		// Kept for panels only (ADR-0146): the chat is shown no tool and no read of it, so no next step offers one.
		sv.Tool = ""
		return sv
	}
	for _, rd := range src.Reads {
		if len(sv.Parts) == stacksdk.MaxServiceParts {
			break
		}
		sv.Parts = append(sv.Parts, stacksdk.ServicePart{Name: rd.Name, About: rd.About, Fields: fieldLabels(rd.Fields)})
	}
	return sv
}

// scriptReadParts are saved reads as the parts a service reports: name, words, and the labels of the values each picks.
func scriptReadParts(reads []sources.Read) []stacksdk.ServicePart {
	var out []stacksdk.ServicePart
	for _, rd := range reads {
		if len(out) == stacksdk.MaxServiceParts {
			break
		}
		out = append(out, stacksdk.ServicePart{Name: rd.Name, About: rd.About, Fields: fieldLabels(rd.Fields)})
	}
	return out
}

func firstNonEmpty(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}

// hostOf is the host name or address of a saved address, with no port: what the core keeps the terminal from naming (ADR-0104). "" when it
// does not parse.
func hostOf(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return u.Hostname()
}

// needsFix says why a saved source cannot be read, in the check's own fixed words (a saved entry fails a check when a field was lost on the way
// to the store, or a rule tightened after it was saved), so the model and the owner see the actual fault, not a guess. Bounded like an MCP
// server's invalid entry (mcpclient problemOfInvalid).
func needsFix(err error) string {
	return stacksdk.CleanText("it needs a fix before it can be read: "+strings.TrimPrefix(err.Error(), sources.ErrInvalid.Error()+": "), 200)
}

// fieldLabels are the labels a read picks, so a next-step example is offered only for what the read really names.
func fieldLabels(fields []sources.Field) []string {
	var out []string
	for _, f := range fields {
		if l := strings.TrimSpace(f.Label); l != "" {
			out = append(out, l)
		}
	}
	return out
}
