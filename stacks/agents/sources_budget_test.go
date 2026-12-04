package agents

import (
	"strings"
	"testing"

	"llm-proxy-stacks/sdk"
)

// A tool whose schema is over the core's bound is dropped whole, and the cut-read step (ADR-0106) needs propose_source offered. The
// description's own bound is checked in TestProposeSource_UnitsStayAsTheServiceHasThem.
func TestProposeSourceTool_SchemaFitsTheCoreBound(t *testing.T) {
	if n := len(proposeSourceSchema); n > stacksdk.MaxDynamicToolSchema {
		t.Fatalf("schema is %d bytes, the bound is %d", n, stacksdk.MaxDynamicToolSchema)
	}
	if strings.Contains(proposeSourceSchema, "divide") {
		t.Error("a field names the unit the service sends; it never divides (ADR-0109)")
	}
	if !strings.HasSuffix(proposeSourceDescription, stacksdk.DraftFixRule) {
		t.Error("the draft rule ends the description")
	}
}
