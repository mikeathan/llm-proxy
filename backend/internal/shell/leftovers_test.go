package shell

import (
	"context"
	"io"
	"os"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"llm-proxy/internal/platform/isolation"
)

// TestMain lets the test binary be the sandbox runner of a jailed shell, as the service's own binary is.
func TestMain(m *testing.M) {
	isolation.RunChildIfRequested()
	os.Exit(m.Run())
}

// jailed is the policy of an agent's shell on this computer: the file jail on, as it is by default.
func jailed() WorkspacePolicy {
	return WorkspacePolicy{Sandbox: isolation.New(isolation.Config{Filesystem: true, MaxStorageGB: 1})}
}

// startLeftover runs script in the workspace's shell, which must print the pid of a program it left in the background.
func startLeftover(t *testing.T, hm *HostShellManager, dir, script string) int {
	t.Helper()
	ts, err := hm.GetOrCreate(context.Background(), "ws", dir, jailed())
	if err != nil {
		t.Fatal(err)
	}
	out, _, err := ts.Execute(context.Background(), []string{"bash", "-c", script})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(out)
	pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil {
		t.Fatalf("no pid in %q", b)
	}
	t.Cleanup(func() {
		if running(pid) {
			_ = syscall.Kill(pid, syscall.SIGKILL)
		}
	})
	return pid
}

// running reports whether pid is a live process; one that has ended and waits to be collected is not.
func running(pid int) bool {
	if syscall.Kill(pid, 0) != nil {
		return false
	}
	stat, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return !os.IsNotExist(err) || !dirExists("/proc/self")
	}
	_, rest, _ := strings.Cut(string(stat), ") ")
	return !strings.HasPrefix(rest, "Z")
}

func dirExists(p string) bool { _, err := os.Stat(p); return err == nil }

func waitStopped(pid int, within time.Duration) bool {
	for end := time.Now().Add(within); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if !running(pid) {
			return true
		}
	}
	return false
}

// A program an agent left in the background must not outlive its shell: on a kernel with the signal scope no later shell can stop it
// (SPEC-006 1.16), so closing the shell is the last chance.
func TestClosingAShell_StopsWhatItLeftRunning(t *testing.T) {
	for name, closeShell := range map[string]func(*HostShellManager){
		"recycled":  func(hm *HostShellManager) { hm.Recycle(context.Background(), "ws") },
		"shut down": func(hm *HostShellManager) { hm.Shutdown(context.Background()) },
		"idle": func(hm *HostShellManager) {
			hm.mu.Lock()
			for _, s := range hm.sessions {
				s.idleTimeout, s.lastUsed = time.Second, time.Now().Add(-time.Minute)
			}
			hm.mu.Unlock()
			hm.reap()
		},
	} {
		t.Run(name, func(t *testing.T) {
			hm, err := NewHostShellManager()
			if err != nil {
				t.Fatal(err)
			}
			defer hm.Shutdown(context.Background())
			pid := startLeftover(t, hm, t.TempDir(), "sleep 60 >/dev/null 2>&1 & echo $!")
			if !running(pid) {
				t.Fatal("control: the program is not running while its shell is open")
			}
			closeShell(hm)
			if !waitStopped(pid, time.Second) {
				t.Error("the program is still running after its shell closed")
			}
		})
	}
}

// A program that ignores the polite signal is stopped too, once the grace has passed.
func TestClosingAShell_StopsAProgramThatIgnoresTheFirstSignal(t *testing.T) {
	hm, err := NewHostShellManager()
	if err != nil {
		t.Fatal(err)
	}
	defer hm.Shutdown(context.Background())
	dir := t.TempDir()
	pid := startLeftover(t, hm, dir, `bash -c 'trap "" TERM; touch ready; while :; do sleep 0.1; done' >/dev/null 2>&1 & echo $!`)
	for i := 0; i < 100 && !dirExists(dir+"/ready"); i++ {
		time.Sleep(20 * time.Millisecond)
	}
	hm.Recycle(context.Background(), "ws")
	if !waitStopped(pid, time.Second) {
		t.Error("a program that ignores SIGTERM is still running after its shell closed")
	}
}

// On a computer that refuses signals between jails, one workspace's shell cannot stop what another one started; its own shell can.
func TestAShellCannotStopAnotherShellsProgram(t *testing.T) {
	policy := jailed()
	if state := policy.Sandbox.Effective().Signals; state.Mechanism == isolation.EnforcementNone {
		t.Skipf("signals are not refused on this computer: %s", state.Reason)
	}
	hm, err := NewHostShellManager()
	if err != nil {
		t.Fatal(err)
	}
	defer hm.Shutdown(context.Background())
	pid := startLeftover(t, hm, t.TempDir(), "sleep 60 >/dev/null 2>&1 & echo $!")
	kill := []string{"bash", "-c", "kill " + strconv.Itoa(pid)}
	other, err := hm.GetOrCreate(context.Background(), "other", t.TempDir(), policy)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := other.Execute(context.Background(), kill); err == nil || !running(pid) {
		t.Errorf("another workspace's shell stopped the program (%v)", err)
	}
	own, err := hm.GetOrCreate(context.Background(), "ws", t.TempDir(), policy)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := own.Execute(context.Background(), kill); err != nil || !waitStopped(pid, time.Second) {
		t.Errorf("the shell that started the program could not stop it (%v)", err)
	}
}
