package panels

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// Filling in what a drafted piece leaves out or writes short, from its tool's answer and only where the answer settles it (ADR-0172, ADR-0174).

// FillPath is the piece with its path written in full, where the answer keeps its data in an envelope the draft left out: "items" for "answer.items". Only
// objects are looked into, never the items of a list, and only a path that ends so in one place is taken.
func FillPath(ctx context.Context, call Caller, pc Piece) Piece {
	if pc.Path == "" || validPath(pc.Path) != nil {
		return pc
	}
	body := ask(ctx, call, pc).body
	if _, ok := get(pc.Path, body); ok {
		return pc
	}
	if found := endingIn(body, rootPath, pc.Path, 0); len(found) == 1 {
		pc.Path = found[0]
	}
	return pc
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

// FillKind gives a text or a status whose path reads a list the kind that can show one: a table of records, a list of plain values. note tells the model.
func FillKind(ctx context.Context, call Caller, pc Piece) (filled Piece, note string) {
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
