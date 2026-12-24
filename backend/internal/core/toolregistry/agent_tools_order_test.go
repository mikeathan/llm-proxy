package toolregistry

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"llm-proxy-stacks/sdk"
)

// The Agents stack's real tools (its golden file, which its own test keeps true) as the model reads them. Its evals send the same order, so what they measure is
// what the service sends: in conv_20261223201436 the names were sorted here, the tool came after the buttons and the pieces, and the model never named it.
func TestAgentTools_TheModelReadsTheToolRightAfterTheTitle(t *testing.T) {
	raw, err := os.ReadFile("../../../../stacks/agents/testdata/prompt-tools.json")
	if err != nil {
		t.Fatal(err)
	}
	var tools []stacksdk.DynamicTool
	if err := json.Unmarshal(raw, &tools); err != nil {
		t.Fatal(err)
	}
	s := NewStackTools()
	s.Set(&fakeSource{tools: tools})
	list, err := s.ListTools(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	for _, tl := range list {
		at := map[string]string{
			stacksdk.ProposePanelTool: `"properties":{"title":`,
			stacksdk.ProposeBoardTool: `"items":{"properties":{"title":{"description":"at most 60`,
		}[tl.Function.Name]
		if at == "" {
			continue
		}
		checked++
		sent, err := json.Marshal(tl.Function.Parameters)
		if err != nil {
			t.Fatal(err)
		}
		_, after, found := strings.Cut(string(sent), at)
		if tool := strings.Index(after, `"tool":`); !found || tool < 0 || strings.Contains(after[:tool], `"args":`) || strings.Contains(after[:tool], `"pieces":`) {
			t.Errorf("%s: the tool does not follow the title: %.400s", tl.Function.Name, sent)
		}
	}
	if checked != 2 {
		t.Errorf("checked %d tools", checked)
	}
}
