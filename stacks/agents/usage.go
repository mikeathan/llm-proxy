package agents

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"llm-proxy-stacks/sdk"
)

// Use of the owner's services (ADR-0110): when each saved source, panel and MCP server was last used, kept in memory and written to a small
// local file on a coarse timer (and once at stop). Nothing leaves this computer and nothing is read to count: a use is one map update. An
// item unused for staleAfter is shown as idle beside its remove control, never removed by itself, and the owner may pin it to say "keep".
const (
	// UsageFile is the usage file in the data folder.
	UsageFile = "agent-usage.json"
	// RouteKeep pins or unpins an item (POST {kind, name, keep}); an ordinary signed-in request, since it only silences a hint.
	RouteKeep = "/admin/api/agents/keep"

	// staleAfter is how long an item may go unused before it is shown as idle.
	staleAfter = 30 * 24 * time.Hour
	// usageFlushEvery is how often a changed usage file is written; tickEvery is the loop's own period, which the value watches use too.
	usageFlushEvery = 10 * time.Minute
	tickEvery       = time.Minute
)

// useEntry is what is kept for one item. First is when the stack first saw it, so an item saved before this existed starts its idle clock then.
type useEntry struct {
	First  time.Time `json:"first"`
	Last   time.Time `json:"last,omitzero"`
	Count  int       `json:"count,omitempty"`
	Pinned bool      `json:"pinned,omitempty"`
}

type usageDoc struct {
	Items map[string]*useEntry `json:"items"`
}

type usageBook struct {
	mu     sync.Mutex
	m      map[string]*useEntry
	loaded bool
	dirty  bool
	// touched is set by a use and cleared by a write: the stop hook writes only when a use is waiting, never to start a clock.
	touched bool
	dir     stacksdk.DataDir
	log     stacksdk.Logger
}

func useKey(kind, name string) string { return kind + "/" + name }

// load reads the file once. A file that cannot be understood is set aside and the book starts empty: a count is not worth refusing for.
func (u *usageBook) load() {
	if u.loaded || u.dir == nil {
		return
	}
	u.loaded = true
	u.m = map[string]*useEntry{}
	data, err := u.dir.Read(UsageFile)
	if err != nil {
		if stacksdk.CodeOf(err) != stacksdk.CodeNotFound {
			u.warn(err)
		}
		return
	}
	var doc usageDoc
	if err := json.Unmarshal(data, &doc); err != nil {
		u.warn(errors.Join(fmt.Errorf("failed to decode the usage file: %w", err), u.dir.Quarantine(UsageFile)))
		return
	}
	if doc.Items != nil {
		u.m = doc.Items
	}
}

func (u *usageBook) warn(err error) {
	if u.log != nil {
		u.log.Log(stacksdk.LevelWarn, "usage", "error", err.Error())
	}
}

// touch notes a use. It is one map update under a mutex: the read path pays nothing else.
func (u *usageBook) touch(kind, name string, now time.Time) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.load()
	if u.m == nil {
		return
	}
	e := u.m[useKey(kind, name)]
	if e == nil {
		e = &useEntry{First: now}
		u.m[useKey(kind, name)] = e
	}
	e.Last, e.Count, u.dirty, u.touched = now, e.Count+1, true, true
}

// idleDays is how many whole days an item has gone unused, once that is past staleAfter; 0 means in use, pinned or too new to say.
func (u *usageBook) idleDays(kind, name string, now time.Time) int {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.load()
	e := u.m[useKey(kind, name)]
	if e == nil || e.Pinned {
		return 0
	}
	since := e.Last
	if since.IsZero() || e.First.After(since) {
		since = e.First
	}
	if idle := now.Sub(since); idle >= staleAfter {
		return int(idle / (24 * time.Hour))
	}
	return 0
}

func (u *usageBook) pinned(kind, name string) bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.load()
	e := u.m[useKey(kind, name)]
	return e != nil && e.Pinned
}

// pin sets or clears the keep mark and writes at once: it is the owner's own action and rare.
func (u *usageBook) pin(kind, name string, keep bool, now time.Time) error {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.load()
	if u.m == nil {
		return errors.New("the usage file is not available")
	}
	e := u.m[useKey(kind, name)]
	if e == nil {
		e = &useEntry{First: now}
		u.m[useKey(kind, name)] = e
	}
	e.Pinned, u.dirty = keep, true
	return u.write()
}

