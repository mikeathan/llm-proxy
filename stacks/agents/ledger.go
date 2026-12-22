package agents

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"sync"
	"time"

	"llm-proxy-stacks/agents/panels"
	"llm-proxy-stacks/agents/sources"
	"llm-proxy-stacks/sdk"
)

// The change ledger (ADR-0110): every save of a source or a panel appends what it was and what it became, and the owner can undo the latest
// one. It is a local file of the stack's own, written only when the owner saves, so it costs no prompt, no model call and no background work.
const (
	// LedgerFile is the ledger's file in the data folder.
	LedgerFile = "agent-ledger.json"
	// RouteChanges lists the latest changes (GET, an ordinary signed-in read), deletes a removed item for good (DELETE, ledger_forget.go) and, at RouteUndo, undoes the one named by its time (POST, step-up):
	// only the latest change of an item can be undone, so an Undo button pressed late never reverses a change someone else made since.
	RouteChanges = "/admin/api/agents/changes"
	RouteUndo    = "/admin/api/agents/changes/undo"

	// maxChanges bounds the ledger: the oldest entry goes first. One press can remove every script and every panel that showed only them, and each is
	// its own entry, so it holds at least that many: a removal must never push its own Undo out.
	maxChanges = MaxScripts + panels.MaxPanels + 4
	// maxChangeBytes bounds one entry's two copies; a larger item is noted as changed but cannot be undone.
	maxChangeBytes = 32 * 1024

	ledgerSources = "http_sources"
	ledgerPanels  = "panels"
	ledgerScripts = "scripts"
)

// change is one entry. Before and After hold the item as saved, with a source's sealed sign-in value taken out: the ledger never holds a key,
// sealed or not, so removing a source removes its key for good and an undo asks for it again.
type change struct {
	At     time.Time       `json:"at"`
	Key    string          `json:"key"`
	Name   string          `json:"name"`
	Action string          `json:"action"`
	Before json.RawMessage `json:"before,omitempty"`
	After  json.RawMessage `json:"after,omitempty"`
	// Kept is true when the item was too large to keep, so the entry shows but cannot be undone.
	Kept bool `json:"too_large,omitempty"`
}

// The actions of an entry, in the words the screen shows.
const (
	actionAdded   = "added"
	actionChanged = "changed"
	actionRemoved = "removed"
)

type ledgerDoc struct {
	Changes []change `json:"changes"`
}

// ledger is the file of changes. Its mutex is separate from mcpMu: a route holds mcpMu while it saves, and the ledger is read and written inside
// that, never the other way round.
type ledger struct {
	mu  sync.Mutex
	dir stacksdk.DataDir
	log stacksdk.Logger
}

func (l *ledger) read() (ledgerDoc, error) {
	data, err := l.dir.Read(LedgerFile)
	if stacksdk.CodeOf(err) == stacksdk.CodeNotFound {
		return ledgerDoc{}, nil
	}
	if err != nil {
		return ledgerDoc{}, fmt.Errorf("failed to read the change ledger: %w", err)
	}
	var doc ledgerDoc
	if err := json.Unmarshal(data, &doc); err != nil {
		err = fmt.Errorf("failed to decode the change ledger: %w", err)
		if qerr := l.dir.Quarantine(LedgerFile); qerr != nil {
			err = errors.Join(err, qerr)
		}
		return ledgerDoc{}, err
	}
	return doc, nil
}

func (l *ledger) write(doc ledgerDoc) error {
	data, err := json.Marshal(doc)
	if err != nil {
		return fmt.Errorf("failed to encode the change ledger: %w", err)
	}
	if err := l.dir.Write(LedgerFile, data); err != nil {
		return fmt.Errorf("failed to save the change ledger: %w", err)
	}
	return nil
}

