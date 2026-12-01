package netaudit

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"reflect"
	"strings"
	"testing"
	"time"

	"llm-proxy/internal/platform/scanscope"
	"llm-proxy/models"
)

func TestScope_SetProfileSwitchesOneProfileAndKeepsTheOthers(t *testing.T) {
	store := &memStore{}
	s := NewScope(store, nil, nil)
	if err := s.SetProfile(ModeChecks, false); err != nil {
		t.Fatal(err)
	}
	if s.ProfileOn(ModeChecks) || !s.ProfileOn(ModePorts) {
		t.Errorf("only checks is off: %v", store.cfg.ProfilesOff)
	}
	_ = s.SetProfile(ModeChecks, false)
	if len(store.cfg.ProfilesOff) != 1 {
		t.Errorf("switching off twice lists it once: %v", store.cfg.ProfilesOff)
	}
	if err := s.SetProfile(ModeChecks, true); err != nil || !s.ProfileOn(ModeChecks) || len(store.cfg.ProfilesOff) != 0 {
		t.Errorf("switching on removes it from the list: %v, %v", err, store.cfg.ProfilesOff)
	}
	if err := s.SetProfile(Mode("deep"), true); !errors.Is(err, ErrUnknownProfile) {
		t.Errorf("a mode that is not an ordinary profile is refused: %v", err)
	}
}

type memStore struct{ cfg models.NetauditConfig }

func (m *memStore) Get() models.NetauditConfig { return m.cfg }
func (m *memStore) Update(fn func(*models.NetauditConfig) error) error {
	next := m.cfg
	if err := fn(&next); err != nil {
		return err
	}
	m.cfg = next
	return nil
}

func TestScope_ProfileOnFollowsTheStoredList(t *testing.T) {
	store := &memStore{}
	scope := NewScope(store, noNames{}, nil)
	if !scope.ProfileOn(ModeChecks) || !scope.ProfileOn(ModeDiscover) {
		t.Error("every profile is on until the operator switches one off")
	}
	store.cfg.ProfilesOff = []string{"checks"}
	if scope.ProfileOn(ModeChecks) || !scope.ProfileOn(ModePorts) {
		t.Errorf("only checks should be off: %v", store.cfg.ProfilesOff)
	}
}

type noNames struct{}

func (noNames) LookupNetIP(context.Context, string, string) ([]netip.Addr, error) {
	return nil, errors.New("no resolver in this test")
}

// setRanges saves what the entries stand for the way the scope handler does: plan them, then store that plan. One bad entry refuses the
// whole save.
func setRanges(s *Scope, entries []string) (ScopeView, error) {
	plan, err := s.Plan(context.Background(), entries)
	if err != nil {
		return ScopeView{}, err
	}
	return s.SetResolved(plan)
}

func TestScope_PlanThenSetResolvedStoresCanonicalCIDRs(t *testing.T) {
	store := &memStore{}
	s := NewScope(store, noNames{}, nil)

	view, err := setRanges(s, []string{"192.168.1.9/24", "10.0.0.5", "192.168.1.0/24"})
	if err != nil {
		t.Fatalf("setRanges: %v", err)
	}
	want := []string{"10.0.0.5/32", "192.168.1.0/24"}
	if !reflect.DeepEqual(store.cfg.ScanRanges, want) {
		t.Errorf("stored = %v, want %v (canonical, sorted, deduplicated)", store.cfg.ScanRanges, want)
	}
	if len(view.Ranges) != 2 || view.Ranges[1].Devices != 254 {
		t.Errorf("view = %+v", view)
	}
}

func TestScope_ABadEntryRefusesTheWholeSave(t *testing.T) {
	store := &memStore{cfg: models.NetauditConfig{ScanRanges: []string{"10.0.0.0/24"}}}
	s := NewScope(store, noNames{}, nil)

	if _, err := setRanges(s, []string{"192.168.1.0/24", "8.8.8.0/24"}); !errors.Is(err, scanscope.ErrNotScannable) {
		t.Fatalf("a public range must be refused, got %v", err)
	}
	if !reflect.DeepEqual(store.cfg.ScanRanges, []string{"10.0.0.0/24"}) {
		t.Errorf("a refused save must leave the scope unchanged, got %v", store.cfg.ScanRanges)
	}
}

