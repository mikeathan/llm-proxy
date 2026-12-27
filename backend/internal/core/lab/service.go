package lab

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"llm-proxy/internal/core/scriptbuild"
	"llm-proxy/internal/core/widgetsource"
)

// Store keeps experiments. An id it is given was made here.
type Store interface {
	// Load reads every experiment, without code. One that cannot be read is left out and named in the error, beside the others.
	Load() ([]Experiment, error)
	Save(Experiment) error
	Code(id string, version int) (string, error)
	SaveCode(id string, version int, code string) error
	// DeleteCode removes the picture of the version too.
	DeleteCode(id string, version int) error
	Picture(id string, version int) ([]byte, error)
	SavePicture(id string, version int, picture []byte) error
	Delete(id string) error
}

// Builder is the process's one build service (*scriptbuild.Service).
type Builder interface {
	StartWith(scriptbuild.Request) (string, error)
	Get(id string) (scriptbuild.View, bool)
	Wait(ctx context.Context, id string) (scriptbuild.View, bool)
	Cancel(id string) bool
	Written(id string, reply, from int) scriptbuild.Written
}

// Config is what a Service needs.
type Config struct {
	Store  Store
	Builds Builder
	// Now is the clock; nil means time.Now.
	Now func() time.Time
	// Warn is told of what could not be read or saved after the owner's own request was answered.
	Warn func(msg string, err error)
	// Note is told of what happened that is worth finding later.
	Note func(msg string, args ...any)
}

// Service is the owner's experiments. It holds them without their code and writes each change through to the store.
type Service struct {
	cfg  Config
	mu   sync.Mutex
	all  map[string]*Experiment
	wg   sync.WaitGroup
	ctx  context.Context
	stop context.CancelFunc
}

// New reads the experiments. A build that was running when the service last stopped is over: its version says so and can be tried again.
func New(cfg Config) *Service {
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Warn == nil {
		cfg.Warn = func(string, error) {}
	}
	if cfg.Note == nil {
		cfg.Note = func(string, ...any) {}
	}
	ctx, stop := context.WithCancel(context.Background())
	s := &Service{cfg: cfg, all: map[string]*Experiment{}, ctx: ctx, stop: stop}
	kept, err := cfg.Store.Load()
	if err != nil {
		cfg.Warn("some experiments could not be read", err)
	}
	for _, e := range kept {
		if interrupt(&e) {
			s.warn("an interrupted experiment could not be saved", cfg.Store.Save(e))
		}
		s.all[e.ID] = &e
	}
	return s
}

func (s *Service) warn(msg string, err error) {
	if err != nil {
		s.cfg.Warn(msg, err)
	}
}

// Close stops following builds. The build service is closed by its owner; a version whose build it ends is settled at the next start. None (nil) has nothing to close.
func (s *Service) Close() {
	if s == nil {
		return
	}
	s.stop()
	s.wg.Wait()
}

// List is every experiment, the last changed first.
func (s *Service) List() []Experiment {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Experiment, 0, len(s.all))
	for _, e := range s.all {
		out = append(out, clone(e))
	}
	slices.SortFunc(out, func(a, b Experiment) int {
		return cmp.Or(b.UpdatedAt.Compare(a.UpdatedAt), cmp.Compare(a.ID, b.ID))
	})
	return out
}

// Get is one experiment, with how far its build has got when one runs.
func (s *Service) Get(id string) (Experiment, *scriptbuild.View, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.all[id]
	if !ok {
		return Experiment{}, nil, ErrNotFound
	}
	if build := last(e).Build; build != "" {
		if v, found := s.cfg.Builds.Get(build); found {
			v.Code = "" // it is read as a version once it is kept
			return clone(e), &v, nil
		}
	}
	return clone(e), nil, nil
}

// Written is what the model has written of the build that runs, after what the reader holds of it; nothing when none runs.
func (s *Service) Written(id string, reply, from int) (scriptbuild.Written, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.all[id]
	if !ok {
		return scriptbuild.Written{}, ErrNotFound
	}
	return s.cfg.Builds.Written(last(e).Build, reply, from), nil
}

