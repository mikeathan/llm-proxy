package automation

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"llm-proxy/internal/platform/persistence"
	"llm-proxy/models"
)

func TestSplitFileGlob(t *testing.T) {
	cases := []struct {
		in, dir, pattern string
		ok               bool
	}{
		{"inbox/*.pdf", "inbox", "*.pdf", true},
		{"*.csv", ".", "*.csv", true},
		{"drop/in/*", "drop/in", "*", true},
		{"in*/x.pdf", "in*", "x.pdf", false}, // wildcards belong to the last step only
	}
	for _, c := range cases {
		dir, pattern, ok := splitFileGlob(c.in)
		if dir != c.dir || pattern != c.pattern || ok != c.ok {
			t.Errorf("%q = (%q, %q, %v), want (%q, %q, %v)", c.in, dir, pattern, ok, c.dir, c.pattern, c.ok)
		}
	}
}

func registerFileAutomation(t *testing.T, d *Dispatcher, glob string) *AutomationEntry {
	t.Helper()
	if err := d.Register("ws", &models.Automation{Name: "intake", TaskFile: "task.md", Trigger: models.TriggerConfig{Type: models.TriggerFile, Value: glob}}); err != nil {
		t.Fatal(err)
	}
	if err := d.persistence.WriteTaskFile("ws", "task.md", "file the invoices"); err != nil {
		t.Fatal(err)
	}
	entry, _ := d.registry.Get("ws", "intake")
	return entry
}

func dropFile(t *testing.T, d *Dispatcher, rel, body string) {
	t.Helper()
	if err := d.persistence.WriteTaskFile("ws", rel, body); err != nil {
		t.Fatal(err)
	}
}

func inboxHas(t *testing.T, d *Dispatcher, rel string) bool {
	t.Helper()
	dir, _ := d.persistence.ListInbox("ws", filepath.Dir(rel), filepath.Base(rel))
	return len(dir) == 1
}

func TestFileTrigger_ARunFilesAwayWhatItClaimed(t *testing.T) {
	exec := newRecordingExecutor("done", nil)
	d := newLaneDispatcher(t, exec)
	d.filePoll = 10 * time.Millisecond
	registerFileAutomation(t, d, "inbox/*.pdf")
	dropFile(t, d, "inbox/a.pdf", "a")
	dropFile(t, d, "inbox/notes.txt", "not matched")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	d.setEventContext(ctx)

	waitFor(t, "the run", func() bool { return exec.count() == 1 })
	waitFor(t, "a.pdf filed under done", func() bool { return inboxHas(t, d, "inbox/done/a.pdf") })
	if inboxHas(t, d, "inbox/a.pdf") || !inboxHas(t, d, "inbox/notes.txt") {
		t.Error("only the matching, claimed file moves")
	}

	exec.mu.Lock()
	req := exec.requests[0]
	exec.mu.Unlock()
	if req.Reason == nil || req.Reason.Kind != models.RunReasonFile {
		t.Errorf("reason = %+v", req.Reason)
	}
	if !strings.Contains(req.TaskContent, "inbox/") || !strings.Contains(req.TaskContent, "file the invoices") {
		t.Errorf("the task names the folder and keeps the owner's words: %q", req.TaskContent)
	}
	time.Sleep(60 * time.Millisecond)
	if exec.count() != 1 {
		t.Errorf("a filed-away file must not start another run, runs = %d", exec.count())
	}
}

func TestFileTrigger_AFailedRunFilesThemUnderFailed(t *testing.T) {
	exec := newRecordingExecutor("", errors.New("model down"))
	d := newLaneDispatcher(t, exec)
	d.filePoll = 10 * time.Millisecond
	registerFileAutomation(t, d, "inbox/*")
	dropFile(t, d, "inbox/bad.csv", "x")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	d.setEventContext(ctx)
	waitFor(t, "bad.csv under failed", func() bool { return inboxHas(t, d, "inbox/failed/bad.csv") })
}

