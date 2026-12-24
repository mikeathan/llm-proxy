// Package newsroom is the Newsroom stack: it follows watches the owner names, reads their sources on a timer, keeps what is new in a feed and, for a
// watch with a channel, hands the core a notice to send through the Notice port (the stack never sends; the core words and sends it).
// The reading, the ledger and the feed are in package watches; this file is the stack's one lifecycle place: the timer loop, the module switch, the
// routes and the tools.
package newsroom

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"llm-proxy-stacks/newsroom/brief"
	"llm-proxy-stacks/newsroom/sources"
	"llm-proxy-stacks/newsroom/watches"
	"llm-proxy-stacks/sdk"
)

// The ids of the stack, its two modules, its settings document and its files.
const (
	ID            = "newsroom"
	ModuleID      = "watches"
	BriefModuleID = "briefs"
	SettingsKey   = "newsroom"
	WatchesFile   = "watches.json"
	BriefsFile    = brief.FileName
	BriefPoolFile = brief.PoolFileName
)

// The routes the Newsroom screen reads, and the tools the assistant calls.
const (
	RouteWatches = "/admin/api/newsroom/watches"
	RouteWatch   = "/admin/api/newsroom/watches/{id}"
	RouteRun     = "/admin/api/newsroom/watches/{id}/run"
	RouteFeed    = "/admin/api/newsroom/feed"
	RouteRead    = "/admin/api/newsroom/feed/read"
	RouteClear   = "/admin/api/newsroom/feed/clear"
	RouteUnread  = "/admin/api/newsroom/feed/unread"
	RouteKeep    = "/admin/api/newsroom/feed/keep"
	// RouteSkip takes alerts out of the feed: the owner says they are not for them ("Not for me").
	RouteSkip = "/admin/api/newsroom/feed/skip"
	// RouteReadToday lists what the watches read (with a count per reason); RouteReadTodayClear empties that list and nothing else.
	RouteReadToday      = "/admin/api/newsroom/feed/read-today"
	RouteReadTodayClear = "/admin/api/newsroom/feed/read-today/clear"

	ToolFollow = "newsroom_follow"
	ToolList   = "newsroom_watches"
)

// TickEvery is how often the loop looks for watches that are due; each watch keeps its own interval (at least watches.MinInterval).
const TickEvery = time.Minute

// retryAfter is how long a source that did not answer is left before it is asked once more.
const retryAfter = 3 * time.Second

// MaxFetchBody is the most of one answer the stack reads, so the core can allow it: a feed that carries whole articles is over the usual ceiling.
const MaxFetchBody = sources.MaxFeedBody

// feedDays is how many days one feed answer carries.
const feedDays = 30

// Settings is the stack's settings document. Disabled is the Watches module's switch and BriefsDisabled the Briefs module's, each stored as an "off" flag
// so a fresh install is on.
type Settings struct {
	Timezone       string `json:"timezone,omitempty"`
	Disabled       bool   `json:"disabled,omitempty"`
	BriefsDisabled bool   `json:"briefs_disabled,omitempty"`
	// ModelCallsPerDay is the stack's daily limit of model calls, watches and briefs together; zero means DefaultModelCalls.
	ModelCallsPerDay int `json:"model_calls_per_day,omitempty"`
}

// Stack is the Newsroom stack.
type Stack struct {
	mu     sync.Mutex
	h      stacksdk.Host
	store  *watches.Store
	runner *watches.Runner
	// briefs and collector are the Brief module; the collector is nil when the core gave no schedule port.
	briefs    *brief.Store
	collector *brief.Collector
	publisher *brief.Publisher
	// jobs are the editions being written by hand, each in its own goroutine (briefroutes.go).
	jobs brief.Jobs
	// checks are the watches being checked by hand, and how the last such checks ended (watchchecks.go).
	checks map[int64]check
	cancel context.CancelFunc
	// run is the stack's lifecycle context while it runs; bg counts every goroutine started under it (the two loops and the writes by hand), so Stop
	// waits for all of them. A goroutine is started only under s.mu while cancel is set, so none is added after Stop began waiting.
	run         context.Context
	bg          *sync.WaitGroup
	lastRun     time.Time
	lastCollect time.Time
	// lookups remembers recent look-up answers and keeps them polite (sourceroutes.go).
	lookups *lookupCache
	// tick is the loop's period; a test shortens it.
	tick time.Duration
}

