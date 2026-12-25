//go:build linux

package sandbox

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"

	"llm-proxy/internal/platform/units"
)

func init() {
	applyRules = func(encoded string, net tcpRule) error {
		p, err := DecodeProfile(encoded)
		if err != nil {
			return err
		}
		return applyLandlock(p, landlockOptions{tcp: net})
	}
}

// DecodeProfile parses EncodeProfile's "perm path" lines.
func DecodeProfile(encoded string) (Profile, error) {
	p := Profile{}
	for _, line := range strings.Split(encoded, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		permStr, path, ok := strings.Cut(line, " ")
		if !ok {
			return p, fmt.Errorf("malformed rule line %q", line)
		}
		n, err := strconv.Atoi(permStr)
		if err != nil {
			return p, fmt.Errorf("malformed permission %q: %w", permStr, err)
		}
		var perm FSPermission
		if n&1 != 0 {
			perm |= PermRead
		}
		if n&2 != 0 {
			perm |= PermWrite
		}
		if n&4 != 0 {
			perm |= PermTraverse
		}
		p.Rules = append(p.Rules, Rule{Path: filepath.Clean(strings.TrimSpace(path)), Perm: perm})
	}
	return p, nil
}

// procPath is the one support path a spawn may ask to go without (WorkspaceView.NoProc).
const procPath = "/proc"

// linuxSupportPaths are read-only files/dirs every jailed child needs
// (git/curl TLS, resolv, /dev nodes, Go runtime /proc reads, ld.so cache).
var linuxSupportPaths = []string{
	"/etc/ssl/certs", "/etc/ssl", "/etc/resolv.conf", "/etc/hosts",
	"/etc/ld.so.cache", "/dev/zero", "/dev/random", "/dev/urandom",
	procPath,
	// Public files that building and serving a page need, so no folder has to be granted for it: file types by name (python's web server
	// stops without it), C headers and a Go installed from go.dev.
	"/etc/mime.types", "/usr/include", "/usr/local/go",
}

// linuxWritableDevices are device nodes a jailed child may write: programs open /dev/null for their standard streams
// (nmap refuses to start without being able to), and a shell redirect to it must work. Writing to it stores nothing.
var linuxWritableDevices = []string{"/dev/null"}

// loaderDirs returns read-only grants for the dynamic loader and shared-library
// dirs. Executing a dynamically linked binary makes the kernel (and ld.so)
// open the interpreter and its libraries, which are NOT under the PATH
// toolchain dirs — a jail that grants only PATH dirs cannot exec bash/node/git.
// The dirs below are granted read+traverse (ro), which is coarse but contains
// only system libraries/helpers, never operator secrets.
func loaderDirs() []string {
	dirs := []string{"/lib", "/lib64", "/usr/lib", "/usr/lib64", "/usr/libexec"}
	if t := multiarchTriplet(); t != "" {
		dirs = append(dirs, "/lib/"+t, "/usr/lib/"+t)
	}
	return dirs
}

// multiarchTriplet maps the running machine to its Debian multiarch directory
// name (the loader/lib layout most distros use), "" when unknown — the base
// loader dirs still apply.
func multiarchTriplet() string {
	var u unix.Utsname
	if err := unix.Uname(&u); err != nil {
		return ""
	}
	machine := nulString(u.Machine[:])
	switch machine {
	case "x86_64":
		return "x86_64-linux-gnu"
	case "aarch64":
		return "aarch64-linux-gnu"
	case "i686", "i386":
		return "i386-linux-gnu"
	case "armv7l", "armv6l":
		return "arm-linux-gnueabihf"
	case "ppc64le":
		return "powerpc64le-linux-gnu"
	case "s390x":
		return "s390x-linux-gnu"
	case "riscv64":
		return "riscv64-linux-gnu"
	default:
		return ""
	}
}

func nulString(b []byte) string {
	for i, c := range b {
		if c == 0 {
			return string(b[:i])
		}
	}
	return string(b)
}

