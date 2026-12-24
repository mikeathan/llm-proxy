package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"math"
	"net/http"
	"os"
	"slices"
	"sync"
	"time"

	"github.com/shirou/gopsutil/v3/cpu"
	"llm-proxy/internal/core/llm"
	"llm-proxy/internal/core/llm/metadata"
	"llm-proxy/internal/core/llm/providers"
	"llm-proxy/internal/core/modeltune"
	"llm-proxy/internal/platform/metrics"
	"llm-proxy/internal/platform/network"
	"llm-proxy/internal/platform/persistence"
	"llm-proxy/internal/transport/http/handlers"
	"llm-proxy/models"
)

// wireModelTune builds the tune of local models. It needs the runtime that starts llama-server itself; with another one there is none.
func (s *AppServices) wireModelTune() {
	runtime, ok := s.Runtime.(*llm.LLMRuntimeManager)
	if !ok {
		return
	}
	slot := &tuneSlot{
		claim: func() (context.Context, func(), bool) {
			if s.runLane == nil {
				return nil, nil, false
			}
			return s.runLane.ClaimIdle()
		},
		active:    runtime.ActiveInfo,
		answering: providers.Answering,
		now:       time.Now,
		usedAt:    time.Now(),
	}
	inspector := providers.NewLlamaInspector()
	s.modelTune = modeltune.New(modeltune.Config{
		Model: func(name string) (models.ModelConfig, bool) { return localModel(runtime.ListModels(), name) },
		Subject: func(ctx context.Context, cfg models.ModelConfig) (models.TuneSubject, error) {
			engine, err := inspector.Inspect(ctx, s.AppCtx.GetSettings().Local.LlamaServerBinary)
			if err != nil {
				return models.TuneSubject{}, err
			}
			return tuneSubject(cfg, engine.Version, s.AppCtx.HostMetrics())
		},
		Files:    metadata.NewGGUFScanner(),
		Room:     func() (int64, error) { return roomForModel(s.AppCtx.FreshMetricsSnapshot()) },
		CardFree: func() (int, bool) { return cardFree(s.AppCtx.MetricsSnapshot()) },
		Busy:     func() float64 { return s.AppCtx.HostMetrics().LoadPct },
		Cores:    realCores,
		Take:     slot.take,
		Free: func(ctx context.Context, since time.Time) error {
			return trialError(runtime.FreeForTrial(ctx, since))
		},
		Start: func(ctx context.Context, model string, args []string, since time.Time) (modeltune.Server, error) {
			trial, err := runtime.StartTrial(ctx, model, args, since)
			if err != nil {
				return nil, trialError(err)
			}
			return trial, nil
		},
		Store: persistence.NewModelTuneStore(s.AppCtx.RootDir()),
		HTTP:  &http.Client{Transport: network.LLMChatTransport},
	})
	s.AppCtx.AfterFactoryReset("The model tunes", s.modelTune.Clear)
}

// modelTuneHandlers is nil when there is no tune, and then there are no routes for it.
func (s *AppServices) modelTuneHandlers() *handlers.ModelTuneHandlers {
	if s.modelTune == nil {
		return nil
	}
	return handlers.NewModelTuneHandlers(s.modelTune)
}

func trialError(err error) error {
	if errors.Is(err, llm.ErrTrialRefused) {
		return modeltune.ErrGaveWay
	}
	return err
}

// realCores counts the cores and not their hardware threads; 0 when the system does not say.
func realCores() int {
	n, err := cpu.Counts(false)
	if err != nil {
		return 0
	}
	return n
}

func localModel(list []models.ModelConfig, name string) (models.ModelConfig, bool) {
	for _, m := range list {
		if m.Name == name {
			return m, m.Provider == "" || m.Provider == models.ProviderLocal
		}
	}
	return models.ModelConfig{}, false
}

// tuneSubject is what the measurements of a model are true for. The host name and the size of the machine tell computers apart, so a data
// folder that moves to another one does not bring its speeds along.
func tuneSubject(cfg models.ModelConfig, build string, host metrics.HostMetrics) (models.TuneSubject, error) {
	st, err := os.Stat(cfg.Path)
	if err != nil {
		return models.TuneSubject{}, fmt.Errorf("the model's file cannot be read: %w", err)
	}
	name, err := os.Hostname()
	if err != nil {
		return models.TuneSubject{}, fmt.Errorf("the computer's name cannot be read: %w", err)
	}
	return models.TuneSubject{
		Path: cfg.Path, SizeBytes: st.Size(), ModTime: st.ModTime(), Build: build, Environment: digest(cfg.Environment),
		Computer: fmt.Sprintf("%s, %d cores, %.0f GB", name, host.Cores, math.Round(host.MemTotalMB/1024)),
	}, nil
}

