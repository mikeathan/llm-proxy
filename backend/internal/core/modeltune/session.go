package modeltune

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"

	"llm-proxy/internal/platform/logging"
	"llm-proxy/models"
)

// loop waits for a tune, then for the model to be free, and works on the tune until it ends or has to give way.
func (s *Service) loop(ctx context.Context) {
	for ctx.Err() == nil {
		name, quiet, ok := s.nextActive()
		if !ok {
			select {
			case <-s.wake:
			case <-ctx.Done():
			}
			continue
		}
		hold, why := s.cfg.Take(quiet)
		if hold == nil {
			s.waitFor(name, why)
			_ = sleep(ctx, s.waitPoll)
			continue
		}
		s.session(ctx, name, hold)
	}
}

// waitFor says why the tune waits. It is saved only when that changes, so a long wait writes little.
func (s *Service) waitFor(name, why string) {
	if tune, _ := s.Of(name); why != "" && tune != nil && (tune.State != models.ModelTuneWaiting || tune.Reason != why) {
		s.update(name, func(t *models.ModelTune) { t.State, t.Reason = models.ModelTuneWaiting, why })
	}
}

// session works on one tune while it holds the model, within what is left of its time.
func (s *Service) session(app context.Context, name string, hold *Hold) {
	defer hold.Release()
	began := time.Now()
	var left time.Duration
	var started time.Time
	if !s.update(name, func(t *models.ModelTune) {
		started = t.StartedAt
		t.State, t.Reason = models.ModelTuneRunning, ""
		left = time.Duration(t.LimitMinutes)*time.Minute - time.Duration(t.SpentSeconds*float64(time.Second))
	}) {
		return
	}
	ctx, cancel := context.WithTimeout(hold.Ctx, left)
	defer cancel()
	defer context.AfterFunc(app, cancel)()
	s.setRunning(name, cancel)
	err := s.work(ctx, name, hold.Since)
	s.setRunning("", nil)
	if now, _ := s.Of(name); now == nil || !now.StartedAt.Equal(started) {
		return // stopped or cleared, and perhaps started again meanwhile: that is another tune
	}
	s.update(name, func(t *models.ModelTune) { t.SpentSeconds += time.Since(began).Seconds() })
	switch {
	case err == nil:
		return // ended, by itself or by the owner
	case app.Err() != nil:
		return // it goes on at the next start of the service
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		s.finish(name, models.ModelTuneDone, reasonTimeUp)
	case errors.Is(err, ErrGaveWay), ctx.Err() != nil:
		s.gaveWay(name)
	default:
		s.finish(name, models.ModelTuneFailed, err.Error())
	}
}

func (s *Service) gaveWay(name string) {
	s.mu.Lock()
	s.quiet = true
	s.mu.Unlock()
	s.waitFor(name, reasonGaveWay)
}

func (s *Service) setRunning(name string, cancel context.CancelFunc) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.runningModel, s.running, s.runningSince = name, cancel, time.Now()
}

// work measures until the search has nothing left to try. It returns nil when the tune has ended.
func (s *Service) work(ctx context.Context, name string, since time.Time) error {
	if err := s.cfg.Free(ctx, since); err != nil {
		return err
	}
	for {
		tune, _ := s.Of(name)
		if tune == nil || !tune.State.Active() {
			return nil
		}
		cfg, ok := s.cfg.Model(name)
		if !ok {
			return errors.New(reasonRemoved)
		}
		if subject, err := s.cfg.Subject(ctx, cfg); err != nil {
			return err
		} else if !subject.Equal(tune.Subject) || !slices.Equal(cfg.Args, tune.BaseArgs) {
			return errors.New(reasonChanged)
		}
		if ended, err := s.step(ctx, *tune, since); ended || err != nil {
			return err
		}
	}
}

