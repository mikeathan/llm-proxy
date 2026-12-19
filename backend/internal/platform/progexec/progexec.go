// Package progexec runs a known external program safely on behalf of an agent tool. It knows nothing about what
// the program does: the caller supplies code-built arguments, an explicit environment and a root directory, and
// the runner starts the program through the sandbox spawn path with a timeout and an output cap.
//
// A guarded program is never started with a model-chosen flag, never inherits the host's environment, and — on a
// host with no OS file confinement — is not started at all unless the operator has opted in.
package progexec

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"time"

	"llm-proxy/internal/platform/process"
	"llm-proxy/internal/platform/sandbox"
)

// versionTimeout bounds the version query Detect runs.
const versionTimeout = 5 * time.Second

// versionOutputCap bounds how much of the version output Detect reads.
const versionOutputCap = 4096

// failureTextCap bounds the words a failed run reports from the program's error output.
const failureTextCap = 600

// killGrace is how long a cancelled program gets to exit after its process group is killed before Wait gives up.
const killGrace = 2 * time.Second

// Typed refusals; match them with errors.Is or errors.As.
var (
	// ErrUnconfined means the host has no OS file confinement and the operator has not allowed running without it.
	ErrUnconfined = errors.New("no OS file confinement on this host; guarded programs do not run unconfined unless the operator allows it")
	// ErrBadInvocation means the caller left out something every guarded run must state.
	ErrBadInvocation = errors.New("invalid guarded-program invocation")
	// ErrTimedOut means the program ran past its timeout and was killed.
	ErrTimedOut = errors.New("program timed out")
)

// Program names a known external program.
type Program struct {
	// Name is how the program is called in messages (for example "nmap").
	Name string
	// Binary is the executable name to look up on PATH, or an absolute path.
	Binary string
	// Alternates are other executable names the same program is packaged under (Debian installs testssl.sh as testssl), tried after Binary.
	Alternates []string
	// VersionArgs are the fixed arguments that make the program print its version.
	VersionArgs []string
	// InstallHint maps a GOOS value to the command that installs the program there.
	InstallHint map[string]string
}

// NotInstalledError reports a missing program together with how to install it on this OS.
type NotInstalledError struct {
	Program string
	Hint    string
}

func (e *NotInstalledError) Error() string {
	if e.Hint == "" {
		return fmt.Sprintf("%s is not installed", e.Program)
	}
	return fmt.Sprintf("%s is not installed; install it with: %s", e.Program, e.Hint)
}

// Installed describes a program found on this host.
type Installed struct {
	Path    string
	Version string
}

