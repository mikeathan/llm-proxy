package scantool

import (
	"net/netip"
	"testing"

	"llm-proxy/internal/core/netaudit"
)

func TestViewOf_AnAddressTheInventoryDoesNotHoldIsUnlisted(t *testing.T) {
	res := netaudit.Result{Hosts: []netaudit.Host{{Addr: netip.MustParseAddr("10.0.0.5"), Up: true}, {Addr: netip.MustParseAddr("10.0.0.6"), Up: true}}}
	v := viewOf(res, map[string]netaudit.DeviceFact{"10.0.0.5": {Known: true}})
	if v.Hosts[0].Device != deviceKnown || v.Hosts[1].Device != deviceUnlisted {
		t.Errorf("devices = %q, %q", v.Hosts[0].Device, v.Hosts[1].Device)
	}
	if v := viewOf(res, nil); v.Hosts[1].Device != "" {
		t.Errorf("with no inventory nothing is said about a device, got %q", v.Hosts[1].Device)
	}
}
