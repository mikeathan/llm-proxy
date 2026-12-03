package panels

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"llm-proxy-stacks/sdk"
)

// nodeherder is the shape Nodeherder's query_device answered on 2026-12-02.
const nodeherder = `{"status":"success","data":[{"expose":"temperature","values":[{"value":9.1,"unit":"°C","formatted_time":"2026-12-02T12:50:47Z"},{"value":9.3,"unit":"°C","formatted_time":"2026-12-02T12:55:47Z"}]},{"expose":"humidity","values":[{"value":86,"unit":"%"}]}]}`

type fakeCaller struct {
	answers map[string]stacksdk.ToolResult
	errs    map[string]error
	calls   []string
}

func (f *fakeCaller) Call(_ context.Context, tool string, args json.RawMessage) (stacksdk.ToolResult, error) {
	f.calls = append(f.calls, tool+" "+string(args))
	if err := f.errs[tool]; err != nil {
		return stacksdk.ToolResult{}, err
	}
	return f.answers[tool], nil
}

const tool = "mcp__nodeherder__query_device"

func offered(name string) bool { return name == tool || name == "source__pihole" }

func garden() Panel {
	args := json.RawMessage(`{"target_name":"Garden temperature","metrics":["temperature","humidity"],"aggregation":"last"}`)
	return Panel{Title: "Garden", Pieces: []Piece{
		{Kind: KindNumber, Title: "Temperature", Tool: tool, Args: args, Path: "data[0].values[0].value", Unit: "°C"},
		{Kind: KindNumber, Title: "Humidity", Tool: tool, Args: args, Path: "data[1].values[0].value", Unit: "%"},
		{Kind: KindStatus, Title: "Reading", Tool: tool, Args: args, Path: "status", Good: []string{"success"}},
		{Kind: KindChart, Title: "Today", Tool: tool, Args: args, Path: "data[0].values", X: "formatted_time", Value: "value"},
		{Kind: KindTable, Title: "All", Tool: tool, Args: args, Path: "data", Columns: []Column{{Label: "Metric", Path: "expose"}, {Label: "Now", Path: "values[0].value"}}},
		{Kind: KindList, Title: "Metrics", Tool: tool, Args: args, Path: "data", Label: "expose", Value: "values[0].unit"},
	}}.Normalize()
}

func TestNormalize(t *testing.T) {
	p := Panel{Title: "  Garden   & house ", Pieces: []Piece{{Args: json.RawMessage("{}")}}}.Normalize()
	if p.ID != "garden-house" || p.Title != "Garden & house" || p.Every != DefaultEvery || p.Pieces[0].Args != nil {
		t.Errorf("normalize: %+v", p)
	}
	long := IDFrom(strings.Repeat("abc ", 30))
	if long == "" || len(long) > MaxIDLen || IDFrom("!!!") != "panel" {
		t.Error("IDFrom bounds")
	}
	if len(CardID(IDFrom(strings.Repeat("x", 100)))) > 40 {
		t.Error("the card id must fit the dashboard's 40 characters")
	}
}

func TestValidate(t *testing.T) {
	if err := garden().Validate(offered); err != nil {
		t.Fatalf("garden: %v", err)
	}
	cases := map[string]func(*Panel){
		"no pieces":      func(p *Panel) { p.Pieces = nil },
		"too many":       func(p *Panel) { p.Pieces = append(p.Pieces, p.Pieces...) },
		"unknown tool":   func(p *Panel) { p.Pieces[0].Tool = "execute_terminal_command" },
		"guide":          func(p *Panel) { p.Pieces[0].Tool = "mcp_guide__nodeherder" },
		"args not obj":   func(p *Panel) { p.Pieces[0].Args = json.RawMessage(`[1]`) },
		"bad path":       func(p *Panel) { p.Pieces[0].Path = "a..b" },
		"bad kind":       func(p *Panel) { p.Pieces[0].Kind = "map" },
		"chart no value": func(p *Panel) { p.Pieces[3].Value = "" },
		"table no cols":  func(p *Panel) { p.Pieces[4].Columns = nil },
		"every":          func(p *Panel) { p.Every = 5 },
		"id":             func(p *Panel) { p.ID = "Garden!" },
		"title":          func(p *Panel) { p.Title = "" },
	}
	for what, mutate := range cases {
		p := garden()
		mutate(&p)
		if err := p.Validate(offered); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: want a refusal, got %v", what, err)
		}
	}
}

