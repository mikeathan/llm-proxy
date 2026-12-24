package models

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
)

// OrderedProperties is a tool schema's "properties" object that keeps the order its author wrote. Go marshals a map's
// keys sorted, which puts a tool's arguments in alphabetical order on the wire, and a model writes a call in the order
// the schema lists the arguments: with read_file's properties sorted (limit, offset, path) a 16k local model left out
// the optional offset 9 times in 10; listed as authored (path, offset, limit) it used it 10 times in 10.
type OrderedProperties struct {
	keys   []string
	values map[string]any
}

// ParseOrderedProperties reads a JSON object, remembering the order of its keys.
func ParseOrderedProperties(raw []byte) (OrderedProperties, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	open, err := dec.Token()
	if err != nil {
		return OrderedProperties{}, err
	}
	if delim, ok := open.(json.Delim); !ok || delim != '{' {
		return OrderedProperties{}, fmt.Errorf("properties must be a JSON object")
	}
	props := OrderedProperties{values: map[string]any{}}
	for dec.More() {
		keyToken, err := dec.Token()
		if err != nil {
			return OrderedProperties{}, err
		}
		key, _ := keyToken.(string)
		var value any
		if err := dec.Decode(&value); err != nil {
			return OrderedProperties{}, err
		}
		props.keys = append(props.keys, key)
		props.values[key] = value
	}
	if _, err := dec.Token(); err != nil { // the closing brace
		return OrderedProperties{}, err
	}
	return props, nil
}

// MarshalJSON writes the properties in their authored order.
func (p OrderedProperties) MarshalJSON() ([]byte, error) {
	var out bytes.Buffer
	out.WriteByte('{')
	for i, key := range p.keys {
		if i > 0 {
			out.WriteByte(',')
		}
		name, err := json.Marshal(key)
		if err != nil {
			return nil, err
		}
		value, err := json.Marshal(p.values[key])
		if err != nil {
			return nil, err
		}
		out.Write(name)
		out.WriteByte(':')
		out.Write(value)
	}
	out.WriteByte('}')
	return out.Bytes(), nil
}

// Keys are the property names in authored order.
func (p OrderedProperties) Keys() []string { return append([]string(nil), p.keys...) }

// Map is the properties as a plain map, for code that looks one up by name.
func (p OrderedProperties) Map() map[string]any {
	out := make(map[string]any, len(p.values))
	for k, v := range p.values {
		out[k] = v
	}
	return out
}

// MapValues is the same properties, in the same order, with each value passed through f. A schema that is rewritten (a stub) keeps the
// order its author chose.
func (p OrderedProperties) MapValues(f func(name string, value any) any) OrderedProperties {
	out := OrderedProperties{keys: append([]string(nil), p.keys...), values: make(map[string]any, len(p.values))}
	for k, v := range p.values {
		out.values[k] = f(k, v)
	}
	return out
}

// SchemaProperties returns a tool schema's properties as a map, whether the schema holds them as a plain map or as
// OrderedProperties; false when it has none.
func SchemaProperties(schema map[string]any) (map[string]any, bool) {
	switch props := schema["properties"].(type) {
	case map[string]any:
		return props, true
	case OrderedProperties:
		return props.Map(), true
	}
	return nil, false
}

// OrderedByRequired orders a schema's properties for a schema that carries no authored order (one decoded from an MCP
// server's JSON into a map): the required names first, in the order the schema lists them, then the rest
// alphabetically. Required-first matters for the same reason authored order does: against the real 16k model with
// read_file's properties, alphabetical order (limit, offset, path) used the optional offset 1 time in 10, required
// first (path, limit, offset) 10 in 10. Names listed as required but absent are ignored.
func OrderedByRequired(props map[string]any, required []string) OrderedProperties {
	ordered := OrderedProperties{values: make(map[string]any, len(props))}
	for k, v := range props {
		ordered.values[k] = v
	}
	seen := make(map[string]bool, len(required))
	for _, name := range required {
		if _, ok := props[name]; ok && !seen[name] {
			ordered.keys = append(ordered.keys, name)
			seen[name] = true
		}
	}
	rest := make([]string, 0, len(props))
	for name := range props {
		if !seen[name] {
			rest = append(rest, name)
		}
	}
	sort.Strings(rest)
	ordered.keys = append(ordered.keys, rest...)
	return ordered
}

// OrderedSchema decodes a tool's JSON schema with the properties of every object in it in a fixed order: the required ones first, then the rest as the author
// wrote them. A schema that passed through a map on its way (an MCP server's) has lost its author's order and arrives by name, so it comes out as
// OrderedByRequired has it. An argument that is listed late is often not written at all: with propose_panel's tool after its actions and pieces a 24B
// model left it out of every call, and right after the title it wrote it in every one (2026-12-23).
func OrderedSchema(raw json.RawMessage) (map[string]any, error) {
	var parts map[string]json.RawMessage
	if err := json.Unmarshal(raw, &parts); err != nil {
		return nil, fmt.Errorf("a schema must be a JSON object: %w", err)
	}
	if parts == nil {
		return nil, fmt.Errorf("a schema must be a JSON object, not null")
	}
	return orderedParts(parts), nil
}

func orderedParts(parts map[string]json.RawMessage) map[string]any {
	out := make(map[string]any, len(parts))
	for key, raw := range parts {
		switch key {
		case "properties":
			out[key] = orderedMembers(raw, parts["required"])
		case "items", "additionalProperties", "not":
			out[key] = orderedPart(raw)
		case "anyOf", "oneOf", "allOf":
			var list []json.RawMessage
			if json.Unmarshal(raw, &list) != nil {
				out[key] = plainJSON(raw)
				continue
			}
			members := make([]any, len(list))
			for i, m := range list {
				members[i] = orderedPart(m)
			}
			out[key] = members
		case "$defs", "definitions":
			var defs map[string]json.RawMessage
			if json.Unmarshal(raw, &defs) != nil || defs == nil {
				out[key] = plainJSON(raw)
				continue
			}
			named := make(map[string]any, len(defs))
			for name, def := range defs {
				named[name] = orderedPart(def)
			}
			out[key] = named
		default:
			out[key] = plainJSON(raw)
		}
	}
	return out
}

// orderedPart is a schema inside a schema, or the value as it is where it is none (true, false, a list).
func orderedPart(raw json.RawMessage) any {
	var parts map[string]json.RawMessage
	if json.Unmarshal(raw, &parts) != nil || parts == nil {
		return plainJSON(raw)
	}
	return orderedParts(parts)
}

func orderedMembers(raw, required json.RawMessage) any {
	written, err := ParseOrderedProperties(raw)
	var members map[string]json.RawMessage
	if err != nil || json.Unmarshal(raw, &members) != nil {
		return plainJSON(raw)
	}
	var first []string
	if json.Unmarshal(required, &first) != nil {
		first = nil
	}
	ordered := OrderedProperties{values: make(map[string]any, len(members))}
	for _, name := range append(first, written.keys...) {
		member, ok := members[name]
		if _, had := ordered.values[name]; !ok || had {
			continue
		}
		ordered.keys = append(ordered.keys, name)
		ordered.values[name] = orderedPart(member)
	}
	return ordered
}

func plainJSON(raw json.RawMessage) any {
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return nil
	}
	return v
}
