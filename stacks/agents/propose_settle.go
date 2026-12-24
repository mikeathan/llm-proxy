package agents

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"llm-proxy-stacks/agents/panels"
	"llm-proxy-stacks/agents/sources"
	"llm-proxy-stacks/sdk"
)

// A small model fills in every argument it is shown (ADR-0177): a "Refresh" button on a panel that refreshes itself, "-key" for a key to sort by. What it asked for
// is still plain, so what cannot mean anything is left out and said, before the draft is checked. What could mean something else is refused as before.

// settleDraft takes out of a draft, in place, what the arguments themselves show to be empty words. raw is the call as it was written, where a tool may be named
// in a place no panel has. note tells the model what was left out.
func (s *Stack) settleDraft(ctx context.Context, d *draftPanel, raw json.RawMessage, t *toolsState, set settings) (note string) {
	data := panelData(t, set)
	names, acts := readable(data, set.MCPServers), actable(data)
	reads := func(tool string) bool { return names[tool] && !acts[tool] }
	if d.Tool == "" && !d.unread && !slices.ContainsFunc(d.Pieces, func(pc panels.Piece) bool { return pc.Tool != "" }) {
		if only, ok := onlyRead(raw, reads, set); ok {
			d.Tool = only.Tool
			if panels.NoArgs(d.Args) {
				d.Args = only.Args
			}
		}
	}
	readPieceShows(d, raw)
	return dropDraftingPieces(d) + toolsByArgs(d, data, names, set) + dropReadButtons(d, reads, set) + s.showBareNames(ctx, d, data, set) + s.dropUnknownArgs(ctx, d, data, set) + showChart(d) + sumNotCount(d) + s.dropPlaceholders(ctx, d, names, set) + s.sortOfTitle(ctx, d, names, set) + endOfTitle(d)
}

// readPieceShows takes the "show" that a model writes in a piece instead of beside the tool. It was ignored, and a piece for the rain chance showed all of the weather
// (LFM2.5 24B, 2026-12-24). No saved panel has it.
func readPieceShows(d *draftPanel, raw json.RawMessage) {
	var written struct {
		Pieces []struct {
			Title string   `json:"title"`
			Show  []string `json:"show"`
		} `json:"pieces"`
	}
	if json.Unmarshal(raw, &written) != nil {
		return
	}
	d.shows = map[string][]string{}
	for _, pc := range written.Pieces {
		if title := strings.TrimSpace(pc.Title); title != "" && len(pc.Show) > 0 {
			d.shows[title] = pc.Show
		}
	}
}

// draftingTools make drafts and read nothing.
var draftingTools = []string{ProposePanelTool, ProposeBoardTool, ProposeScriptTool, ProposeWidgetTool}

// dropDraftingPieces leaves out the pieces that name a drafting tool as what they read, where others remain: a model writes one for a value that it found nowhere. The card
// and the model are told what is missing.
func dropDraftingPieces(d *draftPanel) (note string) {
	d.leftOut = nil
	drafts := func(tool string) bool { return slices.Contains(draftingTools, strings.TrimSpace(tool)) }
	kept := make([]panels.Piece, 0, len(d.Pieces))
	for _, pc := range d.Pieces {
		if drafts(pc.Tool) {
			d.leftOut = append(d.leftOut, stacksdk.CleanText(cmp.Or(pc.Title, "one reading"), 60))
			continue
		}
		kept = append(kept, pc)
	}
	if len(kept) == 0 || slices.ContainsFunc(kept, func(pc panels.Piece) bool { return strings.TrimSpace(pc.Tool) == "" }) {
		d.leftOut = nil
		return ""
	}
	if d.Pieces = kept; drafts(d.Tool) {
		d.Tool = ""
	}
	if len(d.leftOut) == 0 {
		return ""
	}
	return " " + leftOutNote(d.leftOut) + " Its piece named a tool that makes drafts and reads nothing. Tell the owner that it is missing."
}

// leftOutNote is the card's word on them, or "".
func leftOutNote(titles []string) string {
	if len(titles) == 0 {
		return ""
	}
	return "Not in this panel, because no reading was found here: “" + strings.Join(titles, "”, “") + "”."
}

