// Package eventbus provides the per-workspace, per-channel event fan-out used
// by both assistant chat runs and automation runs. It is infrastructure: it
// routes and buffers assistant.AgentEvent values without knowing anything about
// the automation domain.
package eventbus

import (
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"llm-proxy/internal/core/assistant"
	"llm-proxy/internal/core/proxy"
	"llm-proxy/internal/platform/logging"
)

// Bus handles per-workspace, per-channel event broadcasting. Events are
// partitioned by (workspaceID, channel) so assistant chat and automation runs
// never share a subscriber set — an automation's final report cannot leak into
// the assistant SSE stream. Channel is derived from AgentEvent.Channel.
type Bus struct {
	mu          sync.RWMutex
	subscribers map[string]map[assistant.EventChannel][]chan assistant.AgentEvent // ws -> channel -> channels
	recent      map[string]map[assistant.EventChannel][]assistant.AgentEvent      // ws -> channel -> recent
	// recentBytes mirrors recent with an approximate byte total per
	// workspace/channel so the replay buffer is bounded by memory as well as
	// event count (full-snapshot payloads dominate; see recentMaxBytesPerChannel).
	recentBytes map[string]map[assistant.EventChannel]int64

	// fullSince tracks when a subscriber channel first became full (buffer at
	// capacity, i.e. its reader stopped draining it) so the reaper can drop the
	// reference after reaperMaxFull. The reaper only reclaims channels that
	// fill up; orphaned-but-empty channels (reader gone, no traffic) are
	// reclaimed by Unsubscribe when the owner exits. The reaper never closes a
	// channel — Unsubscribe closes it, or the owner exits on ctx.Done().
	fullSince      map[chan assistant.AgentEvent]time.Time
	stop           chan struct{}
	stopOnce       sync.Once
	reaperInterval time.Duration
	reaperMaxFull  time.Duration

	// warnMu + lastDropWarn rate-limit slow-subscriber warnings to one per
	// dropWarnInterval per workspace/channel, so a stalled subscriber cannot
	// spam the log with a line per dropped event.
	warnMu           sync.Mutex
	lastDropWarn     map[string]time.Time
	dropWarnInterval time.Duration

	// tap, when set, sees every published event after the subscribers (the agent security record). It must not block.
	tap atomic.Pointer[func(workspaceID string, event assistant.AgentEvent)]
	// taps are further observers added with AddTap, called after tap in the order they were added. The slice is replaced
	// on each add and never edited, so Publish reads it without a lock.
	taps atomic.Pointer[[]func(workspaceID string, event assistant.AgentEvent)]
}

// SetTap gives one observer every published event, after the subscribers. tap must return at once (hand the event to its own
// queue): it runs on the publishing goroutine, which is often the agent loop.
func (b *Bus) SetTap(tap func(workspaceID string, event assistant.AgentEvent)) {
	b.tap.Store(&tap)
}

// AddTap adds an observer beside the one SetTap holds (the agent security record): it sees every event published from now
// on, after the subscribers and the SetTap observer. Like it, tap must return at once. A tap only sees live events, never
// the replay buffer a new subscriber is given.
func (b *Bus) AddTap(tap func(workspaceID string, event assistant.AgentEvent)) {
	for {
		old := b.taps.Load()
		var next []func(string, assistant.AgentEvent)
		if old != nil {
			next = append(next, *old...)
		}
		next = append(next, tap)
		if b.taps.CompareAndSwap(old, &next) {
			return
		}
	}
}

// Buffer bounds for the per-workspace/channel recent replay buffer.
const (
	// recentMaxEventsPerChannel caps the buffer by event count.
	recentMaxEventsPerChannel = 1000
	// recentMaxBytesPerChannel caps the buffer by approximate payload bytes —
	// coalesced reasoning/content snapshots are 5–20KB each, so a pure count
	// cap can retain tens of MB per workspace after a heavy run.
	recentMaxBytesPerChannel = 4 << 20 // 4 MiB
	// dropWarnInterval is the minimum gap between slow-subscriber warnings.
	dropWarnInterval = 10 * time.Second
)

func NewBus() *Bus {
	return newBus(30*time.Second, 60*time.Second)
}

func newBus(reaperInterval, reaperMaxFull time.Duration) *Bus {
	b := &Bus{
		subscribers:      make(map[string]map[assistant.EventChannel][]chan assistant.AgentEvent),
		recent:           make(map[string]map[assistant.EventChannel][]assistant.AgentEvent),
		recentBytes:      make(map[string]map[assistant.EventChannel]int64),
		fullSince:        make(map[chan assistant.AgentEvent]time.Time),
		lastDropWarn:     make(map[string]time.Time),
		stop:             make(chan struct{}),
		reaperInterval:   reaperInterval,
		reaperMaxFull:    reaperMaxFull,
		dropWarnInterval: dropWarnInterval,
	}
	go b.reapLoop()
	return b
}

