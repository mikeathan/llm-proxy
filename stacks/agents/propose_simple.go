package agents

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"llm-proxy-stacks/agents/mcpclient"
	"llm-proxy-stacks/agents/panels"
	"llm-proxy-stacks/agents/sources"
	"llm-proxy-stacks/sdk"
)

// The simple form of a drafted panel (ADR-0172): a title and a tool. The pieces are built from the tool's answer, so a model does not have to write a small
// program in paths it can get wrong in a dozen ways. propose_panel and propose_board read it alike, and every refusal of theirs offers it.

// draftPanel is one panel as a model writes it: its own pieces, or the tool to build them from.
type draftPanel struct {
	panels.Panel
	Tool string          `json:"tool,omitempty"`
	Args json.RawMessage `json:"args,omitempty"`
	// Show names the only values of the tool's answer to show, by their keys.
	Show []string `json:"show,omitempty"`
	// Sort, Top and Total rank the rows of the answer or add one of their values up, by the name of a key (ADR-0174).
	Sort  string       `json:"sort,omitempty"`
	Top   int          `json:"top,omitempty"`
	Total panels.Total `json:"total,omitempty"`
	// Path, Unit and Time are a piece's own, written beside the tool with no piece round them. They are in no schema, so they may hold anything (besideTool).
	Path any `json:"path,omitempty"`
	Unit any `json:"unit,omitempty"`
	Time any `json:"time,omitempty"`
	// unread says the pieces were there and could not be read as pieces at all (withoutPieces).
	unread bool
	// renamed says which readings were given their own names (trueTitles).
	renamed []string
	// leftOut is the titles of drafted pieces that name no reading at all (dropDraftingPieces).
	leftOut []string
	// shows is what single pieces ask to show, by their titles (readPieceShows).
	shows map[string][]string
}

// simpleForm ends the refusal of a draft with the call that works whatever was wrong with the pieces. How to rank or add up is told only where a draft asked for
// it: a model copies what it is shown.
func simpleForm(names map[string]bool, set settings, drafts ...*draftPanel) string {
	list := readableNames(slices.Collect(maps.Keys(names)))
	call, rank := "", ""
	for _, d := range drafts {
		call += callFor(d, list)
		if d.asksRank() {
			rank = ` For a ranking add "sort":"-key" and "top":5; for a sum "total":"sum" and "show":["key"], where key is the name of one in the answer.`
		}
	}
	for i, name := range list {
		list[i] += readsNamed(name, set)
	}
	return fmt.Sprintf("%s\nThe simple way: leave pieces out and pass title and tool (args too if the tool needs them); the pieces are then built from the tool's answer.%s Tools: %s.", call, rank, strings.Join(list, ", "))
}

// maxReadsNamed bounds the reads named beside a source.
const maxReadsNamed = 6

// readsNamed is the arguments a source with several reads needs, beside its name in a list of tools, so that a model learns both from one refusal.
func readsNamed(tool string, set settings) string {
	at := slices.IndexFunc(set.Sources, func(s sources.Source) bool { return sources.ToolName(s.Name) == tool })
	if at < 0 || len(set.Sources[at].Reads) < 2 {
		return ""
	}
	var reads []string
	for _, r := range set.Sources[at].Reads[:min(len(set.Sources[at].Reads), maxReadsNamed)] {
		reads = append(reads, fmt.Sprintf("%q", r.Name))
	}
	return ` (args {"read": ` + strings.Join(reads, " or ") + "})"
}

// besideTool takes what a draft without pieces wrote of one value beside its tool, or nothing where it asks for keys, a ranking or a total instead.
func besideTool(d *draftPanel) (beside panels.Piece) {
	if len(d.Pieces) == 0 && len(d.Show) == 0 && d.Sort == "" && d.Top == 0 && d.Total == "" {
		beside.Path, _ = d.Path.(string)
		beside.Unit, _ = d.Unit.(string)
		beside.Time, _ = d.Time.(string)
	}
	d.Path, d.Unit, d.Time = nil, nil, nil
	return beside
}

// placeBeside puts that one value in the place of the whole answer, where the answer has it.
func placeBeside(ctx context.Context, caller panels.Caller, d *draftPanel, beside panels.Piece) {
	if beside.Path == "" || len(d.Pieces) != 1 {
		return
	}
	beside.Title, beside.Tool, beside.Args = d.Title, d.Pieces[0].Tool, d.Pieces[0].Args
	d.Pieces[0] = panels.OneValue(ctx, caller, beside, d.Pieces[0])
}

