package modeltune

import (
	"context"
	"errors"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"llm-proxy/models"
)

// bench is a computer with one model: the lane, the memory and the servers a tune uses, all made up.
type bench struct {
	mu       sync.Mutex
	cfg      models.ModelConfig
	build    string
	gone     bool
	takes    []bool // the quiet of every request for the model
	refuse   string
	cancel   context.CancelFunc
	loads    []string
	freeMB   int64
	perToken int64 // memory a token of context takes, in bytes
	onLoad   func(n int)
	wrong    func(task int) bool // which answers of the tasks are wrong
	exits    bool
	card     func(args string) int // MB left free on the card with these arguments; nil is no card
	busy     float64
	loading  bool
	live     int
	stored   models.ModelTunes
}

func (b *bench) Read() (models.ModelTunes, error) { return b.stored.Clone(), nil }
func (b *bench) Write(d models.ModelTunes) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.stored = d
	return nil
}
func (b *bench) Delete() error { return b.Write(models.ModelTunes{}) }

func (b *bench) FileValues(context.Context, string) (models.ModelFileValues, error) {
	return models.ModelFileValues{ContextLength: 32768, Layers: 40}, nil
}

func (b *bench) EstimateMemory(_ context.Context, _ string, shape models.LaunchShape) (int64, error) {
	return int64(shape.Context) * b.perToken, nil
}

func (b *bench) take(quiet bool) (*Hold, string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.takes = append(b.takes, quiet)
	if b.refuse != "" {
		return nil, b.refuse
	}
	ctx, cancel := context.WithCancel(context.Background())
	b.cancel = cancel
	return &Hold{Ctx: ctx, Since: time.Now(), Release: cancel}, ""
}

// wanted is a chat that asks for the model.
func (b *bench) wanted() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.cancel()
}

type benchServer struct {
	b    *bench
	srv  *httptest.Server
	done chan struct{}
}

func (s benchServer) Address() string       { return strings.TrimPrefix(s.srv.URL, "http://") }
func (s benchServer) Done() <-chan struct{} { return s.done }
func (s benchServer) Superseded() bool      { return false }
func (s benchServer) FailureReason() string { return "unknown model architecture" }
func (s benchServer) Stop() {
	s.srv.Close()
	s.b.mu.Lock()
	defer s.b.mu.Unlock()
	s.b.live--
}

func (b *bench) start(_ context.Context, _ string, args []string, _ time.Time) (Server, error) {
	b.mu.Lock()
	b.loads = append(b.loads, strings.Join(args, " "))
	b.live++
	n, onLoad := len(b.loads), b.onLoad
	b.mu.Unlock()
	if onLoad != nil {
		onLoad(n)
	}
	s := benchServer{b: b, done: make(chan struct{})}
	llama := &fakeLlama{wrong: b.wrong}
	if b.loading || b.exits {
		llama.loadingFor = 1 << 30
	}
	if b.exits {
		close(s.done)
	}
	s.srv = httptest.NewServer(llama)
	return s, nil
}

func (b *bench) service() *Service {
	s := New(Config{
		Model: func(name string) (models.ModelConfig, bool) {
			b.mu.Lock()
			defer b.mu.Unlock()
			return b.cfg, name == b.cfg.Name && !b.gone
		},
		Subject: func(context.Context, models.ModelConfig) (models.TuneSubject, error) {
			b.mu.Lock()
			defer b.mu.Unlock()
			return models.TuneSubject{Path: "/m.gguf", Build: b.build}, nil
		},
		Files: b, Room: func() (int64, error) { return b.freeMB * bytesPerMB, nil },
		CardFree: func() (int, bool) {
			b.mu.Lock()
			defer b.mu.Unlock()
			if b.card == nil {
				return 0, false
			}
			return b.card(append([]string{""}, b.loads...)[len(b.loads)]), true
		},
		Busy: func() float64 { return b.busy }, Cores: func() int { return 0 },
		Take: b.take, Free: func(context.Context, time.Time) error { return nil }, Start: b.start, Store: b, HTTP: httptest.NewServer(nil).Client(),
	})
	s.waitPoll, s.readyPoll, s.roomPoll, s.roomWait, s.settle = time.Millisecond, time.Millisecond, time.Millisecond, time.Millisecond, 0
	return s
}

