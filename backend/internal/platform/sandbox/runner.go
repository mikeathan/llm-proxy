package sandbox

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"syscall"

	"llm-proxy/internal/platform/process"
)

// Self-exec sandbox-runner (plan §4.3): Go's os/exec has no pre-exec hook and
// Landlock is self-confining (landlock_restrict_self applies only to the
// calling process), so a sandboxed child is launched as THIS binary with a
// marker, applies the confinement in-process, then syscall.Exec's the real
// argv. The child never runs a byte of the requested command unconfined.

const (
	runnerEnvMarker = "LLMPROXY_SANDBOX_RUNNER"
	rulesEnvVar     = "LLMPROXY_SANDBOX_RULES"
	runnerFlag      = "-llm-proxy-sandbox-child"
	// netDenyEnvVar marks a runner invocation that must deny new TCP
	// binds/connects (network-off shell, plan D8). Providers set it only when
	// the kernel can express the denial, so a spawn is never failed by a
	// confinement option the host cannot apply — Effective reports the gap.
	netDenyEnvVar = "LLMPROXY_SANDBOX_NET_DENY"
	// unixDenyEnvVar marks a runner invocation that must refuse socket(AF_UNIX) (a seccomp filter), because the Landlock jail does
	// not control the connection to a path-based Unix socket. Providers set it only when the filter can be applied here; a runner
	// that is asked for it and cannot apply it fails closed.
	unixDenyEnvVar = "LLMPROXY_SANDBOX_UNIX_DENY"
	// inetDenyEnvVar marks a runner invocation that must refuse socket(AF_INET) and socket(AF_INET6), the same seccomp filter: a child
	// with its network off has no use for an IP socket of any kind, and the Landlock network rule covers TCP only (a datagram left the
	// host until 2026-12-18). It follows the spawn's network switch alone, never the Landlock ABI or the Unix-socket switches, and a
	// runner that is asked for it and cannot apply it fails closed.
	inetDenyEnvVar = "LLMPROXY_SANDBOX_INET_DENY"
	// portsEnvVar carries the TCP ports a network-on shell may connect to (PortLimit.encode).
	portsEnvVar = "LLMPROXY_SANDBOX_TCP_PORTS"
	// fsizeEnvVar carries the per-file RLIMIT_FSIZE backstop (bytes) derived
	// from the max_storage_gb accounting boundary; unset/0 = no cap.
	fsizeEnvVar = "LLMPROXY_SANDBOX_FSIZE_BYTES"
	// seatbeltEnvVar carries the rendered Seatbelt profile (macOS only).
	seatbeltEnvVar = "LLMPROXY_SANDBOX_SEATBELT"
	// readProbeFlag starts this binary as the self-test of a jail: it tries to read how the process named after it was started, and says by its
	// exit code whether it could.
	readProbeFlag = "-llm-proxy-sandbox-read-probe"
)

// EncodeProfile serializes the grant profile into the rules env var: one
// "perm path" per line, perm = read(1)|write(2)|traverse(4).
func EncodeProfile(p Profile) string {
	var b strings.Builder
	for _, r := range p.Rules {
		var perm int
		if r.Perm&PermRead != 0 {
			perm |= 1
		}
		if r.Perm&PermWrite != 0 {
			perm |= 2
		}
		if r.Perm&PermTraverse != 0 {
			perm |= 4
		}
		b.WriteString(strconv.Itoa(perm))
		b.WriteByte(' ')
		b.WriteString(r.Path)
		b.WriteByte('\n')
	}
	return b.String()
}

// applyRules is set by OS init()s to the mechanism's confinement application
// (Linux: Landlock; macOS: a check of the profile that confinedExec applies; other OSes: nil ⇒ runner fails closed). net says what
// the child is refused of TCP; mechanisms that
// cannot express it must fail, never silently skip. Overridable in tests.
var applyRules func(encoded string, net tcpRule) error

// tcpRule is what a child is refused of TCP: everything (a network-off spawn, plan D8), or the ports its limit does not allow.
type tcpRule struct {
	denyAll bool
	ports   PortLimit
}

// confinedExec is set where the confinement is applied by a program that then becomes the real one (macOS): it returns what to exec in place
// of bin and argv. Nil means the runner has confined itself and execs the real program.
var confinedExec func(bin string, argv []string) (string, []string, error)

