package automation

import (
	"context"
	"errors"
	"sync"
	"time"

	"llm-proxy/internal/platform/safe"
	"llm-proxy/models"
)

// eventSources runs one background source (a folder look, an address look) per event-triggered automation, tied to the dispatcher's lifetime: Start gives it
// the application's context, and a source ends when its automation is replaced, unregistered or deleted with its workspace, or when that context ends.
type eventSources struct {
	mu      sync.Mutex
	ctx     context.Context // nil until Start: nothing runs before the application has a lifetime
	cancels map[string]context.CancelFunc
	files   map[string]*fileSource
	watches map[string]*watchSource
}

// setEventContext gives the sources the lifetime they run under and starts those of the automations already registered.
func (d *Dispatcher) setEventContext(ctx context.Context) {
	d.sources.mu.Lock()
	d.sources.ctx = ctx
	d.sources.mu.Unlock()
	for _, e := range d.registry.ListAll() {
		d.startEventSource(e)
	}
}

// startEventSource (re)starts the source an automation's trigger needs; an automation with none just stops the old one.
func (d *Dispatcher) startEventSource(entry *AutomationEntry) {
	d.stopEventSource(entry.ID)
	if !IsEventTrigger(entry.Trigger.Type()) || entry.Trigger.Type() == models.TriggerAfter {
		return
	}
	d.sources.mu.Lock()
	defer d.sources.mu.Unlock()
	if d.sources.ctx == nil {
		return
	}
	ctx, cancel := context.WithCancel(d.sources.ctx)
	var run func(context.Context)
	switch entry.Trigger.Type() {
	case models.TriggerFile:
		src, ok := newFileSource(d, entry)
		if !ok {
			cancel()
			return
		}
		if d.sources.files == nil {
			d.sources.files = map[string]*fileSource{}
		}
		d.sources.files[entry.ID] = src
		run = src.run
	case models.TriggerWatch:
		src, ok := newWatchSource(d, entry)
		if !ok {
			cancel()
			return
		}
		if d.sources.watches == nil {
			d.sources.watches = map[string]*watchSource{}
		}
		d.sources.watches[entry.ID] = src
		run = src.run
	}
	if d.sources.cancels == nil {
		d.sources.cancels = map[string]context.CancelFunc{}
	}
	d.sources.cancels[entry.ID] = cancel
	safe.Go("event source "+entry.ID, func() { run(ctx) })
}

// stopEventSource ends the source of one automation, if it has one.
func (d *Dispatcher) stopEventSource(id string) {
	d.sources.mu.Lock()
	defer d.sources.mu.Unlock()
	if cancel, ok := d.sources.cancels[id]; ok {
		cancel()
		delete(d.sources.cancels, id)
	}
	delete(d.sources.files, id)
	delete(d.sources.watches, id)
}

// stopEventSourcesOf ends every source of a workspace (its deletion).
func (d *Dispatcher) stopEventSourcesOf(workspaceID string) {
	for _, e := range d.registry.List(workspaceID) {
		d.stopEventSource(e.ID)
	}
}

func (d *Dispatcher) fileSourceOf(id string) *fileSource {
	d.sources.mu.Lock()
	defer d.sources.mu.Unlock()
	return d.sources.files[id]
}

// filePollEvery is how often a file trigger looks at its folder.
func (d *Dispatcher) filePollEvery() time.Duration {
	if d.filePoll > 0 {
		return d.filePoll
	}
	return defaultFilePoll
}

func isCancelled(err error) bool { return errors.Is(err, context.Canceled) }

// The run hooks of the event sources: before a run, a file trigger claims the files that are there; after it, they are filed away, and the automations that
// wait for this one are started.
func (d *Dispatcher) beforeRun(entry *AutomationEntry) {
	if src := d.fileSourceOf(entry.ID); src != nil {
		src.claim()
	}
}

func (d *Dispatcher) afterRun(entry *AutomationEntry, resp *ExecuteResponse, runErr error) {
	if src := d.fileSourceOf(entry.ID); src != nil {
		src.finish(inboxSub(resp, runErr))
	}
	d.fireAfterRun(entry, resp, runErr)
}
