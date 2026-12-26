package netaudit

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"llm-proxy/internal/core/vulndata/ubuntuoval"
	"llm-proxy/models"
)

// An Ubuntu build keeps the upstream version number while Ubuntu fixes its flaws, so the number alone says little. The build
// is judged by Canonical's own fixed versions, only against the release the build belongs to, and a release its makers have
// stopped updating is said as such.

// CheckOSEndOfLife is the finding that a device runs an Ubuntu release that no longer gets security updates.
const CheckOSEndOfLife = "os_end_of_life"

// ubuntuBanner is the version nmap reads from an Ubuntu build's banner: the upstream version, then Ubuntu's own revision.
var ubuntuBanner = regexp.MustCompile(`^(\S+) Ubuntu (\S+)$`)

// opensshProduct is the one program whose banner carries the package revision, and opensshPackage the package and version
// epoch it has in every release below.
const (
	opensshProduct = "OpenSSH"
	opensshPackage = "openssh-server"
	opensshEpoch   = "1:"
)

type ubuntuRelease struct{ name, codename, ended string }

// opensshReleases says which Ubuntu release ships which OpenSSH upstream version, and when that release stopped getting
// updates (empty while it still does). Dates are from Ubuntu's release table (distro-info).
var opensshReleases = map[string]ubuntuRelease{
	"8.2p1":  {"20.04", "focal", "2025-05-29"},
	"8.9p1":  {"22.04", "jammy", ""},
	"9.0p1":  {"23.04", "lunar", "2024-01-25"},
	"9.3p1":  {"23.10", "mantic", "2024-07-11"},
	"9.6p1":  {"24.04", "noble", ""},
	"9.7p1":  {"24.10", "oracular", "2025-07-10"},
	"9.9p1":  {"25.04", "plucky", "2026-01-15"},
	"10.0p1": {"25.10", "questing", "2026-07-09"},
}

// ubuntuBuildOf reads an OpenSSH port's Ubuntu release and installed package version.
func ubuntuBuildOf(p Port) (release ubuntuRelease, installed string, ok bool) {
	m := ubuntuBanner.FindStringSubmatch(p.Version)
	if p.Product != opensshProduct || m == nil {
		return ubuntuRelease{}, "", false
	}
	release, ok = opensshReleases[m[1]]
	return release, opensshEpoch + m[1] + "-" + m[2], ok
}

// UbuntuEndedFindings reports each device whose SSH banner shows an Ubuntu release that no longer gets updates, once per device.
func UbuntuEndedFindings(hosts []Host, now time.Time) []Finding {
	var out []Finding
	for _, h := range hosts {
		if h.Unscanned {
			continue
		}
		for _, p := range h.Ports {
			release, _, ok := ubuntuBuildOf(p)
			if p.State != "open" || !ok || release.ended == "" || !endedBy(release.ended, now) {
				continue
			}
			out = append(out, Finding{
				Device: h.Addr.String(), Port: p.Number, Proto: p.Proto, Service: serviceLabel(p), Version: joinVersion(p),
				Check: CheckOSEndOfLife, Severity: SeverityHigh,
				Evidence: "This is Ubuntu " + release.name + ", which stopped getting security updates on " + release.ended + " (read from its SSH version)",
				Details: []models.FindingDetail{
					{Label: "Release", Value: "Ubuntu " + release.name},
					{Label: "Updates ended", Value: release.ended},
				},
			})
			break
		}
	}
	return out
}

// UbuntuSource returns Canonical's security notices; empty until they have been downloaded.
type UbuntuSource func() models.UbuntuIndex

// WithUbuntu makes the reporter judge Ubuntu builds by Ubuntu's own fixed versions.
func (r *RunReporter) WithUbuntu(src UbuntuSource) *RunReporter {
	r.ubuntu = src
	return r
}

// judgeBuilds corrects the known_vulns findings whose version needs a second look: one that nmap's rule writes itself, and one of
// an Ubuntu build. A finding whose flaws are all fixed by the installed version is left out.
func judgeBuilds(found []Finding, hosts []Host, index models.UbuntuIndex) []Finding {
	out := make([]Finding, 0, len(found))
	for _, f := range found {
		p, ok := scannedPort(hosts, f)
		switch release, installed, ubuntu := ubuntuBuildOf(p); {
		case !ok:
			out = append(out, f)
		case p.VersionUnconfirmed:
			out = append(out, unconfirmedVersion(f, p))
		case ubuntu && release.codename == index.Release:
			if judged, keep := judgeUbuntu(f, installed, index); keep {
				out = append(out, judged)
			}
		default:
			out = append(out, f)
		}
	}
	return out
}

