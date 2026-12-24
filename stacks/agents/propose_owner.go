package agents

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"llm-proxy-stacks/agents/mcpclient"
	"llm-proxy-stacks/agents/panels"
	"llm-proxy-stacks/agents/sources"
	"llm-proxy-stacks/sdk"
)

// The panel of a run whose model could not draft it (ADR-0177). No model is asked again: the owner's own words are compared with what a panel can read here. One
// thing that fits is drafted, several or none are a question with the names of what there is, and a value that a tool needs is asked for.

const (
	// maxOwnerPicks is how many things one panel is made of when the owner's words name several.
	maxOwnerPicks = 3
	// maxOwnerChoices and maxChoiceLen are the bounds of the chat's own question (ask_owner).
	maxOwnerChoices, maxChoiceLen = 6, 80
	// maxOwnerValue bounds a value the owner typed for a tool.
	maxOwnerValue = 200
	// A word in a thing's name says more than any number of words about it.
	scoreNamed, scoreAbout = 100, 1
)

// ownerAsk is what the owner asked for, and what they answered since.
type ownerAsk struct {
	Request string              `json:"owner_request"`
	Answers []string            `json:"owner_answers"`
	First   bool                `json:"owner_first"`
	Change  string              `json:"owner_change"`
	Seen    []stacksdk.SeenCall `json:"owner_seen"`
}

// ownerWords reads the core's own call of propose_panel; ok is false for a draft.
func ownerWords(args json.RawMessage) (ask ownerAsk, ok bool) {
	err := json.Unmarshal(args, &ask)
	return ask, err == nil && strings.TrimSpace(ask.Request) != ""
}

// readThing is one thing a panel can show, as the owner would name it: a core read, one read of a source, a script, a tool of an MCP server.
type readThing struct {
	tool  string
	args  map[string]any
	title string // of the panel made from it
	label string // on a button, and what an answer is compared with
	named []string
	// values are the owner's words for single values of its answer, with the key of each: only what they name is shown.
	values map[string]string
	show   []string
	about  []string
	needs  []ownerNeed
	// acts says nothing marks the tool as only reading, so it is called for no words but the owner's own choice of it.
	acts bool
	// piece is a piece of a saved panel, shown as it is there.
	piece *panels.Piece
}

// ownerNeed is an argument the tool cannot be called without.
type ownerNeed struct {
	name, about, kind string
	options           []string
}

// coreNames are more words that name a core read outright; its own name is one already.
var coreNames = map[string][]string{coreWeatherTool: {"forecast"}, coreMachineTool: {"computer", "pc"}}

// coreExtras are the other words of a core read's answer.
var coreExtras = map[string][]string{coreWeatherTool: {"condition", "high", "low", "hour", "night", "sunrise", "sunset"}, coreMachineTool: {"free", "total", "used", "usage", "use"}}

var coreValues = map[string]map[string]string{
	coreWeatherTool: {"temperature": "temperature", "rain": "rain_chance", "chance": "rain_chance", "precipitation": "rain_chance", "wind": "wind_kmh"},
	coreMachineTool: {"cpu": "cpu_percent", "processor": "cpu_percent", "memory": "memory_percent", "ram": "memory_percent", "disk": "disks"},
}

// pointingWords point at something said before, which only the model has read.
var pointingWords = []string{"it", "that", "this", "these", "those", "them", "same", "above", "again"}

// fillerWords say that a panel is asked for, or when, and never what it is to show. They are written as wordsOf gives them.
var fillerWords = wordSet(`a an the my me i we our us you your it its this that these those is are be do does can could would will please want need like
	make create build add put set up draft design give show display see have get new one some any all more another other something anything thing else
	dashboard panel board card tile widget page home screen tab view overview
	with of for on in at to from by and or about as into using use current currently today tonight now live latest day daily data info information detail status
	what how which where when who nice good simple small big let just only also`)

func wordSet(text string) map[string]bool {
	set := map[string]bool{}
	for _, w := range splitWords(text) {
		set[w] = true
	}
	return set
}

// spokenWords is the words of a text in lower case, as they were written.
func spokenWords(text string) []string {
	return strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) })
}

// singular is a word as it is compared: "films" is "film".
func singular(w string) string {
	if len(w) > 3 && strings.HasSuffix(w, "s") && !strings.HasSuffix(w, "ss") {
		return strings.TrimSuffix(w, "s")
	}
	return w
}