// New returns the stack.
func New() *Stack { return &Stack{tick: TickEvery, lookups: newLookupCache()} }

// Manifest declares the stack as data.
func (s *Stack) Manifest() stacksdk.Manifest {
	return stacksdk.Manifest{
		ID: ID, Title: "Newsroom", Purpose: "Follow watches you care about, and read editions of the news you choose.",
		Layers: []stacksdk.Layer{
			{ID: "follow", Title: "Follow", Purpose: "What you follow and what changed"},
			{ID: "brief", Title: "Brief", Purpose: "Editions of the news you choose, made on your schedule"},
		},
		Modules: []stacksdk.ModuleSpec{{
			ID: ModuleID, Title: "Watches", Purpose: "Read the sources of each watch you follow and keep what is new.", Layer: "follow", Sends: stacksdk.SendsInternet,
			About: stacksdk.About{
				Watches:  "The feeds, pages and channels you add to a watch, on the interval you chose.",
				Never:    "It does not send a message itself, and it does not announce what was already there when you added a watch.",
				ShowsUp:  "In the Newsroom feed and, for a watch with a channel, as a message the core words and sends.",
				Settings: true,
			},
		}, {
			ID: BriefModuleID, Title: "Briefs", Purpose: "Collect the headlines of the topics you choose through the day, for the editions you set up.", Layer: "brief", Sends: stacksdk.SendsInternet,
			About: stacksdk.About{
				Watches:  "The feeds and news searches of each topic you define, every few hours before an edition is due.",
				Never:    "It does not send a message itself, and it asks no model to write anything while it collects.",
				ShowsUp:  "In the Briefs tab of the Newsroom, as the headlines collected for each topic.",
				Settings: true,
			},
		}},
		Tools: []stacksdk.ToolSpec{
			{Name: ToolFollow, Category: "newsroom", Description: "Follow a new watch: a name, what to look for and one or more sources.", Schema: json.RawMessage(followSchema)},
			{Name: ToolList, Category: "newsroom", Description: "List the watches being followed.", Schema: json.RawMessage(`{"type":"object"}`)},
		},
		Routes: []stacksdk.RouteSpec{
			{Method: http.MethodGet, Path: RouteWatches},
			{Method: http.MethodPost, Path: RouteWatches},
			{Method: http.MethodPut, Path: RouteWatch},
			{Method: http.MethodDelete, Path: RouteWatch},
			{Method: http.MethodPost, Path: RouteRun},
			{Method: http.MethodGet, Path: RouteFeed},
			{Method: http.MethodPost, Path: RouteRead},
			{Method: http.MethodPost, Path: RouteClear},
			{Method: http.MethodGet, Path: RouteUnread},
			{Method: http.MethodPost, Path: RouteKeep},
			{Method: http.MethodPost, Path: RouteSkip},
			{Method: http.MethodGet, Path: RouteReadToday},
			{Method: http.MethodPost, Path: RouteReadTodayClear},
			{Method: http.MethodGet, Path: RouteSourceLookup},
			{Method: http.MethodGet, Path: RouteSourceSuggest},
			{Method: http.MethodGet, Path: RouteBriefTopics},
			{Method: http.MethodPost, Path: RouteBriefTopics},
			{Method: http.MethodPut, Path: RouteBriefTopic},
			{Method: http.MethodDelete, Path: RouteBriefTopic},
			{Method: http.MethodPost, Path: RouteBriefCollect},
			{Method: http.MethodGet, Path: RouteBriefEditions},
			{Method: http.MethodPost, Path: RouteBriefEditions},
			{Method: http.MethodPut, Path: RouteBriefEdition},
			{Method: http.MethodDelete, Path: RouteBriefEdition},
			{Method: http.MethodGet, Path: RouteBriefPool},
			{Method: http.MethodPost, Path: RouteBriefMake},
			{Method: http.MethodGet, Path: RouteBriefIssues},
			{Method: http.MethodGet, Path: RouteBriefIssue},
			{Method: http.MethodPost, Path: RouteBriefRead},
			{Method: http.MethodDelete, Path: RouteBriefIssue},
			{Method: http.MethodDelete, Path: RouteBriefOlder},
			{Method: http.MethodGet, Path: RouteBriefLatest},
			{Method: http.MethodGet, Path: RouteBriefSettings},
			{Method: http.MethodPut, Path: RouteBriefSettings},
			{Method: http.MethodGet, Path: RouteBriefSources},
			{Method: http.MethodPost, Path: RouteBriefSources},
			{Method: http.MethodDelete, Path: RouteBriefSource},
			{Method: http.MethodDelete, Path: RouteBriefAll},
			{Method: http.MethodGet, Path: RouteBriefJobs},
		},
		Settings: stacksdk.SettingsSchema{Key: SettingsKey, Version: 1},
		Storage:  []string{WatchesFile, BriefsFile, BriefPoolFile},
		StorageTitles: map[string]string{
			WatchesFile:   "Watches, feed and read list",
			BriefsFile:    "Brief topics and editions",
			BriefPoolFile: "Articles collected for briefs",
		},
		Requires: []string{stacksdk.PortConfig, stacksdk.PortLog, stacksdk.PortDataDir, stacksdk.PortFetch, stacksdk.PortModel, stacksdk.PortNotice, stacksdk.PortSchedule, stacksdk.PortHome, stacksdk.PortDay, stacksdk.PortWeather},
	}
}