// sumNotCount adds up the values that a number reads one of from every row ("answer.libraries[*].size_gb"). A number over a list says how many it has, so "Total size (GB)" was
// "5 GB" for five libraries (LFM2.5 24B, 2026-12-24). A unit that adds up says that no count is meant.
func sumNotCount(d *draftPanel) (note string) {
	d.Pieces = slices.Clone(d.Pieces)
	for i, pc := range d.Pieces {
		rows, key, each := strings.Cut(strings.ReplaceAll(pc.Path, "[].", "[*]."), "[*].")
		if pc.Kind != panels.KindNumber || pc.Total != "" || !each || strings.Contains(key, "[*]") || !slices.Contains(addsUp, pc.Unit) {
			continue
		}
		d.Pieces[i].Path, d.Pieces[i].Value, d.Pieces[i].Total = rows, key, panels.TotalSum
		note += fmt.Sprintf(" %q is the sum of %s over all rows.", stacksdk.CleanText(pc.Title, panels.MaxTitleLen), stacksdk.CleanText(key, 60))
	}
	return note
}

// dropUnknownArgs leaves out the arguments that a core read or a source does not have. They were ignored without a word, so a panel "with only the temperature"
// (args {"readings": [{"path": "temperature"}]}, LFM2.5 24B) showed everything while the model said that it did not. The values of the answer that are named in
// them are what the panel is to show.
func (s *Stack) dropUnknownArgs(ctx context.Context, d *draftPanel, data []stacksdk.DynamicTool, set settings) (note string) {
	named := []panels.Piece{{Tool: strings.TrimSpace(d.Tool), Args: d.Args}}
	nameSources(named, set)
	tool := named[0].Tool
	at := slices.IndexFunc(data, func(tl stacksdk.DynamicTool) bool { return tl.Name == tool })
	ours := isCoreRead(tool) || strings.HasPrefix(tool, sources.ToolPrefix)
	if at < 0 || !ours || panelsOnly(set)[tool] {
		return ""
	}
	kept, unknown, words := knownArgs(data[at].Schema, named[0].Args)
	if len(unknown) == 0 {
		return ""
	}
	d.Args = kept
	note = fmt.Sprintf(" Left out of args, which %s does not have: %s.", tool, stacksdk.CleanText(strings.Join(unknown, ", "), 200))
	if len(words) == 0 || len(d.Show) > 0 || len(d.Pieces) > 0 || d.unread {
		return note
	}
	text, read := s.answerOf(ctx, panels.Piece{Tool: tool, Args: kept})
	words = slices.DeleteFunc(words, func(w string) bool { return !strings.Contains(text, `"`+w+`"`) })
	if !read || len(words) == 0 {
		return note
	}
	d.Show = words
	return note + fmt.Sprintf(" The panel shows only what they named: %s.", strings.Join(words, ", "))
}

// showBareNames takes pieces that are only names of values deeper in one answer of ours ({"tool":"weather","path":"temperature"}, LFM2.5 24B) as the simple form's
// "show" of those names. They were refused with the right paths, and the next draft showed everything.
func (s *Stack) showBareNames(ctx context.Context, d *draftPanel, data []stacksdk.DynamicTool, set settings) (note string) {
	own, show, ok := bareNames(d, set)
	ours := isCoreRead(own.Tool) || strings.HasPrefix(own.Tool, sources.ToolPrefix)
	if !ok || !ours || panelsOnly(set)[own.Tool] || !slices.ContainsFunc(data, func(tl stacksdk.DynamicTool) bool { return tl.Name == own.Tool }) {
		return ""
	}
	text, read := s.answerOf(ctx, own)
	var answer map[string]any
	if !read || json.Unmarshal([]byte(text), &answer) != nil || slices.ContainsFunc(show, func(name string) bool {
		_, atRoot := answer[name]
		return atRoot || !strings.Contains(text, `"`+name+`"`)
	}) {
		return ""
	}
	d.Tool, d.Args, d.Show, d.Pieces = own.Tool, own.Args, show, nil
	return fmt.Sprintf(" The pieces were read as show: %s.", strings.Join(show, ", "))
}