func digest(environment map[string]string) string {
	if len(environment) == 0 {
		return ""
	}
	h := sha256.New()
	for _, k := range slices.Sorted(maps.Keys(environment)) {
		fmt.Fprintf(h, "%q=%q\n", k, environment[k])
	}
	return hex.EncodeToString(h.Sum(nil)[:8])
}

// roomForModel is how many bytes a model may take now: the free memory of the computer and of its graphics card, less the share of the main
// memory that is never a model's (ramShare). A card's reading that is missing or old counts as nothing free on it.
func roomForModel(m metrics.MetricsSnapshot) (int64, error) {
	if !m.MemKnown {
		return 0, errors.New("the free memory of this computer cannot be read, so no model is loaded to measure it")
	}
	free := m.MemAvailableMB - (1-ramShare)*m.MemTotalMB
	if card, known := cardFree(m); known {
		free += float64(card)
	}
	return int64(max(0, free) * bytesPerMB), nil
}

// cardFree is what is free on the graphics card, in MB. The used figure holds what the card borrows from the main memory (GTT), which is none of its own.
func cardFree(m metrics.MetricsSnapshot) (mb int, known bool) {
	g := m.GPU
	if g == nil || g.MemoryTotalMB <= 0 || m.GPUStale || unifiedMemory {
		return 0, false
	}
	return int(max(0, g.MemoryTotalMB-max(0, g.MemoryUsedMB-g.GttUsedMB))), true
}

// waitsForUse says in the owner's words that a model is in use; quiet is that the tune also waits for backgroundQuiet after that.
func (t *tuneSlot) waitsForUse(quiet bool) string {
	if quiet {
		return fmt.Sprintf("%s is in use. The tune goes on %.0f minutes after the last use of a model.", t.loaded(), backgroundQuiet.Minutes())
	}
	return t.loaded() + " is in use. The tune goes on when it is free."
}

// waitsForQuiet says how long is left of that wait, in whole minutes, so a wait is saved once a minute at most.
func (t *tuneSlot) waitsForQuiet(left time.Duration) string {
	wait := "a minute"
	if n := math.Ceil(left.Minutes()); n > 1 {
		wait = fmt.Sprintf("%.0f minutes", n)
	}
	return fmt.Sprintf("%s was used a moment ago. The tune goes on in about %s, unless a model is used before.", t.loaded(), wait)
}

// loaded names the model that is loaded.
func (t *tuneSlot) loaded() string {
	if a := t.active(); a != nil && a.Name != "" {
		return a.Name
	}
	return "A model"
}

// tuneSlot takes the local model for a tune, as its lowest user: only when no chat, job or caller has it or waits for it.
type tuneSlot struct {
	claim     func() (context.Context, func(), bool)
	active    func() *llm.ActiveModelInfo
	answering func(ctx context.Context, host string, port int) (answering, known bool)
	now       func() time.Time

	mu sync.Mutex
	// usedAt is when a model was last seen in use; at first when the service started, since what went before is not known.
	usedAt time.Time
}

// take asks for a hold. quiet asks for backgroundQuiet without use too, so a tune does not unload a model between two messages of a chat.
func (t *tuneSlot) take(quiet bool) (*modeltune.Hold, string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	since := t.now()
	hold, release, ok := t.claim()
	if !ok {
		t.usedAt = since
		return nil, t.waitsForUse(quiet)
	}
	idle, known := t.idle(hold)
	if !idle {
		release()
		t.usedAt = since
		return nil, t.waitsForUse(quiet)
	}
	if left := backgroundQuiet - since.Sub(t.lastUse()); (quiet || !known) && left > 0 {
		release()
		return nil, t.waitsForQuiet(left)
	}
	return &modeltune.Hold{Ctx: hold, Since: since, Release: release}, ""
}

// idle asks the loaded model itself, because a stack's question goes to it without a place in the lane.
func (t *tuneSlot) idle(ctx context.Context) (idle, known bool) {
	a := t.active()
	if a == nil || a.Port == 0 {
		return true, true
	}
	answering, known := t.answering(ctx, a.Host, a.Port)
	return !answering, known
}

func (t *tuneSlot) lastUse() time.Time {
	last := t.usedAt
	if a := t.active(); a != nil && a.Port != 0 {
		for _, at := range []time.Time{a.Started, a.LastUsed} {
			if at.After(last) {
				last = at
			}
		}
	}
	return last
}
