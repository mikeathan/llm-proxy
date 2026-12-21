package assistant

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"llm-proxy/internal/core/assistant/prompts"
	"llm-proxy/internal/core/proxy"
	"llm-proxy/internal/platform/memory"
	"llm-proxy/models"
)

// Hot-memory sizing. The cap is a share of the model's resolved context budget
// (SPEC-005 §II.3: derived from the probed serving window for local models), so
// an 8K, 16K and 32K model each get a proportionate block and a 128K cloud
// model is bounded by the max. Cloud gets the smaller share: it pays per token.
const (
	hotMemoryShareLocal    = 0.08
	hotMemoryShareCloud    = 0.05
	hotMemoryMinChars      = 400  // floor so a tiny window still carries a fact
	hotMemoryMaxChars      = 6000 // ceiling so a huge window is not flooded
	hotMemoryFallbackChars = 2000 // used when ContextBudget is unresolved (<= 0)
	// hotMemoryConversationShare is the share of a local request limit the memory block never takes, so the first question
	// and its answer have room before the sieve starts cutting history (ADR-0126).
	hotMemoryConversationShare = 0.04
	// hotIndexClip is the most characters of a fact its index line shows: a line is there to be recognised, not read.
	hotIndexClip = 100
	// hotRecallReserve is the room the index always leaves for the per-turn recall block (recallMaxFacts lines and the tags),
	// whatever the message: a fixed amount, so the head system message stays identical on every turn of a chat. At most a third of the block.
	hotRecallReserve = 900
	// HotIndexMaxFacts bounds how many facts are read for the index; the budget cuts it further.
	HotIndexMaxFacts = 300

	hotMemoryMinFactRoom = 80 // below this much room a clipped fact is noise: show only the overflow hint

	// hotMemoryFactsReserve is the share of the block the saved facts may claim before the operator notes: the notes outrank
	// the facts, but a block of notes alone would push every fact out. The facts reserve only what they need up to this
	// share, and the notes get the rest (all of it when there are no facts).
	hotMemoryFactsReserve = 0.25
	notesSeparator        = "\n\n" // between the global and the workspace notes (OperatorNotes.Text)

	// hotMemoryCharsPerToken is the tokenizer ratio the context budgets use
	// (SPEC-005 §II.3), for the preview's token estimate.
	hotMemoryCharsPerToken = 4

	hotMemoryOpenTag  = "<memory>\n"
	hotMemoryCloseTag = "\n</memory>"
)

// hotMemoryCharBudget returns the character cap for the injected <memory>
// block, derived from the model's context budget and workload class.
func hotMemoryCharBudget(contextBudget int, workload models.WorkloadClass) int {
	share := hotMemoryShareCloud
	if workload == models.WorkloadLocal {
		share = hotMemoryShareLocal
	}
	return contextShare(contextBudget, share, hotMemoryMinChars, hotMemoryMaxChars, hotMemoryFallbackChars)
}

// elasticMemoryChars is the cap on the memory block when the request limit is known: the share's cap, cut so that the fixed
// parts of the request (system prompt, tool schemas, save guidance, measured without any memory) plus the conversation's room
// (conversationRoom) still fit the limit, but never below the floor. A window that fits everything keeps the cap, so only a small
// window gives memory up when the prompt or the tools grow; the fixed parts alone are the test's concern (TestFirstChatRequest_FitsAnEightKWindow).
func elasticMemoryChars(capChars, limit, fixed, conversation int) int {
	if limit <= 0 {
		return capChars
	}
	room := limit - fixed - conversation
	return min(capChars, max(room, hotMemoryMinChars))
}

// elasticMemoryCap is the run's cap on memory: the share's cap, made elastic on a local window by the head system message and
// the tools the run is offered. Only those two are measured, never the conversation so far, so a long chat does not lose its
// memory. Decided once per run, so the block stays byte-identical on every turn.
func (a *Agent) elasticMemoryCap(ctx context.Context) int {
	capChars := hotMemoryCharBudget(a.config.ContextBudget, a.config.WorkloadClass)
	if a.runS == nil || a.config.ContextBudget <= 0 || !a.isLocalWorkload() {
		return capChars
	}
	var head []proxy.Message
	if h := a.runS.history; len(h) > 0 && h[0].Role == proxy.SystemRole {
		head = h[:1]
	}
	tools, err := a.deps.Provider.ListTools(ctx)
	if err != nil {
		return capChars
	}
	limit := a.requestLimit()
	return elasticMemoryChars(capChars, limit, a.fixedRequestChars(head, tools), a.conversationRoom(limit))
}