func newBench() *bench {
	return &bench{cfg: models.ModelConfig{Name: "qwen", Args: []string{"-c", "16384"}}, build: "b1", freeMB: 1024, perToken: 1024}
}

func attach(t *testing.T, s *Service) (stop func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	s.Attach(ctx)
	stop = func() { cancel(); s.Close() }
	t.Cleanup(stop)
	return stop
}

func until(t *testing.T, s *Service, ok func(models.ModelTune) bool) models.ModelTune {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if tune, _ := s.Of("qwen"); tune != nil && ok(*tune) {
			return *tune
		}
		time.Sleep(time.Millisecond)
	}
	tune, _ := s.Of("qwen")
	t.Fatalf("the tune did not get there: %+v", tune)
	return models.ModelTune{}
}

func ended(t models.ModelTune) bool { return !t.State.Active() }

// quick starts a tune that looks at speed only.
func quick(t *testing.T, s *Service) {
	t.Helper()
	if _, err := s.Start(context.Background(), "qwen", Wish{Kind: models.ModelTuneQuick}); err != nil {
		t.Fatal(err)
	}
}

func begin(t *testing.T, s *Service, minutes int) {
	t.Helper()
	if _, err := s.Start(context.Background(), "qwen", Wish{Kind: models.ModelTuneFull, LimitMinutes: minutes}); err != nil {
		t.Fatal(err)
	}
}

func TestTuneRunsToItsEnd(t *testing.T) {
	b := newBench()
	s := b.service()
	attach(t, s)
	quick(t, s)
	tune := until(t, s, ended)
	_, measured := s.Of("qwen")
	// Every load is as fast as the others here: the baseline twice, a larger batch and a smaller one.
	if tune.State != models.ModelTuneDone || tune.Preset != nil || len(measured) != 4 || measured[0].Context != 16384 || b.live != 0 {
		t.Fatalf("tune %+v with %d measurements and %d servers left", tune, len(measured), b.live)
	}
	if tune.ContextRoom != 32768 || tune.Layers != 40 || tune.ShortContext != 0 {
		t.Errorf("prepared as %+v", tune)
	}
	if tune.SpentSeconds <= 0 {
		t.Error("a tune that ended by itself does not say how long it took")
	}
	loads := len(b.loads)
	quick(t, s)
	if until(t, s, ended); len(b.loads) != loads {
		t.Errorf("a second tune measured again: %q", b.loads[loads:])
	}
}

func TestTuneLeavesTheCardFree(t *testing.T) {
	b := newBench()
	b.cfg.Args, b.busy = []string{"-ngl", "99"}, 55
	b.card = func(args string) int {
		if strings.Contains(args, "-ngl") {
			return 100
		}
		return 1100
	}
	s := b.service()
	attach(t, s)
	quick(t, s)
	tune := until(t, s, ended)
	_, measured := s.Of("qwen")
	if tune.KeepFreeMB != DefaultKeepFreeMB || tune.Preset == nil || strings.Join(tune.Preset.Args, " ") != "--fit-target 1024" {
		t.Fatalf("tune %+v, preset %+v", tune, tune.Preset)
	}
	if m := measured[0]; m.CardFreeMB == nil || *m.CardFreeMB != 100 || m.BusyPercent != 55 {
		t.Errorf("measured %+v", m)
	}
	if len(tune.Trying) != 0 {
		t.Errorf("an ended tune still tries %q", tune.Trying)
	}

	loads := len(b.loads)
	if _, err := s.Start(context.Background(), "qwen", Wish{Kind: models.ModelTuneQuick, KeepFreeMB: new(4096)}); err != nil {
		t.Fatal(err)
	}
	if tune = until(t, s, ended); tune.Preset != nil || tune.Reason != reasonCrowded || len(b.loads) != loads+1 {
		t.Errorf("asked for more than can be: %+v after %q", tune, b.loads[loads:])
	}

	loads = len(b.loads)
	if _, err := s.Start(context.Background(), "qwen", Wish{Kind: models.ModelTuneQuick, KeepFreeMB: new(0), Again: true}); err != nil {
		t.Fatal(err)
	}
	if tune = until(t, s, ended); tune.Preset != nil || len(b.loads) != loads+5 { // a card that is this full also gets the split of llama-server tried
		t.Errorf("no limit, everything again: %+v after %q", tune, b.loads[loads:])
	}
}

