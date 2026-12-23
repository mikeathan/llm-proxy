package stacksdk

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
	"unicode"
)

// maxRepairDepth bounds how deep a call's arguments are followed, and how many references a schema may chain.
const maxRepairDepth = 12

// RepairArgs reads a tool call's arguments against the tool's own JSON schema and returns them as the schema asks, where what was sent can mean only one
// thing (ADR-0173): a number, a yes or no, a list or an object sent as text; one item where a list is wanted; a list of one where its item is wanted; a
// number or a yes or no where text is wanted; an allowed value in another case; null for an optional value that cannot be null. Anything with two readings
// or none ("a, b" for a list, two items for one text) stays as it was, for the tool to refuse by name. What a guardrail judges, a path, a command, an
// address or a tool, is never put together or taken apart (guardedWords).
//
// It returns raw itself when there is nothing to repair. notes name each repaired field and the kinds, never a value, so they can be logged. Whoever repairs
// a call must hand the repaired one to the checks and to the tool alike.
func RepairArgs(raw, schema json.RawMessage) (fixed json.RawMessage, notes []string) {
	var root map[string]any
	if !json.Valid(raw) || json.Unmarshal(schema, &root) != nil || root == nil {
		return raw, nil
	}
	r := repairer{root: root}
	args := bytes.TrimSpace(raw)
	if args[0] == '"' {
		inner, ok := unwrapped(args, wantObject)
		if !ok {
			return raw, nil
		}
		r.note("", wantText, wantObject)
		args = inner
	}
	if args[0] != '{' {
		return raw, nil
	}
	fixed = r.object(args, root, repairAt{})
	if len(r.notes) == 0 {
		return raw, nil
	}
	return fixed, r.notes
}

// guardedWords are the words of a field's name that say its value is what a guardrail judges.
var guardedWords = []string{
	"path", "paths", "file", "files", "filename", "folder", "folders", "dir", "dirs", "directory", "directories", "cwd", "workdir",
	"command", "commands", "cmd", "shell", "tool", "tools", "url", "urls", "uri", "uris", "host", "hosts", "hostname", "domain", "domains", "address", "addresses",
}

func guardedName(name string) bool {
	var b strings.Builder
	var before rune
	for _, c := range name {
		switch {
		case !unicode.IsLetter(c):
			c = ' '
		case unicode.IsUpper(c) && unicode.IsLower(before):
			b.WriteByte(' ')
		}
		b.WriteRune(unicode.ToLower(c))
		before = c
	}
	return slices.ContainsFunc(strings.Fields(b.String()), func(w string) bool { return slices.Contains(guardedWords, w) })
}

type repairer struct {
	root  map[string]any
	notes []string
}

// repairAt is where in the call a value is.
type repairAt struct {
	path    string
	guarded bool
	depth   int
}

func (at repairAt) field(name string) repairAt {
	return repairAt{path: joinPath(at.path, name), guarded: at.guarded || guardedName(name), depth: at.depth + 1}
}

func (r *repairer) note(path, from, to string) {
	if len(r.notes) == maxArgProblems {
		return
	}
	if path == "" {
		path = argsWhole
	}
	r.notes = append(r.notes, CleanText(path, maxArgPath)+": "+from+" read as "+to)
}

// wanted is what a schema asks of one value: a single type, and whether null will do. A schema that leaves two types open, or says it in a way this reader
// does not follow, wants nothing.
type wanted struct {
	schema   map[string]any
	typ      string
	nullable bool
}

func (r *repairer) wanted(v any) (wanted, bool) {
	var w wanted
	for range maxRepairDepth {
		s, ok := v.(map[string]any)
		if !ok || s["allOf"] != nil || s["not"] != nil {
			return wanted{}, false
		}
		w.nullable = w.nullable || s["nullable"] == true
		next, elsewhere := r.behind(s, &w)
		if !elsewhere {
			w.schema, w.typ = s, onlyType(s, &w)
			return w, w.typ != ""
		}
		v = next
	}
	return wanted{}, false
}

// behind is the schema a reference names, or the one branch of a choice that is not null; elsewhere is false for a schema that speaks for itself.
func (r *repairer) behind(s map[string]any, w *wanted) (next any, elsewhere bool) {
	if ref, ok := s["$ref"].(string); ok {
		return r.definition(ref), true
	}
	branches, ok := branchesOf(s)
	if !ok {
		return nil, false
	}
	open := slices.DeleteFunc(slices.Clone(branches), isNullSchema)
	w.nullable = w.nullable || len(open) < len(branches)
	if len(open) != 1 || s["type"] != nil {
		return nil, true
	}
	return open[0], true
}

