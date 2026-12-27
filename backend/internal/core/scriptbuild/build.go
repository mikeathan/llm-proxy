// Package scriptbuild writes code with the builder model in the background: a widget (widget.go, ADR-0159), an experiment of the Lab (ADR-0188) or a scripted source (ADR-0152): the request and the shape of a source's answer go to the builder model,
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
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"llm-proxy/internal/core/scriptsource"
	"llm-proxy/internal/core/widgetsource"
	"llm-proxy/models"
)

// Bounds of the service.
const (
	// MaxRequestRunes is the longest request a build takes.
	MaxRequestRunes = 600
	// MaxExperimentRunes is the longest request for an experiment: a simulation is described with its rules.
	MaxExperimentRunes = 2000
	// MaxKept is how many builds are remembered at once (the one running and recent results).
	MaxKept = 8
	// TTL is how long a build is remembered after it finished.
	TTL = 30 * time.Minute
	// BuildTimeout bounds one call to the builder model, its thinking included. It is only the last resort: a reply is ended by its token limit and by its
	// watcher (watch.go) first, and a slow model that is still writing good code must be let finish (at 20 tokens a second the token limit takes 10 minutes).
	BuildTimeout = 10 * time.Minute
	// TotalTimeout bounds one turn of a build with the model: the first call, one that asks again and one repair. Two calls that ran out of their own time leave room for a third.
	TotalTimeout = 25 * time.Minute
	// maxRequeues is how often a build whose model a chat took back is put in the queue again before it fails.
	maxRequeues = 3
	// maxTries is how many scripts one build may write: the first, and one repair after it crashed on the real data.
	maxTries = 2
)

// Errors of Start.
var (
	// ErrInvalid means the request or the input cannot be built from.
	ErrInvalid = errors.New("the request or the data cannot be built from")
	// ErrBusy means a build is already running: one at a time, because the local model has one lane.
	ErrBusy = errors.New("a script is already being built")
	// ErrNoModel is what an Ask returns when the owner has chosen no model.
	ErrNoModel = errors.New("no model is chosen")
	// ErrTooLong is what an Ask returns when the question leaves the model's window too little room to answer, or the answer was cut off at its limit.
	ErrTooLong = errors.New("the question and its answer do not fit the model's window")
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
	FailureCannot   Failure = "cannot"
	FailureNoScript Failure = "no_script"
	FailureDryRun   Failure = "dry_run"
	FailureNoModel  Failure = "no_model"
	FailureModel    Failure = "model"
	// FailureTooLong: the question and the answer do not fit the model's window. Trying again cannot help.
	FailureTooLong Failure = "too_long"
	FailureTimeout Failure = "timeout"
	// FailureUnfinished: the model wrote on and on, looped or only thought, and no reply ended with code.
	FailureUnfinished Failure = "unfinished"
	// FailureBroken: the connection to the model closed in the middle, twice.
	FailureBroken Failure = "broken"
	// FailureRefused and FailureRateLimited: the model's provider said no. Asking again at once cannot help.
	FailureRefused     Failure = "refused"
	FailureRateLimited Failure = "rate_limited"
	// FailurePicture: the model did not take the picture the owner sent with the request.
	FailurePicture   Failure = "picture"
	FailureCancelled Failure = "cancelled"
	// FailurePreempted: a chat needed the model, so the build was stopped to give it back.
	FailurePreempted Failure = "preempted"
)

var sentences = map[Failure]string{
	FailureCannot:      "The data does not hold what this needs, so no script was written. Ask for something it contains.",
	FailureNoScript:    "The model did not write a usable script. Try again, or say it another way.",
	FailureDryRun:      "The script did not work on today's data.",
	FailureNoModel:     "No model is chosen to write scripts. Choose one under Models.",
	FailureModel:       "The model could not answer. Try again in a moment.",
	FailureTooLong:     "This is too much for the model's window. Ask for something smaller, or choose a model with a larger window under Models.",
	FailureUnfinished:  "The model kept writing and never finished the script. Try again, ask for something simpler, or choose another model under Models.",
	FailureBroken:      "The connection to the model closed before it had finished. Try again in a moment.",
	FailureRefused:     "The model's provider refused the request. Check its key and the model under Models.",
	FailureRateLimited: "The model's provider is limiting how often it may be asked. Try again later, or choose another model under Models.",
	FailurePicture:     "The model did not take the picture. Trying again sends the request without it. To send one, choose a model that reads pictures.",
	FailureTimeout:     "The model took too long. Try again, or choose a faster model under Models.",
	FailureCancelled:   "The build was cancelled.",
	FailurePreempted:   "A chat needed the model, so the build was stopped. Ask again when you are done chatting.",
}