func scannedPort(hosts []Host, f Finding) (Port, bool) {
	for _, h := range hosts {
		if h.Addr.String() != f.Device {
			continue
		}
		for _, p := range h.Ports {
			if p.Number == f.Port && p.Proto == f.Proto {
				return p, true
			}
		}
	}
	return Port{}, false
}

// unconfirmedVersion lowers a finding that rests on a version nobody read from the device, and says so.
func unconfirmedVersion(f Finding, p Port) Finding {
	f.Severity = SeverityLow
	f.Evidence = "The version " + p.Version + " is written into the scanner's rule and was not read from the device, so the " +
		strconv.Itoa(len(f.CVEs)) + " flaws listed for it may not apply"
	f.Details = []models.FindingDetail{
		{Label: "Version shown", Value: joinVersion(p) + " (not read from the device)"},
		{Label: "To be sure", Value: "Read the version on the device itself, for example with its own --version command or settings page"},
	}
	return f
}

// ubuntuStates sorts a finding's flaws by what Canonical's notices say of the installed version.
type ubuntuStates struct {
	fixed, waiting, unknown []string
	update                  string
}

func ubuntuStatesOf(cves []string, installed string, index models.UbuntuIndex) ubuntuStates {
	fixedBy := map[string]string{} // CVE to the version that fixes it, the highest of its notices
	for _, fix := range index.Packages[opensshPackage] {
		for _, cve := range index.Notices[fix.USN].CVEs {
			if have, ok := fixedBy[cve]; !ok || ubuntuoval.Compare(fix.Fixed, have) > 0 {
				fixedBy[cve] = fix.Fixed
			}
		}
	}
	var out ubuntuStates
	for _, cve := range cves {
		switch version, ok := fixedBy[cve]; {
		case !ok:
			out.unknown = append(out.unknown, cve)
		case ubuntuoval.Compare(installed, version) >= 0:
			out.fixed = append(out.fixed, cve)
		default:
			out.waiting = append(out.waiting, cve)
			if out.update == "" || ubuntuoval.Compare(version, out.update) > 0 {
				out.update = version
			}
		}
	}
	return out
}

// judgeUbuntu rewrites a finding by what Ubuntu fixed. keep is false when the installed version has every fix; a flaw Ubuntu has
// no notice for is never counted as fixed.
func judgeUbuntu(f Finding, installed string, index models.UbuntuIndex) (Finding, bool) {
	states := ubuntuStatesOf(f.CVEs, installed, index)
	open := append(slices.Clone(states.waiting), states.unknown...)
	if len(open) == 0 {
		return Finding{}, false
	}
	slices.Sort(open)
	total := len(f.CVEs)
	f.CVEs, f.Exploited = open, slices.DeleteFunc(slices.Clone(f.Exploited), func(c string) bool { return !slices.Contains(open, c) })
	details := []models.FindingDetail{
		{Label: "Installed", Value: opensshPackage + " " + installed},
		{Label: "Already fixed", Value: fmt.Sprintf("%d of %d, by the version installed", len(states.fixed), total)},
	}
	if states.update != "" {
		details = append(details, models.FindingDetail{Label: "Update to", Value: opensshPackage + " " + states.update})
		f.Evidence = fmt.Sprintf("Ubuntu has published a fix for %d of these flaws that this version does not have yet", len(states.waiting))
		f.Severity = vulnSeverity(topScore(f, states.waiting), anyIn(f.Exploited, states.waiting), false)
	} else {
		f.Severity = SeverityLow
		f.Evidence = fmt.Sprintf("This Ubuntu version has the fixes for %d of %d flaws. Ubuntu has published no update for the other %d, which does not prove they are fixed or harmless",
			len(states.fixed), total, len(states.unknown))
	}
	if len(states.unknown) > 0 {
		details = append(details, models.FindingDetail{Label: "No Ubuntu notice", Value: strings.Join(states.unknown, ", ")})
	}
	f.Details = details
	return f, true
}

func topScore(f Finding, ids []string) float64 {
	var top float64
	for _, id := range ids {
		top = max(top, f.CVEScores[id])
	}
	return top
}

func anyIn(list, within []string) bool {
	return slices.ContainsFunc(list, func(s string) bool { return slices.Contains(within, s) })
}