// flush drops entries for items that no longer exist, starts the clock for items it has not seen, and writes when something changed.
func (u *usageBook) flush(live []string, now time.Time, final bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.load()
	if u.m == nil {
		return
	}
	if final {
		// At stop only what was used is written: the clocks of new items start at the next tick, and nothing is written for a stack that was
		// only started and stopped.
		if u.touched {
			if err := u.write(); err != nil {
				u.warn(err)
			}
		}
		return
	}
	for k := range u.m {
		if !slices.Contains(live, k) {
			delete(u.m, k)
			u.dirty = true
		}
	}
	for _, k := range live {
		if u.m[k] == nil {
			u.m[k], u.dirty = &useEntry{First: now}, true
		}
	}
	if u.dirty {
		if err := u.write(); err != nil {
			u.warn(err)
		}
	}
}

func (u *usageBook) write() error {
	data, err := json.Marshal(usageDoc{Items: u.m})
	if err != nil {
		return fmt.Errorf("failed to encode the usage file: %w", err)
	}
	if err := u.dir.Write(UsageFile, data); err != nil {
		return fmt.Errorf("failed to save the usage file: %w", err)
	}
	u.dirty, u.touched = false, false
	return nil
}

// liveKeys are the usage keys of everything saved now.
func liveKeys(set settings) []string {
	var out []string
	for _, src := range set.Sources {
		out = append(out, useKey(kindSource, src.Name))
	}
	for _, p := range set.Panels {
		out = append(out, useKey(kindPanel, p.ID))
	}
	for _, srv := range set.MCPServers {
		out = append(out, useKey(kindServer, srv.Name))
	}
	return out
}

// tick is the loop's minute: the widgets that finished, the value watches that are due, then the usage file when ten minutes have passed.
func (s *Stack) tick(ctx context.Context) {
	s.captureDrafts(ctx, s.toolsNow())
	s.checkValueWatches(ctx)
	if now := s.now(); now.Sub(s.lastFlush) >= usageFlushEvery {
		s.flushUsage(ctx)
		s.lastFlush = now
	}
}

// flushUsage writes the usage file; the loop's tick and the stop hook call it.
func (s *Stack) flushUsage(ctx context.Context) {
	s.use.flush(liveKeys(s.settingsNow(ctx)), s.now(), false)
}

// serverOfTool is the server a tool name such as mcp__files__echo belongs to.
func serverOfTool(tool string) string {
	parts := strings.SplitN(tool, "__", 3)
	if len(parts) == 3 && parts[0] == "mcp" {
		return parts[1]
	}
	return ""
}

type keepBody struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
	Keep bool   `json:"keep"`
}

// handleKeep answers RouteKeep; found is false for any other request.
func (s *Stack) handleKeep(ctx context.Context, req stacksdk.Request) (stacksdk.Response, bool) {
	if req.Path != RouteKeep {
		return stacksdk.Response{}, false
	}
	if req.Method == http.MethodGet {
		return s.idleList(ctx), true
	}
	if req.Method != http.MethodPost {
		return stacksdk.Response{}, false
	}
	var b keepBody
	if err := json.Unmarshal(req.Body, &b); err != nil || b.Name == "" {
		return failure(http.StatusBadRequest, "kind, name and keep are required"), true
	}
	if !slices.Contains(liveKeys(s.settingsNow(ctx)), useKey(b.Kind, b.Name)) {
		return failure(http.StatusNotFound, "nothing saved has that kind and name"), true
	}
	if err := s.use.pin(b.Kind, b.Name, b.Keep, s.now()); err != nil {
		return failure(http.StatusInternalServerError, "failed to save the choice"), true
	}
	return ok(map[string]any{"kind": b.Kind, "name": b.Name, "keep": b.Keep}), true
}

// idleItem is one saved item the screen marks: Idle is the days unused (0 when it is only kept).
type idleItem struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
	Days int    `json:"idle_days,omitempty"`
	Kept bool   `json:"kept,omitempty"`
}

// idleList lists every saved item that is idle or kept; the screen merges it into the lists it already has.
func (s *Stack) idleList(ctx context.Context) stacksdk.Response {
	set, now := s.settingsNow(ctx), s.now()
	items := []idleItem{}
	add := func(kind, name string) {
		days, kept := s.use.idleDays(kind, name, now), s.use.pinned(kind, name)
		if days > 0 || kept {
			items = append(items, idleItem{Kind: kind, Name: name, Days: days, Kept: kept})
		}
	}
	for _, src := range set.Sources {
		add(kindSource, src.Name)
	}
	for _, p := range set.Panels {
		add(kindPanel, p.ID)
	}
	for _, srv := range set.MCPServers {
		add(kindServer, srv.Name)
	}
	return ok(map[string]any{"items": items, "idle_after_days": int(staleAfter / (24 * time.Hour))})
}