// complete turns what the model wrote into pieces that can be checked: a tool alone, or a piece with nothing but a tool, becomes the pieces its answer
// makes; a title or a table's columns that were left out are filled in. It reads a tool only when a panel may. notes says what of show was left out; msg is a
// refusal, or "". After it the draft has only what a saved panel has.
func (s *Stack) complete(ctx context.Context, d *draftPanel, t *toolsState, set settings) (notes, msg string) {
	settleTool(d, readable(panelData(t, set), set.MCPServers), set)
	if d.namesNoTool() {
		return "", msgNoTool
	}
	if msg := unkeptTitle(d); msg != "" {
		return "", msg
	}
	show := d.Show
	summed := slices.ContainsFunc(titlesOf(d), saysTotal)
	rank := panels.Piece{Sort: strings.TrimSpace(d.Sort), Top: d.Top, Total: d.Total}
	beside := besideTool(d)
	d.Pieces = toolPieces(d)
	d.Tool, d.Args, d.Show, d.Sort, d.Top, d.Total = "", nil, nil, "", 0, ""
	d.Panel = d.Normalize()
	for i := range d.Pieces {
		d.Pieces[i].Title = pieceTitle(d.Pieces[i])
	}
	if d.Title == "" {
		d.Title = draftTitle(d.Pieces)
	}
	if msg := settlePieces(d.Panel, t, set); msg != "" {
		return "", msg
	}
	notes, msg = s.expand(ctx, d, show, rank, beside)
	notes += nameTruly(d, set)
	if msg == "" && summed && rank.Total == "" && rank.Sort == "" && rank.Top == 0 {
		notes += s.addTotal(ctx, d)
	}
	return notes, msg
}

// titlesOf is what a draft calls itself and its pieces.
func titlesOf(d *draftPanel) []string {
	titles := []string{d.Title}
	for _, pc := range d.Pieces {
		titles = append(titles, pc.Title)
	}
	return titles
}

func saysTotal(title string) bool { return slices.Contains(titleWords(title), "total") }

// addsUp are the units whose sum over a list means something without anybody saying so.
var addsUp = []string{"B", "KB", "MB", "GB", "TB", "KiB", "MiB", "GiB", "TiB", "W", "kW", "Wh", "kWh", "mm", "s", "min", "h", "£", "$", "€"}

// addTotal puts the sum first on a panel whose title says "total" and that shows one list with one number to add up, whatever single values stand beside it: LFM2.5 24B left the total out of its draft in
// 4 of 5, and the card listed the sizes under "Total library size". Where there are two numbers, or none, or one that need not add up (a year, a percentage, a
// temperature), nothing is guessed.
func (s *Stack) addTotal(ctx context.Context, d *draftPanel) (note string) {
	lists := slices.DeleteFunc(slices.Clone(d.Pieces), func(pc panels.Piece) bool { return pc.Kind != panels.KindTable && pc.Kind != panels.KindList })
	if len(lists) != 1 || len(d.Pieces) == panels.MaxPieces {
		return ""
	}
	pc := lists[0]
	own := panels.Piece{Tool: pc.Tool, Args: pc.Args}
	recipe := panels.Recipe{Piece: own, Skip: sources.HeaderKeys, Total: panels.TotalSum}
	if key := oneThatAddsUp(pc.Columns); key != "" {
		recipe.Show = []string{key} // a year beside the size is no second total
	}
	sum := panels.Compose(ctx, stackCaller{s: s}, recipe)
	if sum.Problem != "" || len(sum.Pieces) != 1 || sum.Pieces[0].Path != pc.Path || !slices.Contains(addsUp, sum.Pieces[0].Unit) {
		return ""
	}
	d.Pieces = append([]panels.Piece{sum.Pieces[0]}, d.Pieces...)
	return " The total was added, as the title says."
}

// oneThatAddsUp is the only column of a table whose unit adds up, or "".
func oneThatAddsUp(columns []panels.Column) (key string) {
	for _, c := range columns {
		if !slices.Contains(addsUp, c.Unit) {
			continue
		}
		if key != "" {
			return ""
		}
		key = c.Path
	}
	return key
}

const msgTitleLacks = "%s has no %s, which the title promises. If another tool here has it, draft the panel from that one; otherwise ask the owner what to show instead"

// coreLacks are values that people look for in a core read and that it does not have.
var coreLacks = map[string][]string{coreWeatherTool: {"humidity", "pressure", "pollen", "uv", "aqi"}}