// bareNames is the one call that every piece of a draft reads and the value each names, where a piece says no more than that.
func bareNames(d *draftPanel, set settings) (own panels.Piece, show []string, ok bool) {
	if d.unread || len(d.Pieces) == 0 || len(d.Choices) > 0 || d.Top != 0 || d.Total != "" {
		return own, nil, false
	}
	named := append([]panels.Piece{{Tool: strings.TrimSpace(d.Tool), Args: d.Args}}, d.Pieces...)
	nameSources(named, set)
	for _, pc := range named {
		own.Tool = cmp.Or(own.Tool, pc.Tool)
		if panels.NoArgs(own.Args) {
			own.Args = pc.Args
		}
	}
	for _, pc := range named[1:] {
		if !namesValueOf(pc, own) {
			return own, nil, false
		}
		if !slices.Contains(show, pc.Path) {
			show = append(show, pc.Path)
		}
	}
	return own, show, !slices.ContainsFunc(d.Show, func(name string) bool { return !slices.Contains(show, name) && !slices.Contains(pieceKinds, name) })
}

// pieceKinds are what a small model writes in show in place of names: they name no value.
var pieceKinds = []string{"number", "status", "text", "list", "table", "chart"}

// showChart shows the chart alone where the title is of it: a "Temperature chart" of the weather had six more pieces.
func showChart(d *draftPanel) (note string) {
	plain := !slices.ContainsFunc(d.Show, func(name string) bool { return name != "temperature" && !slices.Contains(pieceKinds, name) })
	if d.Tool != coreWeatherTool || len(d.Pieces) > 0 || d.unread || !plain || !asksForChart(wordsOf(d.Title)) {
		return ""
	}
	d.Show = []string{weatherChart}
	return " The panel shows the temperature chart alone, as its title says."
}

// readingsAsPieces takes "readings" at the top of a draft for what a panel calls them: pieces, or the names in show. They were ignored without a word
// (conv_g4_5817_1 and conv_g7_1312_1 of 2026-12-23, LFM2.5 24B), and the panel showed everything.
func readingsAsPieces(args json.RawMessage) json.RawMessage {
	var call map[string]json.RawMessage
	if json.Unmarshal(args, &call) != nil || call["readings"] == nil || call["pieces"] != nil {
		return args
	}
	var names []string
	switch isNames := json.Unmarshal(call["readings"], &names) == nil; {
	case !isNames:
		call["pieces"] = call["readings"]
	case call["show"] == nil:
		call["show"] = call["readings"]
	}
	delete(call, "readings")
	out, err := json.Marshal(call)
	if err != nil {
		return args
	}
	return out
}

// namesValueOf says whether a piece is one value of a call, given by its bare name.
func namesValueOf(pc, own panels.Piece) bool {
	sameCall := (pc.Tool == "" || pc.Tool == own.Tool) && (panels.NoArgs(pc.Args) || string(pc.Args) == string(own.Args))
	single := pc.Kind == panels.KindNumber || pc.Kind == panels.KindText
	return sameCall && single && pc.Total == "" && pc.Path != "" && !strings.ContainsAny(pc.Path, `.[]"\ `)
}

// knownArgs is the arguments that a schema has, the names of the others and every text in those.
func knownArgs(schema, args json.RawMessage) (kept json.RawMessage, unknown, words []string) {
	var has struct {
		Properties map[string]any `json:"properties"`
	}
	var given map[string]any
	if json.Unmarshal(schema, &has) != nil || json.Unmarshal(args, &given) != nil {
		return args, nil, nil
	}
	for _, key := range slices.Sorted(maps.Keys(given)) {
		if _, ok := has.Properties[key]; !ok {
			unknown, words = append(unknown, key), leafWords(given[key], words)
			delete(given, key)
		}
	}
	kept, err := json.Marshal(given)
	if err != nil {
		return args, nil, nil
	}
	return kept, unknown, words
}

// maxLeafWords bounds the values taken from arguments that a tool does not have.
const maxLeafWords = 12

