//go:build darwin

package sandbox

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"llm-proxy/internal/platform/units"
)

// sandboxExec applies a Seatbelt profile to itself and becomes the program it is given. It is part of every macOS, so the jail needs no
// install and no setup. Apple marks it deprecated, and the C call behind it too; ADR-0186 says why it is used all the same.
const sandboxExec = "/usr/bin/sandbox-exec"

const (
	seatbeltFilesReason       = "a child reads and writes only its workspace and the folders you granted, and reads the system's programs and libraries"
	seatbeltNetworkReason     = "a child with its network off can use no IP address, this computer's own included"
	seatbeltUnixReason        = "a child cannot connect to a Unix socket; with the network on it reaches the system's name lookup only"
	seatbeltSignalReason      = "a child can signal only processes inside its own jail; the service can still stop the child"
	seatbeltEnvironmentReason = "a child cannot read the environment or the arguments of a program outside its jail"
	seatbeltTestTimeout       = 10 * time.Second
)

func init() {
	// The profile is applied by the exec in seatbeltExec. Here it is only checked, so a runner that was given none stops before the program.
	applyRules = func(string, tcpRule) error {
		_, err := decodeSeatbeltProfile(os.Getenv(seatbeltEnvVar))
		return err
	}
	confinedExec = seatbeltExec
	readProbe = readStartOf
}

// seatbeltExec puts sandbox-exec in front of the program. Without a profile it changes nothing: applyRules has already refused that case, and
// only a test that replaces applyRules gets here.
func seatbeltExec(bin string, argv []string) (string, []string, error) {
	raw := os.Getenv(seatbeltEnvVar)
	if raw == "" {
		return bin, argv, nil
	}
	p, err := decodeSeatbeltProfile(raw)
	if err != nil {
		return "", nil, err
	}
	bin, err = filepath.Abs(bin)
	if err != nil {
		return "", nil, fmt.Errorf("seatbelt: %w", err)
	}
	full := append([]string{sandboxExec}, p.args()...)
	return sandboxExec, append(append(full, bin), argv[1:]...), nil
}

// darwinSystemPaths are what programs of the system need to start and run: their files, the dynamic loader's cache, certificates, time zones and
// public configuration. No user data and no keychain is under them. /System is not granted whole, because /System/Volumes/Data is the user's disk.
var darwinSystemPaths = []string{
	"/bin", "/sbin", "/usr/bin", "/usr/sbin", "/usr/lib", "/usr/libexec", "/usr/share", "/usr/include",
	"/System/Library", "/System/Cryptexes", "/System/Volumes/Preboot/Cryptexes", "/System/iOSSupport",
	"/Library/Apple", "/Library/Developer/CommandLineTools", "/Library/Developer/PrivateFrameworks", "/Library/Frameworks", "/Library/Java",
	"/private/etc/ssl", "/private/etc/hosts", "/private/etc/resolv.conf", "/private/etc/protocols", "/private/etc/services",
	"/private/etc/passwd", "/private/etc/group", "/private/etc/shells", "/private/etc/localtime", "/private/etc/gitconfig",
	"/private/etc/apache2/mime.types", "/private/etc/paths", "/private/etc/paths.d",
	"/private/var/run/resolv.conf", "/private/var/db/timezone", "/private/var/db/xcode_select_link", "/private/var/select",
	"/Library/Preferences/com.apple.dt.Xcode.plist", // whether the licence was accepted: git, cc and python3 ask it first
	"/usr/local/go",
}

// packagePrefixes are where Homebrew and hand-made installs put programs, and packageDirs the parts that hold them. A program in bin is a link into
// Cellar and loads libraries from opt, so bin alone starts nothing. etc and var are left out: services keep their settings and data there.
var (
	packagePrefixes = []string{"/opt/homebrew", "/usr/local"}
	packageDirs     = []string{"bin", "sbin", "lib", "libexec", "share", "include", "opt", "Cellar", "Frameworks", "etc/ca-certificates", "etc/openssl@3", "etc/openssl@4", "etc/gitconfig"}
)

// xcodeLink names the developer tools in use; /usr/bin/git, python3 and cc start the ones it points to.
const xcodeLink = "/private/var/db/xcode_select_link"

func darwinSupport() []string {
	paths := append([]string{}, darwinSystemPaths...)
	for _, prefix := range packagePrefixes {
		for _, dir := range packageDirs {
			paths = append(paths, filepath.Join(prefix, dir))
		}
	}
	dev, err := filepath.EvalSymlinks(xcodeLink)
	if err != nil {
		dev, err = filepath.EvalSymlinks("/Applications/Xcode.app/Contents/Developer")
	}
	if app, _, ok := strings.Cut(dev, ".app/"); err == nil && ok {
		paths = append(paths, app+".app")
	}
	return paths
}

// realPaths are the paths that exist, each as what it resolves to. A path that does not exist is left out, as the Linux jail does.
func realPaths(paths []string) []string {
	out := make([]string, 0, len(paths))
	for _, p := range paths {
		if real, err := filepath.EvalSymlinks(p); err == nil && filepath.IsAbs(real) && real != "/" {
			out = append(out, real)
		}
	}
	return out
}

type seatbeltProvider struct {
	maxFileSizeBytes int64
	allowUnixSockets bool
	shellPorts       PortLimit // Config.ShellPorts
}

