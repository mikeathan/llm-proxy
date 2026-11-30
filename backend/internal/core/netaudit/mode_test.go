package netaudit

import (
	"slices"
	"testing"
)

// The profiles are the modes an ordinary scan accepts, in the order a person would reach for them; each says what it is for and
// what it sends. A profile that cannot be explained does not ship (Feature Builder A3).
func TestProfiles_AreTheOrdinaryModesEachExplained(t *testing.T) {
	var got []Mode
	for _, p := range Profiles(nil) {
		got = append(got, p.Mode)
		if p.Label == "" || p.Purpose == "" || p.Sends == "" || !p.On {
			t.Errorf("%s: a profile needs a label, a purpose, what it sends, and is on unless switched off: %+v", p.Mode, p)
		}
	}
	if !slices.Equal(got, []Mode{ModeDiscover, ModePorts, ModeServices, ModeChecks}) {
		t.Errorf("profiles = %v", got)
	}
	for _, p := range Profiles(func(m Mode) bool { return m != ModeChecks }) {
		if p.On != (p.Mode != ModeChecks) {
			t.Errorf("%s: On = %v after only checks was switched off", p.Mode, p.On)
		}
	}
}

func TestMode(t *testing.T) {
	if !slices.Equal(Modes(), []Mode{ModeChecks, ModeDiscover, ModePorts, ModeServices}) {
		t.Errorf("Modes() = %v", Modes())
	}
	if Mode("vuln").Valid() || Mode("").Valid() {
		t.Error("an unknown mode must not be valid")
	}
	if !ModeServices.Spec().NeedsNmap || !ModeChecks.Spec().NeedsNmap || ModePorts.Spec().NeedsNmap {
		t.Error("service detection and checks need nmap; a plain port scan does not")
	}
	// The modes an ordinary scan (a person's request, an agent's tool call, a nightly audit) may use never include an
	// intrusive one; deep is valid, but only the operator's own endpoint may start it.
	for _, m := range Modes() {
		if m.Spec().Intrusive {
			t.Errorf("%s is intrusive and must not be offered to an ordinary scan", m)
		}
	}
	if !ModeDeep.Valid() || !ModeDeep.Spec().Intrusive || !ModeDeep.Spec().NeedsNmap {
		t.Errorf("deep must be a valid, intrusive mode that needs nmap: %+v", ModeDeep.Spec())
	}
	if slices.Contains(Modes(), ModeDeep) {
		t.Error("Modes() lists what an ordinary scan accepts; deep is not one of them")
	}
}
