package panels

import (
	"bytes"
	"context"
	"encoding/json"
	"math"
	"reflect"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// Choices of a panel (ADR-0162): a list the owner picks from on the card, such as which device or which period. A choice names one argument and the values
// it may take, all of them fixed when the panel is saved, so the step-up save still approves every call the panel can make. The pieces are kept with
// the first option in their arguments: whatever reads a saved panel without knowing of choices reads a real panel, and no unfilled place can reach a tool.
const (
	// MaxChoices bounds the lists of one panel, MaxOptions the options of one list.
	MaxChoices = 2
	MaxOptions = 10
	// maxOptionLabel bounds the words of an option, and maxChoiceLabel of a list.
	maxOptionLabel = 40
	maxChoiceLabel = 30
	// optionChecks is how many options of a draft are tried at once.
	optionChecks = 3
)

// Choice is one list: the argument it sets (Name), the words beside the list (Label) and what may be picked. The first option is the one shown first.
type Choice struct {
	Name    string   `json:"name"`
	Label   string   `json:"label"`
	Options []Option `json:"options"`
}

// Option is one entry of a list: its words, and the value the argument then has. A value left out is the words themselves.
type Option struct {
	Label string          `json:"label"`
	Value json.RawMessage `json:"value,omitempty"`
}

// UnmarshalJSON takes an option written as a word alone, which is both its label and its value: a model drafts a plain list that way.
func (o *Option) UnmarshalJSON(raw []byte) error {
	if json.Unmarshal(raw, &o.Label) == nil {
		return nil
	}
	type plain Option
	return json.Unmarshal(raw, (*plain)(o))
}

// ChoiceView is a list as the card draws it: its words, its options' words, and which one the readings shown were read with.
type ChoiceView struct {
	Label   string   `json:"label"`
	Options []string `json:"options"`
	At      int      `json:"at"`
}

// NormalChoices trims the words of the lists and fills a value left out from its option's words.
func NormalChoices(in []Choice) []Choice {
	if len(in) == 0 {
		return nil
	}
	out := make([]Choice, len(in))
	for i, c := range in {
		out[i] = Choice{Name: strings.TrimSpace(c.Name), Label: oneSpace(c.Label), Options: make([]Option, len(c.Options))}
		for j, o := range c.Options {
			o.Label = oneSpace(o.Label)
			if v := bytes.TrimSpace(o.Value); len(v) == 0 || bytes.Equal(v, []byte("null")) {
				o.Value, _ = json.Marshal(o.Label)
			}
			out[i].Options[j] = o
		}
	}
	return out
}

func oneSpace(s string) string { return strings.Join(strings.Fields(s), " ") }

// ValidateChoices holds lists to their shape: how many, an argument's name, words, two or more options, and no option twice.
func ValidateChoices(choices []Choice) error {
	if len(choices) > MaxChoices {
		return invalid("at most %d choices", MaxChoices)
	}
	names := map[string]bool{}
	for i, c := range choices {
		switch {
		case !inputNamePattern.MatchString(c.Name):
			return invalid("choice %d needs the name of one of the tool's arguments", i+1)
		case names[c.Name]:
			return invalid("two choices set %q", c.Name)
		}
		names[c.Name] = true
		if n := utf8.RuneCountInString(c.Label); n == 0 || n > maxChoiceLabel {
			return invalid("choice %d needs a label of 1 to %d characters", i+1, maxChoiceLabel)
		}
		if err := c.validateOptions(); err != nil {
			return err
		}
	}
	return nil
}

func (c Choice) validateOptions() error {
	if len(c.Options) < 2 || len(c.Options) > MaxOptions {
		return invalid("the choice %q needs 2 to %d options", c.Label, MaxOptions)
	}
	for i, o := range c.Options {
		if n := utf8.RuneCountInString(o.Label); n == 0 || n > maxOptionLabel {
			return invalid("option %d of %q needs a label of 1 to %d characters", i+1, c.Label, maxOptionLabel)
		}
		if len(o.Value) > maxArgsBytes || !json.Valid(o.Value) {
			return invalid("option %q of %q needs a value the argument can take", o.Label, c.Label)
		}
		if slices.ContainsFunc(c.Options[:i], func(e Option) bool { return e.Label == o.Label || sameJSON(e.Value, o.Value) }) {
			return invalid("the choice %q offers %q twice", c.Label, o.Label)
		}
	}
	return nil
}

// sameJSON says two values are the same whatever their spacing or key order (the settings file writes them its own way).
func sameJSON(a, b json.RawMessage) bool {
	var x, y any
	return json.Unmarshal(a, &x) == nil && json.Unmarshal(b, &y) == nil && reflect.DeepEqual(x, y)
}

// Sets says the choice sets an argument of a call: the call holds the choice's argument with its first option. A call that holds another value there
// is fixed, so a panel can compare what is picked with one thing that never changes.
func (c Choice) Sets(args json.RawMessage) bool {
	var call map[string]json.RawMessage
	if len(c.Options) == 0 || len(args) == 0 || json.Unmarshal(args, &call) != nil {
		return false
	}
	v, ok := call[c.Name]
	return ok && sameJSON(v, c.Options[0].Value)
}

// PickArgs is a call's arguments with the option picked of each list (at, by position; missing or out of range is the first). With the first options it
// is the saved arguments, byte for byte.
func PickArgs(choices []Choice, args json.RawMessage, at []int) json.RawMessage {
	out := args
	for i, c := range choices {
		n := optionAt(c, at, i)
		if n == 0 || !c.Sets(args) {
			continue
		}
		var call map[string]json.RawMessage
		_ = json.Unmarshal(out, &call)
		call[c.Name] = c.Options[n].Value
		if picked, err := json.Marshal(call); err == nil {
			out = picked
		}
	}
	return out
}

func optionAt(c Choice, at []int, i int) int {
	if i >= len(at) || at[i] < 0 || at[i] >= len(c.Options) {
		return 0
	}
	return at[i]
}

// Pick is the panel with an option of each list picked, and which ones they are: what is out of range is the first option. The panel itself is unchanged.
func (p Panel) Pick(at []int) Panel {
	p.picked = make([]int, len(p.Choices))
	for i, c := range p.Choices {
		p.picked[i] = optionAt(c, at, i)
	}
	p.Pieces = slices.Clone(p.Pieces)
	for i := range p.Pieces {
		p.Pieces[i].Args = PickArgs(p.Choices, p.Pieces[i].Args, p.picked)
	}
	return p
}

// Picked is which option of each list the panel stands on; all first for one Pick did not make, and nil when every one is the first.
func (p Panel) Picked() []int {
	if !slices.ContainsFunc(p.picked, func(n int) bool { return n != 0 }) {
		return nil
	}
	return p.picked
}

func (p Panel) choiceViews() []ChoiceView {
	var out []ChoiceView
	for i, c := range p.Choices {
		v := ChoiceView{Label: c.Label, At: optionAt(c, p.picked, i)}
		for _, o := range c.Options {
			v.Options = append(v.Options, o.Label)
		}
		out = append(out, v)
	}
	return out
}

// validateChoices holds the panel's lists to their shape, and each to setting something: a list that changes no piece would look as if it did.
func (p Panel) validateChoices() error {
	if err := ValidateChoices(p.Choices); err != nil {
		return err
	}
	for _, c := range p.Choices {
		if !slices.ContainsFunc(p.Pieces, func(pc Piece) bool { return c.Sets(pc.Args) }) {
			return invalid("the choice %q changes no piece: put its argument %q in the args of each piece it changes, with the value of its first option", c.Label, c.Name)
		}
	}
	for i, pc := range p.Pieces {
		if err := validArgs(largestPick(p.Choices, pc.Args)); err != nil {
			return invalid("the arguments of piece %d are larger than %d bytes with one of its options", i+1, maxArgsBytes)
		}
	}
	return nil
}

// largestPick is the arguments with the longest option of each list.
func largestPick(choices []Choice, args json.RawMessage) json.RawMessage {
	at := make([]int, len(choices))
	for i, c := range choices {
		for n, o := range c.Options {
			if len(o.Value) > len(c.Options[at[i]].Value) {
				at[i] = n
			}
		}
	}
	return PickArgs(choices, args, at)
}

// CheckChoices refuses an option the tool's input schema does not take. schemaOf is the schema of an offered tool; one that says nothing of its
// arguments lets the check of the draft's own run decide.
func (p Panel) CheckChoices(schemaOf func(tool string) json.RawMessage) error {
	for _, pc := range p.Pieces {
		for _, c := range p.Choices {
			if !c.Sets(pc.Args) {
				continue
			}
			if err := c.CheckSchema(pc.Tool, schemaOf(pc.Tool)); err != nil {
				return err
			}
		}
	}
	return nil
}

// CheckSchema refuses the choice for a tool whose input schema has no such argument, or does not take one of the options for it.
func (c Choice) CheckSchema(tool string, schema json.RawMessage) error {
	types, ok := schemaTypes(schema)
	if !ok {
		return nil
	}
	want, known := types[c.Name]
	if !known {
		return invalid("the choice %q: %q is not an argument of %s", c.Label, c.Name, cut(tool, 80))
	}
	allowed := schemaEnum(schema, c.Name)
	for _, o := range c.Options {
		if len(want) > 0 && !slices.ContainsFunc(want, func(t string) bool { return isType(o.Value, t) }) {
			return invalid("the choice %q: %q takes %s, and the value of %q is not that", c.Label, c.Name, strings.Join(want, " or "), o.Label)
		}
		if len(allowed) > 0 && !slices.ContainsFunc(allowed, func(v json.RawMessage) bool { return sameJSON(v, o.Value) }) {
			return invalid("the choice %q: the value of %q is not one %s takes for %q", c.Label, o.Label, cut(tool, 80), c.Name)
		}
	}
	return nil
}

// schemaEnum is the values an argument is limited to, or none.
func schemaEnum(schema json.RawMessage, name string) []json.RawMessage {
	var s struct {
		Properties map[string]struct {
			Enum []json.RawMessage `json:"enum"`
		} `json:"properties"`
	}
	if json.Unmarshal(schema, &s) != nil {
		return nil
	}
	return s.Properties[name].Enum
}

// isType says a value is of a JSON schema type; a type it does not know takes anything.
func isType(raw json.RawMessage, t string) bool {
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return false
	}
	is := false
	switch t {
	case "string":
		_, is = v.(string)
	case "number":
		_, is = v.(float64)
	case "integer":
		n, ok := v.(float64)
		is = ok && n == math.Trunc(n)
	case "boolean":
		_, is = v.(bool)
	case "array":
		_, is = v.([]any)
	case "object":
		_, is = v.(map[string]any)
	case "null":
		is = v == nil
	default:
		is = true
	}
	return is
}