// Stop terminates the reaper goroutine. Safe to call multiple times and from
// multiple goroutines concurrently.
func (b *Bus) Stop() {
	b._stop()
}

func (b *Bus) _stop() {
	b.stopOnce.Do(func() {
		close(b.stop)
	})
}

func (b *Bus) reapLoop() {
	ticker := time.NewTicker(b.reaperInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			b.reap()
		case <-b.stop:
			return
		}
	}
}

// reap removes subscriber channels that have been full (no reader draining
// them) longer than reaperMaxFull. It never closes a channel.
func (b *Bus) reap() {
	b.mu.Lock()
	defer b.mu.Unlock()
	now := time.Now()
	for ws, chans := range b.subscribers {
		for chName, chs := range chans {
			kept := chs[:0]
			for _, ch := range chs {
				if cap(ch) > 0 && len(ch) == cap(ch) {
					since, ok := b.fullSince[ch]
					if !ok {
						b.fullSince[ch] = now
						kept = append(kept, ch)
						continue
					}
					if now.Sub(since) > b.reaperMaxFull {
						delete(b.fullSince, ch)
						// Intentionally NOT closed: owner exits on ctx.Done().
						continue
					}
					kept = append(kept, ch)
				} else {
					delete(b.fullSince, ch)
					kept = append(kept, ch)
				}
			}
			if len(kept) == 0 {
				delete(chans, chName)
			} else {
				chans[chName] = kept
			}
		}
		if len(chans) == 0 {
			delete(b.subscribers, ws)
			// Drop the replay buffer for a workspace with no live subscribers
			// only once it is truly empty, so reconnect replay still works.
			if b.recent[ws] != nil && len(b.recent[ws]) == 0 {
				delete(b.recent, ws)
				delete(b.recentBytes, ws)
			}
		}
	}
}

// channelOf resolves the stream an event is routed to. An automation event goes
// to its own automation's stream, so one automation's subscribers (and its replay
// buffer) never see another's run. Unknown channels default to the bare automation
// channel, as for events constructed outside the agent's notify path.
func channelOf(event assistant.AgentEvent) assistant.EventChannel {
	switch {
	case event.Channel == assistant.ChannelAssistant:
		return event.Channel
	case event.Automation != "":
		return assistant.AutomationStream(event.Automation)
	}
	return assistant.ChannelAutomation
}

func (b *Bus) Subscribe(workspaceID string, channel assistant.EventChannel) (chan assistant.AgentEvent, []assistant.AgentEvent) {
	b.mu.Lock()
	defer b.mu.Unlock()

	if b.subscribers[workspaceID] == nil {
		b.subscribers[workspaceID] = make(map[assistant.EventChannel][]chan assistant.AgentEvent)
	}
	if b.recent[workspaceID] == nil {
		b.recent[workspaceID] = make(map[assistant.EventChannel][]assistant.AgentEvent)
	}
	if b.recentBytes[workspaceID] == nil {
		b.recentBytes[workspaceID] = make(map[assistant.EventChannel]int64)
	}

	ch := make(chan assistant.AgentEvent, 200)
	b.subscribers[workspaceID][channel] = append(b.subscribers[workspaceID][channel], ch)

	// Copy the recent events to avoid mutation issues
	recent := make([]assistant.AgentEvent, len(b.recent[workspaceID][channel]))
	copy(recent, b.recent[workspaceID][channel])

	return ch, recent
}

func (b *Bus) Unsubscribe(workspaceID string, channel assistant.EventChannel, ch chan assistant.AgentEvent) {
	b.mu.Lock()
	defer b.mu.Unlock()

	subs := b.subscribers[workspaceID][channel]
	for i, s := range subs {
		if s == ch {
			b.subscribers[workspaceID][channel] = append(subs[:i], subs[i+1:]...)
			delete(b.fullSince, ch)
			// Drop the warning throttle entry so a future re-subscribe of the
			// same workspace/channel starts with a clean slate.
			b.warnMu.Lock()
			delete(b.lastDropWarn, warnKey(workspaceID, channel))
			b.warnMu.Unlock()
			// Do NOT close(ch): Publish snapshots the subscriber set and sends
			// outside the lock, so a concurrent Publish can still be mid-send
			// when Unsubscribe runs — closing here would make that send panic
			// ("send on closed channel"). Readers exit on their own ctx.Done(),
			// never on channel close (see StreamWorkspaceEvents and
			// handleAutomation). The channel is simply abandoned and GC'd.
			break
		}
	}

	// Prune empty containers so the subscriber maps do not grow without bound
	// across many connect/disconnect cycles. The replay buffer (recent) is
	// deliberately retained for reconnect replay.
	if subs := b.subscribers[workspaceID][channel]; len(subs) == 0 {
		delete(b.subscribers[workspaceID], channel)
	}
	if wsSubs := b.subscribers[workspaceID]; len(wsSubs) == 0 {
		delete(b.subscribers, workspaceID)
	}
}