// followSchema is the argument schema of ToolFollow.
const followSchema = `{"type":"object","properties":{"name":{"type":"string"},"interval":{"type":"string","description":"for example 1h"},"look_for":{"type":"string","description":"what the owner wants to know about, in their words"},"keywords":{"type":"array","items":{"type":"string"}},"skip":{"type":"array","items":{"type":"string"}},"sources":{"type":"array","items":{"type":"object","properties":{"kind":{"type":"string","enum":["feed","hackernews","mastodon","mastodonuser","newssearch","page","telegram","xsearch"]},"target":{"type":"string"},"instance":{"type":"string"},"label":{"type":"string"}},"required":["kind","target"]}}},"required":["name","sources"]}`

func (s *Stack) settings(ctx context.Context) Settings {
	var set Settings
	if s.h.Config == nil {
		return set
	}
	if raw, err := s.h.Config.Load(ctx); err == nil && len(raw) > 0 {
		_ = json.Unmarshal(raw, &set)
	}
	return set
}

// Start opens the stack's files and runs the timer loop under ctx until ctx ends or Stop is called.
func (s *Stack) Start(ctx context.Context, h stacksdk.Host) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancel != nil {
		return errors.New("the newsroom stack is already running")
	}
	store, err := watches.NewStore(h.DataDir)
	if err != nil {
		return err
	}
	briefs, err := brief.NewStore(h.DataDir)
	if err != nil {
		return err
	}
	run, cancel := context.WithCancel(ctx)
	s.h, s.store, s.briefs = h, store, briefs
	// One registry of readers for the whole stack: a reader's politeness floor holds however many modules read through it.
	readers := &sources.Registry{Fetch: h.Fetch, RetryAfter: retryAfter}
	// A watch with a channel hands its notice to the core, which words and sends it; the feed records every change either way.
	s.runner = &watches.Runner{Store: store, Readers: readers, Notify: noticeSender(h.Notice)}
	// One gate for every model call of the stack: a watch and an edition take turns instead of one being refused.
	var model brief.Model
	if h.Model != nil {
		// Every call of the stack, a watch's analysis and an edition's stories alike, is answered with one JSON object that is parsed and checked
		// (sources.JSONObject), so a model on this computer is held to JSON (stacksdk.ModelRequest.JSON).
		model = modelAdapter{m: newModelGate(h.Model), json: true}
		s.runner.Analyzer = watches.Analyst{Model: model}
	}
	if h.Schedule != nil {
		timing := brief.Timing{Schedule: h.Schedule, Location: func() *time.Location { return s.feedZone(run, "") }}
		s.collector = &brief.Collector{Timing: timing, Store: briefs, Readers: readers}
		s.publisher = &brief.Publisher{Timing: timing, Store: briefs, Model: model, Watches: func(since, until time.Time) []brief.WatchLine { return watchLines(store, since, until) }, Home: homeLines(h.Home), Day: dayReader(h.Day), Weather: weatherReader(h.Weather), Send: briefSender(h.Notice), Refresh: s.refreshBefore(s.collector)}
	}
	s.cancel, s.run, s.bg = cancel, run, &sync.WaitGroup{}
	// The watches and the briefs each have their own loop, so writing an edition (minutes on a local model) never holds up a watch's check.
	runner, collector, publisher := s.runner, s.collector, s.publisher // read here: Stop clears the fields while the loops run
	s.bg.Go(func() { s.watchLoop(run, runner) })
	if collector != nil {
		s.bg.Go(func() { s.briefLoop(run, collector, publisher) })
	}
	return nil
}