// leafWords adds every text under v, each once.
func leafWords(v any, words []string) []string {
	switch t := v.(type) {
	case string:
		if t = strings.TrimSpace(t); t != "" && !strings.ContainsAny(t, "\"\\") && len(words) < maxLeafWords && !slices.Contains(words, t) {
			words = append(words, t)
		}
	case []any:
		for _, inner := range t {
			words = leafWords(inner, words)
		}
	case map[string]any:
		for _, key := range slices.Sorted(maps.Keys(t)) {
			words = leafWords(t[key], words)
		}
	}
	return words
}

// onlyRead is the one tool that a call names under any "tool", when every one it names is that tool and it only reads. A tool of an MCP server may act, and a
// panel calls its tool by itself, so one that was named for a button is never taken for the panel's own.
func onlyRead(raw json.RawMessage, reads func(string) bool, set settings) (only panels.Piece, ok bool) {
	var call any
	if json.Unmarshal(raw, &call) != nil {
		return panels.Piece{}, false
	}
	var named []panels.Piece
	collectTools(call, &named)
	nameSources(named, set)
	for _, pc := range named {
		if !reads(pc.Tool) || pc.Tool != named[0].Tool {
			return panels.Piece{}, false
		}
		if panels.NoArgs(only.Args) {
			only = pc
		}
	}
	return only, len(named) > 0
}

// collectTools adds every object under v that names a tool. The depth is that of the call, which the JSON reader bounds.
func collectTools(v any, out *[]panels.Piece) {
	switch t := v.(type) {
	case map[string]any:
		if tool, _ := t["tool"].(string); strings.TrimSpace(tool) != "" {
			pc := panels.Piece{Tool: strings.TrimSpace(tool)}
			if args, isObject := t["args"].(map[string]any); isObject && len(args) > 0 {
				pc.Args, _ = json.Marshal(args)
			}
			*out = append(*out, pc)
		}
		for _, key := range slices.Sorted(maps.Keys(t)) { // the same call always gives the same draft
			collectTools(t[key], out)
		}
	case []any:
		for _, inner := range t {
			collectTools(inner, out)
		}
	}
}

// dropReadButtons leaves out the buttons that would only read what a panel reads by itself. A button for anything else that cannot be pressed is refused later.
func dropReadButtons(d *draftPanel, reads func(string) bool, set settings) (note string) {
	kept := make([]panels.Action, 0, len(d.Actions))
	for _, a := range d.Actions {
		named := []panels.Piece{{Tool: strings.TrimSpace(a.Tool)}}
		nameSources(named, set)
		if !reads(named[0].Tool) {
			kept = append(kept, a)
			continue
		}
		note += fmt.Sprintf(" The button %q was left out: a panel reads %s again by itself.", stacksdk.CleanText(a.Label, panels.MaxTitleLen), named[0].Tool)
	}
	if note != "" {
		d.Actions = kept
	}
	return note
}

// placeholderKey is the word our own schema and refusals use for "a key of the answer".
const placeholderKey = "key"

func isPlaceholder(name string) bool { return bareKey(name) == placeholderKey }

// bareKey is a sort without the sign of its direction.
func bareKey(sort string) string { return strings.TrimLeft(strings.TrimSpace(sort), "+-") }

// directions are what a sort is when only its direction was written, with no key.
var directions = []string{"desc", "asc", "descending", "ascending"}

// emptySort says why a sort names no key, where the answer has none called that, or "".
func emptySort(sort string) string {
	key := bareKey(sort)
	switch {
	case key == placeholderKey:
		return `"key" stands for the name of a key, and the answer has none called that.`
	case slices.Contains(directions, strings.ToLower(key)):
		return fmt.Sprintf("%q is a direction and names no key.", key)
	}
	return ""
}

