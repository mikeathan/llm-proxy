package models

import (
	"fmt"
	"time"
)

// ScanFinding is one fact worth reporting about a host, identified by Key so a later scan can be compared with this
// one. Version and Evidence come from the network and are untrusted text; the scan engines clean them before they get
// here.
type ScanFinding struct {
	Device   string `json:"device"`
	Port     int    `json:"port,omitempty"`
	Proto    string `json:"proto,omitempty"`
	Service  string `json:"service,omitempty"`
	Version  string `json:"version,omitempty"`
	Check    string `json:"check"`
	Severity string `json:"severity"`
	Evidence string `json:"evidence,omitempty"`
	// CVEs and Exploited belong to a known_vulns finding: every CVE id the port's software may be affected by, and the
	// ones among them CISA lists as exploited. Both hold only ids that passed the CVE-id pattern, sorted.
	CVEs      []string `json:"cves,omitempty"`
	Exploited []string `json:"exploited,omitempty"`
	// CVEScores gives each of those CVEs its base score, so a screen can list them most serious first. It is for showing
	// only: comparing scans and accepting a finding use the id sets above.
	CVEScores map[string]float64 `json:"cve_scores,omitempty"`
	// Matched are the ids of this program's own checks that matched (web pages), so a screen can say which; never device text.
	Matched []string `json:"matched,omitempty"`
	// Details are the facts behind Evidence as label and value pairs, so a screen can show them as a list instead of a sentence. Each
	// value is fixed words or text the finding's own check already vetted (a plain path, a port number); never raw device text.
	Details []FindingDetail `json:"details,omitempty"`
}

// FindingDetail is one labelled fact of a finding ("Edited": "/etc/systemd/system/a.service").
type FindingDetail struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// Key identifies what a finding is about, independent of its wording, for comparing scans.
func (f ScanFinding) Key() string {
	return fmt.Sprintf("%s|%s|%d|%s", f.Device, f.Proto, f.Port, f.Check)
}

// ScanBaseline is the result of an automation's latest scan, kept to compare the next one against. Only the latest is
// kept.
type ScanBaseline struct {
	ScannedAt time.Time     `json:"scanned_at"`
	Engine    string        `json:"engine"`
	Findings  []ScanFinding `json:"findings"`
	// NewKeys are the keys of the findings that were not in the scan before this one, and Resolved the findings of that
	// earlier scan that are gone, so a screen can show what changed without keeping two scans.
	NewKeys  []string      `json:"new_keys,omitempty"`
	Resolved []ScanFinding `json:"resolved,omitempty"`
	// ChangedFrom maps the key of each finding whose version differs from the scan before to the version it had (which
	// may be empty), so a screen can show "was 9.6p1, now 9.7p1".
	ChangedFrom map[string]string `json:"changed_from,omitempty"`
	// Unscanned are the devices the engine ran out of time on in this scan: their ports are unknown, not "none", and
	// their earlier findings were kept.
	Unscanned []string `json:"unscanned,omitempty"`
	// Away maps each device that has not answered, and whose earlier findings were kept unchecked, to the first scan it missed.
	Away map[string]time.Time `json:"away,omitempty"`
	// FirstScan is true when no scan came before this one, so every finding is the baseline rather than a change. It is
	// absent in a baseline saved by an older version, which reads as "not the first scan".
	FirstScan bool `json:"first_scan,omitempty"`
	// DevicesUp counts the addresses that answered in this scan.
	DevicesUp int `json:"devices_up,omitempty"`
	// UpAddrs names those devices, sorted, so a screen can list the ones that answered and had nothing open. It is empty in a
	// baseline saved before the list was kept.
	UpAddrs []string `json:"up_addrs,omitempty"`
	// FixedAt maps the key of each finding the operator had marked as fixed, and that this scan no longer shows, to when
	// they marked it, so a screen can say "you marked it fixed and the scan confirms it".
	FixedAt map[string]time.Time `json:"fixed_at,omitempty"`
}

// ScanAck is the operator's decision to accept a finding for a while. It names the finding by Key and the version text
// that was accepted: if the finding's version changes, the acceptance no longer applies and the finding comes back.
type ScanAck struct {
	Key             string    `json:"key"`
	AcceptedVersion string    `json:"accepted_version,omitempty"`
	Note            string    `json:"note,omitempty"`
	AcceptedAt      time.Time `json:"accepted_at"`
	ExpiresAt       time.Time `json:"expires_at"`
	// LastSeen is the last time a scan still showed the finding, so an acceptance for something long gone is dropped.
	LastSeen time.Time `json:"last_seen,omitempty"`
	// AcceptedCVEs and AcceptedExploited are the CVE sets a known_vulns finding had when it was accepted. A CVE outside
	// them, or one that became exploited since, brings the finding back.
	AcceptedCVEs      []string `json:"accepted_cves,omitempty"`
	AcceptedExploited []string `json:"accepted_exploited,omitempty"`
}
