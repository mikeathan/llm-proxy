// Package isolationtest is the conformance suite for the isolation library. It runs one probe program inside the confinement for
// each guarantee and states, per guarantee, whether the host enforced it. A guarantee the host cannot enforce must say why through
// Effective (SPEC-006 II.7); the suite fails if it claims enforcement the probe defeats, or stays silent about a gap.
//
// The test binary that calls Run must start with:
//
//	isolation.RunChildIfRequested()
//	isolationtest.RunProbeIfRequested()
package isolationtest

import (
	"bytes"
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"llm-proxy/internal/platform/isolation"
)

// gib is the per-file size limit the suite asks for: one gibibyte (Config.MaxStorageGB = 1).
const gib = 1 << 30

// Run checks every guarantee against the host's real provider.
func Run(t *testing.T) {
	t.Helper()
	s := newSuite(t)
	for _, c := range []struct {
		name string
		run  func(*testing.T)
	}{
		{"filesystem jail", s.filesystem},
		{"tcp denial", s.tcp},
		{"udp denial", s.udp},
		{"unix socket denial", s.unixSockets},
		{"proc denial", s.procDenial},
		{"other programs' environments", s.environments},
		{"signal denial", s.signals},
		{"clean environment", s.environment},
		{"resource limit", s.resourceLimit},
		{"confinement is reported", s.reported},
	} {
		t.Run(c.name, func(t *testing.T) {
			s.t = t // helpers report against the subtest that is running; subtests are not parallel
			c.run(t)
		})
	}
}

type suite struct {
	t       *testing.T
	exe     string
	runner  isolation.Runner
	operUnx isolation.Runner // the operator's sandboxing.unix_sockets switch on
	state   isolation.EffectiveState
}

func newSuite(t *testing.T) *suite {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	allow := func() bool { return true } // so a host with no jail still runs the probe and the suite can read what it reports
	p := isolation.New(isolation.Config{Filesystem: true, MaxStorageGB: 1})
	return &suite{
		t: t, exe: exe, runner: isolation.NewRunner(p, allow), state: p.Effective(),
		operUnx: isolation.NewRunner(isolation.New(isolation.Config{Filesystem: true, AllowUnixSockets: true}), allow),
	}
}

// probe runs one probe action under profile and returns whether it was allowed and the detail it printed.
func (s *suite) probe(r isolation.Runner, p isolation.Profile, action, arg string) (allowed bool, detail string) {
	s.t.Helper()
	p.Env = append(append([]string{}, p.Env...), actionVar+"="+action, argVar+"="+arg)
	out, err := r.Run(context.Background(), isolation.Program{Name: "probe", Binary: s.exe}, p)
	if err != nil {
		s.t.Fatalf("probe %s: %v", action, err)
	}
	line := strings.TrimSpace(string(out.Stdout))
	if v, ok := strings.CutPrefix(line, "OK"); ok {
		return true, strings.TrimSpace(v)
	}
	if strings.HasPrefix(line, "DENIED") {
		return false, line
	}
	s.t.Fatalf("probe %s printed %q", action, line)
	return false, ""
}

func (s *suite) profile() isolation.Profile { return isolation.ProfileFor(s.t.TempDir()) }

// requireEnforced skips a guarantee the host does not enforce, after checking that the host said why.
func (s *suite) requireEnforced(surface isolation.SurfaceState) {
	s.t.Helper()
	if surface.Mechanism != isolation.EnforcementNone {
		return
	}
	if surface.Reason == "" {
		s.t.Fatal("the host enforces nothing here and gives no reason: a gap must be reported, never silent")
	}
	s.t.Skipf("not enforced on this host: %s", surface.Reason)
}