// briefSender is the publisher's hook over the core's Notice port: the brief's facts go over as data (the home facts by id and count only) and the core words
// the message. Nil when the host gave no port.
func briefSender(p stacksdk.Notice) func(context.Context, string, stacksdk.BriefNoticeRequest) error {
	if p == nil {
		return nil
	}
	return p.Brief
}

// noticeSender is the runner's delivery hook over the core's Notice port: the notice's facts go over as data and the core words them. A channel the core
// does not accept (not enabled, or no longer) is "no channel" on the row, not a failed send.
func noticeSender(p stacksdk.Notice) watches.Notifier {
	if p == nil {
		return nil // no port was given: a watch with a channel shows "no way to send was set up"
	}
	return func(ctx context.Context, t watches.Watch, n watches.Notice) error {
		req := stacksdk.NoticeRequest{Watch: n.Watch}
		for _, it := range n.Items {
			req.Items = append(req.Items, stacksdk.NoticeItem{Title: it.Title, Link: it.Link})
		}
		for _, c := range n.Changes {
			req.Changes = append(req.Changes, stacksdk.NoticeChange{Item: c.Item, Was: c.Was, Now: c.Now})
		}
		err := p.Send(ctx, t.Channel, req)
		if stacksdk.CodeOf(err) == stacksdk.CodeInvalid {
			return fmt.Errorf("%w: %s", watches.ErrNoChannel, err.Error())
		}
		return err
	}
}

// every runs pass on each tick until ctx ends. The stack's background work is its two loops, both started in Start: the watches while the Watches module is
// on, and the brief collector and publisher while the Briefs module is on.
func (s *Stack) every(ctx context.Context, pass func(Settings)) {
	t := time.NewTicker(s.tick)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			pass(s.settings(ctx))
		}
	}
}

// watchLoop reads the watches that are due.
func (s *Stack) watchLoop(ctx context.Context, r *watches.Runner) {
	s.every(ctx, func(set Settings) {
		if set.Disabled {
			return
		}
		for _, o := range r.Tick(ctx) {
			s.logCheck(o)
		}
		s.mu.Lock()
		s.lastRun = time.Now().UTC()
		s.mu.Unlock()
	})
}

// briefLoop collects the topics that are due, then writes and sends the editions that are due.
func (s *Stack) briefLoop(ctx context.Context, c *brief.Collector, p *brief.Publisher) {
	s.every(ctx, func(set Settings) {
		if set.BriefsDisabled {
			return
		}
		s.collect(ctx, c)
		s.publish(ctx, p)
	})
}

// collect runs one pass of the brief collector and logs what each topic did (the fact of a collection, never a headline).
func (s *Stack) collect(ctx context.Context, c *brief.Collector) {
	outcomes, err := c.Tick(ctx)
	if err != nil {
		s.logLine(stacksdk.LevelWarn, "brief collection failed", "error", err.Error())
	}
	for _, o := range outcomes {
		s.logLine(stacksdk.LevelInfo, "topic collected", "topic", strconv.FormatInt(o.TopicID, 10), "new", strconv.Itoa(o.New), "problems", strconv.Itoa(len(o.Problems)))
	}
	s.mu.Lock()
	s.lastCollect = time.Now().UTC()
	s.mu.Unlock()
}

