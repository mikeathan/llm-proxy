package netaudit

import (
	"context"
	"net/netip"
	"testing"
)

type nasResolver struct{}

func (nasResolver) LookupNetIP(_ context.Context, _, host string) ([]netip.Addr, error) {
	if host == "nas.local" {
		return []netip.Addr{netip.MustParseAddr("10.9.9.9")}, nil
	}
	return nil, context.Canceled
}

func planFor(t *testing.T, current []string, entries ...string) ScopePlan {
	t.Helper()
	store := &memStore{}
	store.cfg.ScanRanges = current
	plan, err := NewScope(store, nasResolver{}, nil).Plan(context.Background(), entries)
	if err != nil {
		t.Fatalf("Plan(%v): %v", entries, err)
	}
	return plan
}

// Whether a save would widen is decided on what the entries resolve to, never on their text, and before anything is stored.
func TestScope_PlanWidensOnlyWhenAnAddressIsNewlyReachable(t *testing.T) {
	cases := []struct {
		name    string
		current []string
		entries []string
		widens  bool
	}{
		{"a new range", []string{"192.168.1.0/24"}, []string{"192.168.1.0/24", "10.0.0.0/24"}, true},
		{"the same range", []string{"192.168.1.0/24"}, []string{"192.168.1.0/24"}, false},
		{"the same range written another way", []string{"192.168.1.0/24"}, []string{"192.168.1.9/24"}, false},
		{"narrowing", []string{"192.168.1.0/24", "10.0.0.0/24"}, []string{"10.0.0.0/24"}, false},
		{"a part of a range already held", []string{"192.168.1.0/24"}, []string{"192.168.1.5"}, false},
		{"turning scanning off", []string{"192.168.1.0/24"}, []string{}, false},
		{"a name that resolves to somewhere new", []string{"192.168.1.0/24"}, []string{"192.168.1.0/24", "nas.local"}, true},
		{"a bigger block around a held one", []string{"192.168.1.0/24"}, []string{"192.168.0.0/16"}, true},
		{"the first range", nil, []string{"10.0.0.0/24"}, true},
	}
	for _, c := range cases {
		if got := planFor(t, c.current, c.entries...).Widens(); got != c.widens {
			t.Errorf("%s: Widens = %v, want %v", c.name, got, c.widens)
		}
	}
}

func TestScope_PlanListsWhatWouldBeAddedAndStoresNothing(t *testing.T) {
	store := &memStore{}
	store.cfg.ScanRanges = []string{"192.168.1.0/24"}
	plan, err := NewScope(store, nasResolver{}, nil).Plan(context.Background(), []string{"192.168.1.0/24", "10.0.0.5"})
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Added) != 1 || plan.Added[0].String() != "10.0.0.5/32" {
		t.Fatalf("added = %v, want exactly the address asked for, not rounded up", plan.Added)
	}
	if len(store.cfg.ScanRanges) != 1 {
		t.Fatalf("a plan stored something: %v", store.cfg.ScanRanges)
	}
}

func TestScope_PlanRefusesAPublicAddressAndNonsense(t *testing.T) {
	store := &memStore{}
	for _, bad := range []string{"8.8.8.8", "not a target"} {
		if _, err := NewScope(store, nasResolver{}, nil).Plan(context.Background(), []string{bad}); err == nil {
			t.Errorf("%q must be refused", bad)
		}
	}
}