// fixedRequestChars is the part of a local request the conversation never changes, as it is sent: the head system message as the
// turn prepares it, the tool list the request carries (stubs included) and the memory-save reminder. The memory cap and the
// decision to defer tool schemas size the same request, so both ask here.
func (a *Agent) fixedRequestChars(head []proxy.Message, tools []proxy.Tool) int {
	fixed := a.measureRequest(head, tools).chars
	if a.guidesMemorySaves() {
		fixed += len(prompts.MemorySaveReminder) // rides on the run's user message, after the cap is decided (snapshotRecall)
	}
	return fixed
}

// memoryCapChars is the cap this run's memory block and recall share: the frozen elastic one, or the plain share before a snapshot.
func (a *Agent) memoryCapChars() int {
	if a.runS != nil && a.runS.prompt.memoryCap > 0 {
		return a.runS.prompt.memoryCap
	}
	return hotMemoryCharBudget(a.config.ContextBudget, a.config.WorkloadClass)
}

// snapshotHotMemory freezes the run's <memory> block. It is taken once per
// Execute so every request carries byte-identical memory: the llama.cpp KV
// cache is reused only for an identical prompt prefix, and a block that moved
// or changed per turn would force the server to re-process everything after it.
// The block is frozen per chat, not only per run: a run of a chat that already has a snapshot carries it (memory_snapshot.go),
// and facts saved mid-chat reach the model as a note on the user's message.
func (a *Agent) snapshotHotMemory(ctx context.Context) {
	if a.runS == nil || !a.config.EnableHotMemory || a.deps.MemoryStore == nil {
		return
	}
	a.runS.prompt.memoryCap = a.elasticMemoryCap(ctx) // before any early return, so recall shares the same cap
	if snap := a.config.MemorySnapshot; snap != nil && a.restoreMemorySnapshot(ctx, snap) {
		return // the chat's own block, as its first run showed it (memory_snapshot.go)
	}
	entries, err := a.deps.MemoryStore.SearchHot(ctx, a.config.WorkspaceID)
	if err != nil {
		if a.deps.Logger != nil {
			a.deps.Logger.Warn("hot memory snapshot failed; running without memory", "error", err)
		}
		return
	}
	// A notes read failure must not cost the run its saved facts: carry on with
	// whatever was read (the store returns empty notes on error).
	notes, err := a.deps.MemoryStore.OperatorNotes(ctx, a.config.WorkspaceID)
	if err != nil && a.deps.Logger != nil {
		a.deps.Logger.Warn("operator notes unreadable; running without them", "error", err)
	}
	index := a.indexForRun(ctx)
	block, kept, indexKept := a.buildHotMemoryBlock(entries, index, notes)
	a.runS.prompt.memoryBlock = block
	a.runS.prompt.indexShown = index[:indexKept]
	a.runS.prompt.hotIDs = make(map[int64]bool, kept)
	for _, e := range entries[:kept] {
		a.runS.prompt.hotIDs[e.ID] = true
	}
	if a.operatorMemoryChat() { // only the operator's own chat keeps one (a connector chat has no note to say what changed)
		a.memorySnap = newMemorySnapshot(block, entries[:kept], index[:indexKept], time.Now(), a.config.ModelName, notes)
	}
	// Count the facts that were really sent (not the ones the budget cut), once
	// per run. In-memory only: a background flusher writes it, never this path.
	a.deps.MemoryStore.RecordInjected(entries[:kept])
}

// buildHotMemoryBlock wraps the operator notes and the entries that fit the
// context-derived budget in <memory> tags, or returns "" when there is nothing
// to inject; kept is how many leading entries made it in.
func (a *Agent) buildHotMemoryBlock(entries, index []memory.MemoryEntry, notes memory.OperatorNotes) (block string, kept, indexKept int) {
	r := renderHotMemory(hotMemoryInput{
		entries: entries, index: index, notes: notes,
		contextBudget: a.config.ContextBudget, workload: a.config.WorkloadClass, capChars: a.memoryCapChars(),
	})
	return r.block, r.kept, r.indexKept
}

