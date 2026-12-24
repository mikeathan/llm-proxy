package modeltune

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"sync"
	"time"

	"llm-proxy/internal/platform/logging"
	"llm-proxy/internal/platform/safe"
	"llm-proxy/models"
)

const (
	// waitPoll is how often a tune that has to wait looks whether the model is free. Nothing runs without a tune.
	waitPoll = 5 * time.Second
	// loadTimeout is the longest a trial may load, as for a model that is started for use.
	loadTimeout = 5 * time.Minute
	// maxMeasurements bounds the measurements and the rounds of tasks in the file; the oldest go first.
	maxMeasurements = 500
	// QuickLimitMinutes is the most a quick tune takes; it ends as soon as nothing is left to try.
	QuickLimitMinutes = 10
	// DefaultLimitMinutes is for a full tune whose owner names no limit; MinLimitMinutes and MaxLimitMinutes bound the one they name.
	DefaultLimitMinutes = 30
	MinLimitMinutes     = 5
	MaxLimitMinutes     = 240
	// DefaultKeepFreeMB is what a tune leaves free on the graphics card when the owner names nothing, as llama-server's own fit does.
	DefaultKeepFreeMB = 1024
	maxKeepFreeMB     = 1 << 20
)

var (
	ErrNotLocal = errors.New("only a model that runs on this computer can be tuned")
	ErrActive   = errors.New("this model is being tuned already")
	ErrNoTune   = errors.New("this model is not being tuned")
	ErrKind     = errors.New("choose a quick or a full tune")
	ErrLimit    = fmt.Errorf("choose a time limit from %d to %d minutes", MinLimitMinutes, MaxLimitMinutes)
	ErrKeepFree = errors.New("choose how much of the graphics card stays free, in MB, or 0 for no limit")
	// ErrGaveWay is what a port returns when a model is wanted for use.
	ErrGaveWay = errors.New("the model is wanted for use")
)

// What the owner reads about a tune that is not measuring, or has ended.
const (
	reasonStarting  = "It starts as soon as no model is in use."
	reasonGaveWay   = "A model was asked for, so the tune gave way. It goes on when the models have been idle for a while."
	reasonRestarted = "The service was restarted. The tune goes on when the models have been idle for a while."
	reasonTimeUp    = "The time ran out. Start it again to go on; nothing is measured twice."
	reasonChanged   = "The model's arguments, its file or llama-server changed. Start it again."
	reasonRemoved   = "The model is no longer here."
	reasonCrowded   = "Nothing it tried leaves that much of the graphics card free. Choose less, or give the model a smaller context."
	reasonNothing   = "The model did not run with any of the arguments tried."
)

// Hold is the right to use the local model until Ctx ends.
type Hold struct {
	Ctx context.Context
	// Since is when nobody was using a model.
	Since   time.Time
	Release func()
}

// Server is a trial server.
type Server interface {
	Address() string
	Done() <-chan struct{}
	// Superseded reports that it was stopped because a model is wanted.
	Superseded() bool
	FailureReason() string
	Stop()
}

// Store keeps the tunes and their measurements.
type Store interface {
	Read() (models.ModelTunes, error)
	Write(models.ModelTunes) error
	Delete() error
}

// Config is what a tune needs from the rest of the application.
type Config struct {
	// Model is a local model as it would be started now.
	Model func(name string) (models.ModelConfig, bool)
	// Subject identifies what a measurement of the model is true for.
	Subject func(ctx context.Context, cfg models.ModelConfig) (models.TuneSubject, error)
	Files   Files
	// Room is how many bytes a model may take now, with the reserve for everything else taken off.
	Room func() (int64, error)
	// CardFree is what is free on the graphics card, in MB; known is false when there is none that can be read.
	CardFree func() (mb int, known bool)
	// Busy is how busy the processor was since a moment ago, in percent.
	Busy func() float64
	// Cores is how many real cores the processor has, 0 when that is not known.
	Cores func() int
	// Take asks for the local model as its lowest user. quiet asks for a while without use as well. why says what is
	// in the way when there is no hold.
	Take func(quiet bool) (hold *Hold, why string)
	// Free unloads an idle model. It and Start return ErrGaveWay when a model is wanted.
	Free  func(ctx context.Context, since time.Time) error
	Start func(ctx context.Context, model string, args []string, since time.Time) (Server, error)
	Store Store
	HTTP  *http.Client
}

// Service runs one tune at a time, only while nobody wants a local model.
type Service struct {
	cfg  Config
	wake chan struct{}
	// The waits, which tests shorten.
	waitPoll, readyPoll, roomPoll, roomWait, settle time.Duration

	mu   sync.Mutex
	data models.ModelTunes
	// running ends the session of the tune under way.
	running      context.CancelFunc
	runningModel string
	runningSince time.Time
	// quiet says the next session needs a while without use first: the tune gave way, or the service has just started.
	quiet bool
	end   context.CancelFunc
	done  chan struct{}
}

