package panels

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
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

func TestResolve_OneValuePiecesRefuseAList(t *testing.T) {
	f := &fakeCaller{answers: map[string]stacksdk.ToolResult{"source__jellyfin": {Text: `{"values":[{"value":["A","B"]},{"value":99}],"rows":[]}`}}}
	for _, tc := range []struct {
		kind Kind
		path string
		want string
	}{
		{KindStatus, "values[0].value", "is a list"},
		{KindText, "values[0].value", "is a list"},
		{KindNumber, "values[1]", "is an object"},
	} {
		p := Panel{ID: "x", Title: "x", Every: 60, Pieces: []Piece{{Kind: tc.kind, Title: "T", Tool: "source__jellyfin", Path: tc.path}}}
		got := Resolve(context.Background(), p, f, time.Now()).Pieces[0]
		if !strings.Contains(got.Problem, tc.want) || got.Value != "" || got.Number != nil {
			t.Errorf("%s at %s: problem %q, value %q", tc.kind, tc.path, got.Problem, got.Value)
		}
	}
	// A number over a list is its count (v0.166.0): "Films in library" pointed at the titles.
	for path, want := range map[string]float64{"values[0].value": 2, "rows": 0} {
		p := Panel{ID: "x", Title: "x", Every: 60, Pieces: []Piece{{Kind: KindNumber, Title: "T", Tool: "source__jellyfin", Path: path}}}
		if got := Resolve(context.Background(), p, f, time.Now()).Pieces[0]; got.Problem != "" || got.Number == nil || *got.Number != want {
			t.Errorf("a number at %s is the list's length %v: %+v", path, want, got)
		}
	}
	p := Panel{ID: "x", Title: "x", Every: 60, Pieces: []Piece{{Kind: KindNumber, Title: "T", Tool: "source__jellyfin", Path: "values[1].value"}}}
	if got := Resolve(context.Background(), p, f, time.Now()).Pieces[0]; got.Problem != "" || got.Number == nil || *got.Number != 99 {
		t.Errorf("one number still shows: %+v", got)
	}
}

func TestResolve_ATimeOrASizeReadsAsAPersonWouldSayIt(t *testing.T) {
	// A source reads a runtime in seconds and says so beside the values and the rows (ADR-0109); the card writes each cell as a duration.
	body := `{"rows":[{"Title":"A","Min":5393.408,"Size":4700000000,"Year":2009},{"Title":"B","Min":7200,"Size":512,"Year":2017}],"units":{"Min":"s","Size":"B"},"values":[{"label":"Total","value":5393.408,"unit":"s"},{"label":"Films","value":99}]}`
	f := &fakeCaller{answers: map[string]stacksdk.ToolResult{"source__jf": {Text: body}}}
	p := Panel{ID: "x", Title: "x", Every: 60, Pieces: []Piece{
		{Kind: KindTable, Title: "T", Tool: "source__jf", Path: "rows", Columns: []Column{{Label: "Title", Path: "Title"}, {Label: "Min", Path: "Min", Unit: "min"}, {Label: "Size", Path: "Size"}, {Label: "Year", Path: "Year"}}},
		{Kind: KindNumber, Title: "N", Tool: "source__jf", Path: "values[0].value"},
		{Kind: KindNumber, Title: "C", Tool: "source__jf", Path: "values[1].value", Unit: "films"},
	}}
	got := Resolve(context.Background(), p, f, time.Now()).Pieces
	if strings.Join(got[0].Columns, ",") != "Title,Min,Size,Year" {
		t.Errorf("a time or a size is written in each cell, so its heading has no unit: %v", got[0].Columns)
	}
	if fmt.Sprint(got[0].Rows) != "[[A 1h 29m 4.7 GB 2009] [B 2h 512 B 2017]]" {
		t.Errorf("the source's own unit wins over the draft's min: %v", got[0].Rows)
	}
	if got[1].Value != "1h 29m" || got[1].Number != nil || got[1].Unit != "" {
		t.Errorf("a number beside its unit: %+v", got[1])
	}
	if got[2].Number == nil || *got[2].Number != 99 || got[2].Unit != "films" {
		t.Errorf("another unit stays a label: %+v", got[2])
	}
}