// unkeptTitle refuses a draft of a core read whose title names a value that the read does not have: "Garden humidity" of the weather, asked to show "humidity", came
// out as a panel of all the weather, and the model said that the humidity was in it. Other tools' answers name their values in words of their own, so there
// what is missing is said and all of it is shown.
func unkeptTitle(d *draftPanel) string {
	names, core := coreNames[d.Tool]
	if !core {
		return ""
	}
	title := wordsOf(d.Title)
	if at := slices.IndexFunc(title, func(w string) bool { return slices.Contains(coreLacks[d.Tool], w) }); at >= 0 {
		return fmt.Sprintf(msgTitleLacks, d.Tool, title[at])
	}
	for _, name := range d.Show {
		words := wordsOf(strings.ReplaceAll(name, "_", " "))
		ours := slices.ContainsFunc(words, func(w string) bool {
			return w == d.Tool || slices.Contains(names, w) || coreValues[d.Tool][w] != "" || slices.Contains(coreExtras[d.Tool], w)
		})
		if promised := len(words) > 0 && !slices.ContainsFunc(words, func(w string) bool { return !slices.Contains(title, w) }); promised && !ours {
			return fmt.Sprintf(msgTitleLacks, d.Tool, stacksdk.CleanText(name, 60))
		}
	}
	return ""
}

// coreTold is what a panel of a core read says of itself on the card, and coreTitles the further words that a title of one may have.
var (
	coreTold = map[string]string{coreWeatherTool: "These are readings of the weather at your saved place.", coreMachineTool: "These are readings of this computer: its processor, memory and disks."}

	coreTitles = map[string][]string{
		coreWeatherTool: {"chart", "graph", "next", "rain", "coming"},
		coreMachineTool: {"system", "server", "host", "load", "status", "health", "space", "storage", "size", "resource", "stat", "monitor", "percent", "percentage"},
	}
)

// reallyShows tells the owner, on the card, what a panel shows where its title has words of something else: a "Bedroom temperature" made of the weather is the temperature
// outside, and a "Total library size" made of the computer's readings is the size of its disks.
func reallyShows(title string, pieces []panels.Piece) string {
	if len(pieces) == 0 || coreTold[pieces[0].Tool] == "" || slices.ContainsFunc(pieces, func(pc panels.Piece) bool { return pc.Tool != pieces[0].Tool }) {
		return ""
	}
	tool := pieces[0].Tool
	known := slices.Concat([]string{tool}, coreTitles[tool], coreNames[tool], coreExtras[tool])
	if !slices.ContainsFunc(wordsOf(title), func(w string) bool { return !slices.Contains(known, w) && coreValues[tool][w] == "" }) {
		return ""
	}
	return coreTold[tool]
}

// settlePieces settles which tool and arguments each drafted piece means, in place, and says why one may not be read at all, or "". Nothing is read before it:
// the pieces of a panel, of a board and the readings of a widget all pass here.
func settlePieces(p panels.Panel, t *toolsState, set settings) string {
	nameSources(p.Pieces, set)
	if msg := panelsOnlyRefusal(p, set); msg != "" {
		return msg
	}
	if msg := toolProblem(p, panelData(t, set), set.MCPServers); msg != "" {
		return msg
	}
	for i, pc := range p.Pieces {
		if err := panels.ValidArgs(pc.Args); err != nil {
			return fmt.Sprintf("%s (piece %d)", strings.TrimPrefix(err.Error(), panels.ErrInvalid.Error()+": "), i+1)
		}
	}
	return readMissing(p.Pieces, set)
}

// settleTool writes the panel's own tool as the chat names it, and its pieces' too. When that is no tool a panel can read and the pieces all name one that is, the
// panel's arguments were written for that one.
func settleTool(d *draftPanel, names map[string]bool, set settings) {
	written := strings.TrimSpace(d.Tool)
	own := []panels.Piece{{Tool: written, Args: d.Args}}
	nameSources(own, set)
	d.Tool, d.Args = own[0].Tool, own[0].Args
	d.Pieces = slices.Clone(d.Pieces)
	var theirs []string
	for i := range d.Pieces {
		pc := &d.Pieces[i]
		if pc.Tool = strings.TrimSpace(pc.Tool); pc.Tool == written {
			pc.Tool = d.Tool
		}
		nameSources(d.Pieces[i:i+1], set)
		if pc.Tool != "" && !slices.Contains(theirs, pc.Tool) {
			theirs = append(theirs, pc.Tool)
		}
	}
	if written != "" && !names[d.Tool] && len(theirs) == 1 && names[theirs[0]] {
		d.Tool = theirs[0]
	}
}

