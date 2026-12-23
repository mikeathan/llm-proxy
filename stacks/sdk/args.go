package stacksdk

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"reflect"
	"slices"
	"strings"
)

// Limits on what a refusal says: a model corrects a handful of fields at a time, and a key is the caller's own text.
const (
	maxArgProblems = 5
	maxArgPath     = 80
	maxArgReason   = 120
	argsWhole      = "the arguments"
)

// DecodeArgs reads a tool call's arguments into target, a pointer. Its error is written for the model that made the call: it names each field that is
// wrong, what it must be and what was given ("pieces[1].label must be text, not a list"), because an answer that only says what the arguments are cannot be
// corrected (conv_20261223134018). No arguments leave target as it was.
//
// A number, a yes or no, a list or an object that came as text holding exactly that ("30", "true", "[\"a\"]") is read as what it holds: a model in XML text
// mode sends every value as text. Nothing else is guessed, and a field that is text is never changed, so a check that reads only the path or the command of a
// call and the tool that runs it see the same words.
func DecodeArgs(raw json.RawMessage, target any) error {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		return nil
	}
	err := json.Unmarshal(raw, target)
	if err == nil {
		return nil
	}
	if !json.Valid(raw) {
		return errors.New(argsWhole + " are not valid JSON: " + CleanText(err.Error(), maxArgReason))
	}
	var found argProblems
	fixed := found.check(raw, reflect.TypeOf(target).Elem(), "")
	if len(found.list) == 0 {
		if err = json.Unmarshal(fixed, target); err == nil {
			return nil
		}
		// The reader refused what this walk accepts: its own words are better than none.
		return errors.New(argsWhole + " could not be read: " + CleanText(err.Error(), maxArgReason))
	}
	text := strings.Join(found.list, "; ")
	if found.more {
		text += "; and more"
	}
	return errors.New(text)
}

// argProblems collects what is wrong with a call's arguments, in the order they are written in the type.
type argProblems struct {
	list []string
	more bool
}

func (p *argProblems) add(path, format string, a ...any) {
	if len(p.list) == maxArgProblems {
		p.more = true
		return
	}
	if path == "" {
		path = argsWhole
	}
	p.list = append(p.list, CleanText(path, maxArgPath)+" "+fmt.Sprintf(format, a...))
}

// check compares one JSON value with the type it is read into, and returns the value to read: the same, or with what came as text unwrapped.
func (p *argProblems) check(raw json.RawMessage, t reflect.Type, path string) json.RawMessage {
	raw = bytes.TrimSpace(raw)
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if p.more || string(raw) == "null" {
		return raw
	}
	own := json.Unmarshal(raw, reflect.New(t).Interface())
	if own == nil {
		return raw
	}
	if readsItself(t) {
		p.add(path, "could not be read: %s", CleanText(own.Error(), maxArgReason))
		return raw
	}
	want := wantedKind(t)
	if inner, ok := unwrapped(raw, want); ok {
		raw = inner
	}
	switch got := givenKind(raw); {
	case want == wantObject && got == givenObject:
		return p.checkObject(raw, t, path)
	case want == wantList && got == givenList:
		return p.checkList(raw, t.Elem(), path)
	case json.Unmarshal(raw, reflect.New(t).Interface()) != nil:
		p.add(path, "must be %s, not %s", want, got)
	}
	return raw
}

// readsItself says a type has its own reader, whose words are the only account of what it wants.
func readsItself(t reflect.Type) bool {
	return reflect.PointerTo(t).Implements(reflect.TypeFor[json.Unmarshaler]()) || reflect.PointerTo(t).Implements(textUnmarshaler)
}

// unwrapped is the JSON a text holds, when it is of the kind wanted and text is not.
func unwrapped(raw json.RawMessage, want string) (json.RawMessage, bool) {
	var text string
	if want == wantText || raw[0] != '"' || json.Unmarshal(raw, &text) != nil {
		return nil, false
	}
	inner := json.RawMessage(strings.TrimSpace(text))
	if len(inner) == 0 || !json.Valid(inner) {
		return nil, false
	}
	switch got := givenKind(inner); want {
	case wantObject, wantList, wantBool:
		return inner, got == want
	default:
		return inner, got == givenNumber || got == givenFraction
	}
}