// hotMemoryInput is everything that decides the injected block.
type hotMemoryInput struct {
	entries       []memory.MemoryEntry // newest first, as SearchHot returns them
	index         []memory.MemoryEntry // on-demand facts in Store.ListIndex order (the user's first): one clipped line each, after the facts
	notes         memory.OperatorNotes // operator notes: global, then workspace
	contextBudget int
	workload      models.WorkloadClass
	capChars      int // the run's own cap (elasticMemoryChars); 0 takes the share of contextBudget, as the preview does
}

// cap is the most characters the block may take: the run's own cap, or the share of the context budget.
func (in hotMemoryInput) cap() int {
	if in.capChars > 0 {
		return in.capChars
	}
	return hotMemoryCharBudget(in.contextBudget, in.workload)
}

// hotMemoryRender is the rendered <memory> block: how many leading entries are in it and how much of the operator notes
// did not fit.
type hotMemoryRender struct {
	block    string
	kept     int
	notesCut int
	// indexKept is how many index lines are in the block; the facts after them did not fit.
	indexKept int
}

// renderHotMemory is the single code path that turns notes and hot entries into
// the injected block: the agent and the operator preview both call it, so the
// preview cannot drift from what a run receives.
//
// The block never exceeds the model's memory cap. Operator notes come first and outrank the saved facts, but they
// share the cap: the facts reserve the room they need up to hotMemoryFactsReserve of it, the notes take the rest, and
// notes that do not fit are cut with a visible hint (fitNotes). The facts fill what the notes leave.
func renderHotMemory(in hotMemoryInput) hotMemoryRender {
	notesText := in.notes.Text()
	if notesText == "" && len(in.entries) == 0 && len(in.index) == 0 {
		return hotMemoryRender{}
	}
	budget := in.cap() - len(hotMemoryOpenTag) - len(hotMemoryCloseTag)

	var b strings.Builder
	b.WriteString(hotMemoryOpenTag)
	var r hotMemoryRender
	if notesText != "" {
		section, cut := renderNotesSection(in.notes, budget-factsReserve(in.entries, budget))
		b.WriteString(section)
		budget -= len(section)
		r.notesCut = cut
	}
	if len(in.entries) > 0 {
		if notesText != "" {
			header := "\n" + prompts.HotMemorySavedHeader + "\n"
			b.WriteString(header)
			budget -= len(header)
		}
		var facts string
		if notesText != "" && budget < hotMemoryMinFactRoom {
			facts = fmt.Sprintf(prompts.HotMemoryOverflowHint, len(in.entries))
		} else {
			facts, r.kept = buildHotInjection(in.entries, budget)
		}
		facts = strings.TrimSuffix(facts, "\n")
		b.WriteString(facts)
		budget -= len(facts)
	}
	if len(in.index) > 0 {
		sep := ""
		if b.Len() > len(hotMemoryOpenTag) {
			sep = "\n\n"
		}
		section, kept := renderIndexSection(in.index, budget-len(sep)-min(hotRecallReserve, budget/3))
		if section != "" {
			b.WriteString(sep + section)
		}
		r.indexKept = kept
	}
	b.WriteString(hotMemoryCloseTag)
	r.block = b.String()
	return r
}

// renderIndexSection is the index of on-demand facts within room characters: the header, one clipped line per fact (the
// list is already ordered, so the cut drops the least used), and the overflow hint when some did not fit. It returns ""
// when not even the hint fits, and only the hint when no line fits, so the model still learns that facts exist.
func renderIndexSection(index []memory.MemoryEntry, room int) (section string, kept int) {
	header := prompts.HotMemoryIndexHeader + "\n"
	hint := func(left int) string { return fmt.Sprintf(prompts.HotMemoryOverflowHint, left) }
	lines := make([]string, len(index))
	total := len(header)
	for i, e := range index {
		lines[i] = "- " + clipIndexLine(factText(e)) + "\n"
		total += len(lines[i])
	}
	if total-1 <= room { // the last line's newline is the close tag's
		return strings.TrimSuffix(header+strings.Join(lines, ""), "\n"), len(index)
	}
	used := len(header) + len(hint(len(index))) + 1
	for _, line := range lines {
		if used+len(line) > room {
			break
		}
		used += len(line)
		kept++
	}
	if kept == 0 {
		if only := hint(len(index)); len(only) <= room {
			return only, 0
		}
		return "", 0
	}
	return header + strings.Join(lines[:kept], "") + hint(len(index)-kept), kept
}

