package network

import (
	"errors"
	"net"
	"testing"
)

func TestOwnPort(t *testing.T) {
	const own = 4001
	guard := &OwnPort{port: own, addrs: func() ([]net.Addr, error) {
		return []net.Addr{&net.IPNet{IP: net.ParseIP("192.168.50.7")}, &net.IPNet{IP: net.ParseIP("fd00::7")}}, nil
	}}
	for _, tc := range []struct {
		name, ip, port string
		refused        bool
	}{
		{"own LAN address", "192.168.50.7", "4001", true},
		{"own IPv6 address", "fd00::7", "4001", true},
		{"IPv4 inside IPv6", "::ffff:192.168.50.7", "4001", true},
		{"the port with a leading zero", "192.168.50.7", "04001", true},
		{"another service on this computer", "192.168.50.7", "8123", false},
		{"the same port on another computer", "192.168.50.8", "4001", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := guard.Check(net.ParseIP(tc.ip), tc.port)
			if (err != nil) != tc.refused || (err != nil && !errors.Is(err, ErrAlwaysBlockedAddress)) {
				t.Errorf("Check = %v, refused want %v", err, tc.refused)
			}
		})
	}
	guard.addrs = func() ([]net.Addr, error) { return nil, errors.New("no list") }
	if guard.Check(net.ParseIP("192.168.50.8"), "4001") == nil {
		t.Error("with the addresses unknown the port must be refused")
	}
	if err := guard.Check(net.ParseIP("192.168.50.8"), "443"); err != nil {
		t.Errorf("another port needs no addresses: %v", err)
	}
}

func TestNewOwnPort(t *testing.T) {
	for bind, want := range map[string]int{":4001": 4001, "0.0.0.0:4001": 4001, "[::]:80": 80, "": 0, "4001": 0, ":0": 0} {
		if got := NewOwnPort(bind).Port(); got != want {
			t.Errorf("%q: port %d, want %d", bind, got, want)
		}
	}
	if err := (*OwnPort)(nil).Check(net.ParseIP("127.0.0.1"), "1"); err != nil {
		t.Errorf("no guard refuses nothing: %v", err)
	}
}
