package scriptsource

import (
	"bytes"
	"encoding/json"
	"sort"
	"strings"
)

// Type names a path can hold.
const (
	kindObject  = "object"
	kindList    = "list"
	kindNumber  = "number"
	kindString  = "string"
	kindBoolean = "boolean"
	kindNull    = "null"
)

// Tokens of a path: "$" is the root, an object key follows a "/" (with "~" written "~0" and "/" written "~1", and a key "*" written "~2"), and
// "*" stands for the element of a list.
const (
	pathRoot = "$"
	elemTok  = "*"
)

// Path is what the data holds at one place: the JSON types seen there, and whether some object lacked the key.
type Path struct {
	Types    []string `json:"types"`
	Optional bool     `json:"optional,omitempty"`
}

// Paths is the structure of a source's answer and nothing of its content: every place a value was seen, with its types. A script is stored
// with the Paths of the data it was written for, and run only on data that is Compatible with them.
type Paths map[string]Path

// PathsOf describes the documents' structure. A key that some object of a place lacks is Optional.
func PathsOf(docs ...json.RawMessage) (Paths, error) {
	b := builder{types: map[string]map[string]bool{}, objects: map[string]int{}, seen: map[string]int{}}
	for _, doc := range docs {
		dec := json.NewDecoder(bytes.NewReader(doc))
		dec.UseNumber()
		var v any
		if err := dec.Decode(&v); err != nil {
			return nil, err
		}
		b.walk(pathRoot, v)
	}
	out := Paths{}
	for p, ts := range b.types {
		names := make([]string, 0, len(ts))
		for t := range ts {
			names = append(names, t)
		}
		sort.Strings(names)
		out[p] = Path{Types: names, Optional: b.optional(p)}
	}
	return out, nil
}

type builder struct {
	types   map[string]map[string]bool
	objects map[string]int // how many objects were seen at a place
	seen    map[string]int // how many times a key place was seen
}

func (b *builder) note(p, kind string) {
	if b.types[p] == nil {
		b.types[p] = map[string]bool{}
	}
	b.types[p][kind] = true
	b.seen[p]++
}

func (b *builder) walk(p string, v any) {
	switch x := v.(type) {
	case nil:
		b.note(p, kindNull)
	case bool:
		b.note(p, kindBoolean)
	case json.Number:
		b.note(p, kindNumber)
	case string:
		b.note(p, kindString)
	case map[string]any:
		b.note(p, kindObject)
		b.objects[p]++
		for k, child := range x {
			b.walk(p+"/"+escapeKey(k), child)
		}
	case []any:
		b.note(p, kindList)
		for _, child := range x {
			b.walk(p+"/"+elemTok, child)
		}
	}
}

// optional is true for an object's key that some of that object's occurrences lacked.
func (b *builder) optional(p string) bool {
	parent, last := split(p)
	if last == "" || last == elemTok {
		return false
	}
	return b.seen[p] < b.objects[parent]
}

func escapeKey(k string) string {
	k = strings.ReplaceAll(k, "~", "~0")
	k = strings.ReplaceAll(k, "/", "~1")
	if k == elemTok {
		return "~2"
	}
	return k
}

// split returns a path's parent and its last token ("" for the root).
func split(p string) (parent, last string) {
	i := strings.LastIndex(p, "/")
	if i < 0 {
		return "", ""
	}
	return p[:i], p[i+1:]
}

// Compatible says whether data with the structure now can be given to a script written for p: every place the script was written for is still
// there with the same types (fewer types is fine), except a key that was optional, and the elements of a list that is empty today. Extra keys
// are fine: a script reads the keys it was written for.
func (p Paths) Compatible(now Paths) bool {
	for path, was := range p {
		cur, ok := now[path]
		if ok {
			if !subset(cur.Types, was.Types) {
				return false
			}
			continue
		}
		if !p.mayBeAbsent(path, was, now) {
			return false
		}
	}
	return true
}

func (p Paths) mayBeAbsent(path string, was Path, now Paths) bool {
	parent, last := split(path)
	if last == elemTok {
		return hasType(now[parent], kindList) // the list is there and has no elements today
	}
	if was.Optional {
		return true
	}
	// A place below one that is itself missing is judged by that place.
	_, parentThere := now[parent]
	return !parentThere && parent != ""
}

func hasType(p Path, kind string) bool {
	for _, t := range p.Types {
		if t == kind {
			return true
		}
	}
	return false
}

func subset(sub, of []string) bool {
	for _, s := range sub {
		found := false
		for _, o := range of {
			if s == o {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}
