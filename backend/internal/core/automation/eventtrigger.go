package automation

import (
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"strings"
	"time"

	"llm-proxy/models"
)

// The event triggers (SPEC-007) start a run when something happens instead of on a clock. They satisfy Trigger so the registry holds
// them like any other, but they never ask to run on a time: the dispatcher starts a source for them (see events.go) or, for "after",
// a finished run fires them (after.go).

// The outcomes an "after" trigger can wait for.
const (
	afterCompleted = "completed"
	afterFailed    = "failed"
	afterAny       = "any"
)

// maxAfterChain is how many automations may follow one another (A, then B after A, ...). A longer chain is refused when the last link is saved.
const maxAfterChain = 5

// minWatchEvery is the shortest interval between two looks of a watch trigger: it protects cloud quotas and other people's sites.
const minWatchEvery = 5 * time.Minute

// Why an event trigger is refused.
var (
	ErrAfterNeedsName   = errors.New("an 'after' trigger names the automation it follows, e.g. nightly or nightly:failed")
	ErrAfterSelf        = errors.New("an automation cannot follow itself")
	ErrAfterCycle       = errors.New("these automations would follow each other in a loop")
	ErrAfterTooLong     = fmt.Errorf("a chain of automations may have at most %d links", maxAfterChain)
	ErrFileGlobUnsafe   = errors.New("a 'file' trigger takes a path inside the workspace, like inbox/*.pdf (no leading slash, no '..')")
	ErrFileGlobBad      = errors.New("the file pattern is not valid")
	ErrWatchNeedsHTTPS  = errors.New("a 'watch' trigger takes an https:// address")
	ErrWatchEveryTooLow = fmt.Errorf("a 'watch' trigger looks at most every %s", minWatchEvery)
)

// eventTrigger is the Trigger of a type that no clock drives.
type eventTrigger struct {
	typ   models.TriggerType
	value string
	every time.Duration
}

func (t eventTrigger) ShouldRun(_, _ time.Time) bool { return false }
func (t eventTrigger) NextRun(_ time.Time) time.Time { return time.Time{} }
func (t eventTrigger) Type() models.TriggerType      { return t.typ }
func (t eventTrigger) Value() string                 { return t.value }
func (t eventTrigger) watchEvery() time.Duration     { return t.every }

// TriggerEvery is how often a watch trigger looks (a Go duration as text), empty for every other trigger.
func TriggerEvery(t Trigger) string {
	if et, ok := t.(eventTrigger); ok && et.every > 0 {
		return et.every.String()
	}
	return ""
}

// IsEventTrigger reports whether a type starts runs from an event rather than a clock.
func IsEventTrigger(t models.TriggerType) bool {
	return t == models.TriggerAfter || t == models.TriggerFile || t == models.TriggerWatch
}

func newEventTrigger(cfg models.TriggerConfig) (Trigger, error) {
	value := strings.TrimSpace(cfg.Value)
	switch cfg.Type {
	case models.TriggerAfter:
		if _, _, err := ParseAfter(value); err != nil {
			return nil, err
		}
		return eventTrigger{typ: cfg.Type, value: value}, nil
	case models.TriggerFile:
		if err := validateFileGlob(value); err != nil {
			return nil, err
		}
		return eventTrigger{typ: cfg.Type, value: value}, nil
	case models.TriggerWatch:
		every, err := validateWatch(value, cfg.Every)
		if err != nil {
			return nil, err
		}
		return eventTrigger{typ: cfg.Type, value: value, every: every}, nil
	default:
		return nil, fmt.Errorf("unknown trigger type: %q", cfg.Type)
	}
}

// ParseAfter splits an "after" value, "<automation>" or "<automation>:<completed|failed|any>", into the automation's name and the outcome waited for
// (completed when none is named). A colon that does not start a known outcome belongs to the name.
func ParseAfter(value string) (name, outcome string, err error) {
	name, outcome = strings.TrimSpace(value), afterCompleted
	if i := strings.LastIndex(name, ":"); i >= 0 {
		switch tail := strings.TrimSpace(name[i+1:]); tail {
		case afterCompleted, afterFailed, afterAny:
			name, outcome = strings.TrimSpace(name[:i]), tail
		}
	}
	if name == "" {
		return "", "", ErrAfterNeedsName
	}
	return name, outcome, nil
}

// validateFileGlob accepts a path pattern inside the workspace: relative, no '..' step, and a pattern filepath.Match understands. The same check runs
// again on every file the watcher meets, so a symlink cannot widen it.
func validateFileGlob(glob string) error {
	if glob == "" || path.IsAbs(glob) || filepath.IsAbs(glob) || strings.Contains(glob, "\x00") {
		return ErrFileGlobUnsafe
	}
	for _, part := range strings.Split(filepath.ToSlash(glob), "/") {
		if part == ".." {
			return ErrFileGlobUnsafe
		}
	}
	if _, err := filepath.Match(glob, "probe"); err != nil {
		return ErrFileGlobBad
	}
	return nil
}

func validateWatch(address, every string) (time.Duration, error) {
	if !strings.HasPrefix(strings.ToLower(address), "https://") || len(address) <= len("https://") {
		return 0, ErrWatchNeedsHTTPS
	}
	d, err := time.ParseDuration(strings.TrimSpace(every))
	if err != nil {
		return 0, fmt.Errorf("a 'watch' trigger needs 'every', like 30m: %w", err)
	}
	if d < minWatchEvery {
		return 0, ErrWatchEveryTooLow
	}
	return d, nil
}