// New reads what was kept. A tune that was under way goes on.
func New(cfg Config) *Service {
	s := &Service{cfg: cfg, wake: make(chan struct{}, 1), waitPoll: waitPoll, readyPoll: readyPoll, roomPoll: roomPoll, roomWait: roomPatience, settle: roomSettle}
	data, err := cfg.Store.Read()
	if err != nil {
		logging.Warn("model tunes not read", "error", err.Error())
	}
	for i := range data.Tunes {
		if t := &data.Tunes[i]; t.State.Active() {
			t.State, t.Reason = models.ModelTuneWaiting, reasonRestarted
			s.quiet = true
		}
	}
	s.data = data
	return s
}

// Attach starts the one loop, which ends with ctx.
func (s *Service) Attach(ctx context.Context) {
	ctx, s.end = context.WithCancel(ctx)
	s.done = make(chan struct{})
	safe.Go("model tune", func() {
		defer close(s.done)
		s.loop(ctx)
	})
}

// Close ends the loop and waits for it, so no trial server is left. Safe on no service, and when Attach was never called.
func (s *Service) Close() {
	if s != nil && s.done != nil {
		s.end()
		<-s.done
	}
}

// limitOf is the time a tune may take. Only a full one has a limit to choose.
func limitOf(kind models.TuneKind, minutes int) (int, error) {
	switch {
	case kind == models.ModelTuneQuick:
		return QuickLimitMinutes, nil
	case kind != models.ModelTuneFull:
		return 0, ErrKind
	case minutes == 0:
		return DefaultLimitMinutes, nil
	case minutes < MinLimitMinutes || minutes > MaxLimitMinutes:
		return 0, ErrLimit
	}
	return minutes, nil
}

// Wish is what the owner asks of a tune.
type Wish struct {
	Kind models.TuneKind
	// LimitMinutes is for a full tune, 0 for the usual.
	LimitMinutes int
	// KeepFreeMB is what is to stay free on the graphics card: nil for the usual, 0 for no limit.
	KeepFreeMB *int
	// Again measures everything once more instead of using what is known.
	Again bool
}

func (w Wish) keepFree() (int, error) {
	switch {
	case w.KeepFreeMB == nil:
		return DefaultKeepFreeMB, nil
	case *w.KeepFreeMB < 0 || *w.KeepFreeMB > maxKeepFreeMB:
		return 0, ErrKeepFree
	}
	return *w.KeepFreeMB, nil
}

// Start begins a tune of the model. Measurements from before are used again unless the owner wants new ones; a load
// that failed is tried again, since what was in its way may be gone.
func (s *Service) Start(ctx context.Context, name string, wish Wish) (models.ModelTune, error) {
	limitMinutes, err := limitOf(wish.Kind, wish.LimitMinutes)
	if err != nil {
		return models.ModelTune{}, err
	}
	keepFree, err := wish.keepFree()
	if err != nil {
		return models.ModelTune{}, err
	}
	cfg, ok := s.cfg.Model(name)
	if !ok {
		return models.ModelTune{}, ErrNotLocal
	}
	subject, err := s.cfg.Subject(ctx, cfg)
	if err != nil {
		return models.ModelTune{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	at := s.indexLocked(name)
	if at >= 0 && s.data.Tunes[at].State.Active() {
		return models.ModelTune{}, ErrActive
	}
	tune := models.ModelTune{
		Model: name, Kind: wish.Kind, KeepFreeMB: keepFree, Temperature: cfg.Temperature, State: models.ModelTuneWaiting, Reason: reasonStarting, StartedAt: time.Now(), LimitMinutes: limitMinutes,
		Subject: subject, BaseArgs: slices.Clone(cfg.Args), BaseFromDefaults: cfg.ArgsFromDefaults,
	}
	s.dropLocked(name, subject, wish.Again)
	if at >= 0 {
		s.data.Tunes = slices.Delete(s.data.Tunes, at, at+1)
	}
	s.data.Tunes = append(s.data.Tunes, tune) // the last to run, when others wait
	s.quiet = false
	s.saveLocked()
	select {
	case s.wake <- struct{}{}:
	default:
	}
	return tune, nil
}

// dropLocked forgets the loads that failed, or everything, of the model and of the same file under another name. A measurement that says nothing
// of the graphics card goes too when there is one: its memory was read from before the last model had left.
// So does one made with other questions.
func (s *Service) dropLocked(name string, subject models.TuneSubject, everything bool) {
	_, card := s.cfg.CardFree()
	same := func(model string, of models.TuneSubject) bool { return model == name || of.Equal(subject) }
	s.data.Measurements = slices.DeleteFunc(s.data.Measurements, func(m models.TuneMeasurement) bool {
		return same(m.Model, m.Subject) && (everything || m.Failure != "" || m.Questions != speedQuestions || card && m.CardFreeMB == nil)
	})
	s.data.Checks = slices.DeleteFunc(s.data.Checks, func(c models.TuneCheck) bool { return same(c.Model, c.Subject) && (everything || c.Failure != "") })
}

// Stop ends a tune. What was measured is kept, and the best of it is suggested.
func (s *Service) Stop(name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	at := s.indexLocked(name)
	if at < 0 || !s.data.Tunes[at].State.Active() {
		return ErrNoTune
	}
	s.finishLocked(&s.data.Tunes[at], models.ModelTuneStopped, "")
	if s.runningModel == name && s.running != nil {
		s.running()
	}
	return nil
}

// Clear forgets everything, for a factory reset.
func (s *Service) Clear() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.running != nil {
		s.running()
	}
	s.data = models.ModelTunes{}
	return s.cfg.Store.Delete()
}

// Now is a model as it would be started and measured now.
type Now struct {
	Args    []string
	Subject models.TuneSubject
}

// Now looks at the model. The error is ErrNotLocal when there is no such local model; another one says why it cannot be
// measured, and the arguments are there all the same.
func (s *Service) Now(ctx context.Context, name string) (Now, error) {
	cfg, ok := s.cfg.Model(name)
	if !ok {
		return Now{}, ErrNotLocal
	}
	subject, err := s.cfg.Subject(ctx, cfg)
	return Now{Args: cfg.Args, Subject: subject}, err
}

// Of is the last tune of a model, if there was one, and its measurements, the oldest first.
func (s *Service) Of(name string) (*models.ModelTune, []models.TuneMeasurement) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var measured []models.TuneMeasurement
	for _, m := range s.data.Measurements {
		if m.Model == name {
			measured = append(measured, m)
		}
	}
	if at := s.indexLocked(name); at >= 0 {
		tune := s.data.Tunes[at]
		if s.runningModel == name && tune.State == models.ModelTuneRunning {
			tune.SpentSeconds += time.Since(s.runningSince).Seconds()
		}
		return &tune, measured
	}
	return nil, measured
}

