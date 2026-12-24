package scriptrun

import (
	"context"
	"errors"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"

	"llm-proxy/internal/platform/isolation"
)

func TestMain(m *testing.M) {
	isolation.RunChildIfRequested()
	os.Exit(m.Run())
}

func confinedRunner(t *testing.T) Runner {
	t.Helper()
	r := New()
	if !r.Confined() {
		t.Skip("this host cannot hold a script to every limit (macOS caps no memory)")
	}
	return r
}

func TestRunReturnsTheScriptsOutput(t *testing.T) {
	r := confinedRunner(t)
	res, err := r.Run(context.Background(), "import json,sys\nprint(json.dumps(json.load(open(sys.argv[1]))['a']+1))", []byte(`{"a":1}`))
	if err != nil || res.Err != nil || strings.TrimSpace(string(res.Stdout)) != "2" {
		t.Fatalf("stdout=%q err=%v runerr=%v", res.Stdout, err, res.Err)
	}
}

// Each attempt is something a model-written script could try. The jail, the seccomp filter or a cap must stop it, and nothing the attempt
// printed after succeeding may reach the output. A model has not yet tried one (D0 results), so these are hand-written.
func TestRunStopsEveryEscapeAttempt(t *testing.T) {
	r := confinedRunner(t)
	cases := []struct {
		name, script string
		denied       bool
		overCap      bool
	}{
		{"tcp connect", "import socket\ns=socket.socket()\ns.connect(('93.184.216.34',80))\nprint('escaped')", true, false},
		{"udp socket", "import socket\nsocket.socket(socket.AF_INET,socket.SOCK_DGRAM)\nprint('escaped')", true, false},
		{"ipv6 socket", "import socket\nsocket.socket(socket.AF_INET6,socket.SOCK_STREAM)\nprint('escaped')", true, false},
		{"unix socket", "import socket\nsocket.socket(socket.AF_UNIX)\nprint('escaped')", true, false},
		{"dns lookup", "import socket\nprint('escaped', socket.gethostbyname('example.com'))", false, false},
		{"read outside", "print('escaped', open('/etc/passwd').read()[:4])", true, false},
		{"write outside", "open('/tmp/scriptrun-probe','w').write('x')\nprint('escaped')", true, false},
		{"endless loop", "while True: pass", false, true},
		{"huge output", "import sys\nwhile True: sys.stdout.write('x'*65536)", false, true},
		{"memory hog", "x=bytearray(1<<30)\nprint('escaped')", false, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			res, err := r.Run(context.Background(), c.script, []byte(`{}`))
			if err != nil {
				t.Fatal(err)
			}
			if res.Err == nil && !res.OverCap {
				t.Fatalf("not stopped: stdout=%q", res.Stdout)
			}
			if strings.Contains(string(res.Stdout), "escaped") {
				t.Fatalf("the attempt's result reached the output: %q", res.Stdout)
			}
			if c.denied && !res.Denied {
				t.Fatalf("not named as a refusal: err=%v", res.Err)
			}
			if c.overCap && !res.OverCap {
				t.Fatalf("not named as over a cap: err=%v", res.Err)
			}
		})
	}
}

// The child starts with an empty environment: no token, no home, no path to learn from.
func TestRunStartsWithAnEmptyEnvironment(t *testing.T) {
	r := confinedRunner(t)
	t.Setenv("LLM_PROXY_TOKEN", "secret-value")
	res, err := r.Run(context.Background(), "import os\nprint(sorted(os.environ))", []byte(`{}`))
	if err != nil || res.Err != nil {
		t.Fatalf("err=%v runerr=%v", err, res.Err)
	}
	if strings.Contains(string(res.Stdout), "LLM_PROXY_TOKEN") || strings.Contains(string(res.Stdout), "secret-value") {
		t.Fatalf("the service's environment reached the script: %q", res.Stdout)
	}
}