// toolPieces is the draft's pieces with the panel's own tool put where a piece names none, and its arguments where a piece of that tool gives none: one piece for the whole answer when there are no pieces.
func toolPieces(d *draftPanel) []panels.Piece {
	pieces := slices.Clone(d.Pieces)
	switch {
	case len(pieces) == 0 && d.Tool != "":
		pieces = []panels.Piece{{Tool: d.Tool, Args: d.Args}}
	case d.Tool != "":
		for i := range pieces {
			if own := strings.TrimSpace(pieces[i].Tool); own != "" && own != d.Tool {
				continue
			}
			pieces[i].Tool = d.Tool
			if panels.NoArgs(pieces[i].Args) {
				pieces[i].Args = d.Args
			}
		}
	}
	return pieces
}

// placeRank puts the panel's own sort, top and total in the pieces they are for: the ones built from an answer, and for sort and top every drafted piece that
// shows rows and has none of its own. What fits no piece is refused, so that what was asked for is never dropped without a word.
func placeRank(pieces []panels.Piece, rank panels.Piece) (placed []panels.Piece, msg string) {
	if rank.Sort != "" || rank.Top != 0 {
		rows := func(pc panels.Piece) bool { return pc.Whole() || pc.ShowsRows() }
		if !give(pieces, rows, func(pc *panels.Piece) {
			if pc.Sort == "" && pc.Top == 0 {
				pc.Sort, pc.Top = rank.Sort, rank.Top
			}
		}) {
			return nil, noRows
		}
	}
	if rank.Total == "" || give(pieces, panels.Piece.Whole, func(pc *panels.Piece) { pc.Total = cmp.Or(pc.Total, rank.Total) }) {
		return pieces, ""
	}
	return placeTotal(pieces, rank.Total)
}

// noRows refuses a sort, a top or a total in a draft of pieces that show no list.
const noRows = "sort, top and total are for rows, and no piece here shows any: leave pieces out, or put them in the piece they are for"

// placeTotal gives a draft of pieces the total asked for beside them. It is a number piece of its own: how many rows is settled by the one list there is, and a
// sum has to name its value.
func placeTotal(pieces []panels.Piece, total panels.Total) (placed []panels.Piece, msg string) {
	if slices.ContainsFunc(pieces, func(pc panels.Piece) bool { return pc.Total == total }) {
		return pieces, ""
	}
	at := slices.IndexFunc(pieces, panels.Piece.ShowsRows)
	if at < 0 {
		return nil, noRows
	}
	one := !slices.ContainsFunc(pieces[at+1:], panels.Piece.ShowsRows)
	if total == panels.TotalCount && one {
		return append(pieces, panels.CountOf(pieces[at])), ""
	}
	return nil, fmt.Sprintf(`total is a number of its own: leave it out, or add a piece for it, {"kind":"number","path":%q,"value":"key","total":%q}`, pieces[at].Path, total)
}

// give changes every piece that fits, and says whether one did.
func give(pieces []panels.Piece, fits func(panels.Piece) bool, change func(*panels.Piece)) (fitted bool) {
	for i := range pieces {
		if fits(pieces[i]) {
			change(&pieces[i])
			fitted = true
		}
	}
	return fitted
}

// draftTitle names a panel drafted without a title by its first piece, or by the tool that one reads: "source__jellyfin" is "Jellyfin".
func draftTitle(pieces []panels.Piece) string {
	if len(pieces) == 0 {
		return ""
	}
	if first := pieces[0]; first.Title != "" && (first.Path != "" || first.Kind != "") {
		return first.Title
	}
	name := pieces[0].Tool
	if at := strings.LastIndex(name, "__"); at >= 0 {
		name = name[at+2:]
	}
	title, _ := panels.TitleOf(strings.TrimPrefix(name, ScriptToolPrefix))
	return title
}

// pieceTitle is the piece's title, or the one it was given in the wrong place (label is a path only in a list), or one from its path.
func pieceTitle(pc panels.Piece) string {
	if pc.Title != "" {
		return pc.Title
	}
	if label := strings.TrimSpace(pc.Label); label != "" && pc.Kind != panels.KindList {
		return panelsCut(label, panels.MaxTitleLen)
	}
	title, _ := panels.TitleOf(pc.Path)
	return title
}

