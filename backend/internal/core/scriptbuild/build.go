// Package scriptbuild builds a scripted source in the background (ADR-0152): the request and the shape of a source's answer go to the builder model,
// never a value of it; the script it writes is dry-run on today's answer in the jail; the result waits, by id, to be read and saved by the owner. A build
// takes one to four minutes on a local model, longer than a chat tool call may wait, so it runs on its own and the chat only starts and reads it.
package scriptbuild

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"llm-proxy/internal/core/scriptsource"
)

// Bounds of the service.
const (
	// MaxRequestRunes is the longest request a build takes.
	MaxRequestRunes = 600
	// MaxKept is how many builds are remembered at once (the one running and recent results).
	MaxKept = 8
	// TTL is how long a build is remembered after it finished.
	TTL = 30 * time.Minute
	// BuildTimeout bounds one build, the model's thinking included (the D0 runs took up to about 3.5 minutes on a local model).
	BuildTimeout = 6 * time.Minute
)

// Errors of Start.
var (
	// ErrInvalid means the request or the input cannot be built from.
	ErrInvalid = errors.New("the request or the data cannot be built from")
	// ErrBusy means a build is already running: one at a time, because the local model has one lane.
	ErrBusy = errors.New("a script is already being built")
	// ErrNoModel is what an Ask returns when the owner has chosen no model.
	ErrNoModel = errors.New("no model is chosen")
)

// State is where a build is.
type State string

// Build states.
const (
	// StateWaiting is a build queued for the model: the lane is held by a chat or a job, and the build starts when it frees.
	StateWaiting  State = "waiting"
	StateBuilding State = "building"
	StateReady    State = "ready"
	StateFailed   State = "failed"
)

// Failure says why a build failed. Each has one fixed sentence; the model's own words never reach the owner as a reason.
type Failure string

// Failure reasons.
const (
	FailureCannot    Failure = "cannot"
	FailureNoScript  Failure = "no_script"
	FailureDryRun    Failure = "dry_run"
	FailureNoModel   Failure = "no_model"
	FailureModel     Failure = "model"
	FailureTimeout   Failure = "timeout"
	FailureCancelled Failure = "cancelled"
	// FailurePreempted: a chat needed the model, so the build was stopped to give it back.
	FailurePreempted Failure = "preempted"
)

var sentences = map[Failure]string{
	FailureCannot:    "The data does not hold what this needs, so no script was written. Ask for something it contains.",
	FailureNoScript:  "The model did not write a usable script. Try again, or say it another way.",
	FailureDryRun:    "The script did not work on today's data.",
	FailureNoModel:   "No model is chosen to write scripts. Choose one under Models.",
	FailureModel:     "The model could not answer. Try again in a moment.",
	FailureTimeout:   "The model took too long. Try again, or choose a faster model under Models.",
	FailureCancelled: "The build was cancelled.",
	FailurePreempted: "A chat needed the model, so the build was stopped. Ask again when you are done chatting.",
}

// Ask is one question to the builder model: a system text and a user text, the answer as text. The composition root gives the owner's chosen model, with
// no tools, memory or history, its own long timeout and an explicit token budget; ErrNoModel when none is chosen.
type Ask func(ctx context.Context, system, user string) (string, error)

// Admit waits until the builder model is free (the run lane, for a model on this computer) and returns a context for the build's work and what releases the
// lane. The context ends when the lane takes the model back for a chat: a build is background work and yields to the owner's chat, which is why it is never
// started under a chat and never holds one up. For a model that is not on this computer it returns at once.
type Admit func(ctx context.Context) (run context.Context, release func(), err error)

// Config is what a Service needs.
type Config struct {
	Ask Ask
	// Admit is optional; nil admits at once.
	Admit  Admit
	Runner scriptsource.Runner
	// Now is the clock; nil means time.Now.
	Now func() time.Time
	// Timeout bounds the model's call, counted from when the build was admitted (a wait for the lane does not use it); zero means BuildTimeout.
	Timeout time.Duration
}

// View is what the owner (and the card) may read of a build. Code and Result are the model's own words about the owner's data: show them as text only.
type View struct {
	ID       string  `json:"id"`
	State    State   `json:"state"`
	Failure  Failure `json:"failure,omitempty"`
	Sentence string  `json:"sentence,omitempty"`
	// Reason is the builder's own one-line explanation of a "cannot", cleaned and cut; show it as text only. Fields are the places the data holds a
	// value (keys, never values), so a missing field is plain to see whatever the model wrote.
	Reason         string             `json:"reason,omitempty"`
	Fields         []string           `json:"fields,omitempty"`
	Request        string             `json:"request"`
	ElapsedSeconds int                `json:"elapsed_seconds"`
	Code           string             `json:"code,omitempty"`
	Result         json.RawMessage    `json:"result,omitempty"`
	Paths          scriptsource.Paths `json:"paths,omitempty"`
}