// splitWords is the words of a text as they are compared, each once.
func splitWords(text string) []string {
	var out []string
	for _, w := range spokenWords(text) {
		if w = singular(w); len([]rune(w)) > 1 && !slices.Contains(out, w) {
			out = append(out, w)
		}
	}
	return out
}

// asSpoken is compared words as the owner wrote them.
func asSpoken(words []string, ask ownerAsk) []string {
	all := spokenWords(ask.Request + " " + strings.Join(ask.Answers, " "))
	out := make([]string, 0, len(words))
	for _, w := range words {
		if at := slices.IndexFunc(all, func(said string) bool { return singular(said) == w }); at >= 0 {
			w = all[at]
		}
		out = append(out, w)
	}
	return out
}

// wordsOf is the words of a request that say what it is about.
func wordsOf(text string) []string {
	return slices.DeleteFunc(splitWords(text), func(w string) bool { return fillerWords[w] })
}

// readThings is everything a chat's panel can show here, the core's and the owner's own first. A tool that needs what nobody can type in one line is left out.
func readThings(t *toolsState, set settings) []readThing {
	data := panelData(t, set)
	names, hidden := readable(data, set.MCPServers), panelsOnly(set)
	var core, saved, servers []readThing
	for _, tl := range data {
		if !names[tl.Name] || hidden[tl.Name] {
			continue
		}
		switch {
		case isCoreRead(tl.Name):
			title, _ := panels.TitleOf(tl.Name)
			core = append(core, readThing{tool: tl.Name, title: title, label: tl.Title, named: append(splitWords(tl.Name), coreNames[tl.Name]...), values: coreValues[tl.Name], about: wordsOf(tl.Title + " " + tl.Description)})
		case strings.HasPrefix(tl.Name, sources.ToolPrefix):
			saved = append(saved, sourceThings(tl.Name, set)...)
		default:
			if th, ok := toolThing(tl); ok && mcpclient.IsToolName(tl.Name) {
				servers = append(servers, th)
			} else if ok {
				saved = append(saved, th)
			}
		}
	}
	things := slices.Concat(core, savedPieces(set, func(tool string) bool { return names[tool] && !hidden[tool] }), saved, servers)
	for i := range things {
		things[i].label = uniqueLabel(things[:i], things[i])
	}
	return things
}

// savedPieces is what the owner's saved panels show of the tools that a chat may read: "the garden humidity" is a name the owner gave, which no tool of the server has.
// The core reads are left out, since they are things themselves.
func savedPieces(set settings, may func(tool string) bool) (out []readThing) {
	for _, p := range set.Panels {
		for _, pc := range p.Pieces {
			if isCoreRead(pc.Tool) || !may(pc.Tool) || strings.TrimSpace(pc.Title) == "" || len(p.Choices) > 0 {
				continue
			}
			out = append(out, readThing{tool: pc.Tool, title: pc.Title, label: fmt.Sprintf("%s (in your panel %s)", pc.Title, p.Title), named: splitWords(pc.Title + " " + p.Title), piece: &pc})
		}
	}
	return out
}

// weatherChart is the title of the one chart that the weather is shown with.
const weatherChart = "Next hours: temperature"

// asksForChart says whether words ask for that chart: a chart of the temperature and of nothing else.
func asksForChart(words []string) bool {
	has := func(w string) bool { return slices.Contains(words, w) }
	return (has("chart") || has("graph")) && has("temperature") && !has("rain") && !has("wind") && !has("precipitation")
}

// withChart is the things as those words mean them: every word that says "the temperature of the next hours, as a chart" stands for the chart.
func withChart(things []readThing, words []string) []readThing {
	if !asksForChart(words) {
		return things
	}
	things = slices.Clone(things)
	for i, th := range things {
		if th.tool == coreWeatherTool {
			things[i].values = map[string]string{}
			for _, w := range []string{"chart", "graph", "temperature", "next", "hour", "coming"} {
				things[i].values[w] = weatherChart
			}
		}
	}
	return things
}

// keptForPanels answers a request for what only a source kept for panels has (ADR-0146), or is nil: a chat may not read it, and "nothing is set up" would be false.
func keptForPanels(set settings, ask ownerAsk) *stacksdk.DraftReply {
	words, hidden := wordsOf(ask.Request), panelsOnly(set)
	if len(ask.Answers) > 0 || len(words) == 0 {
		return nil
	}
	for _, src := range set.Sources {
		tool := sources.ToolName(src.Name)
		if !hidden[tool] {
			continue
		}
		for _, th := range append(sourceThings(tool, set), savedPieces(set, func(t string) bool { return t == tool })...) {
			if fits, score := th.matched(words); score >= scoreNamed && len(fits) == len(words) {
				return &stacksdk.DraftReply{Text: fmt.Sprintf("“%s” is kept for dashboard panels only, so a chat cannot read it. Make its panel under Agents, Tools, Panels with New panel.", src.Name)}
			}
		}
	}
	return nil
}