// memoryTagRe matches the block's open and close tags however they are cased or spaced, so a fact cannot close the block it sits in.
var memoryTagRe = regexp.MustCompile(`(?i)<\s*/?\s*memory\s*>`)

// clipIndexLine is a fact on one line of at most hotIndexClip characters.
func clipIndexLine(text string) string {
	line := []rune(strings.Join(strings.Fields(memoryTagRe.ReplaceAllString(text, "")), " "))
	if len(line) > hotIndexClip {
		return string(line[:hotIndexClip]) + "…"
	}
	return string(line)
}

// factsReserve is the room the saved facts keep before the operator notes are fitted: what the facts need (their lines
// and the "Saved facts:" header), at most hotMemoryFactsReserve of the block. No facts, no reserve.
func factsReserve(entries []memory.MemoryEntry, budget int) int {
	if len(entries) == 0 {
		return 0
	}
	need := len("\n" + prompts.HotMemorySavedHeader + "\n")
	for _, e := range entries {
		need += len(hotFactLine(e))
	}
	return min(need, int(float64(budget)*hotMemoryFactsReserve))
}

// renderNotesSection is the operator-notes section within budget characters (the room left for it in the block).
func renderNotesSection(notes memory.OperatorNotes, budget int) (section string, cut int) {
	header := prompts.HotMemoryOperatorHeader + "\n"
	text, cut := fitNotes(notes, budget-len(header)-len("\n"))
	return header + text + "\n", cut
}

// fitNotes fits the operator notes (global, then workspace) into room characters. Notes that fit are returned whole.
// Otherwise each file keeps a fair share of the room (a short file is kept whole and the other gets the rest), is cut at
// a line boundary, and a hint says how many characters are not shown; cut is that count. The result stays within room
// unless room is smaller than the hint itself.
func fitNotes(notes memory.OperatorNotes, room int) (text string, cut int) {
	var parts []string
	rawLen := 0
	for _, t := range []string{notes.Global, notes.Workspace} {
		if t = strings.TrimSpace(t); t != "" {
			parts = append(parts, t)
			rawLen += len(t)
		}
	}
	whole := strings.Join(parts, notesSeparator)
	if len(whole) <= room {
		return whole, 0
	}
	hintReserve := len(fmt.Sprintf(prompts.HotMemoryNotesCutHint, 999999)) + len("\n")
	shares := notesShares(parts, max(room-hintReserve-len(notesSeparator)*(len(parts)-1), 0))
	var shown []string
	shownLen := 0
	for i, p := range parts {
		if s := clipAtLine(p, shares[i]); s != "" {
			shown = append(shown, s)
			shownLen += len(s)
		}
	}
	cut = rawLen - shownLen
	hint := fmt.Sprintf(prompts.HotMemoryNotesCutHint, cut)
	if len(shown) == 0 {
		return hint, cut
	}
	return strings.Join(shown, notesSeparator) + "\n" + hint, cut
}

// notesShares splits avail characters between the notes files: a file that fits in half is kept whole and the other
// gets the rest; two long files get half each.
func notesShares(parts []string, avail int) []int {
	if len(parts) < 2 {
		return []int{avail}
	}
	half := avail / 2
	switch {
	case len(parts[0]) <= half:
		return []int{len(parts[0]), avail - len(parts[0])}
	case len(parts[1]) <= half:
		return []int{avail - len(parts[1]), len(parts[1])}
	}
	return []int{half, avail - half}
}

