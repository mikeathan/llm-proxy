package agents

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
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

// The first example the capability panel shows is a gauge of this computer's memory and CPU use, and it needs nothing connected.
func TestProposeWidget_DrawsThisComputerWithNothingConnected(t *testing.T) {
	host, fs := newMCPHost().host(), &fakeScript{}
	host.Script, host.Machine = fs, &fakeMachine{view: diskView(84)}
	s := New()
	if err := s.Start(t.Context(), host); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Stop(context.Background()) })
	reading := func(title, path string) string {
		return `{"kind":"number","title":"` + title + `","tool":"machine","path":"` + path + `","unit":"%"}`
	}
	gauge := reading("Memory", "memory_percent") + "," + reading("CPU", "cpu_percent")
	res, card := proposeWidgetWith(t, s, `{"title":"Live gauge","request":"a round gauge","readings":[`+gauge+`]}`)
	if res.IsError || len(card.Readings) != 2 || len(fs.started) != 1 || len(fs.started[0].Readings) != 2 {
		t.Fatalf("%+v %+v", res, card)
	}
	// This computer's home is on the system disk, so there is no second disk to draw: the model is told, and nothing is built.
	if res, _ := proposeWidgetWith(t, s, `{"title":"Disks","request":"a bar","readings":[`+reading("Home", "disks.home.used_percent")+`]}`); !res.IsError || !res.Corrective || len(fs.started) != 1 {
		t.Errorf("a disk that is not there: %+v", res)
	}
}

// conv_20261222175755: the request named the memory and the CPU, no readings were passed, and a gauge with nothing to show was built.
func TestProposeWidget_AsksForTheReadingsOfARequestAboutThisComputer(t *testing.T) {
	host, fs := newMCPHost().host(), &fakeScript{}
	host.Script, host.Machine = fs, &fakeMachine{view: diskView(84)}
	s := New()
	if err := s.Start(t.Context(), host); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Stop(context.Background()) })
	res, _ := proposeWidgetWith(t, s, `{"title":"CPU & Memory Gauge","request":"Show a round gauge with two needles: CPU usage and memory usage"}`)
	if !res.IsError || !res.Corrective || len(fs.started) != 0 || !strings.Contains(res.Text, "memory_percent") {
		t.Fatalf("%+v, %d builds", res, len(fs.started))
	}
	if res, _ := proposeWidgetWith(t, s, `{"title":"Drawing","request":"a drawing of a CPU","readings":[]}`); res.IsError || len(fs.started) != 1 {
		t.Errorf("a model that says it wants none is taken at its word: %+v", res)
	}
	for request, want := range map[string]bool{
		"a gauge of memory and CPU use": true, "show how much RAM is used": true, "a bar of the disk space left": true, "how full is the disk, percent free": true,
		"a memory card game": false, "a disk throwing game": false, "a calculator": false, "a program that helps me use my time": false,
	} {
		if asksForMachine(request) != want {
			t.Errorf("%q: want %v", request, want)
		}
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
	for name, want := range map[string]bool{"source__router": true, coreMachineTool: true, "": false} {
		names := map[string]bool{}
		if name != "" {
			names[name] = true
		}
		tool := proposeWidgetTool(nil, names)
		if got := strings.Contains(string(tool.Schema), `"readings"`); got != want || !json.Valid(tool.Schema) {
			t.Errorf("reads %q: schema %s", name, tool.Schema)
		}
		// The chat has no tool that shows this computer's numbers by those names, so the description has to give them.
		if got := strings.Contains(tool.Description, "memory_percent"); got != (name == coreMachineTool) {
			t.Errorf("reads %q: %s", name, tool.Description)
		}
	}
}

// The owner may let a widget have its readings in a browser that cannot keep its frame closed. The passphrase is for that code: not for a widget that has
// changed since the owner read what it is given, and not for one that is given nothing.
func TestWidgetAllow_IsForTheCodeTheOwnerSaw(t *testing.T) {
	s, _, fs := startedWithWidget(t)
	p := saveWithReadings(t, s, `{"build":"b1","title":"Gauge","readings":[`+totalReading+`]}`)
	seen := `{"id":"gauge","widget":"` + p["widget"].(string) + `"}`
	if status, out := call(t, s, http.MethodPost, RouteWidgetAllow, seen); status != http.StatusOK {
		t.Fatalf("allow: %d %v", status, out)
	}
	fs.ready(calcCode2)
	saveWithReadings(t, s, `{"build":"b1","replaces":"gauge","readings":[`+totalReading+`]}`)
	fs.ready(calcCode)
	plain := saveWidget(t, s, `{"build":"b1","title":"Plain"}`)
	for name, c := range map[string]struct {
		body string
		want int
	}{
		"code that was replaced":  {seen, http.StatusConflict},
		"a widget with no data":   {`{"id":"plain","widget":"` + plain["widget"].(string) + `"}`, http.StatusConflict},
		"a panel that is gone":    {`{"id":"nobody","widget":"x"}`, http.StatusNotFound},
		"a request with no names": {`{}`, http.StatusBadRequest},
	} {
		if status, _ := call(t, s, http.MethodPost, RouteWidgetAllow, c.body); status != c.want {
			t.Errorf("%s: %d, want %d", name, status, c.want)
		}
	}
}

// A new install has no service connected, and this computer's own use can still be drawn: the tool says how, and the draft is read once like any other.
func TestProposeWidget_ThisComputerNeedsNothingConnected(t *testing.T) {
	host, fs := newMCPHost().host(), &fakeScript{}
	host.Script, host.Machine = fs, &fakeMachine{view: diskView(84)}
	s := New()
	if err := s.Start(t.Context(), host); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Stop(context.Background()) })
	tools, err := s.ListTools(t.Context())
	at := slices.IndexFunc(tools, func(tl stacksdk.DynamicTool) bool { return tl.Name == ProposeWidgetTool })
	if err != nil || at < 0 || !strings.Contains(string(tools[at].Schema), `"readings"`) || !strings.Contains(tools[at].Description, "disks.system.used_percent") {
		t.Fatalf("%v %+v", err, tools)
	}
	res, card := proposeWidgetWith(t, s, `{"title":"Memory","request":"a gauge","readings":[{"kind":"number","title":"Memory","tool":"machine","path":"memory_percent","unit":"%"},`+
		`{"kind":"number","title":"Disk","tool":"machine","path":"disks.system.used_percent","unit":"%"}]}`)
	if res.IsError || len(card.Readings) != 2 || len(fs.started) != 1 || len(fs.started[0].Readings) != 2 {
		t.Errorf("%+v %+v", res, card)
	}
}