// Code is the page of one finished version.
func (s *Service) Code(id string, version int) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.all[id]
	if !ok {
		return "", ErrNotFound
	}
	return s.codeLocked(e, version)
}

func (s *Service) codeLocked(e *Experiment, version int) (string, error) {
	if v, ok := versionOf(e, version); !ok || v.State != StateReady {
		return "", ErrVersion
	}
	return s.cfg.Store.Code(e.ID, version)
}

// Create starts an experiment from a request, for a purpose or for the one the model finds in it (models.LabAuto). It is kept from the moment its build is accepted.
func (s *Service) Create(request, model string, purpose Purpose) (Experiment, error) {
	if !purpose.Valid() {
		return Experiment{}, ErrPurpose
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	id, err := newID()
	if err != nil {
		return Experiment{}, err
	}
	now := s.cfg.Now()
	e := &Experiment{ID: id, Title: titleOf(request), Model: model, Purpose: purpose, CreatedAt: now, UpdatedAt: now}
	return s.beginLocked(e, Version{Request: strings.TrimSpace(request)}, basis{})
}

// Change starts a new version from a finished one, in the owner's words. A picture of it goes to the model with them, when the owner chose that; nil for none.
func (s *Service) Change(id string, from int, request string, picture []byte) (Experiment, error) {
	if picture != nil {
		var err error
		if picture, err = cleanPicture(picture, maxShownSide); err != nil {
			return Experiment{}, err
		}
	}
	return s.next(id, Version{Request: strings.TrimSpace(request), From: from, Seen: picture != nil}, picture)
}

// Fix starts a new version from a finished one that stopped with an error in the owner's browser.
func (s *Service) Fix(id string, from int, fault Fault) (Experiment, error) {
	return s.next(id, Version{Fix: &fault, From: from}, nil)
}

func (s *Service) next(id string, v Version, picture []byte) (Experiment, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.all[id]
	if !ok {
		return Experiment{}, ErrNotFound
	}
	code, err := s.codeLocked(e, v.From)
	if err != nil {
		return Experiment{}, err
	}
	return s.beginLocked(e, v, basis{code: code, picture: picture})
}

// basis is what a version starts from: the code of the one it changes and, when the owner sent it, how that looks.
type basis struct {
	code    string
	picture []byte
}

// Retry asks once more for what the last version failed at. A picture that went with it is not kept, so it is asked without.
func (s *Service) Retry(id string) (Experiment, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.all[id]
	if !ok {
		return Experiment{}, ErrNotFound
	}
	last := *last(e)
	if last.State != StateFailed {
		return Experiment{}, ErrKept
	}
	code := ""
	if last.From > 0 {
		var err error
		if code, err = s.codeLocked(e, last.From); err != nil {
			return Experiment{}, err
		}
	}
	return s.beginLocked(e, Version{Request: last.Request, Fix: last.Fix, From: last.From}, basis{code: code})
}

// beginLocked starts the build of a version and keeps it. When the build is refused nothing has changed, and when the version cannot be saved its build is
// stopped, so that no build ever runs for something the owner cannot see.
func (s *Service) beginLocked(e *Experiment, v Version, from basis) (Experiment, error) {
	// The service would refuse these too, but cannot say that its own build is the one that runs.
	if len(e.Versions) > 0 && e.State() == StateBuilding {
		return Experiment{}, ErrBusy
	}
	text := v.Request
	if v.Fix != nil {
		var ok bool
		if text, ok = widgetsource.FixRequest(from.code, v.Fix.Name, v.Fix.Line); !ok {
			return Experiment{}, ErrInvalid
		}
	}
	build, err := s.cfg.Builds.StartWith(scriptbuild.Request{Kind: scriptbuild.KindExperiment, Text: text, Previous: from.code, Picture: from.picture, Model: e.Model, Purpose: e.Purpose})
	switch {
	case errors.Is(err, scriptbuild.ErrBusy):
		return Experiment{}, ErrBusy
	case errors.Is(err, scriptbuild.ErrInvalid):
		return Experiment{}, ErrInvalid
	case err != nil:
		return Experiment{}, fmt.Errorf("start the build: %w", err)
	}
	next := clone(e)
	v.Build, v.At = build, s.cfg.Now()
	dropped := begin(&next, v)
	if err := s.cfg.Store.Save(next); err != nil {
		s.cfg.Builds.Cancel(build)
		return Experiment{}, err
	}
	for _, n := range dropped {
		s.warn("an old version could not be deleted", s.cfg.Store.DeleteCode(next.ID, n))
	}
	s.all[next.ID] = &next
	s.wg.Add(1)
	go s.follow(next.ID, last(&next).N, build)
	return clone(&next), nil
}

// follow waits for a build and keeps what came of it: the build service forgets it after a while, and the owner may have closed the page.
func (s *Service) follow(id string, version int, build string) {
	defer s.wg.Done()
	view, ok := s.cfg.Builds.Wait(s.ctx, build)
	s.mu.Lock()
	defer s.mu.Unlock()
	// Deleted meanwhile: nothing may bring it back. Closing: what the build came to then is only that the service stopped.
	e, kept := s.all[id]
	if !kept || s.ctx.Err() != nil {
		return
	}
	if ok && view.State == scriptbuild.StateReady {
		if err := s.cfg.Store.SaveCode(id, version, view.Code); err != nil {
			s.cfg.Warn("an experiment's page could not be saved", err)
			view = scriptbuild.View{State: scriptbuild.StateFailed, Use: view.Use, Sentence: "The page could not be saved on this computer. Look at the free space, then try again."}
		}
	}
	settle(e, version, s.cfg.Now(), func(v *Version) {
		v.State, v.Sentence, v.Reason, v.Detail = StateFailed, view.Sentence, view.Reason, view.Detail
		v.Use = view.Use
		if ok && view.State == scriptbuild.StateReady {
			v.State = StateReady
		}
	})
	s.warn("an experiment could not be saved", s.cfg.Store.Save(*e))
}

// Stop ends the build that runs for an experiment, which stays.
func (s *Service) Stop(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.all[id]
	if !ok {
		return ErrNotFound
	}
	s.cfg.Builds.Cancel(last(e).Build)
	return nil
}

// Edit is what the owner may change of an experiment without a build; nil leaves a thing as it is.
type Edit struct {
	Title   *string  `json:"title"`
	Pinned  *bool    `json:"pinned"`
	Purpose *Purpose `json:"purpose"`
}

// Update renames or pins an experiment, or says what it is for, which the next build follows. None of them moves it in the list.
func (s *Service) Update(id string, edit Edit) (Experiment, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.all[id]
	if !ok {
		return Experiment{}, ErrNotFound
	}
	next := clone(e)
	if edit.Title != nil {
		next.Title = cleanTitle(*edit.Title)
		if n := utf8.RuneCountInString(next.Title); n == 0 || n > MaxTitleRunes {
			return Experiment{}, ErrTitle
		}
	}
	if edit.Pinned != nil {
		next.Pinned = *edit.Pinned
	}
	if edit.Purpose != nil {
		if !edit.Purpose.Valid() {
			return Experiment{}, ErrPurpose
		}
		next.Purpose = *edit.Purpose
	}
	if err := s.cfg.Store.Save(next); err != nil {
		return Experiment{}, err
	}
	s.all[id] = &next
	return clone(&next), nil
}

// Delete stops the build of an experiment and removes all of it.
func (s *Service) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.all[id]; !ok {
		return ErrNotFound
	}
	return s.deleteLocked(id)
}

func (s *Service) deleteLocked(id string) error {
	s.cfg.Builds.Cancel(last(s.all[id]).Build)
	if err := s.cfg.Store.Delete(id); err != nil {
		return err
	}
	delete(s.all, id)
	return nil
}

// DeleteAll removes every experiment. One that cannot be removed stays in the list.
func (s *Service) DeleteAll() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	var errs []error
	for id := range s.all {
		errs = append(errs, s.deleteLocked(id))
	}
	return errors.Join(errs...)
}

func newID() (string, error) {
	raw := make([]byte, 12)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return hex.EncodeToString(raw), nil
}