// Taken is a ready build handed to a save.
type Taken struct {
	Request string
	Code    string
	Paths   scriptsource.Paths
}

type build struct {
	view     View
	started  time.Time
	finished time.Time
	cancel   context.CancelFunc
	input    json.RawMessage
	// byOwner is set when the owner cancelled the build, to tell that from a lane taking the model back.
	byOwner bool
}

// Service runs builds one at a time and remembers a few.
type Service struct {
	cfg    Config
	mu     sync.Mutex
	builds map[string]*build
	wg     sync.WaitGroup
	ctx    context.Context
	stop   context.CancelFunc
}

// New makes a Service. Close it to stop a running build.
func New(cfg Config) *Service {
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = BuildTimeout
	}
	ctx, stop := context.WithCancel(context.Background())
	return &Service{cfg: cfg, builds: map[string]*build{}, ctx: ctx, stop: stop}
}

// Close cancels a running build and waits for it.
func (s *Service) Close() {
	s.stop()
	s.wg.Wait()
}

// Start begins a build of a script for the request over the source's answer and returns its id at once.
func (s *Service) Start(request string, input json.RawMessage) (string, error) {
	request = strings.TrimSpace(request)
	if request == "" || utf8.RuneCountInString(request) > MaxRequestRunes || len(input) > scriptsource.MaxInputBytes || !json.Valid(input) {
		return "", ErrInvalid
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.forgetLocked()
	for _, b := range s.builds {
		if b.running() {
			return "", ErrBusy
		}
	}
	s.makeRoomLocked()
	id, err := newID()
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithCancel(s.ctx)
	b := &build{view: View{ID: id, State: StateWaiting, Request: request}, started: s.cfg.Now(), cancel: cancel, input: append(json.RawMessage(nil), input...)}
	s.builds[id] = b
	s.wg.Add(1)
	go s.run(ctx, b)
	return id, nil
}

func newID() (string, error) {
	raw := make([]byte, 12)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return hex.EncodeToString(raw), nil
}

// run is the whole build: shape, builder call, parse, dry run. It ends by settling the build once.
func (s *Service) run(ctx context.Context, b *build) {
	defer s.wg.Done()
	defer b.cancel()
	view, failure := s.work(ctx, b)
	s.mu.Lock()
	defer s.mu.Unlock()
	view.ID, view.Request = b.view.ID, b.view.Request
	if failure != "" {
		if ctx.Err() != nil && failure != FailureNoModel && failure != FailurePreempted && failure != FailureTimeout {
			failure = FailureCancelled // the build's own context ended: the owner cancelled it, or the service is closing
		}
		view.State, view.Failure, view.Sentence = StateFailed, failure, sentences[failure]
	} else {
		view.State = StateReady
	}
	b.finished = s.cfg.Now()
	b.input = nil
	b.view = view
}

func (b *build) running() bool { return b.view.State == StateWaiting || b.view.State == StateBuilding }

func (s *Service) work(ctx context.Context, b *build) (View, Failure) {
	request, input := b.view.Request, b.input
	if s.cfg.Admit != nil {
		runCtx, release, err := s.cfg.Admit(ctx)
		if err != nil {
			return View{}, s.stopFailure(ctx, b, err)
		}
		defer release()
		// The lane's context ends the work when it takes the model back; the build's own cancel still ends it too.
		merged, stopMerge := context.WithCancel(runCtx)
		defer stopMerge()
		own := ctx
		go func() {
			select {
			case <-own.Done():
				stopMerge()
			case <-merged.Done():
			}
		}()
		ctx = merged
	}
	s.mu.Lock()
	b.view.State = StateBuilding
	s.mu.Unlock()
	ctx, stop := context.WithTimeout(ctx, s.cfg.Timeout)
	defer stop()
	view, failure := s.compose(ctx, request, input)
	if failure != "" && failure != FailureNoModel && ctx.Err() != nil {
		failure = s.stopFailure(ctx, b, ctx.Err()) // stopped from outside or out of time, whatever step it was in
	}
	return view, failure
}

const (
	maxFields      = 40
	maxReasonBytes = 240
)

// cleanReason makes the builder's reason one plain line: control characters out, cut on a character boundary.
func cleanReason(r string) string {
	r = strings.Join(strings.Fields(strings.Map(func(c rune) rune {
		if c < 0x20 || c == 0x7f {
			return ' '
		}
		return c
	}, strings.ToValidUTF8(r, "?"))), " ")
	if len(r) <= maxReasonBytes {
		return r
	}
	end := maxReasonBytes
	for end > 0 && !utf8.RuneStart(r[end]) {
		end--
	}
	return r[:end]
}

// compose is the build itself: shape, builder call, parse, dry run.
func (s *Service) compose(ctx context.Context, request string, input json.RawMessage) (View, Failure) {
	paths, err := scriptsource.PathsOf(input)
	if err != nil {
		return View{}, FailureNoScript
	}
	shape, err := scriptsource.ShapeOf(input)
	if err != nil {
		return View{}, FailureNoScript
	}
	system, user := scriptsource.BuildPrompt(request, shape)
	text, err := s.cfg.Ask(ctx, system, user)
	if err != nil {
		if errors.Is(err, ErrNoModel) {
			return View{}, FailureNoModel
		}
		return View{}, FailureModel // run() turns it into the right stop reason when the context ended
	}
	parsed := scriptsource.ParseReply(text)
	switch parsed.Kind {
	case scriptsource.ReplyCannot:
		return View{Reason: cleanReason(parsed.Reason), Fields: scriptsource.LeafNames(paths, maxFields)}, FailureCannot
	case scriptsource.ReplyCode:
	default:
		return View{}, FailureNoScript
	}
	def := scriptsource.Def{ID: "build", Title: "build", Code: parsed.Code, Paths: paths}
	if def.Validate() != nil {
		return View{}, FailureNoScript
	}
	out, err := def.Apply(ctx, s.cfg.Runner, input)
	if err != nil {
		return View{}, FailureDryRun
	}
	return View{Code: parsed.Code, Result: out, Paths: paths}, ""
}

func ctxFailure(ctx context.Context) Failure {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return FailureTimeout
	}
	return FailureCancelled
}

