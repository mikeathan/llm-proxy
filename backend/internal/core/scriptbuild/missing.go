package scriptbuild

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"

	"llm-proxy/internal/core/scriptsource"
)

// missingError is a script that ran and says itself that it did not find a value; names are those it wrote for them.
type missingError struct{ names []string }

func (*missingError) Error() string { return "the script did not find a value" }

// problem words it for the builder's second try and for the owner.
func (e *missingError) problem() (forModel, forOwner string) {
	of := " for a value"
	if len(e.names) > 0 {
		of = " for " + strings.Join(e.names[:min(len(e.names), maxFields)], ", ")
	}
	return "it printed \"" + scriptsource.NotFound + "\"" + of + ". The data was asked for that value, so the script probably looks in the wrong place: follow the shape key by key, through every list. " +
			"If the shape has no such value, print \"" + scriptsource.NotFound + "\" again",
		"The script did not find a value, so it was asked to look again."
}

// missingValues counts the values the script printed as not found, in the words it is told to use, and names those whose key stands in its own code: any other
// key may be a text of the data, which no prompt repeats. In a list of records only a value that every record lacks counts, since one record may well have none.
// An answer whose data holds those words says nothing here.
func missingValues(input, out json.RawMessage, code string) (n int, names []string) {
	own := false
	walkScalars(decodeJSON(input), "", func(_, text string) { own = own || isNotFound(strings.TrimPrefix(text, "s:")) })
	if own {
		return 0, nil
	}
	var walk func(v any, key string)
	walk = func(v any, key string) {
		switch x := v.(type) {
		case string:
			if !isNotFound(x) {
				return
			}
			n++
			if key != "" && (strings.Contains(code, `"`+key+`"`) || strings.Contains(code, "'"+key+"'")) {
				names = append(names, key)
			}
		case map[string]any:
			for _, k := range slices.Sorted(maps.Keys(x)) {
				walk(x[k], k)
			}
		case []any:
			walk(lackedByAll(x), "")
		}
	}
	walk(decodeJSON(out), "")
	return n, names
}

func isNotFound(text string) bool {
	return strings.EqualFold(strings.TrimSpace(text), scriptsource.NotFound)
}

// lackedByAll is one record with the keys that no record of the list has a value for.
func lackedByAll(list []any) map[string]any {
	var lacked map[string]any
	for i, e := range list {
		row, isRecord := e.(map[string]any)
		if !isRecord {
			return nil
		}
		if i == 0 {
			lacked = maps.Clone(row)
		}
		maps.DeleteFunc(lacked, func(k string, _ any) bool { text, isText := row[k].(string); return !isText || !isNotFound(text) })
	}
	return lacked
}
