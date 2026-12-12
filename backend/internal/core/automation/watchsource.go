package automation

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"sync"
	"time"

	"llm-proxy/models"
)

// A "watch" trigger looks at an https address every so often and starts the automation only when what it finds is different from the last look. The look is
// a guarded fetch with no model behind it (a hash of the page text), so a quiet page costs nothing; the first look only remembers the page. What changed is
// not handed to the run: the task reads the address itself with its own tools, so a page's text never reaches a prompt through the trigger.
const watchFetchTimeout = 30 * time.Second

// WatchFetcher reads the text at an address through the application's guarded network path (the guardrails, the size cap, redirect checks).
type WatchFetcher func(ctx context.Context, url string) (string, error)

type watchSource struct {
	d     *Dispatcher
	entry *AutomationEntry
	url   string
	every time.Duration

	mu     sync.Mutex
	failed bool // the last look failed: said once, not at every look
}

func newWatchSource(d *Dispatcher, entry *AutomationEntry) (*watchSource, bool) {
	et, isEvent := entry.Trigger.(eventTrigger)
	if !isEvent || d.watchFetch == nil {
		return nil, false
	}
	return &watchSource{d: d, entry: entry, url: et.Value(), every: et.watchEvery()}, true
}

func (s *watchSource) run(ctx context.Context) {
	timer := time.NewTimer(0) // the first look is at once: it stores the baseline
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		s.look(ctx)
		timer.Reset(s.every)
	}
}

func (s *watchSource) look(ctx context.Context) {
	fctx, cancel := context.WithTimeout(ctx, watchFetchTimeout)
	defer cancel()
	text, err := s.d.watchFetch(fctx, s.url)
	if err != nil {
		s.mu.Lock()
		first := !s.failed
		s.failed = true
		s.mu.Unlock()
		if first && ctx.Err() == nil {
			s.d.logger.Warn("Watch trigger could not read its address; it will look again", "workspace", s.entry.Workspace, "automation", s.entry.Name, "error", err)
		}
		return
	}
	s.mu.Lock()
	s.failed = false
	s.mu.Unlock()
	sum := sha256.Sum256([]byte(text))
	hash := hex.EncodeToString(sum[:])
	last, err := s.d.persistence.ReadWatchHash(s.entry.Workspace, s.entry.Name)
	if err != nil {
		s.d.logger.Warn("Watch baseline unreadable; starting afresh", "workspace", s.entry.Workspace, "automation", s.entry.Name, "error", err)
		last = ""
	}
	if hash == last {
		return
	}
	if err := s.d.persistence.WriteWatchHash(s.entry.Workspace, s.entry.Name, hash); err != nil {
		s.d.logger.Error("Watch baseline could not be stored", "workspace", s.entry.Workspace, "automation", s.entry.Name, "error", err)
		return // not storing it would make every look fire
	}
	if last == "" {
		return // the first look: only a baseline
	}
	reason := &models.RunReason{Kind: models.RunReasonWatch, Summary: "The watched address changed", SourceID: s.entry.ID}
	if _, err := s.d.admitRun(s.entry, false, RunOptions{Reason: reason}); err != nil {
		s.d.logger.Error("Watch trigger admission failed", "workspace", s.entry.Workspace, "automation", s.entry.Name, "error", err)
	}
}
