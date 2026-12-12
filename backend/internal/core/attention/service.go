package attention

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// Bounds on what the policy keeps: the held messages are few and short by design (a digest is read by a person).
const (
	MaxHeld        = 200
	heldRetention  = 7 * 24 * time.Hour
	digestBodyRune = 300
	digestChunk    = 3500
	digestSendTime = 30 * time.Second
	retryAfter     = 5 * time.Minute
	maxIdleWait    = time.Hour
)

// Notice is one proactive message and who sent it.
type Notice struct {
	// Source says where it came from ("agent", "automation:<ws>/<name>"), shown in the digest.
	Source  string
	Urgency Urgency
	// Topic merges messages that are one subject while they are held ("" never merges).
	Topic string
	Body  string
	// Connector is the connector type the sender named; "" means every enabled one.
	Connector string
	// Plain asks for the text to arrive as typed, with no markup read.
	Plain bool
	// ByName says Connector is a connector's configured name rather than its type (an automation names the one it reports to).
	ByName bool
}

// Delivery is what a Sender is asked to send.
type Delivery struct {
	Body      string
	Connector string
	Plain     bool
	ByName    bool
	// Digest marks the held-messages digest, which keeps its own target: presence routing never moves it.
	Digest bool
}

// Outcome is what became of a submitted notice.
type Outcome string

const (
	Delivered Outcome = "delivered"
	Held      Outcome = "held"
)

// Sender delivers one message to the owner's connectors; its error is the caller's error.
type Sender func(ctx context.Context, d Delivery) error

// HeldNotice is a message waiting for the digest.
type HeldNotice struct {
	Source    string    `json:"source"`
	Topic     string    `json:"topic,omitempty"`
	Body      string    `json:"body"`
	Connector string    `json:"connector,omitempty"`
	Plain     bool      `json:"plain,omitempty"`
	ByName    bool      `json:"by_name,omitempty"`
	Reason    string    `json:"reason"`
	At        time.Time `json:"at"`
	Count     int       `json:"count"`
}

// State is everything the policy remembers, kept in one small file.
type State struct {
	Day           string `json:"day"`
	Delivered     int    `json:"delivered"`
	Night         string `json:"night"`
	UrgentNight   int    `json:"urgent_night"`
	LastDigestDay string `json:"last_digest_day,omitempty"`
	// MutedUntil is when the owner's /mute ends; zero (or a past time) means not muted.
	MutedUntil time.Time    `json:"muted_until,omitempty"`
	Held       []HeldNotice `json:"held,omitempty"`
}

// Store keeps the State between runs.
type Store interface {
	Load() (State, error)
	Save(State) error
}

// Deps are what the service is built from.
type Deps struct {
	// Config is read on every call, so a settings change applies at once.
	Config func() Config
	Send   Sender
	Store  Store
	Now    func() time.Time
}

// Service is the one gate proactive messages pass. It is safe for concurrent use.
type Service struct {
	deps Deps
	mu   sync.Mutex
	st   State
	// inflight is the batch a digest is sending right now, outside the lock. It is saved with the held messages, so a crash mid-send loses nothing.
	inflight []HeldNotice
	// gen counts resets, so a digest that was sending when one happened does not bring forgotten messages back.
	gen  int
	wake chan struct{}
}

// New loads the saved state. A state that cannot be read is an error, so a damaged file is never silently replaced.
func New(d Deps) (*Service, error) {
	if d.Config == nil || d.Send == nil || d.Store == nil {
		return nil, errors.New("attention: config, sender and store are required")
	}
	if d.Now == nil {
		d.Now = time.Now
	}
	st, err := d.Store.Load()
	if err != nil {
		return nil, fmt.Errorf("attention: read saved state: %w", err)
	}
	return &Service{deps: d, st: st, wake: make(chan struct{}, 1)}, nil
}

