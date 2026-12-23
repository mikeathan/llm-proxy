package agents

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"llm-proxy-stacks/agents/pick"
	"llm-proxy-stacks/agents/sources"
	"llm-proxy-stacks/agents/units"
	"llm-proxy-stacks/agents/valuewatch"
	"llm-proxy-stacks/sdk"
)

// Value watches (ADR-0110): a number that a source's read picks, a line the owner draws, and a message when it crosses. No model is asked
// anything: a read goes through the same guarded reader a chat or a panel uses (kept for 30 seconds, so a watch and a panel share a request),
// the judgement is code, and the message is fixed words around the owner's label and numbers this stack formats itself.
//
// The work is bounded: at most 20 watches, none looked at more often than every 5 minutes, at most maxChecksPerTick looked at in a minute and
// all of them within checkBudget, on the loop the stack already runs. A watch needs no new goroutine, socket or file read.
const (
	// ValuesFile is the watches' state in the data folder: which lines are crossed, and the last value of a "changes" watch, so a restart does
	// not say a crossed line again.
	ValuesFile = "agent-values.json"
	// RouteValueWatches lists (GET), adds (POST), changes (PUT, the id in the body) and removes (DELETE, the id in the query) a watch.
	RouteValueWatches = "/admin/api/agents/watches"

	maxChecksPerTick = 4
	checkBudget      = 20 * time.Second
)

// valueBook is what the watches keep between looks. state is persisted (small, and written only when a line is crossed or released, a
// "changes" value moved, or the owner was told a watch is blind); seen is for the screen and lives in memory.
type valueBook struct {
	mu      sync.Mutex
	state   map[string]valuewatch.State
	checked map[string]time.Time
	seen    map[string]seenValue
	loaded  bool
	dir     stacksdk.DataDir
	log     stacksdk.Logger
}

// seenValue is the last look at a watch as the screen shows it.
type seenValue struct {
	At      time.Time
	Value   *float64
	Problem string
}

type valuesDoc struct {
	States map[string]valuewatch.State `json:"states"`
}

func (b *valueBook) load() {
	if b.loaded {
		return
	}
	b.loaded = true
	b.state, b.checked, b.seen = map[string]valuewatch.State{}, map[string]time.Time{}, map[string]seenValue{}
	if b.dir == nil {
		return
	}
	data, err := b.dir.Read(ValuesFile)
	if err != nil {
		if stacksdk.CodeOf(err) != stacksdk.CodeNotFound {
			b.warn(err)
		}
		return
	}
	var doc valuesDoc
	if err := json.Unmarshal(data, &doc); err != nil {
		b.warn(errors.Join(fmt.Errorf("failed to decode the value watches' state: %w", err), b.dir.Quarantine(ValuesFile)))
		return
	}
	if doc.States != nil {
		b.state = doc.States
	}
}

func (b *valueBook) warn(err error) {
	if b.log != nil {
		b.log.Log(stacksdk.LevelWarn, "value watches", "error", err.Error())
	}
}

// write persists the states; the caller holds the mutex.
func (b *valueBook) write() {
	if b.dir == nil {
		return
	}
	data, err := json.Marshal(valuesDoc{States: b.state})
	if err == nil {
		err = b.dir.Write(ValuesFile, data)
	}
	if err != nil {
		b.warn(fmt.Errorf("failed to save the value watches' state: %w", err))
	}
}

// prune drops what is kept for watches that no longer exist.
func (b *valueBook) prune(live []valuewatch.Watch) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.load()
	changed := false
	for id := range b.state {
		if !slices.ContainsFunc(live, func(w valuewatch.Watch) bool { return w.ID == id }) {
			delete(b.state, id)
			changed = true
		}
	}
	for id := range b.checked {
		if !slices.ContainsFunc(live, func(w valuewatch.Watch) bool { return w.ID == id }) {
			delete(b.checked, id)
			delete(b.seen, id)
		}
	}
	if changed {
		b.write()
	}
}