// Detect finds the program and asks it for its version. A missing program is a *NotInstalledError carrying the
// install command for this OS, the single source of that message. The version query runs with an empty
// environment, a short timeout and a capped read.
func Detect(ctx context.Context, p Program) (Installed, error) {
	path, err := lookPath(p)
	if err != nil {
		return Installed{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, versionTimeout)
	defer cancel()
	cmd := process.AgentCommand(ctx, path, p.VersionArgs...)
	cmd.Env = []string{}
	out := &cappedBuffer{limit: versionOutputCap}
	cmd.Stdout = out
	if err := cmd.Run(); err != nil {
		return Installed{}, fmt.Errorf("%s is installed at %s but did not report a version: %w", p.Name, path, err)
	}
	return Installed{Path: path, Version: firstLine(out.Bytes())}, nil
}

// Invocation is one run of a program. Every field but ReadPaths, NoNetwork and AllowUnixSockets is required.
type Invocation struct {
	// Args are the code-built arguments.
	Args []string
	// Env is the program's whole environment. It must be non-nil: a nil environment would inherit the host's.
	Env []string
	// Root is the directory the program runs in and may write to; the runner confines the program to it.
	Root string
	// ReadPaths are extra directories the program may read, such as its own data files.
	ReadPaths []string
	// NoNetwork refuses the program every IP socket (AF_INET and AF_INET6: TCP, UDP and raw alike) with a seccomp filter on linux/amd64
	// and linux/arm64, and, where the kernel has Landlock ABI 4, new TCP binds and connects as a second layer. Unix sockets, netlink and
	// packet sockets are not affected (AllowUnixSockets is the Unix switch). It cannot tell the LAN from the internet: it is all or
	// nothing. Before 2026-12-18 it denied TCP only and a UDP datagram left the host. On macOS nothing is enforced and Effective says so.
	// For a program that only reads something local and has no use for the network. The default keeps the network, which nmap needs.
	NoNetwork bool
	// AllowUnixSockets lets the program make Unix sockets, which it needs to talk to a local daemon (nmcli reads NetworkManager over
	// D-Bus). The default refuses them: the jail does not control a connection to a path-based socket, so the runner's filter does.
	AllowUnixSockets bool
	// NoProc takes /proc away from the program (see sandbox.WorkspaceView.NoProc): for untrusted code that needs none of it.
	NoProc bool
	// Timeout kills the program (and its process group) when exceeded.
	Timeout time.Duration
	// MaxOutput caps the stdout bytes kept; the program keeps running past the cap, its output is dropped.
	MaxOutput int
}

func (i Invocation) validate() error {
	switch {
	case i.Env == nil:
		return fmt.Errorf("%w: Env must be explicit (nil would inherit the host environment)", ErrBadInvocation)
	case i.Root == "":
		return fmt.Errorf("%w: Root is required", ErrBadInvocation)
	case i.Timeout <= 0:
		return fmt.Errorf("%w: Timeout must be positive", ErrBadInvocation)
	case i.MaxOutput <= 0:
		return fmt.Errorf("%w: MaxOutput must be positive", ErrBadInvocation)
	}
	return nil
}

// Output is what a run produced.
type Output struct {
	Stdout    []byte
	Truncated bool // stdout went past MaxOutput and the rest was dropped
}

// Runner starts guarded programs through a sandbox provider.
type Runner struct {
	Sandbox sandbox.Provider
	// AllowUnconfined reports whether the operator allows running on a host with no OS file confinement. Nil means
	// never.
	AllowUnconfined func() bool
}

// Run starts the program and returns its stdout. On a timeout it returns ErrTimedOut together with whatever stdout there was. It refuses before starting anything when the invocation is
// incomplete or the host cannot confine the program and the operator has not allowed that. The program is killed
// with its whole process group when ctx ends or the timeout passes.
func (r Runner) Run(ctx context.Context, p Program, inv Invocation) (Output, error) {
	if err := inv.validate(); err != nil {
		return Output{}, err
	}
	if err := r.checkConfinement(); err != nil {
		return Output{}, err
	}
	installed, err := lookPath(p)
	if err != nil {
		return Output{}, err
	}

	ctx, cancel := context.WithTimeout(ctx, inv.Timeout)
	defer cancel()
	cmd := process.AgentCommand(ctx, installed, inv.Args...)
	cmd.Env = append([]string{}, inv.Env...)
	cmd.Dir = inv.Root
	cmd.Cancel = func() error { return process.KillGroup(cmd, syscall.SIGKILL) }
	cmd.WaitDelay = killGrace
	stdout := &cappedBuffer{limit: inv.MaxOutput}
	stderr := &cappedBuffer{limit: versionOutputCap}
	cmd.Stdout, cmd.Stderr = stdout, stderr

	// The jail's PATH holds only /usr/bin and /bin, so the program's own file is granted here, for every caller: without it a program
	// installed anywhere else cannot be executed once the jail is on. The file, never its directory.
	readPaths := append(slices.Clone(inv.ReadPaths), installed)
	if err := r.Sandbox.Wrap(cmd, sandbox.WorkspaceView{RootPath: inv.Root, NetworkOn: !inv.NoNetwork, ReadPaths: readPaths, AllowUnixSockets: inv.AllowUnixSockets, NoProc: inv.NoProc}); err != nil {
		return Output{}, fmt.Errorf("failed to confine %s: %w", p.Name, err)
	}
	if err := cmd.Run(); err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			// What the program printed before it was killed is returned with the error: a long scan that finished some
			// hosts has results worth keeping.
			return Output{Stdout: stdout.Bytes(), Truncated: stdout.truncated}, fmt.Errorf("%s: %w after %s", p.Name, ErrTimedOut, inv.Timeout)
		}
		if ctx.Err() != nil {
			return Output{}, ctx.Err()
		}
		return Output{}, fmt.Errorf("%s failed: %w: %s", p.Name, err, failureText(stderr.Bytes()))
	}
	return Output{Stdout: stdout.Bytes(), Truncated: stdout.truncated}, nil
}

