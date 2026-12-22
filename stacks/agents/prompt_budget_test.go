package agents

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"

	"llm-proxy-stacks/agents/sources"
	"llm-proxy-stacks/sdk"
)

// promptToolsGolden holds the definitions of the drafting tools as a chat's request carries them, for the core's tool-room eval
// (backend/internal/core/assistant/tool_room_eval_test.go), which cannot import them. This test keeps it in step with the code.
const promptToolsGolden = "testdata/prompt-tools.json"

// promptToolBudgets is the most each drafting tool may cost a request, whole, in characters of its definition: the sizes of 2026-12-21 with a little
// headroom. Every chat pays for these on every turn, so a longer description is a choice: raise the number in the same change and say why.
var promptToolBudgets = map[string]int{
	ProposePanelTool: 3600, ProposeBoardTool: 2600, ProposeSourceTool: 2900, ProposeWatchTool: 1300,
	ProposeScriptTool:  3000,                                                // 2400 until a script could have choices (ADR-0162)
	ProposeMCPReadTool: 1800, CheckSetupTool: 1600, ProposeWidgetTool: 1750, // 1000 until a widget could be given readings (ADR-0160): two more arguments, and this computer's paths, which the chat has no other way to learn
}

// promptTools are the drafting tools and one HTTP source with invented reads.
func promptTools() []stacksdk.DynamicTool {
	src := sources.Source{Name: "media", About: "the media server's library and sessions", URL: "http://192.0.2.10:8096", Enabled: true, Reads: []sources.Read{
		{Name: "counts", Path: "/counts", About: "how many of each thing"}, {Name: "sessions", Path: "/sessions", About: "who is watching now"},
	}}
	items := []setupItem{{Kind: "mcp", Name: "home"}, {Kind: "source", Name: "media"}}
	return []stacksdk.DynamicTool{
		proposePanelTool(nil, nil), proposeBoardTool(), checkSetupTool(items), proposeSourceTool(), proposeWatchTool(), proposeScriptTool(), proposeMCPReadTool(), proposeWidgetTool(nil, map[string]bool{coreMachineTool: true}), src.Tool(),
	}
}

func TestPromptTools_StayWithinTheirBudgetAndTheEvalSeesTheRealOnes(t *testing.T) {
	tools := promptTools()
	for _, tool := range tools {
		size := len(tool.Name) + len(tool.Description) + len(tool.Schema)
		budget, drafting := promptToolBudgets[tool.Name]
		if drafting && size > budget {
			t.Errorf("%s costs every request %d characters, over its budget of %d", tool.Name, size, budget)
		}
		t.Logf("%s %d", tool.Name, size)
	}
	want, err := json.MarshalIndent(tools, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	want = append(want, '\n')
	if os.Getenv("UPDATE_GOLDEN") != "" {
		if err := os.WriteFile(promptToolsGolden, want, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := os.ReadFile(promptToolsGolden)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("%s is out of date: run UPDATE_GOLDEN=1 go test -run TestPromptTools . in stacks/agents, then the backend's TestToolRoomEval", promptToolsGolden)
	}
}
