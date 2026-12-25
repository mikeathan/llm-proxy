// Package sandbox defines the host-level OS-confinement seam for agent-spawned
// child processes (agent-os-sandboxing plan Phase 2). It is the S4 spawn
// backend: one Provider, selected at bootstrap from config + capability
// detection, applied at the single child-spawn choke point (pooled shell and
// executeLocal via the R1 AgentCommand helper).
//
// Mechanisms: Linux uses Landlock (filesystem jail on every supported kernel;
// TCP bind/connect denial for network-off children on ABI v4+/kernel >= 6.7).
// macOS uses Seatbelt for files, the network, Unix sockets and signals
// (ADR-0186). Neither needs an install or a setting.
//
// Downgrade contract (SPEC-006 §II.7): a Provider must never claim enforcement
// it does not apply. When the requested surface has no mechanism on this host,
// New returns a provider whose EffectiveState reports request-vs-actual with a
// reason — enforcement is never silent and never assumed.
package sandbox

import (
	"fmt"
	"os/exec"
)

// Enforcement is the OS mechanism confining a surface.
type Enforcement string

const (
	EnforcementNone     Enforcement = "none"
	EnforcementLandlock Enforcement = "landlock"
	// EnforcementSeccomp is a seccomp filter: the Unix-socket denial.
	EnforcementSeccomp Enforcement = "seccomp"
	// EnforcementSeatbelt is the macOS sandbox, for every surface.
	EnforcementSeatbelt Enforcement = "seatbelt"
)

// networkGapReason is the SINGLE reason string for a provider that applies no
// OS network deny (no-op provider, or an architecture with no seccomp filter and a Landlock kernel below ABI v4):
// network is then enforced at the Go layer (schema/grants) plus the egress
// proxy. Used by the no-op provider and any OS provider's Effective() so
// reporting never drifts.
const networkGapReason = "OS network deny not applied by this provider (host/ABI lacks it or filesystem jail inactive); Go layer + egress proxy enforce"

// unixGapReason is the reason of a provider that applies no Unix-socket denial (no-op provider, or no filter for this architecture).
const unixGapReason = "no Unix-socket denial applied (no jail on this host, or no filter for this architecture)"

// unixAllowedReason is the reason of a provider whose Unix-socket denial the operator lifted.
const unixAllowedReason = "Unix sockets allowed for children by the operator (sandboxing.unix_sockets)"

// signalGapReason is the reason of the no-op provider, which confines nothing.
const signalGapReason = "no signal denial applied (the file jail is off or not available); a child can signal other processes of the service's user"

// environmentGapReason is the reason of a provider that does not keep a child from other programs' environments.
const environmentGapReason = "a child can read what other programs of the service's user were started with, keys in their environment included"

// SurfaceState reports what a surface enforces and why.

type SurfaceState struct {
	Mechanism Enforcement `json:"mechanism"`
	Reason    string      `json:"reason,omitempty"`
}

// EffectiveState is the read-only request-vs-actual projection surfaced in the
// UI and logs. It is a runtime projection, never persisted.
type EffectiveState struct {
	Filesystem SurfaceState `json:"filesystem"`
	Network    SurfaceState `json:"network"`
	// UnixSockets says whether a child is refused socket(AF_UNIX), the way to a path-based socket such as the system D-Bus, which the
	// Landlock jail does not control.
	UnixSockets SurfaceState `json:"unix_sockets"`
	// Signals says whether a child is refused sending a signal to a process outside its own jail, such as the service or a model server.
	Signals SurfaceState `json:"signals"`
	// Environments says whether a child is refused reading the environment another program was started with, where keys often are.
	Environments SurfaceState `json:"environments"`
	// ShellPorts says where an agent's shell with its network on is refused to connect (PortLimit).
	ShellPorts SurfaceState `json:"shell_ports"`
	Provider   string       `json:"provider"`
}

// String renders Effective for logs (downgrades must be visible, not silent).
func (e EffectiveState) String() string {
	return fmt.Sprintf("provider=%s filesystem=%s network=%s unix_sockets=%s signals=%s environments=%s shell_ports=%s", e.Provider, surface(e.Filesystem), surface(e.Network), surface(e.UnixSockets), surface(e.Signals), surface(e.Environments), surface(e.ShellPorts))
}

func surface(s SurfaceState) string {
	if s.Mechanism == EnforcementNone && s.Reason != "" {
		return "none (" + s.Reason + ")"
	}
	return string(s.Mechanism)
}

