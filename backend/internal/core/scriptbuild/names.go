package scriptbuild

import "encoding/json"

// unnamedError is a script that ran and printed several different things as a list of bare values, so nobody can tell what each one is.
type unnamedError struct{}

func (*unnamedError) Error() string { return "the script's answer does not say what each value is" }

// unnamedValues says the answer is a list of bare values that are not entries of one kind: they mix texts, numbers and true/false, or they repeat the
// values of two or more declared fields. A list of names, or of one field's readings, is what it looks like and is left alone.
func unnamedValues(input, out json.RawMessage, fields []Field) bool {
	list, ok := decodeJSON(out).([]any)
	if !ok || len(list) < 2 {
		return false
	}
	kinds := map[string]bool{}
	for _, v := range list {
		kind := plainKind(v)
		if kind == "" {
			return false
		}
		kinds[kind] = true
	}
	return len(kinds) > 1 || fieldsRepeated(input, list, fields) > 1
}

// plainKind is the kind of a plain value, "" for anything else.
func plainKind(v any) string {
	switch v.(type) {
	case string:
		return "text"
	case json.Number:
		return "number"
	case bool:
		return "boolean"
	}
	return ""
}

// fieldsRepeated counts the declared fields a value of the list can only have come from: a value two fields share is no evidence for either.
func fieldsRepeated(input json.RawMessage, list []any, fields []Field) int {
	doc, ok := decodeObject(input)
	if !ok {
		return 0
	}
	holders := map[string]map[int]bool{}
	for i, f := range fields {
		for _, at := range f.At {
			v, found := valueAt(doc, pointerTokens(at))
			text := scalarText(v)
			if !found || text == "" {
				continue
			}
			if holders[text] == nil {
				holders[text] = map[int]bool{}
			}
			holders[text][i] = true
		}
	}
	repeated := map[int]bool{}
	for _, v := range list {
		if from := holders[scalarText(v)]; len(from) == 1 {
			for i := range from {
				repeated[i] = true
			}
		}
	}
	return len(repeated)
}