// sourceThings is one thing for each read of a saved source.
func sourceThings(tool string, set settings) (out []readThing) {
	at := slices.IndexFunc(set.Sources, func(s sources.Source) bool { return sources.ToolName(s.Name) == tool })
	if at < 0 {
		return nil
	}
	src := set.Sources[at]
	for _, r := range src.Reads {
		about := src.About + " " + r.About
		for _, f := range r.Fields {
			about += " " + f.Label
		}
		title := src.Name + ": " + r.Name
		out = append(out, readThing{tool: tool, args: map[string]any{sources.ReadArg: r.Name}, title: title, label: title, named: splitWords(title), about: wordsOf(about)})
	}
	return out
}

// toolThing is a script's or a server's tool.
func toolThing(tl stacksdk.DynamicTool) (th readThing, ok bool) {
	needs, ok := needsOf(tl.Schema)
	if !ok {
		return readThing{}, false
	}
	th = readThing{tool: tl.Name, about: wordsOf(tl.Description), needs: needs, title: tl.Title, label: tl.Title, named: splitWords(tl.Title)}
	if mcpclient.IsToolName(tl.Name) {
		own := strings.NewReplacer("_", " ", "-", " ", ".", " ").Replace(bareTool(tl.Name))
		if own != "" {
			first, size := utf8.DecodeRuneInString(own)
			own = string(unicode.ToUpper(first)) + own[size:]
		}
		th.title, th.label = own, fmt.Sprintf("%s (%s)", own, tl.Source)
		th.named, th.acts = splitWords(own+" "+tl.Source), !tl.ReadOnly
	}
	return th, true
}

// needsOf reads the arguments a schema requires. ok is false where one is not a word, a number or a choice.
func needsOf(schema json.RawMessage) (needs []ownerNeed, ok bool) {
	var s struct {
		Required   []string `json:"required"`
		Properties map[string]struct {
			Type        any    `json:"type"`
			Description string `json:"description"`
			Enum        []any  `json:"enum"`
		} `json:"properties"`
	}
	if json.Unmarshal(schema, &s) != nil {
		return nil, len(schema) == 0
	}
	for _, name := range s.Required {
		p := s.Properties[name]
		kind, _ := p.Type.(string)
		if kind != "string" && kind != "integer" && kind != "number" {
			return nil, false
		}
		need := ownerNeed{name: name, about: p.Description, kind: kind}
		for _, o := range p.Enum {
			need.options = append(need.options, fmt.Sprint(o))
		}
		needs = append(needs, need)
	}
	return needs, true
}

// uniqueLabel is a thing's name on a button, unlike every one before it.
func uniqueLabel(before []readThing, th readThing) string {
	label := stacksdk.CleanText(th.label, maxChoiceLen)
	for n := 2; slices.ContainsFunc(before, func(b readThing) bool { return strings.EqualFold(b.label, label) }); n++ {
		label = stacksdk.CleanText(th.label, maxChoiceLen-5) + fmt.Sprintf(" (%d)", n)
	}
	return label
}

// matched is the words that a thing fits, and how well.
func (th readThing) matched(words []string) (fits []string, score int) {
	for _, w := range words {
		switch {
		case th.isAll([]string{w}):
			fits, score = append(fits, w), score+scoreNamed
		case slices.Contains(th.about, w):
			fits, score = append(fits, w), score+scoreAbout
		}
	}
	return fits, score
}

// outright is what a thing has over others that fit as many words: a tool called just what the owner said goes before one that is called more, and the weather of the
// owner's saved place goes before everything else called weather or forecast, which is read when more of its name is said (ADR-0177).
func (th readThing) outright(words []string) int {
	said := func(name string) bool { return slices.Contains(words, name) }
	switch {
	case th.tool == coreWeatherTool && (said(coreWeatherTool) || slices.ContainsFunc(coreNames[coreWeatherTool], said)):
		return scoreNamed/2 + 1
	case said(strings.ToLower(bareTool(th.tool))):
		return scoreNamed / 2
	}
	return 0
}