// WorkspaceView carries everything a spawn needs to derive its jail grants.
type WorkspaceView struct {
	WorkspaceID string // "" for non-workspace one-shots (executeLocal)
	RootPath    string // workspace absolute path (grant root)
	NetworkOn   bool   // OS network state for this process (D8); false refuses every IP socket (seccomp, or Seatbelt on macOS) and TCP connects (Landlock ABI 4+)
	Epoch       int64  // policy epoch the spawn was resolved under
	// ReadPaths are extra directories the child may read (a guarded program's own data files), granted read-only on
	// top of the default profile.
	ReadPaths []string
	// WritePaths are extra directories the child may read and change: the folders the owner granted for writing (ADR-0094).
	WritePaths []string
	// AllowUnixSockets lets this child make Unix sockets. The zero value is "denied": a spawn site that talks to a local daemon over
	// one (a program that reads NetworkManager over D-Bus) says so for itself, in code.
	AllowUnixSockets bool
	// NoProc takes /proc out of what the child may read. The default grants it (Go's runtime and git read it), which lets a child read the command
	// line of every process the kernel shows it; a spawn site that runs untrusted code and needs none of that says so for itself, in code (ADR-0152).
	// macOS has no /proc; Effective().Environments says what a child can read of other programs there.
	NoProc bool
	// AgentShell marks a command an agent wrote: Config.ShellPorts applies to it. A guarded program is not one: the network audit's scanner must be
	// able to look at any port.
	AgentShell bool
}

// Provider wraps a prepared exec.Cmd so the child runs under the OS sandbox.
type Provider interface {
	// Wrap mutates cmd (argv, env, SysProcAttr) so the child is confined to ws.
	// Safe to call more than once on equivalent (cmd, ws) pairs.
	Wrap(cmd *exec.Cmd, ws WorkspaceView) error
	// Effective reports what this host actually enforces.
	Effective() EffectiveState
}

// Config is the host request: which surfaces the operator asked to confine.
type Config struct {
	Filesystem bool
	// MaxStorageGB > 0 arms the per-file kernel backstop (RLIMIT_FSIZE) for
	// jailed children — the plan's storage accounting boundary, applied in the
	// runner before the real argv execs. 0 disables it.
	MaxStorageGB int
	// AllowUnixSockets lifts the Unix-socket denial for every child. It is the operator's switch (sandboxing.unix_sockets); the
	// default, false, refuses them.
	AllowUnixSockets bool
	// ShellPorts limits where an agent's shell with its network on may connect.
	ShellPorts PortLimit
}

// New selects the Provider for the host from config + capability detection.
// When the requested surface has a real mechanism it is returned (Linux:
// Landlock; macOS: Seatbelt); otherwise the no-op provider reports the downgrade honestly
// (SPEC-006 §II.7) — requested-but-unavailable surfaces say "none (reason)",
// disabled surfaces say "disabled by config". Enforcement is never silent and
// never assumed.
func New(cfg Config) Provider {
	fsReason := "disabled by config"
	netReason := "disabled by config"
	if cfg.Filesystem {
		fp, reason := newFilesystemProvider(cfg)
		if fp != nil {
			return fp
		}
		fsReason = reason
		// OS TCP deny is expressed only by the filesystem jail provider (for
		// jailed network-off children), so an unavailable jail means network is
		// not OS-enforced either; the Go layer + egress proxy still apply.
		netReason = networkGapReason
	}
	return &noop{
		effective: EffectiveState{
			Filesystem:   SurfaceState{Mechanism: EnforcementNone, Reason: fsReason},
			Network:      SurfaceState{Mechanism: EnforcementNone, Reason: netReason},
			UnixSockets:  SurfaceState{Mechanism: EnforcementNone, Reason: unixGapReason},
			Signals:      SurfaceState{Mechanism: EnforcementNone, Reason: signalGapReason},
			Environments: SurfaceState{Mechanism: EnforcementNone, Reason: environmentGapReason},
			ShellPorts:   SurfaceState{Mechanism: EnforcementNone, Reason: portsGapReason},
			Provider:     "noop",
		},
	}
}

// noop is the identity Provider: it applies no confinement and reports exactly
// that. Wrapping with it must be a no-op so the spawn path is identical
// whether or not an OS mechanism exists (filesystem:false keeps one code path).
type noop struct {
	effective EffectiveState
}

func (p *noop) Wrap(_ *exec.Cmd, _ WorkspaceView) error { return nil }

func (p *noop) Effective() EffectiveState { return p.effective }
