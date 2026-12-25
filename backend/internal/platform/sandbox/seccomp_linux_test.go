//go:build linux && (amd64 || arm64)

package sandbox

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"unsafe"

	"golang.org/x/sys/unix"
)

// What the child prints, one word per fact, so the parent can read it as a protocol.
func probeUnixFacts() string {
	var out []string
	fact := func(name string, err error) {
		if err == nil {
			out = append(out, name+"=ok")
		} else {
			out = append(out, name+"="+err.Error())
		}
	}
	if fd, err := syscall.Socket(syscall.AF_UNIX, syscall.SOCK_STREAM, 0); err == nil {
		_ = syscall.Close(fd)
		fact("unix_socket", nil)
	} else {
		fact("unix_socket", err)
	}
	if fds, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_STREAM, 0); err == nil {
		_ = syscall.Close(fds[0])
		_ = syscall.Close(fds[1])
		fact("unix_socketpair", nil)
	} else {
		fact("unix_socketpair", err)
	}
	for _, c := range []struct {
		name         string
		family, kind int
	}{
		{"inet_socket", syscall.AF_INET, syscall.SOCK_STREAM},
		{"inet_dgram", syscall.AF_INET, syscall.SOCK_DGRAM},
		{"inet6_socket", syscall.AF_INET6, syscall.SOCK_STREAM},
		{"inet6_dgram", syscall.AF_INET6, syscall.SOCK_DGRAM},
		// Netlink reads interface and route state (ip, iw, Go's net.Interfaces); it carries no IP traffic and must stay allowed.
		{"netlink", syscall.AF_NETLINK, syscall.SOCK_RAW},
	} {
		if fd, err := syscall.Socket(c.family, c.kind, netlinkRoute(c.family)); err == nil {
			_ = syscall.Close(fd)
			fact(c.name, nil)
		} else {
			fact(c.name, err)
		}
	}
	// io_uring can open sockets without socket(2); the filter refuses to set one up (numbers 0 and a null pointer: the call
	// is refused before it looks at them, or fails with EFAULT/EINVAL if it were allowed).
	_, _, errno := unix.Syscall(unix.SYS_IO_URING_SETUP, 0, 0, 0)
	out = append(out, "io_uring_setup="+errno.Error())
	return strings.Join(out, " ")
}

// netlinkRoute is the protocol a netlink socket needs; every other family takes 0.
func netlinkRoute(family int) int {
	if family == syscall.AF_NETLINK {
		return syscall.NETLINK_ROUTE
	}
	return 0
}

// denialFor reads which denials a probe child is asked to apply: "unix", "inet" or "both".
func denialFor(mode string) socketDenial {
	return socketDenial{unix: mode == "unix" || mode == "both", inet: mode == "inet" || mode == "both"}
}

// TestUnixDenyHelper is the child: with the filter on (marker set by the parent) it reports what it can still do.
func TestUnixDenyHelper(t *testing.T) {
	if os.Getenv("LLMPROXY_UNIX_PROBE") != "1" {
		return
	}
	if mode := os.Getenv("LLMPROXY_UNIX_PROBE_APPLY"); mode != "" {
		if err := applySocketDeny(denialFor(mode)); err != nil {
			t.Fatalf("applySocketDeny: %v", err)
		}
	}
	fmt.Println("FACTS", probeUnixFacts())
}

// runProbe starts a child that applies the named denial ("" for none, "unix", "inet", "both") and reports what it can still do.
func runProbe(t *testing.T, mode string) string {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=TestUnixDenyHelper")
	cmd.Env = append(os.Environ(), "LLMPROXY_UNIX_PROBE=1")
	if mode != "" {
		cmd.Env = append(cmd.Env, "LLMPROXY_UNIX_PROBE_APPLY="+mode)
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("probe child failed: %v\n%s", err, out)
	}
	for _, line := range strings.Split(string(out), "\n") {
		if rest, ok := strings.CutPrefix(line, "FACTS "); ok {
			return rest
		}
	}
	t.Fatalf("probe printed no facts:\n%s", out)
	return ""
}

func TestUnixSocketDeny_RefusesUnixSocketsAndIoUringAndNothingElse(t *testing.T) {
	without := runProbe(t, "")
	if !strings.Contains(without, "unix_socket=ok") {
		t.Skipf("this host does not let a plain child make a Unix socket (%s), so the filter cannot be shown", without)
	}
	got := runProbe(t, "unix")
	for _, want := range []string{
		"unix_socket=permission denied", // the point: a path-based socket (the system D-Bus, a control socket) cannot be reached
		"unix_socketpair=ok",            // an anonymous pair cannot connect to a path, and ordinary programs (node, python) make them
		"inet_socket=ok",                // the Unix-only filter is scoped: IP sockets are the other denial's business
		"inet_dgram=ok",
		"inet6_dgram=ok",
		"netlink=ok",
		"io_uring_setup=operation not permitted",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("facts = %q, want %q", got, want)
		}
	}
}