// best is the things that fit the words best, all of them when several fit alike.
func best(things []readThing, words []string) (top []readThing, score int) {
	for _, th := range things {
		_, s := th.matched(words)
		if s >= scoreNamed {
			s += th.outright(words)
		}
		switch {
		case s == 0 || s < score:
		case s > score:
			top, score = []readThing{th}, s
		default:
			top = append(top, th)
		}
	}
	return top, score
}

// ownerPlan is what the owner's words come to: things to draft, or a question.
type ownerPlan struct {
	picks []readThing
	unmet []string // words that no pick is about
	reply *stacksdk.DraftReply
	// sure says the words leave nothing for a model to settle: they name whole things and nothing else, fit several alike, or say nothing at all.
	sure bool
	// worked is the calls of a value that has to be worked out from them, which a script does.
	worked []stacksdk.SeenCall
	// near is what fits best, for a model to choose from where the words are not sure.
	near []readThing
}

// planFor reads the request with its answers, oldest first: an answer is the name of a thing, the value a thing needs, or more words.
func planFor(things []readThing, ask ownerAsk) ownerPlan {
	words := wordsOf(ask.Request)
	var chosen *readThing
	for _, answer := range ask.Answers {
		answer = stacksdk.CleanText(answer, maxOwnerValue)
		if at := slices.IndexFunc(things, func(th readThing) bool { return strings.EqualFold(th.label, answer) }); at >= 0 {
			th := things[at]
			th.acts = false // the owner chose it by name
			chosen = &th
			continue
		}
		now := chosen
		if now == nil {
			if top, _ := best(things, words); len(top) == 1 {
				now = &top[0]
			}
		}
		if now != nil && len(now.needs) > 0 && !strings.Contains(answer, "?") { // a question back is no value
			filled := now.with(answer)
			chosen = &filled
			continue
		}
		chosen, words = nil, append(words, wordsOf(answer)...)
	}
	if chosen != nil {
		plan := settled([]readThing{*chosen}, nil)
		plan.sure = true
		return plan
	}
	plan := planWords(things, words, ask)
	if len(words) == 0 {
		plan.sure = !slices.ContainsFunc(spokenWords(ask.Request), func(w string) bool { return slices.Contains(pointingWords, w) })
	}
	return plan
}

// planWords finds the things that the words name.
func planWords(things []readThing, words []string, ask ownerAsk) ownerPlan {
	things = withChart(things, words)
	if plan, ok := planInFull(things, words, ask); ok {
		return plan
	}
	top, score := best(things, words)
	if score == 0 {
		return ownerPlan{reply: askWhat(things, asSpoken(words, ask))}
	}
	fits, _ := top[0].matched(words)
	if clear := top[0].calls(fits) || len(fits) == len(words); len(top) > 1 || top[0].acts || !clear {
		return ownerPlan{reply: askWhich(top, things), near: top, unmet: asSpoken(without(words, fits), ask), sure: !slices.ContainsFunc(top, func(th readThing) bool { return !th.isAll(words) || th.acts })}
	}
	picks, left, whole := pickMore(things, top[0], words)
	if picks[0].piece != nil && len(left) > 0 { // the garden's humidity is not the attic's
		others := slices.DeleteFunc(slices.Clone(things), func(th readThing) bool { return th.label == top[0].label })
		return ownerPlan{reply: askWhat(append(top, others...), asSpoken(left, ask)), near: top, unmet: asSpoken(left, ask)}
	}
	plan := settled(picks, asSpoken(left, ask))
	plan.sure, plan.near = whole && len(left) == 0, picks
	return plan
}

// planInFull is the plan of a request that names things by their whole title among more words: those first, and then what the other words name. ok is false where it names
// none so, or nothing else, or where the other words may be about another place than a saved panel's piece is.
func planInFull(things []readThing, words []string, ask ownerAsk) (plan ownerPlan, ok bool) {
	picks := calledInFull(things, ask)
	left := words
	for _, th := range picks {
		left = without(left, th.titled())
	}
	if len(picks) == 0 || len(picks) == 1 && len(left) == 0 {
		return ownerPlan{}, false
	}
	more, left, whole := namedBesides(things, left, maxOwnerPicks-len(picks))
	picks = append(picks, more...)
	if len(left) > 0 && !slices.ContainsFunc(picks, func(th readThing) bool { return th.piece == nil }) {
		return ownerPlan{}, false
	}
	plan = settled(picks, asSpoken(left, ask))
	plan.sure, plan.near = whole && len(left) == 0, picks
	return plan, true
}