// expand replaces each piece that names only a tool by the pieces its answer makes, or by the one value that was written beside the tool, and gives a table
// without columns the ones its rows have.
func (s *Stack) expand(ctx context.Context, d *draftPanel, show []string, rank, beside panels.Piece) (notes, msg string) {
	ctx, cancel := context.WithTimeout(ctx, resolveTimeout)
	defer cancel()
	caller := onceCaller{call: stackCaller{s: s}, had: map[string]onceAnswer{}}
	placeBeside(ctx, caller, d, beside)
	notes = shapePieces(ctx, caller, d.Pieces)
	pieces, msg := placeRank(d.Pieces, rank)
	if msg != "" {
		return "", msg
	}
	d.Pieces = pieces
	notes += dropRankOfNoRows(ctx, caller, d.Pieces)
	groups := make([][]panels.Piece, 0, len(d.Pieces))
	done := map[string]bool{}
	var faults []string
	for _, pc := range d.Pieces {
		if !pc.Whole() {
			filled, note, problem := fillPiece(ctx, caller, pc)
			if problem != "" {
				faults = append(faults, fmt.Sprintf("%q could not be shown: %s", pc.Title, problem))
			}
			notes += note
			groups = append(groups, []panels.Piece{filled})
			continue
		}
		if pc.Tool == coreMachineTool {
			pc.Args = nil // it takes none: invented ones made the same readings twice
		}
		wanted := d.showOf(pc, show)
		key := fmt.Sprint(pc.Tool, "\x00", string(pc.Args), "\x00", pc.Sort, "\x00", pc.Top, "\x00", pc.Total, "\x00", wanted)
		if pc.Total != "" {
			key += "\x00" + pc.Value // without a total it is a typed reading, and says nothing
		}
		if done[key] {
			continue // the same answer once
		}
		done[key] = true
		pc, problem := panels.FillEnd(pc)
		if problem != "" {
			faults = append(faults, problem)
			continue
		}
		built, note := composeAnswer(ctx, caller, pc, wanted)
		if built.Problem != "" {
			return "", fmt.Sprintf("%s could not be shown: %s", pc.Tool, built.Problem)
		}
		notes += note
		groups = append(groups, built.Pieces)
	}
	if len(faults) > 0 {
		return "", strings.Join(faults, "; ")
	}
	out, all := fitPieces(groups)
	if len(out) < all {
		notes += fmt.Sprintf(" Only %d of %d pieces fit; the rest needs a panel of its own.", len(out), all)
	}
	d.Pieces = out
	return notes + unranked(out), ""
}

// showOf is what a piece asks to show, or what the whole draft does.
func (d *draftPanel) showOf(pc panels.Piece, all []string) []string {
	if own := d.shows[pc.Title]; len(own) > 0 {
		return own
	}
	return all
}

// unranked tells the model of a top that nothing sorts: the owner's card says it too, but only the model can still put it right.
func unranked(pieces []panels.Piece) string {
	at := slices.IndexFunc(pieces, func(pc panels.Piece) bool { return pc.Top > 0 && pc.Sort == "" })
	if at < 0 {
		return ""
	}
	return fmt.Sprintf(" %q has the first %d rows in the order they came, which is no ranking: for one add \"sort\":\"-key\" and propose again.", pieces[at].Title, pieces[at].Top)
}

// shapePieces settles, in place, where each drafted piece reads and whether its kind can show what is there: a sort is only for pieces that show rows.
func shapePieces(ctx context.Context, caller panels.Caller, pieces []panels.Piece) (notes string) {
	for i, pc := range pieces {
		if !pc.Whole() {
			filled, note := panels.FillKind(ctx, caller, panels.FillPath(ctx, caller, pc))
			pieces[i], notes = panels.FillParts(ctx, caller, filled), notes+note
		}
	}
	return notes
}

// fillPieces is fillPiece for each of a list, in place; msg names every one that could not be settled, or is "".
func (s *Stack) fillPieces(ctx context.Context, pieces []panels.Piece) (msg string) {
	ctx, cancel := context.WithTimeout(ctx, resolveTimeout)
	defer cancel()
	caller := onceCaller{call: stackCaller{s: s}, had: map[string]onceAnswer{}}
	shapePieces(ctx, caller, pieces)
	var faults []string
	for i, pc := range pieces {
		filled, _, problem := fillPiece(ctx, caller, pc) // the builder is told what is left, not what was dropped
		if problem != "" {
			faults = append(faults, fmt.Sprintf("%q could not be shown: %s", pc.Title, problem))
		}
		pieces[i] = filled
	}
	return strings.Join(faults, "; ")
}