// readProbe is set on macOS (readProbeFlag). Nil elsewhere.
var readProbe func(pid string) int

// socketDenial says which sockets a child is refused: Unix sockets (a path-based socket such as the system D-Bus), and the IP sockets
// (AF_INET and AF_INET6, TCP and UDP and raw alike). One seccomp program serves both, so a spawn that wants either gets one filter.
type socketDenial struct {
	unix bool
	inet bool
	// plainTCP refuses the stream sockets that reach a TCP port without meeting Landlock's port rule (MPTCP, SMC, and a connection opened by
	// sending). It goes with every PortLimit.
	plainTCP bool
	// tcpOnly also refuses every IP socket that is not a stream: a child that may use the proxy only sends no UDP and asks no name server.
	tcpOnly bool
}

// any reports whether the denial asks for anything.
func (d socketDenial) any() bool { return d.unix || d.inet || d.plainTCP || d.tcpOnly }

// socketDenialFromEnv reads which denials the parent asked this runner for.
func socketDenialFromEnv(ports PortLimit) socketDenial {
	return socketDenial{
		unix: os.Getenv(unixDenyEnvVar) == "1", inet: os.Getenv(inetDenyEnvVar) == "1",
		plainTCP: ports.any(), tcpOnly: ports.Only > 0,
	}
}

// applySocketDenial installs the seccomp filter that refuses the sockets d names (seccomp_linux.go sets it on the architectures that
// have it). Nil means this build cannot, and a runner asked for a denial fails closed. Overridable in tests.
var applySocketDenial func(socketDenial) error

// childLimitsFromEnv derives the child rlimits the parent requested. Only the
// measured-safe per-file FSIZE backstop is wired by default; memory (RLIMIT_AS/
// DATA) and NPROC are deliberately absent — the systemd unit's cgroup is the
// real memory lever for the service, and a per-UID NPROC cap on a shared uid
// self-DoSes (plan D5/R7). macOS cannot set AS/DATA at all (measured).
func childLimitsFromEnv() (process.ChildLimits, error) {
	raw := os.Getenv(fsizeEnvVar)
	if raw == "" {
		return process.ChildLimits{}, nil
	}
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || n < 0 {
		return process.ChildLimits{}, fmt.Errorf("invalid %s=%q", fsizeEnvVar, raw)
	}
	return process.ChildLimits{MaxFileSizeBytes: n}, nil
}

// runnerEnvKeys are the runner's private spawn-control variables. They must not
// leak into the confined process (or its children): the markers can hijack a
// later startup of this binary, and the rule set is internal state.
var runnerEnvKeys = map[string]bool{
	runnerEnvMarker: true,
	rulesEnvVar:     true,
	netDenyEnvVar:   true,
	unixDenyEnvVar:  true,
	inetDenyEnvVar:  true,
	portsEnvVar:     true,
	fsizeEnvVar:     true,
	seatbeltEnvVar:  true,
}

// envWithoutRunnerMarkers returns the process environment minus the runner's
// private variables (used for the syscall.Exec of the real argv).
func envWithoutRunnerMarkers() []string {
	env := process.InheritedEnv()
	out := make([]string, 0, len(env))
	for _, kv := range env {
		key, _, ok := strings.Cut(kv, "=")
		if ok && runnerEnvKeys[key] {
			continue
		}
		out = append(out, kv)
	}
	return out
}

// appendChildEnv adds env entries to cmd while preserving os/exec's "nil Env
// means inherit the parent environment" contract. Appending to a nil slice
// would otherwise hand the child ONLY these entries (no PATH, no HOME).
func appendChildEnv(cmd *exec.Cmd, env []string) {
	if cmd.Env == nil {
		cmd.Env = process.InheritedEnv()
	}
	cmd.Env = append(cmd.Env, env...)
}