// criticalEvents are stateful events that must never be dropped when a
// subscriber's buffer is full. Dropping them breaks the run's state machine:
// guardrail_blocked leaves the agent waiting on an approval the UI never shows
// (recovered only by a manual re-subscribe replay), guardrail_invalidated
// leaves a stale approval banner, and error hides a terminal failure. They get
// a bounded blocking send instead of the drop path.
var criticalEvents = map[assistant.AgentEventType]bool{
	assistant.EventGuardrailBlocked:     true,
	assistant.EventGuardrailInvalidated: true,
	assistant.EventError:                true,
}

// criticalEventPublishTimeout bounds the blocking send for critical events so a
// stalled-but-alive subscriber cannot stall the publishing goroutine (the agent
// loop) indefinitely. On expiry the event is skipped; the recent replay buffer
// still carries it for the next re-subscribe.
var criticalEventPublishTimeout = 3 * time.Second

func (b *Bus) Publish(workspaceID string, event assistant.AgentEvent) {
	// Assign a stable ID if the source didn't provide one (e.g. guardrail events
	// constructed outside the agent's notify method, or lifecycle events from
	// the executor).  This ID survives SSE reconnection, allowing the frontend
	// to deduplicate replayed events.
	if event.ID == "" {
		event.ID = uuid.NewString()
	}

	channel := channelOf(event)

	b.mu.Lock()
	b.ensureWorkspaceLocked(workspaceID)
	if event.Type == assistant.EventGuardrailInvalidated {
		b.dropInvalidatedGuardrailLocked(workspaceID, channel, event)
	}
	b.dropSupersededSnapshot(workspaceID, channel, event)
	b.recent[workspaceID][channel] = append(b.recent[workspaceID][channel], event)
	b.recentBytes[workspaceID][channel] += approxEventSize(event)
	b.trimRecentLocked(workspaceID, channel)
	// Snapshot the subscriber set under the lock; sends happen outside it so a
	// blocking critical-event send can never stall Subscribe/Unsubscribe.
	subs := append([]chan assistant.AgentEvent(nil), b.subscribers[workspaceID][channel]...)
	b.mu.Unlock()

	for _, ch := range subs {
		if criticalEvents[event.Type] {
			// Critical events are stateful/blocking — never drop them. Wait
			// briefly for the subscriber to drain a slot; if it cannot, the
			// recent buffer still carries the event for replay on reconnect.
			// NewTimer (not time.After) so the timer is stopped immediately on
			// the success path instead of lingering in the runtime timer heap.
			timer := time.NewTimer(criticalEventPublishTimeout)
			select {
			case ch <- event:
				timer.Stop()
			case <-timer.C:
				b.warnSlowSubscriber(workspaceID, channel, "event bus subscriber too slow, giving up on critical event")
			}
			continue
		}
		select {
		case ch <- event:
		default:
			b.warnSlowSubscriber(workspaceID, channel, "event bus subscriber too slow, dropping event")
		}
	}
	if tap := b.tap.Load(); tap != nil {
		(*tap)(workspaceID, event)
	}
	if taps := b.taps.Load(); taps != nil {
		for _, tap := range *taps {
			tap(workspaceID, event)
		}
	}
}

// ensureWorkspaceLocked lazily initialises the per-channel maps so Publish works even when no subscriber has connected yet for this workspace. b.mu is held.
func (b *Bus) ensureWorkspaceLocked(workspaceID string) {
	if b.subscribers[workspaceID] == nil {
		b.subscribers[workspaceID] = make(map[assistant.EventChannel][]chan assistant.AgentEvent)
	}
	if b.recent[workspaceID] == nil {
		b.recent[workspaceID] = make(map[assistant.EventChannel][]assistant.AgentEvent)
	}
	if b.recentBytes[workspaceID] == nil {
		b.recentBytes[workspaceID] = make(map[assistant.EventChannel]int64)
	}
}