// dropPlaceholders leaves out a sort by "-key" copied from our words, or by "desc" alone, with the top and the total that came with it, where the answer has no key of that name.
func (s *Stack) dropPlaceholders(ctx context.Context, d *draftPanel, names map[string]bool, set settings) (note string) {
	why, word := emptySort(d.Sort), placeholderKey
	if why != "" {
		word = bareKey(d.Sort)
	}
	if why == "" && !slices.ContainsFunc(d.Show, isPlaceholder) {
		return ""
	}
	own, ok := ownRead(d, names, set)
	if !ok || s.answerHasKey(ctx, own, word) {
		return ""
	}
	d.Show = slices.DeleteFunc(slices.Clone(d.Show), isPlaceholder)
	if why == "" {
		return ""
	}
	if note = s.nameSort(ctx, own, d, why); note != "" {
		return note
	}
	d.Sort, d.Top = "", 0
	if len(d.Show) == 0 || len(d.Pieces) > 0 {
		d.Total = "" // it names no value to add up either
	}
	return " The sort was left out: " + why + ` If the owner asked for a ranking or a total, propose again with the key's own name.`
}

// nameSort gives a sort that names no key the one that show or the title leaves no doubt of. note is "" where neither does.
func (s *Stack) nameSort(ctx context.Context, own panels.Piece, d *draftPanel, why string) (note string) {
	if len(d.Pieces) > 0 {
		return ""
	}
	name, from := s.onlyNumber(ctx, own, d.Show), "the one number in show"
	if name == "" {
		name, from = s.numberInTitle(ctx, own, d.Title), "which the title names"
	}
	if name == "" {
		return ""
	}
	d.Sort = sameDirection(d.Sort, name)
	return fmt.Sprintf(" The sort is by %s, %s: %s", name, from, why)
}

// numberInTitle is the one key of an answer's rows that holds a number and has a word of the title: "Biggest films by size" is ordered by SizeGB.
func (s *Stack) numberInTitle(ctx context.Context, own panels.Piece, title string) (name string) {
	text, read := s.answerOf(ctx, own)
	var answer any
	if !read || json.Unmarshal([]byte(text), &answer) != nil {
		return ""
	}
	keys := map[string]bool{}
	countedKeys(answer, keys)
	words := wordsOf(title)
	for _, key := range slices.Sorted(maps.Keys(keys)) {
		called, _ := panels.TitleOf(key)
		if !slices.ContainsFunc(splitWords(called), func(w string) bool { return slices.Contains(words, w) }) {
			continue
		}
		if name != "" {
			return ""
		}
		name = key
	}
	return name
}

// countedKeys adds to keys every one that a row of a list under v has a number for.
func countedKeys(v any, keys map[string]bool) {
	switch t := v.(type) {
	case []any:
		for _, item := range t {
			row, _ := item.(map[string]any)
			for key, held := range row {
				if _, number := held.(float64); number {
					keys[key] = true
				}
			}
			countedKeys(item, keys)
		}
	case map[string]any:
		for _, inner := range t {
			countedKeys(inner, keys)
		}
	}
}

// largeWords and smallWords in a title say which end of an order it is about. "Newest" and "oldest" are not here: an age and a year run opposite ways.
var (
	largeWords = wordSet("biggest largest most highest longest heaviest greatest")
	smallWords = wordSet("smallest least fewest lowest shortest lightest")
)

// titleSign is the sign of a sort that a title asks for: "-" for the largest first, "+" for the smallest, "" where it names neither or both.
func titleSign(title string) string {
	words := splitWords(title)
	large := slices.ContainsFunc(words, func(w string) bool { return largeWords[w] })
	small := slices.ContainsFunc(words, func(w string) bool { return smallWords[w] })
	switch {
	case large == small:
		return ""
	case large:
		return "-"
	}
	return "+"
}

// sortOfTitle puts the rows in the order that the title names where the draft has none: "Biggest films by size" was a table in the order it came, and the model said that
// it was sorted (LFM2.5 24B, 2026-12-24).
func (s *Stack) sortOfTitle(ctx context.Context, d *draftPanel, names map[string]bool, set settings) (note string) {
	sign := titleSign(d.Title)
	if sign == "" || d.Sort != "" || d.Total != "" || len(d.Pieces) > 0 || d.Path != nil {
		return ""
	}
	own, ok := ownRead(d, names, set)
	if !ok {
		return ""
	}
	name := s.numberInTitle(ctx, own, d.Title)
	if name == "" {
		return ""
	}
	d.Sort = sign + name
	return fmt.Sprintf(" The rows are in the order the title names, by %s.", name)
}

