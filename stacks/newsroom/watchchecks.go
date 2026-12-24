package newsroom

import (
	"context"
	"maps"
	"net/http"
	"strconv"
	"time"

	"llm-proxy-stacks/newsroom/brief"
	"llm-proxy-stacks/newsroom/watches"
	"llm-proxy-stacks/sdk"
)

// checkKeep is how long a finished check by hand is still shown, so a page that polls sees how it ended.
const checkKeep = 10 * time.Minute

// check is a "Check now" the owner pressed, as the page reads it on its watch: running, or how it ended.
type check struct {
	Running bool           `json:"running"`
	Status  watches.Status `json:"status,omitempty"`
	Detail  string         `json:"detail,omitempty"`
	New     int            `json:"new"`
	EndedAt time.Time      `json:"ended_at,omitzero"`
}

// startCheck begins checking a watch by hand in its own goroutine and answers at once: reading the sources and asking the model can take minutes, longer
// than a request should wait. The page follows it on the watch itself (watchView.Check). Pressing it again while it runs changes nothing.
func (s *Stack) startCheck(t watches.Watch) (stacksdk.Response, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancel == nil {
		return stacksdk.Response{}, stacksdk.Errorf(stacksdk.CodeUnavailable, "the newsroom stack is not running")
	}
	if s.checks == nil {
		s.checks = map[int64]check{}
	}
	if !s.checks[t.ID].Running {
		s.checks[t.ID] = check{Running: true}
		run, runner := s.run, s.runner
		s.bg.Go(func() {
			o := runner.Run(withOwnerWaiting(run), t)
			s.logCheck(o)
			s.mu.Lock()
			defer s.mu.Unlock()
			if s.checks == nil {
				return // the stack stopped while it ran
			}
			s.checks[t.ID] = check{Status: o.Status, Detail: o.Detail, New: o.New, EndedAt: time.Now().UTC()}
		})
	}
	return jsonResponse(http.StatusAccepted, view(t, s.checksLocked(time.Now())))
}

// checksLocked forgets the checks that ended a while ago and returns a copy of the others.
func (s *Stack) checksLocked(now time.Time) map[int64]check {
	maps.DeleteFunc(s.checks, func(_ int64, c check) bool { return !c.Running && now.Sub(c.EndedAt) > checkKeep })
	return maps.Clone(s.checks)
}

func (s *Stack) checksNow() map[int64]check {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.checksLocked(time.Now())
}

// logCheck notes what one check did: numbers and fixed words, never a title.
func (s *Stack) logCheck(o watches.Outcome) {
	fields := []string{"watch", strconv.FormatInt(o.WatchID, 10), "status", string(o.Status), "new", strconv.Itoa(o.New)}
	if o.Cause != "" {
		s.logLine(stacksdk.LevelWarn, "watch read", append(fields, "cause", o.Cause)...)
		return
	}
	s.logLine(stacksdk.LevelInfo, "watch read", fields...)
}

// refreshBefore is the publisher's hook that reads the topics of an edition again when their headlines are not fresh. What fails is on the topics' record; an
// edition written from an older pool is better than none, so a failure is only logged.
func (s *Stack) refreshBefore(c *brief.Collector) func(context.Context, int64) {
	return func(ctx context.Context, id int64) {
		if _, err := c.CollectStale(ctx, id, nil); err != nil && ctx.Err() == nil {
			s.logLine(stacksdk.LevelWarn, "brief collection failed", "edition", strconv.FormatInt(id, 10), "error", err.Error())
		}
	}
}