// OptionFailure is an option of a draft whose pieces showed nothing.
type OptionFailure struct {
	Choice, Option string
	Failures       []Failure
}

// CheckOptions tries every option after the first of each list once, on the pieces it changes and with the other list on its first option, and lists
// the ones that showed nothing. Check tries the first options. Without it an option for a device that does not exist would be found by the owner.
func CheckOptions(ctx context.Context, p Panel, call Caller, now time.Time) []OptionFailure {
	type try struct {
		choice, option string
		panel          Panel
	}
	var tries []try
	for i, c := range p.Choices {
		only := p
		only.Pieces = slices.DeleteFunc(slices.Clone(p.Pieces), func(pc Piece) bool { return !c.Sets(pc.Args) })
		for n := 1; n < len(c.Options); n++ {
			at := make([]int, len(p.Choices))
			at[i] = n
			tries = append(tries, try{c.Label, c.Options[n].Label, only.Pick(at)})
		}
	}
	found := make([][]Failure, len(tries))
	var wg sync.WaitGroup
	gate := make(chan struct{}, optionChecks)
	for i := range tries {
		wg.Add(1)
		gate <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-gate }()
			found[i] = Check(ctx, tries[i].panel, call, now)
		}()
	}
	wg.Wait()
	var out []OptionFailure
	for i, f := range found {
		if len(f) > 0 {
			out = append(out, OptionFailure{Choice: tries[i].choice, Option: tries[i].option, Failures: f})
		}
	}
	return out
}