func TestResolve_OneCallPerToolAndArguments(t *testing.T) {
	f := &fakeCaller{answers: map[string]stacksdk.ToolResult{tool: {Text: nodeherder}}}
	now := time.Date(2026, 12, 2, 13, 0, 0, 0, time.UTC)
	v := Resolve(context.Background(), garden(), f, now)
	if len(f.calls) != 1 {
		t.Fatalf("six pieces on the same call should make one call, made %v", f.calls)
	}
	if v.ID != "garden" || !v.FetchedAt.Equal(now) || len(v.Pieces) != 6 {
		t.Fatalf("view: %+v", v)
	}
	temp, hum, status, chart, table, list := v.Pieces[0], v.Pieces[1], v.Pieces[2], v.Pieces[3], v.Pieces[4], v.Pieces[5]
	if temp.Number == nil || *temp.Number != 9.1 || temp.Unit != "°C" || hum.Number == nil || *hum.Number != 86 {
		t.Errorf("numbers: %+v %+v", temp, hum)
	}
	if status.OK == nil || !*status.OK || status.Value != "success" {
		t.Errorf("status: %+v", status)
	}
	if len(chart.Points) != 2 || chart.Points[1].Y != 9.3 || chart.Points[0].X != "2026-12-02T12:50:47Z" {
		t.Errorf("chart: %+v", chart.Points)
	}
	if strings.Join(table.Columns, "|") != "Metric|Now" || len(table.Rows) != 2 || table.Rows[1][0] != "humidity" || table.Rows[1][1] != "86" {
		t.Errorf("table: %+v", table)
	}
	if len(list.Items) != 2 || list.Items[0] != (Item{Label: "temperature", Value: "°C"}) {
		t.Errorf("list: %+v", list.Items)
	}
}

func TestResolve_ProblemsStayOnTheirPiece(t *testing.T) {
	f := &fakeCaller{
		answers: map[string]stacksdk.ToolResult{tool: {Text: nodeherder}, "source__pihole": {Text: "down for maintenance", IsError: true}},
	}
	p := garden()
	p.Pieces = append(p.Pieces[:1], Piece{Kind: KindNumber, Title: "Blocked", Tool: "source__pihole", Path: "a"}, Piece{Kind: KindNumber, Title: "Gone", Tool: tool, Args: p.Pieces[0].Args, Path: "data[9].x"})
	v := Resolve(context.Background(), p, f, time.Now())
	if v.Pieces[0].Problem != "" || !strings.Contains(v.Pieces[1].Problem, "down for maintenance") || !strings.Contains(v.Pieces[2].Problem, "data[9].x") {
		t.Errorf("problems: %+v", v.Pieces)
	}
	f2 := &fakeCaller{errs: map[string]error{tool: stacksdk.Errorf(stacksdk.CodeUnavailable, "the server is not connected")}}
	v = Resolve(context.Background(), garden(), f2, time.Now())
	if v.Pieces[0].Problem != "the server is not connected" {
		t.Errorf("a coded failure keeps its sentence: %q", v.Pieces[0].Problem)
	}
}

func TestResolve_TextNeverMarkup(t *testing.T) {
	f := &fakeCaller{answers: map[string]stacksdk.ToolResult{"source__pihole": {Text: `{"note":"<img src=x onerror=alert(1)>\u0007"}`}}}
	p := Panel{ID: "x", Title: "x", Every: 60, Pieces: []Piece{{Kind: KindText, Title: "Note", Tool: "source__pihole", Path: "note"}}}
	v := Resolve(context.Background(), p, f, time.Now())
	if strings.ContainsRune(v.Pieces[0].Value, 7) {
		t.Error("control characters are removed")
	}
	if !strings.Contains(v.Pieces[0].Value, "<img") {
		t.Error("the text is kept as text; the screen escapes it")
	}
}

func TestResolve_Bounds(t *testing.T) {
	var rows []string
	for range MaxItems + 7 {
		rows = append(rows, `{"n":"a"}`)
	}
	f := &fakeCaller{answers: map[string]stacksdk.ToolResult{"source__pihole": {Text: "[" + strings.Join(rows, ",") + "]"}}}
	p := Panel{ID: "x", Title: "x", Every: 60, Pieces: []Piece{{Kind: KindList, Title: "L", Tool: "source__pihole", Label: "n"}}}
	v := Resolve(context.Background(), p, f, time.Now())
	if len(v.Pieces[0].Items) != MaxItems || v.Pieces[0].More != 7 {
		t.Errorf("list bound: %d items, %d more", len(v.Pieces[0].Items), v.Pieces[0].More)
	}
}