// Kind is what a build writes.
type Kind string

const (
	// KindScript is a jailed transform over a source's answer (ADR-0152), the zero value.
	KindScript Kind = ""
	// KindWidget is a widget for a dashboard card (ADR-0159): markup with its own style and script, written from the request alone.
	KindWidget Kind = "widget"
	// KindExperiment is a page of the Lab (ADR-0188): written as a widget is, with the frame's library at hand.
	KindExperiment Kind = "experiment"
)

// kindSentences are the sentences that differ for a kind that is not a script.
var kindSentences = map[Kind]map[Failure]string{
	KindWidget: {
		FailureCannot:     "A widget cannot do this: it has no internet, and only the readings listed for it. Ask for something it can work out from those or by itself.",
		FailureNoScript:   "The model did not write a usable widget. Try again, or say it another way.",
		FailureUnfinished: "The model kept writing and never finished the widget. Try again, ask for something simpler, or choose another model under Models.",
		FailureNoModel:    "No model is chosen to write widgets. Choose one under Models.",
		FailureTooLong:    "This widget does not fit the model's window. Ask for a simpler one, or choose a model with a larger window under Models.",
	},
	KindExperiment: {
		FailureCannot:     "An experiment cannot do this: it runs in the browser with no internet and none of your data. Ask for something it can work out by itself.",
		FailureNoScript:   "The model did not write a usable experiment. Try again, or say it another way.",
		FailureUnfinished: "The model kept writing and never finished the experiment. Try again, ask for something simpler, or choose another model.",
		FailureNoModel:    "No model is chosen to write experiments. Choose one under Models.",
		FailureTooLong:    "This experiment does not fit the model's window. Ask for a simpler one, or choose a model with a larger window.",
	},
}

func sentenceOf(k Kind, f Failure) string {
	if own := kindSentences[k][f]; own != "" {
		return own
	}
	return sentences[f]
}

// Stage is what a running build is doing now, for the owner to see that it is alive. Each has one fixed sentence in the card.
type Stage string

// Build stages, in the order a build goes through them; a second try goes back from testing to thinking, through fixing.
const (
	// StageWaiting: queued for the model's lane, because a chat or a job holds it.
	StageWaiting Stage = "waiting"
	// StageAsking: the build has the model and has sent the question; nothing has come back yet.
	StageAsking Stage = "asking"
	// StageLoading: a local model is being started or swapped in, which takes 20 to 30 seconds each way.
	StageLoading Stage = "loading"
	// StageThinking: the model is reasoning before it writes.
	StageThinking Stage = "thinking"
	// StageWriting: the model is writing the script.
	StageWriting Stage = "writing"
	// StageTesting: the script is being run on today's answer in the jail.
	StageTesting Stage = "testing"
	// StageFixing: the script crashed on the real data and the model is asked once more, told where.
	StageFixing Stage = "fixing"
	// StageAgain: the last reply held no code or never ended, and the model is asked again in other words.
	StageAgain Stage = "again"
)

// Update is how far one model call has got: a local model being loaded, or the characters it has written so far as thinking and as answer. Only counts,
// never the text.
type Update struct {
	Loading bool
	// Loaded says the model that was loading is ready and the question is on its way: the stage goes back to asking until it starts to answer.
	Loaded            bool
	Reasoning, Answer int
	// Model names the model that is asked, and Used is what the provider counted for the question, once it said so. Neither changes the stage.
	Model string
	Used  *models.TokenUsage
}

// Progress receives the Updates of a model call. It is called from the call's own goroutine, often, and must be quick.
type Progress func(Update)

type progressKey struct{}

// WithProgress gives a model call a place to say how far it has got.
func WithProgress(ctx context.Context, p Progress) context.Context {
	return context.WithValue(ctx, progressKey{}, p)
}

// ProgressFrom is the Progress a context carries, or one that ignores everything.
func ProgressFrom(ctx context.Context) Progress {
	if p, ok := ctx.Value(progressKey{}).(Progress); ok && p != nil {
		return p
	}
	return func(Update) {}
}