// append adds entries, newest last, and keeps the newest maxChanges. A ledger that cannot be written is logged and never stops the save it
// describes: it is a record, not a gate. (Undo is the opposite: it fails closed.)
func (l *ledger) append(entries []change) {
	if l == nil || l.dir == nil || len(entries) == 0 {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	doc, err := l.read()
	if err != nil {
		l.warn(err)
	}
	doc.Changes = append(doc.Changes, entries...)
	if over := len(doc.Changes) - maxChanges; over > 0 {
		doc.Changes = slices.Delete(doc.Changes, 0, over)
	}
	if err := l.write(doc); err != nil {
		l.warn(err)
	}
}

func (l *ledger) warn(err error) {
	if l.log != nil {
		l.log.Log(stacksdk.LevelWarn, "change ledger", "error", err.Error())
	}
}

// scrubSource is a source as the ledger keeps it: no sealed sign-in value.
func scrubSource(s sources.Source) sources.Source {
	s.Auth.Sealed = ""
	return s
}

// diffChanges lists what a save changed, by name: items new in next, items gone, and items whose kept form differs.
func diffChanges[T any](key string, before, after []T, nameOf func(T) string, scrub func(T) T, now time.Time) []change {
	var out []change
	for _, a := range after {
		i := slices.IndexFunc(before, func(b T) bool { return nameOf(b) == nameOf(a) })
		if i < 0 {
			out = append(out, newChange(key, nameOf(a), actionAdded, nil, scrub(a), now))
			continue
		}
		old, cur := scrub(before[i]), scrub(a)
		ob, _ := json.Marshal(old)
		cb, _ := json.Marshal(cur)
		if string(ob) != string(cb) {
			out = append(out, newChange(key, nameOf(a), actionChanged, old, cur, now))
		}
	}
	for _, b := range before {
		if !slices.ContainsFunc(after, func(a T) bool { return nameOf(a) == nameOf(b) }) {
			out = append(out, newChange(key, nameOf(b), actionRemoved, scrub(b), nil, now))
		}
	}
	return out
}

func newChange(key, name, action string, before, after any, now time.Time) change {
	c := change{At: now.UTC(), Key: key, Name: name, Action: action}
	var bb, ab []byte
	if before != nil {
		bb, _ = json.Marshal(before)
	}
	if after != nil {
		ab, _ = json.Marshal(after)
	}
	if len(bb)+len(ab) > maxChangeBytes {
		c.Kept = true
		return c
	}
	c.Before, c.After = bb, ab
	return c
}

func sourceName(s sources.Source) string    { return s.Name }
func panelName(p panels.Panel) string       { return p.ID }
func keepPanel(p panels.Panel) panels.Panel { return p }
func scriptID(sc savedScript) string        { return sc.ID }
func keepScript(sc savedScript) savedScript { return sc }

// recordSources and recordPanels note a save the owner just made, when it changed something.
func (s *Stack) recordSources(before, after []sources.Source) {
	s.led.append(diffChanges(ledgerSources, before, after, sourceName, scrubSource, s.now()))
}

func (s *Stack) recordPanels(before, after []panels.Panel) {
	s.led.append(diffChanges(ledgerPanels, before, after, panelName, keepPanel, s.now()))
}

func (s *Stack) recordScripts(before, after []savedScript) {
	s.led.append(diffChanges(ledgerScripts, before, after, scriptID, keepScript, s.now()))
}

// changeView is an entry as the screen shows it: no item, only what happened. Undoable is true for the latest change of its item.
type changeView struct {
	At       time.Time `json:"at"`
	Kind     string    `json:"kind"`
	Name     string    `json:"name"`
	Action   string    `json:"action"`
	Undoable bool      `json:"undoable"`
}

func kindOf(key string) string {
	switch key {
	case ledgerPanels:
		return "panel"
	case ledgerScripts:
		return "script"
	}
	return "source"
}

// handleChanges answers the ledger routes; found is false for any other request.
func (s *Stack) handleChanges(ctx context.Context, req stacksdk.Request) (stacksdk.Response, bool) {
	switch req.Method + " " + req.Path {
	case http.MethodGet + " " + RouteChanges:
		return s.changesList(), true
	case http.MethodDelete + " " + RouteChanges:
		if s.toolsNow() == nil {
			return failure(http.StatusServiceUnavailable, "the agents stack is not running"), true
		}
		return s.forgetRemoved(ctx, req), true
	case http.MethodPost + " " + RouteUndo:
		t := s.toolsNow()
		if t == nil {
			return failure(http.StatusServiceUnavailable, "the agents stack is not running"), true
		}
		return s.undoChange(ctx, t, req), true
	}
	return stacksdk.Response{}, false
}

func (s *Stack) changesList() stacksdk.Response {
	if s.toolsNow() == nil {
		return failure(http.StatusServiceUnavailable, "the agents stack is not running")
	}
	s.led.mu.Lock()
	doc, err := s.led.read()
	s.led.mu.Unlock()
	if err != nil {
		return failure(http.StatusInternalServerError, "failed to read the change ledger")
	}
	views := make([]changeView, 0, len(doc.Changes))
	for i := len(doc.Changes) - 1; i >= 0; i-- {
		c := doc.Changes[i]
		views = append(views, changeView{At: c.At, Kind: kindOf(c.Key), Name: c.Name, Action: c.Action, Undoable: latestOfItem(doc.Changes, i) && !c.Kept})
	}
	return ok(map[string]any{"changes": views})
}

// latestOfItem says whether entry i is the newest one for its item (same kind and name).
func latestOfItem(list []change, i int) bool {
	return !slices.ContainsFunc(list[i+1:], func(o change) bool { return o.Key == list[i].Key && o.Name == list[i].Name })
}

// undoChange reverses the entry named by its time in the body, only if it is the latest change of its item, and only when the item is still as
// that entry left it: an item changed since is never overwritten with an older copy. It holds the same lock as the routes it reverses and fails
// closed if the ledger cannot be read.
func (s *Stack) undoChange(ctx context.Context, t *toolsState, req stacksdk.Request) stacksdk.Response {
	var body undoRequest
	if len(req.Body) > maxBody || json.Unmarshal(req.Body, &body) != nil || body.At.IsZero() || body.Kind == "" || body.Name == "" {
		return failure(http.StatusBadRequest, "name the change to undo by its time, kind and name")
	}
	s.mcpMu.Lock()
	defer s.mcpMu.Unlock()
	s.led.mu.Lock()
	defer s.led.mu.Unlock()
	doc, err := s.led.read()
	if err != nil {
		return failure(http.StatusInternalServerError, "failed to read the change ledger")
	}
	at, refusal := undoableEntry(doc.Changes, body)
	if refusal != nil {
		return *refusal
	}
	c := doc.Changes[at]
	note, err := s.reverse(ctx, t, c)
	if err != nil {
		return undoFailure(err)
	}
	doc.Changes = slices.Delete(doc.Changes, at, at+1)
	if err := s.led.write(doc); err != nil {
		s.led.warn(err)
	}
	words := map[string]string{actionAdded: "removed", actionChanged: "put back as it was", actionRemoved: "added back"}[c.Action]
	return ok(map[string]any{"undone": fmt.Sprintf("The %s %q was %s.", kindOf(c.Key), c.Name, words), "note": note})
}

// undoRequest names the change to undo by its time, kind (source or panel) and name: one save can write several items at the same instant, so the
// time alone is not enough.
type undoRequest struct {
	At   time.Time `json:"at"`
	Kind string    `json:"kind"`
	Name string    `json:"name"`
}

// undoableEntry finds the entry made at that time, of that item, and says in words why it cannot be undone: it is gone from the list, it is not the latest change
// of its item, or it was too large to keep.
func undoableEntry(list []change, want undoRequest) (int, *stacksdk.Response) {
	i := slices.IndexFunc(list, func(c change) bool { return c.At.Equal(want.At) && kindOf(c.Key) == want.Kind && c.Name == want.Name })
	var refusal stacksdk.Response
	switch {
	case i < 0:
		refusal = failure(http.StatusNotFound, "that change is no longer in the list")
	case !latestOfItem(list, i):
		refusal = failure(http.StatusConflict, "it was changed again after that, so this change cannot be undone")
	case list[i].Kept:
		refusal = failure(http.StatusConflict, "that change was too large to keep, so it cannot be undone")
	default:
		return i, nil
	}
	return i, &refusal
}

// reverse puts one entry's item back; the note asks for a key again when a removed source had one.
func (s *Stack) reverse(ctx context.Context, t *toolsState, c change) (string, error) {
	switch c.Key {
	case ledgerSources:
		return s.undoSource(ctx, t, c)
	case ledgerPanels:
		return "", s.undoPanel(ctx, t, c)
	case ledgerScripts:
		return "", s.undoScript(ctx, c)
	}
	return "", errUndoUnknown
}

var (
	errUndoUnknown  = errors.New("that change cannot be undone")
	errChangedSince = errors.New("it was changed after that, so the older copy would overwrite newer work: change it by hand")
	errUndoSave     = errors.New("failed to save")
	// errScriptCannotReturn is the one reason a removed script does not come back: its source is not on, or the list is full.
	errScriptCannotReturn = errors.New("the script's source is not on, or the scripts are full: switch the source on or remove a script first")
)

func undoFailure(err error) stacksdk.Response {
	switch {
	case errors.Is(err, errChangedSince):
		return failure(http.StatusConflict, err.Error())
	case errors.Is(err, errUndoSave):
		return failure(http.StatusInternalServerError, "failed to undo the change")
	}
	return failure(http.StatusBadRequest, err.Error())
}

// sameKept says whether the item in the list is the one the entry left: compared as the ledger keeps it.
func sameKept(have any, want json.RawMessage) bool {
	hb, _ := json.Marshal(have)
	return string(hb) == string(want)
}

func (s *Stack) undoSource(ctx context.Context, t *toolsState, c change) (string, error) {
	list := s.w.settings(ctx).Sources
	at := slices.IndexFunc(list, func(o sources.Source) bool { return o.Name == c.Name })
	if err := checkLeft(at >= 0, func() bool { return sameKept(scrubSource(list[at]), c.After) }, c.Action); err != nil {
		return "", err
	}
	next := slices.Clone(list)
	var note string
	if c.Action == actionAdded {
		next = slices.Delete(next, at, at+1)
	} else {
		before, n, err := restoredSource(list, at, c)
		if err != nil {
			return "", err
		}
		note = n
		if next, err = placeSource(next, at, before); err != nil {
			return "", err
		}
	}
	if err := s.persistSources(ctx, t, next); err != nil {
		return "", errUndoSave
	}
	return note, nil
}

// restoredSource is the older copy of a source from an entry, with the current stored key kept when the sign-in is unchanged; the note asks for
// the key again when it cannot be kept.
func restoredSource(list []sources.Source, at int, c change) (sources.Source, string, error) {
	var before sources.Source
	if err := json.Unmarshal(c.Before, &before); err != nil {
		return before, "", errUndoUnknown
	}
	if at >= 0 && keepsKey(list[at], before) {
		before.Auth.Sealed = list[at].Auth.Sealed
	}
	var note string
	if before.Auth.NeedsSecret() && before.Auth.Sealed == "" {
		note = "Type the sign-in value again: a key is never kept in the ledger."
	}
	if err := before.Validate(); err != nil {
		return before, "", fmt.Errorf("the older copy is no longer valid: %w", err)
	}
	return before, note, nil
}

// placeSource puts a restored source back at its place in the list, or at the end when it was removed.
func placeSource(next []sources.Source, at int, s sources.Source) ([]sources.Source, error) {
	if at >= 0 {
		next[at] = s
		return next, nil
	}
	if len(next) >= sources.MaxSources {
		return nil, errors.New("at most 32 sources can be listed: remove one first")
	}
	return append(next, s), nil
}

// keepsKey says whether the stored sign-in of the current source may stay on the restored one: the same way of signing in to the same host,
// the rule a normal edit follows (keptOrNewSecret).
func keepsKey(cur, before sources.Source) bool {
	return cur.Auth.Kind == before.Auth.Kind && cur.Auth.Header == before.Auth.Header && sameHost(cur.URL, before.URL)
}

// undoScript puts a script back as an entry left it. A removed script comes back from its own copy in the entry (code and shape included), takes its
// place off the shelf of removed ones, and is refused when its source is gone or the list is full, as a restore is. It uses persistScripts directly,
// since it ends the entry it reverses instead of adding one.
func (s *Stack) undoScript(ctx context.Context, c change) error {
	set := s.w.settings(ctx)
	at := slices.IndexFunc(set.Scripts, func(o savedScript) bool { return o.ID == c.Name })
	if err := checkLeft(at >= 0, func() bool { return sameKept(set.Scripts[at], c.After) }, c.Action); err != nil {
		return err
	}
	next, shelf := slices.Clone(set.Scripts), set.RemovedScripts
	switch c.Action {
	case actionAdded:
		// An undone save is a removal: the code goes on the shelf, so it is not lost with the ledger entry.
		shelf = shelve(shelf, next[at])
		next = slices.Delete(next, at, at+1)
	default:
		var before savedScript
		if err := json.Unmarshal(c.Before, &before); err != nil {
			return errUndoUnknown
		}
		if at >= 0 {
			next[at] = before
		} else {
			if _, refusal := checkScriptSave(set, scriptSave{Source: before.Source, Read: before.Read, Only: before.only(), calls: before.Calls}); refusal != nil {
				return errScriptCannotReturn
			}
			next = append(next, before)
			shelf = slices.DeleteFunc(slices.Clone(shelf), func(o savedScript) bool { return o.ID == before.ID })
		}
	}
	if err := s.persistScripts(ctx, next, shelf); err != nil {
		return errUndoSave
	}
	return nil
}

func (s *Stack) undoPanel(ctx context.Context, t *toolsState, c change) error {
	list := s.w.settings(ctx).Panels
	at := slices.IndexFunc(list, func(o panels.Panel) bool { return o.ID == c.Name })
	if err := checkLeft(at >= 0, func() bool { return sameKept(list[at], c.After) }, c.Action); err != nil {
		return err
	}
	next := slices.Clone(list)
	switch c.Action {
	case actionAdded:
		next = slices.Delete(next, at, at+1)
	default:
		var before panels.Panel
		if err := json.Unmarshal(c.Before, &before); err != nil {
			return errUndoUnknown
		}
		if at >= 0 {
			next[at] = before
		} else {
			next = append(next, before)
		}
	}
	if err := s.persistPanels(ctx, t, next); err != nil {
		return errUndoSave
	}
	return nil
}

// checkLeft is the "still as the entry left it" test: a removed item must still be absent; any other must be present and equal.
func checkLeft(present bool, same func() bool, action string) error {
	if action == actionRemoved {
		if present {
			return errChangedSince
		}
		return nil
	}
	if !present || !same() {
		return errChangedSince
	}
	return nil
}