// Before the card was read afresh, the memory of a measurement could be that of the model before it.
func TestAMeasurementWithoutTheCardIsMadeAgain(t *testing.T) {
	b := newBench()
	s := b.service()
	attach(t, s)
	quick(t, s)
	until(t, s, ended)
	b.mu.Lock()
	b.card = func(string) int { return 5000 }
	b.mu.Unlock()
	quick(t, s)
	until(t, s, ended)
	if _, measured := s.Of("qwen"); len(measured) != 4 || measured[0].CardFreeMB == nil || len(b.loads) != 8 {
		t.Errorf("%d measurements from %d loads", len(measured), len(b.loads))
	}
}

// Speeds of other questions would stand beside the new ones as if they could be compared.
func TestAMeasurementWithOldQuestionsIsMadeAgain(t *testing.T) {
	b := newBench()
	s := b.service()
	attach(t, s)
	quick(t, s)
	until(t, s, ended)
	s.mu.Lock()
	for i := range s.data.Measurements {
		s.data.Measurements[i].Questions = 0
	}
	s.mu.Unlock()
	quick(t, s)
	until(t, s, ended)
	if _, measured := s.Of("qwen"); len(measured) != 4 || measured[0].Questions != speedQuestions || len(b.loads) != 8 {
		t.Errorf("%d measurements from %d loads", len(measured), len(b.loads))
	}
}

func TestTuneGivesWayAndGoesOn(t *testing.T) {
	b := newBench()
	b.onLoad = func(n int) {
		if n == 2 {
			b.wanted()
		}
	}
	s := b.service()
	attach(t, s)
	quick(t, s)
	until(t, s, ended)
	_, measured := s.Of("qwen")
	if len(measured) != 4 || len(b.loads) != 5 {
		t.Errorf("%d measurements from %d loads, want 4 from 5: only the one cut off is done again", len(measured), len(b.loads))
	}
	if b.takes[0] || !b.takes[len(b.takes)-1] {
		t.Errorf("asked quiet = %v, want a while without use only after giving way", b.takes)
	}
}

func TestTuneGoesOnAfterARestart(t *testing.T) {
	b := newBench()
	b.loading = true
	s := b.service()
	stop := attach(t, s)
	begin(t, s, 30)
	until(t, s, func(t models.ModelTune) bool { return t.State == models.ModelTuneRunning && t.Prepared })
	stop()
	if b.live != 0 {
		t.Fatal("a server was left when the service ended")
	}
	b.loading = false
	s = b.service()
	if tune, _ := s.Of("qwen"); tune.State != models.ModelTuneWaiting || tune.Reason != reasonRestarted {
		t.Fatalf("after the restart %+v", tune)
	}
	b.takes = nil
	attach(t, s)
	if tune := until(t, s, ended); tune.State != models.ModelTuneDone || !b.takes[0] {
		t.Errorf("tune %+v, quiet %v", tune, b.takes)
	}
}

func TestTuneChecksTheMemoryBeforeEachLoad(t *testing.T) {
	t.Run("a context that does not fit is never loaded, a shorter one is", func(t *testing.T) {
		b := newBench()
		b.cfg.Args, b.freeMB = []string{"-c", "32768"}, 20
		s := b.service()
		attach(t, s)
		quick(t, s)
		tune := until(t, s, ended)
		for _, load := range b.loads {
			if !strings.Contains(load, "-c 16384") {
				t.Errorf("loaded %q", load)
			}
		}
		if tune.Preset == nil || argNumber(tune.Preset.Args, contextFlags) != 16384 {
			t.Errorf("preset %+v", tune.Preset)
		}
	})
	t.Run("a model that does not fit at all is not loaded", func(t *testing.T) {
		b := newBench()
		b.freeMB = 1
		s := b.service()
		attach(t, s)
		quick(t, s)
		if tune := until(t, s, ended); tune.State != models.ModelTuneFailed || !strings.Contains(tune.Reason, "It needs about") || len(b.loads) != 0 {
			t.Errorf("tune %+v, loads %q", tune, b.loads)
		}
	})
}