// landlockProvider confines a child by rewriting it through the self-exec
// runner: the child applies rlimits + ApplyLandlock and execs the real argv.
type landlockProvider struct {
	// maxFileSizeBytes arms RLIMIT_FSIZE in the child (storage backstop); 0 =
	// no per-file cap. Memory/NPROC limits are intentionally NOT set here:
	// the systemd unit's cgroup covers the service, and a per-UID NPROC cap on
	// the operator's shared uid self-DoSes (plan D5/R7).
	maxFileSizeBytes int64
	// allowUnixSockets is the operator's switch that lifts the Unix-socket denial for every child (Config.AllowUnixSockets).
	allowUnixSockets bool
	shellPorts       PortLimit // Config.ShellPorts
}

// Wrap rewrites cmd to run through the runner with the serialized profile. A spawn with no workspace root is wrapped too, with a
// profile that grants nothing writable (D9): the Unix-socket filter that keeps a child from the privileged helper's socket must
// reach every child, and a one-shot with no workspace is one.
// A network-off spawn additionally requests the IP socket denial (seccomp: every
// AF_INET and AF_INET6 socket, TCP and UDP alike, on any kernel, wherever the
// filter can be installed) and TCP bind/connect denial when the kernel can express
// it (ABI v4+); a host that can do neither leaves network alone and Effective
// reports the gap honestly.
func (lp landlockProvider) Wrap(cmd *exec.Cmd, ws WorkspaceView) error {
	// Idempotent (Provider contract): a cmd already routed through the runner
	// must not be wrapped twice (double argv prefix + duplicated env markers).
	if len(cmd.Args) >= 2 && cmd.Args[1] == runnerFlag {
		return nil
	}
	abi, err := landlockABI()
	if err != nil {
		return fmt.Errorf("%w: %v", errLandlockUnsupported, err)
	}

	support := make([]string, 0, len(linuxSupportPaths)+8)
	for _, path := range linuxSupportPaths {
		if ws.NoProc && path == procPath {
			continue
		}
		support = append(support, path)
	}
	support = append(support, loaderDirs()...)
	support = append(support, existing(ws.ReadPaths)...)
	p := DefaultProfile(ws.RootPath, toolchainDirs(cmd.Env), support)
	for _, dev := range linuxWritableDevices {
		p.Add(dev, PermRead|PermWrite)
	}
	for _, w := range existing(ws.WritePaths) {
		p.Add(w, PermRead|PermWrite)
	}
	p.NeedTraverse()

	exe, err := os.Executable()
	if err != nil || exe == "" {
		return fmt.Errorf("landlock: cannot resolve self path: %w", err)
	}
	cmd.Path = exe
	cmd.Args = append([]string{exe, runnerFlag}, cmd.Args...)
	runnerEnv := lp.runnerEnv(p, ws, abi)
	appendChildEnv(cmd, runnerEnv)
	return nil
}

// runnerEnv is what the child's runner is told: the marker, the grant profile, and each confinement the host can apply and this spawn
// asks for (TCP denial, the Unix-socket denial, the per-file size cap). A denial is requested only where it can be applied, so a spawn
// is never failed by a confinement the host cannot express; Effective reports the gap.
func (lp landlockProvider) runnerEnv(p Profile, ws WorkspaceView, abi int) []string {
	env := []string{runnerEnvMarker + "=1", rulesEnvVar + "=" + EncodeProfile(p)}
	if !ws.NetworkOn && abi >= 4 {
		env = append(env, netDenyEnvVar+"=1")
	}
	if !lp.allowUnixSockets && !ws.AllowUnixSockets && socketDenySupported() {
		env = append(env, unixDenyEnvVar+"=1")
	}
	if !ws.NetworkOn && socketDenySupported() {
		env = append(env, inetDenyEnvVar+"=1")
	}
	if lp.limitsPorts(ws, abi) {
		env = append(env, portsEnvVar+"="+lp.shellPorts.encode())
	}
	if lp.maxFileSizeBytes > 0 {
		env = append(env, fsizeEnvVar+"="+strconv.FormatInt(lp.maxFileSizeBytes, 10))
	}
	return env
}

// limitsPorts reports whether this spawn is a shell whose connections are limited.
func (lp landlockProvider) limitsPorts(ws WorkspaceView, abi int) bool {
	return ws.AgentShell && ws.NetworkOn && lp.shellPorts.any() && portLimitSupported(abi)
}