// due lists the enabled watches whose period has passed, the longest-waiting first, at most limit.
func (b *valueBook) due(list []valuewatch.Watch, now time.Time, limit int) []valuewatch.Watch {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.load()
	var out []valuewatch.Watch
	for _, w := range list {
		if w.Enabled && now.Sub(b.checked[w.ID]) >= time.Duration(w.Every)*time.Second {
			out = append(out, w)
		}
	}
	slices.SortStableFunc(out, func(x, y valuewatch.Watch) int { return b.checked[x.ID].Compare(b.checked[y.ID]) })
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}

func (b *valueBook) current(id string, now time.Time) valuewatch.State {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.load()
	b.checked[id] = now
	return b.state[id]
}

// record keeps a look: the new state, what the screen shows, and the file when something worth keeping moved.
func (b *valueBook) record(w valuewatch.Watch, prev, next valuewatch.State, seen seenValue) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.load()
	b.state[w.ID], b.seen[w.ID] = next, seen
	moved := prev.Tripped != next.Tripped || prev.Blind != next.Blind || ((w.Op == valuewatch.OpChanges || w.Op == valuewatch.OpMoves) && !sameNumber(prev.Last, next.Last))
	if moved {
		b.write()
	}
}

func sameNumber(a, b *float64) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// coreWatchSource is the Source of a watch on a core read (this computer's use). A saved source's name is lower-case letters, digits and hyphens, so no
// source can ever be called this and no saved watch changes meaning (ADR-0118, amended). Read names the core read and Field the path in its answer.
const coreWatchSource = "@core"

// machineWatchFields are the numbers of the machine read a watch may pick: the paths of its answer, from the shared contract.
var machineWatchFields = func() []string {
	out := []string{"cpu_percent", "memory_percent"}
	for _, disk := range []string{stacksdk.MachineDiskSystem, stacksdk.MachineDiskHome} {
		for _, k := range stacksdk.MachineAnswerDiskKeys {
			out = append(out, "disks."+disk+"."+k)
		}
	}
	return out
}()

// activeWatches are the watches the minute tick looks at: all of them, or, with HTTP sources switched off, only those on a core read (a disk alert
// does not depend on a source).
func activeWatches(set settings) []valuewatch.Watch {
	if !set.SourcesOff {
		return set.ValueWatches
	}
	return slices.DeleteFunc(slices.Clone(set.ValueWatches), func(w valuewatch.Watch) bool { return w.Source != coreWatchSource })
}

// checkValueWatches is the loop's minute tick: the watches that are due, a few at a time, under one deadline.
func (s *Stack) checkValueWatches(ctx context.Context) {
	t := s.toolsNow()
	if t == nil {
		return
	}
	set := s.settingsNow(ctx)
	s.vals.prune(set.ValueWatches)
	active := activeWatches(set)
	if len(active) == 0 {
		return
	}
	now := s.now()
	due := s.vals.due(active, now, maxChecksPerTick)
	if len(due) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, checkBudget)
	defer cancel()
	for _, w := range due {
		if ctx.Err() != nil {
			return
		}
		s.checkValue(ctx, t, set, w, now)
	}
}

// checkValue is one look at one watch.
func (s *Stack) checkValue(ctx context.Context, t *toolsState, set settings, w valuewatch.Watch, now time.Time) {
	prev := s.vals.current(w.ID, now)
	v, why := s.valueOf(ctx, t, set, w, now)
	if why != "" {
		next, tell := valuewatch.Failed(prev)
		if tell && !s.sendAll(ctx, valuewatch.BlindMessage(w)) {
			next.Blind = false // nothing could be sent: tell again at the next failure
		}
		s.vals.record(w, prev, next, seenValue{At: now, Problem: why})
		return
	}
	fire, next := valuewatch.Judge(w, prev, v)
	if fire && !s.sendAll(ctx, valuewatch.Message(w, prev, v, showFor(set, w))) {
		// Not sent (no connector, or none reachable): keep the old state, so the same crossing is tried again at the next look.
		next.Tripped, next.Last = prev.Tripped, prev.Last
	}
	s.vals.record(w, prev, next, seenValue{At: now, Value: &v})
}