// namedBesides is what the other words name, room things at most, a piece of a saved panel never.
func namedBesides(things []readThing, words []string, room int) (picks []readThing, left []string, whole bool) {
	top, score := best(things, words)
	if len(top) != 1 || score < scoreNamed || top[0].piece != nil || top[0].acts {
		return nil, words, true
	}
	if picks, left, whole = pickMore(things, top[0], words); len(picks) > room {
		return nil, words, true
	}
	return picks, left, whole
}

// titled is the words of a thing's own title.
func (th readThing) titled() []string { return splitWords(th.title) }

// calledInFull is the things whose whole title, of two words or more, stands in the owner's words as it is. A title that several have says nothing.
func calledInFull(things []readThing, ask ownerAsk) (out []readThing) {
	said := " " + strings.Join(comparedWords(ask.Request+" . "+strings.Join(ask.Answers, " . ")), " ") + " "
	inFull := func(th readThing) bool {
		title := comparedWords(th.title)
		return len(title) > 1 && !th.acts && strings.Contains(said, " "+strings.Join(title, " ")+" ")
	}
	for _, th := range things {
		same := func(other readThing) bool { return other.label != th.label && strings.EqualFold(other.title, th.title) }
		if inFull(th) && !slices.ContainsFunc(things, same) && len(out) < maxOwnerPicks {
			out = append(out, th)
		}
	}
	return out
}

// comparedWords is the words of a text as they are compared, in their order and as often as they stand there.
func comparedWords(text string) []string {
	words := spokenWords(text)
	for i, w := range words {
		words[i] = singular(w)
	}
	return words
}

func without(words, gone []string) []string {
	return slices.DeleteFunc(slices.Clone(words), func(w string) bool { return slices.Contains(gone, w) })
}

// pickMore takes the first thing and those that the words left over name outright: a word that only a description has, or that fits several, is no second thing.
// left is the words that no pick is about; whole says that the words name every pick as a whole.
func pickMore(things []readThing, first readThing, words []string) (picks []readThing, left []string, whole bool) {
	left, whole = words, true
	next := []readThing{first}
	for score := scoreNamed; len(next) == 1 && score >= scoreNamed && !next[0].acts && len(picks) < maxOwnerPicks; next, score = best(things, left) {
		fits, _ := next[0].matched(left)
		whole = whole && next[0].isAll(fits)
		picks = append(picks, next[0].showing(fits))
		left = without(left, fits)
	}
	return picks, left, whole
}

// isAll says whether every one of the words names the thing or one of its values, and none is only in what is said about it.
func (th readThing) isAll(words []string) bool {
	return !slices.ContainsFunc(words, func(w string) bool { return !slices.Contains(th.named, w) && th.values[w] == "" })
}

// showing is the thing with only the values that the words name, or all of it where they name none.
func (th readThing) showing(words []string) readThing {
	th.show = nil
	for _, w := range words {
		if key := th.values[w]; key != "" && !slices.Contains(th.show, key) {
			th.show = append(th.show, key)
		}
	}
	return th
}

// narrowed is the plan of a panel this chat has a card of, with only the values that the owner's later message names. It is sure where that message names nothing
// else.
func narrowed(plan ownerPlan, ask ownerAsk) ownerPlan {
	if len(plan.picks) != 1 {
		plan.sure = false
		return plan
	}
	words := wordsOf(ask.Change)
	pick := withChart(plan.picks, words)[0]
	fits, _ := pick.matched(words)
	less := pick.showing(fits)
	plan.unmet = asSpoken(without(words, fits), ownerAsk{Request: ask.Change})
	plan.sure = plan.sure && len(less.show) > 0 && len(plan.unmet) == 0 && pick.isAll(fits)
	plan.picks = []readThing{less}
	plan.near = plan.picks
	return plan
}

// alreadyAdded says whether the owner has added a panel that these things make: then "only the temperature" is about that one, and only a draft that replaces it
// will do. A panel of the same title that shows other things is another panel.
func (s *Stack) alreadyAdded(ctx context.Context, t *toolsState, set settings, whole []readThing) bool {
	whole = slices.Clone(whole)
	for i := range whole {
		whole[i].show = nil
	}
	all, _, refused := s.draftPicks(ctx, t, set, whole)
	if refused != nil {
		return false
	}
	return slices.ContainsFunc(set.Panels, func(p panels.Panel) bool {
		return strings.EqualFold(p.Title, all.Title) && !slices.ContainsFunc(p.Pieces, func(pc panels.Piece) bool {
			return !slices.ContainsFunc(all.Pieces, func(own panels.Piece) bool { return own.Tool == pc.Tool && own.Title == pc.Title })
		})
	})
}