// step does the next thing: look at the memory first, then one load, then the end.
func (s *Service) step(ctx context.Context, tune models.ModelTune, since time.Time) (ended bool, err error) {
	file, err := s.cfg.Files.FileValues(ctx, tune.Subject.Path)
	if err != nil {
		return false, err
	}
	fit := fitter{files: s.cfg.Files, room: s.cfg.Room, path: tune.Subject.Path, file: file, poll: s.roomPoll, wait: s.roomWait, settle: s.settle}
	if !tune.Prepared {
		return false, s.prepare(ctx, tune, fit)
	}
	s.mu.Lock()
	known, checks := s.knownLocked(tune), s.checksLocked(tune)
	s.mu.Unlock()
	args, rounds := plan(tune, known, checks)
	switch {
	case args == nil && !slices.ContainsFunc(known, func(m models.TuneMeasurement) bool { return m.Failure == "" }):
		return false, errors.New(nothingRan(known))
	case args == nil:
		reason := ""
		if climbed(tune, known).crowded {
			reason = reasonCrowded
		}
		s.finish(tune.Model, models.ModelTuneDone, reason)
		return true, nil
	case rounds > 0:
		return false, s.checkAnswers(ctx, tune, args, rounds, fit, since)
	}
	return false, s.measureSpeed(ctx, tune, args, fit, since)
}

// begin says what the tune is busy with. It is saved only when that changes.
func (s *Service) begin(tune models.ModelTune, step models.TuneStep, args []string) {
	if tune.Step != step || !slices.Equal(tune.Trying, args) {
		s.update(tune.Model, func(t *models.ModelTune) { t.Step, t.Trying = step, args })
	}
}

// keep adds what was found and works out again what can be suggested.
func (s *Service) keep(model string, add func(*models.ModelTunes)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	at := s.indexLocked(model)
	if at < 0 {
		return // a factory reset came first
	}
	add(&s.data)
	if s.data.Tunes[at].State.Active() {
		s.compareLocked(&s.data.Tunes[at])
	}
	s.saveLocked()
}

// measureSpeed loads the model once and measures how fast it is.
func (s *Service) measureSpeed(ctx context.Context, tune models.ModelTune, args []string, fit fitter, since time.Time) error {
	s.begin(tune, models.TuneMeasuresSpeed, args)
	got := models.TuneMeasurement{Model: tune.Model, Subject: tune.Subject, Args: args, Questions: speedQuestions, Lengths: tune.Lengths, At: time.Now()}
	failure, err := s.trial(ctx, tune.Model, args, fit, since, func(p probe, found before) (err error) {
		got.BusyPercent = found.busy
		got.Context = p.context(ctx)
		if got.Points, err = p.measure(ctx, got.Lengths, tune.Temperature); err != nil {
			return err
		}
		if after, err := s.cfg.Room(); err == nil && found.room > after {
			got.MemoryMB = int((found.room - after) / bytesPerMB)
		}
		if free, known := s.cfg.CardFree(); known { // of the reading Room has just taken
			got.CardFreeMB = &free
		}
		return nil
	})
	if err != nil {
		return err
	}
	if got.Failure = failure; failure != "" {
		got.Points = nil
	}
	s.keep(tune.Model, func(d *models.ModelTunes) { d.Measurements = append(d.Measurements, got) })
	return nil
}

// checkAnswers loads the model once and does the tasks, that many rounds. Each round is kept when it is done, so a tune that gives way repeats one at most.
func (s *Service) checkAnswers(ctx context.Context, tune models.ModelTune, args []string, rounds int, fit fitter, since time.Time) error {
	s.begin(tune, models.TuneChecksAnswers, args)
	round := func() models.TuneCheck {
		return models.TuneCheck{Model: tune.Model, Subject: tune.Subject, Args: args, Set: questionSet, Temperature: tune.Temperature, At: time.Now()}
	}
	failure, err := s.trial(ctx, tune.Model, args, fit, since, func(p probe, _ before) error {
		for range rounds {
			got := round()
			var err error
			if got.Passed, got.Missed, err = p.answers(ctx, tune.Temperature); err != nil {
				return err
			}
			s.keep(tune.Model, func(d *models.ModelTunes) { d.Checks = append(d.Checks, got) })
		}
		return nil
	})
	if err == nil && failure != "" {
		got := round()
		got.Failure = failure
		s.keep(tune.Model, func(d *models.ModelTunes) { d.Checks = append(d.Checks, got) })
	}
	return err
}

