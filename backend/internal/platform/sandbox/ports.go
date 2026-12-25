package sandbox

import (
	"fmt"
	"strconv"
	"strings"
)

// PortLimit is where an agent's shell with its network on may connect (ADR-0187). The kernel can name a port but not an address, so a limit
// holds for that port on every computer. The zero value limits nothing.
type PortLimit struct {
	// Except is the one TCP port a shell may not connect to: this service's own, so that a command cannot reach the control plane.
	Except int
	// Only is the one TCP port a shell may connect to, the egress proxy's; UDP and every other kind of IP socket is then refused too. It wins
	// over Except.
	Only int
}

const (
	limitExcept = "except"
	limitOnly   = "only"
	maxTCPPort  = 65535
)

func (l PortLimit) any() bool { return l.Except > 0 || l.Only > 0 }

// allows reports whether a connection to port is allowed.
func (l PortLimit) allows(port int) bool {
	if l.Only > 0 {
		return port == l.Only
	}
	return port != l.Except
}

// encode and decodePortLimit carry a limit from the service to its runner.
func (l PortLimit) encode() string {
	if l.Only > 0 {
		return limitOnly + ":" + strconv.Itoa(l.Only)
	}
	return limitExcept + ":" + strconv.Itoa(l.Except)
}

// decodePortLimit reads encode's text. An empty one is no limit; anything else it does not know is an error, so the runner stops.
func decodePortLimit(s string) (PortLimit, error) {
	if s == "" {
		return PortLimit{}, nil
	}
	kind, value, _ := strings.Cut(s, ":")
	port, err := strconv.Atoi(value)
	if err != nil || port < 1 || port > maxTCPPort {
		return PortLimit{}, fmt.Errorf("bad port limit %q", s)
	}
	switch kind {
	case limitExcept:
		return PortLimit{Except: port}, nil
	case limitOnly:
		return PortLimit{Only: port}, nil
	}
	return PortLimit{}, fmt.Errorf("bad port limit %q", s)
}

// shellPortsState says where a shell with its network on may connect. anyHost is true where the mechanism names a port and not an address.
func shellPortsState(by Enforcement, l PortLimit, anyHost bool) SurfaceState {
	switch {
	case l.Only > 0 && anyHost:
		return SurfaceState{Mechanism: by, Reason: fmt.Sprintf("a shell can connect only to TCP port %d, the egress proxy; the rule names a port and not an address, so another computer that listens on that port can still be reached", l.Only)}
	case l.Only > 0:
		return SurfaceState{Mechanism: by, Reason: fmt.Sprintf("a shell can connect only to the egress proxy, on TCP port %d of this computer", l.Only)}
	case l.Except > 0:
		return SurfaceState{Mechanism: by, Reason: fmt.Sprintf("a shell with its network on cannot connect to TCP port %d, this service's own, on any computer; it can go round the egress proxy", l.Except)}
	}
	return SurfaceState{Mechanism: EnforcementNone, Reason: "no limit was asked for"}
}

// portsGapReason is the reason of a provider that cannot limit where a shell connects.
const portsGapReason = "this host cannot limit where a shell connects (on Linux it needs kernel 6.7 or later); a shell with its network on can reach this service's port, which asks for a sign-in"