// Ask is one question to the builder model: a system text and a user text, the answer as text. The composition root gives the owner's chosen model, with
// no tools, memory or history, its own long timeout and an explicit token budget; ErrNoModel when none is chosen.
type Ask func(ctx context.Context, system, user string) (string, error)

// Admit waits until the builder model is free (its run lane, local or cloud) and returns a context for the build's work and what releases the
// lane. The context ends when the lane takes the model back for a chat: a build is background work and yields to the owner's chat, which is why it is never
// started under a chat and never holds one up. A cloud build holds a cloud-lane slot the same way, and waits only when that lane is full.
type Admit func(ctx context.Context) (run context.Context, release func(), err error)

// Config is what a Service needs.
type Config struct {
	Ask Ask
	// Admit is optional; nil admits at once.
	Admit  Admit
	Runner scriptsource.Runner
	// Drawable, when set, says why a panel could not draw a script's answer ("" when it can). A script is built to be shown by a panel, so an answer that
	// cannot be drawn is a failed try, told to the builder while the script can still be rewritten, not found out at the panel step. Its words are the
	// owner's and the builder's to read, so they are fixed ones that hold no key or value of the data.
	Drawable func(json.RawMessage) string
	// Now is the clock; nil means time.Now.
	Now func() time.Time
	// Trace, when set, is told what each reply and each dry run came to, as fixed words and numbers plus the first characters of the reply (the builder is
	// only ever sent the data's shape, never a value). It is how a flaky build is told apart from a wrong parse: a build keeps neither reply nor code.
	Trace func(msg string, fields ...string)
	// Timeout bounds the whole build, counted from when it was admitted (a wait for the lane does not use it); zero means TotalTimeout.
	Timeout time.Duration
}

// View is what the owner (and the card) may read of a build. Code and Result are the model's own words about the owner's data: show them as text only.
type View struct {
	ID       string  `json:"id"`
	Kind     Kind    `json:"kind,omitempty"`
	State    State   `json:"state"`
	Failure  Failure `json:"failure,omitempty"`
	Sentence string  `json:"sentence,omitempty"`
	// Reason is the builder's own one-line explanation of a "cannot", cleaned and cut; show it as text only. Fields are the places the data holds a
	// value (keys, never values), so a missing field is plain to see whatever the model wrote.
	Reason string   `json:"reason,omitempty"`
	Fields []string `json:"fields,omitempty"`
	// Detail says, for a build that failed after writing a script, what happened to it: the error name and the line of the model's own code it was
	// raised on (never the error's own text), or a fixed sentence. Show it as text only.
	Detail  string `json:"detail,omitempty"`
	Request string `json:"request"`
	// Model is the model that was asked, on a running build.
	Model string `json:"model,omitempty"`
	// Stage, Chars, IdleSeconds and Try say what a running build is doing: its stage, how many characters the model has written in it (thinking, then
	// answer), how long since anything changed, and which script it is on (1, or 2 after a crash on the real data).
	Stage Stage `json:"stage,omitempty"`
	Chars int   `json:"chars,omitempty"`
	// Tokens is about how many tokens Chars are.
	Tokens         int `json:"tokens,omitempty"`
	IdleSeconds    int `json:"idle_seconds,omitempty"`
	Try            int `json:"try,omitempty"`
	ElapsedSeconds int `json:"elapsed_seconds"`
	// ExpiresInSeconds is how long a finished build is still kept at the most; newer builds can push it out sooner.
	ExpiresInSeconds int                `json:"expires_in_seconds,omitempty"`
	Code             string             `json:"code,omitempty"`
	Result           json.RawMessage    `json:"result,omitempty"`
	Paths            scriptsource.Paths `json:"paths,omitempty"`
	// Use is what a build that has ended took of its model; nil when no model answered.
	Use *models.BuildUse `json:"use,omitempty"`
}

// Taken is a ready build handed to a save.
type Taken struct {
	Kind    Kind
	Request string
	Code    string
	Paths   scriptsource.Paths
}