// The filter must survive the exec of the real command, or it would confine only the runner.
func TestUnixSocketDeny_SurvivesTheRunnersExec(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=TestUnixDenyRunnerHelper")
	cmd.Env = append(os.Environ(), runnerEnvMarker+"=1", unixDenyEnvVar+"=1", rulesEnvVar+"=", "LLMPROXY_UNIX_RUNNER=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("runner child failed: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "unix_socket=permission denied") {
		t.Fatalf("the exec'd command could still make a Unix socket:\n%s", out)
	}
}

// TestUnixDenyRunnerHelper is the runner child: Landlock is stubbed, the Unix filter is the real one, and the real argv is this
// test binary again, which reports what it can do.
func TestUnixDenyRunnerHelper(t *testing.T) {
	if os.Getenv("LLMPROXY_UNIX_RUNNER") != "1" {
		return
	}
	if os.Getenv("LLMPROXY_UNIX_AFTER_EXEC") == "1" {
		fmt.Println("FACTS", probeUnixFacts())
		return
	}
	applyRules = func(string, tcpRule) error { return nil }
	_ = os.Setenv("LLMPROXY_UNIX_AFTER_EXEC", "1")
	os.Args = []string{os.Args[0], runnerFlag, os.Args[0], "-test.run=TestUnixDenyRunnerHelper"}
	RunChildIfRequested()
	t.Fatal("runner returned without exec'ing")
}

func TestUnixSocketFilter_StartsByCheckingTheArchitectureAndEndsByAllowing(t *testing.T) {
	prog := socketFilter(socketDenial{unix: true, inet: true})
	if len(prog) < 6 {
		t.Fatalf("program has %d instructions", len(prog))
	}
	if prog[0].Code != bpfLdAbsW || prog[0].K != seccompArchOffset {
		t.Errorf("first instruction %+v must load the architecture", prog[0])
	}
	if last := prog[len(prog)-1]; last.Code != bpfRet || last.K != seccompRetAllow {
		t.Errorf("last instruction %+v must allow: anything not named is allowed", last)
	}
	for i, ins := range prog {
		if ins.Code&0x07 == bpfJmpClass && i+1+int(ins.Jt) >= len(prog) || ins.Code&0x07 == bpfJmpClass && i+1+int(ins.Jf) >= len(prog) {
			t.Errorf("instruction %d jumps past the end: %+v", i, ins)
		}
	}
}

// denySeccompSyscall is what the service's own systemd unit does to a child: its SystemCallFilter allows @system-service and three
// Landlock calls, and the seccomp(2) syscall is in neither (systemd keeps it in @sandbox), so the unit refuses it. A filter that can
// only be installed through seccomp(2) works in a container and fails on the real service (vertex, 2026-11-06: nmap died with
// "seccomp: install the unix socket filter: operation not permitted" and the nightly audit with it).
func denySeccompSyscall(t *testing.T) {
	t.Helper()
	prog := assemble([]ins{
		{code: bpfLdAbsW, k: seccompNrOffset},
		{code: bpfJeqK, k: unix.SYS_SECCOMP, jf: "allow"},
		{code: bpfRet, k: seccompRetErrno | uint32(unix.EPERM)},
		{label: "allow", code: bpfRet, k: seccompRetAllow},
	})
	if err := unix.Prctl(unix.PR_SET_NO_NEW_PRIVS, 1, 0, 0, 0); err != nil {
		t.Fatal(err)
	}
	fprog := unix.SockFprog{Len: uint16(len(prog)), Filter: &prog[0]}
	if err := unix.Prctl(unix.PR_SET_SECCOMP, unix.SECCOMP_MODE_FILTER, uintptr(unsafe.Pointer(&fprog)), 0, 0); err != nil {
		t.Skipf("this host will not let the test stand in for the unit's filter: %v", err)
	}
	// Proof that the stand-in works: the syscall is now refused.
	if _, _, errno := unix.Syscall(unix.SYS_SECCOMP, 99, 0, 0); errno != unix.EPERM {
		t.Fatalf("the stand-in filter did not refuse seccomp(2): %v", errno)
	}
}

func TestUnixDenyUnderTheUnitsFilterHelper(t *testing.T) {
	if os.Getenv("LLMPROXY_UNIX_UNDER_UNIT") != "1" {
		return
	}
	denySeccompSyscall(t)
	if err := applySocketDeny(denialFor(os.Getenv("LLMPROXY_UNIX_UNDER_UNIT_MODE"))); err != nil {
		t.Fatalf("the socket filter cannot be installed under a filter that refuses seccomp(2): %v", err)
	}
	fmt.Println("FACTS", probeUnixFacts())
}

func TestUnixSocketDeny_InstallsUnderTheServiceUnitsOwnSyscallFilter(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=TestUnixDenyUnderTheUnitsFilterHelper")
	cmd.Env = append(os.Environ(), "LLMPROXY_UNIX_UNDER_UNIT=1", "LLMPROXY_UNIX_UNDER_UNIT_MODE=both")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("child failed: %v\n%s", err, out)
	}
	for _, want := range []string{"unix_socket=permission denied", "inet_dgram=permission denied", "inet6_dgram=permission denied"} {
		if !strings.Contains(string(out), want) {
			t.Fatalf("the filter was not in force (%q missing):\n%s", want, out)
		}
	}
}

