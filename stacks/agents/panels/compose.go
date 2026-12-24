package panels

import (
	"context"
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// Building pieces from an answer (ADR-0172). A model that names a tool and nothing else gets the panel its answer makes: one piece for each value and a table
// for each list. A path is written here from the answer's own keys and kept only when it reads its value back, so nothing is guessed about the data; what is
// chosen is only how it is shown, and the owner sees that on the card.

const (
	// composeDepth is how deep in an answer values are looked for: an MCP server's answer often has two or three envelopes round its data.
	composeDepth = 5
	// maxComposedTables bounds the lists shown, so that a long answer's lists do not push its values out.
	maxComposedTables = 3
	rootPath          = ""
)

// Whole says whether a drafted piece names a tool and nothing of its answer to show, so that its pieces are built from the answer. A piece whose tool answers
// one plain value is still a piece of its own: Compose builds just that.
func (pc Piece) Whole() bool {
	if pc.Kind == KindList || pc.Kind == KindImage || pc.Kind == KindChart && pc.Value != "" {
		return false
	}
	return pc.Tool != "" && pc.Path == "" && pc.X == "" && len(pc.Columns) == 0
}

// Built is what Compose made of an answer.
type Built struct {
	Pieces []Piece
	// Missing are the names of show that nothing in the answer has, and Have the names it does have.
	Missing, Have []string
	// Notes are what else the model must be told of what was built.
	Notes []string
	// Problem is why nothing could be built, or "".
	Problem string
}

// Recipe is what Compose is told beside the answer.
type Recipe struct {
	// Piece names the tool and its arguments.
	Piece Piece
	// Known are the pieces a read of the core is usually shown by, taken instead where the answer has their values.
	Known []Piece
	// Show, when it is not empty, names the only keys wanted.
	Show []string
	// Skip are the answer's top keys that are about the reading and not of it: a source's name, the time it was read.
	Skip []string
	// Sort, Top and Total are a piece's own, by the name of a key of the rows (compose_rank.go).
	Sort  string
	Top   int
	Total Total
}

// Compose calls the piece's tool once and builds pieces from its answer.
func Compose(ctx context.Context, call Caller, r Recipe) Built {
	pc, known, show := r.Piece, r.Known, r.Show
	a := ask(ctx, call, pc)
	if a.problem != "" {
		return Built{Problem: a.problem}
	}
	if r.ranks() {
		return r.composeRanked(a)
	}
	if _, isObject := a.body.(map[string]any); !isObject && pc.Kind != "" && draw(pc, a).Problem == "" {
		return Built{Pieces: []Piece{pc}} // the whole answer is what the piece shows: one value, or how many a list has
	}
	c := composer{piece: pc, body: a.body, skip: r.Skip}
	c.walk(a.body, rootPath, 0)
	known = drawn(known, a)
	out := Built{Have: namesIn(slices.Concat(known, c.values, c.lists))}
	var picked []Piece
	switch {
	case len(show) > 0:
		picked, out.Missing = keepShown(slices.Concat(known, c.values, c.lists), show)
	case len(known) > 0:
		picked = known
	default:
		tables := c.lists[:min(len(c.lists), maxComposedTables)]
		picked = slices.Concat(c.values[:min(len(c.values), MaxPieces-len(tables))], tables)
	}
	picked = drawn(picked, a)
	out.Pieces = picked[:min(len(picked), MaxPieces)]
	if len(out.Pieces) == 0 && len(out.Missing) == 0 {
		out.Problem = "its answer has no value a panel can show"
	}
	return out
}

// namesIn is the keys the pieces and their columns read, sorted.
func namesIn(pieces []Piece) []string {
	var out []string
	for _, p := range pieces {
		out = append(out, lastPathKey(p.Path))
		for _, col := range p.Columns {
			out = append(out, col.Path)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// drawn is pieces without the ones that show nothing of the answer.
func drawn(pieces []Piece, a answer) []Piece {
	return slices.DeleteFunc(slices.Clone(pieces), func(p Piece) bool { return draw(p, a).Problem != "" })
}

type composer struct {
	// lists of named values are kept as rows, to be ranked, and not split into a piece each
	ranking bool
	piece   Piece
	body    any
	skip    []string
	values  []Piece
	lists   []Piece
}

func (c *composer) walk(v any, path string, depth int) {
	switch t := v.(type) {
	case map[string]any:
		if depth >= composeDepth {
			return
		}
		if label, isReading := reading(t); isReading {
			c.addValue(t["value"], join(path, "value"), label)
			return
		} else if list, isList := t["value"].([]any); isList && label != "" {
			c.addList(list, join(path, "value"), label, depth) // a source's read that picks one list
			return
		}
		keys := slices.Sorted(maps.Keys(t))
		slices.SortStableFunc(keys, func(a, b string) int { return nested(t[a]) - nested(t[b]) }) // its own values before what is inside it
		for _, k := range keys {
			if at := join(path, k); c.reads(at) && !(depth == 0 && slices.Contains(c.skip, k)) {
				c.walk(t[k], at, depth+1)
			}
		}
	case []any:
		c.addList(t, path, "", depth)
	default:
		c.addValue(v, path, "")
	}
}

// reading is an object that is one named value, as an HTTP source's picked values are ({"label", "value", "unit"}).
func reading(m map[string]any) (label string, ok bool) {
	label, ok = m["label"].(string)
	v, has := m["value"]
	return label, ok && has && plain(v)
}

func plain(v any) bool {
	switch v.(type) {
	case map[string]any, []any:
		return false
	}
	return true
}

func nested(v any) int {
	if plain(v) {
		return 0
	}
	return 1
}

func (c *composer) reads(path string) bool {
	_, ok := get(path, c.body)
	return ok
}

func (c *composer) add(pc Piece) {
	pc.Tool, pc.Args = c.piece.Tool, c.piece.Args
	if pc.Kind == KindTable || pc.Kind == KindList {
		c.lists = append(c.lists, pc)
		return
	}
	c.values = append(c.values, pc)
}

func (c *composer) addValue(v any, path, label string) {
	name, unit := TitleOf(path)
	if label != "" {
		name = cut(label, MaxTitleLen)
	}
	switch v.(type) {
	case nil:
	case float64:
		c.add(Piece{Kind: KindNumber, Title: name, Path: path, Unit: unit})
	default:
		c.add(Piece{Kind: KindText, Title: name, Path: path})
	}
}

// addList is a table of a list of records, a list of plain values, or, for a source's named values, one piece each.
func (c *composer) addList(list []any, path, label string, depth int) {
	if len(list) == 0 {
		return
	}
	name, _ := TitleOf(path)
	if label != "" {
		name = cut(label, MaxTitleLen)
	}
	first, isRecord := list[0].(map[string]any)
	if !isRecord {
		if plain(list[0]) {
			c.add(Piece{Kind: KindList, Title: name, Path: path})
		}
		return
	}
	if c.splits(first, list) {
		for i, it := range list {
			c.walk(it, path+"["+strconv.Itoa(i)+"]", depth+1)
		}
		return
	}
	if c.addNewest(list, path) {
		return
	}
	if cols := RowColumns(list); len(cols) > 0 {
		c.add(Piece{Kind: KindTable, Title: name, Path: path, Columns: cols})
	}
}

// splits says whether a list is shown as what each of its items holds, and not as rows: a source's named values, or one envelope round the data.
func (c *composer) splits(first map[string]any, list []any) bool {
	label, named := reading(first)
	_, holdsList := first["value"].([]any)
	return named && !c.ranking || label != "" && holdsList || len(list) == 1 && len(RowColumns(list)) == 0
}

// firstColumns are the keys a row is known by, shown before its values.
var firstColumns = []string{"name", "title", "label", "time", "date", "id"}

// RowColumns is one column for each plain value the rows hold, the ones that name a row first.
func RowColumns(rows []any) []Column {
	seen := map[string]bool{}
	for _, row := range rows {
		m, _ := row.(map[string]any)
		for k, v := range m {
			if _, ok := get(k, m); ok && v != nil && plain(v) {
				seen[k] = true
			}
		}
	}
	keys := slices.Sorted(maps.Keys(seen))
	slices.SortStableFunc(keys, func(a, b string) int { return rank(a) - rank(b) })
	var out []Column
	for _, k := range keys[:min(len(keys), maxColumns)] {
		name, unit := TitleOf(k)
		out = append(out, Column{Label: name, Path: k, Unit: unit})
	}
	return out
}

func rank(key string) int {
	if at := slices.Index(firstColumns, strings.ToLower(key)); at >= 0 {
		return at
	}
	return len(firstColumns)
}

// Rows is the list a piece's path reads, for a table drafted without its columns.
func Rows(ctx context.Context, call Caller, pc Piece) []any {
	got, _ := get(pc.Path, ask(ctx, call, pc).body)
	rows, _ := items(got)
	return rows
}

// keepShown is the pieces of the keys in show, in that order: a piece is asked for by its key, its path or its title. A key that only the rows of a table have
// gives that table with the columns asked for, after the ones that name a row.
func keepShown(all []Piece, show []string) (kept []Piece, missing []string) {
	columns := map[string][]string{}
	for _, want := range show {
		at := slices.IndexFunc(all, func(p Piece) bool { return squashedEqual(want, lastPathKey(p.Path), p.Path, p.Title) })
		if at < 0 {
			at = slices.IndexFunc(all, func(p Piece) bool {
				return slices.ContainsFunc(p.Columns, func(c Column) bool { return rowNamed(want, p.Path, c.Path, c.Label) })
			})
			if at < 0 {
				missing = append(missing, cut(want, MaxTitleLen))
				continue
			}
			columns[all[at].Path] = append(columns[all[at].Path], want)
		}
		if !slices.ContainsFunc(kept, func(p Piece) bool { return p.Path == all[at].Path && p.Kind == all[at].Kind }) {
			kept = append(kept, all[at])
		}
	}
	for i, p := range kept {
		if want := columns[p.Path]; len(want) > 0 {
			kept[i].Columns = slices.DeleteFunc(slices.Clone(p.Columns), func(c Column) bool {
				return rank(c.Path) == len(firstColumns) && !slices.ContainsFunc(want, func(w string) bool { return rowNamed(w, p.Path, c.Path, c.Label) })
			})
		}
	}
	return kept, missing
}

// rowNamed says whether want names a key of a list's rows: the key, what it is called, or the key with its list before it ("items.size", "items[*].size").
func rowNamed(want, list, key, called string) bool {
	return squashedEqual(want, key, called, join(list, key), join(lastPathKey(list), key))
}

func squashedEqual(want string, names ...string) bool {
	return slices.ContainsFunc(names, func(n string) bool { return n != "" && squash(n) == squash(want) })
}

// squash is a name without case, spaces and signs: "CPU percent" is "cpu_percent".
func squash(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, s)
}

// keyUnits are the endings of a key that name its unit.
var keyUnits = map[string]string{"percent": "%", "pct": "%", "gb": "GB", "mb": "MB", "kmh": "km/h", "ms": "ms", "celsius": "°C"}

// upperWords are the words a title writes in capitals.
var upperWords = map[string]string{"cpu": "CPU", "gpu": "GPU", "ram": "RAM", "ip": "IP", "id": "ID", "url": "URL"}

// TitleOf is a readable title for a path, from its last key, and the unit that key's ending names: "disks.system.free_gb" is "System free" in GB.
func TitleOf(path string) (title, unit string) {
	keys := pathKeys(path)
	if len(keys) == 0 {
		return "Value", ""
	}
	last := keys[len(keys)-1]
	if last == "value" && len(keys) > 1 {
		keys = keys[:len(keys)-1]
		last = keys[len(keys)-1]
	}
	words := keyWords(last)
	if u, ok := keyUnits[words[len(words)-1]]; ok && len(words) > 1 {
		unit, words = u, words[:len(words)-1]
	}
	if len(keys) > 2 { // deep in the answer the last key alone says too little: which disk is free?
		words = append(keyWords(keys[len(keys)-2]), words...)
	}
	for i, w := range words {
		if up, ok := upperWords[w]; ok {
			words[i] = up
		}
	}
	text := []rune(strings.Join(words, " "))
	text[0] = unicode.ToUpper(text[0])
	return cut(string(text), MaxTitleLen), unit
}

// keyWords splits a key into lower-case words at signs and at capitals: "MovieCount" is movie, count. It never answers none.
func keyWords(key string) []string {
	var b strings.Builder
	var before rune
	for _, r := range key {
		switch {
		case !unicode.IsLetter(r) && !unicode.IsDigit(r):
			r = ' '
		case unicode.IsUpper(r) && unicode.IsLower(before):
			b.WriteByte(' ')
		}
		b.WriteRune(unicode.ToLower(r))
		before = r
	}
	if words := strings.Fields(b.String()); len(words) > 0 {
		return words
	}
	return []string{"value"}
}

// pathKeys is the keys of a path without its positions.
func pathKeys(path string) []string {
	var keys []string
	for part := range strings.SplitSeq(path, ".") {
		if k, _, _ := strings.Cut(part, "["); k != "" {
			keys = append(keys, k)
		}
	}
	return keys
}

func lastPathKey(path string) string {
	if keys := pathKeys(path); len(keys) > 0 {
		return keys[len(keys)-1]
	}
	return ""
}

// join adds a key to a path. A key the path grammar cannot write reads nothing back, and its value is left out (composer.reads).
func join(path, key string) string {
	if path == rootPath {
		return key
	}
	return path + "." + key
}