// onlyType is the one type a schema allows beside null, or "".
func onlyType(s map[string]any, w *wanted) string {
	types := typesOf(s["type"])
	open := slices.DeleteFunc(slices.Clone(types), func(t string) bool { return t == "null" })
	w.nullable = w.nullable || len(open) < len(types)
	if len(open) != 1 {
		return ""
	}
	return open[0]
}

// definition is the part of the schema a local reference names, or nil.
func (r *repairer) definition(ref string) any {
	for _, key := range []string{"$defs", "definitions"} {
		if name, ok := strings.CutPrefix(ref, "#/"+key+"/"); ok {
			defs, _ := r.root[key].(map[string]any)
			return defs[strings.NewReplacer("~1", "/", "~0", "~").Replace(name)]
		}
	}
	return nil
}

func branchesOf(s map[string]any) ([]any, bool) {
	if b, ok := s["anyOf"].([]any); ok {
		return b, true
	}
	b, ok := s["oneOf"].([]any)
	return b, ok
}

func isNullSchema(v any) bool {
	s, _ := v.(map[string]any)
	return s["type"] == "null"
}

func typesOf(v any) []string {
	switch t := v.(type) {
	case string:
		return []string{t}
	case []any:
		var out []string
		for _, x := range t {
			if s, ok := x.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

// schemaWords are the schema's types in the words of the notes.
var schemaWords = map[string]string{"object": wantObject, "array": wantList, "string": wantText, "boolean": wantBool, "number": givenNumber, "integer": givenNumber}

// value repairs one value, or returns it as it was.
func (r *repairer) value(raw json.RawMessage, schema any, at repairAt) json.RawMessage {
	raw = bytes.TrimSpace(raw)
	w, ok := r.wanted(schema)
	if !ok || schemaWords[w.typ] == "" || at.depth > maxRepairDepth || string(raw) == "null" {
		return raw
	}
	if held, ok := heldInText(raw, w.typ); ok {
		r.note(at.path, wantText, schemaWords[w.typ])
		raw = held
	}
	if !w.takes(raw) {
		return r.other(raw, w, at)
	}
	switch w.typ {
	case "object":
		return r.object(raw, w.schema, at)
	case "array":
		return r.list(raw, w.schema, at)
	case "string":
		return r.choice(raw, w.schema, at)
	}
	return raw
}

// takes says whether a value is of the type wanted.
func (w wanted) takes(raw json.RawMessage) bool {
	got := givenKind(raw)
	if got == givenFraction || got == "a number that large" {
		return w.typ == "number"
	}
	return got == schemaWords[w.typ]
}

// heldInText is the value a text holds, exactly and whole, when the type wanted is not text.
func heldInText(raw json.RawMessage, typ string) (json.RawMessage, bool) {
	var text string
	if typ == "string" || raw[0] != '"' || json.Unmarshal(raw, &text) != nil {
		return nil, false
	}
	text = strings.TrimSpace(text)
	if typ == "boolean" {
		text = strings.ToLower(text)
	}
	held := json.RawMessage(text)
	if text == "" || !json.Valid(held) || typ == "integer" && strings.ContainsAny(text, ".eE") {
		return nil, false
	}
	return held, wanted{typ: typ}.takes(held)
}

// other repairs a value of another type than the one wanted, where one reading is left. The repairs of its inside are kept only when that reading holds.
func (r *repairer) other(raw json.RawMessage, w wanted, at repairAt) json.RawMessage {
	if at.guarded {
		return raw
	}
	before, got := len(r.notes), schemaWord(raw)
	var out json.RawMessage
	switch {
	case w.typ == "array":
		out = r.wrapped(raw, w.schema, at)
	case raw[0] == '[':
		var items []json.RawMessage
		if json.Unmarshal(raw, &items) != nil || len(items) != 1 {
			return raw
		}
		at.depth++
		if inner := r.value(items[0], w.schema, at); r.fits(inner, w.schema) {
			out, got = inner, "a list of one"
		}
	case w.typ == "string" && (got == wantBool || got == givenNumber):
		out, _ = json.Marshal(string(raw))
		if !r.fits(out, w.schema) {
			out = nil
		}
	}
	if out == nil {
		r.notes = r.notes[:before]
		return raw
	}
	r.note(at.path, got, schemaWords[w.typ])
	return out
}

// schemaWord is what was given, with every kind of number called one.
func schemaWord(raw json.RawMessage) string {
	if got := givenKind(raw); got != givenFraction {
		return got
	}
	return givenNumber
}

// wrapped is a list of the one item given, or nil: a text that may be several items, or was meant as a list and is broken, is not one item.
func (r *repairer) wrapped(raw json.RawMessage, schema map[string]any, at repairAt) json.RawMessage {
	if least, ok := schema["minItems"].(float64); ok && least > 1 {
		return nil
	}
	var text string
	if json.Unmarshal(raw, &text) == nil {
		text = strings.TrimSpace(text)
		if text == "" || strings.ContainsAny(text, ",;|\n") || text[0] == '[' || text[0] == '{' {
			return nil
		}
	}
	at.depth++
	item := r.value(raw, schema["items"], at)
	if !r.fits(item, schema["items"]) {
		return nil
	}
	return rejoined("[", []json.RawMessage{item}, "]")
}

// fits says whether a value is surely what a schema asks: its one type, an allowed value, and for an object every required member.
func (r *repairer) fits(raw json.RawMessage, schema any) bool {
	w, ok := r.wanted(schema)
	if !ok || !w.takes(raw) {
		return false
	}
	switch w.typ {
	case "object":
		var has map[string]json.RawMessage
		if json.Unmarshal(raw, &has) != nil {
			return false
		}
		return !slices.ContainsFunc(typesOf(w.schema["required"]), func(name string) bool { return has[name] == nil })
	case "string":
		var text string
		choices := typesOf(w.schema["enum"])
		return json.Unmarshal(raw, &text) == nil && (len(choices) == 0 || slices.Contains(choices, text))
	}
	return true
}

func (r *repairer) list(raw json.RawMessage, schema map[string]any, at repairAt) json.RawMessage {
	var items []json.RawMessage
	if schema["items"] == nil || json.Unmarshal(raw, &items) != nil {
		return raw
	}
	at.path += "[]"
	at.depth++
	changed := false
	for i, item := range items {
		items[i] = r.value(item, schema["items"], at)
		changed = changed || !bytes.Equal(items[i], bytes.TrimSpace(item))
	}
	if !changed {
		return raw
	}
	return rejoined("[", items, "]")
}

// choice is an allowed value written in another case, when only one of them can be meant.
func (r *repairer) choice(raw json.RawMessage, schema map[string]any, at repairAt) json.RawMessage {
	choices := typesOf(schema["enum"])
	var text string
	if len(choices) == 0 || at.guarded || json.Unmarshal(raw, &text) != nil || slices.Contains(choices, text) {
		return raw
	}
	meant := slices.DeleteFunc(choices, func(c string) bool { return !strings.EqualFold(c, strings.TrimSpace(text)) })
	if len(meant) != 1 {
		return raw
	}
	r.note(at.path, wantText, "the allowed value it spells")
	out, _ := json.Marshal(meant[0])
	return out
}

type jsonMember struct {
	name  string
	value json.RawMessage
}

// members is an object's members in the order written; ok is false when a name comes twice, in any case: which one a reader takes depends on the reader, so
// such an object is left alone.
func members(raw json.RawMessage) (out []jsonMember, ok bool) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	if _, err := dec.Token(); err != nil {
		return nil, false
	}
	seen := map[string]bool{}
	for dec.More() {
		var m jsonMember
		token, err := dec.Token()
		if err != nil || dec.Decode(&m.value) != nil {
			return nil, false
		}
		m.name, _ = token.(string)
		folded := strings.ToLower(m.name)
		if seen[folded] {
			return nil, false
		}
		seen[folded] = true
		out = append(out, m)
	}
	return out, true
}

func (r *repairer) object(raw json.RawMessage, schema map[string]any, at repairAt) json.RawMessage {
	list, ok := members(raw)
	if !ok {
		return raw
	}
	props, _ := schema["properties"].(map[string]any)
	required := typesOf(schema["required"])
	var parts []json.RawMessage
	changed := false
	for _, m := range list {
		prop, declared := props[m.name]
		inner := at.field(m.name)
		if !declared {
			prop, inner.path = schema["additionalProperties"], joinPath(at.path, "*") // the name is the caller's own word: it stays out of the notes
		}
		if string(m.value) == "null" && declared && !slices.Contains(required, m.name) && r.refusesNull(prop) {
			r.note(inner.path, "null", "left out")
			changed = true
			continue
		}
		value := r.value(m.value, prop, inner)
		changed = changed || !bytes.Equal(value, m.value)
		key, _ := json.Marshal(m.name)
		parts = append(parts, slices.Concat(key, []byte(":"), value))
	}
	if !changed {
		return raw
	}
	return rejoined("{", parts, "}")
}

func (r *repairer) refusesNull(schema any) bool {
	w, ok := r.wanted(schema)
	return ok && !w.nullable && !slices.Contains(anyList(w.schema["enum"]), nil)
}

func anyList(v any) []any {
	list, _ := v.([]any)
	return list
}