// dropInvalidatedGuardrailLocked removes the blocked event a resolved or cancelled guardrail decision belongs to from the recent buffer, so a
// reconnecting client does not see a stale approval prompt. b.mu is held.
func (b *Bus) dropInvalidatedGuardrailLocked(workspaceID string, channel assistant.EventChannel, event assistant.AgentEvent) {
	payload, ok := event.Payload.(assistant.GuardrailInvalidatedPayload)
	if !ok {
		return
	}
	recent := b.recent[workspaceID][channel]
	for i, ev := range recent {
		if ev.Type != assistant.EventGuardrailBlocked {
			continue
		}
		if bp, ok := ev.Payload.(assistant.GuardrailBlockedPayload); ok && bp.DecisionID == payload.DecisionID {
			b.recent[workspaceID][channel] = append(recent[:i], recent[i+1:]...)
			b.recentBytes[workspaceID][channel] -= approxEventSize(ev)
			return
		}
	}
}

// trimRecentLocked caps the buffer per workspace and channel by event count AND by approximate bytes: a count-only cap still retains tens of MB when
// events carry full text snapshots. b.mu is held.
func (b *Bus) trimRecentLocked(workspaceID string, channel assistant.EventChannel) {
	for len(b.recent[workspaceID][channel]) > recentMaxEventsPerChannel ||
		b.recentBytes[workspaceID][channel] > recentMaxBytesPerChannel {
		dropped := b.recent[workspaceID][channel][0]
		b.recent[workspaceID][channel] = b.recent[workspaceID][channel][1:]
		b.recentBytes[workspaceID][channel] -= approxEventSize(dropped)
	}
}

// dropSupersededSnapshot removes the newest buffered event when the incoming
// event supersedes it. A long run publishes thousands of snapshots; keeping
// them all filled the buffer in minutes and evicted session_started and the
// tool cycles, so a reopened chat could not rebuild the running turn. The
// caller holds b.mu.
func (b *Bus) dropSupersededSnapshot(workspaceID string, channel assistant.EventChannel, event assistant.AgentEvent) {
	recent := b.recent[workspaceID][channel]
	if len(recent) == 0 {
		return
	}
	last := recent[len(recent)-1]
	if !assistant.SupersedesSnapshot(last, event) {
		return
	}
	b.recent[workspaceID][channel] = recent[:len(recent)-1]
	b.recentBytes[workspaceID][channel] -= approxEventSize(last)
}

// approxEventSize estimates the memory an event occupies in the recent replay
// buffer, so the buffer can be capped by bytes as well as by count. String
// payloads (reasoning/tool_stream snapshots) and proxy.Message payloads
// dominate; structured payloads get a flat bounded estimate.
func approxEventSize(ev assistant.AgentEvent) int64 {
	n := int64(64 + len(ev.ID) + len(ev.Type) + len(ev.ConversationID))
	switch p := ev.Payload.(type) {
	case string:
		n += int64(len(p))
	case proxy.Message:
		n += int64(len(p.Content) + len(p.ReasoningContent))
	default:
		n += 256
	}
	return n
}

// warnKey identifies a (workspace, channel) pair for warning rate-limiting.
func warnKey(workspaceID string, channel assistant.EventChannel) string {
	return workspaceID + "\x00" + string(channel)
}

// warnSlowSubscriber logs a slow-subscriber warning at most once per
// dropWarnInterval per workspace/channel, so a stalled subscriber cannot spam
// the log with a line per dropped event.
func (b *Bus) warnSlowSubscriber(workspaceID string, channel assistant.EventChannel, msg string) {
	key := warnKey(workspaceID, channel)
	b.warnMu.Lock()
	defer b.warnMu.Unlock()
	now := time.Now()
	if last, ok := b.lastDropWarn[key]; ok && now.Sub(last) < b.dropWarnInterval {
		return
	}
	b.lastDropWarn[key] = now
	logging.Warn(msg, "workspace", workspaceID, "channel", channel)
}

func (b *Bus) Clear(workspaceID string, channel assistant.EventChannel) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.recent[workspaceID] != nil {
		delete(b.recent[workspaceID], channel)
		if b.recentBytes[workspaceID] != nil {
			delete(b.recentBytes[workspaceID], channel)
		}
		if len(b.recent[workspaceID]) == 0 {
			delete(b.recent, workspaceID)
			delete(b.recentBytes, workspaceID)
		}
	}
}

// SubscriberCount returns the number of live subscriber channels for a
// workspace/channel pair. Intended for diagnostics and tests.
func (b *Bus) SubscriberCount(workspaceID string, channel assistant.EventChannel) int {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return len(b.subscribers[workspaceID][channel])
}