// endOfTitle writes the end that the title names into a sort with a top that names none.
func endOfTitle(d *draftPanel) (note string) {
	key := strings.TrimSpace(d.Sort)
	if d.Top <= 0 || key == "" || strings.HasPrefix(key, "-") || strings.HasPrefix(key, "+") {
		return ""
	}
	sign := titleSign(d.Title)
	if sign == "" {
		return ""
	}
	d.Sort = sign + key
	return fmt.Sprintf(" The sort is read as %q, as the title says.", d.Sort)
}

// sameDirection is a sort by name in the direction of the old sort: "-key" and "desc" are down, "asc" is up, and a bare "key" does not say.
func sameDirection(old, name string) string {
	word := strings.ToLower(bareKey(old))
	switch {
	case strings.HasPrefix(strings.TrimSpace(old), "-") || strings.HasPrefix(word, "desc"):
		return "-" + name
	case strings.HasPrefix(word, "asc"):
		return "+" + name
	}
	return name
}

// onlyNumber is the one name in show that the rows of an answer have a number for, or "": in "the 5 most played" with name and play_count shown there is nothing
// else to sort by.
func (s *Stack) onlyNumber(ctx context.Context, own panels.Piece, show []string) (name string) {
	text, read := s.answerOf(ctx, own)
	var answer any
	if !read || json.Unmarshal([]byte(text), &answer) != nil {
		return ""
	}
	for _, key := range show {
		if !rowsCount(answer, key) {
			continue
		}
		if name != "" {
			return ""
		}
		name = key
	}
	return name
}

// rowsCount says whether a row of any list under v has a number called key.
func rowsCount(v any, key string) bool {
	switch t := v.(type) {
	case []any:
		return slices.ContainsFunc(t, func(item any) bool {
			row, _ := item.(map[string]any)
			_, number := row[key].(float64)
			return number || rowsCount(item, key)
		})
	case map[string]any:
		for _, inner := range t {
			if rowsCount(inner, key) {
				return true
			}
		}
	}
	return false
}

// dropRankOfNoRows leaves out, in place, an order and a cut of a whole answer that has no list to put in order: three counts are shown as they are, and the model
// is told why. A total is refused as before, because a sum of nothing is not what was asked for. The caller keeps each answer, so nothing is read twice.
func dropRankOfNoRows(ctx context.Context, caller panels.Caller, pieces []panels.Piece) (note string) {
	for i, pc := range pieces {
		if !pc.Whole() || (pc.Sort == "" && pc.Top == 0) || pc.Total != "" {
			continue
		}
		res, err := caller.Call(ctx, pc.Tool, pc.Args)
		var answer any
		if err != nil || res.IsError || json.Unmarshal([]byte(res.Text), &answer) != nil || hasRows(answer) {
			continue
		}
		pieces[i].Sort, pieces[i].Top = "", 0
		note = " The sort was left out: this answer has single values and no list, so there is nothing to put in order. If the owner asked for a ranking, tell them this read has none."
	}
	return note
}

// hasRows says whether there is a list of objects anywhere in an answer.
func hasRows(v any) bool {
	switch t := v.(type) {
	case []any:
		return slices.ContainsFunc(t, func(item any) bool { _, row := item.(map[string]any); return row || hasRows(item) })
	case map[string]any:
		for _, inner := range t {
			if hasRows(inner) {
				return true
			}
		}
	}
	return false
}

// ownRead is the read a draft is made from: its own tool, or its first piece's. ok is false where a panel may not make that call.
func ownRead(d *draftPanel, names map[string]bool, set settings) (own panels.Piece, ok bool) {
	named := []panels.Piece{{Tool: strings.TrimSpace(d.Tool), Args: d.Args}}
	if named[0].Tool == "" && len(d.Pieces) > 0 {
		named[0] = d.Pieces[0]
	}
	nameSources(named, set)
	return named[0], names[named[0].Tool] && !panelsOnly(set)[named[0].Tool]
}

