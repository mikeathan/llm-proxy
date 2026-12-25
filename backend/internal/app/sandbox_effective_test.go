package app

import (
	"testing"

	"llm-proxy/internal/platform/isolation"
)

// What the host-settings page reads must carry every surface the sandbox reports, the Unix-socket denial included, or a "permission
// denied" in an agent shell would have no visible cause.
func TestSandboxEffective_CarriesEverySurfaceWithItsReason(t *testing.T) {
	got := sandboxEffective(isolation.EffectiveState{
		Filesystem:   isolation.SurfaceState{Mechanism: isolation.EnforcementLandlock},
		Network:      isolation.SurfaceState{Mechanism: isolation.EnforcementNone, Reason: "gap"},
		UnixSockets:  isolation.SurfaceState{Mechanism: isolation.EnforcementSeccomp, Reason: "refused for children"},
		Signals:      isolation.SurfaceState{Mechanism: isolation.EnforcementNone, Reason: "old kernel"},
		Environments: isolation.SurfaceState{Mechanism: isolation.EnforcementSeatbelt, Reason: "hidden"},
		ShellPorts:   isolation.SurfaceState{Mechanism: isolation.EnforcementLandlock, Reason: "the service's port"},
		Provider:     "landlock",
	})
	if got.Filesystem.Mechanism != "landlock" || got.Network.Reason != "gap" || got.Provider != "landlock" {
		t.Errorf("projection = %+v", got)
	}
	if got.UnixSockets.Mechanism != "seccomp" || got.UnixSockets.Reason != "refused for children" {
		t.Errorf("unix sockets = %+v", got.UnixSockets)
	}
	if got.Environments.Mechanism != "seatbelt" || got.Environments.Reason != "hidden" {
		t.Errorf("environments = %+v", got.Environments)
	}
	if got.ShellPorts.Mechanism != "landlock" || got.ShellPorts.Reason != "the service's port" {
		t.Errorf("shell ports = %+v", got.ShellPorts)
	}
	if got.Signals.Mechanism != "none" || got.Signals.Reason != "old kernel" {
		t.Errorf("signals = %+v", got.Signals)
	}
}
