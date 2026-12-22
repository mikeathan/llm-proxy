package agents

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"llm-proxy-stacks/sdk"
)

// totalReading is a reading of the router source's summary, as a piece.
const totalReading = `{"kind":"number","title":"Total","tool":"source__router","args":{"read":"summary"},"path":"values[0].value","unit":"W"}`

func proposeWidgetWith(t *testing.T, s *Stack, args string) (stacksdk.ToolResult, widgetCard) {
	t.Helper()
	res, err := s.CallDynamic(t.Context(), ProposeWidgetTool, json.RawMessage(args))
	if err != nil {
		t.Fatal(err)
	}
	var card widgetCard
	if !res.IsError {
		if err := json.Unmarshal(res.Card.Data, &card); err != nil {
			t.Fatal(err)
		}
	}
	return res, card
}

func saveWithReadings(t *testing.T, s *Stack, body string) map[string]any {
	t.Helper()
	status, out := call(t, s, http.MethodPost, RouteWidgetReadings, body)
	if status != http.StatusCreated && status != http.StatusOK {
		t.Fatalf("save: %d %v", status, out)
	}
	return out
}

func TestProposeWidget_TellsTheBuilderNamesAndShapesNeverAValue(t *testing.T) {
	s, _, fs := startedWithScript(t)
	res, card := proposeWidgetWith(t, s, `{"title":"Gauge","request":"a gauge","every":120,"readings":[`+totalReading+`]}`)
	if res.IsError || len(card.Readings) != 1 || card.Readings[0].Tool != "source__router" || card.Every != 120 {
		t.Fatalf("the card lists the exact call: %+v %+v", res, card)
	}
	got := fs.started[0].Readings
	if len(got) != 1 || got[0].Name != "Total" || got[0].Kind != "number" || got[0].Unit != "W" {
		t.Errorf("the builder is told %+v", got)
	}
	if req := mustJSON(fs.started[0]); strings.Contains(req, "source__") || strings.Contains(req, "values[") {
		t.Errorf("the builder is told where a value comes from: %s", req)
	}
}

func TestProposeWidget_RefusesReadingsAPanelCouldNotHave(t *testing.T) {
	s, _, fs := startedWithScript(t)
	for name, c := range map[string]struct{ reading, want string }{
		"a tool not offered":   {`{"kind":"number","title":"n","tool":"nobody__x"}`, "nobody__x"},
		"a path with nothing":  {strings.Replace(totalReading, "values[0].value", "nope", 1), "Fix each one"},
		"two of the same name": {totalReading + "," + totalReading, "its own title"},
	} {
		res, _ := proposeWidgetWith(t, s, `{"title":"G","request":"a gauge","readings":[`+c.reading+`]}`)
		if !res.IsError || !strings.Contains(res.Text, c.want) {
			t.Errorf("%s: %+v", name, res)
		}
	}
	if len(fs.started) != 0 {
		t.Errorf("a refused proposal starts no build: %+v", fs.started)
	}
}

// ADR-0146: what is kept for panels only never reaches a chat, so it is refused by name before anything is read.
func TestProposeWidget_ASourceKeptForPanelsOnlyIsRefusedBeforeItIsRead(t *testing.T) {
	s, _, _ := startedWithScript(t)
	ts, hits := jsonServer(t, `{"a":1}`)
	if status, out := call(t, s, http.MethodPost, RouteSources, `{"name":"health","url":"`+ts.URL+`","panels_only":true,"reads":[`+summaryRead+`]}`); status != http.StatusCreated {
		t.Fatalf("source: %d %v", status, out)
	}
	before := hits.Load()
	res, _ := proposeWidgetWith(t, s, `{"title":"G","request":"a gauge","readings":[`+strings.Replace(totalReading, "source__router", "source__health", 1)+`]}`)
	if !res.IsError || !strings.Contains(res.Text, "kept for dashboard panels only") || hits.Load() != before {
		t.Errorf("%+v, read %d times", res, hits.Load()-before)
	}
}

