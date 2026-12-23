package panels

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode"
)

// Building a ranking or a total from an answer (ADR-0174). The model names a key of the rows the way it read it; which list has it, and its path, are found
// here. Where a name could mean two things, or none, nothing is chosen: the refusal lists what there is.

func (r Recipe) ranks() bool { return r.Sort != "" || r.Top != 0 || r.Total != "" }

// ranking is one list of an answer: the piece that shows it and its rows.
type ranking struct {
	piece Piece
	rows  []any
}

func (r Recipe) composeRanked(a answer) Built {
	if fault := rankFault(r.Top, r.Total); fault != "" {
		return Built{Problem: fault}
	}
	c := composer{piece: r.Piece, body: a.body, skip: r.Skip, ranking: true}
	c.walk(a.body, rootPath, 0)
	lists := make([]ranking, 0, len(c.lists))
	for _, pc := range c.lists {
		got, _ := get(pc.Path, a.body)
		rows, _ := items(got)
		lists = append(lists, ranking{pc, rows})
	}
	if len(lists) == 0 {
		return Built{Problem: "its answer has no list with rows, so there is nothing to sort, cut or total"}
	}
	if r.Total == "" {
		return r.rankedLists(lists)
	}
	totals := r.totals(lists)
	if totals.Problem != "" || r.Sort == "" && r.Top == 0 {
		return totals
	}
	if r.Piece.Kind == KindNumber {
		return r.ofFirst(totals, lists)
	}
	out := r.rankedLists(lists)
	if out.Problem != "" {
		return out
	}
	pieces := append(out.Pieces, totals.Pieces...)
	out.Pieces, out.Missing, out.Notes = pieces[:min(len(pieces), MaxPieces)], totals.Missing, totals.Notes
	if r.Top > 0 {
		out.Notes = append(out.Notes, fmt.Sprintf("The total is of all the rows, not only the first %d.", r.Top))
	}
	return out
}

// ofFirst is the totals of a number piece with a sort and a top of its own: of those rows only, and the title says so.
func (r Recipe) ofFirst(totals Built, lists []ranking) Built {
	want, down := Piece{Sort: r.Sort}.sorting()
	for i := range totals.Pieces {
		pc := &totals.Pieces[i]
		at := slices.IndexFunc(lists, func(l ranking) bool { return l.piece.Path == pc.Path })
		key, ok := rowKey(lists[at].rows, want, pc.Path)
		if want != "" && !ok {
			return Built{Problem: lacksKey(want, lists)}
		}
		if ok {
			pc.Sort = sortBy(key, down)
		}
		if pc.Top = r.Top; pc.Top > 0 {
			pc.Title = cut(fmt.Sprintf("%s, first %d", pc.Title, pc.Top), MaxTitleLen)
		}
	}
	return totals
}

func lacksKey(want string, lists []ranking) string {
	var rows []any
	for _, l := range lists {
		rows = append(rows, l.rows...)
	}
	return fmt.Sprintf("no list of its answer has %q in its rows; they have: %s%s", cut(want, MaxTitleLen), keysOf(lists), howRanked(want, rows))
}

// rankedLists is every list that has the key to sort by, in order and cut; with no key, every list is only cut.
func (r Recipe) rankedLists(lists []ranking) Built {
	want, down := Piece{Sort: r.Sort}.sorting()
	var pieces []Piece
	for _, l := range lists {
		pc := l.piece
		pc.Top = r.Top
		if want != "" {
			key, ok := rowKey(l.rows, want, l.piece.Path)
			if !ok {
				continue
			}
			pc.Sort = sortBy(key, down)
			pc.Columns = withColumn(pc.Columns, key)
		}
		pieces = append(pieces, pc)
	}
	if len(pieces) == 0 {
		return Built{Problem: lacksKey(want, lists)}
	}
	out := Built{Have: haveOf(lists)}
	if len(r.Show) > 0 {
		pieces, out.Missing = keepShown(pieces, r.Show)
	}
	out.Pieces = pieces[:min(len(pieces), maxComposedTables)]
	return out
}

// withColumn is the columns with one for key, in place of the last when a table has no room for more.
func withColumn(cols []Column, key string) []Column {
	if len(cols) == 0 || slices.ContainsFunc(cols, func(c Column) bool { return c.Path == key }) {
		return cols
	}
	name, unit := TitleOf(key)
	return append(slices.Clone(cols[:min(len(cols), maxColumns-1)]), Column{Label: name, Path: key, Unit: unit})
}

