package automation

import (
	"context"
	"path"
	"slices"
	"strings"
	"sync"
	"time"

	"llm-proxy/internal/core/assistant/prompts"
	"llm-proxy/internal/platform/persistence"
	"llm-proxy/models"
)

// The "file" trigger watches one folder of the workspace by looking at it every few seconds. A look is a directory read (cheap, no inotify limits, the same
// on every platform), and a file counts as complete once its size and time did not change between two looks, so a file still being copied in is left alone.
// A run claims the complete files present when it starts and, when it ends, moves them to done/ (or failed/ when the run failed): nothing is processed
// twice and nothing is lost. A file that lands while a run is going stays in the folder and starts the next run (the lane keeps one pending rerun).
const (
	defaultFilePoll = 5 * time.Second
	// maxInboxBatch bounds what one run claims, so a folder with thousands of files is worked through in several runs instead of one huge move.
	maxInboxBatch = 200
)

// splitFileGlob returns the folder a pattern watches and the file-name pattern: "inbox/*.pdf" is ("inbox", "*.pdf"), "*.csv" is (".", "*.csv"). Only the last
// step may hold wildcards, so the folder is always a plain path.
func splitFileGlob(glob string) (dir, pattern string, ok bool) {
	clean := path.Clean(strings.ReplaceAll(glob, `\`, "/"))
	dir, pattern = path.Split(clean)
	dir = strings.TrimSuffix(dir, "/")
	if dir == "" {
		dir = "."
	}
	return dir, pattern, !strings.ContainsAny(dir, "*?[") && pattern != ""
}

type fileSig struct {
	size int64
	at   time.Time
}

type fileSource struct {
	d       *Dispatcher
	entry   *AutomationEntry
	dir     string
	pattern string

	mu      sync.Mutex         // held while the folder is read or files are moved, so a look never sees a run's files half filed away
	seen    map[string]fileSig // what the last look saw, by name
	stable  []string           // complete files at the last look, sorted
	fired   []string           // the set a run was last asked for; no second request for the same set
	claimed []string
	answers []string // what had been asked for when the present run claimed its files
}

func newFileSource(d *Dispatcher, entry *AutomationEntry) (*fileSource, bool) {
	dir, pattern, ok := splitFileGlob(entry.Trigger.Value())
	if !ok {
		return nil, false
	}
	return &fileSource{d: d, entry: entry, dir: dir, pattern: pattern, seen: map[string]fileSig{}}, true
}

func (s *fileSource) run(ctx context.Context) {
	tick := time.NewTicker(s.d.filePollEvery())
	defer tick.Stop()
	for {
		s.look()
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// look reads the folder once: it refreshes which files are complete and, when a set of complete files nobody has asked a run for is waiting, asks for one.
func (s *fileSource) look() {
	if !s.refresh() {
		return
	}
	reason := &models.RunReason{Kind: models.RunReasonFile, Summary: "Files arrived in " + s.dir + " (" + s.pattern + ")", SourceID: s.entry.ID}
	if _, err := s.d.admitRun(s.entry, false, RunOptions{Reason: reason}); err != nil {
		s.d.logger.Error("File trigger admission failed", "workspace", s.entry.Workspace, "automation", s.entry.Name, "error", err)
	}
}

// refresh notes which files are complete and reports whether they are a set to ask a run for.
func (s *fileSource) refresh() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	files, err := s.d.persistence.ListInbox(s.entry.Workspace, s.dir, s.pattern)
	if err != nil {
		s.d.logger.Warn("File trigger could not read its folder", "workspace", s.entry.Workspace, "automation", s.entry.Name, "dir", s.dir, "error", err)
		return false
	}
	next := make(map[string]fileSig, len(files))
	var stable []string
	for _, f := range files {
		sig := fileSig{f.Size, f.ModTime}
		next[f.Name] = sig
		if prev, ok := s.seen[f.Name]; ok && prev == sig {
			stable = append(stable, f.Name)
		}
	}
	slices.Sort(stable)
	s.seen, s.stable = next, stable
	fire := len(stable) > 0 && !slices.Equal(stable, s.fired)
	if fire || len(stable) == 0 {
		s.fired = stable
	}
	return fire
}

// claim takes the complete files present now for the run that is starting.
func (s *fileSource) claim() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.claimed = slices.Clone(s.stable[:min(len(s.stable), maxInboxBatch)])
	s.answers = s.fired
}

// finish files the claimed files away: done when the run completed, failed when it failed. A run that did not really happen (stopped, or never reached the
// model with an answer) leaves them in the folder for the next one.
func (s *fileSource) finish(sub string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	files := s.claimed
	s.claimed = nil
	if sub == "" {
		return
	}
	now := s.d.now()
	for _, name := range files {
		if err := s.d.persistence.MoveInbox(s.entry.Workspace, s.dir, name, sub, now); err != nil {
			s.d.logger.Warn("File trigger could not file a processed file away", "workspace", s.entry.Workspace, "automation", s.entry.Name, "file", name, "error", err)
		}
	}
	s.stable = without(s.stable, files)
	if slices.Equal(s.fired, s.answers) {
		s.fired = nil // nothing more was asked for: the next look decides afresh
	} else {
		s.fired = without(s.fired, files) // files that landed during the run have their own run waiting
	}
}

// without returns the names that are not in gone.
func without(names, gone []string) []string {
	return slices.DeleteFunc(slices.Clone(names), func(n string) bool { return slices.Contains(gone, n) })
}

// inboxSub is the folder a run's outcome sorts its files into; "" leaves them where they are.
func inboxSub(resp *ExecuteResponse, runErr error) string {
	switch {
	case runErr != nil && isCancelled(runErr):
		return ""
	case runErr != nil:
		return persistence.InboxFailed
	case resp == nil:
		return ""
	default:
		return persistence.InboxDone
	}
}

// withInboxHint tells a file-triggered run where its files are.
func withInboxHint(entry *AutomationEntry, task string) string {
	if entry.Trigger == nil || entry.Trigger.Type() != models.TriggerFile { // a one-off run has no trigger
		return task
	}
	dir, pattern, ok := splitFileGlob(entry.Trigger.Value())
	if !ok {
		return task
	}
	return task + prompts.AutomationInboxBlock(dir, pattern)
}