// calls says whether one of the words is in the thing's name. A value alone may be another thing's: the bedroom has a temperature too.
func (th readThing) calls(words []string) bool {
	return slices.ContainsFunc(words, func(w string) bool { return slices.Contains(th.named, w) })
}

// settled is a plan for things that are chosen: the first value that one still needs is asked for.
func settled(picks []readThing, unmet []string) ownerPlan {
	for i := range picks {
		for range picks[i].needs { // a need with one option has its answer
			if len(picks[i].needs[0].options) == 1 {
				picks[i] = picks[i].with(picks[i].needs[0].options[0])
			}
		}
		if len(picks[i].needs) > 0 {
			return ownerPlan{reply: askValue(picks[i])}
		}
	}
	return ownerPlan{picks: picks, unmet: unmet}
}

// with is a thing with the owner's words as the value it needs next. Words that cannot be that value leave it as it was, so it is asked for again.
func (th readThing) with(answer string) readThing {
	need := th.needs[0]
	var value any = answer
	if len(need.options) > 0 {
		at := slices.IndexFunc(need.options, func(o string) bool { return strings.EqualFold(o, answer) })
		if at < 0 {
			return th
		}
		value = need.options[at]
	}
	if need.kind != "string" {
		n, err := strconv.ParseFloat(fmt.Sprint(value), 64)
		if err != nil {
			return th
		}
		value = n
	}
	args := map[string]any{need.name: value}
	for k, v := range th.args {
		args[k] = v
	}
	th.args, th.needs = args, th.needs[1:]
	return th
}

// askWhich asks between the things that fit, with others after them where only one does.
func askWhich(fit, things []readThing) *stacksdk.DraftReply {
	if len(fit) == 1 {
		fit = append(slices.Clone(fit), slices.DeleteFunc(slices.Clone(things), func(th readThing) bool { return th.label == fit[0].label })...)
	}
	return replyWith("Which of these should the panel show?", fit)
}

// askWhat asks what to show where the words name nothing that can be read here.
func askWhat(things []readThing, words []string) *stacksdk.DraftReply {
	if len(words) == 0 {
		return replyWith("What should the panel show?", things)
	}
	return replyWith(fmt.Sprintf("I could not find “%s” in what a panel can read here. What should the panel show?", stacksdk.CleanText(strings.Join(words, " "), 80)), things)
}

func replyWith(question string, things []readThing) *stacksdk.DraftReply {
	var labels []string
	for _, th := range things[:min(len(things), maxOwnerChoices)] {
		labels = append(labels, th.label)
	}
	switch len(labels) {
	case 0:
		return &stacksdk.DraftReply{Text: "No panel was made: nothing is set up here that a panel can read. Add a source or an MCP server under Agents, then ask again."}
	case 1:
		return &stacksdk.DraftReply{Text: question + " The one thing a panel can read here is: " + labels[0] + "."}
	}
	return &stacksdk.DraftReply{Text: question, Choices: labels}
}

// askValue asks for the value a chosen thing needs.
func askValue(th readThing) *stacksdk.DraftReply {
	need := th.needs[0]
	about := need.name
	if need.about != "" {
		about += ": " + stacksdk.CleanText(need.about, 120)
	}
	question := fmt.Sprintf("“%s” needs a value first (%s).", th.label, about)
	fits := !slices.ContainsFunc(need.options, func(o string) bool { return len([]rune(o)) > maxChoiceLen || strings.TrimSpace(o) == "" })
	switch {
	case len(need.options) == 0:
		return &stacksdk.DraftReply{Text: question + " What should it be?"}
	case len(need.options) <= maxOwnerChoices && fits:
		return &stacksdk.DraftReply{Text: question + " Which one?", Choices: need.options}
	}
	return &stacksdk.DraftReply{Text: question + " Type one of: " + stacksdk.CleanText(strings.Join(need.options, ", "), 400)}
}

