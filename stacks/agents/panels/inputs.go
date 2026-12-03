package panels

import (
	"encoding/json"
	"math"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Values a button asks for when it is pressed (I1, the Feature Builder discoverability plan). The assistant may draft which values a button
// asks for, never the values: the owner types them at the press, sees the final call in the confirmation, and gives the passphrase. Each input
// must be a property of the tool's own input schema, checked when the panel is saved and again at every press.
const (
	// MaxInputs bounds the values one button asks for; MaxInputText one typed text.
	MaxInputs     = 2
	MaxInputText  = 200
	maxInputLabel = 30

	InputText   = "text"
	InputNumber = "number"
)

var inputNamePattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,39}$`)

// Input is one value a button asks for: the argument it fills (Name), the words beside the field (Label), and whether it is text or a number.
type Input struct {
	Name  string `json:"name"`
	Label string `json:"label"`
	Kind  string `json:"kind"`
}

func normalInputs(in []Input) []Input {
	if len(in) == 0 {
		return nil
	}
	out := make([]Input, len(in))
	for i, x := range in {
		out[i] = Input{Name: strings.TrimSpace(x.Name), Label: strings.Join(strings.Fields(x.Label), " "), Kind: strings.TrimSpace(x.Kind)}
	}
	return out
}

// validateInputs holds a button's inputs to their shape: a known kind, a name a tool argument can have, a label, no name twice, and none that
// is also a fixed argument (the owner would not know which one is sent).
func (a Action) validateInputs() error {
	if len(a.Inputs) > MaxInputs {
		return invalid("a button asks for at most %d values", MaxInputs)
	}
	fixed := map[string]any{}
	_ = json.Unmarshal(a.Args, &fixed)
	seen := map[string]bool{}
	for i, in := range a.Inputs {
		switch {
		case !inputNamePattern.MatchString(in.Name):
			return invalid("value %d needs the name of one of the tool's arguments", i+1)
		case seen[in.Name]:
			return invalid("the value %q is asked for twice", in.Name)
		case has(fixed, in.Name):
			return invalid("the value %q is also a fixed argument", in.Name)
		case in.Kind != InputText && in.Kind != InputNumber:
			return invalid("value %d must be text or a number", i+1)
		}
		if n := utf8.RuneCountInString(in.Label); n == 0 || n > maxInputLabel {
			return invalid("value %d needs a label of 1 to %d characters", i+1, maxInputLabel)
		}
		seen[in.Name] = true
	}
	return nil
}

func has(m map[string]any, k string) bool {
	_, ok := m[k]
	return ok
}

// schemaTypes is what each argument of a tool's input schema may be, as listed by the schema: the empty list when it names no type.
func schemaTypes(schema json.RawMessage) (map[string][]string, bool) {
	var s struct {
		Properties map[string]struct {
			Type json.RawMessage `json:"type"`
		} `json:"properties"`
	}
	if len(schema) == 0 || json.Unmarshal(schema, &s) != nil || s.Properties == nil {
		return nil, false
	}
	out := make(map[string][]string, len(s.Properties))
	for name, p := range s.Properties {
		var one string
		var many []string
		switch {
		case json.Unmarshal(p.Type, &one) == nil:
			out[name] = []string{one}
		case json.Unmarshal(p.Type, &many) == nil:
			out[name] = many
		default:
			out[name] = nil
		}
	}
	return out, true
}

// fits says a kind of input can fill an argument of these types: text a string, a number a number or an integer. No type takes either.
func fits(kind string, types []string) bool {
	if len(types) == 0 {
		return true
	}
	want := []string{"string"}
	if kind == InputNumber {
		want = []string{"number", "integer"}
	}
	return slices.ContainsFunc(types, func(t string) bool { return slices.Contains(want, t) })
}

// CheckInputs refuses an input that is not an argument of the tool's input schema, or not of a kind it takes. A tool with no schema takes no
// typed value.
func (a Action) CheckInputs(schema json.RawMessage) error {
	if len(a.Inputs) == 0 {
		return nil
	}
	types, ok := schemaTypes(schema)
	if !ok {
		return invalid("button %q: the tool describes no arguments, so it cannot ask for a value", a.Label)
	}
	for _, in := range a.Inputs {
		t, known := types[in.Name]
		switch {
		case !known:
			return invalid("button %q: %q is not an argument of %s", a.Label, in.Name, cut(a.Tool, 80))
		case !fits(in.Kind, t):
			return invalid("button %q: %q takes %s, not %s", a.Label, in.Name, strings.Join(t, " or "), in.Kind)
		}
	}
	return nil
}

// CallArgs is the call a press makes: the fixed arguments with the typed values added. Every input needs a value of its kind, no other value is
// taken, a text is one line of at most MaxInputText characters, and a number is whole when the schema asks for an integer.
func (a Action) CallArgs(values map[string]any, schema json.RawMessage) (json.RawMessage, error) {
	if len(a.Inputs) == 0 {
		if len(values) > 0 {
			return nil, invalid("the button takes no value")
		}
		return a.Args, nil
	}
	if err := a.CheckInputs(schema); err != nil {
		return nil, err
	}
	for name := range values {
		if !slices.ContainsFunc(a.Inputs, func(in Input) bool { return in.Name == name }) {
			return nil, invalid("the button does not ask for %q", cut(name, 40))
		}
	}
	types, _ := schemaTypes(schema)
	call := map[string]any{}
	_ = json.Unmarshal(a.Args, &call)
	for _, in := range a.Inputs {
		v, err := inputValue(in, values[in.Name], types[in.Name])
		if err != nil {
			return nil, err
		}
		call[in.Name] = v
	}
	return json.Marshal(call)
}

func inputValue(in Input, v any, types []string) (any, error) {
	if in.Kind == InputNumber {
		return numberValue(in, v, types)
	}
	return textValue(in, v)
}

// numberValue is a typed number: finite, and whole when the schema takes only an integer.
func numberValue(in Input, v any, types []string) (any, error) {
	n, ok := v.(float64)
	switch {
	case !ok || math.IsNaN(n) || math.IsInf(n, 0):
		return nil, invalid("%s needs a number", in.Label)
	case n != math.Trunc(n) && slices.Contains(types, "integer") && !slices.Contains(types, "number"):
		return nil, invalid("%s needs a whole number", in.Label)
	}
	return n, nil
}

// textValue is a typed text: one line, not empty, at most MaxInputText characters.
func textValue(in Input, v any) (any, error) {
	s, ok := v.(string)
	s = strings.TrimSpace(s)
	switch {
	case !ok || s == "":
		return nil, invalid("%s needs a value", in.Label)
	case utf8.RuneCountInString(s) > MaxInputText:
		return nil, invalid("%s is longer than %d characters", in.Label, MaxInputText)
	case strings.ContainsFunc(s, unicode.IsControl) || !utf8.ValidString(s):
		return nil, invalid("%s must be one line of text", in.Label)
	}
	return s, nil
}