func TestCheck_ListsOnlyPiecesThatShowNothing(t *testing.T) {
	empty := `{"status":"success","data":[{"expose":"power","values":[]}]}`
	call := &fakeCaller{answers: map[string]stacksdk.ToolResult{tool: {Text: empty}}}
	p := Panel{Title: "TV", Pieces: []Piece{
		{Kind: KindNumber, Title: "Power", Tool: tool, Path: "data[0].values[0].value"},
		{Kind: KindList, Title: "Readings", Tool: tool, Path: "data[0].values", Label: "value"},
	}}.Normalize()
	got := Check(t.Context(), p, call, time.Now())
	if len(got) != 1 || got[0].Piece != 1 || got[0].Title != "Power" || !strings.Contains(got[0].Problem, "nothing at") || !strings.Contains(got[0].Excerpt, `"values":[]`) {
		t.Fatalf("check = %+v", got)
	}
	if len(call.calls) != 1 {
		t.Errorf("one call for one tool and arguments: %v", call.calls)
	}
}

func TestResolve_TheReadingsOwnTime(t *testing.T) {
	call := &fakeCaller{answers: map[string]stacksdk.ToolResult{tool: {Text: nodeherder}}}
	p := Panel{Title: "G", Pieces: []Piece{{Kind: KindNumber, Title: "T", Tool: tool, Path: "data[0].values[0].value", Time: "data[0].values[0].formatted_time"}}}.Normalize()
	if err := p.Validate(offered); err != nil {
		t.Fatal(err)
	}
	v := Resolve(t.Context(), p, call, time.Now())
	if v.Pieces[0].At != "2026-12-02T12:50:47Z" {
		t.Errorf("at = %q", v.Pieces[0].At)
	}
	p.Pieces[0].Time = "a..b"
	if err := p.Validate(offered); !errors.Is(err, ErrInvalid) {
		t.Errorf("the time path is checked like the others: %v", err)
	}
}

func actable(name string) bool { return name == "mcp__nodeherder__restart" }

func TestValidate_Actions(t *testing.T) {
	p := garden()
	p.Actions = []Action{{Label: " Restart  it ", Tool: "mcp__nodeherder__restart", Args: json.RawMessage(`{"target":"plug"}`)}}
	p = p.Normalize()
	if p.Actions[0].Label != "Restart it" {
		t.Errorf("normalize: %+v", p.Actions)
	}
	if err := p.Validate(offered); err != nil {
		t.Fatalf("valid: %v", err)
	}
	if err := p.CheckActionTools(actable); err != nil {
		t.Fatalf("tools: %v", err)
	}
	cases := map[string]func(*Panel){
		"too many":     func(p *Panel) { p.Actions = append(p.Actions, p.Actions[0], p.Actions[0], p.Actions[0], p.Actions[0]) },
		"no label":     func(p *Panel) { p.Actions[0].Label = "" },
		"long label":   func(p *Panel) { p.Actions[0].Label = strings.Repeat("x", 31) },
		"args not obj": func(p *Panel) { p.Actions[0].Args = json.RawMessage(`"x"`) },
		"no tool":      func(p *Panel) { p.Actions[0].Tool = "" },
	}
	for what, mutate := range cases {
		q := p
		q.Actions = append([]Action{}, p.Actions...)
		mutate(&q)
		if err := q.Validate(offered); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: want a refusal, got %v", what, err)
		}
	}
	p.Actions[0].Tool = tool
	if err := p.CheckActionTools(actable); !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), "MCP") {
		t.Errorf("a button on a tool that cannot act is refused: %v", err)
	}
}

func TestResolve_TheViewCarriesTheButtons(t *testing.T) {
	p := garden()
	p.Actions = []Action{{Label: "Restart", Tool: "mcp__nodeherder__restart", Args: json.RawMessage(`{"target":"plug"}`)}}
	f := &fakeCaller{answers: map[string]stacksdk.ToolResult{tool: {Text: nodeherder}}}
	v := Resolve(context.Background(), p, f, time.Now())
	if len(v.Actions) != 1 || v.Actions[0].Tool != "mcp__nodeherder__restart" || string(v.Actions[0].Args) != `{"target":"plug"}` {
		t.Fatalf("actions: %+v", v.Actions)
	}
	if len(f.calls) != 1 {
		t.Errorf("drawing a panel never presses a button: %v", f.calls)
	}
}