// planOf is planFor with what the settings and the run say besides the words.
func (s *Stack) planOf(ctx context.Context, t *toolsState, set settings, things []readThing, ask ownerAsk) ownerPlan {
	plan := planFor(things, ask)
	if ask.Change != "" {
		plan = narrowed(plan, ask)
		plan.sure = plan.sure && !s.alreadyAdded(ctx, t, set, plan.picks)
		return plan
	}
	if plan.reply == nil && len(plan.unmet) == 0 {
		return plan
	}
	if made, ok := s.fromChat(ctx, t, set, ask); ok {
		if len(made.worked) == 0 {
			return made
		}
		plan.worked = made.worked // what else the words fit stays, for where no script can be built
	}
	if kept := keptForPanels(set, ask); kept != nil && len(plan.picks) == 0 {
		return ownerPlan{reply: kept, sure: true}
	}
	return plan
}

// draftForOwner makes the card or the question for the owner's words.
func (s *Stack) draftForOwner(ctx context.Context, t *toolsState, set settings, ask ownerAsk) stacksdk.ToolResult {
	things := readThings(t, set)
	plan := s.planOf(ctx, t, set, things, ask)
	if ask.First && !plan.sure {
		return stacksdk.ToolResult{Text: whatFits(plan, things)}
	}
	if res, ok := s.scriptOf(ctx, t, set, plan.worked, ask); ok {
		return res
	}
	if plan.reply != nil {
		return draftReply(*plan.reply)
	}
	from := labelsOf(plan.picks)
	ready, notes, refused := s.draftPicks(ctx, t, set, plan.picks)
	if refused != nil && ask.First {
		return *refused // the model can help to set it up
	}
	if refused != nil {
		return draftReply(stacksdk.DraftReply{Text: "No panel was made: “" + from + "” gave nothing to show just now. " + ownReason(refused.Text)})
	}
	ready.Note = ownerNote(from, plan.unmet, notes)
	data, err := json.Marshal(ready)
	if err != nil {
		return stacksdk.ToolResult{IsError: true, Text: "the draft could not be written"}
	}
	return stacksdk.ToolResult{
		Text: fmt.Sprintf("The panel %q was made from the owner's own words. %s It is not on the dashboard yet: the owner adds it with the button on its card. To change it, propose a new draft; this one is%s", ready.Title, ready.Note, callsOf(plan.picks)),
		Card: stacksdk.ToolCard{Kind: PanelCardKind, Data: data},
	}
}

// onlyReads says whether a tool that a chat has just called may be called again and again by a panel: its server marks it so, or it is named as a read. Many servers
// mark nothing. This is less than a model's own draft may use, and the owner still adds the card.
func onlyReads(tl stacksdk.DynamicTool) bool {
	verb, _, _ := strings.Cut(strings.ToLower(bareTool(tl.Name)), "_")
	return tl.ReadOnly || !mcpclient.IsToolName(tl.Name) || slices.Contains([]string{"query", "list", "get", "read"}, verb)
}

// isReading says whether an answer is data and not a server's word that it has none: an error or a question back repeats the names that were asked for.
func isReading(answer string) bool {
	var v any
	if json.Unmarshal([]byte(answer), &v) != nil {
		return false
	}
	switch t := v.(type) {
	case []any:
		return len(t) > 0
	case map[string]any:
		status, said := t["status"].(string)
		return t["error"] == nil && (!said || slices.Contains([]string{"ok", "success"}, strings.ToLower(status))) && holdsMore(t)
	}
	return false
}

// holdsMore says whether an answer has anything beside its status: a lamp asked for its power answered {"status":"ok","data":[]}, and the panel said "Hall lamp: ok".
func holdsMore(answer map[string]any) bool {
	for key, v := range answer {
		list, isList := v.([]any)
		object, isObject := v.(map[string]any)
		if key != "status" && v != nil && !(isList && len(list) == 0) && !(isObject && len(object) == 0) {
			return true
		}
	}
	return false
}

func labelsOf(picks []readThing) string {
	labels := make([]string, 0, len(picks))
	for _, th := range picks {
		labels = append(labels, th.label)
	}
	return strings.Join(labels, " and ")
}