// What the filter refuses, and only that, for each denial. Loopback is never needed: the call is refused before it reaches the network.
func TestSocketDeny_InetRefusesEveryIPSocketAndNothingElse(t *testing.T) {
	if !strings.Contains(runProbe(t, ""), "inet_dgram=ok") {
		t.Skip("this host does not let a plain child make an IP socket, so the filter cannot be shown")
	}
	got := runProbe(t, "inet")
	for _, want := range []string{
		"inet_socket=permission denied", // TCP over IPv4
		"inet_dgram=permission denied",  // UDP over IPv4: the gap found 2026-12-18
		"inet6_socket=permission denied",
		"inet6_dgram=permission denied",
		"unix_socket=ok", // the other denial is not implied
		"unix_socketpair=ok",
		"netlink=ok",                             // interface and route state is not network traffic
		"io_uring_setup=operation not permitted", // io_uring can open sockets without socket(2), so any filter closes it
	} {
		if !strings.Contains(got, want) {
			t.Errorf("facts = %q, want %q", got, want)
		}
	}
}

func TestSocketDeny_BothRefuseUnixAndIPAndStillAllowSocketpairAndNetlink(t *testing.T) {
	if !strings.Contains(runProbe(t, ""), "unix_socket=ok") {
		t.Skip("this host does not let a plain child make a Unix socket, so the filter cannot be shown")
	}
	got := runProbe(t, "both")
	for _, want := range []string{
		"unix_socket=permission denied", "inet_socket=permission denied", "inet_dgram=permission denied", "inet6_dgram=permission denied",
		"unix_socketpair=ok", "netlink=ok", "io_uring_setup=operation not permitted",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("facts = %q, want %q", got, want)
		}
	}
}

// The filter must survive the exec of the real command when only the IP marker is set: it is the marker a network-off spawn that
// allows Unix sockets (a program that reads NetworkManager over D-Bus) carries alone.
func TestSocketDeny_IPMarkerAloneSurvivesTheRunnersExec(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=TestUnixDenyRunnerHelper")
	cmd.Env = append(os.Environ(), runnerEnvMarker+"=1", inetDenyEnvVar+"=1", rulesEnvVar+"=", "LLMPROXY_UNIX_RUNNER=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("runner child failed: %v\n%s", err, out)
	}
	for _, want := range []string{"inet_dgram=permission denied", "inet6_dgram=permission denied", "unix_socket=ok"} {
		if !strings.Contains(string(out), want) {
			t.Fatalf("after the exec %q is missing:\n%s", want, out)
		}
	}
}

func TestSocketFilter_RefusesOnlyWhatItIsAskedTo(t *testing.T) {
	cases := []struct {
		d       socketDenial
		minimum int
	}{{socketDenial{unix: true}, 6}, {socketDenial{inet: true}, 6}, {socketDenial{unix: true, inet: true}, 6}}
	for _, c := range cases {
		prog := socketFilter(c.d)
		if len(prog) < c.minimum {
			t.Errorf("%+v: program has %d instructions", c.d, len(prog))
		}
		if last := prog[len(prog)-1]; last.Code != bpfRet || last.K != seccompRetAllow {
			t.Errorf("%+v: last instruction %+v must allow", c.d, last)
		}
	}
	if len(socketFilter(socketDenial{})) != 0 {
		t.Error("asking for no denial must give no program: a filter that denies nothing is a filter that costs every call")
	}
}

// TestSocketFilter_BothDenialsProgramListing pins the program instruction by instruction. scripts/sandbox-probe.py carries a hand-written
// copy of it that check-sandbox-under-unit.sh runs under the service's real unit, so a change here must be made there too: this test is
// what makes the two differ loudly instead of quietly.
func TestSocketFilter_BothDenialsProgramListing(t *testing.T) {
	want := []unix.SockFilter{
		{Code: bpfLdAbsW, K: seccompArchOffset},
		{Code: bpfJeqK, Jt: 1, K: nativeAuditArch},
		{Code: bpfRet, K: seccompRetKill},
		{Code: bpfLdAbsW, K: seccompNrOffset},
		{Code: bpfJsetK, Jf: 1, K: x32SyscallBit},
		{Code: bpfRet, K: seccompRetKill},
		{Code: bpfJeqK, Jt: 6, K: unix.SYS_IO_URING_SETUP},
		{Code: bpfJeqK, Jf: 6, K: unix.SYS_SOCKET},
		{Code: bpfLdAbsW, K: seccompArg0Offset},
		{Code: bpfJeqK, Jt: 2, K: afUnix},
		{Code: bpfJeqK, Jt: 1, K: unix.AF_INET},
		{Code: bpfJeqK, Jf: 2, K: unix.AF_INET6},
		{Code: bpfRet, K: seccompRetErrno | uint32(unix.EACCES)},
		{Code: bpfRet, K: seccompRetErrno | uint32(unix.EPERM)},
		{Code: bpfRet, K: seccompRetAllow},
	}
	got := socketFilter(socketDenial{unix: true, inet: true})
	if len(got) != len(want) {
		t.Fatalf("program has %d instructions, want %d: %+v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("instruction %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}