// publish writes the editions that are due and logs what each took (the fact of an edition, never its text).
func (s *Stack) publish(ctx context.Context, p *brief.Publisher) {
	made, err := p.Tick(ctx)
	if err != nil {
		s.logLine(stacksdk.LevelWarn, "edition failed", "error", err.Error())
	}
	for _, m := range made {
		s.logLine(stacksdk.LevelInfo, "edition made", "edition", strconv.FormatInt(m.EditionID, 10), "model_calls", strconv.Itoa(m.ModelCalls))
	}
	// A summary that could not go is tried again on the next pass; a refusal is the owner's connector setting, kept on the issue (send_state) and said on the Briefs page, not here.
	for _, d := range p.Deliver(ctx) {
		if d.Err != nil && stacksdk.CodeOf(d.Err) != stacksdk.CodeInvalid {
			s.logLine(stacksdk.LevelWarn, "brief summary not sent", "issue", strconv.FormatInt(d.IssueID, 10), "error", d.Err.Error())
		}
	}
}

// Stop ends the loops and any write by hand, and waits for them.
func (s *Stack) Stop(context.Context) error {
	s.mu.Lock()
	cancel, bg := s.cancel, s.bg
	s.cancel, s.run, s.bg, s.store, s.runner, s.briefs, s.collector, s.publisher, s.checks = nil, nil, nil, nil, nil, nil, nil, nil, nil
	s.mu.Unlock()
	if cancel == nil {
		return nil
	}
	cancel()
	bg.Wait()
	return nil
}

// EraseAll removes every watch, the feed, and every topic, edition and collected headline, for a factory reset. It works whether or not the stack is running: a stack that is not running holds
// nothing in memory, and its file is removed by the core.
func (s *Stack) EraseAll() error {
	s.mu.Lock()
	store, briefs := s.store, s.briefs
	s.mu.Unlock()
	if store == nil {
		return nil
	}
	if err := store.Erase(); err != nil {
		return err
	}
	return briefs.Erase()
}

// ErrOff is the refusal of a manual read while the module is switched off: a run reads the internet, so it follows the switch.
var ErrOff = stacksdk.Errorf(stacksdk.CodeUnavailable, "Watches is switched off: switch it on under Stacks")

// ConfigChanged has nothing to re-read: the loop reads the switch on every pass.
func (s *Stack) ConfigChanged(context.Context) error { return nil }

// Status reports whether the module is on and when the loop last ran.
func (s *Stack) Status(ctx context.Context) ([]stacksdk.ModuleStatus, error) {
	s.mu.Lock()
	running, last, lastCollect := s.runner != nil, s.lastRun, s.lastCollect
	s.mu.Unlock()
	if !running {
		return nil, nil
	}
	set := s.settings(ctx)
	return []stacksdk.ModuleStatus{
		{ID: ModuleID, Enabled: !set.Disabled, Every: s.tick, LastRun: last},
		{ID: BriefModuleID, Enabled: !set.BriefsDisabled, Every: s.tick, LastRun: lastCollect},
	}, nil
}

// Findings: the stack offers nothing to the nightly report.
func (s *Stack) Findings(context.Context) ([]stacksdk.StackFinding, error) { return nil, nil }

func (s *Stack) logLine(level stacksdk.Level, msg string, fields ...string) {
	if s.h.Log != nil {
		s.h.Log.Log(level, msg, fields...)
	}
}

func (s *Stack) running() (*watches.Store, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.store == nil {
		return nil, stacksdk.Errorf(stacksdk.CodeUnavailable, "the newsroom stack is not running")
	}
	return s.store, nil
}

type ownerWaitsKey struct{}

// withOwnerWaiting marks the work of a request the owner made and is waiting on, so its model calls say so (stacksdk.ModelRequest.OwnerWaits).
func withOwnerWaiting(ctx context.Context) context.Context {
	return context.WithValue(ctx, ownerWaitsKey{}, true)
}

// modelAdapter gives the SDK's model port the shape the analyst asks for.
type modelAdapter struct {
	m    stacksdk.Model
	json bool // the answer is one JSON object
}

func (a modelAdapter) Complete(ctx context.Context, system, user string) (string, error) {
	ownerWaits, _ := ctx.Value(ownerWaitsKey{}).(bool)
	resp, err := a.m.Complete(ctx, stacksdk.ModelRequest{System: system, User: user, JSON: a.json, OwnerWaits: ownerWaits})
	return resp.Text, err
}