func (sp seatbeltProvider) spec(cmdEnv []string, ws WorkspaceView) (seatbeltSpec, error) {
	read := append(darwinSupport(), toolchainDirs(cmdEnv)...)
	write := ws.WritePaths
	if ws.RootPath != "" {
		if _, err := filepath.EvalSymlinks(ws.RootPath); err != nil {
			return seatbeltSpec{}, fmt.Errorf("seatbelt: the workspace folder: %w", err)
		}
		write = append([]string{ws.RootPath}, write...)
	}
	var ports PortLimit
	if ws.AgentShell {
		ports = sp.shellPorts
	}
	return seatbeltSpec{
		ports: ports,
		read:  realPaths(append(read, ws.ReadPaths...)), write: realPaths(write),
		network: ws.NetworkOn, unixSockets: sp.allowUnixSockets || ws.AllowUnixSockets,
	}, nil
}

// Wrap sends cmd through the runner, which caps the file size and then becomes sandbox-exec with the child's profile. The process id and group are the
// child's from the start, so stopping it works as without a jail.
func (sp seatbeltProvider) Wrap(cmd *exec.Cmd, ws WorkspaceView) error {
	if len(cmd.Args) >= 2 && cmd.Args[1] == runnerFlag {
		return nil // already wrapped (Provider contract)
	}
	spec, err := sp.spec(cmd.Env, ws)
	if err != nil {
		return err
	}
	profile, err := spec.render()
	if err != nil {
		return err
	}
	encoded, err := profile.encode()
	if err != nil {
		return fmt.Errorf("seatbelt: %w", err)
	}
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("seatbelt: cannot resolve self path: %w", err)
	}
	cmd.Path = exe
	cmd.Args = append([]string{exe, runnerFlag}, cmd.Args...)
	env := []string{runnerEnvMarker + "=1", seatbeltEnvVar + "=" + encoded}
	if sp.maxFileSizeBytes > 0 {
		env = append(env, fsizeEnvVar+"="+strconv.FormatInt(sp.maxFileSizeBytes, 10))
	}
	appendChildEnv(cmd, env)
	return nil
}

func (sp seatbeltProvider) Effective() EffectiveState {
	on := func(reason string) SurfaceState { return SurfaceState{Mechanism: EnforcementSeatbelt, Reason: reason} }
	unixSockets := on(seatbeltUnixReason)
	if sp.allowUnixSockets {
		unixSockets = SurfaceState{Mechanism: EnforcementNone, Reason: unixAllowedReason}
	}
	environments := on(seatbeltEnvironmentReason)
	if err := environmentsHidden(); err != nil {
		environments = SurfaceState{Mechanism: EnforcementNone, Reason: environmentGapReason + " (" + err.Error() + ")"}
	}
	return EffectiveState{
		ShellPorts: shellPortsState(EnforcementSeatbelt, sp.shellPorts, false),
		Filesystem: on(seatbeltFilesReason), Network: on(seatbeltNetworkReason), UnixSockets: unixSockets, Signals: on(seatbeltSignalReason), Environments: environments,
		Provider: "seatbelt",
	}
}

// seatbeltWorks runs a harmless program under a real profile, once. It fails where a jail cannot be made: the app itself runs inside one, or a later macOS no
// longer takes the profile. The host then says it has no jail, instead of failing every command.
var seatbeltWorks = sync.OnceValue(func() error {
	spec, err := seatbeltProvider{}.spec(nil, WorkspaceView{})
	if err != nil {
		return err
	}
	profile, err := spec.render()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), seatbeltTestTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, sandboxExec, append(profile.args(), "/usr/bin/true")...)
	cmd.Env = []string{}
	if out, err := cmd.CombinedOutput(); err != nil {
		return errors.New(strings.TrimSpace(err.Error() + " " + string(out)))
	}
	return nil
})

// Exit codes of the read probe. Any other means the probe itself did not run.
const (
	probeRead    = 0
	probeRefused = 3
)

// readStartOf tries to read the arguments and environment process pid was started with.
func readStartOf(pid string) int {
	n, err := strconv.Atoi(pid)
	if err != nil {
		return 1
	}
	for _, name := range []string{"kern.procargs2", "kern.procargs"} {
		if b, err := unix.SysctlRaw(name, n); err == nil && len(b) > 0 {
			return probeRead
		}
	}
	return probeRefused
}

// environmentsHidden asks this computer, once, whether a child of the jail can read how the service was started. The rules that refuse it are not
// documented and reports about macOS versions differ, so the answer is measured and never assumed. A probe that does not run counts as "can".
var environmentsHidden = sync.OnceValue(func() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	spec, err := seatbeltProvider{}.spec(nil, WorkspaceView{ReadPaths: []string{exe}})
	if err != nil {
		return err
	}
	profile, err := spec.render()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), seatbeltTestTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, sandboxExec, append(profile.args(), exe, readProbeFlag, strconv.Itoa(os.Getpid()))...)
	cmd.Env = []string{}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} // as every child of the service: the rules do not hold inside one process group
	err = cmd.Run()
	var exit *exec.ExitError
	switch {
	case err == nil:
		return errors.New("this macOS version does not refuse it")
	case errors.As(err, &exit) && exit.ExitCode() == probeRefused:
		return nil
	default:
		return fmt.Errorf("the check did not run: %w", err)
	}
})

// newFilesystemProvider returns the macOS jail when this computer can apply it, else nil with the reason.
func newFilesystemProvider(cfg Config) (Provider, string) {
	if err := seatbeltWorks(); err != nil {
		return nil, fmt.Sprintf("the macOS sandbox did not start (%v); filesystem jail not enforced", err)
	}
	return seatbeltProvider{maxFileSizeBytes: units.GiB(cfg.MaxStorageGB), allowUnixSockets: cfg.AllowUnixSockets, shellPorts: cfg.ShellPorts}, ""
}
