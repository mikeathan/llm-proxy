package llm_test

import (
	"context"
	"errors"
	"net"
	"os"
	"os/exec"
	"slices"
	"sync"
	"syscall"
	"testing"
	"time"

	"llm-proxy/internal/core/llm"
	"llm-proxy/internal/testing/utils"
	"llm-proxy/models"
)

// launchLog keeps what each server was started with and starts a helper that takes a moment to exit, like a real one.
type launchLog struct {
	mu   sync.Mutex
	args [][]string
	cmds []*exec.Cmd
	// overlap is set when a server starts while an earlier one is alive.
	overlap bool
}

func (l *launchLog) start(_ context.Context, _ string, args ...string) *exec.Cmd {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, c := range l.cmds {
		if c.Process != nil && syscall.Kill(c.Process.Pid, 0) == nil {
			l.overlap = true
		}
	}
	cmd := exec.Command(os.Args[0], "-test.run=TestHelperSlowExitProcess")
	cmd.Env = []string{"GO_WANT_HELPER_PROCESS=1"}
	l.args = append(l.args, args)
	l.cmds = append(l.cmds, cmd)
	return cmd
}

func (l *launchLog) all() ([][]string, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Clone(l.args), l.overlap
}

func trialManager(t *testing.T) (*llm.LLMRuntimeManager, *launchLog) {
	t.Helper()
	log := &launchLog{}
	t.Cleanup(utils.SetExecCommandContext(log.start))
	t.Cleanup(utils.SetPortReady(func(int) bool { return false }))
	setupModelFile(t, "/tmp/model-trial.gguf")
	m := llm.New([]models.ModelConfig{
		{Name: "own", Provider: "local", Path: "/tmp/model-trial.gguf", Port: 9301, Args: []string{"--ctx-size", "4096"}},
		{Name: "other", Provider: "local", Path: "/tmp/model-trial.gguf", Port: 9302},
		{Name: "cloud", Provider: "openai"},
	}, "127.0.0.1", time.Minute)
	t.Cleanup(m.Shutdown)
	return m, log
}

func exited(trial *llm.Trial) bool {
	select {
	case <-trial.Done():
		return true
	case <-time.After(5 * time.Second):
		return false
	}
}

func TestTrial(t *testing.T) {
	t.Run("runs with its own arguments on a free loopback port and is not the active model", func(t *testing.T) {
		m, log := trialManager(t)
		trial, err := m.StartTrial(context.Background(), "own", []string{"--ubatch-size", "1024"}, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		args, _ := log.all()
		at := slices.Index(args[0], "--port")
		if !slices.Contains(args[0], "1024") || slices.Contains(args[0], "4096") || at < 0 || args[0][at+1] == "9301" {
			t.Fatalf("launched with %q", args[0])
		}
		if host, port, err := net.SplitHostPort(trial.Address()); err != nil || host != "127.0.0.1" || port != args[0][at+1] {
			t.Fatalf("address %q, launched on %s", trial.Address(), args[0][at+1])
		}
		if m.ActiveInfo() != nil {
			t.Fatal("a trial is shown as the running model")
		}
		trial.Stop()
		if !exited(trial) || trial.Superseded() {
			t.Fatalf("after Stop: superseded %v", trial.Superseded())
		}
	})
	t.Run("a request for the model stops the trial and starts the saved arguments after it is gone", func(t *testing.T) {
		m, log := trialManager(t)
		trial, err := m.StartTrial(context.Background(), "own", []string{"--ubatch-size", "1024"}, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		if _, err := m.GetInstance(context.Background(), "own"); !errors.Is(err, models.ErrModelStarting) {
			t.Fatalf("GetInstance = %v, want it starting", err)
		}
		if !exited(trial) || !trial.Superseded() {
			t.Fatal("the trial goes on, or does not say it gave way")
		}
		args, overlap := log.all()
		if overlap || len(args) != 2 || !slices.Contains(args[1], "4096") || slices.Contains(args[1], "1024") {
			t.Fatalf("overlap %v, launches %q", overlap, args)
		}
		if _, err := m.StartTrial(context.Background(), "own", nil, time.Now().Add(-time.Hour)); !errors.Is(err, llm.ErrTrialRefused) {
			t.Fatalf("a trial over a model asked for since = %v, want it refused", err)
		}
	})
	t.Run("an idle model is unloaded for it, one after the other", func(t *testing.T) {
		m, log := trialManager(t)
		if _, err := m.GetInstance(context.Background(), "other"); !errors.Is(err, models.ErrModelStarting) {
			t.Fatal(err)
		}
		trial, err := m.StartTrial(context.Background(), "own", nil, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		defer trial.Stop()
		if _, overlap := log.all(); overlap {
			t.Fatal("two servers were loaded at once")
		}
	})
	t.Run("only a local model, one at a time, and none after the end", func(t *testing.T) {
		m, _ := trialManager(t)
		if _, err := m.StartTrial(context.Background(), "cloud", nil, time.Now()); !errors.Is(err, llm.ErrUnknownModel) {
			t.Fatalf("cloud = %v", err)
		}
		trial, err := m.StartTrial(context.Background(), "own", nil, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		if _, err := m.StartTrial(context.Background(), "own", nil, time.Now()); !errors.Is(err, llm.ErrTrialRefused) {
			t.Fatalf("a second trial = %v", err)
		}
		trial.Stop()
	})
}

func TestShutdownStopsATrial(t *testing.T) {
	log := &launchLog{}
	defer utils.SetExecCommandContext(log.start)()
	setupModelFile(t, "/tmp/model-trial.gguf")
	m := llm.New([]models.ModelConfig{{Name: "own", Path: "/tmp/model-trial.gguf", Port: 9301}}, "127.0.0.1", time.Minute)
	trial, err := m.StartTrial(context.Background(), "own", nil, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	m.Shutdown()
	select {
	case <-trial.Done():
	default:
		t.Fatal("Shutdown returned while the trial's server runs")
	}
	if _, err := m.StartTrial(context.Background(), "own", nil, time.Now()); !errors.Is(err, llm.ErrTrialRefused) {
		t.Fatalf("a trial after Shutdown = %v", err)
	}
}
