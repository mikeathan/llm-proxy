package mcpclient

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"llm-proxy-stacks/sdk"
)

// A guide longer than the room it is answered in must keep what a model needs. Nodeherder's lists its integrations as 6 KB of JSON first and its usage
// text after; the chat's cap kept both ends and cut the middle, so the names in the usage text were lost (conv_20261221164624). Nothing here is written
// for one server: prose goes before JSON, the answer is sized to the room it is given, and what is left out is named.
func guideFixture() []GuideDoc {
	jsonDoc := `{"data":{"integrations":[` + strings.Repeat(`{"id":"a63d1b6d","name":"Air quality","type":"air_quality"},`, 120) + `{}]}}`
	prose := "## Devices\nUse the device name exactly: SENTINEL-DEVICE-NAME, Attic Room Rain Sensor.\n" + strings.Repeat("More rules about metrics and booleans. ", 150)
	return []GuideDoc{
		{URI: "nodeherder://integrations", Name: "Integrations", Text: jsonDoc, JSON: true},
		{URI: "nodeherder://system-prompt", Name: "System prompt", Text: prose},
	}
}

func TestGuideText_ProseGoesBeforeJSONAndTheAnswerFitsTheRoom(t *testing.T) {
	const room = 3000
	got := guideText("nodeherder", guideFixture(), room)
	if enc, _ := json.Marshal(got); len(enc)-2 > room {
		t.Fatalf("the answer sizes itself to its room: %d encoded > %d", len(enc)-2, room)
	}
	if !strings.Contains(got, "SENTINEL-DEVICE-NAME") || !strings.Contains(got, "Attic Room Rain Sensor") {
		t.Errorf("the usage text's names survive: %q", got[:min(len(got), 600)])
	}
	if i, j := strings.Index(got, "system-prompt"), strings.Index(got, "nodeherder://integrations"); i < 0 || (j >= 0 && j < i) {
		t.Errorf("prose is listed before JSON: %d %d", i, j)
	}
	if !strings.Contains(got, "not shown") || !strings.Contains(got, "nodeherder://integrations") {
		t.Errorf("what is left out is named: %q", got[max(0, len(got)-300):])
	}
	if strings.Contains(got, "targeted tools") {
		t.Errorf("no pointer to a tool that does not exist")
	}
}

func TestGuideText_WithRoomForEverythingItIsWhole(t *testing.T) {
	docs := []GuideDoc{{URI: "x://a", Name: "A", Text: "short"}, {URI: "x://b", Name: "B", Text: `{"k":1}`, JSON: true}}
	got := guideText("s", docs, 0)
	if !strings.Contains(got, "short") || !strings.Contains(got, `{"k":1}`) || strings.Contains(got, "not shown") {
		t.Errorf("%q", got)
	}
}

func TestPool_TheGuideToolSizesItselfToTheRoomTheCallerGives(t *testing.T) {
	p := newTestPool(t, testHTTP{})
	p.Reconcile(nil, true)
	got, ok := guideResult("nodeherder", guideFixture(), stacksdk.WithResultChars(context.Background(), 3000))
	if !ok || got.Truncated || !strings.Contains(got.Text, "SENTINEL-DEVICE-NAME") {
		t.Errorf("%+v", got)
	}
}