func TestScope_PolicyFollowsTheStoredRanges(t *testing.T) {
	store := &memStore{}
	s := NewScope(store, noNames{}, nil)
	if _, err := s.Policy().Authorize(context.Background(), nil, []string{"192.168.1.5"}); !errors.Is(err, scanscope.ErrScanningOff) {
		t.Fatalf("an empty scope is off, got %v", err)
	}
	if _, err := setRanges(s, []string{"192.168.1.0/24"}); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Policy().Authorize(context.Background(), nil, []string{"192.168.1.5"}); err != nil || len(got) != 1 {
		t.Errorf("an address in the range must be authorised: %v, %v", got, err)
	}
	if _, err := s.Policy().Authorize(context.Background(), nil, []string{"192.168.2.5"}); !errors.Is(err, scanscope.ErrOutOfScope) {
		t.Errorf("an address outside must be refused, got %v", err)
	}
}

func TestScope_SetAllowUnconfined(t *testing.T) {
	store := &memStore{cfg: models.NetauditConfig{ScanRanges: []string{"10.0.0.0/24"}}}
	s := NewScope(store, noNames{}, nil)
	if err := s.SetAllowUnconfined(true); err != nil {
		t.Fatal(err)
	}
	if !store.cfg.AllowUnconfined || len(store.cfg.ScanRanges) != 1 {
		t.Errorf("only the flag may change: %+v", store.cfg)
	}
}

func TestScope_SuggestionsListOnlyScannablePrivateNetworks(t *testing.T) {
	cidr := func(s string) net.Addr {
		ip, n, _ := net.ParseCIDR(s)
		n.IP = ip
		return n
	}
	s := NewScope(&memStore{}, noNames{}, func() (map[string][]net.Addr, error) {
		return map[string][]net.Addr{
			"en0":  {cidr("192.168.1.23/24"), cidr("fe80::1/64")},
			"lo0":  {cidr("127.0.0.1/8")},
			"utun": {cidr("100.100.1.2/10")},
			"eth1": {cidr("10.1.2.3/8")},
			"wan":  {cidr("203.0.113.9/24")},
		}, nil
	})
	got, err := s.Suggestions()
	if err != nil {
		t.Fatal(err)
	}
	want := []Suggestion{
		{Interface: "en0", CIDR: "192.168.1.0/24", Devices: 254},
		{Interface: "eth1", CIDR: "10.1.2.0/24", Devices: 254},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("suggestions = %+v, want %+v", got, want)
	}
}

func TestInterfacesWithFallback(t *testing.T) {
	listed := map[string][]net.Addr{"en0": {&net.IPNet{IP: net.ParseIP("192.168.1.5"), Mask: net.CIDRMask(24, 32)}}}
	failing := func() (map[string][]net.Addr, error) {
		return nil, errors.New("netlinkrib: address family not supported by protocol")
	}

	got, err := interfacesWithFallback(func() (map[string][]net.Addr, error) { return listed, nil }, nil)
	if err != nil || len(got) != 1 || got["en0"] == nil {
		t.Errorf("a working list is used as it is: %+v, %v", got, err)
	}

	got, err = interfacesWithFallback(failing, func() (net.IP, error) { return net.ParseIP("192.168.50.60"), nil })
	if err != nil || len(got[fallbackInterface]) != 1 {
		t.Fatalf("a blocked list falls back to the default route's address: %+v, %v", got, err)
	}
	if sug, ok := suggestionFor(fallbackInterface, got[fallbackInterface][0]); !ok || sug.CIDR != "192.168.50.0/24" {
		t.Errorf("the fallback must suggest the /24 around the address, got %+v, %v", sug, ok)
	}

	if _, err := interfacesWithFallback(failing, func() (net.IP, error) { return nil, errors.New("no route") }); err == nil || !strings.Contains(err.Error(), "netlinkrib") {
		t.Errorf("when neither works the original error is reported, got %v", err)
	}
}