// The ordinary save may never lead to code that is given data: not with readings of its own, and not as new code for a widget that has some.
func TestWidgetSave_WithoutThePassphraseNeverTouchesReadings(t *testing.T) {
	s, _, fs := startedWithWidget(t)
	if status, _ := call(t, s, http.MethodPost, RouteWidgets, `{"build":"b1","title":"G","readings":[`+totalReading+`]}`); status != http.StatusForbidden {
		t.Errorf("readings on the ordinary route: %d", status)
	}
	p := saveWithReadings(t, s, `{"build":"b1","title":"Gauge","readings":[`+totalReading+`]}`)
	fs.ready(calcCode2)
	if status, _ := call(t, s, http.MethodPost, RouteWidgets, `{"build":"b1","replaces":"gauge"}`); status != http.StatusForbidden {
		t.Errorf("new code for a widget with readings on the ordinary route: %d", status)
	}
	if _, out := call(t, s, http.MethodGet, RoutePanelData+"?id=gauge", ""); out["widget"] != p["widget"] || len(fs.taken) != 0 {
		t.Errorf("a refused save changed the widget: %v", out)
	}
	if keptCodes(t, s) != 1 {
		t.Error("a refused save keeps no code")
	}
}

func TestWidgetReadings_AreReadThroughThePanelAndCheckedAtTheSave(t *testing.T) {
	s, _, _ := startedWithWidget(t)
	if status, _ := call(t, s, http.MethodPost, RouteWidgetReadings, `{"build":"b1","title":"G","readings":[{"kind":"number","title":"n","tool":"nobody__x"}]}`); status != http.StatusBadRequest {
		t.Errorf("a tool that is not offered: %d", status)
	}
	p := saveWithReadings(t, s, `{"build":"b1","title":"Gauge","every":120,"readings":[`+totalReading+`]}`)
	if p["every"] != float64(120) || p["manual"] != nil {
		t.Errorf("a widget with readings refreshes by itself: %v", p)
	}
	_, out := call(t, s, http.MethodGet, RoutePanelData+"?id=gauge", "")
	pieces, _ := out["pieces"].([]any)
	if len(pieces) != 1 || out["widget"] != p["widget"] {
		t.Fatalf("view = %v", out)
	}
	if one := pieces[0].(map[string]any); one["title"] != "Total" || one["problem"] != nil || one["number"] == nil {
		t.Errorf("reading = %v", one)
	}
}

func TestWidgetReadings_AChangeKeepsThemUnlessToldOtherwise(t *testing.T) {
	s, _, fs := startedWithWidget(t)
	saveWithReadings(t, s, `{"build":"b1","title":"Gauge","every":120,"readings":[`+totalReading+`]}`)
	res, card := proposeWidgetWith(t, s, `{"title":"","request":"larger","replaces":"gauge"}`)
	if res.IsError || !card.ReplacesReads || len(card.Readings) != 1 || card.Every != 120 || len(fs.started[0].Readings) != 1 {
		t.Fatalf("left out, they stay: %+v %+v", res, card)
	}
	_, card = proposeWidgetWith(t, s, `{"title":"","request":"no data","replaces":"gauge","readings":[]}`)
	if !card.ReplacesReads || len(card.Readings) != 0 || len(fs.started[1].Readings) != 0 {
		t.Fatalf("[] takes them away, and its save is still the one with the passphrase: %+v", card)
	}
	fs.ready(calcCode2)
	if p := saveWithReadings(t, s, `{"build":"b1","replaces":"gauge"}`); len(p["pieces"].([]any)) != 0 || p["manual"] != true {
		t.Errorf("panel = %v", p)
	}
	fs.ready(calcCode)
	if p := saveWithReadings(t, s, `{"build":"b1","replaces":"gauge","readings":[`+totalReading+`]}`); len(p["pieces"].([]any)) != 1 || p["manual"] != nil {
		t.Errorf("given some again, it refreshes again: %v", p)
	}
}

func TestCheckSetup_AWidgetWithReadingsStandsAsTheyDo(t *testing.T) {
	s, _, _ := startedWithWidget(t)
	saveWithReadings(t, s, `{"build":"b1","title":"Gauge","readings":[`+totalReading+`]}`)
	res, err := s.CallDynamic(t.Context(), CheckSetupTool, json.RawMessage(`{"kind":"panel","name":"gauge","fresh":true}`))
	if err != nil || res.IsError || !strings.Contains(res.Text, `"status":"ok"`) || !strings.Contains(res.Text, "source__router") || !strings.Contains(res.Text, "propose_widget with replaces") {
		t.Errorf("%v %+v", err, res)
	}
}

func TestProposeWidgetTool_OffersReadingsOnlyWhenSomethingCanBeRead(t *testing.T) {
	for reads, want := range map[bool]bool{true: true, false: false} {
		tool := proposeWidgetTool(nil, reads)
		if got := strings.Contains(string(tool.Schema), `"readings"`); got != want || !json.Valid(tool.Schema) {
			t.Errorf("reads %v: schema %s", reads, tool.Schema)
		}
	}
}