func nothingRan(known []models.TuneMeasurement) string {
	if len(known) == 0 {
		return reasonNothing
	}
	return reasonNothing + " " + known[len(known)-1].Failure
}

// prepare looks at the file and the free memory once and keeps what the search needs to know.
func (s *Service) prepare(ctx context.Context, tune models.ModelTune, fit fitter) error {
	need, room, err := fit.check(ctx, tune.BaseArgs)
	if err != nil {
		return err
	}
	longest, err := fit.longestContext(ctx, tune.BaseArgs, room)
	if err != nil {
		return err
	}
	if need > room && longest == 0 {
		return errors.New(doesNotFit(need, room))
	}
	s.update(tune.Model, func(t *models.ModelTune) {
		t.Prepared, t.Layers, t.ContextRoom = true, fit.file.Layers, longest
		t.DraftLayers, t.Cores = fit.file.DraftLayers, s.cfg.Cores()
		served := fit.contextOf(tune.BaseArgs)
		if need > room {
			t.ShortContext, served = longest, longest
		}
		t.Lengths = lengthsFor(served, tune.BaseArgs)
		t.LaunchTemperature = launchTemperature(tune.BaseArgs, fit.file)
	})
	return nil
}

// launchTemperature is the one a request without its own gets: of the arguments, else of the model file, else llama-server's.
func launchTemperature(args []string, file models.ModelFileValues) float64 {
	for _, v := range []string{argValue(args, temperatureFlags), file.Sampling[temperatureKey]} {
		if t, err := strconv.ParseFloat(v, 64); err == nil {
			return t
		}
	}
	return serverTemperature
}

func doesNotFit(need, room int64) string {
	const gb = 1 << 30 // as the memory figures of the admin page
	return fmt.Sprintf("It needs about %.1f GB and %.1f GB may be taken now.", float64(need)/gb, float64(max(room, 0))/gb)
}

// before is what was found just before a load: the room for a model, and how busy other programs kept the processor.
type before struct {
	room int64
	busy float64
}

// trial checks the memory, loads the model with the arguments and hands the server to use, with what was found before. What the arguments are to
// blame for is the failure; an error means the tune had to stop.
func (s *Service) trial(ctx context.Context, model string, args []string, fit fitter, since time.Time, use func(p probe, found before) error) (failure string, err error) {
	s.cfg.Busy() // what follows is counted from here
	need, room, err := fit.check(ctx, args)
	if err != nil {
		return "", err
	}
	if need > room {
		return doesNotFit(need, room), nil
	}
	found := before{room, s.cfg.Busy()}
	server, err := s.cfg.Start(ctx, model, args, since)
	if err != nil {
		return "", err
	}
	defer server.Stop()
	logging.Info("model tune loads", "model", model, "args", logging.MaskArgs(args))
	p := probe{base: "http://" + server.Address(), http: s.cfg.HTTP, poll: s.readyPoll}
	if err = s.load(ctx, p, server); err == nil {
		err = use(p, found)
	}
	switch {
	case err == nil:
		return "", nil
	case server.Superseded():
		return "", ErrGaveWay
	case ctx.Err() != nil:
		return "", ctx.Err()
	}
	return failureOf(server, err), nil
}

// load waits until the model is ready, within the time a load may take.
func (s *Service) load(ctx context.Context, p probe, server Server) error {
	ctx, cancel := context.WithTimeout(ctx, loadTimeout)
	defer cancel()
	return p.ready(ctx, server.Done())
}

func failureOf(server Server, err error) string {
	if errors.Is(err, errExited) {
		if why := server.FailureReason(); why != "" {
			return "llama-server stopped: " + why
		}
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "The model did not load in time."
	}
	return err.Error()
}