// onceCaller answers the same call from the first answer: settling a draft's pieces looks at one answer many times, and a tool may be slow or metered. It is
// for one draft and one goroutine.
type onceCaller struct {
	call panels.Caller
	had  map[string]onceAnswer
}

type onceAnswer struct {
	res stacksdk.ToolResult
	err error
}

func (c onceCaller) Call(ctx context.Context, tool string, args json.RawMessage) (stacksdk.ToolResult, error) {
	key := tool + "\x00" + string(args)
	a, ok := c.had[key]
	if !ok {
		a.res, a.err = c.call.Call(ctx, tool, args)
		c.had[key] = a
	}
	return a.res, a.err
}

// fillPiece gives a drafted piece what it left out and its answer settles: a table's columns, a chart's value, the key a sort or a total means.
func fillPiece(ctx context.Context, caller panels.Caller, pc panels.Piece) (filled panels.Piece, note, problem string) {
	pc = panels.FillPath(ctx, caller, pc)
	if pc, problem = panels.FillEnd(pc); problem != "" {
		return pc, "", problem
	}
	switch {
	case pc.Kind == panels.KindTable && len(pc.Columns) == 0:
		pc, problem = panels.FillColumns(ctx, caller, pc)
	case pc.Kind == panels.KindChart && pc.Value == "":
		pc, problem = panels.FillChart(ctx, caller, pc)
	}
	if problem == "" && (pc.Sort != "" || pc.Total != "") {
		pc, note = panels.DropRank(ctx, caller, panels.FillRank(ctx, caller, pc))
	}
	return pc, note, problem
}

// fitPieces is the pieces of every group in order, at most panels.MaxPieces: when there are more, each group gives its first ones in turn, so the second tool of
// a panel is not cut off by the first. all is how many there were.
func fitPieces(groups [][]panels.Piece) (out []panels.Piece, all int) {
	keep := make([]int, len(groups))
	for _, g := range groups {
		all += len(g)
	}
	for room := min(all, panels.MaxPieces); room > 0; {
		for i, g := range groups {
			if room > 0 && keep[i] < len(g) {
				keep[i]++
				room--
			}
		}
	}
	for i, g := range groups {
		out = append(out, g[:keep[i]]...)
	}
	return out, all
}

// composeAnswer builds the pieces of one tool's answer. When it has none of the parts named in show, it builds them all and
// the note says so: a small model names piece kinds there ("text", "table"), and a whole panel serves the owner better than none.
func composeAnswer(ctx context.Context, caller panels.Caller, pc panels.Piece, show []string) (panels.Built, string) {
	recipe := panels.Recipe{Piece: pc, Show: show, Sort: pc.Sort, Top: pc.Top, Total: pc.Total}
	if pc.Total != "" && pc.Value != "" {
		recipe.Show = append([]string{pc.Value}, show...)
	}
	switch {
	case pc.Tool == coreWeatherTool:
		recipe.Known = weatherPieces(pc.Args)
	case strings.HasPrefix(pc.Tool, sources.ToolPrefix):
		recipe.Skip = sources.HeaderKeys
	}
	if res, err := caller.Call(ctx, pc.Tool, pc.Args); err == nil && mcpclient.IsToolName(pc.Tool) && isServerError(res.Text) {
		return panels.Built{Problem: "it answered with an error and no reading: " + stacksdk.CleanText(res.Text, minSeenExcerpt)}, ""
	}
	built := panels.Compose(ctx, caller, recipe)
	said := ""
	for _, n := range built.Notes {
		said += " " + n
	}
	if built.Problem != "" || len(built.Missing) == 0 {
		return built, said
	}
	if len(built.Pieces) > 0 {
		return built, said + fmt.Sprintf(" Not in the answer of %s and left out: %s.", pc.Tool, strings.Join(built.Missing, ", "))
	}
	missing, have := strings.Join(built.Missing, ", "), panelsCut(strings.Join(built.Have, ", "), maxHaveShown)
	recipe.Show = nil
	return panels.Compose(ctx, caller, recipe), fmt.Sprintf(" The answer of %s has none of %s, so all of it is shown; it has: %s.", pc.Tool, missing, have)
}

// maxHaveShown bounds the names of an answer a refusal lists.
const maxHaveShown = 400
