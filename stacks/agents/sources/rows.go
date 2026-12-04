package sources

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"llm-proxy-stacks/agents/pick"
)

// Rows: the fields that pick from the same list (Items[*].Name, Items[*].Year, ...) are read as one row for each item, not as one list a field.
// A list a field loses its place whenever an item lacks the value (the picker keeps an entry only for the items that have it), so the lists
// come out of different lengths and a rating lines up with the wrong title (vertex, 2026-12-04: 99 titles, 92 ratings). In a row a missing
// value is null and the row is whole, so a cut of the answer cuts whole items and nothing can shift.

// Row is one item of a list: its fields in the order the read names them.
type Row struct {
	labels []string
	values []any
}

// MarshalJSON writes the row as an object with its keys in the read's order.
func (r Row) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, l := range r.labels {
		if i > 0 {
			b.WriteByte(',')
		}
		key, _ := json.Marshal(l)
		val, err := json.Marshal(r.values[i])
		if err != nil {
			return nil, err
		}
		b.Write(key)
		b.WriteByte(':')
		b.Write(val)
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

// RowSet is the rows of one list, and the values of the fields that do not belong to it (a total, a name).
type RowSet struct {
	Items []any
	Units map[string]string
	Rest  []Value
}

// rowField is a field that picks one value of each item of a list: prefix[*].rest.
type rowField struct {
	index  int
	prefix string
	item   pick.Path
}

// splitRowField reads a path with exactly one [*] followed by a key path.
func splitRowField(index int, path string) (rowField, bool) {
	at := strings.Index(path, "[*]")
	if at < 0 || strings.Count(path, "[*]") != 1 || !strings.HasPrefix(path[at+3:], ".") {
		return rowField{}, false
	}
	item, err := pick.Parse(path[at+4:])
	if err != nil {
		return rowField{}, false
	}
	return rowField{index: index, prefix: path[:at], item: item}, true
}

// largestRowGroup is the fields of the list that most fields pick from; fewer than two fields make no rows.
func largestRowGroup(fields []Field) []rowField {
	groups := map[string][]rowField{}
	best := ""
	for i, f := range fields {
		rf, ok := splitRowField(i, f.Path)
		if !ok {
			continue
		}
		groups[rf.prefix] = append(groups[rf.prefix], rf)
		if g := groups[rf.prefix]; len(g) > len(groups[best]) {
			best = rf.prefix
		}
	}
	if len(groups[best]) < 2 {
		return nil
	}
	return groups[best]
}

// buildRows makes the rows of the read's largest list, or nil when its fields make none (fewer than two share a list, or the list is not
// in the answer).
func buildRows(body any, fields []Field, values []Value) *RowSet {
	group := largestRowGroup(fields)
	if group == nil {
		return nil
	}
	list, ok := listAt(body, group[0].prefix)
	if !ok {
		return nil
	}
	labels := make([]string, len(group))
	set := &RowSet{Items: make([]any, 0, len(list))}
	inRows := map[int]bool{}
	for i, rf := range group {
		labels[i] = uniqueLabel(labels[:i], fields[rf.index].Label)
		inRows[rf.index] = true
		if u := readUnit(fields[rf.index].Unit); u != "" { // keyed by the row's own key
			if set.Units == nil {
				set.Units = map[string]string{}
			}
			set.Units[labels[i]] = u
		}
	}
	for _, item := range list {
		row := Row{labels: labels, values: make([]any, len(group))}
		for i, rf := range group {
			got, _ := rf.item.Get(item) // a missing value stays nil
			row.values[i] = inBase(got, fields[rf.index].Unit)
		}
		set.Items = append(set.Items, row)
	}
	for i, v := range values {
		if !inRows[i] {
			set.Rest = append(set.Rest, v)
		}
	}
	return set
}

// uniqueLabel is label, or label with a number when an earlier field of the row has it: two fields may share a label, and a row with a key
// twice would be read as one value.
func uniqueLabel(taken []string, label string) string {
	out := label
	for n := 2; slices.Contains(taken, out); n++ {
		out = fmt.Sprintf("%s %d", label, n)
	}
	return out
}

// listAt is the list the prefix path names in the answer.
func listAt(body any, prefix string) ([]any, bool) {
	if prefix == "" {
		list, ok := body.([]any)
		return list, ok
	}
	p, err := pick.Parse(prefix)
	if err != nil {
		return nil, false
	}
	got, ok := p.Get(body)
	list, isList := got.([]any)
	return list, ok && isList
}
