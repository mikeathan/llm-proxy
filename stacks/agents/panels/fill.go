package panels

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"llm-proxy-stacks/agents/pick"
)

// Filling in what a drafted piece leaves out or writes short, from its tool's answer and only where the answer settles it (ADR-0172, ADR-0174).

// FillPath is the piece with its path written in full, where the answer keeps its data in an envelope the draft left out: "items" for "answer.items". Only
// objects are looked into, never the items of a list, and only a path that ends so in one place is taken. A piece that shows rows and points at an object with
// one list in it means that list.
func FillPath(ctx context.Context, call Caller, pc Piece) Piece {
	pc.Path = pick.Writable(pc.Path)
	if pc.Path == "" {
		return pathOfColumns(ctx, call, pc)
	}
	if validPath(pc.Path) != nil {
		return pc
	}
	body := ask(ctx, call, pc).body
	if pc.Path = pick.Settle(pc.Path, body); pc.Path == "" {
		return pc
	}
	if ours, ok := pick.Foreign(pc.Path); ok && len(endingIn(body, rootPath, ours, 0)) == 1 {
		pc.Path = ours // "/items" for answer.items: another notation and no envelope
	}
	got, ok := get(pc.Path, body)
	if found := endingIn(body, rootPath, pc.Path, 0); !ok && len(found) == 1 {
		pc.Path = found[0]
		got, ok = get(pc.Path, body)
	}
	if lists := listsIn(got, pc.Path, 0); ok && pc.needsRows() && len(lists) == 1 {
		if _, reads := get(lists[0], body); reads {
			pc.Path = lists[0]
		}
	}
	return pc
}

// pathOfColumns gives a table that names its columns and no path the list that has them.
func pathOfColumns(ctx context.Context, call Caller, pc Piece) Piece {
	if pc.Kind == KindTable && len(pc.Columns) > 0 {
		pc.Path = listWithColumns(ask(ctx, call, pc).body, pc.Columns)
	}
	return pc
}

// listWithColumns is the path of the one list whose rows have every column, or "" where none or several do, or where the answer is itself a list.
func listWithColumns(body any, cols []Column) string {
	var found []string
	for _, path := range listsIn(body, rootPath, 0) {
		got, _ := get(path, body)
		rows, _ := items(got)
		lacks := func(c Column) bool { _, ok := rowKey(rows, c.Path, path); return !ok }
		if len(rows) > 0 && !slices.ContainsFunc(cols, lacks) {
			found = append(found, path)
		}
	}
	if len(found) != 1 {
		return rootPath
	}
	return found[0]
}

// OneValue is pc as the piece of the one plain value at its path, or whole when the answer has none there: a small model also writes the name of the tool or a
// list of topics where a path belongs, and the whole answer is then what it asked for.
func OneValue(ctx context.Context, call Caller, pc, whole Piece) Piece {
	pc = FillPath(ctx, call, pc)
	body := ask(ctx, call, pc).body
	got, ok := get(pc.Path, body)
	if !ok || got == nil || pc.Path == "" || !plain(got) {
		return whole
	}
	name, unit := TitleOf(pc.Path)
	pc.Kind, pc.Title = KindText, cmp.Or(pc.Title, name)
	if _, isNumber := got.(float64); isNumber {
		pc.Kind, pc.Unit = KindNumber, cmp.Or(pc.Unit, unit)
	}
	if pc.Time = pick.Settle(pc.Time, body); pc.Time != "" {
		if _, reads := get(pc.Time, body); !reads {
			pc.Time = ""
		}
	}
	return pc
}

// needsRows says a piece can only be drawn from a list.
func (pc Piece) needsRows() bool { return pc.ShowsRows() || pc.Total != "" }

// listsIn is the path of every list inside the objects of v, which is at at. The items of a list are not looked into.
func listsIn(v any, at string, depth int) []string {
	m, isObject := v.(map[string]any)
	if !isObject || depth >= composeDepth {
		return nil
	}
	var out []string
	for _, k := range slices.Sorted(maps.Keys(m)) {
		if _, isList := items(m[k]); isList {
			out = append(out, join(at, k))
			continue
		}
		out = append(out, listsIn(m[k], join(at, k), depth+1)...)
	}
	return out
}