// clipAtLine returns at most limit bytes of s, cut at the last line break (or, for a single long line, the last space) so
// no line is left half-written, and never inside a multi-byte character.
func clipAtLine(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	for limit > 0 && !utf8.RuneStart(s[limit]) {
		limit--
	}
	head := s[:limit]
	if i := strings.LastIndex(head, "\n"); i > 0 {
		return strings.TrimRight(head[:i], " \t")
	}
	if i := strings.LastIndexByte(head, ' '); i > 0 {
		return head[:i]
	}
	return head
}

// HotMemoryPreviewEntry is one hot fact in a preview.
type HotMemoryPreviewEntry struct {
	ID       int64  `json:"id"`
	Title    string `json:"title"`
	Chars    int    `json:"chars"`
	Priority int    `json:"priority"`
}

// HotMemoryPreview is what a run with the given model settings would receive.
type HotMemoryPreview struct {
	Block              string                  `json:"block"`
	Chars              int                     `json:"chars"`
	TokensEstimate     int                     `json:"tokens_estimate"`
	BudgetChars        int                     `json:"budget_chars"`         // upper bound for the block: the share's cap; a run on a small local window may cut it further (elasticMemoryChars)
	ContextBudgetChars int                     `json:"context_budget_chars"` // the model's context budget; 0 = unresolved
	OperatorChars      int                     `json:"operator_chars"`       // size of the operator notes (all of them, shown or not)
	IndexIncluded      int                     `json:"index_included"`       // on-demand facts listed in the block
	IndexTotal         int                     `json:"index_total"`          // on-demand facts there are
	NotesCutChars      int                     `json:"notes_cut_chars"`      // how much of the operator notes did not fit the budget
	Included           []HotMemoryPreviewEntry `json:"included"`
	Cut                []HotMemoryPreviewEntry `json:"cut"`
}

// indexForRun is the index of on-demand facts for the run's memory block, only in the operator's own assistant chat (an
// outside sender in a connector chat is never shown the owner's facts, as with recall). A read failure costs the run its
// index, not its saved facts.
func (a *Agent) indexForRun(ctx context.Context) []memory.MemoryEntry {
	if !a.operatorMemoryChat() {
		return nil
	}
	index, err := a.deps.MemoryStore.ListIndex(ctx, a.config.WorkspaceID, HotIndexMaxFacts)
	if err != nil {
		if a.deps.Logger != nil {
			a.deps.Logger.Warn("memory index unreadable; running without it", "error", err)
		}
		return nil
	}
	return index
}

// PreviewHotMemory is PreviewHotMemoryWithIndex for a workspace with no on-demand facts to list.
func PreviewHotMemory(entries []memory.MemoryEntry, notes memory.OperatorNotes, opts AgentOptions) HotMemoryPreview {
	return PreviewHotMemoryWithIndex(entries, nil, notes, opts)
}

// PreviewHotMemoryWithIndex renders what a run configured by opts would inject for the
// given operator notes, hot entries (newest first, as SearchHot returns
// them) and index of on-demand facts, and which entries made it in. Only ContextBudget and WorkloadClass of
// opts are read.
func PreviewHotMemoryWithIndex(entries, index []memory.MemoryEntry, notes memory.OperatorNotes, opts AgentOptions) HotMemoryPreview {
	r := renderHotMemory(hotMemoryInput{
		entries: entries, index: index, notes: notes,
		contextBudget: opts.ContextBudget, workload: opts.WorkloadClass,
	})
	block, kept := r.block, r.kept
	budget := hotMemoryCharBudget(opts.ContextBudget, opts.WorkloadClass)
	p := HotMemoryPreview{
		Block:              block,
		Chars:              len(block),
		TokensEstimate:     len(block) / hotMemoryCharsPerToken,
		BudgetChars:        budget,
		OperatorChars:      len(notes.Text()),
		NotesCutChars:      r.notesCut,
		IndexIncluded:      r.indexKept,
		IndexTotal:         len(index),
		ContextBudgetChars: max(opts.ContextBudget, 0),
		Included:           []HotMemoryPreviewEntry{},
		Cut:                []HotMemoryPreviewEntry{},
	}
	for i, e := range entries {
		item := HotMemoryPreviewEntry{ID: e.ID, Title: e.Title, Chars: len(hotFactLine(e)), Priority: e.Priority}
		if i < kept {
			p.Included = append(p.Included, item)
		} else {
			p.Cut = append(p.Cut, item)
		}
	}
	return p
}

