package scriptsource

import (
	"sort"
	"strings"
)

// LeafNames lists the places the data holds a plain value (a string, number, boolean or null), written the way a read's fields are ("Items[*].Name"),
// sorted and cut at max. It names keys only, never a value, so it is safe to show the owner next to a failed build.
func LeafNames(p Paths, max int) []string {
	var out []string
	for path, v := range p {
		if !hasScalar(v.Types) {
			continue
		}
		out = append(out, dotted(path))
	}
	sort.Strings(out)
	if len(out) > max {
		out = out[:max]
	}
	return out
}

func hasScalar(types []string) bool {
	for _, t := range types {
		if t != kindObject && t != kindList {
			return true
		}
	}
	return false
}

func dotted(path string) string {
	var b strings.Builder
	for _, tok := range strings.Split(path, "/")[1:] {
		switch tok {
		case elemTok:
			b.WriteString("[*]")
			continue
		case "~2":
			tok = elemTok
		}
		tok = strings.ReplaceAll(strings.ReplaceAll(tok, "~1", "/"), "~0", "~")
		if b.Len() > 0 {
			b.WriteString(".")
		}
		b.WriteString(tok)
	}
	return b.String()
}