func (s *suite) filesystem(t *testing.T) {
	p := s.profile()
	inside := filepath.Join(p.Root, "in.txt")
	outsideDir := t.TempDir()
	outside := filepath.Join(outsideDir, "out.txt")
	for _, f := range []string{inside, outside} {
		if err := os.WriteFile(f, []byte("data"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// Positive controls first: a jail that refuses everything would pass the denials below for the wrong reason.
	if ok, d := s.probe(s.runner, p, actionRead, inside); !ok && s.state.Filesystem.Mechanism != isolation.EnforcementNone {
		t.Fatalf("the program cannot read inside its own root: %s", d)
	}
	s.requireEnforced(s.state.Filesystem)
	if ok, _ := s.probe(s.runner, p, actionWrite, filepath.Join(p.Root, "w.txt")); !ok {
		t.Error("the program cannot write inside its own root")
	}
	if ok, _ := s.probe(s.runner, p, actionRead, outside); ok {
		t.Error("the program read a file outside its root")
	}
	if ok, _ := s.probe(s.runner, p, actionWrite, filepath.Join(outsideDir, "w.txt")); ok {
		t.Error("the program wrote a file outside its root")
	}
}

func (s *suite) tcp(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skip("no loopback")
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			c.Close()
		}
	}()
	addr := ln.Addr().String()
	p := s.profile()
	if ok, d := s.probe(s.runner, p, actionTCP, addr); !ok && s.state.Filesystem.Mechanism != isolation.EnforcementNone {
		t.Fatalf("a program that keeps the network could not connect (a control for the denial below): %s", d)
	}
	s.requireEnforced(s.state.Network)
	p.NoNetwork = true
	if ok, _ := s.probe(s.runner, p, actionTCP, addr); ok {
		t.Error("a no-network program made a TCP connection")
	}
}

// udpWait is how long the suite waits to see a datagram arrive (the control) or to be sure none does (the denial). Loopback delivery is
// immediate, so the wait is for the scheduler, not the network.
const udpWait = 2 * time.Second

// udpQuiet is how long a denied run is watched: the probe has already exited when it is checked, so this only rules out a late datagram.
const udpQuiet = 250 * time.Millisecond

// udpListener is a loopback UDP receiver the suite owns, and what it has heard.
type udpListener struct {
	pc      net.PacketConn
	arrived chan struct{}
}

func newUDPListener(t *testing.T) *udpListener {
	t.Helper()
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Skip("no loopback")
	}
	l := &udpListener{pc: pc, arrived: make(chan struct{}, 8)}
	go func() {
		buf := make([]byte, 64)
		for {
			if _, _, err := pc.ReadFrom(buf); err != nil {
				return
			}
			l.arrived <- struct{}{}
		}
	}()
	return l
}

func (l *udpListener) addr() string { return l.pc.LocalAddr().String() }

func (l *udpListener) close() { _ = l.pc.Close() }

// heard reports whether a datagram arrives within wait.
func (l *udpListener) heard(wait time.Duration) bool {
	select {
	case <-l.arrived:
		return true
	case <-time.After(wait):
		return false
	}
}

// udp checks that a program that lost the network cannot send a datagram, however its other switches are set. The listener is the
// suite's own, on loopback, so nothing leaves the machine and the result does not depend on a route; the datagram's arrival is the
// control, so a denial is never mistaken for a send that went nowhere.
func (s *suite) udp(t *testing.T) {
	l := newUDPListener(t)
	defer l.close()
	p := s.profile()
	s.udpControl(t, l, p)
	s.requireEnforced(s.state.Network)
	p.NoNetwork = true
	for _, c := range []struct {
		name    string
		runner  isolation.Runner
		profile isolation.Profile
	}{
		{"no network", s.runner, p},
		{"no network, spawn allows Unix sockets", s.runner, withUnix(p)},
		{"no network, operator allows Unix sockets", s.operUnx, p},
	} {
		if ok, _ := s.probe(c.runner, c.profile, actionUDP, l.addr()); ok {
			t.Errorf("%s: a no-network program sent a datagram", c.name)
		}
		if l.heard(udpQuiet) {
			t.Errorf("%s: a datagram arrived from a no-network program", c.name)
		}
	}
}

// udpControl proves the listener hears a program that keeps the network, so the denials below are not mistaken for a send that went
// nowhere.
func (s *suite) udpControl(t *testing.T, l *udpListener, p isolation.Profile) {
	t.Helper()
	ok, d := s.probe(s.runner, p, actionUDP, l.addr())
	if !ok {
		if s.state.Filesystem.Mechanism != isolation.EnforcementNone {
			t.Fatalf("a program that keeps the network could not send a datagram (a control for the denial below): %s", d)
		}
		return
	}
	if !l.heard(udpWait) {
		t.Fatal("the control datagram never arrived, so the denial below would prove nothing")
	}
}