// injectActiveMemory appends the run's frozen memory block to the head system
// message (creating one if the history has none). It is idempotent and pure:
// it reads the snapshot and never queries the store, so it is safe to call for
// sieve measurement as well as for the real request.
func (a *Agent) injectActiveMemory(prepared []proxy.Message) []proxy.Message {
	text := a.memorySystemText()
	if text == "" {
		return prepared
	}
	out := append([]proxy.Message(nil), prepared...)
	if len(out) > 0 && out[0].Role == proxy.SystemRole {
		out[0].Content += "\n\n" + text
		return out
	}
	return append([]proxy.Message{{Role: proxy.SystemRole, Content: text}}, out...)
}

// memorySystemText is what memory adds to the head system message: the run's frozen <memory> block, then — for the
// operator's own assistant chats — the save guidance. Both are fixed for the run, so the head stays byte-identical.
func (a *Agent) memorySystemText() string {
	if a.runS == nil {
		return ""
	}
	var parts []string
	if block := a.runS.prompt.memoryBlock; block != "" {
		parts = append(parts, block)
	}
	if a.guidesMemorySaves() {
		parts = append(parts, prompts.MemorySaveGuidance)
	}
	return strings.Join(parts, "\n\n")
}

// guidesMemorySaves reports whether the model should be told when to save: memory is on and there is a store, the agent
// serves the assistant channel, and the conversation is the operator's own — a connector chat is an outside sender
// whose messages must not steer what gets remembered.
func (a *Agent) guidesMemorySaves() bool {
	return a.operatorMemoryChat() && a.config.Profile.GuidesMemorySaves()
}

// operatorMemoryChat is the one predicate for the operator's own assistant chat with memory on and a store: it
// gates both the save guidance and per-turn recall (SPEC-004 §4.1).
func (a *Agent) operatorMemoryChat() bool {
	return a.config.EnableHotMemory && a.deps.MemoryStore != nil &&
		a.config.Channel == ChannelAssistant &&
		models.SessionSource(a.config.ConversationID) == models.SessionSourceManual
}

// hotFactLine renders one fact as a bullet. A fact saved without an explicit title
// has its first characters as the title, so printing "Title: Content" would say
// the same words twice and double the cost of every short fact on a small window:
// the title is shown only when it adds something (an explicit, different title).
func hotFactLine(e memory.MemoryEntry) string {
	return "- " + factText(e) + "\n"
}

// factText is a fact as the model reads it, shared by the hot block and recall: "Title: Content", or just the
// content when the title is empty or auto-derived from it.
func factText(e memory.MemoryEntry) string {
	title := strings.TrimSpace(e.Title)
	if title == "" || strings.HasPrefix(e.Content, title) {
		return e.Content
	}
	return title + ": " + e.Content
}

// buildHotInjection formats entries (newest first) as "- Title: Content" lines
// within maxChars and the number of leading entries that made it in. When
// entries are cut it ends with an overflow hint so the model knows facts were
// dropped and how to fetch them. The newest fact is always kept (truncated if it
// alone exceeds the budget): a silent empty block is worse than a clipped fact.
func buildHotInjection(entries []memory.MemoryEntry, maxChars int) (string, int) {
	if len(entries) == 0 {
		return "", 0
	}
	lines := make([]string, len(entries))
	total := 0
	for i, e := range entries {
		lines[i] = hotFactLine(e)
		total += len(lines[i])
	}
	if total <= maxChars {
		return strings.Join(lines, ""), len(entries)
	}

	hintLen := len(fmt.Sprintf(prompts.HotMemoryOverflowHint, len(entries)))
	var b strings.Builder
	kept := 0
	for _, line := range lines {
		if b.Len()+len(line)+hintLen > maxChars {
			break
		}
		b.WriteString(line)
		kept++
	}
	if kept == 0 {
		room := max(maxChars-hintLen-len("…\n"), 0)
		b.WriteString(strings.ToValidUTF8(lines[0][:min(room, len(lines[0]))], "") + "…\n")
		kept = 1
	}
	b.WriteString(fmt.Sprintf(prompts.HotMemoryOverflowHint, len(entries)-kept))
	return b.String(), kept
}