// draftPicks makes one panel of the things that were picked. Each is drafted by itself in the simple form, so that what one shows is not asked of another.
func (s *Stack) draftPicks(ctx context.Context, t *toolsState, set settings, picks []readThing) (ready panelDraft, notes string, refused *stacksdk.ToolResult) {
	names := readable(panelData(t, set), set.MCPServers)
	var titles []string
	var groups [][]panels.Piece
	for _, th := range picks {
		var d panelDraft
		d.Title, d.Tool, d.Show = stacksdk.CleanText(th.title, panels.MaxTitleLen), th.tool, th.show
		if th.piece != nil {
			d.Tool, d.Pieces = "", []panels.Piece{*th.piece}
		}
		if len(th.args) > 0 {
			d.Args, _ = json.Marshal(th.args) // words and numbers
		}
		one, note, no := s.checkPanel(ctx, t, set, names, d)
		if no != nil && no.Corrective { // an answer the model has not read: the owner chose the call, and sees the answer on the card
			one, note, no = s.checkPanel(ctx, t, set, names, d)
		}
		if no != nil {
			return panelDraft{}, "", no
		}
		if len(picks) > 1 && len(one.Pieces) == 1 {
			one.Pieces[0].Title = d.Title // beside others it is known by what was asked for
		}
		ready, notes = one, notes+note
		titles, groups = append(titles, d.Title), append(groups, one.Pieces)
	}
	if len(picks) == 1 {
		return ready, notes, nil
	}
	var all panelDraft
	all.Title = stacksdk.CleanText(titleOfAll(titles), panels.MaxTitleLen)
	all.Pieces, _ = fitPieces(groups)
	ready, _, refused = s.checkPanel(ctx, t, set, names, all)
	return ready, notes, refused
}

// titleOfAll is a panel's title from those of its things: what they are all called ("Bedroom temperature (front)", "Bedroom temperature (back)"), or one after the other.
func titleOfAll(titles []string) string {
	called, _, _ := strings.Cut(titles[0], " (")
	if !slices.ContainsFunc(titles, func(title string) bool { return !strings.HasPrefix(title, called+" (") }) {
		return called
	}
	return strings.Join(titles, ", ")
}

// maxNear is how many things a model is told of.
const maxNear = 8

// whatFits hands a model what the owner's words fit, and what else there is where they do not settle it, each as the call that shows it.
func whatFits(plan ownerPlan, things []readThing) string {
	head, list := "This fits the owner's words", plan.near
	if len(list) == 0 || len(plan.unmet) > 0 {
		head = "This is what a panel can read"
		if len(plan.unmet) > 0 {
			head += ", and no name here has " + strings.Join(plan.unmet, ", ") + " (a tool's answer may)"
		}
		list = append(slices.Clone(list), slices.DeleteFunc(slices.Clone(things), func(th readThing) bool {
			return slices.ContainsFunc(plan.near, func(n readThing) bool { return n.label == th.label })
		})...)
	}
	return "Nothing is drafted yet. " + head + ", each with its call:" + callsOf(list[:min(len(list), maxNear)]) +
		"\nAdd \"show\" with the names of values for fewer of them. If none of these is what the owner means, ask them."
}

// callsOf is the simple draft of each thing, a line each.
func callsOf(things []readThing) (lines string) {
	for _, th := range things {
		draft := struct {
			Title  string         `json:"title"`
			Tool   string         `json:"tool,omitempty"`
			Args   map[string]any `json:"args,omitempty"`
			Show   []string       `json:"show,omitempty"`
			Pieces []panels.Piece `json:"pieces,omitempty"`
		}{Title: th.title, Tool: th.tool, Args: th.args, Show: th.show}
		if th.piece != nil {
			draft.Tool, draft.Pieces = "", []panels.Piece{*th.piece}
		}
		call, err := json.Marshal(draft)
		if err != nil {
			continue
		}
		lines += "\n- " + th.label + ": " + string(call)
		for _, need := range th.needs {
			lines += " with " + need.name + " in args"
		}
	}
	return lines
}

// ownerNote says on the card what the panel was made from, and which of the owner's words it is not about.
func ownerNote(from string, unmet []string, notes string) string {
	note := "Made from “" + from + "”, the part of your request that is set up here."
	if len(unmet) == 0 {
		note = "Made from “" + from + "”, with the usual layout."
	} else {
		note += " Not covered: " + strings.Join(unmet, ", ") + "."
	}
	return stacksdk.CleanText(note+notes, maxPlainNote)
}

// ownReason is the first line of a refusal: what follows it is help for a model.
func ownReason(text string) string {
	line, _, _ := strings.Cut(text, "\n")
	return stacksdk.CleanText(line, 300)
}

func draftReply(r stacksdk.DraftReply) stacksdk.ToolResult {
	data, err := json.Marshal(r)
	if err != nil {
		return stacksdk.ToolResult{IsError: true, Text: "the question could not be written"}
	}
	return stacksdk.ToolResult{Text: "Nothing was drafted. The owner is told: " + r.Text, Card: stacksdk.ToolCard{Kind: stacksdk.DraftReplyCard, Data: data}}
}