// totals is one number for each value of the rows that is named in show, or for the only one there is.
func (r Recipe) totals(lists []ranking) Built {
	if r.Total == TotalCount {
		return r.counts(lists)
	}
	out := Built{Have: haveOf(lists)}
	named := false
	for _, want := range r.Show {
		pieces, known := r.totalsOf(lists, want)
		switch {
		case !known:
			out.Missing = append(out.Missing, cut(want, MaxTitleLen))
		case len(pieces) == 0 && !slices.ContainsFunc(lists, func(l ranking) bool { return l.called(want) }):
			out.Notes = append(out.Notes, fmt.Sprintf("No total of %s: it holds no numbers.", cut(want, MaxTitleLen)))
		}
		named = named || len(pieces) > 0
		out.Pieces = append(out.Pieces, pieces...)
	}
	if named {
		return out
	}
	only := r.onlyTotal(lists)
	only.Have, only.Missing = out.Have, out.Missing
	return only
}

// onlyTotal is the total of the one number the rows have, when show leaves that open; else the refusal that names the numbers there are.
func (r Recipe) onlyTotal(lists []ranking) Built {
	open := r.namesAList(lists)
	if open {
		lists = r.shownLists(lists)
	}
	var pieces []Piece
	var names []string
	for _, l := range lists {
		for _, key := range numberKeys(l.rows) {
			pieces = append(pieces, r.total(l, key))
			names = append(names, cmp.Or(key, lastPathKey(l.piece.Path)))
		}
	}
	has := cut(strings.Join(names, ", "), maxExcerptRunes)
	switch {
	case len(pieces) == 0:
		return Built{Problem: "no row of its answer has a number to total; they have: " + keysOf(lists)}
	case !open:
		return Built{Problem: fmt.Sprintf("its rows have no number called %q; they have numbers at: %s", cut(strings.Join(r.Show, ", "), MaxTitleLen), has)}
	case len(pieces) > 1:
		return Built{Problem: "say in show which value to total; its rows have numbers at: " + has}
	}
	return Built{Pieces: pieces}
}

// totalsOf is the total of the key want names, one for each list whose rows have numbers there, called by its list when there are two. known says whether the
// answer has the name at all.
func (r Recipe) totalsOf(lists []ranking, want string) (pieces []Piece, known bool) {
	var from []string
	for _, l := range lists {
		key, ok := rowKey(l.rows, want, l.piece.Path)
		known = known || ok || l.called(want)
		if ok && len(numbersAt(key, l.rows)) > 0 {
			pieces = append(pieces, r.total(l, key))
			from = append(from, inSentence(l.piece.Title))
		}
	}
	for i := range pieces {
		if len(pieces) > 1 {
			head := totalTitles[r.Total] + " "
			pieces[i].Title = cut(head+from[i]+" "+strings.TrimPrefix(pieces[i].Title, head), MaxTitleLen)
		}
	}
	return pieces, known
}

// counts is how many rows a list has: the lists named in show, by their own name or a key of their rows, or the only list.
func (r Recipe) counts(lists []ranking) Built {
	picked := r.shownLists(lists)
	names := make([]string, 0, len(lists))
	for _, l := range lists {
		names = append(names, cmp.Or(lastPathKey(l.piece.Path), l.piece.Title))
	}
	has := cut(strings.Join(names, ", "), maxExcerptRunes)
	switch {
	case len(r.Show) > 0 && len(picked) == 0:
		return Built{Problem: fmt.Sprintf("its answer has no list called %q; it has: %s", cut(strings.Join(r.Show, ", "), MaxTitleLen), has)}
	case len(r.Show) == 0 && len(lists) > 1:
		return Built{Problem: "say in show which list to count; its answer has: " + has}
	}
	var out Built
	for _, l := range picked {
		out.Pieces = append(out.Pieces, r.total(l, ""))
	}
	return out
}

// namesAList says whether show leaves the value to total open: it is empty, or it names a list and not a value.
func (r Recipe) namesAList(lists []ranking) bool {
	return len(r.Show) == 0 || slices.ContainsFunc(lists, func(l ranking) bool { return slices.ContainsFunc(r.Show, l.called) })
}

