package netaudit

import (
	"fmt"
	"slices"
)

// Mode is a kind of scan. The model picks one by name; the arguments each mode stands for are built in code, so
// a mode is the whole of what the model can ask a scan program to do.
type Mode string

const (
	// ModeDiscover finds which addresses answer.
	ModeDiscover Mode = "discover"
	// ModePorts finds the open TCP ports of the addresses.
	ModePorts Mode = "ports"
	// ModeServices finds the open ports and identifies the service and version behind each.
	ModeServices Mode = "services"
	// ModeChecks does everything services does, then runs a short fixed list of safe nmap scripts on what it found
	// (see CheckScriptNames): weak settings such as SMBv1, anonymous FTP or a Redis with no password.
	ModeChecks Mode = "checks"
	// ModeDeep is the interactive deep check of one device: the intrusive scripts of DeepScriptNames on the ports a scan
	// already found open. Only the operator's own request starts it (Service.DeepScan); the ordinary scan path, an agent's
	// tool call and a scheduled audit all refuse it.
	ModeDeep Mode = "deep"
	// ModeSSHLogin asks the SSH ports of one device which login methods they allow (ADR-0194). It is intrusive, so the ordinary scan
	// path refuses it; only Service.SSHLoginScan runs it, for the operator's switched-on nightly check.
	ModeSSHLogin Mode = "ssh_login"
)

// ModeSpec is what the platform knows about a mode.
type ModeSpec struct {
	// Description is the one-line meaning shown to people.
	Description string
	// Label is the short name of the mode as a scan profile, and Sends says what it puts on the network (Feature Builder A3).
	// The model asks for a profile by the mode's name; the arguments each stands for are built in code (nmap/argv.go).
	Label, Sends string
	// Intrusive modes send probes beyond a connection attempt (Constitution II.3, "Intrusive runs"): the ordinary scan
	// path refuses them and they never run unattended.
	Intrusive bool
	// NeedsNmap modes cannot be done by the limited Go engine, so they never fall back to it.
	NeedsNmap bool
}

var modeTable = map[Mode]ModeSpec{
	ModeDiscover: {Label: "Quick look", Description: "Find which addresses answer", Sends: "A few connection attempts and ARP or ping per address."},
	ModePorts:    {Label: "Open ports", Description: "Find open TCP ports", Sends: "One TCP connection attempt per port per live device; no data is sent."},
	ModeServices: {Label: "Services and versions", Description: "Identify the service and version on each open port", NeedsNmap: true, Sends: "Open ports, then light service probes (version intensity 2) on each."},
	ModeChecks:   {Label: "Safe weak-settings checks", Description: "Identify services, then run a short fixed list of safe checks on them", NeedsNmap: true},
	ModeSSHLogin: {Description: "Ask SSH servers which login methods they allow", Intrusive: true, NeedsNmap: true},
	ModeDeep:     {Description: "Deep check of one device: TLS versions and ciphers, SSH password login", Intrusive: true, NeedsNmap: true},
}

// Valid reports whether m is a known mode.
func (m Mode) Valid() bool {
	_, ok := modeTable[m]
	return ok
}

// Spec returns the mode's table row; the zero ModeSpec for an unknown mode.
func (m Mode) Spec() ModeSpec { return modeTable[m] }

// Modes lists the modes an ordinary scan accepts, sorted: every mode that is not intrusive.
func Modes() []Mode {
	out := make([]Mode, 0, len(modeTable))
	for m, spec := range modeTable {
		if !spec.Intrusive {
			out = append(out, m)
		}
	}
	slices.Sort(out)
	return out
}

// Profile is an ordinary mode as the owner and the model see it: what it is for, what it sends, and whether it is switched on.
type Profile struct {
	Mode      Mode
	Label     string
	Purpose   string
	Sends     string
	NeedsNmap bool
	On        bool
}

// profileOrder is the order a person reaches for them: lightest first.
var profileOrder = []Mode{ModeDiscover, ModePorts, ModeServices, ModeChecks}

// Profiles lists the modes an ordinary scan accepts as profiles, lightest first. on says whether the operator has left a profile
// switched on; nil means all are. There is no profile that is not a mode in the table, and no way to add one at run time.
func Profiles(on func(Mode) bool) []Profile {
	out := make([]Profile, 0, len(profileOrder))
	for _, m := range profileOrder {
		spec := m.Spec()
		p := Profile{Mode: m, Label: spec.Label, Purpose: spec.Description, Sends: spec.Sends, NeedsNmap: spec.NeedsNmap, On: on == nil || on(m)}
		if m == ModeChecks {
			p.Sends = fmt.Sprintf("The services profile, then %d reviewed nmap scripts by name (no brute force, no exploit, no denial of service).", len(CheckScriptNames()))
		}
		out = append(out, p)
	}
	return out
}