// watchView is a watch as the screen and the tools read it: the interval is a duration string such as "1h", as everywhere else in the service.
type watchView struct {
	watches.Watch
	Interval string `json:"interval"`
	// MaxAge is how old a post may be and still be news, as a duration; a watch saved before the setting existed reads as the default.
	MaxAge string `json:"max_age"`
	// QuietEnd is how long the watch may find nothing before it switches itself off, as a duration; empty means never.
	QuietEnd string `json:"quiet_end,omitempty"`
	// Check is the owner's "Check now" under way, or how the last one ended a moment ago.
	Check *check `json:"check,omitempty"`
}

func view(t watches.Watch, checks map[int64]check) watchView {
	if t.MaxAge == 0 {
		t.MaxAge = watches.DefaultMaxAge
	}
	v := watchView{Watch: t, Interval: t.Interval.String(), MaxAge: t.MaxAge.String()}
	if t.QuietEnd > 0 {
		v.QuietEnd = t.QuietEnd.String()
	}
	if c, ok := checks[t.ID]; ok {
		v.Check = &c
	}
	return v
}

func views(list []watches.Watch, checks map[int64]check) []watchView {
	out := make([]watchView, 0, len(list))
	for _, t := range list {
		out = append(out, view(t, checks))
	}
	return out
}

// watchIn is what a create or an update carries.
type watchIn struct {
	watches.Watch
	Interval string `json:"interval"`
	MaxAge   string `json:"max_age"`
	QuietEnd string `json:"quiet_end"`
}

func (in watchIn) watch() (watches.Watch, error) {
	t := in.Watch
	for _, f := range []struct {
		text, what string
		to         *time.Duration
	}{{in.Interval, "the interval", &t.Interval}, {in.MaxAge, "the news window", &t.MaxAge}, {in.QuietEnd, "the quiet time", &t.QuietEnd}} {
		if f.text == "" {
			continue
		}
		d, err := time.ParseDuration(f.text)
		if err != nil {
			return watches.Watch{}, fmt.Errorf("%w: %s %q is not a duration such as 72h", watches.ErrInvalid, f.what, f.text)
		}
		*f.to = d
	}
	return t, nil
}

// fail maps a store refusal to the SDK's error kinds.
func fail(err error) error {
	switch {
	case errors.Is(err, watches.ErrInvalid):
		return stacksdk.Errorf(stacksdk.CodeInvalid, err.Error())
	case errors.Is(err, watches.ErrNotFound):
		return stacksdk.Errorf(stacksdk.CodeNotFound, err.Error())
	}
	return err
}

func jsonResponse(status int, v any) (stacksdk.Response, error) {
	b, err := json.Marshal(v)
	return stacksdk.Response{Status: status, ContentType: "application/json", Body: b}, err
}

// CallTool runs one of the declared tools.
func (s *Stack) CallTool(_ context.Context, name string, args json.RawMessage) (json.RawMessage, error) {
	store, err := s.running()
	if err != nil {
		return nil, err
	}
	switch name {
	case ToolList:
		return json.Marshal(views(store.List(), nil))
	case ToolFollow:
		var in watchIn
		if err := stacksdk.DecodeArgs(args, &in); err != nil {
			return nil, stacksdk.Errorf(stacksdk.CodeInvalid, err.Error())
		}
		t, err := in.watch()
		if err != nil {
			return nil, fail(err)
		}
		// A watch the assistant creates is on and feed-only: it never picks a channel for the owner.
		t.Enabled, t.Channel = true, ""
		made, err := store.Create(t, time.Now())
		if err != nil {
			return nil, fail(err)
		}
		return json.Marshal(view(made, nil))
	}
	return nil, stacksdk.Errorf(stacksdk.CodeNotFound, "no tool "+name)
}

