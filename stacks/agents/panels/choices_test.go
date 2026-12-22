package panels

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"llm-proxy-stacks/sdk"
)

func devicePanel() Panel {
	return Panel{ID: "air", Title: "Air", Every: 60, Pieces: []Piece{
		{Kind: KindNumber, Title: "Humidity", Tool: "q", Args: json.RawMessage(`{"metric":"h", "device":"bath"}`), Path: "v"},
		{Kind: KindNumber, Title: "Outside", Tool: "q", Args: json.RawMessage(`{"device":"garden"}`), Path: "v"},
	}, Choices: []Choice{{Name: "device", Label: "Device", Options: []Option{{Label: "bath"}, {Label: "Kitchen", Value: json.RawMessage(`"kitchen"`)}}}}}
}

// echo answers with the device it was asked about, and nothing for one it does not know.
type echo struct {
	mu   sync.Mutex
	seen []string
}

func (e *echo) Call(_ context.Context, _ string, args json.RawMessage) (stacksdk.ToolResult, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.seen = append(e.seen, string(args))
	if strings.Contains(string(args), "nowhere") {
		return stacksdk.ToolResult{Text: `{"unknown":true}`}, nil
	}
	return stacksdk.ToolResult{Text: `{"v":1}`}, nil
}

func TestPick_ChangesOnlyThePiecesOnTheFirstOption(t *testing.T) {
	p := devicePanel().Normalize()
	if err := p.Validate(func(string) bool { return true }); err != nil {
		t.Fatal(err)
	}
	got := p.Pick([]int{1})
	if !sameJSON(got.Pieces[0].Args, json.RawMessage(`{"metric":"h","device":"kitchen"}`)) {
		t.Errorf("piece 1 args = %s", got.Pieces[0].Args)
	}
	if string(got.Pieces[1].Args) != `{"device":"garden"}` {
		t.Errorf("the fixed piece changed: %s", got.Pieces[1].Args)
	}
	if string(p.Pieces[0].Args) != `{"metric":"h", "device":"bath"}` {
		t.Errorf("the saved panel changed: %s", p.Pieces[0].Args)
	}
	for _, at := range [][]int{nil, {0}, {7}, {-1}} {
		if first := p.Pick(at); string(first.Pieces[0].Args) != string(p.Pieces[0].Args) || first.Picked() != nil {
			t.Errorf("Pick(%v) = %s, picked %v", at, first.Pieces[0].Args, first.Picked())
		}
	}
}

func TestOption_AWordAloneIsItsLabelAndItsValue(t *testing.T) {
	var c Choice
	if err := json.Unmarshal([]byte(`{"name":"device","label":"Device","options":["bath",{"label":"Kitchen","value":["k"]}]}`), &c); err != nil {
		t.Fatal(err)
	}
	got := NormalChoices([]Choice{c})[0].Options
	if got[0].Label != "bath" || string(got[0].Value) != `"bath"` || got[1].Label != "Kitchen" || string(got[1].Value) != `["k"]` {
		t.Errorf("%+v", got)
	}
}

func TestResolve_SaysWhichOptionWasRead(t *testing.T) {
	view := Resolve(context.Background(), devicePanel().Normalize().Pick([]int{1}), &echo{}, time.Now())
	if len(view.Choices) != 1 || view.Choices[0].At != 1 || strings.Join(view.Choices[0].Options, ",") != "bath,Kitchen" {
		t.Errorf("choices = %+v", view.Choices)
	}
}

func TestValidate_Choices(t *testing.T) {
	many := make([]Option, MaxOptions+1)
	for i := range many {
		many[i] = Option{Label: fmt.Sprintf("o%d", i)}
	}
	for name, tc := range map[string]struct {
		change func(*Panel)
		want   string
	}{
		"one option":      {func(p *Panel) { p.Choices[0].Options = p.Choices[0].Options[:1] }, "2 to 10 options"},
		"too many":        {func(p *Panel) { p.Choices[0].Options = many }, "2 to 10 options"},
		"same words":      {func(p *Panel) { p.Choices[0].Options[1] = Option{Label: "bath", Value: json.RawMessage(`"x"`)} }, "twice"},
		"same value":      {func(p *Panel) { p.Choices[0].Options[1].Value = json.RawMessage(` "bath"`) }, "twice"},
		"no words":        {func(p *Panel) { p.Choices[0].Label = " " }, "label"},
		"bad name":        {func(p *Panel) { p.Choices[0].Name = "a.b" }, "name of one"},
		"changes nothing": {func(p *Panel) { p.Choices[0].Name = "period" }, "changes no piece"},
		"named twice":     {func(p *Panel) { p.Choices = append(p.Choices, p.Choices[0]) }, "two choices"},
		"three":           {func(p *Panel) { p.Choices = append(p.Choices, p.Choices[0], p.Choices[0]) }, "at most 2"},
		"too large": {func(p *Panel) {
			p.Choices[0].Options[1].Value = json.RawMessage(`"` + strings.Repeat("x", maxArgsBytes-10) + `"`)
		}, "larger than"},
		"a widget": {func(p *Panel) { p.Widget = strings.Repeat("a", 32) }, "widget"},
	} {
		t.Run(name, func(t *testing.T) {
			p := devicePanel()
			tc.change(&p)
			err := p.Normalize().Validate(func(string) bool { return true })
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("err = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestCheckChoices_HoldsEachOptionToTheSchema(t *testing.T) {
	for schema, want := range map[string]string{
		`{"properties":{"device":{"type":"string"},"metric":{}}}`:            "",
		`{"properties":{"device":{"type":["array","string"]}}}`:              "",
		`{"properties":{"device":{"anyOf":[]}}}`:                             "",
		``:                                                                   "",
		`{"properties":{"device":{"type":"integer"}}}`:                       "takes integer",
		`{"properties":{"metric":{"type":"string"}}}`:                        "is not an argument",
		`{"properties":{"device":{"type":"string","enum":["bath","hall"]}}}`: "is not one q takes",
	} {
		err := devicePanel().Normalize().CheckChoices(func(string) json.RawMessage { return json.RawMessage(schema) })
		if (want == "") != (err == nil) || (err != nil && !strings.Contains(err.Error(), want)) {
			t.Errorf("%s: err = %v, want %q", schema, err, want)
		}
	}
}

func TestCheckOptions_NamesTheOptionThatShowsNothing(t *testing.T) {
	p := devicePanel()
	p.Choices[0].Options = append(p.Choices[0].Options, Option{Label: "Nowhere", Value: json.RawMessage(`"nowhere"`)})
	e := &echo{}
	got := CheckOptions(context.Background(), p.Normalize(), e, time.Now())
	if len(got) != 1 || got[0].Option != "Nowhere" || got[0].Choice != "Device" || len(got[0].Failures) != 1 {
		t.Fatalf("got %+v", got)
	}
	// The first option is Check's, and the piece the list does not change is not read again.
	if len(e.seen) != 2 {
		t.Errorf("calls = %v", e.seen)
	}
}