func TestFileTrigger_AFileStillBeingWrittenIsLeftAloneUntilItSettlesAndOneSetAsksForOneRun(t *testing.T) {
	exec := newRecordingExecutor("done", nil)
	d := newLaneDispatcher(t, exec)
	entry := registerFileAutomation(t, d, "inbox/*.pdf")
	src, ok := newFileSource(d, entry)
	if !ok {
		t.Fatal("source")
	}
	dropFile(t, d, "inbox/a.pdf", "x")
	src.look() // the first look has nothing to compare with
	if exec.count() != 0 {
		t.Fatal("a file seen once is not yet complete")
	}
	dropFile(t, d, "inbox/a.pdf", "xxxxxxxx") // still growing
	src.look()
	if exec.count() != 0 {
		t.Fatal("a file that changed between looks is not complete")
	}
	src.look()
	src.look() // the same set again must not ask again
	waitFor(t, "one run", func() bool { return exec.count() == 1 })
	time.Sleep(60 * time.Millisecond)
	if exec.count() != 1 {
		t.Errorf("one set asks for one run, runs = %d", exec.count())
	}
}

func TestFileTrigger_AFileIsAskedForOnce(t *testing.T) {
	setup := func(t *testing.T) (*Dispatcher, *fileSource, *recordingExecutor) {
		exec := newRecordingExecutor("done", nil)
		d := newLaneDispatcher(t, exec)
		src, ok := newFileSource(d, registerFileAutomation(t, d, "inbox/*.pdf"))
		if !ok {
			t.Fatal("source")
		}
		dropFile(t, d, "inbox/a.pdf", "a")
		src.look()
		src.look()
		waitFor(t, "the run for a.pdf", func() bool { return exec.count() == 1 })
		src.claim()
		return d, src, exec
	}

	t.Run("a look while the run's files are being filed away", func(t *testing.T) {
		d, src, exec := setup(t)
		looked := make(chan struct{})
		d.now = func() time.Time { // finish reads the clock just before it moves the files
			go func() { defer close(looked); src.look() }()
			time.Sleep(30 * time.Millisecond)
			return time.Now()
		}
		src.finish(persistence.InboxDone)
		<-looked
		time.Sleep(30 * time.Millisecond)
		if exec.count() != 1 {
			t.Errorf("runs = %d, want 1", exec.count())
		}
	})

	t.Run("a file that lands during a run", func(t *testing.T) {
		d, src, exec := setup(t)
		dropFile(t, d, "inbox/b.pdf", "b")
		src.look()
		src.look()
		waitFor(t, "the run for b.pdf", func() bool { return exec.count() == 2 })
		src.finish(persistence.InboxDone) // of the first run
		src.claim()
		src.look() // while the second run is busy with b.pdf
		time.Sleep(30 * time.Millisecond)
		if exec.count() != 2 {
			t.Errorf("runs = %d, want 2", exec.count())
		}
		src.finish(persistence.InboxDone)
		if !inboxHas(t, d, "inbox/done/a.pdf") || !inboxHas(t, d, "inbox/done/b.pdf") {
			t.Error("each run files its own file away")
		}
		dropFile(t, d, "inbox/a.pdf", "a new one of the same name")
		src.look()
		src.look()
		waitFor(t, "the run for the new a.pdf", func() bool { return exec.count() == 3 })
	})
}

func TestFileTrigger_AStoppedRunLeavesTheFilesWhereTheyAre(t *testing.T) {
	d := newLaneDispatcher(t, newRecordingExecutor("done", nil))
	entry := registerFileAutomation(t, d, "inbox/*.pdf")
	src, _ := newFileSource(d, entry)
	dropFile(t, d, "inbox/a.pdf", "x")
	src.look()
	src.look()
	src.claim()
	src.finish(inboxSub(nil, context.Canceled))
	if !inboxHas(t, d, "inbox/a.pdf") {
		t.Error("a run that was stopped must not file anything away")
	}
	if _, err := os.Stat(filepath.Join(d.persistence.GetRelativeWorkspacePath())); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
}