// maxListsNamed bounds the lists of an answer a refusal names.
const maxListsNamed = 4

// whereRows names the lists there are to a piece that needs one and points at something else, or is "".
func whereRows(pc Piece, body any) string {
	if got, _ := get(pc.Path, body); !pc.needsRows() || got == nil && pc.Path == "" {
		return ""
	} else if _, isList := items(got); isList {
		return ""
	}
	lists := slices.DeleteFunc(listsIn(body, rootPath, 0), func(p string) bool { _, reads := get(p, body); return !reads })
	if len(lists) == 0 {
		return ""
	}
	for i := range lists {
		lists[i] = quotePath(lists[i])
	}
	return "; the answer has a list at " + strings.Join(lists[:min(len(lists), maxListsNamed)], ", ")
}

// FillParts is the piece with the paths into its rows as a row has them: "items[0].name", "answer.items.name" and "1.name" are the name of each of the items. Only
// a path no row holds is changed, and only to a key that the rows have.
func FillParts(ctx context.Context, call Caller, pc Piece) Piece {
	rows := Rows(ctx, call, pc)
	if len(rows) == 0 || !pc.ShowsRows() {
		return pc
	}
	for _, path := range []*string{&pc.Label, &pc.Value, &pc.X} {
		*path = rowPart(rows, *path, pc.Path)
	}
	pc.Columns = slices.Clone(pc.Columns)
	for i := range pc.Columns {
		pc.Columns[i].Path = rowPart(rows, pc.Columns[i].Path, pc.Path)
	}
	return pc
}

func rowPart(rows []any, want, list string) string {
	if key, ok := rowKey(rows, want, list); ok {
		return key
	}
	if key, ok := rowKey(rows, insideRow(want, list), list); ok {
		return key
	}
	if ours, ok := pick.Foreign(want); ok {
		return rowPart(rows, ours, list)
	}
	return want
}

// Wanted is the names of the values a drafted piece asks for: what a panel built from the whole answer has to hold to be what was drafted. ranked says that it
// asks for a rank too, which is an order and no value. A value inside another is named by its whole path: "artist.name" is not the name of the film.
func (pc Piece) Wanted() (names []string, ranked bool) {
	add := func(label, path string) {
		name := path
		if ours, ok := pick.Foreign(path); ok {
			name = ours
		}
		if inside := insideRow(name, pc.Path); inside != "" {
			name = inside
		}
		switch {
		case slices.Contains(rankNames, squash(label)) || slices.Contains(rankNames, squash(name)):
			ranked = true
		case name != "":
			names = append(names, name)
		}
	}
	for _, c := range pc.Columns {
		add(c.Label, c.Path)
	}
	if pc.ShowsRows() {
		add("", pc.X)
		add("", pc.Label)
		add("", pc.Value)
		return names, ranked
	}
	add("", pc.Path)
	return names, ranked
}

// rowIndex is the place of one row at the start of a path: "[0].", "[*]." or "1.".
var rowIndex = regexp.MustCompile(`^(?:\[(?:\d+|\*)\]|\d+)\.`)

// insideRow is a path without the list it goes through and the place of the row in it, or "" when it does not begin with those.
func insideRow(path, list string) string {
	for _, own := range []string{list, lastPathKey(list), ""} {
		rest, begins := strings.CutPrefix(path, own)
		if at := rowIndex.FindString(rest); begins && at != "" {
			return rest[len(at):]
		}
	}
	return ""
}

// CountOf is the number piece that counts the rows of a piece that shows a list.
func CountOf(pc Piece) Piece {
	name, _ := TitleOf(lastPathKey(pc.Path))
	return Piece{Kind: KindNumber, Title: cut(totalTitles[TotalCount]+" "+inSentence(cmp.Or(name, "rows")), MaxTitleLen), Tool: pc.Tool, Args: pc.Args, Path: pc.Path, Total: TotalCount}
}