// Handle answers the routes the Newsroom screen reads.
func (s *Stack) Handle(ctx context.Context, req stacksdk.Request) (stacksdk.Response, error) {
	if strings.HasPrefix(req.Path, RouteBriefs) {
		return s.handleBriefs(ctx, req)
	}
	store, err := s.running()
	if err != nil {
		return stacksdk.Response{}, err
	}
	if resp, ok, err := s.handleFeedActions(ctx, store, req); ok {
		return resp, err
	}
	switch req.Method + " " + req.Path {
	case "GET " + RouteWatches:
		return jsonResponse(http.StatusOK, views(store.List(), s.checksNow()))
	case "POST " + RouteWatches:
		return save(req, func(t watches.Watch) (watches.Watch, error) { return store.Create(t, time.Now()) }, http.StatusCreated)
	case "GET " + RouteFeed:
		return s.feed(ctx, store, req.Query)
	case "GET " + RouteUnread:
		return jsonResponse(http.StatusOK, struct {
			Count   int `json:"count"`
			LeftOut int `json:"left_out"`
		}{store.UnreadCount(), store.LeftOutCount()})
	case "GET " + RouteSourceLookup, "GET " + RouteSourceSuggest:
		return s.handleSources(ctx, req)
	}
	return s.handleWatch(ctx, store, req)
}

// handleFeedActions answers the routes that act on the feed and its read list: mark read, clear, keep, skip and "Read today". ok is false for any
// other route.
func (s *Stack) handleFeedActions(ctx context.Context, store *watches.Store, req stacksdk.Request) (resp stacksdk.Response, ok bool, err error) {
	ok = true
	switch req.Method + " " + req.Path {
	case "POST " + RouteRead:
		resp, err = markRead(store, req.Body)
	case "POST " + RouteClear:
		resp, err = clearFeed(store, req.Body)
	case "POST " + RouteKeep:
		resp, err = teach(store, req.Body, true)
	case "POST " + RouteSkip:
		resp, err = teach(store, req.Body, false)
	case "GET " + RouteReadToday:
		resp, err = s.readToday(ctx, store, req.Query)
	case "POST " + RouteReadTodayClear:
		resp, err = clearReadToday(store)
	default:
		ok = false
	}
	return resp, ok, err
}

// handleWatch answers the routes that name one watch.
func (s *Stack) handleWatch(ctx context.Context, store *watches.Store, req stacksdk.Request) (stacksdk.Response, error) {
	id, err := strconv.ParseInt(req.Params["id"], 10, 64)
	if err != nil {
		return stacksdk.Response{}, stacksdk.Errorf(stacksdk.CodeNotFound, "no route "+req.Method+" "+req.Path)
	}
	// The core passes the real path (/watches/1, /watches/1/run), with the id also in Params; name the route by its shape.
	route := ""
	if rest, ok := strings.CutPrefix(req.Path, RouteWatches+"/"); ok {
		switch parts := strings.Split(rest, "/"); {
		case len(parts) == 1:
			route = RouteWatch
		case len(parts) == 2 && parts[1] == "run":
			route = RouteRun
		}
	}
	switch req.Method + " " + route {
	case "PUT " + RouteWatch:
		return save(req, func(t watches.Watch) (watches.Watch, error) { return store.Update(id, t, time.Now()) }, http.StatusOK)
	case "DELETE " + RouteWatch:
		if err := store.Delete(id); err != nil {
			return stacksdk.Response{}, fail(err)
		}
		return stacksdk.Response{Status: http.StatusNoContent}, nil
	case "POST " + RouteRun:
		if s.settings(ctx).Disabled {
			return stacksdk.Response{}, ErrOff
		}
		t, err := store.Get(id)
		if err != nil {
			return stacksdk.Response{}, fail(err)
		}
		return s.startCheck(t)
	}
	return stacksdk.Response{}, stacksdk.Errorf(stacksdk.CodeNotFound, "no route "+req.Method+" "+req.Path)
}

func save(req stacksdk.Request, write func(watches.Watch) (watches.Watch, error), status int) (stacksdk.Response, error) {
	var in watchIn
	if err := json.Unmarshal(req.Body, &in); err != nil {
		return stacksdk.Response{}, stacksdk.Errorf(stacksdk.CodeInvalid, "the body is not a valid watch")
	}
	t, err := in.watch()
	if err != nil {
		return stacksdk.Response{}, fail(err)
	}
	saved, err := write(t)
	if err != nil {
		return stacksdk.Response{}, fail(err)
	}
	return jsonResponse(status, view(saved, nil))
}