// RunChildIfRequested detects the runner marker at process start and, when
// present, applies confinement and execs the real command. It returns false
// when this is not a runner invocation (normal process start). It never
// returns on the child path: success replaces the process via syscall.Exec;
// any failure prints and exits non-zero — an unconfined child is never run.
func RunChildIfRequested() bool {
	if readProbe != nil && len(os.Args) == 3 && os.Args[1] == readProbeFlag {
		os.Exit(readProbe(os.Args[2]))
	}
	if os.Getenv(runnerEnvMarker) != "1" {
		return false
	}
	// Landlock and the seccomp filter apply to the calling thread only, and the exec at the end must come from the same thread, or
	// the command would start unconfined. Pin it for the rest of this process's short life (exec replaces the process).
	runtime.LockOSThread()
	// Require BOTH the env marker and the CLI flag: a stale/inherited variable
	// alone must never hijack a normal backend startup.
	if len(os.Args) < 2 || os.Args[1] != runnerFlag {
		return false
	}
	if len(os.Args) < 3 {
		fmt.Fprintln(os.Stderr, "sandbox-runner: missing real argv")
		os.Exit(1)
	}
	if applyRules == nil {
		fmt.Fprintln(os.Stderr, "sandbox-runner: no confinement mechanism on this build")
		os.Exit(1)
	}
	if err := confineSelf(); err != nil {
		fmt.Fprintf(os.Stderr, "sandbox-runner: %v\n", err)
		os.Exit(1)
	}
	bin, realArgv, err := commandToExec(os.Args[2:])
	if err != nil {
		fmt.Fprintf(os.Stderr, "sandbox-runner: %v\n", err)
		os.Exit(1)
	}
	if err := syscall.Exec(bin, realArgv, envWithoutRunnerMarkers()); err != nil {
		fmt.Fprintf(os.Stderr, "sandbox-runner: exec failed: %v\n", err)
		os.Exit(1)
	}
	return false // unreachable
}

// commandToExec resolves argv's program and, where another program applies the confinement (confinedExec), puts that one in front.
func commandToExec(argv []string) (string, []string, error) {
	bin, err := exec.LookPath(argv[0])
	if err != nil {
		return "", nil, fmt.Errorf("cannot resolve %s: %w", argv[0], err)
	}
	if confinedExec == nil {
		return bin, argv, nil
	}
	return confinedExec(bin, argv)
}

// confineSelf applies, in this order, the resource limits the parent asked for, the filesystem jail (and the TCP denial when asked)
// and the socket denial (Unix, IP, or both) when asked. Any step that was requested and cannot be applied is an error: the runner then exits
// before the real command runs, so an unconfined child is never started.
func confineSelf() error {
	limits, err := childLimitsFromEnv()
	if err != nil {
		return fmt.Errorf("bad child limits: %w", err)
	}
	if _, skipped, err := process.ApplyChildLimits(limits); err != nil {
		// A requested resource cap that cannot be applied must fail closed: silently running without it would misrepresent enforcement.
		return fmt.Errorf("applying child limits: %w", err)
	} else if len(skipped) > 0 {
		fmt.Fprintf(os.Stderr, "sandbox-runner: limits skipped by the OS: %v\n", skipped)
	}
	ports, err := decodePortLimit(os.Getenv(portsEnvVar))
	if err != nil {
		return err
	}
	if err := applyRules(os.Getenv(rulesEnvVar), tcpRule{denyAll: os.Getenv(netDenyEnvVar) == "1", ports: ports}); err != nil {
		return fmt.Errorf("confinement failed: %w", err)
	}
	d := socketDenialFromEnv(ports)
	if !d.any() {
		return nil
	}
	if applySocketDenial == nil {
		return fmt.Errorf("the socket denial %s was requested but this build cannot apply it%s", d, unixSwitchHint(d))
	}
	if err := applySocketDenial(d); err != nil {
		return fmt.Errorf("socket denial %s failed: %w%s", d, err, unixSwitchHint(d))
	}
	return nil
}

// String names the denial for an error: "(unix)", "(ip)", "(unix+ip)" or "(tcp ports)".
func (d socketDenial) String() string {
	switch {
	case d.plainTCP:
		return "(tcp ports)"
	case d.unix && d.inet:
		return "(unix+ip)"
	case d.inet:
		return "(ip)"
	default:
		return "(unix)"
	}
}

// unixSwitchHint is the way out an operator has when the Unix denial cannot be applied. There is none for the IP denial: a spawn that
// is meant to have no network must not run with one.
func unixSwitchHint(d socketDenial) string {
	if d.unix {
		return " (sandboxing.unix_sockets: true runs programs without the Unix-socket denial)"
	}
	return ""
}