type build struct {
	view     View
	started  time.Time
	finished time.Time
	// active is when the build last changed stage or the model last reported progress: it tells a build that is working from one that is stuck.
	active time.Time
	cancel context.CancelFunc
	input  json.RawMessage
	// hint is what the owner wrote about the read the data comes from, so the builder knows where a value lives.
	hint string
	// model is the model of the chat that asked for the build, "" when it named none.
	model string
	// fields are the values the script is built to read, which a passing first dry run is checked against.
	fields []Field
	// previous is the code being changed, "" for a new widget or script.
	previous string
	// readings are the values a widget will be given, by name and shape.
	readings []widgetsource.Reading
	// purpose is what an experiment is for.
	purpose models.LabPurpose
	// picture is how the page being changed looks, nil when the owner did not send it.
	picture []byte
	// done is closed when the build has settled.
	done chan struct{}
	// byOwner is set when the owner cancelled the build, to tell that from a lane taking the model back.
	byOwner bool
	// asked counts the questions put to the model; written is the text of reply number `reply`, held while an experiment is built (written.go).
	asked, reply int
	written      string
	// call is the question under way, and use the sum of those before it (use.go).
	call call
	use  *models.BuildUse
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
		cfg.Timeout = TotalTimeout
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
	return s.StartWith(Request{Text: request, Input: input})
}

// Request is what a build is started with: the owner's request, a note about the data, the data, and the values the script is built to read (a script
// over MCP calls declares them; its passing dry run is then checked against them).
type Request struct {
	// Kind is what to write. A widget takes only Text, Previous, Readings and Model; an experiment the same without Readings, and its Purpose.
	Kind Kind
	// Previous is the code of the widget or the script to change, "" for a new one.
	Previous string
	// Readings are the values a widget will be given (ADR-0160): names and shapes, never a value.
	Readings []widgetsource.Reading
	Text     string
	Hint     string
	Input    json.RawMessage
	Fields   []Field
	// Model is the model of the chat that asked, "" for the owner's chosen one. Ask and Admit read it from their context (models.GetModelOverride).
	Model string
	// Purpose is what an experiment is for (models.LabPurpose); none for any other kind.
	Purpose models.LabPurpose
	// Picture is how the experiment that is changed looks: a JPEG the owner chose to send, nil for none.
	Picture []byte
}