func (s *Stack) feed(ctx context.Context, store *watches.Store, query string) (stacksdk.Response, error) {
	q, err := url.ParseQuery(query)
	if err != nil {
		return stacksdk.Response{}, stacksdk.Errorf(stacksdk.CodeInvalid, "the query is not valid")
	}
	f := watches.Filter{Source: q.Get("source"), UnreadOnly: q.Get("unread") == "true", LeftOut: q.Get("left_out") == "true"}
	if v := q.Get("watch"); v != "" {
		if f.WatchID, err = strconv.ParseInt(v, 10, 64); err != nil {
			return stacksdk.Response{}, stacksdk.Errorf(stacksdk.CodeInvalid, "watch must be a watch id")
		}
	}
	if v := q.Get("days"); v != "" {
		if f.Days, err = strconv.Atoi(v); err != nil || f.Days < 1 || f.Days > feedDays {
			return stacksdk.Response{}, stacksdk.Errorf(stacksdk.CodeInvalid, "days must be a number from 1 to 30")
		}
	}
	return jsonResponse(http.StatusOK, store.Feed(time.Now(), s.feedZone(ctx, q.Get("zone")), feedDays, f))
}

// feedZone is the zone the feed's days are drawn in: the one the screen reports (the browser's), else the stored setting, else UTC. A name the runtime
// does not know is ignored, so a bad value can only fall back, never fail the feed.
func (s *Stack) feedZone(ctx context.Context, asked string) *time.Location {
	for _, name := range []string{asked, s.settings(ctx).Timezone} {
		if name == "" {
			continue
		}
		if l, err := time.LoadLocation(name); err == nil {
			return l
		}
	}
	return time.UTC
}

// clearFeed deletes feed entries for good: the listed ids, or every read entry (scope "read"), or every entry (scope "all").
func clearFeed(store *watches.Store, body []byte) (stacksdk.Response, error) {
	var in struct {
		IDs   []int64 `json:"ids"`
		Scope string  `json:"scope"`
	}
	if err := json.Unmarshal(body, &in); err != nil {
		return stacksdk.Response{}, stacksdk.Errorf(stacksdk.CodeInvalid, "the body is not valid")
	}
	var gone int
	var err error
	switch {
	case len(in.IDs) > 0 && in.Scope == "":
		gone, err = store.DeleteEntries(in.IDs)
	case in.Scope == "read" && len(in.IDs) == 0:
		gone, err = store.ClearEntries(true)
	case in.Scope == "all" && len(in.IDs) == 0:
		gone, err = store.ClearEntries(false)
	default:
		return stacksdk.Response{}, stacksdk.Errorf(stacksdk.CodeInvalid, "give ids, or scope read, or scope all")
	}
	if err != nil {
		return stacksdk.Response{}, err
	}
	return jsonResponse(http.StatusOK, map[string]int{"cleared": gone})
}

// teach records the owner's verdict on entries: want puts items the model left out into the feed ("Should have matched"), !want takes alerts out of it
// ("Not for me"); each becomes an example the watch's model sees (watches.Store.Teach). With undo, "Not for me" is taken back.
func teach(store *watches.Store, body []byte, want bool) (stacksdk.Response, error) {
	var in struct {
		IDs  []int64 `json:"ids"`
		Undo bool    `json:"undo"`
	}
	if err := json.Unmarshal(body, &in); err != nil || len(in.IDs) == 0 {
		return stacksdk.Response{}, stacksdk.Errorf(stacksdk.CodeInvalid, "ids is a list of entry ids")
	}
	var err error
	if in.Undo && !want {
		err = store.TakeBack(in.IDs)
	} else {
		err = store.Teach(in.IDs, want)
	}
	if err != nil {
		return stacksdk.Response{}, err
	}
	return stacksdk.Response{Status: http.StatusNoContent}, nil
}

func markRead(store *watches.Store, body []byte) (stacksdk.Response, error) {
	var in struct {
		IDs  []int64 `json:"ids"`
		Read bool    `json:"read"`
	}
	if err := json.Unmarshal(body, &in); err != nil || len(in.IDs) == 0 {
		return stacksdk.Response{}, stacksdk.Errorf(stacksdk.CodeInvalid, "ids is a list of entry ids")
	}
	if err := store.MarkRead(in.IDs, in.Read); err != nil {
		return stacksdk.Response{}, err
	}
	return stacksdk.Response{Status: http.StatusNoContent}, nil
}