// Status is what the policy shows the owner: whether it is on, when the digest goes out, and the messages waiting for it.
type Status struct {
	Enabled bool
	// DigestAt is "HH:MM" on the owner's clock.
	DigestAt string
	// Held is a copy, oldest first; never nil.
	Held []HeldNotice
	// MutedUntil is when a /mute ends; zero when none is running.
	MutedUntil time.Time
	// QuietUntil is when the quiet hours the clock is inside end; zero outside them or while the policy is off.
	QuietUntil time.Time
}

// Status reads the policy for display. It copies under the lock and does no I/O.
func (s *Service) Status() Status {
	cfg := s.deps.Config()
	s.mu.Lock()
	held := append([]HeldNotice{}, s.st.Held...)
	muted := s.st.MutedUntil
	s.mu.Unlock()
	if !muted.After(s.deps.Now()) {
		muted = time.Time{}
	}
	st := Status{Enabled: cfg.Enabled, DigestAt: cfg.Effective().DigestAt, Held: held, MutedUntil: muted}
	if cfg.Enabled {
		st.QuietUntil, _ = QuietEnds(cfg, s.deps.Now())
	}
	return st
}

// MaxMute is the longest a /mute may run: a day, so a forgotten mute cannot hide the owner's messages for long.
const MaxMute = 24 * time.Hour

// ErrPolicyOff is why /mute is refused while the policy is off: every message is delivered at once then, so there is nothing to hold.
var ErrPolicyOff = errors.New("the attention policy is off (Settings -> Attention), so there is nothing to mute")

// CanMute is nil while a mute would be accepted, and ErrPolicyOff while the policy is off. It changes nothing.
func (s *Service) CanMute() error {
	if !s.deps.Config().Enabled {
		return ErrPolicyOff
	}
	return nil
}

// Mute holds normal and low messages for the digest until d has passed; urgent ones still arrive. It returns when the mute ends.
func (s *Service) Mute(d time.Duration) (time.Time, error) {
	if d <= 0 || d > MaxMute {
		return time.Time{}, fmt.Errorf("a mute lasts up to %d hours", int(MaxMute/time.Hour))
	}
	if err := s.CanMute(); err != nil {
		return time.Time{}, err
	}
	until := s.deps.Now().Add(d)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.st.MutedUntil = until
	s.Wake()
	return until, s.saveLocked()
}

// Unmute ends a mute at once and says how many messages are still held for the next digest. With no mute running it changes nothing.
func (s *Service) Unmute() (held int, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	held = len(s.st.Held)
	if s.st.MutedUntil.IsZero() {
		return held, nil
	}
	s.st.MutedUntil = time.Time{}
	s.Wake()
	return held, s.saveLocked()
}

// Reset forgets every held message and counter (a factory reset).
func (s *Service) Reset() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.st, s.inflight = State{}, nil
	s.gen++
	return s.saveLocked()
}

// Wake makes the digest loop look again now (a settings change).
func (s *Service) Wake() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// Submit delivers the notice now or holds it for the digest. With the policy off it is exactly the sender's call: same text, same connector,
// same error, and nothing is stored. A delivery that fails is returned to the caller and is never held, because the caller reports it.
func (s *Service) Submit(ctx context.Context, n Notice) (Outcome, error) {
	cfg := s.deps.Config()
	if !cfg.Enabled {
		return Delivered, s.deps.Send(ctx, Delivery{Body: n.Body, Connector: n.Connector, Plain: n.Plain, ByName: n.ByName})
	}
	cfg = cfg.Effective()
	now := s.deps.Now()

	s.mu.Lock()
	s.rollLocked(cfg, now)
	d := Decide(cfg, Counters{Delivered: s.st.Delivered, UrgentNight: s.st.UrgentNight, Muted: s.st.MutedUntil.After(now)}, n.Urgency, now)
	if d.Verdict == Hold {
		s.holdLocked(n, d.Reason, now)
		err := s.saveLocked()
		s.mu.Unlock()
		return Held, err
	}
	// Reserve the slot before sending, so two messages sent at once cannot both take the last one.
	quietUrgent := n.Urgency == UrgencyUrgent && InQuiet(cfg, now)
	s.st.Delivered++
	if quietUrgent {
		s.st.UrgentNight++
	}
	_ = s.saveLocked()
	s.mu.Unlock()

	if err := s.deps.Send(ctx, Delivery{Body: n.Body, Connector: n.Connector, Plain: n.Plain, ByName: n.ByName}); err != nil {
		s.mu.Lock()
		s.st.Delivered = max(s.st.Delivered-1, 0)
		if quietUrgent {
			s.st.UrgentNight = max(s.st.UrgentNight-1, 0)
		}
		_ = s.saveLocked()
		s.mu.Unlock()
		return Delivered, err
	}
	return Delivered, nil
}