// shownLists is the lists named in show, by their own name or a key of their rows; all of them without a show.
func (r Recipe) shownLists(lists []ranking) []ranking {
	if len(r.Show) == 0 {
		return lists
	}
	var out []ranking
	for _, l := range lists {
		if slices.ContainsFunc(r.Show, func(want string) bool { _, ok := rowKey(l.rows, want, l.piece.Path); return ok || l.called(want) }) {
			out = append(out, l)
		}
	}
	return out
}

func (l ranking) called(name string) bool {
	return squashedEqual(name, lastPathKey(l.piece.Path), l.piece.Path, l.piece.Title)
}

// totalTitles start the title of a total.
var totalTitles = map[Total]string{TotalSum: "Total", TotalAvg: "Average", TotalMin: "Smallest", TotalMax: "Largest", TotalCount: "Number of"}

// total is the number piece of one value of a list's rows.
func (r Recipe) total(l ranking, key string) Piece {
	name, unit := l.piece.Title, l.piece.Unit
	if key != "" && r.Total != TotalCount {
		name, unit = TitleOf(key)
	}
	if r.Total == TotalCount {
		unit = ""
	}
	return Piece{Kind: KindNumber, Title: cut(totalTitles[r.Total]+" "+inSentence(name), MaxTitleLen), Tool: l.piece.Tool, Args: l.piece.Args, Path: l.piece.Path, Value: key, Unit: unit, Total: r.Total}
}

// inSentence is a title as it reads after another word: "Play count" is "play count", "CPU" stays.
func inSentence(title string) string {
	r := []rune(title)
	if len(r) > 1 && !unicode.IsUpper(r[1]) {
		r[0] = unicode.ToLower(r[0])
	}
	return string(r)
}

// rowKey is the path in the rows that want names: itself where a row has something there, or else the one key that reads the same without case
// and signs, alone or after the path of its list.
func rowKey(rows []any, want, list string) (string, bool) {
	if want == "" {
		return "", false
	}
	if slices.ContainsFunc(rows, func(row any) bool { _, ok := rowValue(want, row); return ok }) {
		return want, true
	}
	var same []string
	for _, k := range rowNames(rows) {
		if name, _ := TitleOf(k); rowNamed(want, list, k, name) {
			same = append(same, k)
		}
	}
	if len(same) != 1 {
		return "", false
	}
	return same[0], true
}

// rowNames is the keys of the rows that hold one plain value, sorted.
func rowNames(rows []any) []string {
	seen := map[string]bool{}
	for _, row := range rows {
		m, _ := row.(map[string]any)
		for k, v := range m {
			if _, reads := get(k, m); reads && v != nil && plain(v) {
				seen[k] = true
			}
		}
	}
	return slices.Sorted(maps.Keys(seen))
}

// numberKeys is the keys of the rows that hold a number, or "" for rows that are numbers themselves.
func numberKeys(rows []any) []string {
	if len(numbersAt("value", rows)) > 0 && plain(rows[0]) {
		return []string{""}
	}
	return slices.DeleteFunc(rowNames(rows), func(k string) bool { return len(numbersAt(k, rows)) == 0 })
}

// keysOf names the keys each list's rows have, the tool's own words.
func keysOf(lists []ranking) string {
	parts := make([]string, 0, len(lists))
	for _, l := range lists {
		names := rowNames(l.rows)
		keys := strings.Join(names[:min(len(names), maxKeysNamed)], ", ")
		if keys == "" {
			keys = "plain values, called value"
		}
		if at := lastPathKey(l.piece.Path); at != "" && len(lists) > 1 {
			keys = at + ": " + keys
		}
		parts = append(parts, keys)
	}
	return cut(strings.Join(parts, "; "), maxExcerptRunes)
}

func haveOf(lists []ranking) []string {
	var out []string
	for _, l := range lists {
		out = append(append(out, lastPathKey(l.piece.Path)), rowNames(l.rows)...)
	}
	slices.Sort(out)
	return slices.DeleteFunc(slices.Compact(out), func(s string) bool { return s == "" })
}

// sortBy is the sort of a key, the largest first when down.
func sortBy(key string, down bool) string {
	if down {
		return "-" + key
	}
	return key
}