// answerOf reads a tool once. read is false when it did not answer.
func (s *Stack) answerOf(ctx context.Context, pc panels.Piece) (text string, read bool) {
	ctx, cancel := context.WithTimeout(ctx, resolveTimeout)
	defer cancel()
	res, err := (stackCaller{s: s}).Call(ctx, pc.Tool, pc.Args)
	return res.Text, err == nil && !res.IsError
}

func (s *Stack) answerHasKey(ctx context.Context, pc panels.Piece, key string) bool {
	text, read := s.answerOf(ctx, pc)
	return !read || strings.Contains(text, `"`+key+`"`)
}

// msgNoTool is the refusal of a draft with nothing to read.
const msgNoTool = "the draft names no tool, so there is nothing to show: add \"tool\""

// namesNoTool says whether a draft has neither a tool nor pieces.
func (d *draftPanel) namesNoTool() bool { return d.Tool == "" && len(d.Pieces) == 0 && d.Widget == "" }

// asksRank says whether a draft asks for an order or a total anywhere, or may have in the pieces that could not be read.
func (d *draftPanel) asksRank() bool {
	return d.unread || d.Sort != "" || d.Top != 0 || d.Total != "" ||
		slices.ContainsFunc(d.Pieces, func(pc panels.Piece) bool { return pc.Sort != "" || pc.Top != 0 || pc.Total != "" })
}

// callFor is the whole call for a draft that names no tool, when its title has the name of just one: it is put forward and not taken, since the owner's garden
// has weather too.
func callFor(d *draftPanel, names []string) string {
	if d.Tool != "" || slices.ContainsFunc(d.Pieces, func(pc panels.Piece) bool { return pc.Tool != "" }) {
		return ""
	}
	title := titleWords(d.Title)
	fits := slices.DeleteFunc(slices.Clone(names), func(tool string) bool { return !slices.Contains(title, strings.ToLower(bareTool(tool))) })
	if len(fits) != 1 {
		return ""
	}
	call, err := json.Marshal(struct {
		Title string `json:"title"`
		Tool  string `json:"tool"`
	}{d.Title, fits[0]})
	if err != nil {
		return ""
	}
	return fmt.Sprintf("\nIf this is for the owner's %s, the whole call is %s.", bareTool(fits[0]), call)
}

// msgIsBoard is the refusal of a board that was written into the panel tool: taken as a panel, all but one of its tools would be lost without a word.
const msgIsBoard = "these sections read several tools, which is a board and not one panel. Call propose_board with: %s"

// boardCallFor is the propose_board call for a panel draft written with sections that read two or more tools a panel can read, or "".
func (s *Stack) boardCallFor(raw json.RawMessage, names map[string]bool, set settings) string {
	var call struct {
		Title    string `json:"title"`
		Sections any    `json:"sections"`
	}
	if json.Unmarshal(raw, &call) != nil || call.Sections == nil {
		return ""
	}
	var named []panels.Piece
	collectTools(call.Sections, &named)
	nameSources(named, set)
	named = slices.DeleteFunc(named, func(pc panels.Piece) bool { return !names[pc.Tool] })
	type panel struct {
		Title string          `json:"title"`
		Tool  string          `json:"tool"`
		Args  json.RawMessage `json:"args,omitempty"`
	}
	var list []panel
	for _, pc := range named {
		if !slices.ContainsFunc(list, func(p panel) bool { return p.Tool == pc.Tool }) {
			list = append(list, panel{Title: bareTool(pc.Tool), Tool: pc.Tool, Args: pc.Args})
		}
	}
	if len(list) < 2 {
		return ""
	}
	out, err := json.Marshal(map[string]any{"title": call.Title, "sections": []any{map[string]any{"panels": list}}})
	if err != nil {
		return ""
	}
	return string(out)
}

// bareTool is a tool's own name without what says where it comes from.
func bareTool(tool string) string {
	if at := strings.LastIndex(tool, "__"); at >= 0 {
		return tool[at+2:]
	}
	return tool
}

func titleWords(title string) []string {
	return strings.FieldsFunc(strings.ToLower(title), func(r rune) bool { return strings.ContainsRune(" ,.:;'’()/", r) })
}
