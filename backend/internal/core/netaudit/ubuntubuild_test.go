package netaudit

import (
	"net/netip"
	"slices"
	"testing"
	"time"

	"llm-proxy/models"
)

func opensshHost(version string) []Host {
	return []Host{{Addr: netip.MustParseAddr("192.168.1.9"), Up: true, Ports: []Port{{Number: 22, Proto: "tcp", State: "open", Service: "ssh", Product: "OpenSSH", Version: version}}}}
}

func TestJudgeBuildsByUbuntusFixedVersions(t *testing.T) {
	index := models.UbuntuIndex{
		Release: "noble",
		Notices: map[string]models.UbuntuNotice{"A": {CVEs: []string{"CVE-2024-0001"}}, "B": {CVEs: []string{"CVE-2024-0002"}}},
		Packages: map[string][]models.UbuntuFix{opensshPackage: {
			{USN: "A", Fixed: "1:9.6p1-3ubuntu13.3"}, {USN: "B", Fixed: "1:9.6p1-3ubuntu13.30"},
		}},
	}
	finding := func(cves ...string) []Finding {
		return []Finding{{Device: "192.168.1.9", Port: 22, Proto: "tcp", Check: CheckKnownVulns, Severity: SeverityHigh, CVEs: cves,
			CVEScores: map[string]float64{"CVE-2024-0002": 9.8}}}
	}
	hosts := opensshHost("9.6p1 Ubuntu 3ubuntu13.20")

	if got := judgeBuilds(finding("CVE-2024-0001"), hosts, index); len(got) != 0 {
		t.Errorf("all fixed must leave nothing: %+v", got)
	}
	got := judgeBuilds(finding("CVE-2024-0001", "CVE-2024-0002", "CVE-2024-0003"), hosts, index)
	if len(got) != 1 || !slices.Equal(got[0].CVEs, []string{"CVE-2024-0002", "CVE-2024-0003"}) || got[0].Severity != SeverityHigh {
		t.Errorf("waiting and unknown stay open: %+v", got)
	}
	got = judgeBuilds(finding("CVE-2024-0003"), hosts, index)
	if len(got) != 1 || got[0].Severity != SeverityLow {
		t.Errorf("no notice is never read as fixed: %+v", got)
	}
	// Another release's banner is never compared with this release's notices.
	got = judgeBuilds(finding("CVE-2024-0001"), opensshHost("9.9p1 Ubuntu 3ubuntu3.2"), index)
	if len(got) != 1 || len(got[0].Details) != 0 {
		t.Errorf("another release must be left as it was: %+v", got)
	}
}

func TestUbuntuEndedFindings(t *testing.T) {
	now := time.Date(2026, 12, 26, 0, 0, 0, 0, time.UTC)
	if got := UbuntuEndedFindings(opensshHost("9.9p1 Ubuntu 3ubuntu3.2"), now); len(got) != 1 || got[0].Check != CheckOSEndOfLife {
		t.Errorf("plucky has ended: %+v", got)
	}
	if got := UbuntuEndedFindings(opensshHost("9.6p1 Ubuntu 3ubuntu13.20"), now); len(got) != 0 {
		t.Errorf("noble is supported: %+v", got)
	}
}
