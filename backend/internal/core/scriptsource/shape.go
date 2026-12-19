package scriptsource

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// Type names a shape shows for a leaf.
const (
	typeNumber  = "number"
	typeString  = "string"
	typeBoolean = "boolean"
	typeNull    = "null"
	optionalKey = "?"
	unionJoin   = "|"
)

// node is the merged shape of every value seen at one place: which JSON types it took, the keys of its objects and the element of its lists.
type node struct {
	leaves  map[string]bool
	fields  map[string]*node
	seen    map[string]int
	objects int
	isList  bool
	elem    *node
}

func newNode() *node {
	return &node{leaves: map[string]bool{}, fields: map[string]*node{}, seen: map[string]int{}}
}

func (n *node) add(v any) {
	switch x := v.(type) {
	case nil:
		n.leaves[typeNull] = true
	case bool:
		n.leaves[typeBoolean] = true
	case json.Number:
		n.leaves[typeNumber] = true
	case string:
		n.leaves[typeString] = true
	case map[string]any:
		n.addObject(x)
	case []any:
		n.addList(x)
	}
}

func (n *node) addObject(m map[string]any) {
	n.objects++
	for k, v := range m {
		if n.fields[k] == nil {
			n.fields[k] = newNode()
		}
		n.fields[k].add(v)
		n.seen[k]++
	}
}

func (n *node) addList(items []any) {
	n.isList = true
	if n.elem == nil {
		n.elem = newNode()
	}
	for _, item := range items {
		n.elem.add(item)
	}
}

func (n *node) render() string {
	var parts []string
	for t := range n.leaves {
		parts = append(parts, t)
	}
	if n.objects > 0 {
		parts = append(parts, n.renderObject())
	}
	if n.isList {
		parts = append(parts, "["+n.renderElem()+"]")
	}
	sort.Strings(parts)
	return strings.Join(parts, unionJoin)
}

func (n *node) renderElem() string {
	if n.elem == nil || n.elem.empty() {
		return ""
	}
	return n.elem.render()
}

func (n *node) empty() bool {
	return len(n.leaves) == 0 && n.objects == 0 && !n.isList
}

func (n *node) renderObject() string {
	keys := make([]string, 0, len(n.fields))
	for k := range n.fields {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	fields := make([]string, 0, len(keys))
	for _, k := range keys {
		name := k
		if n.seen[k] < n.objects {
			name += optionalKey
		}
		fields = append(fields, fmt.Sprintf("%q: %s", name, n.fields[k].render()))
	}
	return "{" + strings.Join(fields, ", ") + "}"
}

// ShapeOf describes the documents' structure and nothing of their content: keys, JSON types, lists as one element type, and a "?" on a key some
// object lacks. Documents of the same shape give one description, so a value that is missing in one of them shows as optional.
func ShapeOf(docs ...json.RawMessage) (string, error) {
	root := newNode()
	for i, doc := range docs {
		dec := json.NewDecoder(bytes.NewReader(doc))
		dec.UseNumber()
		var v any
		if err := dec.Decode(&v); err != nil {
			return "", fmt.Errorf("document %d: %w", i, err)
		}
		root.add(v)
	}
	return root.render(), nil
}