// valueOf reads the watch's value now: from the source's read (a chat, a panel and a watch share one request in 30 seconds) as a number. why
// is the reader's fixed phrase, or ours, when it cannot.
func (s *Stack) valueOf(ctx context.Context, t *toolsState, set settings, w valuewatch.Watch, now time.Time) (float64, string) {
	if w.Source == coreWatchSource {
		return s.coreValueOf(ctx, t, w)
	}
	src, ok := sourceNamed(set, w.Source)
	if !ok || !src.Enabled || src.Validate() != nil {
		return 0, "the source is gone or switched off"
	}
	s.use.touch(kindSource, src.Name, now)
	reading, err := t.reader.Read(ctx, src, w.Read)
	if err != nil {
		return 0, err.Error()
	}
	// The watch names the picked value by its path in the answer, which does not change when the owner renames its label; the reading is
	// keyed by label, so the current label is looked up here.
	field, found := fieldByPath(src, w.Read, w.Field)
	if !found {
		return 0, "the read no longer picks that value"
	}
	for _, v := range reading.Values {
		if v.Label != field.Label {
			continue
		}
		if v.Missing {
			return 0, "the value is not in the answer"
		}
		if n, ok := asNumber(v.Value); ok {
			return n, ""
		}
		return 0, "the value is not a number"
	}
	return 0, "the read no longer picks that value"
}

// coreValueOf reads a watch's number from a core read: the same answer a panel piece reads, picked by the same path language. A value the read did not
// give is "not in the answer" and never 0, so the blind path handles it and a "below" line cannot fire on it.
func (s *Stack) coreValueOf(ctx context.Context, t *toolsState, w valuewatch.Watch) (float64, string) {
	if t.host.Machine == nil || w.Read != coreMachineTool {
		return 0, "this computer's use is not offered here"
	}
	res := readMachine(ctx, t.host.Machine)
	if res.IsError {
		return 0, res.Text
	}
	path, err := pick.Parse(w.Field)
	if err != nil {
		return 0, "the value is not in the answer"
	}
	var body any
	if json.Unmarshal([]byte(res.Text), &body) != nil {
		return 0, msgMachineUnread
	}
	got, found := path.Get(body)
	if !found {
		return 0, "the value is not in the answer"
	}
	if n, ok := asNumber(got); ok {
		return n, ""
	}
	return 0, "the value is not a number"
}

func sourceNamed(set settings, name string) (sources.Source, bool) {
	i := slices.IndexFunc(set.Sources, func(s sources.Source) bool { return s.Name == name })
	if i < 0 {
		return sources.Source{}, false
	}
	return set.Sources[i], true
}

// asNumber is a picked value as a number: a JSON number, or a string that is one.
func asNumber(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case string:
		n, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
		return n, err == nil
	}
	return 0, false
}

// showFor writes a number the way the owner sees the field: a time or a size in words, any other number plain.
func showFor(set settings, w valuewatch.Watch) func(float64) string {
	unit := ""
	if src, ok := sourceNamed(set, w.Source); ok {
		if f, found := fieldByPath(src, w.Read, w.Field); found {
			unit = f.Unit
		}
	}
	return func(n float64) string {
		if text, ok := units.Format(n, units.Base(unit)); ok && units.Known(unit) {
			return text
		}
		text := strconv.FormatFloat(n, 'g', 6, 64)
		if unit != "" && !units.Known(unit) {
			text += " " + unit
		}
		return text
	}
}

// sendAll sends the text, in these words and no others, to every connector the owner enabled, and says whether at least one took it.
func (s *Stack) sendAll(ctx context.Context, text string) bool {
	n := s.w.notify
	if n == nil {
		return false
	}
	channels, err := n.Channels(ctx)
	if err != nil {
		return false
	}
	sent := false
	for _, ch := range channels {
		if err := n.Send(ctx, ch, text); err == nil {
			sent = true
		}
	}
	return sent
}

// watchView is a watch as the screen shows it, with how the last look went.
type watchView struct {
	valuewatch.Watch
	CheckedAt time.Time `json:"checked_at,omitzero"`
	Value     *float64  `json:"current,omitempty"`
	Shown     string    `json:"shown,omitempty"`
	Crossed   bool      `json:"crossed,omitempty"`
	Problem   string    `json:"problem,omitempty"`
}

type valueRoute func(context.Context, stacksdk.Request) stacksdk.Response