// endingIn is every path that is path inside an object of v.
func endingIn(v any, at, path string, depth int) []string {
	m, isObject := v.(map[string]any)
	if !isObject || depth >= composeDepth {
		return nil
	}
	var out []string
	for _, k := range slices.Sorted(maps.Keys(m)) {
		if _, inside := m[k].(map[string]any); !inside {
			continue
		}
		if _, ok := get(path, m[k]); ok {
			out = append(out, join(join(at, k), path))
		}
		out = append(out, endingIn(m[k], join(at, k), path, depth+1)...)
	}
	return out
}

// FillColumns gives a table drafted without columns the keys its rows have; problem is why there are none, or "".
func FillColumns(ctx context.Context, call Caller, pc Piece) (filled Piece, problem string) {
	a := ask(ctx, call, pc)
	if a.problem != "" {
		return pc, a.problem
	}
	got, ok := get(pc.Path, a.body)
	if !ok {
		problem = "the answer has nothing at " + quotePath(pc.Path)
		if m, isObject := a.body.(map[string]any); isObject {
			keys := slices.Sorted(maps.Keys(m))
			problem += "; it has: " + cut(strings.Join(keys[:min(len(keys), maxKeysNamed)], ", "), maxExcerptRunes)
		}
		return pc, problem
	}
	rows, isList := items(got)
	if !isList {
		return pc, "the answer at " + quotePath(pc.Path) + " is not a list"
	}
	if len(rows) == 0 {
		return pc, "the list at " + quotePath(pc.Path) + " is empty now, so its columns must be named"
	}
	if pc.Columns = RowColumns(rows); len(pc.Columns) == 0 {
		return pc, "the rows at " + quotePath(pc.Path) + " have no keys to make columns of: use a list"
	}
	return pc, ""
}

// FillChart gives a chart drafted without the value of its points the one it can mean: its only column, or the only number of its rows. problem says what to
// write when there are several.
func FillChart(ctx context.Context, call Caller, pc Piece) (filled Piece, problem string) {
	if pc.Value != "" {
		pc.Columns = nil
		return pc, ""
	}
	if len(pc.Columns) == 1 {
		pc.Value, pc.Columns = pc.Columns[0].Path, nil
		return pc, ""
	}
	numbers := slices.DeleteFunc(numberKeys(Rows(ctx, call, pc)), func(k string) bool { return k == pc.X || k == "" })
	if len(numbers) == 1 {
		pc.Value, pc.Columns = numbers[0], nil
		return pc, ""
	}
	problem = `a chart draws one value of each row: name it in "value", not in columns`
	if len(numbers) > 0 {
		problem += "; its rows have numbers at " + cut(strings.Join(numbers, ", "), maxExcerptRunes) + " (a chart for each)"
	}
	return pc, problem
}

// FillRank settles what a drafted piece names loosely in its sort and its total: the key of the rows its words mean, where only one does, and the unit that key
// names. "items[*].size" with a total is the size of each of the items. What it cannot settle stays as written, and the draft's check names the keys there are.
func FillRank(ctx context.Context, call Caller, pc Piece) Piece {
	if at := strings.LastIndex(pc.Path, "[*]."); pc.Total != "" && pc.Value == "" && at >= 0 {
		pc.Path, pc.Value = pc.Path[:at], pc.Path[at+len("[*]."):]
	}
	rows := Rows(ctx, call, pc)
	want, down := pc.sorting()
	if key, ok := rowKey(rows, want, pc.Path); ok {
		pc.Sort = sortBy(key, down)
	}
	if pc.Total == "" || pc.Total == TotalCount {
		return pc
	}
	if key, ok := rowKey(rows, pc.Value, pc.Path); ok {
		pc.Value = key
	}
	if _, unit := TitleOf(pc.Value); pc.Unit == "" {
		pc.Unit = unit
	}
	return pc
}