// portLimitSupported reports whether a port limit holds here: Landlock's port rule, and the filter that closes the ways round it.
func portLimitSupported(abi int) bool { return abi >= 4 && socketDenySupported() }

// ipDenialReason says what a network-off child is refused. The seccomp filter covers every IP socket on any kernel; Landlock adds the TCP
// rule as a second layer where the kernel has it.
func ipDenialReason(landlockTCP bool) string {
	reason := "socket(AF_INET) and socket(AF_INET6) refused for network-off children (seccomp): TCP, UDP and raw alike, on any kernel; netlink and Unix sockets are not covered by this denial"
	if landlockTCP {
		reason += "; TCP bind/connect is also denied by Landlock (ABI v4+)"
	}
	return reason
}

// signalState says whether a child is refused signalling a process outside its own jail on a kernel with the given Landlock ABI.
func signalState(abi int) SurfaceState {
	if handledScopes(abi)&unix.LANDLOCK_SCOPE_SIGNAL == 0 {
		return SurfaceState{Mechanism: EnforcementNone, Reason: fmt.Sprintf(
			"Landlock ABI v%d cannot refuse signals (needs v6, kernel 6.12 or later); a child can signal other processes of the service's user", abi)}
	}
	return SurfaceState{Mechanism: EnforcementLandlock, Reason: "a child can signal only processes started inside its own jail; the service can still stop the child"}
}

func (lp landlockProvider) Effective() EffectiveState {
	// Network enforcement is host-dependent even on Linux: ABI v4+ (kernel
	// 6.7+) can deny new TCP binds/connects for network-off children; older
	// kernels cannot express any OS network denial.
	network := SurfaceState{Mechanism: EnforcementNone, Reason: networkGapReason}
	abi, err := landlockABI()
	switch {
	case socketDenySupported():
		network = SurfaceState{Mechanism: EnforcementSeccomp, Reason: ipDenialReason(err == nil && abi >= 4)}
	case err == nil && abi >= 4:
		network = SurfaceState{
			Mechanism: EnforcementLandlock,
			Reason:    "TCP bind/connect denied for network-off children (ABI v4+; includes loopback binds); UDP sendto not covered on this architecture",
		}
	}
	unixSockets := SurfaceState{Mechanism: EnforcementNone, Reason: unixGapReason}
	switch {
	case lp.allowUnixSockets:
		unixSockets.Reason = unixAllowedReason
	case socketDenySupported():
		unixSockets = SurfaceState{Mechanism: EnforcementSeccomp, Reason: "socket(AF_UNIX) and io_uring_setup refused for children (seccomp); a spawn site that needs a Unix socket allows it for itself"}
	}
	shellPorts := SurfaceState{Mechanism: EnforcementNone, Reason: portsGapReason}
	if portLimitSupported(abi) {
		shellPorts = shellPortsState(EnforcementLandlock, lp.shellPorts, true)
	}
	return EffectiveState{
		ShellPorts:   shellPorts,
		Filesystem:   SurfaceState{Mechanism: EnforcementLandlock},
		Network:      network,
		UnixSockets:  unixSockets,
		Signals:      signalState(abi),
		Environments: SurfaceState{Mechanism: EnforcementLandlock, Reason: "a child cannot read the environment of a program outside its jail; it can read its command line"},
		Provider:     "landlock",
	}
}

// newFilesystemProvider returns the Linux filesystem mechanism when the kernel
// supports it, else nil with the reason (downgrade-never-bypass).
func newFilesystemProvider(cfg Config) (Provider, string) {
	if _, err := landlockABI(); err != nil {
		return nil, fmt.Sprintf("Landlock unavailable: %v; filesystem jail not enforced", err)
	}
	return landlockProvider{maxFileSizeBytes: units.GiB(cfg.MaxStorageGB), allowUnixSockets: cfg.AllowUnixSockets, shellPorts: cfg.ShellPorts}, ""
}

// existing keeps the paths that exist now. A granted folder may be on a drive that is not mounted; Landlock cannot add a rule for a path
// it cannot open, and one missing folder must not stop every shell in the workspace from starting.
func existing(paths []string) []string {
	out := make([]string, 0, len(paths))
	for _, p := range paths {
		if _, err := os.Stat(p); err == nil {
			out = append(out, p)
		}
	}
	return out
}