// StartWith begins a build and returns its id at once. ErrInvalid for a request, input or fields out of bounds; ErrBusy while another build runs.
func (s *Service) StartWith(r Request) (string, error) {
	request, hint, input := strings.TrimSpace(r.Text), r.Hint, r.Input
	fields, ok := cleanFields(r.Fields)
	if !ok || request == "" || utf8.RuneCountInString(request) > r.Kind.maxRequest() || !r.fits() {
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
	if r.Model == "" {
		r.Model = s.modelOfLocked(r.Previous)
	}
	s.makeRoomLocked()
	id, err := newID()
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithCancel(s.ctx)
	now := s.cfg.Now()
	b := &build{view: View{ID: id, Kind: r.Kind, State: StateWaiting, Stage: StageWaiting, Request: request, Try: 1}, started: now, active: now, cancel: cancel, done: make(chan struct{}), input: append(json.RawMessage(nil), input...), hint: scriptsource.CleanHint(hint), fields: fields, previous: r.Previous, readings: r.Readings, model: r.Model, purpose: r.Purpose, picture: r.Picture}
	s.builds[id] = b
	s.wg.Add(1)
	go s.run(ctx, b)
	return id, nil
}

// modelOfLocked is the model of the chat whose build wrote this code, "" when none that is kept did: a draft changed from its card, with no chat to name a
// model, is written by the model that wrote it, which is most likely the one that is loaded.
func (s *Service) modelOfLocked(code string) string {
	for _, b := range s.builds {
		if code != "" && b.view.Code == code {
			return b.model
		}
	}
	return ""
}

// maxRequest is the longest request a build of this kind takes.
func (k Kind) maxRequest() int {
	if k == KindExperiment {
		return MaxExperimentRunes
	}
	return MaxRequestRunes
}

// fits says whether what a build of this kind works on is within its bounds: a script's data, the older code of either.
func (r Request) fits() bool {
	if r.Kind != KindExperiment && r.hasLabsOwn() {
		return false
	}
	switch r.Kind {
	case KindScript:
		return len(r.Previous) <= scriptsource.MaxCodeBytes && len(r.Readings) == 0 && len(r.Input) <= scriptsource.MaxInputBytes && json.Valid(r.Input)
	case KindWidget:
		return r.isPage(widgetsource.MaxCodeBytes) && len(r.Readings) <= widgetsource.MaxReadings
	case KindExperiment:
		return r.isPage(widgetsource.MaxExperimentBytes) && len(r.Readings) == 0 && r.Purpose.Valid()
	}
	return false
}

// hasLabsOwn says whether the request holds what only an experiment has.
func (r Request) hasLabsOwn() bool { return r.Purpose != models.LabAuto || r.Picture != nil }

// isPage says whether the request holds only what a page is written from: no data, and older code that is not too long.
func (r Request) isPage(longest int) bool {
	return len(r.Input) == 0 && len(r.Fields) == 0 && len(r.Previous) <= longest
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
	view.ID, view.Kind, view.Request, view.Try = b.view.ID, b.view.Kind, b.view.Request, b.view.Try
	if failure != "" {
		if ctx.Err() != nil && failure != FailureNoModel && failure != FailurePreempted && failure != FailureTimeout {
			failure = FailureCancelled // the build's own context ended: the owner cancelled it, or the service is closing
		}
		view.State, view.Failure, view.Sentence = StateFailed, failure, sentenceOf(view.Kind, failure)
	} else {
		view.State = StateReady
	}
	view.Use = b.use
	b.finished = s.cfg.Now()
	b.input, b.written = nil, ""
	b.view = view
	close(b.done)
}

func (b *build) running() bool { return b.view.State == StateWaiting || b.view.State == StateBuilding }

// work runs the build, and runs it again from the queue when a chat took the model back: the owner asked for it once and should not have to ask again
// because they went on chatting. A build that keeps losing the model fails, and says so.
func (s *Service) work(ctx context.Context, b *build) (View, Failure) {
	for n := 0; ; n++ {
		view, failure := s.turn(ctx, b)
		if failure != FailurePreempted || n >= maxRequeues {
			return view, failure
		}
		s.trace("build goes back to the queue", "times", strconv.Itoa(n+1))
		s.requeue(b)
	}
}

func (s *Service) requeue(b *build) {
	s.mu.Lock()
	b.view.State, b.view.Try = StateWaiting, 1
	s.mu.Unlock()
	s.setStage(b, StageWaiting)
}

// turn is one run of the build with the model's lane held.
func (s *Service) turn(ctx context.Context, b *build) (View, Failure) {
	request, input := b.view.Request, b.input
	ctx = models.WithModelOverride(ctx, b.model)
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
	s.setStage(b, StageAsking)
	ctx, stop := context.WithTimeout(ctx, s.cfg.Timeout)
	defer stop()
	ctx = models.WithModelOverride(ctx, b.model) // again: the lane's context is its own and does not carry it
	ctx = WithProgress(ctx, func(u Update) { s.progress(b, u) })
	var view View
	var failure Failure
	if b.view.Kind == KindWidget || b.view.Kind == KindExperiment {
		view, failure = s.composePage(ctx, b)
	} else {
		view, failure = s.compose(ctx, b, request, b.hint, input)
	}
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

// compose is the build itself: shape, builder call, parse, dry run, and one repair when the script crashes on the real data.
func (s *Service) compose(ctx context.Context, b *build, request, hint string, input json.RawMessage) (View, Failure) {
	paths, err := scriptsource.PathsOf(input)
	if err != nil {
		return View{}, FailureNoScript
	}
	shape, err := scriptsource.ShapeOf(input)
	if err != nil {
		return View{}, FailureNoScript
	}
	system, user := scriptsource.BuildPromptFor(request, hint, shape)
	if b.previous != "" {
		system, user = scriptsource.ChangePromptFor(request, hint, shape, b.previous)
	}
	var detail string
	// kept is a first script that worked but was set aside by the dependence or the names check; it is the build if the second try fails.
	var kept *View
	for try := 1; ; try++ {
		code, view, failure := s.writeScript(ctx, b, system, user, paths, try)
		if failure != "" {
			view, failure = wroteNothing(view, failure, detail, try)
			return s.orKept(ctx, b, kept, view, failure)
		}
		s.setStage(b, StageTesting)
		def := scriptsource.Def{ID: "build", Title: "build", Code: code, Paths: paths}
		out, err := s.dryRun(ctx, def, input, b.fields, try)
		if err == nil {
			s.trace("script build dry run", "try", strconv.Itoa(try), "outcome", "ok", "code_start", head(code, traceCodeStart))
			return View{Code: code, Result: out, Paths: paths}, ""
		}
		forModel, forOwner := problemOf(err, code)
		s.trace("script build dry run", "try", strconv.Itoa(try), "outcome", forOwner, "code_start", head(code, traceCodeStart))
		detail = forOwner
		if keptIfLast(err) {
			kept = &View{Code: code, Result: out, Paths: paths}
		}
		if try == maxTries || forModel == "" || ctx.Err() != nil {
			return s.orKept(ctx, b, kept, View{Detail: detail}, FailureDryRun)
		}
		s.setTry(b, try+1)
		system, user = secondTryPrompt(err, request, hint, shape, code, forModel)
	}
}

// wroteNothing is the outcome of a try whose reply held no script to run. After a repair that wrote nothing usable, the build failed on what went wrong
// with the first script, which is what the owner needs to hear; a model that could not be reached is said as that.
func wroteNothing(view View, failure Failure, detail string, try int) (View, Failure) {
	if try > 1 && !notTheReply[failure] {
		return View{Detail: detail}, FailureDryRun
	}
	if detail != "" {
		view.Detail = detail
	}
	return view, failure
}

// notTheReply are the failures of a call that gave no reply at all, as opposed to one whose reply was of no use.
var notTheReply = map[Failure]bool{FailureNoModel: true, FailureModel: true, FailureBroken: true, FailureRefused: true, FailureRateLimited: true, FailurePicture: true}

// keptIfLast says a script was set aside by a check that never fails a build (it skipped a declared value, did not name its values, or did not find one).
func keptIfLast(err error) bool {
	var unread *unreadError
	var unnamed *unnamedError
	var missing *missingError
	return errors.As(err, &unread) || errors.As(err, &unnamed) || errors.As(err, &missing)
}

// orKept is a failed try's outcome, unless a first script was set aside only by such a check: that one ran on the real data and printed an answer a
// panel can draw, so it is the build, and the check never fails one, whatever stopped the second try (the lane, the time). Only the owner's own cancel, or
// the service closing, discards it.
func (s *Service) orKept(ctx context.Context, b *build, kept *View, view View, failure Failure) (View, Failure) {
	if kept == nil || ctx.Err() != nil && s.stopFailure(ctx, b, ctx.Err()) == FailureCancelled {
		return view, failure
	}
	return *kept, ""
}

// secondTryPrompt asks for the script again: told it crashed, or told that it ran and printed what a panel cannot draw.
func secondTryPrompt(err error, request, hint, shape, code, problem string) (system, user string) {
	var undrawable *undrawableError
	var unread *unreadError
	var unnamed *unnamedError
	var missing *missingError
	switch {
	case errors.As(err, &unnamed):
		return scriptsource.RenamePromptFor(request, hint, shape, code, problem)
	case errors.As(err, &undrawable):
		return scriptsource.RedrawPromptFor(request, hint, shape, code, problem)
	case errors.As(err, &unread):
		return scriptsource.RereadPromptFor(request, hint, shape, code, problem)
	case errors.As(err, &missing):
		return scriptsource.RelookPromptFor(request, hint, shape, code, problem)
	}
	return scriptsource.RepairPromptFor(request, hint, shape, code, problem)
}

// scriptFormat is a script's: a repair is never asked again for its form, since one that wrote nothing already ends the build on the crash.
var scriptFormat = format{
	trace: "script build reply", parse: scriptsource.ParseReply, maxCode: scriptsource.MaxCodeBytes,
	noCode:  "Your last reply held no Python script.",
	form:    "Reply with the script in one fenced code block marked python, and nothing after it.",
	smaller: "Write a much shorter script this time: only what the request needs, with no comments and no repeated lines.",
	brief:   noThinking,
}

// traceCodeStart is how much of the script that was run the trace keeps (its first line or two: a "script" that begins with the input's shape, inside a
// python block, shows there when the reply's own first characters are all prose).
const traceCodeStart = 120

// head is the first n bytes of text on one line, cut on a character boundary.
func head(text string, n int) string {
	text = strings.Join(strings.Fields(strings.ToValidUTF8(text, "?")), " ")
	if len(text) <= n {
		return text
	}
	for n > 0 && !utf8.RuneStart(text[n]) {
		n--
	}
	return text[:n]
}

func (s *Service) trace(msg string, fields ...string) {
	if s.cfg.Trace != nil {
		s.cfg.Trace(msg, fields...)
	}
}

// writeScript asks the builder for a script and checks it can be stored. A failure is the build's failure. Only the first try is asked again for a reply
// that held no script: that is a problem of form, not a crash, so nothing is repaired (a "script" that was the quoted shape came back to be fixed, and
// both tries failed the same way). A script that failed the storage checks was written, only unfit, and is not asked for again.
func (s *Service) writeScript(ctx context.Context, b *build, system, user string, paths scriptsource.Paths, try int) (string, View, Failure) {
	asks := maxAsks
	if try > 1 {
		asks = 1
	}
	parsed, view, failure := s.ask(ctx, b, scriptFormat, question{system: system, user: user, try: try, asks: asks})
	if failure != "" {
		return "", view, failure
	}
	if parsed.Kind == scriptsource.ReplyCannot {
		return "", View{Reason: cleanReason(parsed.Reason), Fields: scriptsource.LeafNames(paths, maxFields)}, FailureCannot
	}
	if (scriptsource.Def{ID: "build", Title: "build", Code: parsed.Code, Paths: paths}).Validate() != nil {
		return "", View{}, FailureNoScript
	}
	return parsed.Code, View{}, ""
}

// dryRun runs the script on the real data. An empty answer from a first script counts as a failure to write it again; from the last it is kept (nothing
// matched can be the true answer, and the panel step says so in its own words). A non-empty answer a panel cannot draw fails the try, the last one too.
// A first script whose answer does not depend on declared fields (unread), or that prints different things as bare values (unnamedValues), is written
// again too, and so is one that says it did not find a value (missingValues); the last one is kept, so none of these checks ever fails a build.
func (s *Service) dryRun(ctx context.Context, def scriptsource.Def, input json.RawMessage, fields []Field, try int) (json.RawMessage, error) {
	out, err := def.Apply(ctx, s.cfg.Runner, input)
	if err != nil {
		return out, err
	}
	if emptyResult(out) {
		if try < maxTries {
			return nil, errEmptyResult // the data has entries and the answer has none: probably a key read at the wrong level
		}
		return out, nil
	}
	if s.cfg.Drawable != nil {
		if why := cleanReason(s.cfg.Drawable(out)); why != "" {
			return nil, &undrawableError{why: why}
		}
	}
	if try < maxTries && len(fields) > 0 {
		if labels := s.unread(ctx, def, input, out, fields); len(labels) > 0 {
			return out, &unreadError{labels: labels} // the answer comes back with the error: it is the build if the second try fails
		}
	}
	if try == maxTries {
		return out, nil
	}
	if unnamedValues(input, out, fields) {
		return out, &unnamedError{}
	}
	if n, names := missingValues(input, out, def.Code); n > 0 {
		return out, &missingError{names: names}
	}
	return out, nil
}

// undrawableError is a script that ran and printed an answer no panel can draw; why is the fixed sentence of the check that said so.
type undrawableError struct{ why string }

func (e *undrawableError) Error() string { return "the script's answer cannot be drawn: " + e.why }

// drawShape is what the builder is told to print instead, after an answer that could not be drawn.
const drawShape = "Print one of: a list of records whose values are plain (text, number, true/false), a list of plain values, a number, a text, or one record whose values are plain or are records of plain values. Print a value you cannot find as the text \"" + scriptsource.NotFound + "\", never as null, and print nothing nested deeper."

// nameShape is what the builder is told to print instead of a list of bare values.
const nameShape = "Print one record with a key for each value, the key saying in words what the value is."

// errEmptyResult is a script that ran and printed an empty answer; it is the builder's second try that decides whether nothing is the true answer.
var errEmptyResult = errors.New("the script printed an empty result")

// emptyResult says the script's answer holds nothing: an empty list or object, null, an empty string, zero entries of any of those, or a record whose every
// value is itself empty (one null for each thing it looked for and found none of).
func emptyResult(out json.RawMessage) bool {
	var v any
	if json.Unmarshal(out, &v) != nil {
		return false
	}
	return emptyValue(v)
}

func emptyValue(v any) bool {
	switch x := v.(type) {
	case nil:
		return true
	case string:
		return x == ""
	case []any:
		return len(x) == 0
	case map[string]any:
		for _, e := range x {
			if !emptyValue(e) {
				return false
			}
		}
		return true
	}
	return false
}

// problemOf words why a dry run failed twice: for the builder's second try (empty when a second try cannot help, because the script was not at fault) and
// for the owner. Both are the core's own words around an allow-listed error name and the model's own line of code; the script's and the data's text
// never get in.
func problemOf(err error, code string) (forModel, forOwner string) {
	var failed *scriptsource.FailedError
	var undrawable *undrawableError
	var unread *unreadError
	var unnamed *unnamedError
	var missing *missingError
	switch {
	case errors.As(err, &missing):
		return missing.problem()
	case errors.As(err, &unnamed):
		return "it printed several different things as a list of bare values, without saying what each one is. " + nameShape,
			"The script printed its values without their names, so it was asked to name them."
	case errors.As(err, &unread):
		names := strings.Join(unread.labels, ", ")
		return "its answer stays the same when these values change, so it does not read them, and it prints another value of the same answer instead: " + names +
				". If the request needs them, read each at the place the note above gives, not another key beside it",
			"The script's answer did not change with " + names + ", so it was asked to read them where the calls put them."
	case errors.Is(err, errEmptyResult):
		return "it printed an empty result on the real data, which has entries: a key it reads is probably not where the shape puts it (look for a value nested inside a list or an object, and read it at that path)",
			"The script found nothing in your data."
	case errors.As(err, &undrawable):
		return "it printed an answer a panel cannot draw (" + undrawable.why + "). " + drawShape, "The script ran, but what it printed cannot be shown in a panel: " + undrawable.why + "."
	case errors.As(err, &failed):
		what := failed.Describe(code)
		if what == "" {
			what = "the script crashed"
		}
		return "it crashed: " + what, "The script crashed on your data: " + what + "."
	case errors.Is(err, scriptsource.ErrScriptDenied):
		return "it tried to reach the network, a file or something else a script may not use", "The script tried something a script may not do (the network, a file) and was stopped."
	case errors.Is(err, scriptsource.ErrScriptOverCap):
		return "it ran past its time or memory limit: make it simpler", "The script ran past its time or memory limit and was stopped."
	case errors.Is(err, scriptsource.ErrBadOutput):
		return "it did not print exactly one JSON document", "The script ran but did not print one JSON answer."
	case errors.Is(err, scriptsource.ErrUnavailable):
		return "", "Scripts cannot run on this computer, so the script could not be tested."
	}
	return "", "The data changed while the script was being tested."
}

// setStage records what the build is doing now.
func (s *Service) setStage(b *build, st Stage) {
	s.mu.Lock()
	b.view.Stage, b.view.Chars, b.active = st, 0, s.cfg.Now()
	s.mu.Unlock()
}

// setTry moves the build to its next script.
func (s *Service) setTry(b *build, try int) {
	s.mu.Lock()
	b.view.Try = try
	s.mu.Unlock()
	s.setStage(b, StageFixing)
}

// progress folds a model call's Update into the build's stage: loading, thinking (the characters of reasoning) or writing (the characters of the answer).
func (s *Service) progress(b *build, u Update) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !b.running() {
		return
	}
	b.call.note(u)
	if u.Model != "" {
		b.view.Model = u.Model
	}
	switch {
	case u.Loading:
		b.view.Stage, b.view.Chars = StageLoading, 0
	case u.Loaded:
		if b.view.Stage != StageLoading {
			return
		}
		b.view.Stage, b.view.Chars = StageAsking, 0
	case u.Answer > 0:
		b.view.Stage, b.view.Chars = StageWriting, u.Answer
	case u.Reasoning > 0:
		b.view.Stage, b.view.Chars = StageThinking, u.Reasoning
	default:
		return
	}
	b.active = s.cfg.Now()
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
	v.ElapsedSeconds, v.Tokens = int(end.Sub(b.started)/time.Second), tokensOf(v.Stage, v.Chars)
	if b.running() {
		v.IdleSeconds = max(0, int(end.Sub(b.active)/time.Second))
	} else {
		v.ExpiresInSeconds = max(1, int((TTL-s.cfg.Now().Sub(b.finished))/time.Second))
	}
	return v, true
}

// Wait returns a build once it has settled, however long that takes; false when there is no such build or ctx ended first. It is for whoever keeps the
// result, since the service itself forgets a build after a while.
func (s *Service) Wait(ctx context.Context, id string) (View, bool) {
	s.mu.Lock()
	b, ok := s.builds[id]
	s.mu.Unlock()
	if !ok {
		return View{}, false
	}
	select {
	case <-b.done:
	case <-ctx.Done():
		return View{}, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return b.view, true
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
	return Taken{Kind: b.view.Kind, Request: b.view.Request, Code: b.view.Code, Paths: b.view.Paths}, true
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