// FillKind gives a text or a status whose path reads a list the kind that can show one: a table of records, a list of plain values. A list of records with no
// label is a table too: it would draw each record as its own JSON. note tells the model.
func FillKind(ctx context.Context, call Caller, pc Piece) (filled Piece, note string) {
	if pc.Kind == KindList && pc.Label == "" {
		return listAsTable(ctx, call, pc)
	}
	if pc.Kind != KindText && pc.Kind != KindStatus || pc.Path == "" {
		return pc, ""
	}
	rows := Rows(ctx, call, pc)
	if len(rows) == 0 {
		return pc, ""
	}
	// What stands in label, value and columns was written for one text, and says nothing of the rows.
	filled = Piece{Kind: KindList, Title: pc.Title, Tool: pc.Tool, Args: pc.Args, Path: pc.Path, Unit: pc.Unit, Time: pc.Time, Sort: pc.Sort, Top: pc.Top}
	if filled.Columns = RowColumns(rows); len(filled.Columns) > 0 {
		filled.Kind = KindTable
	} else if !plain(rows[0]) {
		return pc, ""
	}
	return filled, fmt.Sprintf(" %q is a list in the answer, so it is shown as a %s.", cut(pc.Title, MaxTitleLen), filled.Kind)
}

func listAsTable(ctx context.Context, call Caller, pc Piece) (filled Piece, note string) {
	columns := RowColumns(Rows(ctx, call, pc))
	if len(columns) == 0 {
		return pc, ""
	}
	if len(pc.Columns) == 0 {
		pc.Columns = columns
	}
	pc.Kind, pc.Value = KindTable, ""
	return pc, fmt.Sprintf(" The rows of %q are records, so it is shown as a table.", cut(pc.Title, MaxTitleLen))
}

// FillEnd settles which end of the order a top keeps. A drafted sort with a top must say it: "sort by play_count, top 5" was written for the five most played
// and gives the five least. A saved piece has the one form, with "-" for the largest first.
func FillEnd(pc Piece) (filled Piece, problem string) {
	pc.Sort = strings.TrimSpace(pc.Sort)
	path, up := strings.CutPrefix(pc.Sort, "+")
	switch {
	case up:
		pc.Sort = path
	case pc.Top > 0 && path != "" && !strings.HasPrefix(path, "-"):
		name := cut(path, MaxTitleLen)
		return pc, fmt.Sprintf(`top needs to know which end to keep: write sort as "-%s" for the largest first or "+%s" for the smallest`, name, name)
	}
	return pc, ""
}

// rankNames are what a column that only numbers the rows is called.
var rankNames = []string{"rank", "ranking", "position", "place", "index"}

// howRanked tells a draft that asks its rows for their rank, when they have none, how a ranking is made; "" for any other name.
func howRanked(name string, rows []any) string {
	if !slices.Contains(rankNames, squash(name)) {
		return ""
	}
	example := "key"
	if numbers := numberKeys(rows); len(numbers) > 0 && numbers[0] != "" {
		example = numbers[0]
	}
	return fmt.Sprintf(`; a rank is the order of the rows, not a value in them: write sort as the value that ranks them ("-%s" for the largest first) with top, and leave the rank out`, example)
}

// DropRank leaves out a column that asks for the place of each row in a sorted table, when no row has such a value: the order of the rows shows it.
func DropRank(ctx context.Context, call Caller, pc Piece) (filled Piece, note string) {
	if pc.Kind != KindTable || pc.Sort == "" {
		return pc, ""
	}
	rows := Rows(ctx, call, pc)
	if len(rows) == 0 {
		return pc, "" // nothing was seen, so nothing is known of its rows
	}
	kept := slices.DeleteFunc(slices.Clone(pc.Columns), func(c Column) bool {
		held := slices.ContainsFunc(rows, func(row any) bool { _, ok := get(c.Path, row); return ok })
		return !held && slices.Contains(rankNames, squash(c.Label))
	})
	if len(kept) == 0 || len(kept) == len(pc.Columns) {
		return pc, ""
	}
	pc.Columns = kept
	return pc, " No row has a rank, so that column is left out: the rows are in order."
}
