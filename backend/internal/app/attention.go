package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"llm-proxy/internal/core/attention"
	"llm-proxy/internal/core/automation"
	"llm-proxy/internal/core/tools"
	"llm-proxy/internal/platform/logging"
	"llm-proxy/internal/platform/storage"
	"llm-proxy/internal/transport/http/handlers"
	"llm-proxy/models"
)

// attentionFile is the file in the data folder that keeps the attention policy's counters and the messages it holds for the digest.
const attentionFile = "attention.json"

// initAttention builds the attention policy and hands it to the two senders the owner routed through it: notify_user and the failure
// notices of automations (the dispatcher takes it from AttentionGate). With the policy off (the shipped state) it sends exactly as before.
// The digest loop is started by StartAttention, from the app's one lifecycle place.
func (c *Container) initAttention(s *AppServices) {
	root := s.AppCtx.RootDir()
	svc, err := attention.New(attention.Deps{
		Config: s.attentionConfig,
		Send:   s.attentionSend,
		Store:  &attentionStore{path: filepath.Join(root, attentionFile)},
	})
	if err != nil {
		logging.Warn("attention policy disabled: the saved state could not be read", "error", err)
		return
	}
	s.attention = svc
	s.presence = attention.NewPresence(time.Now)
	s.AppCtx.AfterFactoryReset("Your held messages", func() error {
		if err := svc.Reset(); err != nil {
			return err
		}
		return removeIfPresent(filepath.Join(root, attentionFile))
	})
	c.Core.AppCtx.dataMgr.Settings().OnChange(func(models.UserSettings) { svc.Wake() })
	if registry := localRegistry(s.toolProvider); registry != nil {
		registry.Attention = svc
	}
}

// StartAttention runs the digest loop until ctx ends (Constitution II.2/II.14).
func (s *AppServices) StartAttention(ctx context.Context) {
	if s.attention != nil {
		go s.attention.Run(ctx)
	}
}

// AttentionGate is the policy as the dispatcher takes it for failure notices, or nil while there is none (a nil pointer inside the interface
// would not be nil).
func (s *AppServices) AttentionGate() automation.FailureGate {
	if s.attention == nil {
		return nil
	}
	return s.attention
}

// attentionView is the policy as the handlers read it, or nil while there is none (a nil *Service inside the interface would not be nil).
func (s *AppServices) attentionView() handlers.AttentionView {
	if s.attention == nil {
		return nil
	}
	return s.attention
}

// attentionConfig reads the owner's policy from the settings; the zone is the Reminders timezone, stated once.
func (s *AppServices) attentionConfig() attention.Config {
	set := s.AppCtx.GetSettings()
	a := set.Attention
	if a == nil {
		return attention.Config{}
	}
	return attention.Config{
		Enabled: a.Enabled, QuietStart: a.QuietStart, QuietEnd: a.QuietEnd, Budget: a.Budget, DigestAt: a.DigestAt, UrgentCap: a.UrgentCap,
		Timezone: set.Reminders.Effective().Timezone,
	}
}

// attentionSend delivers to the owner's connectors: to every enabled one of a type (or all of them), or to the one a caller named by its
// configured name. It is the same send each routed caller made before the policy existed.
func (s *AppServices) attentionSend(ctx context.Context, d attention.Delivery) error {
	comm := communicationTools(s.toolProvider)
	if comm == nil {
		return errors.New("communication tools not configured")
	}
	if d.ByName {
		return sendByName(ctx, comm, d)
	}
	if routed, ok := s.presence.Route(d, s.presenceWindow(), func(name string) bool { _, found := comm.GetByName(name); return found }); ok {
		if err := sendByName(ctx, comm, routed); err == nil {
			return nil
		}
		// The channel the owner last used could not take it: every connector, as before the routing.
	}
	if d.Plain {
		return comm.NotifyAllPlain(ctx, d.Body, d.Connector)
	}
	return comm.NotifyAll(ctx, d.Body, d.Connector)
}

// presenceWindow is how long a connector the owner wrote from counts as present; zero while the policy or the routing is off.
func (s *AppServices) presenceWindow() time.Duration {
	a := s.AppCtx.GetSettings().Attention
	if a == nil || !a.Enabled {
		return 0
	}
	return time.Duration(a.PresenceMinutes) * time.Minute
}

func sendByName(ctx context.Context, comm *tools.CommunicationTools, d attention.Delivery) error {
	conn, ok := comm.GetByName(d.Connector)
	if !ok {
		return fmt.Errorf("connector %q is not configured or enabled", d.Connector)
	}
	if p, ok := conn.(tools.PlainSender); ok && d.Plain {
		return p.SendPlain(ctx, d.Body)
	}
	return conn.Send(ctx, d.Body)
}

// attentionStore keeps the policy's state in one small JSON file, written whole and atomically.
type attentionStore struct {
	path string
	mu   sync.Mutex
}

func (a *attentionStore) Load() (attention.State, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	data, err := os.ReadFile(a.path)
	if errors.Is(err, os.ErrNotExist) {
		return attention.State{}, nil
	}
	if err != nil {
		return attention.State{}, err
	}
	var st attention.State
	if err := json.Unmarshal(data, &st); err != nil {
		return attention.State{}, fmt.Errorf("the attention file is not readable: %w", err)
	}
	return st, nil
}

func (a *attentionStore) Save(st attention.State) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	return storage.WriteAtomic(a.path, "attention-*.tmp", data, storage.ClassData)
}