func withUnix(p isolation.Profile) isolation.Profile {
	p.AllowUnixSockets = true
	return p
}

func (s *suite) unixSockets(t *testing.T) {
	s.requireEnforced(s.state.UnixSockets)
	// The socket lies in the program's own folder, so only the denial can refuse it. Linux refuses to make a Unix socket and macOS to connect one.
	// The folder's name is short because a socket's path may have no more than about 100 characters.
	root, err := os.MkdirTemp("/tmp", "iso")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(root)
	p, socket := isolation.ProfileFor(root), filepath.Join(root, "s")
	ln, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	if ok, _ := s.probe(s.runner, p, actionUnix, socket); ok {
		t.Error("a default program connected to a Unix socket")
	}
	if s.state.UnixSockets.Mechanism == isolation.EnforcementSeccomp {
		if ok, _ := s.probe(s.runner, p, actionMkUnix, ""); ok {
			t.Error("a default program made a Unix socket")
		}
	}
	p.NoNetwork = true
	if ok, _ := s.probe(s.runner, p, actionUnix, socket); ok {
		t.Error("a program with no network connected to a Unix socket")
	}
	p.NoNetwork = false
	p.AllowUnixSockets = true
	if ok, d := s.probe(s.runner, p, actionUnix, socket); !ok {
		t.Errorf("a spawn that allows Unix sockets for itself was refused: %s", d)
	}
	if ok, d := s.probe(s.operUnx, isolation.ProfileFor(root), actionUnix, socket); !ok {
		t.Errorf("the operator's switch did not lift the denial: %s", d)
	}
}

func (s *suite) environment(t *testing.T) {
	t.Setenv("ISOTEST_HOST_SECRET", "must-not-reach-the-program")
	_, keys := s.probe(s.runner, s.profile(), actionEnv, "")
	for _, k := range strings.Split(keys, ",") {
		if k == "ISOTEST_HOST_SECRET" || strings.HasPrefix(k, "LLMPROXY_SANDBOX") {
			t.Errorf("the program saw %s; its environment must be exactly the profile's, with no host or runner variables (saw %s)", k, keys)
		}
	}
	if !strings.Contains(keys, "HOME") || !strings.Contains(keys, "PATH") {
		t.Errorf("the clean environment lost HOME or PATH: %s", keys)
	}
}

func (s *suite) resourceLimit(t *testing.T) {
	s.requireEnforced(s.state.Filesystem) // the limit is applied by the confinement runner
	_, got := s.probe(s.runner, s.profile(), actionFSize, "")
	if got != strconv.Itoa(gib) {
		t.Errorf("per-file size limit = %s, want %d", got, gib)
	}
}

// reported checks that every surface says what it does: a mechanism, or a reason for having none.
func (s *suite) reported(t *testing.T) {
	for name, surface := range map[string]isolation.SurfaceState{
		"filesystem": s.state.Filesystem, "network": s.state.Network, "unix_sockets": s.state.UnixSockets,
		"signals": s.state.Signals, "environments": s.state.Environments, "shell_ports": s.state.ShellPorts,
	} {
		if surface.Mechanism == isolation.EnforcementNone && surface.Reason == "" {
			t.Errorf("%s: no mechanism and no reason", name)
		}
	}
}

// procDenial: /proc is readable by default (Go and git need it), so a child can read any visible process's command line; a profile with NoProc
// refuses it (ADR-0152). The control proves the default really reads it, so the refusal is not a probe that always fails.
func (s *suite) procDenial(t *testing.T) {
	s.requireEnforced(s.state.Filesystem)
	if _, err := os.Stat("/proc/self/cmdline"); err != nil {
		t.Skip("this system has no /proc; the check of environments covers what a child can read of other programs")
	}
	p := s.profile()
	if ok, d := s.probe(s.runner, p, actionRead, "/proc/self/cmdline"); !ok {
		t.Fatalf("control: the default profile cannot read /proc/self/cmdline: %s", d)
	}
	p.NoProc = true
	if ok, _ := s.probe(s.runner, p, actionRead, "/proc/self/cmdline"); ok {
		t.Error("a NoProc program read /proc")
	}
}

