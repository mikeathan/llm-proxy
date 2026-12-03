package panels

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

// A button may ask for up to two values when it is pressed (I1): each named, labelled and of a known kind, never also a fixed argument.
func TestValidate_ActionInputs(t *testing.T) {
	p := garden()
	p.Actions = []Action{{Label: "Say", Tool: "mcp__nodeherder__restart", Args: json.RawMessage(`{"target":"plug"}`),
		Inputs: []Input{{Name: "text", Label: " What  to say ", Kind: InputText}}}}
	p = p.Normalize()
	if p.Actions[0].Inputs[0].Label != "What to say" {
		t.Errorf("normalize: %+v", p.Actions[0].Inputs)
	}
	if err := p.Validate(offered); err != nil {
		t.Fatalf("valid: %v", err)
	}
	cases := map[string][]Input{
		"three":         {{Name: "a", Label: "A", Kind: InputText}, {Name: "b", Label: "B", Kind: InputText}, {Name: "c", Label: "C", Kind: InputText}},
		"bad name":      {{Name: "a b", Label: "A", Kind: InputText}},
		"no label":      {{Name: "a", Kind: InputText}},
		"long label":    {{Name: "a", Label: strings.Repeat("x", 31), Kind: InputText}},
		"unknown kind":  {{Name: "a", Label: "A", Kind: "date"}},
		"twice":         {{Name: "a", Label: "A", Kind: InputText}, {Name: "a", Label: "B", Kind: InputText}},
		"a fixed value": {{Name: "target", Label: "Target", Kind: InputText}},
	}
	for what, inputs := range cases {
		q := p
		q.Actions = []Action{p.Actions[0]}
		q.Actions[0].Inputs = inputs
		if err := q.Validate(offered); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: want a refusal, got %v", what, err)
		}
	}
}

// Each input must be a property of the tool's own input schema, of a matching type (I2).
func TestAction_CheckInputs(t *testing.T) {
	schema := json.RawMessage(`{"type":"object","properties":{"text":{"type":"string"},"count":{"type":"integer"},"level":{"type":["number","null"]},"on":{"type":"boolean"},"any":{}}}`)
	a := Action{Label: "Go", Tool: "x", Inputs: []Input{{Name: "text", Label: "T", Kind: InputText}, {Name: "count", Label: "N", Kind: InputNumber}}}
	if err := a.CheckInputs(schema); err != nil {
		t.Fatalf("valid: %v", err)
	}
	for what, in := range map[string]Input{
		"not a property":  {Name: "nope", Label: "N", Kind: InputText},
		"text for number": {Name: "count", Label: "N", Kind: InputText},
		"number for text": {Name: "text", Label: "T", Kind: InputNumber},
		"a boolean":       {Name: "on", Label: "O", Kind: InputText},
	} {
		b := Action{Label: "Go", Tool: "x", Inputs: []Input{in}}
		if err := b.CheckInputs(schema); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: want a refusal, got %v", what, err)
		}
	}
	for _, in := range []Input{{Name: "level", Label: "L", Kind: InputNumber}, {Name: "any", Label: "A", Kind: InputText}} {
		if err := (Action{Inputs: []Input{in}}).CheckInputs(schema); err != nil {
			t.Errorf("%s: a type list or no type is accepted: %v", in.Name, err)
		}
	}
	if err := (Action{Inputs: []Input{{Name: "text", Label: "T", Kind: InputText}}}).CheckInputs(nil); !errors.Is(err, ErrInvalid) {
		t.Errorf("a tool with no schema takes no typed value: %v", err)
	}
}

// At a press every input needs a value of its kind, nothing else is taken, and the values join the fixed arguments.
func TestAction_CallArgs(t *testing.T) {
	schema := json.RawMessage(`{"properties":{"text":{"type":"string"},"count":{"type":"integer"},"target":{"type":"string"}}}`)
	a := Action{Label: "Go", Tool: "x", Args: json.RawMessage(`{"target":"plug"}`),
		Inputs: []Input{{Name: "text", Label: "T", Kind: InputText}, {Name: "count", Label: "N", Kind: InputNumber}}}
	got, err := a.CallArgs(map[string]any{"text": "  hello ", "count": float64(3)}, schema)
	if err != nil || string(got) != `{"count":3,"target":"plug","text":"hello"}` {
		t.Fatalf("call args: %s %v", got, err)
	}
	if got, err := (Action{Args: json.RawMessage(`{"a":1}`)}).CallArgs(nil, nil); err != nil || string(got) != `{"a":1}` {
		t.Errorf("a button with no inputs keeps its fixed call: %s %v", got, err)
	}
	for what, values := range map[string]map[string]any{
		"missing":       {"text": "hi"},
		"empty":         {"text": "  ", "count": float64(1)},
		"extra":         {"text": "hi", "count": float64(1), "target": "other"},
		"long":          {"text": strings.Repeat("x", MaxInputText+1), "count": float64(1)},
		"two lines":     {"text": "a\nb", "count": float64(1)},
		"text a number": {"text": float64(1), "count": float64(1)},
		"not whole":     {"text": "hi", "count": 1.5},
		"number a text": {"text": "hi", "count": "3"},
	} {
		if _, err := a.CallArgs(values, schema); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: want a refusal, got %v", what, err)
		}
	}
}
