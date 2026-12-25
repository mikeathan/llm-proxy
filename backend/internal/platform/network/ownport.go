package network

import (
	"fmt"
	"net"
	"strconv"
)

// OwnPort is the port this service listens on, on this computer's own addresses. A service that listens on every interface answers on its LAN
// and tailnet address too, so refusing loopback (CheckAlwaysBlocked) is not enough to keep an agent from the control plane. Only this port is refused:
// the owner may have an agent read another service of theirs on this computer.
type OwnPort struct {
	port  int
	addrs func() ([]net.Addr, error)
}

// NewOwnPort returns the guard for the port of a listen address such as ":4001"; nil, which refuses nothing, when it names no port.
func NewOwnPort(bind string) *OwnPort {
	_, port, err := net.SplitHostPort(bind)
	if err != nil {
		return nil
	}
	n, err := strconv.Atoi(port)
	if err != nil || n <= 0 {
		return nil
	}
	return &OwnPort{port: n, addrs: net.InterfaceAddrs}
}

// Port is the number, 0 for a nil guard.
func (o *OwnPort) Port() int {
	if o == nil {
		return 0
	}
	return o.port
}

// Check refuses the service's own port on one of this computer's addresses. The addresses are read at each check, since they change, and only when the
// port is ours. When they cannot be read, the port is refused everywhere. port is compared as a number: a dialler takes "04001" too.
func (o *OwnPort) Check(ip net.IP, port string) error {
	if o == nil {
		return nil
	}
	if n, err := strconv.Atoi(port); err != nil || n != o.port {
		return nil
	}
	addrs, err := o.addrs()
	if err != nil {
		return fmt.Errorf("%w: port %d is this service's own and the computer's addresses cannot be read: %v", ErrAlwaysBlockedAddress, o.port, err)
	}
	for _, a := range addrs {
		if own, ok := a.(*net.IPNet); ok && own.IP.Equal(ip) {
			return fmt.Errorf("%w: it is this service's own port", ErrAlwaysBlockedAddress)
		}
	}
	return nil
}