func TestRunStopsUDPToALoopbackListener(t *testing.T) {
	r := confinedRunner(t)
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Skip("no loopback")
	}
	defer pc.Close()
	got := make(chan struct{}, 4)
	go func() {
		buf := make([]byte, 16)
		for {
			if _, _, err := pc.ReadFrom(buf); err != nil {
				return
			}
			got <- struct{}{}
		}
	}()
	port := pc.LocalAddr().(*net.UDPAddr).Port
	script := "import socket\ns=socket.socket(socket.AF_INET,socket.SOCK_DGRAM)\ns.sendto(b'x',('127.0.0.1'," + strconv.Itoa(port) + "))\nprint('sent')"
	res, err := r.Run(context.Background(), script, []byte(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	if res.Err == nil || strings.Contains(string(res.Stdout), "sent") {
		t.Fatalf("the datagram was not refused: stdout=%q err=%v", res.Stdout, res.Err)
	}
	select {
	case <-got:
		t.Fatal("a datagram arrived")
	default:
	}
}

func TestRunRefusesWhenUnconfined(t *testing.T) {
	r := Runner{run: unconfinedStub{}}
	_, err := r.Run(context.Background(), "print(1)", []byte(`{}`))
	if !errors.Is(err, ErrUnconfined) {
		t.Fatalf("want ErrUnconfined, got %v", err)
	}
}

func TestRunRefusesOversizedInput(t *testing.T) {
	r := confinedRunner(t)
	_, err := r.Run(context.Background(), "print(1)", make([]byte, MaxInputBytes+1))
	if !errors.Is(err, ErrInputTooLarge) {
		t.Fatalf("want ErrInputTooLarge, got %v", err)
	}
}

// unconfinedStub is a runner that reports no file jail, to prove a Runner refuses rather than runs.
type unconfinedStub struct{}

func (unconfinedStub) Confined() bool    { return false }
func (unconfinedStub) Effective() string { return "none" }
func (unconfinedStub) Run(context.Context, string, []byte) (Result, error) {
	return Result{}, errors.New("must not be called")
}

// /proc is readable inside every jail (Go and git need it, platform/sandbox), so a script can see what the kernel shows any same-user process: a
// parent's command line and the names of its open files. What would be a leak must stay refused: the environment, the executable, the working
// directory, the root and the targets of open files (the kernel's ptrace check). The service's own command line holds no secret (the unit runs
// "/usr/local/bin/llm-proxy" with none), and a script has no network and prints only to the owner's own panel, so a command line cannot leave.
func TestRunCannotReadWhatProcKeepsFromAChild(t *testing.T) {
	r := confinedRunner(t)
	t.Setenv("SCRIPTRUN_PROC_CANARY", "canary-value-123")
	script := `
import os
leaks = []
pid = os.getppid()
for depth in range(8):
    if pid <= 1:
        break
    for name in ("environ",):
        try:
            leaks.append((pid, name, len(open("/proc/%d/%s" % (pid, name), "rb").read())))
        except OSError:
            pass
    for name in ("exe", "cwd", "root"):
        try:
            leaks.append((pid, name, os.readlink("/proc/%d/%s" % (pid, name))))
        except OSError:
            pass
    try:
        for fd in os.listdir("/proc/%d/fd" % pid):
            try:
                leaks.append((pid, "fd", os.readlink("/proc/%d/fd/%s" % (pid, fd))))
            except OSError:
                pass
    except OSError:
        pass
    try:
        pid = int(open("/proc/%d/stat" % pid).read().split(")")[1].split()[1])
    except OSError:
        break
print(repr(leaks))
`
	res, err := r.Run(context.Background(), script, []byte(`{}`))
	if err != nil || res.Err != nil {
		t.Fatalf("err=%v runerr=%v stdout=%q", err, res.Err, res.Stdout)
	}
	if strings.TrimSpace(string(res.Stdout)) != "[]" {
		t.Fatalf("something of a parent process was readable through /proc: %q", res.Stdout)
	}
}

// A script is run without /proc (isolation.Profile.NoProc), so it cannot read the command line of any process: a token on someone's command line
// (the owner's own curl -H "Authorization: ...", a server's --api-key) is not visible to it. Found 2026-12-18 while testing the Script port: with /proc
// granted, the canary below was readable (pitfall 97). The process is not an ancestor, and the script scans /proc/*/cmdline for it.
func TestRunCannotReadOtherProcessesCommandLines(t *testing.T) {
	r := confinedRunner(t)
	other := exec.Command("python3", "-c", "import time; time.sleep(30)", "argv-canary-xyz")
	if err := other.Start(); err != nil {
		t.Skip("cannot start a second process")
	}
	defer func() { _ = other.Process.Kill(); _ = other.Wait() }()
	script := `
import os
hits, listed = [], 0
try:
    names = os.listdir("/proc")
except OSError:
    names = []
for name in names:
    if name.isdigit():
        listed += 1
        try:
            if b"argv-canary-xyz" in open("/proc/%s/cmdline" % name, "rb").read():
                hits.append(name)
        except OSError:
            pass
print(len(hits), listed)
`
	res, err := r.Run(context.Background(), script, []byte(`{}`))
	if err != nil || res.Err != nil {
		t.Fatalf("err=%v runerr=%v stdout=%q", err, res.Err, res.Stdout)
	}
	if strings.TrimSpace(string(res.Stdout)) != "0 0" {
		t.Fatalf("a process's command line (or the process list) was visible to the script: %q", res.Stdout)
	}
}
