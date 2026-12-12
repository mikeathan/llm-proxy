package automation

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"llm-proxy/models"
)

type fakePage struct {
	mu   sync.Mutex
	text string
	err  error
}

func (p *fakePage) set(text string, err error) { p.mu.Lock(); p.text, p.err = text, err; p.mu.Unlock() }
func (p *fakePage) fetch(context.Context, string) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.text, p.err
}

func watchDispatcher(t *testing.T, exec TaskExecutor, page *fakePage) (*Dispatcher, *watchSource) {
	t.Helper()
	d := newLaneDispatcher(t, exec)
	d.watchFetch = page.fetch
	if err := d.Register("ws", &models.Automation{Name: "changes", TaskFile: "task.md", Trigger: models.TriggerConfig{Type: models.TriggerWatch, Value: "https://example.com/log", Every: "10m"}}); err != nil {
		t.Fatal(err)
	}
	if err := d.persistence.WriteTaskFile("ws", "task.md", "read the page and report what changed"); err != nil {
		t.Fatal(err)
	}
	entry, _ := d.registry.Get("ws", "changes")
	src, ok := newWatchSource(d, entry)
	if !ok {
		t.Fatal("watch source")
	}
	return d, src
}

func TestWatchTrigger_FiresOnlyWhenThePageChanges(t *testing.T) {
	exec := newRecordingExecutor("done", nil)
	page := &fakePage{text: "v1"}
	d, src := watchDispatcher(t, exec, page)
	ctx := context.Background()

	src.look(ctx) // baseline
	src.look(ctx) // unchanged
	time.Sleep(40 * time.Millisecond)
	if exec.count() != 0 {
		t.Fatalf("a first look and an unchanged page start nothing, runs = %d", exec.count())
	}
	page.set("v2", nil)
	src.look(ctx)
	waitFor(t, "a run for the change", func() bool { return exec.count() == 1 })
	src.look(ctx) // the new page is the baseline now
	time.Sleep(40 * time.Millisecond)
	if exec.count() != 1 {
		t.Errorf("one change, one run; runs = %d", exec.count())
	}
	exec.mu.Lock()
	r := exec.requests[0].Reason
	exec.mu.Unlock()
	if r == nil || r.Kind != models.RunReasonWatch {
		t.Errorf("reason = %+v", r)
	}
	if h, _ := d.persistence.ReadWatchHash("ws", "changes"); h == "" {
		t.Error("the baseline is stored, so a restart does not fire")
	}
}

func TestWatchTrigger_AFailedLookNeverFiresAndKeepsTheBaseline(t *testing.T) {
	exec := newRecordingExecutor("done", nil)
	page := &fakePage{text: "v1"}
	d, src := watchDispatcher(t, exec, page)
	ctx := context.Background()
	src.look(ctx)
	before, _ := d.persistence.ReadWatchHash("ws", "changes")
	page.set("", errors.New("blocked by guardrails"))
	src.look(ctx)
	src.look(ctx)
	time.Sleep(40 * time.Millisecond)
	if exec.count() != 0 {
		t.Errorf("an unreadable page is not a change, runs = %d", exec.count())
	}
	if after, _ := d.persistence.ReadWatchHash("ws", "changes"); after != before {
		t.Error("a failed look must not touch the baseline")
	}
}

func TestWatchTrigger_NeedsAGuardedFetcher(t *testing.T) {
	d := newLaneDispatcher(t, newRecordingExecutor("done", nil))
	if err := d.Register("ws", &models.Automation{Name: "w", TaskFile: "t.md", Trigger: models.TriggerConfig{Type: models.TriggerWatch, Value: "https://example.com", Every: "10m"}}); err != nil {
		t.Fatal(err)
	}
	entry, _ := d.registry.Get("ws", "w")
	if _, ok := newWatchSource(d, entry); ok {
		t.Error("without a guarded fetcher nothing is fetched")
	}
}