// rollLocked starts a new day or night's counters when the clock has moved on, and drops held messages older than the retention.
func (s *Service) rollLocked(cfg Config, now time.Time) {
	if day := DayKey(cfg, now); s.st.Day != day {
		s.st.Day, s.st.Delivered = day, 0
	}
	if night := NightKey(cfg, now); s.st.Night != night {
		s.st.Night, s.st.UrgentNight = night, 0
	}
	kept := s.st.Held[:0]
	for _, h := range s.st.Held {
		if now.Sub(h.At) < heldRetention {
			kept = append(kept, h)
		}
	}
	s.st.Held = kept
}

func (s *Service) holdLocked(n Notice, reason string, now time.Time) {
	if n.Topic != "" {
		for i := range s.st.Held {
			h := &s.st.Held[i]
			if h.Source == n.Source && h.Topic == n.Topic && h.Connector == n.Connector && h.Plain == n.Plain && h.ByName == n.ByName {
				h.Body, h.At, h.Reason = n.Body, now, reason
				h.Count++
				return
			}
		}
	}
	s.st.Held = append(s.st.Held, HeldNotice{Source: n.Source, Topic: n.Topic, Body: n.Body, Connector: n.Connector, Plain: n.Plain, ByName: n.ByName, Reason: reason, At: now, Count: 1})
	if over := len(s.st.Held) - MaxHeld; over > 0 {
		s.st.Held = append([]HeldNotice(nil), s.st.Held[over:]...)
	}
}

func (s *Service) saveLocked() error {
	st := s.st
	if len(s.inflight) > 0 {
		st.Held = append(append([]HeldNotice(nil), s.inflight...), s.st.Held...)
	}
	return s.deps.Store.Save(st)
}

// DigestIfDue sends the held messages when the digest time has come (or at once when the policy was switched off, so nothing is stranded). It sends one
// message per connector choice and keeps what it could not send for the next try. The sends happen outside the lock: a slow connector must not hold
// up a message sent meanwhile, and whatever is held meanwhile stays behind the batch being sent.
func (s *Service) DigestIfDue(ctx context.Context) error {
	cfg := s.deps.Config()
	now := s.deps.Now()
	eff := cfg.Effective()

	s.mu.Lock()
	s.rollLocked(eff, now)
	if s.inflight != nil || len(s.st.Held) == 0 || (cfg.Enabled && !s.digestDueLocked(eff, now)) {
		s.mu.Unlock()
		return nil
	}
	batch, gen := s.st.Held, s.gen
	s.inflight, s.st.Held = batch, nil
	s.mu.Unlock()

	left, err := sendDigest(ctx, s.deps.Send, batch)

	s.mu.Lock()
	defer s.mu.Unlock()
	if gen != s.gen {
		return err // a factory reset happened while sending: nothing is kept
	}
	s.inflight = nil
	if len(left) > 0 {
		s.st.Held = append(left, s.st.Held...)
		if over := len(s.st.Held) - MaxHeld; over > 0 {
			s.st.Held = append([]HeldNotice(nil), s.st.Held[over:]...)
		}
	}
	if err == nil && cfg.Enabled {
		s.st.LastDigestDay = DayKey(eff, now)
	}
	if serr := s.saveLocked(); serr != nil && err == nil {
		err = serr
	}
	return err
}

