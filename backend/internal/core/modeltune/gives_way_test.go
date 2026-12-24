package modeltune

import (
	"context"
	"errors"
	"net"
	"net/http"
	"os"
	"os/exec"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"llm-proxy/internal/core/llm"
	"llm-proxy/internal/core/runlane"
	"llm-proxy/internal/testing/utils"
	"llm-proxy/models"
)

// TestHelperLlamaServer is not a test: it is the llama-server the runtime starts in the test below.
func TestHelperLlamaServer(t *testing.T) {
	args := os.Args
	at := slices.Index(args, "--port")
	if os.Getenv("TUNE_TEST_SERVER") != "1" || at < 0 {
		t.Skip("only as a server")
	}
	_ = http.ListenAndServe("127.0.0.1:"+args[at+1], &fakeLlama{slow: 60 * time.Millisecond}) //nolint:gosec // killed by the runtime
}

// The acceptance of the quick tune, with the real lane and the real runtime: a chat sent during a tune gets the model
// without anything being pressed, the tune goes on afterwards, and it measures nothing twice.
func TestAChatDuringATuneGetsTheModel(t *testing.T) {
	var launches atomic.Int32
	t.Cleanup(utils.SetExecCommandContext(func(ctx context.Context, _ string, args ...string) *exec.Cmd {
		launches.Add(1)
		cmd := exec.CommandContext(ctx, os.Args[0], append([]string{"-test.run=TestHelperLlamaServer", "--"}, args...)...)
		cmd.Env = append(os.Environ(), "TUNE_TEST_SERVER=1")
		return cmd
	}))
	port := freePort(t)
	runtime := llm.New([]models.ModelConfig{{
		Name: "qwen", Provider: models.ProviderLocal, Path: utils.WriteGGUF(t, 32768), Port: port, Args: []string{"-c", "16384"},
	}}, "127.0.0.1", time.Minute)
	t.Cleanup(runtime.Shutdown)
	lane := runlane.New(runlane.Limits{Local: 1, Cloud: 1}, false)
	lane.Start(t.Context())

	b := newBench()
	s := b.service()
	s.cfg.Free = func(ctx context.Context, since time.Time) error { return refused(runtime.FreeForTrial(ctx, since)) }
	s.cfg.Start = func(ctx context.Context, name string, args []string, since time.Time) (Server, error) {
		trial, err := runtime.StartTrial(ctx, name, args, since)
		if err != nil {
			return nil, refused(err)
		}
		return trial, nil
	}
	s.cfg.Take = func(bool) (*Hold, string) {
		since := time.Now()
		ctx, release, ok := lane.ClaimIdle()
		if !ok {
			return nil, "in use"
		}
		return &Hold{Ctx: ctx, Since: since, Release: release}, ""
	}
	attach(t, s)
	quick(t, s)
	until(t, s, func(models.ModelTune) bool { _, m := s.Of("qwen"); return len(m) == 1 })

	// A chat: a place in the lane, then the model, as every run asks for it.
	_, chatDone, err := lane.ClaimInteractive(t.Context(), runlane.LaneLocal, "ws", "qwen")
	if err != nil {
		t.Fatal(err)
	}
	var got llm.ModelInstance
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		if got, err = runtime.GetInstance(t.Context(), "qwen"); err == nil {
			break
		}
		if !errors.Is(err, models.ErrModelStarting) || time.Now().After(deadline) {
			t.Fatalf("the chat did not get the model: %v", err)
		}
	}
	active := runtime.ActiveInfo()
	if got.ModelID == "" && active == nil || active.Port != port {
		t.Fatalf("the chat got %+v, running %+v", got, active)
	}
	if tune := until(t, s, func(t models.ModelTune) bool { return t.State == models.ModelTuneWaiting }); tune.Preset != nil {
		t.Errorf("a tune that waits suggests %+v", tune.Preset)
	}
	_, before := s.Of("qwen")
	time.Sleep(50 * time.Millisecond)
	if _, during := s.Of("qwen"); len(during) != len(before) || runtime.ActiveInfo() == nil {
		t.Fatal("the tune measured beside the chat")
	}
	chatDone()

	if tune := until(t, s, ended); tune.State != models.ModelTuneDone {
		t.Fatalf("after the chat the tune ended as %+v", tune)
	}
	// The baseline twice, a larger and a smaller batch; the chat's own start, and at most the one load it cut off.
	if _, measured := s.Of("qwen"); len(measured) != 4 || launches.Load() > 6 {
		t.Errorf("%d measurements, %d starts", len(measured), launches.Load())
	}
}

func refused(err error) error {
	if errors.Is(err, llm.ErrTrialRefused) {
		return ErrGaveWay
	}
	return err
}

func freePort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}
