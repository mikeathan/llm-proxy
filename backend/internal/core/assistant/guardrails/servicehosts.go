package guardrails

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"strings"
)

// The terminal does not reach the owner's saved services (ADR-0104). A model that found a source's answer too large, or a read missing,
// went around it on vertex (2026-12-03): curl to the source's host from the terminal, then a login attempt with "admin" and an empty
// password. A terminal command that names the host of a saved HTTP source or MCP server is refused and pointed at the service's own tool,
// which sends the owner's sign-in and keeps to the owner's reads. It is a guard on what the command says, like the path guard: a host
// spelled another way (a variable, another name for it) is not caught, and a host on this computer (localhost) is not guarded.

// ErrServiceHost starts the refusal of a terminal command that names a saved service's host.
var ErrServiceHost = errors.New("guardrail violation: the terminal does not reach the owner's saved services")

// ServiceHost is one of the owner's saved services by where it is reached: its host, its name and the tool it is offered as (empty for an
// MCP server, whose tools are many).
type ServiceHost struct {
	Host string
	Name string
	Tool string
}

// SetServiceHosts installs the list of the owner's saved services' hosts, read at each terminal call. nil leaves the guard off.
func (e *GuardrailEngine) SetServiceHosts(list func(ctx context.Context) []ServiceHost) {
	e.serviceHosts = list
}

func (e *GuardrailEngine) checkServiceHosts(ctx context.Context, command string) error {
	if e.serviceHosts == nil {
		return nil
	}
	for _, sh := range e.serviceHosts(ctx) {
		if guardedHost(sh.Host) && mentionsHost(command, sh.Host) {
			return serviceHostRefusal(sh)
		}
	}
	return nil
}

func serviceHostRefusal(sh ServiceHost) error {
	use := "use that server's own tools"
	if sh.Tool != "" {
		use = "use its tool " + sh.Tool + ", which sends the owner's sign-in"
	}
	return fmt.Errorf("%w: this command names %s, the address of the owner's saved service %q. Do not reach it from the terminal; %s, "+
		"or tell the owner which read is missing and offer to draft it", ErrServiceHost, sh.Host, sh.Name, use)
}

// guardedHost leaves out an empty host and this computer's own names, which local tools reach all the time.
func guardedHost(h string) bool {
	if h == "" || h == "localhost" || strings.HasSuffix(h, ".localhost") {
		return false
	}
	if a, err := netip.ParseAddr(strings.Trim(h, "[]")); err == nil && (a.IsLoopback() || a.IsUnspecified()) {
		return false
	}
	return true
}

// mentionsHost reports whether command names host as a whole host: the characters around it are not part of a host name, so
// 192.168.50.10 is not found in 192.168.50.100 and jellyfin is not found in jellyfin.example.
func mentionsHost(command, host string) bool {
	cmd, h := strings.ToLower(command), strings.ToLower(host)
	for from := 0; from < len(cmd); {
		at := strings.Index(cmd[from:], h)
		if at < 0 {
			return false
		}
		start, end := from+at, from+at+len(h)
		if (start == 0 || !hostByte(cmd[start-1])) && (end == len(cmd) || !hostByte(cmd[end])) {
			return true
		}
		from = start + 1
	}
	return false
}

func hostByte(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= '0' && b <= '9' || b == '.' || b == '-' || b == '_'
}
