package pick

import (
	"regexp"
	"strings"
)

// A model that knows JSON Pointer ("/a/0/b"), JSONPath ("$.a[0].b") or jq (".a[].b") writes those where a path of ours belongs. Each says one place, so it is
// written as ours; it is used only where the path as given reads nothing, since a key may hold any of those signs.

// quotedKey is a key in brackets, as JSONPath writes one that is no plain word.
var quotedKey = regexp.MustCompile(`\[(?:"([^"\[\]]+)"|'([^'\[\]]+)')\]`)

// digits is a place in a list, as JSON Pointer writes it.
var digits = regexp.MustCompile(`^\d+$`)

// Foreign is a path of another notation in ours; ok is false for one that is ours already, says more than a place (a search, a filter), or cannot be written.
func Foreign(raw string) (path string, ok bool) {
	switch {
	case strings.HasPrefix(raw, "$"):
		path = strings.TrimPrefix(raw[1:], ".")
	case strings.Contains(raw, "/"):
		path = fromPointer(raw)
		if path == "" {
			return "", false
		}
	default:
		path = strings.TrimPrefix(raw, ".")
	}
	path = quotedKey.ReplaceAllString(path, ".$1$2")
	path = strings.TrimPrefix(strings.ReplaceAll(path, "[]", "[*]"), ".")
	if strings.HasPrefix(raw, "..") || strings.HasPrefix(raw, "$..") || strings.ContainsAny(path, "|?@()") || path == raw {
		return "", false
	}
	if _, err := Parse(path); err != nil {
		return "", false
	}
	return path, true
}

// fromPointer writes a JSON Pointer as a path, or "" when a part is empty or holds a sign our paths give a meaning.
func fromPointer(raw string) string {
	var b strings.Builder
	for _, part := range strings.Split(strings.TrimPrefix(raw, "/"), "/") {
		key := strings.ReplaceAll(strings.ReplaceAll(part, "~1", "/"), "~0", "~")
		switch {
		case key == "" || strings.ContainsAny(key, ".[]"):
			return ""
		case digits.MatchString(key):
			b.WriteString("[" + key + "]")
			continue
		case b.Len() > 0:
			b.WriteByte('.')
		}
		b.WriteString(key)
	}
	return b.String()
}

// Settle is raw, or the same place written as ours when raw reads nothing in body and that does.
func Settle(raw string, body any) string {
	if p, err := Parse(raw); err == nil {
		if _, reads := p.Get(body); reads {
			return raw
		}
	}
	path, ok := Foreign(raw)
	if !ok {
		return raw
	}
	if p, err := Parse(path); err == nil {
		if _, reads := p.Get(body); reads {
			return path
		}
	}
	return raw
}

// Writable is raw, or the same place written as ours when raw is no path at all: such a one would be refused before any answer is there to settle it.
func Writable(raw string) string {
	if _, err := Parse(raw); err == nil {
		return raw
	}
	if path, ok := Foreign(raw); ok {
		return path
	}
	return raw
}