func TestTuneEndsEarly(t *testing.T) {
	cases := []struct {
		name   string
		with   func(b *bench, s *Service)
		state  models.ModelTuneState
		reason string
	}{
		{"the owner stops it", func(b *bench, s *Service) { _ = s.Stop("qwen") }, models.ModelTuneStopped, ""},
		{"the model is removed", func(b *bench, _ *Service) { b.gone = true; b.loading = false }, models.ModelTuneFailed, reasonRemoved},
		{"llama-server is updated", func(b *bench, _ *Service) { b.build = "b2"; b.loading = false }, models.ModelTuneFailed, reasonChanged},
		{"the arguments change", func(b *bench, _ *Service) { b.cfg.Args = nil; b.loading = false }, models.ModelTuneFailed, reasonChanged},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b := newBench()
			s := b.service()
			b.onLoad = func(n int) {
				if n == 1 {
					if tc.state == models.ModelTuneStopped {
						tc.with(b, s)
						return
					}
					b.mu.Lock()
					defer b.mu.Unlock()
					tc.with(b, s)
				}
			}
			attach(t, s)
			begin(t, s, 30)
			tune := until(t, s, ended)
			if tune.State != tc.state || tune.Reason != tc.reason || tune.SpentSeconds <= 0 {
				t.Errorf("tune %+v", tune)
			}
		})
	}
	t.Run("the time runs out", func(t *testing.T) {
		b := newBench()
		b.loading = true
		s := b.service()
		begin(t, s, MinLimitMinutes)
		s.data.Tunes[0].SpentSeconds = MinLimitMinutes*60 - 0.05
		attach(t, s)
		if tune := until(t, s, ended); tune.State != models.ModelTuneDone || tune.Reason != reasonTimeUp || tune.SpentSeconds < MinLimitMinutes*60 {
			t.Errorf("tune %+v", tune)
		}
	})
	t.Run("the server refuses the model", func(t *testing.T) {
		b := newBench()
		b.exits = true
		s := b.service()
		attach(t, s)
		begin(t, s, 30)
		if tune := until(t, s, ended); tune.State != models.ModelTuneFailed || !strings.Contains(tune.Reason, "unknown model architecture") {
			t.Errorf("tune %+v", tune)
		}
	})
}

func TestTuneWaits(t *testing.T) {
	b := newBench()
	b.refuse = "A chat uses the model."
	s := b.service()
	attach(t, s)
	begin(t, s, 30)
	until(t, s, func(t models.ModelTune) bool { return t.Reason == b.refuse && t.State == models.ModelTuneWaiting })
	if _, err := s.Start(context.Background(), "qwen", Wish{Kind: models.ModelTuneFull, LimitMinutes: 30}); !errors.Is(err, ErrActive) {
		t.Errorf("a second start = %v", err)
	}
	if len(b.loads) != 0 {
		t.Errorf("loaded %q while it had to wait", b.loads)
	}
}

func TestStartIsRefused(t *testing.T) {
	s := newBench().service()
	for name, tc := range map[string]struct {
		model string
		wish  Wish
		want  error
	}{
		"without a kind":                   {"qwen", Wish{LimitMinutes: 30}, ErrKind},
		"with too short one":               {"qwen", Wish{Kind: models.ModelTuneFull, LimitMinutes: 1}, ErrLimit},
		"with too long one":                {"qwen", Wish{Kind: models.ModelTuneFull, LimitMinutes: MaxLimitMinutes + 1}, ErrLimit},
		"for another model":                {"cloud", Wish{Kind: models.ModelTuneQuick}, ErrNotLocal},
		"with less than nothing kept free": {"qwen", Wish{Kind: models.ModelTuneQuick, KeepFreeMB: new(-1)}, ErrKeepFree},
	} {
		if _, err := s.Start(context.Background(), tc.model, tc.wish); !errors.Is(err, tc.want) {
			t.Errorf("%s: %v, want %v", name, err, tc.want)
		}
	}
	if err := s.Stop("qwen"); !errors.Is(err, ErrNoTune) {
		t.Errorf("stop without a tune = %v", err)
	}
}