// handleValueWatches answers the watch routes; found is false for any other request.
func (s *Stack) handleValueWatches(ctx context.Context, req stacksdk.Request) (stacksdk.Response, bool) {
	var fn valueRoute
	switch req.Method + " " + req.Path {
	case http.MethodGet + " " + RouteValueWatches:
		fn = s.watchesList
	case http.MethodPost + " " + RouteValueWatches:
		fn = s.watchesAdd
	case http.MethodPut + " " + RouteValueWatches:
		fn = s.watchesChange
	case http.MethodDelete + " " + RouteValueWatches:
		fn = s.watchesRemove
	default:
		return stacksdk.Response{}, false
	}
	return fn(ctx, req), true
}

func (s *Stack) watchesList(ctx context.Context, _ stacksdk.Request) stacksdk.Response {
	set := s.w.settings(ctx)
	views := make([]watchView, 0, len(set.ValueWatches))
	s.vals.mu.Lock()
	s.vals.load()
	for _, w := range set.ValueWatches {
		v := watchView{Watch: w, Crossed: s.vals.state[w.ID].Tripped}
		if seen, ok := s.vals.seen[w.ID]; ok {
			v.CheckedAt, v.Value, v.Problem = seen.At, seen.Value, seen.Problem
			if seen.Value != nil {
				v.Shown = showFor(set, w)(*seen.Value)
			}
		}
		views = append(views, v)
	}
	s.vals.mu.Unlock()
	channels := []string{}
	if s.w.notify != nil {
		if c, err := s.w.notify.Channels(ctx); err == nil && c != nil {
			channels = c
		}
	}
	// enabled is whether HTTP sources are on: it says nothing of the watches on this computer, which keep looking while sources are off.
	return ok(map[string]any{"enabled": !set.SourcesOff, "watches": views, "channels": channels, "max": valuewatch.MaxWatches})
}

// checkWatch checks a watch against the saved sources (or, for a core read, against the read and its answer's paths): the read and the picked value it
// names must exist.
func (s *Stack) checkWatch(set settings, w valuewatch.Watch) error {
	if w.Source == coreWatchSource {
		return s.checkCoreWatch(w)
	}
	src, found := sourceNamed(set, w.Source)
	if !found {
		return fmt.Errorf("no source called %q is saved%s", w.Source, among(set.Sources, func(s sources.Source) string { return s.Name }))
	}
	rd, found := src.ReadNamed(w.Read)
	if !found {
		return fmt.Errorf("the source has no read called %q%s", w.Read, among(src.Reads, func(r sources.Read) string { return r.Name }))
	}
	if _, found := fieldByPath(src, rd.Name, w.Field); !found {
		return fmt.Errorf("the read %q picks no value at %q%s", w.Read, w.Field, among(rd.Fields, func(f sources.Field) string { return f.Path }))
	}
	return nil
}

// maxAmong bounds the names a refusal lists.
const maxAmong = 400

// among ends a refusal of a wrong name with the ones there are, so the call can be corrected.
func among[T any](have []T, name func(T) string) string {
	if len(have) == 0 {
		return "; there are none"
	}
	names := make([]string, len(have))
	for i, h := range have {
		names[i] = name(h)
	}
	return "; there are: " + stacksdk.CleanText(strings.Join(names, ", "), maxAmong)
}

// checkCoreWatch checks a watch on a core read: only the machine read can be watched, the host must offer it, and the field must be a number of its answer.
func (s *Stack) checkCoreWatch(w valuewatch.Watch) error {
	if w.Read != coreMachineTool {
		return fmt.Errorf("only this computer's use (%q) can be watched among the core reads", coreMachineTool)
	}
	if t := s.toolsNow(); t == nil || t.host.Machine == nil {
		return errors.New("this computer's use is not offered here")
	}
	if !slices.Contains(machineWatchFields, w.Field) {
		return fmt.Errorf("the read %q has no number at %q", w.Read, w.Field)
	}
	return nil
}

// fieldByPath is the picked value of a source's read that sits at path in the answer: a watch is tied to that path, so renaming the value's
// label (a card's wording) does not break it.
func fieldByPath(src sources.Source, read, path string) (sources.Field, bool) {
	rd, found := src.ReadNamed(read)
	if !found {
		return sources.Field{}, false
	}
	i := slices.IndexFunc(rd.Fields, func(f sources.Field) bool { return f.Path == path })
	if i < 0 {
		return sources.Field{}, false
	}
	return rd.Fields[i], true
}