func (s *Service) indexLocked(name string) int {
	return slices.IndexFunc(s.data.Tunes, func(t models.ModelTune) bool { return t.Model == name })
}

func (s *Service) saveLocked() {
	if extra := len(s.data.Measurements) - maxMeasurements; extra > 0 {
		s.data.Measurements = slices.Delete(s.data.Measurements, 0, extra)
	}
	if extra := len(s.data.Checks) - maxMeasurements; extra > 0 {
		s.data.Checks = slices.Delete(s.data.Checks, 0, extra)
	}
	if err := s.cfg.Store.Write(s.data.Clone()); err != nil {
		logging.Warn("model tunes not saved", "error", err.Error())
	}
}

// finishLocked ends the tune with the best that is known.
func (s *Service) finishLocked(t *models.ModelTune, state models.ModelTuneState, reason string) {
	s.compareLocked(t)
	if t.State == models.ModelTuneRunning && s.runningModel == t.Model { // the session adds its time only to a tune that goes on
		t.SpentSeconds += time.Since(s.runningSince).Seconds()
	}
	t.Step, t.Trying = "", nil
	t.State, t.Reason, t.EndedAt = state, reason, time.Now()
	s.saveLocked()
	logging.Info("model tune ended", "model", t.Model, "state", string(state), "reason", reason, "suggests", t.Preset != nil)
}

// compareLocked works out what the tune can suggest so far.
func (s *Service) compareLocked(t *models.ModelTune) {
	known := s.knownLocked(*t)
	_, t.Preset = search(*t, known)
	t.Options = options(*t, known, s.checksLocked(*t))
}

// checksLocked are the rounds of tasks that hold for this tune.
func (s *Service) checksLocked(t models.ModelTune) []models.TuneCheck {
	var out []models.TuneCheck
	for _, c := range s.data.Checks {
		if c.Subject.Equal(t.Subject) && c.Set == questionSet && c.Temperature == t.Temperature {
			out = append(out, c)
		}
	}
	return out
}

// knownLocked are the measurements that hold for this tune: of the same file, computer and build, with the same questions.
func (s *Service) knownLocked(t models.ModelTune) []models.TuneMeasurement {
	var out []models.TuneMeasurement
	for _, m := range s.data.Measurements {
		if m.Subject.Equal(t.Subject) && m.Questions == speedQuestions && slices.Equal(m.Lengths, t.Lengths) {
			out = append(out, m)
		}
	}
	return out
}

// update changes the tune if it is still active, saves it, and reports whether it was.
func (s *Service) update(name string, change func(*models.ModelTune)) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	at := s.indexLocked(name)
	if at < 0 || !s.data.Tunes[at].State.Active() {
		return false
	}
	change(&s.data.Tunes[at])
	s.saveLocked()
	return true
}

func (s *Service) finish(name string, state models.ModelTuneState, reason string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if at := s.indexLocked(name); at >= 0 && s.data.Tunes[at].State.Active() {
		s.finishLocked(&s.data.Tunes[at], state, reason)
	}
}

// nextActive is the tune to work on, and whether it needs a while without use first.
func (s *Service) nextActive() (name string, quiet, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, t := range s.data.Tunes {
		if t.State.Active() {
			return t.Model, s.quiet, true
		}
	}
	return "", false, false
}