func TestLengthsFor(t *testing.T) {
	for _, tc := range []struct {
		context int
		args    []string
		want    string
	}{
		{32768, nil, "512 4096"}, {32768, []string{"-np", "4"}, "512 4096"}, {4096, nil, "512"}, {512, nil, "192"},
	} {
		var got []string
		for _, n := range lengthsFor(tc.context, tc.args) {
			got = append(got, strconv.Itoa(n))
		}
		if strings.Join(got, " ") != tc.want {
			t.Errorf("lengthsFor(%d, %v) = %v, want %s", tc.context, tc.args, got, tc.want)
		}
	}
}

func TestFullTuneChecksTheAnswers(t *testing.T) {
	b := newBench()
	b.cfg.Temperature = 0.7
	var once sync.Once
	b.wrong = func(n int) bool {
		if n == len(questions)+3 { // in the second round
			once.Do(b.wanted)
		}
		return n%len(questions) == 0
	}
	s := b.service()
	attach(t, s)
	begin(t, s, 0)
	tune := until(t, s, ended)
	if tune.State != models.ModelTuneDone || tune.LimitMinutes != DefaultLimitMinutes || tune.Step != "" || len(tune.Options) == 0 {
		t.Fatalf("tune %+v", tune)
	}
	now := tune.Options[0]
	if now.Asked != roundsPerChoice*len(questions) || now.Passed != now.Asked-roundsPerChoice || len(now.Goals) != 3 {
		t.Errorf("the arguments of now: %+v", now)
	}
	// The round that was cut off when a chat asked for the model is done again, and the one before it is not.
	if n := len(b.stored.Checks); n != roundsPerChoice {
		t.Errorf("%d rounds were kept, want %d", n, roundsPerChoice)
	}
	b.cfg.Temperature = 0.3
	begin(t, s, 0)
	if until(t, s, ended); len(b.stored.Checks) != 2*roundsPerChoice {
		t.Error("rounds with another temperature of the app were taken for these")
	}
}

func TestLaunchTemperature(t *testing.T) {
	file := models.ModelFileValues{Sampling: map[string]string{"temp": "0.1"}}
	for want, got := range map[float64]float64{
		0.5: launchTemperature([]string{"--temp", "0.5"}, file), 0.1: launchTemperature(nil, file), 0.8: launchTemperature(nil, models.ModelFileValues{}),
	} {
		if got != want {
			t.Errorf("%v, want %v", got, want)
		}
	}
}

func TestNothingIsKeptAfterAReset(t *testing.T) {
	b := newBench()
	s := b.service()
	if err := s.Clear(); err != nil {
		t.Fatal(err)
	}
	s.keep("qwen", func(d *models.ModelTunes) {
		d.Measurements = append(d.Measurements, models.TuneMeasurement{Model: "qwen"})
	})
	if len(b.stored.Measurements) != 0 {
		t.Errorf("%+v", b.stored)
	}
}

func TestAFailedLoadUnderAnotherNameOfTheFileIsTriedAgain(t *testing.T) {
	b := newBench()
	s := b.service()
	s.data.Measurements = []models.TuneMeasurement{
		{Model: "twin", Subject: models.TuneSubject{Path: "/m.gguf", Build: "b1"}, Failure: "no room"},
		{Model: "other", Subject: models.TuneSubject{Path: "/o.gguf", Build: "b1"}, Failure: "no room"},
	}
	quick(t, s)
	if got := s.data.Measurements; len(got) != 1 || got[0].Model != "other" {
		t.Errorf("%+v", got)
	}
}
