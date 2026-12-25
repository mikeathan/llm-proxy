package sandbox

import (
	"strings"
	"testing"
)

func TestPortLimit_TravelsToTheRunnerAndABadOneIsRefused(t *testing.T) {
	for _, l := range []PortLimit{{Except: 4001}, {Only: 4002}, {Only: maxTCPPort}} {
		got, err := decodePortLimit(l.encode())
		if err != nil || got != l {
			t.Errorf("%+v came back as %+v, %v", l, got, err)
		}
	}
	if got, err := decodePortLimit(""); err != nil || got.any() {
		t.Errorf("no limit = %+v, %v", got, err)
	}
	for _, bad := range []string{"only:0", "only:65536", "only:", "only", "4001", "any:4001", "except:-1", "except:4001 "} {
		if _, err := decodePortLimit(bad); err == nil {
			t.Errorf("%q was taken as a limit: the runner must stop instead", bad)
		}
	}
}

func TestPortLimit_Allows(t *testing.T) {
	except, only := PortLimit{Except: 4001}, PortLimit{Except: 4001, Only: 4002}
	if except.allows(4001) || !except.allows(4002) || !except.allows(443) {
		t.Error("Except must refuse its port and nothing else")
	}
	if !only.allows(4002) || only.allows(4001) || only.allows(443) {
		t.Error("Only must allow its port and nothing else")
	}
}

func TestShellPortsState_SaysWhatIsLeftOpen(t *testing.T) {
	if got := shellPortsState(EnforcementLandlock, PortLimit{Only: 4002}, true); !strings.Contains(got.Reason, "another computer") {
		t.Errorf("a rule that names only a port must say what it leaves open: %q", got.Reason)
	}
	if got := shellPortsState(EnforcementLandlock, PortLimit{Except: 4001}, true); !strings.Contains(got.Reason, "go round the egress proxy") {
		t.Errorf("the refusal of one port must not read as an enforced proxy: %q", got.Reason)
	}
	if got := shellPortsState(EnforcementLandlock, PortLimit{}, true); got.Mechanism != EnforcementNone || got.Reason == "" {
		t.Errorf("no limit must be reported as none, with a reason: %+v", got)
	}
}

func TestSeatbeltProfile_PortLimits(t *testing.T) {
	except := renderSpec(t, seatbeltSpec{network: true, ports: PortLimit{Except: 4001}}).Text
	allow, deny := strings.Index(except, `(allow network-outbound (remote ip "*:*"))`), strings.Index(except, `(deny network-outbound (remote tcp "*:4001"))`)
	if allow < 0 || deny < allow {
		t.Errorf("the refused port must come after the rule that allows the rest:\n%s", except)
	}
	only := renderSpec(t, seatbeltSpec{network: true, ports: PortLimit{Only: 4002}}).Text
	if !strings.Contains(only, `(remote tcp "localhost:4002")`) || strings.Contains(only, `(remote ip "localhost`) || strings.Contains(only, `(remote ip "*:*")`) || strings.Contains(only, "mDNSResponder") {
		t.Errorf("a child held to the proxy may reach nothing else, name lookup included:\n%s", only)
	}
	if off := renderSpec(t, seatbeltSpec{ports: PortLimit{Only: 4002}}).Text; strings.Contains(off, "network-outbound") {
		t.Errorf("a limit must not open the network of a child that has none:\n%s", off)
	}
}