func TestScope_DeviceTimeoutIsOneOfTheOfferedChoices(t *testing.T) {
	store := &memStore{}
	s := NewScope(store, noNames{}, nil)
	if s.DeviceTimeout() != 0 {
		t.Errorf("the default is the standard (0), got %v", s.DeviceTimeout())
	}
	for _, minutes := range AllowedDeviceTimeouts {
		if err := s.SetDeviceTimeout(minutes); err != nil || s.DeviceTimeout() != time.Duration(minutes)*time.Minute || s.View().DeviceTimeoutMinutes != minutes {
			t.Errorf("%d minutes: err %v, timeout %v", minutes, err, s.DeviceTimeout())
		}
	}
	if err := s.SetDeviceTimeout(30); !errors.Is(err, ErrBadDeviceTimeout) || store.cfg.DeviceTimeoutMinutes != 10 {
		t.Errorf("a choice that is not offered must be refused and change nothing: %v, stored %d", err, store.cfg.DeviceTimeoutMinutes)
	}
}

func TestScope_CheckTargetsNamesEachTargetTheAuditCouldNotScanAndWhy(t *testing.T) {
	store := &memStore{cfg: models.NetauditConfig{ScanRanges: []string{"192.168.1.0/24"}}}
	s := NewScope(store, noNames{}, nil)

	got := s.CheckTargets(context.Background(), []string{"192.168.1.20", "192.168.1.0/28", "10.9.9.9", "printer.local", "8.8.8.8"})

	reasons := map[string]string{}
	for _, p := range got {
		reasons[p.Entry] = p.Reason
	}
	if len(got) != 3 || reasons["10.9.9.9"] == "" || reasons["printer.local"] == "" || reasons["8.8.8.8"] == "" {
		t.Fatalf("only the three targets that cannot be scanned are listed: %+v", got)
	}
	if !strings.Contains(reasons["10.9.9.9"], "outside") || strings.Contains(reasons["10.9.9.9"], "declared") {
		t.Errorf("an address outside the allowed networks says so in plain words: %q", reasons["10.9.9.9"])
	}
}

func TestScope_CheckTargetsWithNothingAllowedSaysScanningIsOffOnce(t *testing.T) {
	s := NewScope(&memStore{}, noNames{}, nil)
	got := s.CheckTargets(context.Background(), []string{"192.168.1.20", "192.168.1.21"})
	if len(got) != 1 || got[0].Entry != "" || !strings.Contains(got[0].Reason, "No network") {
		t.Errorf("one problem for the whole list: %+v", got)
	}
}

func TestScope_CheckTargetsWithNoTargetsMeansEveryAllowedNetworkAndIsFine(t *testing.T) {
	s := NewScope(&memStore{cfg: models.NetauditConfig{ScanRanges: []string{"192.168.1.0/24"}}}, noNames{}, nil)
	if got := s.CheckTargets(context.Background(), nil); len(got) != 0 {
		t.Errorf("got %+v", got)
	}
}

func TestScope_LocalAddrsReadsIPv4NonLoopbackAndFallsBackWhereNetlinkIsRestricted(t *testing.T) {
	list := func() (map[string][]net.Addr, error) {
		return map[string][]net.Addr{
			"lo":    {&net.IPNet{IP: net.ParseIP("127.0.0.1"), Mask: net.CIDRMask(8, 32)}},
			"wlan0": {&net.IPNet{IP: net.ParseIP("192.168.50.60"), Mask: net.CIDRMask(24, 32)}, &net.IPNet{IP: net.ParseIP("fe80::1"), Mask: net.CIDRMask(64, 128)}},
		}, nil
	}
	got, err := NewScope(&memPolicy{}, nil, list).LocalAddrs()
	if err != nil || len(got) != 1 || got[0].Name != "wlan0" || got[0].Addr.String() != "192.168.50.60" {
		t.Fatalf("%+v %v", got, err)
	}
	// The default-route fallback is what a unit without a netlink socket gets.
	fallback := func() (map[string][]net.Addr, error) {
		return interfacesWithFallback(func() (map[string][]net.Addr, error) { return nil, errors.New("netlink refused") },
			func() (net.IP, error) { return net.ParseIP("192.168.50.60"), nil })
	}
	got, err = NewScope(&memPolicy{}, nil, fallback).LocalAddrs()
	if err != nil || len(got) != 1 || got[0].Name != "default route" {
		t.Fatalf("%+v %v", got, err)
	}
}