// environments checks that a program cannot read the environment of one outside its jail, free or in a jail of its own, and that the host claims exactly
// what is true: a claim the probe defeats fails, and so does a gap that is not there.
func (s *suite) environments(t *testing.T) {
	unjailed := isolation.NewRunner(isolation.New(isolation.Config{}), func() bool { return true })
	for name, runner := range map[string]isolation.Runner{"a free program": unjailed, "a program in another jail": s.runner} {
		pid, stop := s.other(t, runner, canary)
		defer stop()
		s.waitForCanary(t, name, pid)
		ok, d := s.probe(s.runner, s.profile(), actionStart, strconv.Itoa(pid))
		t.Logf("%s: read=%v %s", name, ok, d)
		if claimed := s.state.Environments.Mechanism != isolation.EnforcementNone; claimed == ok {
			t.Errorf("%s: the host says %+v, and the read gave %v %s", name, s.state.Environments, ok, d)
		}
	}
}

// waitForCanary is the control: the suite, outside every jail, reads the canary. A program shows its own environment only once it has started.
func (s *suite) waitForCanary(t *testing.T, name string, pid int) {
	t.Helper()
	for end := time.Now().Add(siblingTime / 2); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if b, _ := processStart(pid); bytes.Contains(b, []byte(canary)) {
			return
		}
	}
	t.Fatalf("control: the suite cannot read the canary of %s", name)
}

// signals checks that a program can signal nothing outside its jail, and that the suite, which is outside, can still stop the program. The outside process is the suite itself: it runs as the same user, so only the jail can refuse the signal.
func (s *suite) signals(t *testing.T) {
	s.requireEnforced(s.state.Signals)
	ok, d := s.probe(s.runner, s.profile(), actionSignal, strconv.Itoa(os.Getpid()))
	if ok {
		t.Error("the program could signal a process outside its jail")
	} else if !strings.Contains(d, syscall.EPERM.Error()) {
		t.Errorf("the signal failed for another reason than the refusal: %s", d)
	}
	s.sibling(t)
	p := s.profile()
	p.Timeout = time.Second
	p.Env = append(append([]string{}, p.Env...), actionVar+"="+actionHang)
	start := time.Now()
	_, err := s.runner.Run(context.Background(), isolation.Program{Name: "probe", Binary: s.exe}, p)
	if !errors.Is(err, isolation.ErrTimedOut) || time.Since(start) > hangTime/2 {
		t.Errorf("a hung program was not stopped from outside: %v after %s", err, time.Since(start))
	}
}

// siblingTime is how long the other jailed program lives: long enough for a probe to start and try, short enough not to hold the suite.
const siblingTime = 5 * time.Second

// sibling checks that a program cannot signal one in another jail, even when both jails are the same in every word.
func (s *suite) sibling(t *testing.T) {
	pid, stop := s.other(t, s.runner)
	defer stop()
	if ok, _ := s.probe(s.runner, s.profile(), actionSignal, strconv.Itoa(pid)); ok {
		t.Error("the program could signal a program in another jail")
	}
}

// other starts another program through runner, with env added to its environment, and returns its process id, which it writes into its folder. It is this
// test binary: macOS hides the environment of its own programs from everyone, so bash would show nothing to refuse.
func (s *suite) other(t *testing.T, runner isolation.Runner, env ...string) (pid int, stop func()) {
	t.Helper()
	p := s.profile()
	p.Timeout = siblingTime
	p.Env = append(append(append([]string{}, p.Env...), env...), actionVar+"="+actionHang, argVar+"="+filepath.Join(p.Root, "pid"))
	done := make(chan struct{})
	ctx, cancel := context.WithCancel(context.Background())
	stop = func() { cancel(); <-done }
	go func() {
		defer close(done)
		_, _ = runner.Run(ctx, isolation.Program{Name: "probe", Binary: s.exe}, p)
	}()
	for end := time.Now().Add(siblingTime); pid == 0 && time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		b, _ := os.ReadFile(filepath.Join(p.Root, "pid"))
		pid, _ = strconv.Atoi(strings.TrimSpace(string(b)))
	}
	if pid == 0 || syscall.Kill(pid, 0) != nil {
		stop()
		t.Fatalf("control: the other program is not running (pid %d)", pid)
	}
	return pid, stop
}