func decodeWatch(req stacksdk.Request) (valuewatch.Watch, string) {
	var w valuewatch.Watch
	if len(req.Body) > maxBody {
		return w, "the request is too large"
	}
	if err := json.Unmarshal(req.Body, &w); err != nil {
		return w, "the request must be a JSON object"
	}
	w = w.Normalize()
	if err := w.Validate(); err != nil {
		return w, strings.TrimPrefix(err.Error(), valuewatch.ErrInvalid.Error()+": ")
	}
	return w, ""
}

func (s *Stack) saveWatches(ctx context.Context, list []valuewatch.Watch) error {
	doc, err := json.Marshal(map[string][]valuewatch.Watch{"value_watches": list})
	if err != nil {
		return err
	}
	return s.w.config.Save(ctx, doc)
}

func (s *Stack) watchesAdd(ctx context.Context, req stacksdk.Request) stacksdk.Response {
	w, msg := decodeWatch(req)
	if msg != "" {
		return failure(http.StatusBadRequest, msg)
	}
	s.mcpMu.Lock()
	defer s.mcpMu.Unlock()
	set := s.w.settings(ctx)
	switch {
	case slices.ContainsFunc(set.ValueWatches, func(o valuewatch.Watch) bool { return o.ID == w.ID }):
		return failure(http.StatusConflict, "a watch with that name is already listed")
	case len(set.ValueWatches) >= valuewatch.MaxWatches:
		return failure(http.StatusBadRequest, fmt.Sprintf("at most %d watches can be listed", valuewatch.MaxWatches))
	}
	if err := s.checkWatch(set, w); err != nil {
		return failure(http.StatusBadRequest, err.Error())
	}
	if err := s.saveWatches(ctx, append(slices.Clone(set.ValueWatches), w)); err != nil {
		return failure(http.StatusInternalServerError, "failed to save the watch")
	}
	resp := ok(w)
	resp.Status = http.StatusCreated
	return resp
}

func (s *Stack) watchesChange(ctx context.Context, req stacksdk.Request) stacksdk.Response {
	w, msg := decodeWatch(req)
	if msg != "" {
		return failure(http.StatusBadRequest, msg)
	}
	s.mcpMu.Lock()
	defer s.mcpMu.Unlock()
	set := s.w.settings(ctx)
	at := slices.IndexFunc(set.ValueWatches, func(o valuewatch.Watch) bool { return o.ID == w.ID })
	if at < 0 {
		return failure(http.StatusNotFound, "no watch with that name")
	}
	if err := s.checkWatch(set, w); err != nil {
		return failure(http.StatusBadRequest, err.Error())
	}
	list := slices.Clone(set.ValueWatches)
	list[at] = w
	if err := s.saveWatches(ctx, list); err != nil {
		return failure(http.StatusInternalServerError, "failed to save the watch")
	}
	// A changed line starts clean: it is looked at again at once and is not held to what the old line had said.
	s.vals.forget(w.ID)
	return ok(w)
}

func (s *Stack) watchesRemove(ctx context.Context, req stacksdk.Request) stacksdk.Response {
	query, err := url.ParseQuery(req.Query)
	id := query.Get("id")
	if err != nil || id == "" {
		return failure(http.StatusBadRequest, "the name of the watch to remove is required")
	}
	s.mcpMu.Lock()
	defer s.mcpMu.Unlock()
	set := s.w.settings(ctx)
	at := slices.IndexFunc(set.ValueWatches, func(o valuewatch.Watch) bool { return o.ID == id })
	if at < 0 {
		return failure(http.StatusNotFound, "no watch with that name")
	}
	if err := s.saveWatches(ctx, slices.Delete(slices.Clone(set.ValueWatches), at, at+1)); err != nil {
		return failure(http.StatusInternalServerError, "failed to remove the watch")
	}
	s.vals.forget(id)
	return stacksdk.Response{Status: http.StatusNoContent}
}

// forget drops the state and the last look of one watch.
func (b *valueBook) forget(id string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.load()
	if _, had := b.state[id]; had {
		delete(b.state, id)
		b.write()
	}
	delete(b.checked, id)
	delete(b.seen, id)
}
