package agents

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	stacksdk "llm-proxy-stacks/sdk"
)

// startedWithLamp is a home hub whose lamp has a state and nothing else, and answers any other metric with no data.
func startedWithLamp(t *testing.T) *Stack {
	t.Helper()
	ms := server.NewMCPServer("fixture", "1.0", server.WithToolCapabilities(true))
	read := mcp.WithReadOnlyHintAnnotation(true)
	ms.AddTool(mcp.NewTool("query_device", read, mcp.WithString("target_name", mcp.Required()), mcp.WithArray("metrics", mcp.WithStringItems())),
		func(_ context.Context, r mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			metrics := r.GetStringSlice("metrics", nil)
			if len(metrics) > 0 && metrics[0] != "state" {
				return mcp.NewToolResultText(`{"status":"ok","data":[]}`), nil
			}
			return mcp.NewToolResultText(`{"status":"ok","data":[{"device":"` + r.GetString("target_name", "") + `","property":"state","values":[{"value":"off"}]}]}`), nil
		})
	ms.AddTool(mcp.NewTool("query_integration", read, mcp.WithString("target_name", mcp.Required())),
		func(context.Context, mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			return mcp.NewToolResultText(`{"name":"x"}`), nil
		})
	ts := httptest.NewServer(server.NewStreamableHTTPServer(ms))
	t.Cleanup(ts.Close)
	s := startedWithScripts(t)
	addAllowed(t, s, ts.URL)
	return s
}

// conv_n3_4317_2: the device stands where the tool goes, and only one tool takes what is beside it.
func TestProposePanel_ADeviceInTheToolsPlace(t *testing.T) {
	s := startedWithLamp(t)
	draft := `{"title":"Lamp","pieces":[{"kind":"text","title":"Hall lamp","tool":"hall-lamp","args":{"metrics":["state"],"target_name":"hall-lamp"},"path":"data[0].values[0].value"}]}`
	_, _, _ = proposed(t, s, ProposePanelTool, draft)
	if text, card, _ := proposed(t, s, ProposePanelTool, draft); !strings.Contains(card, `"tool":"mcp__files__query_device"`) || !strings.Contains(text, `"hall-lamp" is no tool`) {
		t.Errorf("%s\n%s", text, card)
	}
	// Both tools take a target_name alone, so neither is chosen.
	if text, card, failed := proposed(t, s, ProposePanelTool, `{"title":"Lamp","tool":"hall-lamp","args":{"target_name":"hall-lamp"}}`); !failed || card != "" {
		t.Errorf("%s\n%s", text, card)
	}
}

// conv_n3_9072_0: the whole script request, written into a panel's draft.
func TestProposePanel_AScriptRequestInsideIsPassedOn(t *testing.T) {
	inner := `{"request":"Compute the ratio of free to size","calls":[` + sawFolders + `,` + sawDisks + `]}`
	for _, draft := range []string{
		`{"title":"Ratio","tool":"propose_script_source","args":` + inner + `}`,
		`{"title":"Ratio","tools":["propose_script_source"],"args":` + inner + `}`,
		`{"title":"Ratio","tool":"propose_script_source",` + inner[1:],
	} {
		s, _ := scriptEvalStack(t)
		if res, err := s.CallDynamic(t.Context(), ProposePanelTool, json.RawMessage(draft)); err != nil || res.Card.Kind != ScriptCardKind {
			t.Errorf("%s\n%v %+v", draft, err, res)
		}
	}
}

// conv_n3_4317_0: seven metrics that the lamp does not have, each answered with nothing.
func TestOwnerWords_AnEmptyAnswerIsAskedAgainWithoutItsMetric(t *testing.T) {
	s := startedWithLamp(t)
	seen := func(name, metric string) string {
		return `{"tool":"mcp__files__query_device","args":{"target_name":"` + name + `","metrics":["` + metric + `"]}}`
	}
	res := afterFailing(t, s, "Make a panel with the tv socket and the hall lamp", seen("tv-socket", "state"), seen("hall-lamp", "brightness"))
	if pieces := cardPieces(t, res); len(pieces) != 2 || strings.Contains(string(pieces[1].Args), "brightness") || pieces[1].Path != "data[0].values[0].value" {
		t.Errorf("%s", res.Card.Data)
	}
}

func TestOwnerWords_ABuildThatCannotStartIsSaid(t *testing.T) {
	s, fs := scriptEvalStack(t)
	fs.buildErr = &stacksdk.Error{Message: "another script is being built"}
	res := afterFailing(t, s, "Make a panel with the free space of each folder as a share of its disk", sawFolders, sawDisks)
	if res.Card.Kind != stacksdk.DraftReplyCard || !strings.Contains(string(res.Card.Data), "another script is being built") {
		t.Errorf("%s %s", res.Card.Kind, res.Card.Data)
	}
}