func (p *argProblems) checkList(raw json.RawMessage, t reflect.Type, path string) json.RawMessage {
	var items []json.RawMessage
	_ = json.Unmarshal(raw, &items) // it is a list: givenKind read it
	for i, item := range items {
		items[i] = p.check(item, t, fmt.Sprintf("%s[%d]", path, i))
	}
	return rejoined("[", items, "]")
}

// checkObject checks the members in the order they were written and keeps that order, repeated names too: the reader takes the last of a repeated name, and
// a rebuilt object must not make it take another one.
func (p *argProblems) checkObject(raw json.RawMessage, t reflect.Type, path string) json.RawMessage {
	var fields []jsonField
	if t.Kind() == reflect.Struct {
		fields = jsonFields(t)
	}
	var members []json.RawMessage
	dec := json.NewDecoder(bytes.NewReader(raw))
	_, _ = dec.Token() // the opening brace: givenKind read it
	for dec.More() {
		var value json.RawMessage
		token, _ := dec.Token()
		name, _ := token.(string)
		if dec.Decode(&value) != nil {
			return raw // not reached: the whole was valid JSON
		}
		if t.Kind() == reflect.Map {
			value = p.check(value, t.Elem(), joinPath(path, name))
		} else if i := slices.IndexFunc(fields, func(f jsonField) bool { return strings.EqualFold(name, f.name) }); i >= 0 {
			value = p.check(value, fields[i].typ, joinPath(path, name))
		}
		key, _ := json.Marshal(name)
		members = append(members, slices.Concat(key, []byte(":"), value))
	}
	return rejoined("{", members, "}")
}

func rejoined(open string, parts []json.RawMessage, end string) json.RawMessage {
	var b bytes.Buffer
	b.WriteString(open)
	for i, part := range parts {
		if i > 0 {
			b.WriteByte(',')
		}
		b.Write(part)
	}
	b.WriteString(end)
	return b.Bytes()
}

func joinPath(path, name string) string {
	if path == "" {
		return name
	}
	return path + "." + name
}

type jsonField struct {
	name string
	typ  reflect.Type
}

// jsonFields lists the fields the JSON reader fills, an embedded struct's among them. An outer field hides an embedded one of its name.
func jsonFields(t reflect.Type) []jsonField {
	var own, embedded []jsonField
	for i := range t.NumField() {
		f := t.Field(i)
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		inner := f.Type
		if inner.Kind() == reflect.Pointer {
			inner = inner.Elem()
		}
		switch {
		case name == "-":
		case f.Anonymous && name == "" && inner.Kind() == reflect.Struct:
			embedded = append(embedded, jsonFields(inner)...)
		case !f.IsExported():
		case name == "":
			own = append(own, jsonField{f.Name, f.Type})
		default:
			own = append(own, jsonField{name, f.Type})
		}
	}
	for _, e := range embedded {
		if !slices.ContainsFunc(own, func(o jsonField) bool { return o.name == e.name }) {
			own = append(own, e)
		}
	}
	return own
}

// What a field must be and what was given, in the words the refusal uses.
const (
	wantObject    = "an object"
	wantList      = "a list"
	wantText      = "text"
	wantBool      = "true or false"
	givenObject   = wantObject
	givenList     = wantList
	givenNumber   = "a number"
	givenFraction = "a number with a fraction"
)

func wantedKind(t reflect.Type) string {
	switch t.Kind() {
	case reflect.Struct, reflect.Map:
		return wantObject
	case reflect.Slice, reflect.Array:
		return wantList
	case reflect.String:
		return wantText
	case reflect.Bool:
		return wantBool
	case reflect.Float32, reflect.Float64:
		return "a number"
	}
	return "a whole number"
}

func givenKind(raw json.RawMessage) string {
	switch raw[0] {
	case '{':
		return givenObject
	case '[':
		return givenList
	case '"':
		return wantText
	case 't', 'f':
		return wantBool
	case 'n':
		return "nothing"
	}
	var n float64
	if json.Unmarshal(raw, &n) != nil {
		return "a number that large"
	}
	if n != math.Trunc(n) {
		return givenFraction
	}
	return givenNumber
}