// stopFailure says why work that was stopped ended: out of time, cancelled by the owner, the service closing, or the lane taking the model back for a chat.
func (s *Service) stopFailure(ctx context.Context, b *build, err error) Failure {
	if errors.Is(err, ErrNoModel) {
		return FailureNoModel
	}
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return FailureTimeout
	}
	s.mu.Lock()
	byOwner := b.byOwner
	s.mu.Unlock()
	if byOwner || s.ctx.Err() != nil {
		return FailureCancelled
	}
	if ctx.Err() != nil {
		return FailurePreempted
	}
	return FailureModel
}

// Get reads a build. A build older than TTL is gone.
func (s *Service) Get(id string) (View, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.forgetLocked()
	b, ok := s.builds[id]
	if !ok {
		return View{}, false
	}
	v := b.view
	end := b.finished
	if b.running() {
		end = s.cfg.Now()
	}
	v.ElapsedSeconds = int(end.Sub(b.started) / time.Second)
	return v, true
}

// Cancel stops a running build. It says whether the build was found.
func (s *Service) Cancel(id string) bool {
	s.mu.Lock()
	b, ok := s.builds[id]
	if ok {
		b.byOwner = true
	}
	s.mu.Unlock()
	if ok {
		b.cancel()
	}
	return ok
}

// Take hands a ready build to a save, once: the build is forgotten.
func (s *Service) Take(id string) (Taken, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, ok := s.builds[id]
	if !ok || b.view.State != StateReady {
		return Taken{}, false
	}
	delete(s.builds, id)
	return Taken{Request: b.view.Request, Code: b.view.Code, Paths: b.view.Paths}, true
}

// Len is how many builds are remembered.
func (s *Service) Len() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.builds)
}

func (s *Service) forgetLocked() {
	now := s.cfg.Now()
	for id, b := range s.builds {
		if !b.running() && now.Sub(b.finished) > TTL {
			delete(s.builds, id)
		}
	}
}

// makeRoomLocked drops the oldest finished builds until one more fits.
func (s *Service) makeRoomLocked() {
	if len(s.builds) < MaxKept {
		return
	}
	finished := make([]*build, 0, len(s.builds))
	for _, b := range s.builds {
		if !b.running() {
			finished = append(finished, b)
		}
	}
	sort.Slice(finished, func(i, j int) bool { return finished[i].started.Before(finished[j].started) })
	for _, b := range finished {
		if len(s.builds) < MaxKept {
			return
		}
		delete(s.builds, b.view.ID)
	}
}
