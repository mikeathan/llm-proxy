package agents

import (
	"strings"
	"testing"

	"llm-proxy-stacks/sdk"
)

func TestDraftToolDescriptionsAreNotCutOffTheirClosingRule(t *testing.T) {
	for _, d := range []stacksdk.DynamicTool{proposeScriptTool(), proposeMCPReadTool()} {
		if !strings.HasSuffix(d.Description, "answers gets its answer, not a draft.") {
			t.Errorf("%s loses the end of its description to the cap (%d bytes): %q", d.Name, len(d.Description), d.Description[max(0, len(d.Description)-80):])
		}
	}
}
