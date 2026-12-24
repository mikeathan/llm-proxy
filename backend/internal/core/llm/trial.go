package llm

import (
	"context"
	"errors"
	"fmt"
	"net"
	"slices"
	"strconv"
	"sync/atomic"
	"time"

	"llm-proxy/internal/core/llm/providers"
	"llm-proxy/internal/platform/logging"
	"llm-proxy/internal/platform/network"
	"llm-proxy/internal/platform/safe"
	"llm-proxy/models"
)

// ErrTrialRefused reports that a trial was not started, because a model is wanted or in use, or another trial runs.
var ErrTrialRefused = errors.New("the local model is in use")

// trialHost is where a trial listens: this computer only, whatever the model host is set to.
const trialHost = "127.0.0.1"

// Trial is a local model's server started with arguments being measured. It is never the active model: no request is
// sent to it, and the first request for any local model stops it (GetInstance).
type Trial struct {
	m          *LLMRuntimeManager
	server     *providers.RunningModel
	superseded atomic.Bool
}

// Address is where the trial listens, as host:port.
func (t *Trial) Address() string {
	return network.Join(trialHost, strconv.Itoa(t.server.Cfg.Port))
}

// Done is closed when the server has exited.
func (t *Trial) Done() <-chan struct{} { return t.server.Done() }

// Superseded reports that the trial was stopped for a request that needs a local model.
func (t *Trial) Superseded() bool { return t.superseded.Load() }

// FailureReason is the server's own words for why it exited.
func (t *Trial) FailureReason() string { return failureReason(t.server.Logs.String()) }

// Stop ends the server and returns when it has exited.
func (t *Trial) Stop() {
	t.m.mu.Lock()
	t.m.endTrialLocked(t)
	t.m.mu.Unlock()
	awaitExit(t.server)
}

// FreeForTrial unloads an idle local model and returns when its memory is free, so what a trial may take can be read
// before it is started. It is refused as StartTrial is.
func (m *LLMRuntimeManager) FreeForTrial(ctx context.Context, since time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.freeSlotForTrialLocked(ctx, since)
}

// StartTrial starts a server for a local model with args in place of its saved ones. An idle model is unloaded for it.
// It is refused when a caller asked for a local model since `since`, the time the caller made sure nobody uses one.
func (m *LLMRuntimeManager) StartTrial(ctx context.Context, name string, args []string, since time.Time) (*Trial, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	cfg, ok := m.models[name]
	if !ok || cfg.Provider != "" && cfg.Provider != models.ProviderLocal {
		return nil, ErrUnknownModel
	}
	if err := m.freeSlotForTrialLocked(ctx, since); err != nil {
		return nil, err
	}
	port, err := freeLoopbackPort()
	if err != nil {
		return nil, err
	}
	cfg = m.enrichModelLocked(cfg)
	cfg.Args, cfg.Port = slices.Clone(args), port
	local := providers.NewLocalProvider(cfg, m.registrar.ResolveBinary(), m.registrar.ListConfigs()[models.ProviderLocal].ModelDir, trialHost)
	if err := local.StartModel(ctx); err != nil {
		return nil, err
	}
	m.trial = &Trial{m: m, server: local.ActiveModel()}
	return m.trial, nil
}

// freeSlotForTrialLocked unloads an idle model and waits for its exit. The lock is released during the wait, so what
// may have changed is checked again after it.
func (m *LLMRuntimeManager) freeSlotForTrialLocked(ctx context.Context, since time.Time) error {
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		if m.trialRefusedLocked(since) {
			return ErrTrialRefused
		}
		if m.activeModel == nil {
			waited, err := m.awaitStopLocked(ctx)
			if err != nil || !waited {
				return err
			}
			continue
		}
		waiter := m.signalStopLocked()
		m.mu.Unlock()
		waiter()
		m.mu.Lock()
	}
}

func (m *LLMRuntimeManager) trialRefusedLocked(since time.Time) bool {
	select {
	case <-m.stopCh:
		return true
	default:
	}
	a := m.activeModel
	return m.trial != nil || a != nil && (a.LastUsed.After(since) || a.AskedAt.After(since))
}

// supersedeTrialLocked stops the trial for a request that needs a local model. The start that follows waits for its
// exit (awaitStopLocked).
func (m *LLMRuntimeManager) supersedeTrialLocked() {
	if t := m.trial; t != nil {
		t.superseded.Store(true)
		logging.Info("stopping a trial server for a model request", "model", t.server.Cfg.Name)
		m.endTrialLocked(t)
		safe.Go("trial server exit", func() { awaitExit(t.server) })
	}
}

func (m *LLMRuntimeManager) endTrialLocked(t *Trial) {
	if m.trial != t {
		return
	}
	m.trial = nil
	terminate(t.server)
	m.stopping = t.server.Done()
}

// freeLoopbackPort finds a port nobody listens on.
func freeLoopbackPort() (int, error) {
	l, err := net.Listen("tcp", network.Join(trialHost, "0"))
	if err != nil {
		return 0, fmt.Errorf("find a free port: %w", err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port, nil
}
