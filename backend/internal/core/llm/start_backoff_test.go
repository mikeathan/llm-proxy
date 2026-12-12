package llm_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"llm-proxy/internal/core/llm"
	"llm-proxy/internal/testing/utils"
	"llm-proxy/models"
)

// TestHelperCrashWithReason is the process a launch becomes in these tests: it says why it dies, the way llama-server
// does for an argument it does not know, and exits at once.
func TestHelperCrashWithReason(t *testing.T) {
	if os.Getenv("GO_WANT_HELPER_PROCESS") != "1" {
		return
	}
	fmt.Fprintln(os.Stderr, "error: invalid argument: --mlock")
	os.Exit(1)
}

// countingCrash launches the crashing helper and counts the launches.
func countingCrash(launches *atomic.Int32) func(ctx context.Context, name string, arg ...string) *exec.Cmd {
	return func(ctx context.Context, name string, arg ...string) *exec.Cmd {
		launches.Add(1)
		cmd := exec.Command(os.Args[0], "-test.run=TestHelperCrashWithReason")
		cmd.Env = []string{"GO_WANT_HELPER_PROCESS=1"}
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		return cmd
	}
}

func waitForExit(t *testing.T, m *llm.LLMRuntimeManager) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if am := m.ActiveModel(); am != nil && am.Exited() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("the launched process never exited")
}

// crashOnce asks for the model, lets the launch die, and asks again so the manager notices.
func crashOnce(t *testing.T, ctx context.Context, m *llm.LLMRuntimeManager) error {
	t.Helper()
	if _, err := m.EnsureModel(ctx, "test"); !errors.Is(err, models.ErrModelStarting) {
		t.Fatalf("expected the launch to be accepted (ErrModelStarting), got %v", err)
	}
	waitForExit(t, m)
	_, err := m.EnsureModel(ctx, "test")
	return err
}

func newCrashingManager(t *testing.T, launches *atomic.Int32, args ...string) *llm.LLMRuntimeManager {
	t.Helper()
	restoreExec := utils.SetExecCommandContext(countingCrash(launches))
	t.Cleanup(restoreExec)
	restorePort := utils.SetPortReady(func(int) bool { return false })
	t.Cleanup(restorePort)
	setupModelFile(t, "crash.gguf")
	m := llm.New([]models.ModelConfig{{Name: "test", Path: "crash.gguf", Port: 5555, Args: args}}, "127.0.0.1", time.Minute)
	t.Cleanup(m.Shutdown)
	return m
}

// A local model that dies the moment it starts (a flag the build does not know) was started again at every request: on
// vertex 133 launches of one model in about twelve hours on 2026-12-05, three seconds apart, each failing with
// "exit status 1" and the reason only in raw journal lines. The first retry is immediate (a port still held is
// transient); after two failures starts are spaced, and the reason is part of the answer.
func TestRuntimeManager_ACrashLoop_IsSpacedAndSaysWhy(t *testing.T) {
	restore := llm.SetStartBackoffForTest([]time.Duration{300 * time.Millisecond, 2 * time.Second})
	defer restore()
	var launches atomic.Int32
	m := newCrashingManager(t, &launches)
	ctx := context.Background()

	for i := 1; i <= 2; i++ {
		err := crashOnce(t, ctx, m)
		if err == nil || !strings.Contains(err.Error(), "failed to start") {
			t.Fatalf("failure %d: expected a start failure, got %v", i, err)
		}
		if !strings.Contains(err.Error(), "invalid argument: --mlock") {
			t.Errorf("failure %d: the answer must carry the reason the server gave, got %v", i, err)
		}
	}
	if got := launches.Load(); got != 2 {
		t.Fatalf("expected 2 launches so far, got %d", got)
	}

	// The third request inside the spacing launches nothing and names the reason and the wait.
	_, err := m.EnsureModel(ctx, "test")
	if !errors.Is(err, models.ErrModelFailing) {
		t.Fatalf("expected ErrModelFailing while spaced, got %v", err)
	}
	if !strings.Contains(err.Error(), "invalid argument: --mlock") || !strings.Contains(err.Error(), "2 times") {
		t.Errorf("the refusal must say why and how often, got %v", err)
	}
	if !strings.Contains(m.LastModelError(), "invalid argument: --mlock") {
		t.Errorf("the status line must carry the reason, got %q", m.LastModelError())
	}
	if got := launches.Load(); got != 2 {
		t.Errorf("a spaced request launched the model: %d launches", got)
	}

	// Once the spacing has passed the model is tried again.
	time.Sleep(350 * time.Millisecond)
	if _, err := m.EnsureModel(ctx, "test"); !errors.Is(err, models.ErrModelStarting) {
		t.Fatalf("after the spacing a launch is accepted again, got %v", err)
	}
	if got := launches.Load(); got != 3 {
		t.Errorf("expected the third launch after the wait, got %d", got)
	}
	if got := m.LastModelError(); got != "" {
		t.Errorf("a launch under way must not show the failure of the one before, got %q", got)
	}
}

// The owner's own Start (the Models page) and a change to the launch arguments both end the spacing: the first is a person
// asking, the second may be the fix.
func TestRuntimeManager_ACrashLoop_EndsWhenTheOwnerStartsOrTheArgumentsChange(t *testing.T) {
	restore := llm.SetStartBackoffForTest([]time.Duration{time.Hour})
	defer restore()
	var launches atomic.Int32
	m := newCrashingManager(t, &launches, "--mlock")
	ctx := context.Background()
	crashOnce(t, ctx, m)
	crashOnce(t, ctx, m)
	if _, err := m.EnsureModel(ctx, "test"); !errors.Is(err, models.ErrModelFailing) {
		t.Fatalf("expected ErrModelFailing, got %v", err)
	}

	if _, err := m.EnsureModel(llm.WithExplicitStart(ctx), "test"); !errors.Is(err, models.ErrModelStarting) {
		t.Fatalf("the owner's own start must launch, got %v", err)
	}
	waitForExit(t, m)
	m.EnsureModel(ctx, "test") // notice the crash

	if err := m.UpdateModel(models.ModelConfig{Name: "test", Path: "crash.gguf", Port: 5555, Args: []string{"--no-mlock"}}); err != nil {
		t.Fatalf("UpdateModel: %v", err)
	}
	before := launches.Load()
	if _, err := m.EnsureModel(ctx, "test"); !errors.Is(err, models.ErrModelStarting) {
		t.Fatalf("changed arguments must end the spacing, got %v", err)
	}
	if launches.Load() != before+1 {
		t.Errorf("expected one more launch after the arguments changed")
	}
}