func TestResolve_ATableCarriesNumbersToSortBy(t *testing.T) {
	var rows []string
	for i := range MaxItems + 20 {
		rows = append(rows, fmt.Sprintf(`{"Title":"F%d","Min":%d}`, i, 60*(i+1)))
	}
	f := &fakeCaller{answers: map[string]stacksdk.ToolResult{"source__jf": {Text: `{"rows":[` + strings.Join(rows, ",") + `,{"Title":"Gap"}],"units":{"Min":"s"}}`}}}
	p := Panel{ID: "x", Title: "x", Every: 60, Pieces: []Piece{{Kind: KindTable, Title: "T", Tool: "source__jf", Path: "rows", Columns: []Column{{Label: "Title", Path: "Title"}, {Label: "Min", Path: "Min"}}}}}
	got := Resolve(context.Background(), p, f, time.Now()).Pieces[0]
	if len(got.Rows) != MaxItems+21 || got.More != 0 {
		t.Errorf("a table holds the whole list so a sort is true, not a page: %d rows, more %d", len(got.Rows), got.More)
	}
	if len(got.Keys) != len(got.Rows) || got.Keys[0][0] != nil || got.Keys[0][1] == nil || *got.Keys[0][1] != 60 || got.Keys[len(got.Keys)-1][1] != nil {
		t.Errorf("each cell's number is kept for sorting (null for text and a gap): first %v last %v", got.Keys[0], got.Keys[len(got.Keys)-1])
	}
	if got.Rows[0][1] != "1m" {
		t.Errorf("the cell is still text a person reads: %q", got.Rows[0][1])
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

func TestCheck_AWrongPathGetsPathsFromTheAnswersOwnKeys(t *testing.T) {
	call := &fakeCaller{answers: map[string]stacksdk.ToolResult{tool: {Text: nodeherder}}}
	// The wrong path a model wrote for a Nodeherder reading on 2026-12-04: it dropped "data[0]".
	p := Panel{Title: "Garden", Pieces: []Piece{{Kind: KindNumber, Title: "Humidity", Tool: tool, Path: "values[0].value"}}}.Normalize()
	got := Check(t.Context(), p, call, time.Now())
	if len(got) != 1 || len(got[0].Paths) == 0 || got[0].Paths[0] != "data[0].values[0].value" {
		t.Fatalf("check = %+v", got)
	}
	if len(got[0].Paths) > maxSuggestedPaths {
		t.Errorf("paths are bounded: %v", got[0].Paths)
	}
	fixed := Panel{Title: "Garden", Pieces: []Piece{{Kind: KindNumber, Title: "Humidity", Tool: tool, Path: got[0].Paths[0]}}}.Normalize()
	if again := Check(t.Context(), fixed, call, time.Now()); len(again) != 0 {
		t.Errorf("the suggested path should show a value: %+v", again)
	}
}

func TestCheck_AToolErrorOffersNoPaths(t *testing.T) {
	call := &fakeCaller{answers: map[string]stacksdk.ToolResult{tool: {Text: "boom", IsError: true}}}
	p := Panel{Title: "G", Pieces: []Piece{{Kind: KindNumber, Title: "T", Tool: tool, Path: "a.b"}}}.Normalize()
	got := Check(t.Context(), p, call, time.Now())
	if len(got) != 1 || len(got[0].Paths) != 0 {
		t.Fatalf("check = %+v", got)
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

// A refresh that finds nothing keeps the piece's last good reading and says why it did not refresh (a sensor that has not reported in the
// window asked for answers with an empty list now and a value later).
func TestKeepReadings_AFailedRefreshKeepsTheLastGoodValue(t *testing.T) {
	good := Resolve(context.Background(), garden(), &fakeCaller{answers: map[string]stacksdk.ToolResult{tool: {Text: nodeherder}}}, time.Now())
	empty := `{"status":"success","data":[]}`
	failed := Resolve(context.Background(), garden(), &fakeCaller{answers: map[string]stacksdk.ToolResult{tool: {Text: empty}}}, time.Now())
	if failed.Pieces[0].Problem == "" {
		t.Fatal("setup: the empty answer should leave a problem")
	}
	kept := failed.KeepReadings(good)
	first := kept.Pieces[0]
	if first.Problem != "" || first.Number == nil || *first.Number != 9.1 || !strings.Contains(first.Kept, "nothing at") {
		t.Errorf("the last good value is kept with the reason: %+v", first)
	}
	if kept.Pieces[2].Problem != "" || kept.Pieces[2].Kept != "" {
		t.Errorf("a piece that read fine is untouched: %+v", kept.Pieces[2])
	}
	if again := failed.KeepReadings(kept); again.Pieces[0].Number == nil || again.Pieces[0].Kept == "" {
		t.Errorf("a kept value is kept again on the next failed refresh: %+v", again.Pieces[0])
	}
	down := Resolve(context.Background(), garden(), &fakeCaller{errs: map[string]error{tool: stacksdk.Errorf(stacksdk.CodeUnavailable, "the server is not connected")}}, time.Now())
	if got := down.KeepReadings(good); got.Pieces[0].Problem != "the server is not connected" || got.Pieces[0].Kept != "" {
		t.Errorf("a failed call is shown, never hidden behind an old reading: %+v", got.Pieces[0])
	}
	if never := failed.KeepReadings(View{}); never.Pieces[0].Problem == "" {
		t.Errorf("with no earlier reading the problem stays: %+v", never.Pieces[0])
	}
	changed := good
	changed.Pieces = append([]PieceView{{Kind: KindNumber, Title: "Other", Number: good.Pieces[0].Number}}, good.Pieces[1:]...)
	if other := failed.KeepReadings(changed); other.Pieces[0].Problem == "" {
		t.Errorf("a piece of another title is not borrowed from: %+v", other.Pieces[0])
	}
}

// A service that did not answer (unreachable, timed out, or 5xx) will probably answer at the next refresh: the card keeps its last good reading
// and says how old it is, instead of turning red for a restart. A refusal (a wrong key, a path that moved) still shows, because only the owner can fix it.
func TestKeepReadings_ATransientFailureKeepsTheLastGoodValueAndItsAge(t *testing.T) {
	then := time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)
	good := Resolve(context.Background(), garden(), &fakeCaller{answers: map[string]stacksdk.ToolResult{tool: {Text: nodeherder}}}, then)
	later := then.Add(12 * time.Minute)
	blip := Resolve(context.Background(), garden(), &fakeCaller{errs: map[string]error{tool: TransientError{Message: "the source could not be reached"}}}, later)
	if blip.Pieces[0].Problem == "" {
		t.Fatal("setup: a failed read leaves a problem")
	}
	kept := blip.KeepReadings(good)
	first := kept.Pieces[0]
	if first.Problem != "" || first.Number == nil || *first.Number != 9.1 || first.Kept != "the source could not be reached" || !first.KeptAt.Equal(then) {
		t.Fatalf("the last good value, its reason and the time it was read: %+v", first)
	}
	if kept.Health() != HealthDegraded {
		t.Errorf("health = %s, want degraded", kept.Health())
	}
	again := Resolve(context.Background(), garden(), &fakeCaller{errs: map[string]error{tool: TransientError{Message: "the source did not answer in time"}}}, later.Add(time.Minute)).KeepReadings(kept)
	if again.Pieces[0].Number == nil || !again.Pieces[0].KeptAt.Equal(then) || again.Pieces[0].Kept != "the source did not answer in time" {
		t.Errorf("a second failed refresh keeps the same reading and its original time: %+v", again.Pieces[0])
	}
	refused := Resolve(context.Background(), garden(), &fakeCaller{errs: map[string]error{tool: stacksdk.Errorf(stacksdk.CodeDenied, "the source refused the sign-in")}}, later).KeepReadings(good)
	if refused.Pieces[0].Problem == "" || refused.Pieces[0].Kept != "" {
		t.Errorf("a refusal is shown, never hidden behind an old reading: %+v", refused.Pieces[0])
	}
	if never := blip.KeepReadings(View{}); never.Pieces[0].Problem == "" {
		t.Errorf("with no earlier reading the problem stays: %+v", never.Pieces[0])
	}
	recovered := Resolve(context.Background(), garden(), &fakeCaller{answers: map[string]stacksdk.ToolResult{tool: {Text: nodeherder}}}, later.Add(2*time.Minute))
	if got := recovered.KeepReadings(kept); got.Pieces[0].Kept != "" || !got.Pieces[0].KeptAt.IsZero() {
		t.Errorf("a good refresh clears the note: %+v", got.Pieces[0])
	}
}

func TestView_Health(t *testing.T) {
	ok := PieceView{Title: "a"}
	cases := []struct {
		name string
		v    View
		want string
	}{
		{"nothing wrong", View{Pieces: []PieceView{ok}}, HealthOK},
		{"a kept reading is degraded", View{Pieces: []PieceView{ok, {Title: "b", Kept: "why"}}}, HealthDegraded},
		{"a problem is failing, whatever else", View{Pieces: []PieceView{{Title: "b", Kept: "why"}, {Title: "c", Problem: "p"}}}, HealthFailing},
	}
	for _, c := range cases {
		if got := c.v.Health(); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

// Records named by "expose", the first one silent: the shape that made a panel draft read data[0] (nothing) for a metric that sits at data[1].
const namedRecords = `{"status":"success","data":[{"expose":"battery_low","values":[]},{"expose":"battery","values":[{"value":87,"unit":"%"}]}]}`

func TestCheck_ARecordIsOfferedByItsNameAndASilentOneIsSaidToBeEmpty(t *testing.T) {
	call := &fakeCaller{answers: map[string]stacksdk.ToolResult{tool: {Text: namedRecords}}}
	piece := func(title string) Panel {
		return Panel{Title: "Attic", Pieces: []Piece{{Kind: KindNumber, Title: title, Tool: tool, Path: "data[0].values[0].value"}}}.Normalize()
	}
	got := Check(t.Context(), piece("battery"), call, time.Now())
	if len(got) != 1 || len(got[0].Paths) == 0 || got[0].Paths[0] != "data[expose=battery].values[0].value" {
		t.Fatalf("a record is offered by its name, not its position: %+v", got)
	}
	got = Check(t.Context(), piece("battery_low"), call, time.Now())
	if len(got) != 1 || len(got[0].Paths) != 0 || !strings.Contains(got[0].Stops, "empty") {
		t.Fatalf("a silent record is said to be empty and not swapped for another: %+v", got)
	}
	got = Check(t.Context(), piece("Battery level"), call, time.Now())
	if len(got) != 1 || !strings.Contains(got[0].Names, "battery_low") {
		t.Fatalf("a title that names no record gets the names: %+v", got)
	}
}

// conv_20261223134018 drafted a "wind" column over rows whose key is wind_kmh: the draft was called good and the column was dashes.
func TestCheck_AColumnNoRowHoldsIsNamedWithTheKeysThereAre(t *testing.T) {
	f := &fakeCaller{answers: map[string]stacksdk.ToolResult{"weather": {Text: `{"hours":[{"time":"9","rain":null},{"time":"10","wind_kmh":12}],"none":[]}`}}}
	check := func(pc Piece) []Failure {
		pc.Title, pc.Tool = "Today", "weather"
		return Check(context.Background(), Panel{ID: "x", Title: "x", Every: 60, Pieces: []Piece{pc}}, f, time.Now())
	}
	table := func(path string, cols ...string) Piece {
		pc := Piece{Kind: KindTable, Path: path}
		for _, c := range cols {
			pc.Columns = append(pc.Columns, Column{Label: strings.ToUpper(c), Path: c})
		}
		return pc
	}
	got := check(table("hours", "time", "wind"))
	if len(got) != 1 || !strings.Contains(got[0].Problem, `WIND (path "wind")`) || !strings.Contains(got[0].Problem, "rain, time, wind_kmh") || got[0].Excerpt == "" {
		t.Errorf("%+v", got)
	}
	if got := check(Piece{Kind: KindList, Path: "hours", Label: "name"}); len(got) != 1 || !strings.Contains(got[0].Problem, `label (path "name")`) {
		t.Errorf("a list's label: %+v", got)
	}
	for name, pc := range map[string]Piece{
		"a column only some rows hold": table("hours", "time", "wind_kmh"), "a key with no value now": table("hours", "rain"), "no rows yet": table("none", "anything"),
	} {
		if got := check(pc); len(got) != 0 {
			t.Errorf("%s is a reading: %+v", name, got)
		}
	}
}