// checkConfinement refuses to run on a host with no OS file confinement unless the operator opted in. It reads
// what the provider actually enforces, not the OS name.
func (r Runner) checkConfinement() error {
	if r.Sandbox == nil {
		return fmt.Errorf("%w: no sandbox provider", ErrUnconfined)
	}
	if r.Sandbox.Effective().Filesystem.Mechanism != sandbox.EnforcementNone {
		return nil
	}
	if r.AllowUnconfined != nil && r.AllowUnconfined() {
		return nil
	}
	return ErrUnconfined
}

// Lookup says whether the program is on the PATH without starting it: nil when it is, a *NotInstalledError carrying the install command for this OS
// when it is not. It is the cheap check a page can make on every read; Detect also runs the program to learn its version.
func Lookup(p Program) error {
	_, err := lookPath(p)
	return err
}

func lookPath(p Program) (string, error) {
	for _, name := range append([]string{p.Binary}, p.Alternates...) {
		if path, err := exec.LookPath(name); err == nil {
			return path, nil
		}
	}
	return "", &NotInstalledError{Program: p.Name, Hint: p.InstallHint[runtime.GOOS]}
}

// CleanEnv is the environment a guarded program normally runs with: a fixed PATH, HOME and TMPDIR inside root, and
// the C locale. Nothing of the host's environment is copied.
func CleanEnv(root string) []string {
	return []string{"PATH=/usr/bin:/bin", "HOME=" + root, "TMPDIR=" + root, "LC_ALL=C"}
}

// cappedBuffer keeps the first limit bytes written to it and drops the rest, still accepting every write so the
// program is never blocked on a full pipe.
type cappedBuffer struct {
	buf       bytes.Buffer
	limit     int
	truncated bool
}

func (c *cappedBuffer) Write(p []byte) (int, error) {
	room := c.limit - c.buf.Len()
	if room > 0 {
		c.buf.Write(p[:min(room, len(p))])
	}
	if len(p) > room {
		c.truncated = true
	}
	return len(p), nil
}

func (c *cappedBuffer) Bytes() []byte { return c.buf.Bytes() }

func firstLine(b []byte) string {
	line, _, _ := bytes.Cut(bytes.TrimSpace(b), []byte("\n"))
	return string(line)
}

// failureText is what a failed run reports of the program's error output: its non-empty lines on one line, cut at
// failureTextCap. The first line alone often says only what went wrong ("panic: permission denied"); the lines after it
// (a panic's trace) say where. Control characters are dropped so the text cannot reshape a report.
func failureText(b []byte) string {
	var parts []string
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.Map(func(r rune) rune {
			if r < ' ' && r != '\t' || r == 0x7f {
				return -1
			}
			return r
		}, strings.TrimSpace(line))
		if line != "" {
			parts = append(parts, line)
		}
	}
	out := strings.Join(parts, " | ")
	if len(out) > failureTextCap {
		out = strings.ToValidUTF8(out[:failureTextCap], "") + "..."
	}
	return out
}