func (s *Service) digestDueLocked(cfg Config, now time.Time) bool {
	if s.st.LastDigestDay == DayKey(cfg, now) || s.st.MutedUntil.After(now) {
		return false // sent today already, or muted: the digest waits for the mute to end
	}
	return minuteOfDay(now.In(cfg.Location())) >= clockOr(cfg.DigestAt, defaultDigestAt)
}

// sendDigest sends the messages grouped by the connector each named; it returns those it could not send.
func sendDigest(ctx context.Context, send Sender, held []HeldNotice) ([]HeldNotice, error) {
	type route struct {
		connector string
		byName    bool
	}
	groups := map[route][]HeldNotice{}
	var order []route
	for _, h := range held {
		key := route{h.Connector, h.ByName}
		if _, ok := groups[key]; !ok {
			order = append(order, key)
		}
		groups[key] = append(groups[key], h)
	}
	var left []HeldNotice
	var firstErr error
	for _, key := range order {
		for _, text := range digestMessages(groups[key]) {
			sctx, cancel := context.WithTimeout(ctx, digestSendTime)
			err := send(sctx, Delivery{Body: text, Connector: key.connector, Plain: true, ByName: key.byName, Digest: true})
			cancel()
			if err != nil {
				left = append(left, groups[key]...)
				if firstErr == nil {
					firstErr = err
				}
				break
			}
		}
	}
	return left, firstErr
}

// digestMessages writes the held messages as plain text in fixed words, split so each message stays small.
func digestMessages(items []HeldNotice) []string {
	var out []string
	var b strings.Builder
	head := fmt.Sprintf("Held while you were away (%d):\n", len(items))
	b.WriteString(head)
	for _, h := range items {
		source := h.Source
		if h.Reason == ReasonNightCap {
			source += " (urgent, held overnight)" // the ones worth triaging first; other reasons are the owner's own rules
		}
		line := "\n• " + source + ": " + oneLine(h.Body, digestBodyRune)
		if h.Count > 1 {
			line += fmt.Sprintf(" (%d times, latest shown)", h.Count)
		}
		if b.Len()+len(line) > digestChunk && b.Len() > len(head) {
			out = append(out, b.String())
			b.Reset()
			b.WriteString("Held while you were away (continued):\n")
		}
		b.WriteString(line)
	}
	return append(out, b.String())
}

func oneLine(s string, limit int) string {
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) <= limit {
		return s
	}
	r := []rune(s)
	return string(r[:limit]) + "…"
}

// Run is the digest loop: it checks at each digest time (and when woken) until ctx ends. Start it once, from the app's lifecycle.
func (s *Service) Run(ctx context.Context) {
	for {
		wait := s.nextWait()
		if err := s.DigestIfDue(ctx); err != nil {
			wait = retryAfter
		}
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-s.wake:
			timer.Stop()
		case <-timer.C:
		}
	}
}

// nextWait is how long to sleep: until the next digest time, but never longer than an hour, so a changed setting is noticed.
func (s *Service) nextWait() time.Duration {
	cfg := s.deps.Config().Effective()
	now := s.deps.Now()
	local := now.In(cfg.Location())
	at := clockOr(cfg.DigestAt, defaultDigestAt)
	next := time.Date(local.Year(), local.Month(), local.Day(), at/60, at%60, 0, 0, cfg.Location())
	if !next.After(now) {
		next = next.AddDate(0, 0, 1)
	}
	wait := next.Sub(now)
	s.mu.Lock()
	muted := s.st.MutedUntil
	s.mu.Unlock()
	if muted.After(now) {
		// No digest before the mute ends, and one is due as soon as it has: sleep until then (an hour at most, like any wait).
		if end := muted.Sub(now); end < maxIdleWait {
			return end + time.Second
		}
		return maxIdleWait
	}
	if wait < maxIdleWait {
		return wait + time.Second
	}
	return maxIdleWait
}
